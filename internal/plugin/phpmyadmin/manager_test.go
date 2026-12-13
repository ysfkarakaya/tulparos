package phpmyadmin

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhpMyAdminInstallConfigureAndUninstall(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("phpMyAdmin-5.2.3-all-languages/index.php")
	_, _ = f.Write([]byte("<?php echo 'phpMyAdmin OK'; ?>"))
	_ = zw.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	defer ts.Close()

	dataDir := t.TempDir()
	st, err := Install(context.Background(), dataDir, "127.0.0.1", "3306", ts.URL+"/pma.zip")
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if !st.Installed || st.SHA256 == "" {
		t.Fatalf("expected installed status with sha256, got: %+v", st)
	}
	cfgBytes, err := os.ReadFile(filepath.Join(InstallDir(dataDir), "config.inc.php"))
	if err != nil || !strings.Contains(string(cfgBytes), "blowfish_secret") || !strings.Contains(string(cfgBytes), "'127.0.0.1'") {
		t.Fatalf("invalid config.inc.php: %v %s", err, string(cfgBytes))
	}
	if err := Uninstall(dataDir); err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if GetStatus(dataDir, "127.0.0.1", "3306", "").Installed {
		t.Fatal("expected Installed=false after Uninstall")
	}
}
