package installer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

func TestV050ResticNormalizeKeepDataSitesAndARM64Catalog(t *testing.T) {
	root := t.TempDir()
	mgr := NewManager(osadapter.NewSandbox())

	// 1. Restic bootstrap normalizes versioned filename into <root>/bin/restic(.exe)
	resticDir := ComponentTargetDir(root, "restic")
	if err := os.MkdirAll(resticDir, 0o750); err != nil {
		t.Fatal(err)
	}
	extractedName := "restic_0.20.0_linux_amd64"
	wantBin := "restic"
	if runtime.GOOS == "windows" {
		extractedName = "restic_0.20.0_windows_amd64.exe"
		wantBin = "restic.exe"
	}
	if err := os.WriteFile(filepath.Join(resticDir, extractedName), []byte("fake-restic"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := mgr.BootstrapStackComponent(context.Background(), nil, root, "restic", false, false, false)
	if err != nil {
		t.Fatalf("restic bootstrap failed: %v", err)
	}
	wantPath := filepath.Join(root, "bin", wantBin)
	if res.BinaryPath != wantPath {
		t.Fatalf("expected normalized restic at %s, got %s", wantPath, res.BinaryPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("normalized restic missing: %v", err)
	}

	// 2. Uninstall --keep-data preserves live sites under <root>/data/sites
	srcBin := filepath.Join(t.TempDir(), "tulpar-src")
	if err := os.WriteFile(srcBin, []byte("tulpar-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	installRoot := filepath.Join(t.TempDir(), "tulparos")
	if _, err := mgr.Install(context.Background(), InstallOptions{
		RootDir: installRoot, PanelPort: 8443, SourceBinary: srcBin, RegisterService: true, AddFirewall: true,
	}); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	liveSiteFile := filepath.Join(installRoot, "data", "sites", "customer.test", "index.php")
	if err := os.MkdirAll(filepath.Dir(liveSiteFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(liveSiteFile, []byte("<?php echo 'live'; ?>"), 0o640); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(t.TempDir(), "kept-backup")
	if _, err := mgr.Uninstall(context.Background(), UninstallOptions{
		RootDir: installRoot, KeepData: true, BackupDir: backupDir,
	}); err != nil {
		t.Fatalf("uninstall keep-data failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "sites", "customer.test", "index.php")); err != nil {
		t.Fatalf("expected live data/sites file preserved in backupDir/sites: %v", err)
	}

	// 3. Verify linux/arm64 catalog entries exist with real 64-char SHA-256 digests
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	for _, comp := range []string{"caddy", "coredns", "restic", "sftpgo", "stalwart", "cloudflared", "php", "phpmyadmin", "roundcube", "snappymail"} {
		art, ok := cat.Find(comp, "linux", "arm64")
		if !ok {
			t.Fatalf("missing linux/arm64 catalog artifact for %s", comp)
		}
		if len(art.SHA256) != 64 || art.SHA256 == "pending-release-pin" {
			t.Fatalf("invalid sha256 for %s linux/arm64: %q", comp, art.SHA256)
		}
	}
}
