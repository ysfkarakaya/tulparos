package modules

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

type RestoreOptions struct {
	Mode  string   `json:"mode"`
	Paths []string `json:"paths"`
}
type BackupEntry struct {
	Path   string `json:"path"`
	Size   uint64 `json:"size"`
	Exists bool   `json:"exists"`
}

// Local ZIPs and Restic copies share the same verified reader.
func (h *HostingService) openSiteArchive(ctx context.Context, id string) (*zip.ReadCloser, func(), error) {
	var file, engine, target, snapshot, domain string
	err := h.store.Reader.QueryRowContext(ctx, `SELECT archive_path,engine,target,snapshot_id,coalesce(domain_id,'') FROM backups WHERE id=? AND status='completed'`, id).Scan(&file, &engine, &target, &snapshot, &domain)
	if err != nil {
		return nil, nil, errors.New("backup unavailable")
	}
	if domain == "" {
		return nil, nil, errors.New("panel archives cannot be restored into a single domain")
	}
	remove := func() {}
	if engine == "restic" {
		repo := backupRepository(target)
		if repo == "" || snapshot == "" {
			return nil, nil, errors.New("restic repository or snapshot ID missing")
		}
		tmp, e := os.CreateTemp("", "tulpar-read-*.zip")
		if e != nil {
			return nil, nil, e
		}
		file = tmp.Name()
		remove = func() { _ = os.Remove(file) }
		cmd := resticCommand(ctx, repo, "dump", snapshot, "/backup.zip")
		cmd.Stdout = tmp
		runErr := cmd.Run()
		closeErr := tmp.Close()
		if err = errors.Join(runErr, closeErr); err != nil {
			remove()
			return nil, nil, err
		}
	}
	if _, err = verifyZipArchive(file); err != nil {
		remove()
		return nil, nil, fmt.Errorf("archive verification: %w", err)
	}
	zr, err := zip.OpenReader(file)
	if err != nil {
		remove()
		return nil, nil, err
	}
	return zr, func() { _ = zr.Close(); remove() }, nil
}

func selectEntries(files []*zip.File, opts RestoreOptions) ([]*zip.File, bool, error) {
	wanted := map[string]bool{}
	if opts.Mode == "selected" {
		if len(opts.Paths) == 0 {
			return nil, false, errors.New("select at least one entry")
		}
		for _, p := range opts.Paths {
			wanted[p] = false
		}
	} else if opts.Paths != nil || opts.Mode != "" && opts.Mode != "all" && opts.Mode != "files" && opts.Mode != "database" {
		return nil, false, errors.New("invalid restore options")
	}
	var selected []*zip.File
	hasFiles := false
	seen := map[string]bool{}
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || seen[name] || !f.Mode().IsRegular() {
			return nil, false, errors.New("invalid or duplicate archive entry")
		}
		seen[name] = true
		site := strings.HasPrefix(name, "files/")
		dump := strings.HasPrefix(name, "databases/") && (strings.HasSuffix(strings.ToLower(name), ".sql") || strings.HasSuffix(name, ".pgdump"))
		if !site && !dump {
			continue
		}
		if opts.Mode == "files" && !site || opts.Mode == "database" && !dump {
			continue
		}
		if opts.Mode == "selected" {
			matched := false
			if _, ok := wanted[name]; ok {
				wanted[name] = true
				matched = true
			}
			for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
				if _, ok := wanted[dir+"/"]; ok {
					wanted[dir+"/"] = true
					matched = true
				}
			}
			if !matched {
				continue
			}
		}
		selected = append(selected, f)
		hasFiles = hasFiles || site
	}
	for _, ok := range wanted {
		if !ok {
			return nil, false, errors.New("selection includes missing entries")
		}
	}
	if len(selected) == 0 {
		return nil, false, errors.New("no matching files or SQL dumps")
	}
	return selected, hasFiles, nil
}

func (h *HostingService) InspectBackup(ctx context.Context, id string, d *core.Domain) ([]BackupEntry, error) {
	zr, closeArchive, err := h.openSiteArchive(ctx, id)
	if err != nil {
		return nil, err
	}
	defer closeArchive()
	files, _, err := selectEntries(zr.File, RestoreOptions{})
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(d.DocumentRoot)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if root != nil {
		defer root.Close()
	}
	entries := make([]BackupEntry, 0, len(files))
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		entry := BackupEntry{Path: f.Name, Size: f.UncompressedSize64}
		if rel, ok := strings.CutPrefix(f.Name, "files/"); ok && root != nil {
			_, statErr := root.Lstat(filepath.FromSlash(rel))
			if statErr != nil && !os.IsNotExist(statErr) {
				return nil, statErr
			}
			entry.Exists = statErr == nil
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Stage each file beside its destination. A failed copy cannot truncate the live file.
func restoreFile(root *os.Root, f *zip.File) error {
	rel := filepath.FromSlash(strings.TrimPrefix(f.Name, "files/"))
	return extractBackupFile(root, f, rel)
}

func extractBackupFile(root *os.Root, f *zip.File, rel string) error {
	dir := filepath.Dir(rel)
	if err := root.MkdirAll(dir, 0750); err != nil {
		return err
	}
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := filepath.Join(dir, ".restore-"+rand.Text())
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = io.Copy(out, src)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, rel)
}
