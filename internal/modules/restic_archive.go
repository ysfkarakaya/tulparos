package modules

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func backupRepository(target string) string {
	if target == "local" {
		return strings.TrimSpace(os.Getenv("RESTIC_REPOSITORY"))
	}
	return strings.TrimSpace(os.Getenv("RESTIC_REPOSITORY_" + strings.ToUpper(target)))
}

func resticCommand(ctx context.Context, repo string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "restic", args...)
	cmd.Env = append(os.Environ(), "RESTIC_REPOSITORY="+repo)
	return cmd
}

func uploadArchive(ctx context.Context, repo, tag, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	cmd := resticCommand(ctx, repo, "backup", "--json", "--stdin", "--stdin-filename", "backup.zip", "--tag", tag)
	cmd.Stdin = io.TeeReader(f, hash)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("restic backup: %w", err)
	}
	var id string
	for _, line := range strings.Split(string(out), "\n") {
		var evt struct {
			Type string `json:"message_type"`
			ID   string `json:"snapshot_id"`
		}
		if json.Unmarshal([]byte(line), &evt) == nil && evt.Type == "summary" {
			id = evt.ID
		}
	}
	if len(id) < 64 {
		if !regexp.MustCompile("^[0-9a-f]{8,63}$").MatchString(id) {
			return "", errors.New("invalid restic backup ID")
		}
		data, e := resticCommand(ctx, repo, "snapshots", "--json", id).Output()
		var matches []struct {
			ID string `json:"id"`
		}
		if e != nil || json.Unmarshal(data, &matches) != nil || len(matches) != 1 || len(matches[0].ID) != 64 || !strings.HasPrefix(matches[0].ID, id) {
			return "", errors.New("cannot resolve unique restic snapshot")
		}
		id = matches[0].ID
	}
	_, err = verifyRemote(ctx, repo, id, fmt.Sprintf("%x", hash.Sum(nil)))
	return id, err
}

// Read back the archived payload, not just the snapshot metadata.
func verifyRemote(ctx context.Context, repo, id, expected string) (int64, error) {
	if repo == "" || !regexp.MustCompile("^[0-9a-f]{8,64}$").MatchString(id) {
		return 0, errors.New("missing repository or invalid restic snapshot ID")
	}
	f, err := os.CreateTemp("", "tulpar-verify-*.zip")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	hash := sha256.New()
	cmd := resticCommand(ctx, repo, "dump", id, "/backup.zip")
	cmd.Stdout = io.MultiWriter(f, hash)
	err = cmd.Run()
	closeErr := f.Close()
	if err != nil {
		return 0, fmt.Errorf("restic readback: %w", err)
	}
	if closeErr != nil {
		return 0, closeErr
	}
	if expected != "" && fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return 0, errors.New("restic archive checksum mismatch")
	}
	return verifyZipArchive(f.Name())
}
