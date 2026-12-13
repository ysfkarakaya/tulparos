package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

func TestParseSHA256SumsAndExpectedAsset(t *testing.T) {
	validHex := strings.Repeat("a", 64)
	otherHex := strings.Repeat("b", 64)
	body := "# TulparOS SHA256SUMS\n" +
		validHex + "  tulpar-linux-amd64.tar.gz\n" +
		otherHex + " *./tulpar-windows-amd64.exe\r\n"

	got, err := ParseSHA256Sums(body, "tulpar-linux-amd64.tar.gz")
	if err != nil || got != validHex {
		t.Fatalf("expected %s, got %s err=%v", validHex, got, err)
	}
	gotWin, err := ParseSHA256Sums(body, "tulpar-windows-amd64.exe")
	if err != nil || gotWin != otherHex {
		t.Fatalf("expected %s, got %s err=%v", otherHex, gotWin, err)
	}
	if _, err := ParseSHA256Sums(body, "missing.tar.gz"); err == nil {
		t.Fatalf("expected error for missing asset")
	}

	if name, err := ExpectedReleaseAssetName("linux", "arm64"); err != nil || name != "tulpar-linux-arm64.tar.gz" {
		t.Fatalf("unexpected linux/arm64 name=%s err=%v", name, err)
	}
	if _, err := ExpectedReleaseAssetName("plan9", "386"); err == nil {
		t.Fatalf("expected error for unsupported platform")
	}
}

func buildTestTarGz(t *testing.T, entryName string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name: entryName,
		Mode: 0o755,
		Size: int64(len(payload)),
	}); err != nil {
		t.Fatalf("tar header: %v", err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatalf("tar write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func TestUpdateFromLatestReleaseEndToEnd(t *testing.T) {
	newPayload := []byte("#!/bin/sh\necho tulpar v0.3.0\n")
	tarBytes := buildTestTarGz(t, "tulpar", newPayload)
	tarSum := sha256.Sum256(tarBytes)
	tarHex := hex.EncodeToString(tarSum[:])

	tamper := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ysfkarakaya/tulparos/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v0.3.0",
				"name":         "TulparOS v0.3.0",
				"html_url":     "https://github.com/ysfkarakaya/tulparos/releases/tag/v0.3.0",
				"published_at": "2026-12-13T12:00:00Z",
				"assets": []map[string]string{
					{"name": "tulpar-linux-amd64.tar.gz", "browser_download_url": srv.URL + "/dl/tulpar-linux-amd64.tar.gz"},
					{"name": "SHA256SUMS.txt", "browser_download_url": srv.URL + "/dl/SHA256SUMS.txt"},
				},
			})
		case "/dl/SHA256SUMS.txt":
			_, _ = w.Write([]byte(tarHex + "  tulpar-linux-amd64.tar.gz\n"))
		case "/dl/tulpar-linux-amd64.tar.gz":
			if tamper {
				_, _ = w.Write([]byte("corrupted-bytes"))
				return
			}
			_, _ = w.Write(tarBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	binPath := filepath.Join(root, "bin", BinaryName())
	if err := os.MkdirAll(filepath.Dir(binPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := NewManifest(root, "v0.2.0", 8443).Save(); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(osadapter.NewSandbox())

	// 1. Tampered asset must fail SHA-256 check and leave old binary intact
	tamper = true
	if _, err := mgr.UpdateFromLatestRelease(context.Background(), LatestReleaseUpdateOptions{
		RootDir:  root,
		APIBase:  srv.URL,
		RepoSlug: "ysfkarakaya/tulparos",
		GOOS:     "linux",
		GOARCH:   "amd64",
	}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error on tampered download, got: %v", err)
	}
	stillOld, _ := os.ReadFile(binPath)
	if string(stillOld) != "old-binary" {
		t.Fatalf("expected old binary untouched on failed checksum")
	}

	// 2. Clean asset must verify, extract, swap, and update manifest version
	tamper = false
	res, err := mgr.UpdateFromLatestRelease(context.Background(), LatestReleaseUpdateOptions{
		RootDir:  root,
		APIBase:  srv.URL,
		RepoSlug: "ysfkarakaya/tulparos",
		GOOS:     "linux",
		GOARCH:   "amd64",
	})
	if err != nil {
		t.Fatalf("expected release update success, got: %v", err)
	}
	if res.TagName != "v0.3.0" || res.AssetSHA256 != tarHex {
		t.Fatalf("unexpected release result: %+v", res)
	}
	gotBin, _ := os.ReadFile(binPath)
	if !bytes.Equal(gotBin, newPayload) {
		t.Fatalf("expected updated binary payload, got %q", string(gotBin))
	}
	mf, err := LoadManifest(root)
	if err != nil || mf.TulparVersion != "v0.3.0" {
		t.Fatalf("expected manifest updated to v0.3.0, got %+v err=%v", mf, err)
	}
}
