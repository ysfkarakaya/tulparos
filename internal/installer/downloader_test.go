package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadAndExtractSHA256Verification(t *testing.T) {
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	fw, _ := zw.Create("bin/service.exe")
	_, _ = fw.Write([]byte("tulpar-portable-binary"))
	_ = zw.Close()
	payload := zbuf.Bytes()
	sum := sha256.Sum256(payload)
	validHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	// Bad SHA-256 must be rejected
	if _, _, err := DownloadAndExtract(context.Background(), srv.Client(), srv.URL+"/caddy.zip", "0000badhash", t.TempDir()); err == nil {
		t.Fatalf("expected SHA-256 mismatch error")
	}

	// Valid SHA-256 extracts cleanly
	dest := t.TempDir()
	gotSHA, n, err := DownloadAndExtract(context.Background(), srv.Client(), srv.URL+"/caddy.zip", validHex, dest)
	if err != nil || gotSHA != validHex || n != 1 {
		t.Fatalf("expected valid extract: sha=%s n=%d err=%v", gotSHA, n, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "bin", "service.exe")); err != nil {
		t.Fatalf("extracted binary missing: %v", err)
	}
}
