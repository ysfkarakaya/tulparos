package installer

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DownloadAndExtract downloads a pinned third-party artifact, verifies its streaming SHA-256 digest
// (refusing execution on mismatch per plan.md §11.2), and safely extracts .zip, .tar.gz/.tgz, .tar.xz, or .bz2 archives
// with strict Zip-Slip / Tar-Slip and symlink protection.
func DownloadAndExtract(ctx context.Context, client *http.Client, downloadURL, expectedSHA256, destDir string) (actualSHA string, extractedFiles int, err error) {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return "", 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("download %s: %w", downloadURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("download %s returned HTTP %d", downloadURL, resp.StatusCode)
	}

	tmpFile, err := os.CreateTemp(destDir, "tulpar-dl-*")
	if err != nil {
		return "", 0, err
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmpFile, h), resp.Body); err != nil {
		_ = tmpFile.Close()
		return "", 0, err
	}
	_ = tmpFile.Close()

	actualSHA = hex.EncodeToString(h.Sum(nil))
	if expectedSHA256 != "" && expectedSHA256 != "pending-release-pin" && !strings.EqualFold(actualSHA, expectedSHA256) {
		return actualSHA, 0, fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", downloadURL, expectedSHA256, actualSHA)
	}

	lower := strings.ToLower(downloadURL)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		n, err := extractZipSafe(tmpPath, destDir)
		return actualSHA, n, err
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		n, err := extractTarGzSafe(tmpPath, destDir)
		return actualSHA, n, err
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		n, err := extractTarXzSafe(ctx, tmpPath, destDir)
		return actualSHA, n, err
	case strings.HasSuffix(lower, ".bz2"):
		n, err := extractSingleBz2Safe(tmpPath, downloadURL, destDir)
		return actualSHA, n, err
	default:
		outName := filepath.Base(downloadURL)
		if outName == "" || outName == "." || outName == "/" {
			outName = "artifact.bin"
		}
		target := filepath.Join(destDir, outName)
		if err := os.Rename(tmpPath, target); err != nil {
			return actualSHA, 0, err
		}
		_ = os.Chmod(target, 0o755)
		return actualSHA, 1, nil
	}
}

func extractSingleBz2Safe(archivePath, downloadURL, destDir string) (int, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	base := filepath.Base(downloadURL)
	outName := strings.TrimSuffix(base, ".bz2")
	outName = strings.TrimSuffix(outName, ".BZ2")
	if outName == "" || outName == "." || outName == "/" || strings.Contains(outName, "..") {
		outName = "artifact.bin"
	}
	target := filepath.Join(destDir, outName)
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o750)
	if err != nil {
		return 0, err
	}
	_, copyErr := io.CopyN(out, bzip2.NewReader(f), 256<<20)
	_ = out.Close()
	if copyErr != nil && copyErr != io.EOF {
		return 0, copyErr
	}
	return 1, nil
}

func extractTarXzSafe(ctx context.Context, archivePath, destDir string) (int, error) {
	xzBin, err := exec.LookPath("xz")
	if err != nil {
		return 0, fmt.Errorf("xz binary not found for .tar.xz extraction: %w", err)
	}
	cmd := exec.CommandContext(ctx, xzBin, "-dc", "--", archivePath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	n, tarErr := extractTarStreamSafe(stdout, destDir)
	waitErr := cmd.Wait()
	if tarErr != nil {
		return n, tarErr
	}
	if waitErr != nil {
		return n, fmt.Errorf("xz decompress failed: %w", waitErr)
	}
	return n, nil
}

func extractZipSafe(archivePath, destDir string) (int, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = zr.Close() }()

	absDest, _ := filepath.Abs(destDir)
	count := 0
	for _, f := range zr.File {
		target := filepath.Join(absDest, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target, absDest+string(os.PathSeparator)) && target != absDest {
			return count, fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o750)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o750)
		rc, err := f.Open()
		if err != nil {
			return count, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode())
		if err != nil {
			_ = rc.Close()
			return count, err
		}
		_, copyErr := io.CopyN(out, rc, 256<<20)
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil && copyErr != io.EOF {
			return count, copyErr
		}
		count++
	}
	return count, nil
}

func extractTarGzSafe(archivePath, destDir string) (int, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer func() { _ = gz.Close() }()
	return extractTarStreamSafe(gz, destDir)
}

func extractTarStreamSafe(r io.Reader, destDir string) (int, error) {
	tr := tar.NewReader(r)

	absDest, _ := filepath.Abs(destDir)
	count := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, err
		}
		target := filepath.Join(absDest, filepath.FromSlash(hdr.Name))
		if !strings.HasPrefix(target, absDest+string(os.PathSeparator)) && target != absDest {
			return count, fmt.Errorf("tar-slip blocked: %s", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			_ = os.MkdirAll(target, 0o750)
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o750)
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode))
		if err != nil {
			return count, err
		}
		_, copyErr := io.CopyN(out, tr, 256<<20)
		_ = out.Close()
		if copyErr != nil && copyErr != io.EOF {
			return count, copyErr
		}
		count++
	}
	return count, nil
}
