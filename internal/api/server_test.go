package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/tulparos/tulparos/internal/config"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/secrets"
)

func TestHealthAndServiceEndpoints(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Config{
		Host:    "127.0.0.1",
		Port:    9090,
		Dev:     true,
		Sandbox: true,
		DataDir: tmp,
	}

	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatalf("secrets.OpenOrCreate failed: %v", err)
	}

	srv := NewServer(cfg, store, vault, osadapter.NewSandbox(), nil, nil, slog.Default())

	// 1. Check /api/v1/health
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("unmarshal health: %v", err)
	}
	if health["product"] != "TulparOS" || health["mode"] != "sandbox" || health["db_status"] != "ok" {
		t.Fatalf("unexpected health payload: %+v", health)
	}

	// 2. Check /api/v1/services and restart action
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/services/TulparOS-SFTPGo/start", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("service start status = %d, want 200, body=%s", rec2.Code, rec2.Body.String())
	}
}
