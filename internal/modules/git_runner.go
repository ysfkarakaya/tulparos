package modules

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// buildRelease executes a real git clone/pull into workDir (with strict timeout) and optional build command.
// Returns the checked-out short commit hash and combined build log.
func buildRelease(ctx context.Context, repoURL, branch, workDir, buildCmd string) (commitSHA string, logOutput string, err error) {
	if _, lookErr := exec.LookPath("git"); lookErr != nil {
		return "", "", fmt.Errorf("git binary not installed on host: %w", lookErr)
	}
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return "", "", err
	}
	if branch == "" {
		branch = "main"
	}

	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var logBuf bytes.Buffer
	gitDir := filepath.Join(workDir, ".git")
	if _, statErr := os.Stat(gitDir); statErr != nil {
		// Check whether workDir already contains files (e.g. default index.html); if so, init+fetch+checkout cleanly.
		entries, _ := os.ReadDir(workDir)
		if len(entries) == 0 {
			cmd := exec.CommandContext(cctx, "git", "clone", "--no-local", "--depth", "1", "--branch", branch, repoURL, workDir)
			out, cErr := cmd.CombinedOutput()
			logBuf.Write(out)
			if cErr != nil {
				return "", logBuf.String(), fmt.Errorf("git clone failed: %w", cErr)
			}
		} else {
			for _, step := range [][]string{
				{"-C", workDir, "init"},
				{"-C", workDir, "remote", "add", "origin", repoURL},
				{"-C", workDir, "fetch", "--depth", "1", "origin", branch},
				{"-C", workDir, "checkout", "-f", "FETCH_HEAD"},
			} {
				cmd := exec.CommandContext(cctx, "git", step...)
				out, sErr := cmd.CombinedOutput()
				logBuf.Write(out)
				if sErr != nil {
					return "", logBuf.String(), fmt.Errorf("git %s failed: %w", step[2], sErr)
				}
			}
		}
	} else {
		if err := exec.CommandContext(cctx, "git", "-C", workDir, "remote", "set-url", "origin", repoURL).Run(); err != nil {
			return "", logBuf.String(), err
		}
		cmd := exec.CommandContext(cctx, "git", "-C", workDir, "fetch", "origin", branch)
		out, fErr := cmd.CombinedOutput()
		logBuf.Write(out)
		if fErr != nil {
			return "", logBuf.String(), fmt.Errorf("git fetch failed: %w", fErr)
		}
		rst := exec.CommandContext(cctx, "git", "-C", workDir, "reset", "--hard", "FETCH_HEAD")
		out2, rErr := rst.CombinedOutput()
		logBuf.Write(out2)
		if rErr != nil {
			return "", logBuf.String(), fmt.Errorf("git reset failed: %w", rErr)
		}
	}

	revOut, revErr := exec.CommandContext(cctx, "git", "-C", workDir, "rev-parse", "--short", "HEAD").Output()
	if revErr == nil {
		commitSHA = strings.TrimSpace(string(revOut))
	}

	if strings.TrimSpace(buildCmd) != "" {
		var bcmd *exec.Cmd
		if runtime.GOOS == "windows" {
			bcmd = exec.CommandContext(cctx, "cmd", "/C", buildCmd)
		} else {
			bcmd = exec.CommandContext(cctx, "sh", "-c", buildCmd)
		}
		bcmd.Dir = workDir
		bout, bErr := bcmd.CombinedOutput()
		fmt.Fprintf(&logBuf, "\n$ %s\n%s", buildCmd, string(bout))
		if bErr != nil {
			return commitSHA, logBuf.String(), fmt.Errorf("build command failed: %w", bErr)
		}
	}

	return commitSHA, strings.TrimSpace(logBuf.String()), nil
}
