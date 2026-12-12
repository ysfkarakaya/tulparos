package modules

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// allowLocalGitForTesting is strictly for unit tests inside package modules;
// in production only https:// and SSH Git remotes are allowed.
var allowLocalGitForTesting = false

var (
	scpGitURLRe = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[A-Za-z0-9._/@~-]+$`)
	gitBranchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
)

func hasControlOrSpace(s string) bool {
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// ValidateGitRepoURL ensures repoURL is an https:// or SSH remote and rejects option injection or local paths.
func ValidateGitRepoURL(repoURL string) error {
	raw := strings.TrimSpace(repoURL)
	if raw == "" {
		return errors.New("repository URL is required")
	}
	if strings.HasPrefix(raw, "-") {
		return errors.New("repository URL must not start with '-'")
	}
	if hasControlOrSpace(raw) {
		return errors.New("repository URL must not contain whitespace or control characters")
	}
	if strings.Contains(strings.ToLower(raw), "ext::") {
		return errors.New("git ext:: transport is forbidden")
	}

	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid repository URL: %w", err)
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "https" && scheme != "ssh" {
			return fmt.Errorf("unsupported git protocol %q: only https and ssh are allowed", u.Scheme)
		}
		if u.Host == "" || strings.HasPrefix(u.Host, "-") {
			return errors.New("repository URL requires a valid host")
		}
		return nil
	}

	if scpGitURLRe.MatchString(raw) {
		parts := strings.SplitN(raw, ":", 2)
		if strings.HasPrefix(parts[1], "-") || strings.Contains(parts[1], "..") {
			return errors.New("invalid SSH repository path")
		}
		return nil
	}

	if allowLocalGitForTesting {
		if st, err := os.Stat(raw); err == nil && st.IsDir() {
			return nil
		}
	}

	return errors.New("repository URL must use https:// or ssh (e.g. https://github.com/org/repo.git or git@github.com:org/repo.git)")
}

// ValidateGitBranch rejects flag injection and malformed Git ref names.
func ValidateGitBranch(branch string) error {
	b := strings.TrimSpace(branch)
	if b == "" {
		return nil
	}
	if strings.HasPrefix(b, "-") {
		return errors.New("branch name must not start with '-'")
	}
	if hasControlOrSpace(b) || !gitBranchRe.MatchString(b) {
		return errors.New("invalid branch name")
	}
	if strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "@{") ||
		strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") {
		return errors.New("invalid branch name")
	}
	return nil
}

// ValidateGitSource validates both repository URL and branch before saving or executing git.
func ValidateGitSource(repoURL, branch string) error {
	if err := ValidateGitRepoURL(repoURL); err != nil {
		return err
	}
	return ValidateGitBranch(branch)
}

func gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	allowed := "https:ssh"
	if allowLocalGitForTesting {
		allowed = "file:https:ssh"
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+allowed)
	return cmd
}

// buildRelease executes a real git clone/pull into workDir (with strict timeout) and optional build command.
// Returns the checked-out short commit hash and combined build log.
func buildRelease(ctx context.Context, repoURL, branch, workDir, buildCmd string) (commitSHA string, logOutput string, err error) {
	if _, lookErr := exec.LookPath("git"); lookErr != nil {
		return "", "", fmt.Errorf("git binary not installed on host: %w", lookErr)
	}
	repoURL = strings.TrimSpace(repoURL)
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = "main"
	}
	if err := ValidateGitSource(repoURL, branch); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return "", "", err
	}

	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var logBuf bytes.Buffer
	gitDir := filepath.Join(workDir, ".git")
	if _, statErr := os.Stat(gitDir); statErr != nil {
		// Check whether workDir already contains files (e.g. default index.html); if so, init+fetch+checkout cleanly.
		entries, _ := os.ReadDir(workDir)
		if len(entries) == 0 {
			cmd := gitCommand(cctx, "clone", "--no-local", "--depth", "1", "--branch", branch, "--", repoURL, workDir)
			out, cErr := cmd.CombinedOutput()
			logBuf.Write(out)
			if cErr != nil {
				return "", logBuf.String(), fmt.Errorf("git clone failed: %w", cErr)
			}
		} else {
			for _, step := range [][]string{
				{"-C", workDir, "init"},
				{"-C", workDir, "remote", "add", "--", "origin", repoURL},
				{"-C", workDir, "fetch", "--depth", "1", "--", "origin", branch},
				{"-C", workDir, "checkout", "-f", "FETCH_HEAD"},
			} {
				cmd := gitCommand(cctx, step...)
				out, sErr := cmd.CombinedOutput()
				logBuf.Write(out)
				if sErr != nil {
					return "", logBuf.String(), fmt.Errorf("git %s failed: %w", step[2], sErr)
				}
			}
		}
	} else {
		if err := gitCommand(cctx, "-C", workDir, "remote", "set-url", "--", "origin", repoURL).Run(); err != nil {
			return "", logBuf.String(), err
		}
		cmd := gitCommand(cctx, "-C", workDir, "fetch", "--", "origin", branch)
		out, fErr := cmd.CombinedOutput()
		logBuf.Write(out)
		if fErr != nil {
			return "", logBuf.String(), fmt.Errorf("git fetch failed: %w", fErr)
		}
		rst := gitCommand(cctx, "-C", workDir, "reset", "--hard", "FETCH_HEAD")
		out2, rErr := rst.CombinedOutput()
		logBuf.Write(out2)
		if rErr != nil {
			return "", logBuf.String(), fmt.Errorf("git reset failed: %w", rErr)
		}
	}

	revOut, revErr := gitCommand(cctx, "-C", workDir, "rev-parse", "--short", "HEAD").Output()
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
