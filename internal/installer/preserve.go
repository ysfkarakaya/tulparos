package installer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func externalTarget(root, target string) (string, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if target == "" {
		target = root + "-Backup-" + time.Now().Format("20060102-150405.000000000")
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return "", fmt.Errorf("provide an existing independent parent directory: %w", err)
	}
	target = filepath.Join(parent, filepath.Base(target))
	if rel, err := filepath.Rel(root, target); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("backup destination inside installation")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return "", errors.New("backup directory must be new")
	}
	return target, nil
}

func (m *Manager) preserveInstallation(ctx context.Context, root, target string, mf *Manifest) (saved string, failure error) {
	dest, err := externalTarget(root, target)
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".tulpar-preserve-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	states, err := m.adapter.ListServices(ctx)
	if err != nil {
		return "", err
	}
	running := map[string]bool{}
	for _, st := range states {
		running[st.Name] = st.Status == "running"
	}
	var stopped []string
	defer func() {
		if failure != nil {
			for i := len(stopped) - 1; i >= 0; i-- {
				failure = errors.Join(failure, m.adapter.StartService(context.WithoutCancel(ctx), stopped[i]))
			}
		}
	}()
	for i := len(mf.Services) - 1; i >= 0; i-- {
		name := mf.Services[i]
		if running[name] && m.adapter.Mode() != "sandbox" {
			if err := m.adapter.StopService(ctx, name); err != nil {
				return "", err
			}
			stopped = append(stopped, name)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "data", "tulpar.db")); err == nil {
		if key, err := os.Stat(filepath.Join(root, "data", "master.key")); err != nil || !key.Mode().IsRegular() || key.Size() == 0 {
			return "", errors.New("missing vault key for panel database")
		}
	}
	for _, dir := range []string{"data", "config", "sites", "plugins", "runtimes"} {
		src := filepath.Join(root, dir)
		err = filepath.Walk(src, func(path string, fi os.FileInfo, e error) error {
			if e != nil {
				if path == src && os.IsNotExist(e) && dir != "data" && dir != "config" {
					return nil
				}
				return e
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			dst := filepath.Join(tmp, rel)
			if fi.IsDir() {
				return os.MkdirAll(dst, 0700)
			}
			if !fi.Mode().IsRegular() {
				return fmt.Errorf("cannot preserve special file %s", rel)
			}
			if err := copyFile(path, dst, fi.Mode().Perm()); err != nil {
				return err
			}
			sum, err := ComputeSHA256(path)
			if err != nil {
				return err
			}
			return VerifySHA256(dst, sum)
		})
		if err != nil {
			return "", err
		}
	}
	if entries, err := os.ReadDir(filepath.Join(tmp, "sites")); err == nil && len(entries) == 0 {
		if err := copyDirIfExists(filepath.Join(tmp, "data", "sites"), filepath.Join(tmp, "sites")); err != nil {
			return "", err
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}
