package webstack

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

func TestSiteRouterServesDomainAndMaintenance(t *testing.T) {
	tmp := t.TempDir()
	docRoot := filepath.Join(tmp, "servisdefterim.com", "public_html")
	if err := os.MkdirAll(docRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docRoot, "index.html"), []byte("<h1>Merhaba TulparOS Canli!</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	maint := false
	router := NewSiteRouter(func(_ context.Context) ([]core.Domain, error) {
		return []core.Domain{
			{
				Name:            "servisdefterim.com",
				DocumentRoot:    docRoot,
				RuntimeType:     "static",
				MaintenanceMode: maint,
			},
		}, nil
	}, tmp)

	if err := router.Start("127.0.0.1", 18088); err != nil {
		t.Fatal(err)
	}
	defer router.Stop()

	// 1. Root & www host serve the domain's index.html
	for _, host := range []string{"servisdefterim.com", "www.servisdefterim.com"} {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18088/", nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed for %s: %v", host, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Merhaba TulparOS Canli!") {
			t.Fatalf("unexpected response for %s: status=%d body=%s", host, resp.StatusCode, string(body))
		}
	}

	// 2. Maintenance mode returns 503
	maint = true
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:18088/", nil)
	req.Host = "servisdefterim.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 in maintenance mode, got %d", resp.StatusCode)
	}

	if router.Status().RequestsServed < 3 {
		t.Fatalf("expected >= 3 requests counted, got %d", router.Status().RequestsServed)
	}
}
