package modules

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Serialize publishes for the same site, including manual and webhook runs.
var publishing sync.Map

func RunRealGitDeploy(ctx context.Context, repoURL, branch, workDir, buildCmd string) (string, string, error) {
	return publishGit(ctx, repoURL, branch, workDir, buildCmd, nil)
}

type releaseRecorder func(old, before, after, sha string) error

func publishGit(ctx context.Context, repoURL, branch, workDir, buildCmd string, record releaseRecorder) (string, string, error) {
	if workDir == "" {
		return "", "", errors.New("missing deployment directory")
	}
	dir, err := filepath.Abs(workDir)
	if err != nil || dir == filepath.Dir(dir) {
		return "", "", errors.New("invalid deployment directory")
	}
	if err = os.MkdirAll(dir, 0750); err != nil {
		return "", "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", "", errors.New("deployment requires a regular directory")
	}
	key, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", err
	}
	if _, running := publishing.LoadOrStore(key, true); running {
		return "", "", errors.New("deployment in progress")
	}
	defer publishing.Delete(key)
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".tulpar-build-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(stage)
	if err = os.Chmod(stage, info.Mode().Perm()); err != nil {
		return "", "", err
	}
	before, err := releaseTree(ctx, dir, stage)
	if err != nil {
		return "", "", err
	}
	sha, log, err := buildRelease(ctx, repoURL, branch, stage, buildCmd)
	if err != nil {
		return "", log + "\nBuild failed. Previous release retained.", err
	}
	if sha == "" {
		return "", log, errors.New("missing release commit")
	}
	if candidate, e := os.Lstat(stage); e != nil || !candidate.IsDir() {
		return "", log, errors.New("invalid build output")
	}
	candidateHash, err := releaseTree(ctx, stage, "")
	if err != nil {
		return "", log, err
	}
	after, err := releaseTree(ctx, dir, "")
	if err != nil {
		return "", log, err
	}
	if before != after {
		return "", log, errors.New("site changed during build, publication cancelled")
	}
	if err = ctx.Err(); err != nil {
		return "", log, err
	}
	previous, err := os.MkdirTemp(filepath.Dir(dir), ".tulpar-previous-*")
	if err != nil {
		return "", log, err
	}
	old := filepath.Join(previous, "site")
	if err = os.Rename(dir, old); err != nil {
		_ = os.Remove(previous)
		return "", log, err
	}
	if err = os.Rename(stage, dir); err != nil {
		if reverted := os.Rename(old, dir); reverted != nil {
			return "", log, fmt.Errorf("publication failed (%v), previous release at %s: %w", err, old, reverted)
		}
		_ = os.Remove(previous)
		return "", log + "\nPrevious release restored.", err
	}
	if record != nil {
		if e := record(old, before, candidateHash, sha); e != nil {
			// Do not remove the candidate when reverting a failed metadata update.
			rejected := filepath.Join(previous, "unregistered")
			if moveErr := os.Rename(dir, rejected); moveErr != nil {
				return "", log, errors.Join(e, moveErr)
			}
			return "", log, errors.Join(e, os.Rename(old, dir))
		}
	}
	// Never purge previous site data implicitly.
	if children, e := os.ReadDir(old); e == nil && len(children) == 0 {
		_ = os.Remove(old)
		_ = os.Remove(previous)
	} else {
		log += "\nPrevious release: " + old
	}
	return sha, log, nil
}

// Copy only regular files and directories, and detect edits made during a build.
func releaseTree(ctx context.Context, src, dest string) (string, error) {
	hash := sha256.New()
	err := filepath.WalkDir(src, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		meta, err := e.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%q:%d:", rel, meta.Mode())
		target := filepath.Join(dest, rel)
		if e.IsDir() {
			if dest != "" && rel != "." {
				return os.Mkdir(target, meta.Mode().Perm())
			}
			return nil
		}
		if !meta.Mode().IsRegular() {
			return errors.New("deployment requires regular files and directories")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		content := sha256.New()
		var out io.Writer = content
		var copyFile *os.File
		if dest != "" {
			copyFile, err = os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, meta.Mode().Perm())
			if err != nil {
				return err
			}
			out = io.MultiWriter(content, copyFile)
		}
		_, err = io.Copy(out, f)
		if copyFile != nil {
			err = errors.Join(err, copyFile.Close())
		}
		hash.Write(content.Sum(nil))
		return err
	})
	return fmt.Sprintf("%x", hash.Sum(nil)), err
}

