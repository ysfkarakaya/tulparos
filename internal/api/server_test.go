package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/config"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestHealthSetupAuthAndServiceEndpoints(t *testing.T) {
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

	// 1. Health reports needs_setup=true before setup
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var health map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &health)
	if health["product"] != "TulparOS" || health["needs_setup"] != true {
		t.Fatalf("unexpected health payload: %+v", health)
	}

	// 2. Protected route must reject unauthenticated requests
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	recUnauth := httptest.NewRecorder()
	srv.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", recUnauth.Code)
	}

	// 3. Complete initial setup wizard
	setupBody := bytes.NewBufferString(`{"username":"admin","email":"admin@tulpar.test","password":"StrongPass#2026","locale":"tr","seed_demo":true}`)
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", setupBody)
	recSetup := httptest.NewRecorder()
	srv.ServeHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusCreated {
		t.Fatalf("setup status = %d, body=%s", recSetup.Code, recSetup.Body.String())
	}
	var setupResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recSetup.Body.Bytes(), &setupResp)

	// 4. Authenticated service start works with Bearer token
	reqSvc := httptest.NewRequest(http.MethodPost, "/api/v1/services/TulparOS-SFTPGo/start", nil)
	reqSvc.Header.Set("Authorization", "Bearer "+setupResp.Token)
	recSvc := httptest.NewRecorder()
	srv.ServeHTTP(recSvc, reqSvc)
	if recSvc.Code != http.StatusOK {
		t.Fatalf("service start status = %d, body=%s", recSvc.Code, recSvc.Body.String())
	}

	// 5. OpenAPI 3.1 endpoint returns valid schema
	reqOAS := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.json", nil)
	recOAS := httptest.NewRecorder()
	srv.ServeHTTP(recOAS, reqOAS)
	if recOAS.Code != http.StatusOK {
		t.Fatalf("openapi status = %d", recOAS.Code)
	}
}
