package webstack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

func TestSiteRouterPhpmyadminPathRouting(t *testing.T) {
	pmaDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pmaDir, "index.php"), []byte("<?php echo 'pma'; ?>"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pmaDir, "themes.css"), []byte("body{color:#fff}"), 0o640); err != nil {
		t.Fatal(err)
	}

	router := NewSiteRouter(func(context.Context) ([]core.Domain, error) {
		return []core.Domain{}, nil
	}, t.TempDir())
	router.SetPMARootLookup(func(context.Context) (string, bool) {
		return pmaDir, true
	})

	// 1. /phpmyadmin (no trailing slash) on raw IP host must 301 redirect to /phpmyadmin/
	req1 := httptest.NewRequest(http.MethodGet, "http://198.51.100.10:8443/phpmyadmin?db=appdb", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusMovedPermanently || rec1.Header().Get("Location") != "/phpmyadmin/?db=appdb" {
		t.Fatalf("expected 301 to /phpmyadmin/?db=appdb, got %d loc=%q", rec1.Code, rec1.Header().Get("Location"))
	}

	// 2. /phpmyadmin/themes.css on panel custom domain must serve static asset directly (NOT unmapped 404)
	req2 := httptest.NewRequest(http.MethodGet, "https://panel.tulparos.test/phpmyadmin/themes.css", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "body{color:#fff}") {
		t.Fatalf("expected 200 serving phpMyAdmin static asset, got %d body=%q", rec2.Code, rec2.Body.String())
	}
}
