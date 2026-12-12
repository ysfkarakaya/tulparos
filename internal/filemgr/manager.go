package filemgr

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry represents a file or directory inside a domain's document root.
type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime string `json:"mod_time"`
}

// SafeJoin resolves relPath strictly inside rootDir and blocks any Path Traversal escape (plan.md §11.2).
func SafeJoin(rootDir, relPath string) (string, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	cleaned := filepath.Clean("/" + strings.ReplaceAll(relPath, "\\", "/"))
	cleaned = strings.TrimPrefix(cleaned, string(os.PathSeparator))
	cleaned = strings.TrimPrefix(cleaned, "/")

	target := filepath.Join(absRoot, cleaned)
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}

	rootPrefix := absRoot
	if !strings.HasSuffix(rootPrefix, string(os.PathSeparator)) {
		rootPrefix += string(os.PathSeparator)
	}
	if absTarget != absRoot && !strings.HasPrefix(absTarget, rootPrefix) {
		return "", errors.New("path traversal blocked")
	}
	return absTarget, nil
}

// List returns sorted directories and files under rootDir/relPath.
func List(rootDir, relPath string) ([]Entry, error) {
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(target, 0o750); err != nil {
		return nil, err
	}

	items, err := os.ReadDir(target)
	if err != nil {
		return nil, err
	}

	absRoot, _ := filepath.Abs(rootDir)
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		info, err := it.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(target, it.Name())
		rel, _ := filepath.Rel(absRoot, full)
		out = append(out, Entry{
			Name:    it.Name(),
			Path:    filepath.ToSlash(rel),
			IsDir:   it.IsDir(),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime().UTC().Format("2006-01-02T15:04:05Z"),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ReadFile reads a text file (capped at 2 MB for safe web editing).
func ReadFile(rootDir, relPath string) (string, error) {
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("cannot read a directory as text")
	}
	if info.Size() > 2*1024*1024 {
		return "", errors.New("file exceeds 2 MB web editor limit")
	}
	b, err := os.ReadFile(target)
	return string(b), err
}

// WriteFile writes content to rootDir/relPath safely.
func WriteFile(rootDir, relPath, content string) error {
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	return os.WriteFile(target, []byte(content), 0o640)
}

// Mkdir creates a directory inside rootDir.
func Mkdir(rootDir, relPath string) error {
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return err
	}
	return os.MkdirAll(target, 0o750)
}

// Delete removes a file or directory inside rootDir (refuses deleting rootDir itself).
func Delete(rootDir, relPath string) error {
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return err
	}
	absRoot, _ := filepath.Abs(rootDir)
	if target == absRoot {
		return errors.New("refusing to delete site root directory")
	}
	return os.RemoveAll(target)
}

// Zip compresses a relative file or folder into destZipRel inside rootDir.
func Zip(rootDir, sourceRel, destZipRel string) error {
	src, err := SafeJoin(rootDir, sourceRel)
	if err != nil {
		return err
	}
	dst, err := SafeJoin(rootDir, destZipRel)
	if err != nil {
		return err
	}

	zf, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = zf.Close() }()

	zw := zip.NewWriter(zf)
	defer func() { _ = zw.Close() }()

	baseDir := filepath.Dir(src)
	return filepath.Walk(src, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(baseDir, p)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, in)
		_ = in.Close()
		return copyErr
	})
}

// Unzip extracts a zip archive inside rootDir with Zip-Slip protection.
func Unzip(rootDir, zipRel, destDirRel string) error {
	zipPath, err := SafeJoin(rootDir, zipRel)
	if err != nil {
		return err
	}
	destDir, err := SafeJoin(rootDir, destDirRel)
	if err != nil {
		return err
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()

	for _, f := range zr.File {
		target, err := SafeJoin(destDir, f.Name)
		if err != nil {
			return fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o750)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o750)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 50*1024*1024))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}
