package api

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/installer"
)

func TestV060FileSetupTokenLifecycleAndAtomicBurn(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// 1. Live installer creates <DataDir>/setup.token (mode 0600, 32-char hex)
	tok, err := installer.EnsureSetupToken(srv.cfg.DataDir)
	if err != nil {
		t.Fatalf("EnsureSetupToken failed: %v", err)
	}
	if len(tok) != 32 {
		t.Fatalf("expected 32-char hex setup token, got len=%d (%q)", len(tok), tok)
	}
	// Idempotent call returns the exact same token until consumed
	tok2, err := installer.EnsureSetupToken(srv.cfg.DataDir)
	if err != nil || tok2 != tok {
		t.Fatalf("EnsureSetupToken must be idempotent: got %q err=%v, want %q", tok2, err, tok)
	}

	// 2. /api/v1/health advertises needs_setup=true & setup_token_required=true
	hRec := doReq(srv, "GET", "/api/v1/health", "", nil, nil)
	if hRec.Code != http.StatusOK {
		t.Fatalf("health status %d", hRec.Code)
	}
	var h1 struct {
		NeedsSetup         bool `json:"needs_setup"`
		SetupTokenRequired bool `json:"setup_token_required"`
	}
	if err := json.Unmarshal(hRec.Body.Bytes(), &h1); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if !h1.NeedsSetup || !h1.SetupTokenRequired {
		t.Fatalf("expected needs_setup=true and setup_token_required=true, got %+v", h1)
	}

	// 3. Setup without token or with wrong token is rejected (403)
	noTok := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "admin@test.local", "password": "AdminStrong#2026",
	}, nil)
	if noTok.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without file setup token, got %d %s", noTok.Code, noTok.Body.String())
	}

	badTok := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "admin@test.local", "password": "AdminStrong#2026", "setup_token": "00000000000000000000000000000000",
	}, nil)
	if badTok.Code != http.StatusForbidden {
		t.Fatalf("expected 403 with wrong file setup token, got %d %s", badTok.Code, badTok.Body.String())
	}

	// 4. Setup with valid file token succeeds (201) and atomically deletes setup.token
	ok := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "admin@test.local", "password": "AdminStrong#2026", "setup_token": tok,
	}, nil)
	if ok.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid setup token, got %d %s", ok.Code, ok.Body.String())
	}

	if _, statErr := os.Stat(installer.SetupTokenPath(srv.cfg.DataDir)); !os.IsNotExist(statErr) {
		t.Fatalf("expected setup.token to be burned after admin creation, statErr=%v", statErr)
	}

	// 5. Health now reports needs_setup=false & setup_token_required=false
	hRec2 := doReq(srv, "GET", "/api/v1/health", "", nil, nil)
	var h2 struct {
		NeedsSetup         bool `json:"needs_setup"`
		SetupTokenRequired bool `json:"setup_token_required"`
	}
	_ = json.Unmarshal(hRec2.Body.Bytes(), &h2)
	if h2.NeedsSetup || h2.SetupTokenRequired {
		t.Fatalf("expected needs_setup=false and setup_token_required=false after setup, got %+v", h2)
	}
}

func TestV060SecurityAdvisorReportsIsolationAndDBPerms(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	rec := doReq(srv, "GET", "/api/v1/security/advisor", adminTok, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("advisor status %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Advisor struct {
			Score  int `json:"score"`
			Checks []struct {
				ID string `json:"id"`
			} `json:"checks"`
		} `json:"advisor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode advisor: %v", err)
	}
	found := map[string]bool{}
	for _, c := range payload.Advisor.Checks {
		found[c.ID] = true
	}
	for _, id := range []string{"db_file_perms", "tenant_php_isolation", "vault_aes256"} {
		if !found[id] {
			t.Fatalf("expected check %q in security advisor report, got %v", id, found)
		}
	}
}
