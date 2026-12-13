package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCatalogAllSHA256PinnedAndResolvable(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	if len(cat.Services) < 10 {
		t.Fatalf("expected >= 10 pinned services in catalog, got %d", len(cat.Services))
	}
	for name, svc := range cat.Services {
		if svc.Version == "" {
			t.Fatalf("service %s missing version", name)
		}
		for plat, art := range svc.Artifacts {
			if strings.Contains(art.SHA256, "pending") || len(art.SHA256) != 64 {
				t.Fatalf("service %s (%s) has unpinned or invalid sha256: %q", name, plat, art.SHA256)
			}
			if _, err := hex.DecodeString(art.SHA256); err != nil {
				t.Fatalf("service %s (%s) sha256 is not valid hex: %v", name, plat, err)
			}
		}
	}
	// Verify OS/arch lookup and "any" lookup both work
	for _, tc := range []struct{ svc, goos, goarch string }{
		{"caddy", "windows", "amd64"},
		{"caddy", "linux", "amd64"},
		{"caddy", "linux", "arm64"},
		{"mariadb", "windows", "amd64"},
		{"mariadb", "linux", "amd64"},
		{"phpmyadmin", "linux", "amd64"},
		{"roundcube", "windows", "amd64"},
		{"snappymail", "linux", "arm64"},
	} {
		art, ok := cat.Find(tc.svc, tc.goos, tc.goarch)
		if !ok || art.URL == "" {
			t.Fatalf("expected catalog lookup for %s (%s/%s) to succeed", tc.svc, tc.goos, tc.goarch)
		}
	}
}

func TestStackProfilesAndSHA256Verification(t *testing.T) {
	webComps, err := ProfileComponents("web")
	if err != nil || len(webComps) != 5 {
		t.Fatalf("unexpected web profile: %v %v", webComps, err)
	}
	fullComps, err := ProfileComponents("full")
	if err != nil || len(fullComps) < 8 {
		t.Fatalf("unexpected full profile: %v %v", fullComps, err)
	}
	if _, err := ProfileComponents("bogus"); err == nil {
		t.Fatal("expected error for invalid profile")
	}

	// Verify DownloadAndExtract enforces exact SHA-256
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("ok.txt")
	_, _ = f.Write([]byte("tulparos-stack-ok"))
	_ = zw.Close()
	sum := sha256.Sum256(buf.Bytes())
	goodHex := hex.EncodeToString(sum[:])

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	defer ts.Close()

	if _, _, err := DownloadAndExtract(context.Background(), ts.Client(), ts.URL+"/pkg.zip", strings.Repeat("0", 64), t.TempDir()); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
	if sha, n, err := DownloadAndExtract(context.Background(), ts.Client(), ts.URL+"/pkg.zip", goodHex, t.TempDir()); err != nil || sha != goodHex || n != 1 {
		t.Fatalf("expected verified extract, got sha=%s n=%d err=%v", sha, n, err)
	}
}
