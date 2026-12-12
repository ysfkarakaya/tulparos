package modules

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRealGitDeploy(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	tmp := t.TempDir()
	srcRepo := filepath.Join(tmp, "origin")
	_ = os.MkdirAll(srcRepo, 0o750)

	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}

	run(srcRepo, "init", "-b", "main")
	run(srcRepo, "config", "user.email", "ci@tulpar.test")
	run(srcRepo, "config", "user.name", "TulparCI")
	_ = os.WriteFile(filepath.Join(srcRepo, "index.html"), []byte("<h1>v1</h1>"), 0o640)
	run(srcRepo, "add", ".")
	run(srcRepo, "commit", "-m", "initial")

	deployDir := filepath.Join(tmp, "site")
	sha, logOut, err := RunRealGitDeploy(context.Background(), srcRepo, "main", deployDir, "echo build-ok")
	if err != nil || sha == "" {
		t.Fatalf("RunRealGitDeploy failed: sha=%q err=%v log=%s", sha, err, logOut)
	}
	if _, err := os.Stat(filepath.Join(deployDir, "index.html")); err != nil {
		t.Fatalf("deployed file missing: %v", err)
	}

	// Second call fetches & resets cleanly
	_ = os.WriteFile(filepath.Join(srcRepo, "index.html"), []byte("<h1>v2</h1>"), 0o640)
	run(srcRepo, "add", ".")
	run(srcRepo, "commit", "-m", "v2")

	sha2, _, err := RunRealGitDeploy(context.Background(), srcRepo, "main", deployDir, "")
	if err != nil || sha2 == "" || sha2 == sha {
		t.Fatalf("second deploy failed or unchanged: sha1=%s sha2=%s err=%v", sha, sha2, err)
	}

	if err = os.WriteFile(filepath.Join(srcRepo, "index.html"), []byte("v3"), 0640); err != nil {
		t.Fatal(err)
	}
	run(srcRepo, "add", ".")
	run(srcRepo, "commit", "-m", "v3")
	if _, _, err = RunRealGitDeploy(t.Context(), srcRepo, "main", deployDir, "echo broken > index.html && exit 1"); err == nil {
		t.Fatal("failed build published")
	}
	got, err := os.ReadFile(filepath.Join(deployDir, "index.html"))
	if err != nil || string(got) != "<h1>v2</h1>" {
		t.Fatal("working release changed")
	}
	published, err := exec.Command("git", "-C", deployDir, "rev-parse", "--short", "HEAD").Output()
	if err != nil || strings.TrimSpace(string(published)) != sha2 {
		t.Fatal("HEAD changed on failure")
	}
	if _, _, err = RunRealGitDeploy(t.Context(), srcRepo, "main", deployDir, ""); err != nil {
		t.Fatal(err)
	}
	history, err := filepath.Glob(filepath.Join(tmp, ".tulpar-previous-*", "site", "index.html"))
	if err != nil || len(history) != 2 {
		t.Fatal("missing prior releases", history)
	}
}
