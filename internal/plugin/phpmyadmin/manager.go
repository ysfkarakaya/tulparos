package phpmyadmin

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/installer"
)

const maxArchiveBytes = 80 << 20 // 80 MiB cap

// Status describes the local phpMyAdmin installation state.
type Status struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version"`
	License     string `json:"license"`
	InstallDir  string `json:"install_dir,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	InstalledAt string `json:"installed_at,omitempty"`
	DBHost      string `json:"db_host"`
	DBPort      string `json:"db_port"`
	ExternalURL string `json:"external_url,omitempty"`
	AutoHint    string `json:"auto_hint,omitempty"`
}

type installMeta struct {
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	InstalledAt string `json:"installed_at"`
}

// InstallDir returns the isolated Zero-Trace directory for phpMyAdmin.
func InstallDir(dataDir string) string {
	return filepath.Join(dataDir, "apps", "phpmyadmin")
}

// GetStatus inspects local phpMyAdmin installation state.
func GetStatus(dataDir, dbHost, dbPort, externalURL string) Status {
	st := Status{
		Version:     "5.2.3",
		License:     "GPL-2.0",
		DBHost:      dbHost,
		DBPort:      dbPort,
		ExternalURL: externalURL,
	}
	if cat, err := installer.LoadCatalog(); err == nil {
		if svc, ok := cat.Services["phpmyadmin"]; ok && svc.Version != "" {
			st.Version = svc.Version
		}
	}
	dir := InstallDir(dataDir)
	if raw, err := os.ReadFile(filepath.Join(dir, ".tulpar-pma.json")); err == nil {
		var m installMeta
		if json.Unmarshal(raw, &m) == nil {
			if _, statErr := os.Stat(filepath.Join(dir, "index.php")); statErr == nil {
				st.Installed = true
				st.InstallDir = dir
				st.SHA256 = m.SHA256
				st.InstalledAt = m.InstalledAt
				if m.Version != "" {
					st.Version = m.Version
				}
				st.AutoHint = "https://pma.<domain>"
			}
		}
	}
	return st
}

// Install downloads official phpMyAdmin (verified against catalog SHA-256 unless overrideURL is used for tests),
// extracts safely into <dataDir>/apps/phpmyadmin, and writes hardened config.inc.php.
func Install(ctx context.Context, dataDir, dbHost, dbPort, overrideURL string) (*Status, error) {
	if strings.TrimSpace(dbHost) == "" {
		dbHost = "127.0.0.1"
	}
	if strings.TrimSpace(dbPort) == "" {
		dbPort = "3306"
	}

	version := "5.2.3"
	dlURL := "https://files.phpmyadmin.net/phpMyAdmin/5.2.3/phpMyAdmin-5.2.3-all-languages.zip"
	expectedSHA := ""

	if cat, err := installer.LoadCatalog(); err == nil {
		if svc, ok := cat.Services["phpmyadmin"]; ok && svc.Version != "" {
			version = svc.Version
		}
		if art, ok := cat.Find("phpmyadmin", "", ""); ok {
			dlURL = art.URL
			expectedSHA = art.SHA256
		}
	}
	if strings.TrimSpace(overrideURL) != "" {
		dlURL = strings.TrimSpace(overrideURL)
		expectedSHA = "" // unit tests serve synthetic zip
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TulparOS-PMAInstaller/1.0")
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download phpMyAdmin failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download phpMyAdmin returned HTTP %d", resp.StatusCode)
	}

	tmpDir, err := os.MkdirTemp("", "tulpar-pma-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	zipPath := filepath.Join(tmpDir, "phpmyadmin.zip")
	outFile, err := os.Create(zipPath)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(outFile, h), io.LimitReader(resp.Body, maxArchiveBytes+1))
	_ = outFile.Close()
	if copyErr != nil {
		return nil, fmt.Errorf("read phpMyAdmin archive failed: %w", copyErr)
	}
	if written > maxArchiveBytes {
		return nil, errors.New("phpMyAdmin archive exceeds 80 MiB safety cap")
	}
	actualSHA := hex.EncodeToString(h.Sum(nil))
	if expectedSHA != "" && !strings.EqualFold(actualSHA, expectedSHA) {
		return nil, fmt.Errorf("phpMyAdmin SHA-256 mismatch: got %s, want %s", actualSHA, expectedSHA)
	}

	stageDir := filepath.Join(tmpDir, "extracted")
	if err := os.MkdirAll(stageDir, 0o750); err != nil {
		return nil, err
	}
	if err := extractZipSafe(zipPath, stageDir); err != nil {
		return nil, fmt.Errorf("extract phpMyAdmin failed: %w", err)
	}

	rootDir := stageDir
	if entries, err := os.ReadDir(stageDir); err == nil && len(entries) == 1 && entries[0].IsDir() {
		cand := filepath.Join(stageDir, entries[0].Name())
		if _, err := os.Stat(filepath.Join(cand, "index.php")); err == nil {
			rootDir = cand
		}
	}

	targetDir := InstallDir(dataDir)
	if err := os.MkdirAll(filepath.Dir(targetDir), 0o750); err != nil {
		return nil, err
	}
	_ = os.RemoveAll(targetDir)
	if err := copyDirSafe(rootDir, targetDir); err != nil {
		_ = os.RemoveAll(targetDir)
		return nil, fmt.Errorf("deploy phpMyAdmin files failed: %w", err)
	}

	if err := Configure(dataDir, dbHost, dbPort); err != nil {
		return nil, err
	}

	meta := installMeta{
		Version:     version,
		SHA256:      actualSHA,
		DownloadURL: dlURL,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(targetDir, ".tulpar-pma.json"), b, 0o640); err != nil {
		return nil, err
	}
	st := GetStatus(dataDir, dbHost, dbPort, "")
	return &st, nil
}

// Configure writes hardened config.inc.php with a 32-char blowfish_secret and MariaDB connection info.
func Configure(dataDir, dbHost, dbPort string) error {
	dir := InstallDir(dataDir)
	if _, err := os.Stat(dir); err != nil {
		return errors.New("phpMyAdmin is not installed")
	}
	_ = os.MkdirAll(filepath.Join(dir, "tmp"), 0o750)

	secretBytes := make([]byte, 16)
	_, _ = rand.Read(secretBytes)
	blowfish := hex.EncodeToString(secretBytes) // 32 ASCII chars required by phpMyAdmin

	hostEsc := strings.ReplaceAll(strings.ReplaceAll(dbHost, `\`, `\\`), `'`, `\'`)
	portEsc := strings.ReplaceAll(strings.ReplaceAll(dbPort, `\`, `\\`), `'`, `\'`)

	cfgPHP := fmt.Sprintf(`<?php
declare(strict_types=1);
// Auto-generated by TulparOS
$cfg['blowfish_secret'] = '%s';
$i = 1;
$cfg['Servers'][$i]['auth_type'] = 'cookie';
$cfg['Servers'][$i]['host'] = '%s';
$cfg['Servers'][$i]['port'] = '%s';
$cfg['Servers'][$i]['compress'] = false;
$cfg['Servers'][$i]['AllowNoPassword'] = false;
$cfg['DefaultLang'] = 'tr';
$cfg['TempDir'] = __DIR__ . '/tmp';
$cfg['SendErrorReports'] = 'never';
`, blowfish, hostEsc, portEsc)
	return os.WriteFile(filepath.Join(dir, "config.inc.php"), []byte(cfgPHP), 0o640)
}

// Uninstall removes local phpMyAdmin completely (Zero-Trace).
func Uninstall(dataDir string) error {
	return os.RemoveAll(InstallDir(dataDir))
}

func extractZipSafe(archivePath, destDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		target := filepath.Join(destDir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 64<<20))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func copyDirSafe(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()
		_, err = io.Copy(out, in)
		return err
	})
}
