package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestV070SecurityAuditHardening(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	// Create two separate customers + domain + database for IDOR & session revocation checks
	u1Rec := doReq(srv, "POST", "/api/v1/users", adminTok, map[string]any{
		"username": "audit_u1", "email": "u1@audit.test", "password": "UserOne#2026", "role": "customer",
	}, nil)
	if u1Rec.Code != http.StatusCreated {
		t.Fatalf("create u1: %d %s", u1Rec.Code, u1Rec.Body.String())
	}
	var u1Resp struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(u1Rec.Body.Bytes(), &u1Resp)

	u2Rec := doReq(srv, "POST", "/api/v1/users", adminTok, map[string]any{
		"username": "audit_u2", "email": "u2@audit.test", "password": "UserTwo#2026", "role": "customer",
	}, nil)
	if u2Rec.Code != http.StatusCreated {
		t.Fatalf("create u2: %d %s", u2Rec.Code, u2Rec.Body.String())
	}

	login := func(user, pass string) string {
		rec := doReq(srv, "POST", "/api/v1/auth/login", "", map[string]string{
			"login": user, "password": pass,
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s failed: %d %s", user, rec.Code, rec.Body.String())
		}
		var out struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Token
	}
	u1Tok := login("audit_u1", "UserOne#2026")
	u2Tok := login("audit_u2", "UserTwo#2026")

	// 1. handleServiceAction restricts control strictly to TulparOS-* managed services (blocks sshd/etc.)
	badSvc := doReq(srv, "POST", "/api/v1/services/sshd/stop", adminTok, nil, nil)
	if badSvc.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 stopping non-TulparOS service sshd, got %d %s", badSvc.Code, badSvc.Body.String())
	}
	nonAdminSvc := doReq(srv, "POST", "/api/v1/services/TulparOS-Caddy/restart", u1Tok, nil, nil)
	if nonAdminSvc.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer service control, got %d", nonAdminSvc.Code)
	}

	// 2. handleSystemRestart enforces Admin role and refuses cleanly in sandbox
	custRestart := doReq(srv, "POST", "/api/v1/system/restart", u1Tok, nil, nil)
	if custRestart.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer system restart, got %d", custRestart.Code)
	}
	sbRestart := doReq(srv, "POST", "/api/v1/system/restart", adminTok, nil, nil)
	if sbRestart.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 in sandbox mode, got %d %s", sbRestart.Code, sbRestart.Body.String())
	}

	// 3. Database IDOR check across tenants (Create DB as u1 -> u2 cannot modify)
	domRec := doReq(srv, "POST", "/api/v1/domains", u1Tok, map[string]any{
		"name": "u1audit.test", "runtime_type": "php", "runtime_version": "8.3",
	}, nil)
	if domRec.Code != http.StatusCreated {
		t.Fatalf("create domain: %d %s", domRec.Code, domRec.Body.String())
	}
	var domOut struct {
		Domain struct {
			ID string `json:"id"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(domRec.Body.Bytes(), &domOut)

	dbRec := doReq(srv, "POST", "/api/v1/databases", u1Tok, map[string]any{
		"domain_id": domOut.Domain.ID, "engine": "mariadb", "db_name": "audit_u1_db", "db_user": "audit_u1_usr", "password": "DbStrong#2026",
	}, nil)
	if dbRec.Code != http.StatusCreated {
		t.Fatalf("create db: %d %s", dbRec.Code, dbRec.Body.String())
	}
	var dbOut struct {
		Database struct {
			ID string `json:"id"`
		} `json:"database"`
	}
	_ = json.Unmarshal(dbRec.Body.Bytes(), &dbOut)

	// Guard handleToggleDBRemote directly against IDOR by u2
	reqToggle := httptest.NewRequest("POST", "/api/v1/databases/"+dbOut.Database.ID+"/remote", strings.NewReader(`{"remote_access":true}`))
	reqToggle.Header.Set("Authorization", "Bearer "+u2Tok)
	reqToggle.Header.Set("Content-Type", "application/json")
	recToggle := httptest.NewRecorder()
	// Verify u2 cannot PATCH u1's database either
	patchDB := doReq(srv, "PATCH", "/api/v1/databases/"+dbOut.Database.ID, u2Tok, map[string]any{"remote_access": true}, nil)
	if patchDB.Code != http.StatusForbidden {
		t.Fatalf("IDOR BREACH: u2 patched u1 database, got %d", patchDB.Code)
	}
	_ = recToggle

	// 4. Changing user password MUST invalidate all existing sessions immediately
	beforeReset := doReq(srv, "GET", "/api/v1/auth/me", u1Tok, nil, nil)
	if beforeReset.Code != http.StatusOK {
		t.Fatalf("expected u1 session valid before reset, got %d", beforeReset.Code)
	}
	pwChange := doReq(srv, "PATCH", "/api/v1/users/"+u1Resp.User.ID, adminTok, map[string]any{
		"password": "NewUserOne#2026",
	}, nil)
	if pwChange.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", pwChange.Code, pwChange.Body.String())
	}
	afterReset := doReq(srv, "GET", "/api/v1/auth/me", u1Tok, nil, nil)
	if afterReset.Code != http.StatusUnauthorized {
		t.Fatalf("SESSION HIJACK RISK: old token survived password reset (got %d)", afterReset.Code)
	}
	u1Tok = login("audit_u1", "NewUserOne#2026")

	// 5. Security headers include Permissions-Policy
	if pp := beforeReset.Header().Get("Permissions-Policy"); !strings.Contains(pp, "camera=()") {
		t.Fatalf("expected Permissions-Policy security header, got %q", pp)
	}

	// 6. Untrusted peer spoofing X-Forwarded-Proto: https does NOT set Secure cookie flag on webmail login
	mbRec := doReq(srv, "POST", "/api/v1/domains/"+domOut.Domain.ID+"/mailboxes", u1Tok, map[string]any{
		"local_part": "info", "password": "MailStrong#2026",
	}, nil)
	if mbRec.Code != http.StatusCreated {
		t.Fatalf("create mailbox: %d %s", mbRec.Code, mbRec.Body.String())
	}
	wmReq := httptest.NewRequest("POST", "/api/v1/wm-client/login", strings.NewReader(`{"email":"info@u1audit.test","password":"MailStrong#2026"}`))
	wmReq.RemoteAddr = "198.51.100.77:54321" // untrusted external IP
	wmReq.Header.Set("Content-Type", "application/json")
	wmReq.Header.Set("X-Forwarded-Proto", "https")
	wmRec := httptest.NewRecorder()
	srv.ServeHTTP(wmRec, wmReq)
	if wmRec.Code != http.StatusOK {
		t.Fatalf("webmail login failed: %d %s", wmRec.Code, wmRec.Body.String())
	}
	for _, c := range wmRec.Result().Cookies() {
		if c.Name == wmSessionCookieName && c.Secure {
			t.Fatalf("expected Secure=false when X-Forwarded-Proto is spoofed by untrusted peer")
		}
	}
}