func (h *HostingService) recordGitRelease(ctx context.Context, domain, id string) releaseRecorder {
	return func(old, before, after, sha string) error {
		tx, err := h.store.Writer.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "DELETE FROM git_releases WHERE domain_id=?", domain); err != nil {
			return err
		}
		entries, err := os.ReadDir(old)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			previous := ""
			if git, e := os.Stat(filepath.Join(old, ".git")); e == nil && git.IsDir() {
				raw, e := exec.CommandContext(ctx, "git", "-C", old, "rev-parse", "--short", "HEAD").Output()
				if e == nil {
					previous = strings.TrimSpace(string(raw))
				}
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO git_releases(domain_id,deploy_id,previous_dir,previous_hash,current_hash,previous_commit,version) VALUES(?,?,?,?,?,?,?)", domain, id, old, before, after, previous, rand.Text()); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE git_deploys SET last_commit=? WHERE id=?", sha, id)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
}

func (h *HostingService) RollbackGit(ctx context.Context, id, version string) error {
	var live, old, before, after, commit, current string
	err := h.store.Reader.QueryRowContext(ctx, `SELECT d.document_root,r.previous_dir,r.previous_hash,r.current_hash,r.previous_commit,g.last_commit FROM git_releases r JOIN domains d ON d.id=r.domain_id JOIN git_deploys g ON g.id=r.deploy_id AND g.domain_id=d.id WHERE r.deploy_id=? AND r.version=?`, id, version).Scan(&live, &old, &before, &after, &commit, &current)
	if err != nil {
		return errors.New("release unavailable or expired")
	}
	live, err = filepath.Abs(live)
	if err != nil || filepath.Dir(filepath.Dir(old)) != filepath.Dir(live) || !strings.HasPrefix(filepath.Base(filepath.Dir(old)), ".tulpar-previous-") || filepath.Base(old) != "site" {
		return errors.New("invalid release location")
	}
	key, err := filepath.EvalSymlinks(live)
	if err != nil {
		return err
	}
	if _, busy := publishing.LoadOrStore(key, true); busy {
		return errors.New("publication in progress")
	}
	defer publishing.Delete(key)
	for _, path := range []string{live, old, filepath.Dir(old)} {
		if info, e := os.Lstat(path); e != nil || !info.IsDir() {
			return errors.New("invalid release directory")
		}
	}
	if fingerprint, e := releaseTree(ctx, live, ""); e != nil || fingerprint != after {
		return errors.New("live directory changed")
	}
	if fingerprint, e := releaseTree(ctx, old, ""); e != nil || fingerprint != before {
		return errors.New("previous directory changed")
	}
	tx, err := h.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE git_releases SET version=?,previous_hash=?,current_hash=?,previous_commit=? WHERE deploy_id=? AND version=?", rand.Text(), after, before, current, id, version)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errors.New("release expired")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE git_deploys SET last_commit=?,last_status='rolled_back',last_deployed_at=CURRENT_TIMESTAMP,last_log='Previous release restored' WHERE id=?", commit, id); err != nil {
		return err
	}
	if err = swapRelease(live, old); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return errors.Join(err, swapRelease(live, old))
	}
	return nil
}

func swapRelease(live, old string) error {
	temp := filepath.Join(filepath.Dir(old), "swap-"+rand.Text())
	if err := os.Rename(live, temp); err != nil {
		return err
	}
	if err := os.Rename(old, live); err != nil {
		return errors.Join(err, os.Rename(temp, live))
	}
	if err := os.Rename(temp, old); err != nil {
		if undo := os.Rename(live, old); undo != nil {
			return errors.Join(err, undo)
		}
		return errors.Join(err, os.Rename(temp, live))
	}
	return nil
}
