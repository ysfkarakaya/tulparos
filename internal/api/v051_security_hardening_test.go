package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

func TestV051SecurityHardeningAllVectors(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()
	srv.cfg.Dev = false

	// Create a customer account for tenant-level security checks
	custRec := doReq(srv, "POST", "/api/v1/users", adminTok, map[string]any{
		"username": "sec_cust", "email": "seccust@test.local", "password": "CustStrong#2026", "role": "customer",
	}, nil)
	if custRec.Code != http.StatusCreated {
		t.Fatalf("create customer failed: %d %s", custRec.Code, custRec.Body.String())
	}
	loginRec := doReq(srv, "POST", "/api/v1/auth/login", "", map[string]string{
		"login": "sec_cust", "password": "CustStrong#2026",
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("customer login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var custLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &custLogin)
	custTok := custLogin.Token

	// --- 1. Caddy proxy_target SSRF & Caddy Admin API (:2019) protection ---
	for _, evilTarget := range []string{
		"http://127.0.0.1:2019",
		"127.0.0.1:8080",
		"http://127.0.0.1:8082",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5:80",
	} {
		rec := doReq(srv, "POST", "/api/v1/domains", custTok, map[string]any{
			"name": "evil-proxy.test", "runtime_type": "proxy", "proxy_target": evilTarget,
		}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("SSRF BREACH: customer proxy_target %q should be rejected with 400, got %d %s", evilTarget, rec.Code, rec.Body.String())
		}
	}

	// Even Admin must NOT expose Caddy Admin API (:2019) via reverse_proxy
	adminEvil := doReq(srv, "POST", "/api/v1/domains", adminTok, map[string]any{
		"name": "admin-caddy.test", "runtime_type": "proxy", "proxy_target": "http://127.0.0.1:2019",
	}, nil)
	if adminEvil.Code != http.StatusBadRequest {
		t.Fatalf("SECURITY BREACH: admin proxy_target :2019 must be blocked, got %d", adminEvil.Code)
	}

	// Admin CAN proxy to a legitimate local Node app port (127.0.0.1:3000)
	adminOK := doReq(srv, "POST", "/api/v1/domains", adminTok, map[string]any{
		"name": "node-ok.test", "runtime_type": "node", "proxy_target": "http://127.0.0.1:3000",
	}, nil)
	if adminOK.Code != http.StatusCreated {
		t.Fatalf("expected admin local node proxy to succeed, got %d %s", adminOK.Code, adminOK.Body.String())
	}

	// Customer creates legitimate static domain, then attempts PATCH proxy_target -> 127.0.0.1:8082
	custDom := doReq(srv, "POST", "/api/v1/domains", custTok, map[string]any{
		"name": "cust-legit.test", "runtime_type": "static",
	}, nil)
	if custDom.Code != http.StatusCreated {
		t.Fatalf("customer static domain failed: %d %s", custDom.Code, custDom.Body.String())
	}
	var domOut struct {
		Domain struct {
			ID string `json:"id"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(custDom.Body.Bytes(), &domOut)

	patchEvil := doReq(srv, "PATCH", "/api/v1/domains/"+domOut.Domain.ID, custTok, map[string]any{
		"runtime_type": "proxy", "proxy_target": "http://127.0.0.1:8082",
	}, nil)
	if patchEvil.Code != http.StatusBadRequest {
		t.Fatalf("SSRF BREACH: customer PATCH proxy_target 127.0.0.1:8082 should fail with 400, got %d", patchEvil.Code)
	}

	// --- 2. Alert Channel PATCH SSRF & Default SafeHTTPClient ---
	chCreate := doReq(srv, "POST", "/api/v1/alerts/channels", custTok, map[string]any{
		"provider": "webhook", "name": "My Hook", "target": "https://hooks.example.com/notify", "events": "uptime",
	}, nil)
	if chCreate.Code != http.StatusCreated {
		t.Fatalf("create valid alert channel failed: %d %s", chCreate.Code, chCreate.Body.String())
	}
	var chOut struct {
		Channel struct {
			ID string `json:"id"`
		} `json:"channel"`
	}
	_ = json.Unmarshal(chCreate.Body.Bytes(), &chOut)

	chPatchEvil := doReq(srv, "PATCH", "/api/v1/alerts/channels/"+chOut.Channel.ID, custTok, map[string]any{
		"name": "My Hook", "target": "http://127.0.0.1:2019/config/", "events": "uptime", "enabled": true,
	}, nil)
	if chPatchEvil.Code != http.StatusBadRequest {
		t.Fatalf("SSRF BREACH: customer PATCH alert channel to localhost should fail with 400, got %d %s", chPatchEvil.Code, chPatchEvil.Body.String())
	}
	if _, err := modules.DispatchAlertHTTP(context.Background(), nil, "webhook", "http://127.0.0.1:2019/config/", "", "t", "m"); err == nil {
		t.Fatalf("SSRF BREACH: DispatchAlertHTTP with nil client must block loopback")
	}

	// --- 3. Cookie CSRF Origin / Same-Site Subdomain / Sec-Fetch-Site Protection ---
	sendCookiePOST := func(host, origin, secFetchSite string) int {
		req := httptest.NewRequest(http.MethodPost, "https://"+host+"/api/v1/packages", bytes.NewReader([]byte(`{"name":"csrf-pkg","disk_mb":100,"max_domains":1}`)))
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: adminTok})
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if secFetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", secFetchSite)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := sendCookiePOST("panel.tulpar.test", "https://evil.attacker.com", "cross-site"); code != http.StatusForbidden {
		t.Fatalf("CSRF BREACH: cross-site Origin must be rejected with 403, got %d", code)
	}
	if code := sendCookiePOST("panel.tulpar.test", "https://tenant.tulpar.test", "same-site"); code != http.StatusForbidden {
		t.Fatalf("CSRF BREACH: sibling subdomain Origin must be rejected with 403, got %d", code)
	}
	if code := sendCookiePOST("panel.tulpar.test", "https://panel.tulpar.test", "same-origin"); code != http.StatusCreated {
		t.Fatalf("expected valid same-origin cookie POST to succeed with 201, got %d", code)
	}

	// --- 4. Migration RBAC: Customer cannot run server migrations ---
	migRec := doReq(srv, "POST", "/api/v1/migrations", custTok, map[string]any{
		"source_panel": "cpanel", "archive_name": "backup.zip", "target_domain": "cust-legit.test",
	}, nil)
	if migRec.Code != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: customer migration must return 403, got %d %s", migRec.Code, migRec.Body.String())
	}

	// --- 5. PHP Hardening defaults ---
	for _, fn := range []string{"exec", "shell_exec", "system", "proc_open"} {
		if !strings.Contains(webstack.DefaultPHPDisableFunctions, fn) {
			t.Fatalf("expected %s in DefaultPHPDisableFunctions", fn)
		}
	}
}

func TestV051SetupTokenEnforcement(t *testing.T) {
	t.Setenv("TULPAR_SETUP_TOKEN", "one-time-boot-secret-99")
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	bad := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "a@t.test", "password": "AdminStrong#2026",
	}, nil)
	if bad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without setup token, got %d %s", bad.Code, bad.Body.String())
	}

	ok := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "a@t.test", "password": "AdminStrong#2026", "setup_token": "one-time-boot-secret-99",
	}, nil)
	if ok.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid setup token, got %d %s", ok.Code, ok.Body.String())
	}
}
