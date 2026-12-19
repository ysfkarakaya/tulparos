package filemgr

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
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

func isWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func resolveExistingBase(path string) (string, error) {
	cur := path
	var suffix []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return path, nil
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

// SafeJoin resolves relPath strictly inside rootDir and blocks both lexical path traversal
// and symlink escapes (including dangling symlinks pointing outside rootDir).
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

	if !isWithinRoot(absRoot, absTarget) {
		return "", errors.New("path traversal blocked")
	}

	realRoot, err := resolveExistingBase(absRoot)
	if err != nil {
		return "", err
	}

	// Walk every segment inside rootDir with Lstat so symlinks (including dangling ones)
	// cannot escape realRoot on read, write, upload, or archive extraction.
	if cleaned != "" && cleaned != "." {
		cur := absRoot
		for _, seg := range strings.Split(filepath.ToSlash(cleaned), "/") {
			if seg == "" || seg == "." {
				continue
			}
			cur = filepath.Join(cur, seg)
			info, lErr := os.Lstat(cur)
			if lErr != nil {
				if os.IsNotExist(lErr) {
					break
				}
				return "", lErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, rErr := filepath.EvalSymlinks(cur)
				if rErr != nil {
					return "", errors.New("symlink traversal blocked")
				}
				if !isWithinRoot(realRoot, resolved) {
					return "", errors.New("symlink traversal blocked")
				}
			}
		}
	}

	if resolvedTarget, rErr := filepath.EvalSymlinks(absTarget); rErr == nil {
		if !isWithinRoot(realRoot, resolvedTarget) {
			return "", errors.New("symlink traversal blocked")
		}
	} else if !os.IsNotExist(rErr) {
		return "", rErr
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
	_, err = replaceStream(target, strings.NewReader(content), 2<<20, int64(len(content)))
	return err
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
		if walkErr != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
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

// Unzip extracts a zip archive inside rootDir with Zip-Slip and symlink protection.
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
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		target, err := SafeJoin(destDir, f.Name)
		if err != nil {
			return fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		_, copyErr := replaceStream(target, rc, 50<<20, int64(f.UncompressedSize64))
		closeErr := rc.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
	}
	return nil
}

// Rename moves or renames a file or folder strictly inside rootDir.
func Rename(rootDir, fromRel, toRel string) error {
	src, err := SafeJoin(rootDir, fromRel)
	if err != nil {
		return err
	}
	dst, err := SafeJoin(rootDir, toRel)
	if err != nil {
		return err
	}
	absRoot, _ := filepath.Abs(rootDir)
	if src == absRoot || dst == absRoot {
		return errors.New("cannot rename or overwrite site root directory")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// Copy duplicates a file or directory recursively inside rootDir.
func Copy(rootDir, fromRel, toRel string) error {
	src, err := SafeJoin(rootDir, fromRel)
	if err != nil {
		return err
	}
	dst, err := SafeJoin(rootDir, toRel)
	if err != nil {
		return err
	}
	if src == dst {
		return errors.New("source and destination are identical")
	}
	if strings.HasPrefix(dst, src+string(os.PathSeparator)) {
		return errors.New("cannot copy a directory inside itself")
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("copying symlinks is not allowed")
	}
	if !info.IsDir() {
		return copySingleFile(src, dst)
	}
	return filepath.Walk(src, func(p string, st os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if st.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		return copySingleFile(p, target)
	})
}

func copySingleFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}

// ZipMultiple compresses one or more relative files/folders into destZipRel inside rootDir.
func ZipMultiple(rootDir string, sourceRels []string, destZipRel string) error {
	if len(sourceRels) == 0 {
		return errors.New("no paths selected to compress")
	}
	dst, err := SafeJoin(rootDir, destZipRel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	zf, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = zf.Close() }()

	zw := zip.NewWriter(zf)
	defer func() { _ = zw.Close() }()

	absDst, _ := filepath.Abs(dst)
	seen := map[string]bool{}

	for _, relPath := range sourceRels {
		src, sErr := SafeJoin(rootDir, relPath)
		if sErr != nil {
			return sErr
		}
		baseDir := filepath.Dir(src)
		err := filepath.Walk(src, func(p string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return walkErr
			}
			absP, _ := filepath.Abs(p)
			if absP == absDst {
				return nil
			}
			rel, err := filepath.Rel(baseDir, p)
			if err != nil {
				return err
			}
			zipName := filepath.ToSlash(rel)
			if seen[zipName] {
				return nil
			}
			seen[zipName] = true
			w, err := zw.Create(zipName)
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
		if err != nil {
			return err
		}
	}
	return nil
}

// ExtractArchive safely extracts .zip, .tar.gz, or .tgz archives with Zip-Slip & size protection.
func ExtractArchive(rootDir, archiveRel, destDirRel string) error {
	lower := strings.ToLower(strings.TrimSpace(archiveRel))
	if strings.HasSuffix(lower, ".zip") {
		return Unzip(rootDir, archiveRel, destDirRel)
	}
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		archPath, err := SafeJoin(rootDir, archiveRel)
		if err != nil {
			return err
		}
		destDir, err := SafeJoin(rootDir, destDirRel)
		if err != nil {
			return err
		}
		f, err := os.Open(archPath)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("invalid gzip archive: %w", err)
		}
		defer func() { _ = gz.Close() }()
		tr := tar.NewReader(gz)
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			target, err := SafeJoin(destDir, hdr.Name)
			if err != nil {
				return fmt.Errorf("tar-slip blocked: %s", hdr.Name)
			}
			switch hdr.Typeflag {
			case tar.TypeDir:
				if err := os.MkdirAll(target, 0o750); err != nil {
					return err
				}
			case tar.TypeReg:
				if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
					return err
				}
				if _, err := replaceStream(target, tr, 100<<20, hdr.Size); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return errors.New("unsupported archive format (use .zip, .tar.gz, or .tgz)")
}

// SaveUpload streams an uploaded file safely into rootDir/dirRel/filename up to maxBytes.
func SaveUpload(rootDir, dirRel, filename string, r io.Reader, maxBytes int64) (Entry, error) {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
	if base == "" || base == "." || base == ".." {
		return Entry{}, errors.New("invalid filename")
	}
	relPath := base
	if cleanDir := strings.Trim(strings.ReplaceAll(strings.TrimSpace(dirRel), "\\", "/"), "/"); cleanDir != "" {
		relPath = cleanDir + "/" + base
	}
	target, err := SafeJoin(rootDir, relPath)
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return Entry{}, err
	}
	if maxBytes <= 0 {
		maxBytes = 100 << 20
	}
	n, err := replaceStream(target, r, maxBytes, -1)
	if err != nil {
		return Entry{}, err
	}
	info, _ := os.Stat(target)
	absRoot, _ := filepath.Abs(rootDir)
	rel, _ := filepath.Rel(absRoot, target)
	mod := ""
	modeStr := "-rw-r-----"
	if info != nil {
		mod = info.ModTime().UTC().Format("2006-01-02T15:04:05Z")
		modeStr = info.Mode().String()
	}
	return Entry{
		Name:    base,
		Path:    filepath.ToSlash(rel),
		IsDir:   false,
		Size:    n,
		Mode:    modeStr,
		ModTime: mod,
	}, nil
}

// DirUsage calculates total size in bytes and file count under rootDir.
func DirUsage(rootDir string) (totalBytes int64, fileCount int) {
	_ = filepath.Walk(rootDir, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		totalBytes += info.Size()
		fileCount++
		return nil
	})
	return totalBytes, fileCount
}

// replaceStream publishes only complete files. A negative expected size means
// that the length is unknown until EOF (multipart uploads).
func replaceStream(target string, src io.Reader, limit, expected int64) (int64, error) {
	if expected > limit {
		return 0, fmt.Errorf("file exceeds %d byte limit", limit)
	}
	mode := os.FileMode(0o640)
	if st, err := os.Stat(target); err == nil {
		mode = st.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return 0, err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".tulpar-write-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(src, limit+1))
	if err == nil && (n > limit || expected >= 0 && n != expected) {
		err = fmt.Errorf("invalid file length %d (limit %d, expected %d)", n, limit, expected)
	}
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return 0, err
	}
	return n, os.Rename(f.Name(), target)
}
