package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
	"github.com/ysfkarakaya/tulparos/internal/plugin"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

func newTestServerWithAuth(t *testing.T) (*Server, string, func()) {
	t.Helper()
	srv, cleanup := newTestAPIServer(t)
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "admin@sec.test", "password": "AdminStrong#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		cleanup()
		t.Fatalf("setup admin failed: %d %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return srv, res.Token, cleanup
}

func TestFullAuditSecurityHardening(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	// Create a customer account + login
	pkgsRec := doReq(srv, "GET", "/api/v1/packages", adminTok, nil, nil)
	var pkgsBody struct {
		Packages []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"packages"`
	}
	_ = json.Unmarshal(pkgsRec.Body.Bytes(), &pkgsBody)
	if len(pkgsBody.Packages) == 0 {
		t.Fatalf("expected seeded packages, got: %s", pkgsRec.Body.String())
	}
	pkg1ID := pkgsBody.Packages[0].ID

	// Create a second high-tier package
	pkg2Rec := doReq(srv, "POST", "/api/v1/packages", adminTok, map[string]any{
		"name": "Enterprise Unlimited", "disk_mb": 999999, "max_domains": 999,
	}, nil)
	if pkg2Rec.Code != http.StatusCreated {
		t.Fatalf("create second package failed: %d %s", pkg2Rec.Code, pkg2Rec.Body.String())
	}
	var pkg2Body struct {
		Package struct{ ID string `json:"id"` } `json:"package"`
	}
	_ = json.Unmarshal(pkg2Rec.Body.Bytes(), &pkg2Body)

	custRec := doReq(srv, "POST", "/api/v1/users", adminTok, map[string]any{
		"username": "custsec", "email": "custsec@test.local", "password": "CustomerPass#2026",
		"role": "customer", "package_id": pkg1ID,
	}, nil)
	if custRec.Code != http.StatusCreated {
		t.Fatalf("create customer failed: %d %s", custRec.Code, custRec.Body.String())
	}
	var custBody struct {
		User struct{ ID string `json:"id"` } `json:"user"`
	}
	_ = json.Unmarshal(custRec.Body.Bytes(), &custBody)
	custID := custBody.User.ID

	loginRec := doReq(srv, "POST", "/api/v1/auth/login", "", map[string]any{
		"login": "custsec", "password": "CustomerPass#2026",
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("customer login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var loginBody struct{ Token string `json:"token"` }
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginBody)
	custTok := loginBody.Token

	// Admin domain + Customer domain
	admDomRec := doReq(srv, "POST", "/api/v1/domains", adminTok, map[string]any{
		"name": "admin-only.test", "runtime_type": "static",
	}, nil)
	var admDomBody struct {
		Domain struct {
			ID           string `json:"id"`
			DocumentRoot string `json:"document_root"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(admDomRec.Body.Bytes(), &admDomBody)

	custDomRec := doReq(srv, "POST", "/api/v1/domains", custTok, map[string]any{
		"name": "cust-site.test", "runtime_type": "static",
	}, nil)
	if custDomRec.Code != http.StatusCreated {
		t.Fatalf("customer domain create failed: %d %s", custDomRec.Code, custDomRec.Body.String())
	}
	var custDomBody struct {
		Domain struct {
			ID           string `json:"id"`
			DocumentRoot string `json:"document_root"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(custDomRec.Body.Bytes(), &custDomBody)

	// #2: SiteRouter blocks external symlinks
	secretFile := filepath.Join(t.TempDir(), "host-secret.txt")
	_ = os.WriteFile(secretFile, []byte("TOP-SECRET-HOST-DATA"), 0o600)
	if symErr := os.Symlink(secretFile, filepath.Join(custDomBody.Domain.DocumentRoot, "symleak.txt")); symErr == nil {
		symReq := httptest.NewRequest("GET", "http://cust-site.test/symleak.txt", nil)
		symReq.Host = "cust-site.test"
		symW := httptest.NewRecorder()
		srv.siteRouter.ServeHTTP(symW, symReq)
		if symW.Code != http.StatusForbidden || strings.Contains(symW.Body.String(), "TOP-SECRET") {
			t.Fatalf("SiteRouter leaked external symlink! code=%d body=%s", symW.Code, symW.Body.String())
		}
	} else {
		t.Logf("skipping external symlink check (unprivileged host): %v", symErr)
	}

	// #13: Domain error_log symlink is NOT followed
	_ = os.Symlink(secretFile, filepath.Join(custDomBody.Domain.DocumentRoot, "error_log"))
	logRec := doReq(srv, "GET", "/api/v1/domains/"+custDomBody.Domain.ID+"/logs", custTok, nil, nil)
	if strings.Contains(logRec.Body.String(), "TOP-SECRET") {
		t.Fatalf("Domain logs leaked symlinked error_log! body=%s", logRec.Body.String())
	}

	// #3: Customer cannot set ProxyTarget to localhost/internal IP
	ssrfDom := doReq(srv, "PATCH", "/api/v1/domains/"+custDomBody.Domain.ID, custTok, map[string]any{
		"runtime_type": "proxy", "proxy_target": "http://127.0.0.1:8443",
	}, nil)
	if ssrfDom.Code == http.StatusOK {
		t.Fatalf("expected customer localhost proxy_target to be rejected, got 200")
	}

	// #1: SiteRouter blocks customer PHP execution
	phpDomRec := doReq(srv, "POST", "/api/v1/domains", custTok, map[string]any{
		"name": "cust-php.test", "runtime_type": "php",
	}, nil)
	var phpDomBody struct {
		Domain struct {
			ID           string `json:"id"`
			DocumentRoot string `json:"document_root"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(phpDomRec.Body.Bytes(), &phpDomBody)
	_ = os.WriteFile(filepath.Join(phpDomBody.Domain.DocumentRoot, "shell.php"), []byte("<?php echo 'PWN'; ?>"), 0o640)
	phpReq := httptest.NewRequest("GET", "http://cust-php.test/shell.php", nil)
	phpReq.Host = "cust-php.test"
	phpW := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(phpW, phpReq)
	if phpW.Code != http.StatusForbidden {
		t.Fatalf("expected customer PHP execution on SiteRouter to return 403, got %d body=%s", phpW.Code, phpW.Body.String())
	}

	// #4: Cloudflare RBAC endpoints reject customer
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/cloudflare/zones"},
		{"POST", "/api/v1/cloudflare/zones"},
		{"POST", "/api/v1/cloudflare/domains/" + admDomBody.Domain.ID + "/sync-dns"},
		{"POST", "/api/v1/cloudflare/domains/" + admDomBody.Domain.ID + "/pull-dns"},
		{"POST", "/api/v1/cloudflare/tunnels/one-click"},
		{"POST", "/api/v1/cloudflare/tunnels/sync"},
		{"POST", "/api/v1/tunnels"},
	} {
		rec := doReq(srv, tc.method, tc.path, custTok, map[string]any{"domain": "x.test"}, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for customer on %s %s, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// #5: Stored XSS via ?inline=1 on HTML file is neutralized
	_ = os.WriteFile(filepath.Join(custDomBody.Domain.DocumentRoot, "xss.html"), []byte("<script>alert(1)</script>"), 0o640)
	dlRec := doReq(srv, "GET", "/api/v1/domains/"+custDomBody.Domain.ID+"/files/download?path=xss.html&inline=1", custTok, nil, nil)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download failed: %d", dlRec.Code)
	}
	if !strings.Contains(dlRec.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(dlRec.Header().Get("Content-Security-Policy"), "sandbox") ||
		strings.Contains(strings.ToLower(dlRec.Header().Get("Content-Type")), "text/html") {
		t.Fatalf("Stored XSS headers missing! disp=%q ct=%q csp=%q",
			dlRec.Header().Get("Content-Disposition"), dlRec.Header().Get("Content-Type"), dlRec.Header().Get("Content-Security-Policy"))
	}

	// #6: Customer cannot self-upgrade hosting package
	upRec := doReq(srv, "PATCH", "/api/v1/users/"+custID, custTok, map[string]any{
		"package_id": pkg2Body.Package.ID,
	}, nil)
	if upRec.Code == http.StatusOK {
		t.Fatalf("expected customer self-upgrade package_id to fail, got 200")
	}

	// #7: Read-only API key cannot perform write requests
	akRec := doReq(srv, "POST", "/api/v1/api-keys", adminTok, map[string]any{
		"name": "readonly-key", "scopes": []string{"read"},
	}, nil)
	var akBody struct{ Secret string `json:"secret"` }
	_ = json.Unmarshal(akRec.Body.Bytes(), &akBody)
	if akBody.Secret == "" {
		t.Fatalf("expected API key secret, got %s", akRec.Body.String())
	}
	roGet := doReq(srv, "GET", "/api/v1/packages", "", nil, map[string]string{"X-API-Key": akBody.Secret})
	if roGet.Code != http.StatusOK {
		t.Fatalf("expected read-only key GET to return 200, got %d", roGet.Code)
	}
	roPost := doReq(srv, "POST", "/api/v1/packages", "", map[string]any{"name": "Illegal"}, map[string]string{"X-API-Key": akBody.Secret})
	if roPost.Code != http.StatusForbidden {
		t.Fatalf("expected read-only key POST to return 403, got %d %s", roPost.Code, roPost.Body.String())
	}

	// #8: Stealth Path Gate rejects fake X-API-Key and accepts valid X-API-Key
	shRec := doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"stealth_enabled": true, "stealth_path": "/secret-knock-99", "stealth_drop_mode": "404",
	}, nil)
	if shRec.Code != http.StatusOK {
		t.Fatalf("enable stealth shield failed: %d %s", shRec.Code, shRec.Body.String())
	}
	fakeGate := doReq(srv, "GET", "/api/v1/packages", "", nil, map[string]string{"X-API-Key": "tlp_completely_fake_key"})
	if fakeGate.Code != http.StatusNotFound {
		t.Fatalf("expected Stealth Gate to return 404 on fake X-API-Key, got %d", fakeGate.Code)
	}
	realGate := doReq(srv, "GET", "/api/v1/packages", "", nil, map[string]string{"X-API-Key": akBody.Secret})
	if realGate.Code != http.StatusOK {
		t.Fatalf("expected Stealth Gate to allow real X-API-Key, got %d", realGate.Code)
	}
	// Disable stealth for remaining assertions using knock cookie
	knockRec := doReq(srv, "GET", "/secret-knock-99", "", nil, nil)
	gateCookie := ""
	for _, c := range knockRec.Result().Cookies() {
		if c.Name == stealthGateCookieName {
			gateCookie = c.Name + "=" + c.Value
		}
	}
	disRec := doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"stealth_enabled": false,
	}, map[string]string{"Cookie": gateCookie})
	if disRec.Code != http.StatusOK {
		t.Fatalf("disable stealth shield failed: %d %s", disRec.Code, disRec.Body.String())
	}

	// #9: Caddyfile directive injection blocked
	injRd := doReq(srv, "POST", "/api/v1/domains/"+custDomBody.Domain.ID+"/redirects", custTok, map[string]any{
		"source_path": "/a", "target_url": "https://ok.test\n}\nhttp://evil.test {", "status_code": 301,
	}, nil)
	if injRd.Code == http.StatusCreated {
		t.Fatalf("expected newline/brace injection in redirect target_url to be rejected, got 201")
	}
	drv := webstack.NewCaddyDriver(hooks.NewBus())
	if _, err := drv.RenderConfig(context.Background(), webstack.SiteConfig{
		Domain: "ok.test", RuntimeType: "proxy", ProxyTarget: "127.0.0.1:3000\n}\nevil.test {",
	}); err == nil {
		t.Fatalf("expected CaddyDriver to reject directive injection in ProxyTarget")
	}

	// #10: Cross-tenant redirect DELETE IDOR blocked
	admRdRec := doReq(srv, "POST", "/api/v1/domains/"+admDomBody.Domain.ID+"/redirects", adminTok, map[string]any{
		"source_path": "/old", "target_url": "https://example.com/new", "status_code": 301,
	}, nil)
	var admRdBody struct{ Redirect struct{ ID string `json:"id"` } `json:"redirect"` }
	_ = json.Unmarshal(admRdRec.Body.Bytes(), &admRdBody)
	idorDel := doReq(srv, "DELETE", "/api/v1/domains/"+custDomBody.Domain.ID+"/redirects/"+admRdBody.Redirect.ID, custTok, nil, nil)
	if idorDel.Code != http.StatusNotFound {
		t.Fatalf("expected cross-tenant redirect DELETE to return 404, got %d", idorDel.Code)
	}

	// #11, #12, #14, #15: RBAC, Audit isolation, Migration ownership, SSRF, 2FA disable verification
	audRec := doReq(srv, "GET", "/api/v1/audit", custTok, nil, nil)
	if strings.Contains(audRec.Body.String(), `"actor":"admin"`) {
		t.Fatalf("customer audit logs leaked admin records: %s", audRec.Body.String())
	}
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/v1/dns/ddns/sync"},
		{"GET", "/api/v1/mail/queue"},
		{"POST", "/api/v1/mail/send-test"},
		{"GET", "/api/v1/webstack/router/logs"},
		{"GET", "/api/v1/jobs"},
		{"GET", "/api/v1/firewall"},
		{"POST", "/api/v1/nodes/node-local/ping"},
		{"GET", "/api/v1/services/caddy/logs"},
	} {
		rec := doReq(srv, tc.method, tc.path, custTok, map[string]any{}, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for customer on %s %s, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// Migration targeting another tenant's existing domain must return 403
	migRec := doReq(srv, "POST", "/api/v1/migrations", custTok, map[string]any{
		"source_panel": "cpanel", "archive_name": "test.zip", "target_domain": "admin-only.test",
	}, nil)
	if migRec.Code != http.StatusForbidden {
		t.Fatalf("expected cross-tenant migration to return 403, got %d %s", migRec.Code, migRec.Body.String())
	}

	// SSRF blocked for customer on Uptime Monitor, Alert Channels, Webhooks
	if r := doReq(srv, "POST", "/api/v1/domains/"+custDomBody.Domain.ID+"/monitor/check", custTok, map[string]any{"check_url": "http://127.0.0.1:8443/api/v1/health"}, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected customer monitor SSRF to fail 400, got %d", r.Code)
	}
	if r := doReq(srv, "POST", "/api/v1/alerts/channels", custTok, map[string]any{"provider": "webhook", "name": "ssrf", "target": "http://169.254.169.254/latest/meta-data/"}, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected alert channel SSRF to fail 400, got %d", r.Code)
	}
	if r := doReq(srv, "POST", "/api/v1/webhooks", custTok, map[string]any{"name": "ssrf", "url": "http://127.0.0.1:8443/hook"}, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected webhook SSRF to fail 400, got %d", r.Code)
	}

	// 2FA disable without password/TOTP must fail 403; with password succeeds 200
	if r := doReq(srv, "POST", "/api/v1/auth/2fa/disable", custTok, map[string]any{}, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 2FA disable without password to fail 403, got %d", r.Code)
	}
	if r := doReq(srv, "POST", "/api/v1/auth/2fa/disable", custTok, map[string]any{"password": "CustomerPass#2026"}, nil); r.Code != http.StatusOK {
		t.Fatalf("expected 2FA disable with valid password to succeed 200, got %d %s", r.Code, r.Body.String())
	}

	// #16: Plugin manifest traversal rejected
	if _, err := plugin.ParseManifest([]byte(`{"id":"evil-plug","name":"Evil","version":"1.0","runtime":"process-rpc","entry":"../../bin/sh"}`)); err == nil {
		t.Fatalf("expected ParseManifest to reject ../ entry path")
	}

	// #17 + #20: .tulparpack exports v2 Argon2id AND non-zero packages_found
	expRec := doReq(srv, "POST", "/api/v1/system/export-pack", adminTok, map[string]any{"passphrase": "StrongPackPass#2026"}, nil)
	if expRec.Code != http.StatusOK || !strings.Contains(expRec.Body.String(), `"kdf": "argon2id"`) {
		t.Fatalf("expected v2 argon2id .tulparpack export, got %d %s", expRec.Code, expRec.Body.String())
	}
	_, sum, err := srv.hostingSvc.ExportTulparPack(context.Background(), "StrongPackPass#2026")
	if err != nil || sum.PackagesFound < 2 {
		t.Fatalf("expected ExportTulparPack to export real packages (>=2), got err=%v sum=%+v", err, sum)
	}
}

func TestDomainlessPreviewPublishingAndSwap(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	// 1. Admin configures Tier 1 Default Preview Domain (dashed mode for Cloudflare Free SSL)
	cfgRec := doReq(srv, "PUT", "/api/v1/preview/config", adminTok, map[string]any{
		"enabled":              true,
		"base_domain":          "tulparpreview.test",
		"naming_mode":          "dashed",
		"auto_noindex":         true,
		"sslip_enabled":        true,
		"default_demo_ttl_min": 30,
	}, nil)
	if cfgRec.Code != http.StatusOK || !strings.Contains(cfgRec.Body.String(), "tulparpreview.test") {
		t.Fatalf("save preview config failed: %d %s", cfgRec.Code, cfgRec.Body.String())
	}

	// 2. Create a domainless preview site with Basic Auth + instant demo tunnel
	prevRec := doReq(srv, "POST", "/api/v1/domains/preview", adminTok, map[string]any{
		"project_name":     "Anadolu Mobilya",
		"runtime_type":     "static",
		"blueprint":        "static_spa",
		"protect_username": "musteri",
		"protect_password": "DemoPass123",
		"open_demo_tunnel": true,
		"demo_ttl_minutes": 30,
	}, nil)
	if prevRec.Code != http.StatusCreated {
		t.Fatalf("create preview site failed: %d %s", prevRec.Code, prevRec.Body.String())
	}
	var prevBody struct {
		Domain struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			IsPreview    bool   `json:"is_preview"`
			DocumentRoot string `json:"document_root"`
		} `json:"domain"`
		Mode       string `json:"mode"`
		DemoTunnel struct {
			Active    bool   `json:"active"`
			PublicURL string `json:"public_url"`
		} `json:"demo_tunnel"`
	}
	_ = json.Unmarshal(prevRec.Body.Bytes(), &prevBody)
	if prevBody.Domain.Name != "anadolu-mobilya-preview.tulparpreview.test" || !prevBody.Domain.IsPreview || prevBody.Mode != "wildcard_dashed" {
		t.Fatalf("unexpected preview domain payload: %+v", prevBody)
	}
	if !prevBody.DemoTunnel.Active || !strings.Contains(prevBody.DemoTunnel.PublicURL, ".trycloudflare.com") {
		t.Fatalf("expected active trycloudflare demo tunnel, got: %+v", prevBody.DemoTunnel)
	}

	// 3. SiteRouter serves preview site with X-Robots-Tag: noindex, nofollow AND enforces Basic Auth
	srReq := httptest.NewRequest("GET", "http://"+prevBody.Domain.Name+"/", nil)
	srReq.Host = prevBody.Domain.Name
	srW := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srW, srReq)
	if srW.Code != http.StatusUnauthorized || srW.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("expected 401 + X-Robots-Tag noindex on protected preview site, got code=%d robots=%q", srW.Code, srW.Header().Get("X-Robots-Tag"))
	}
	srReq2 := httptest.NewRequest("GET", "http://"+prevBody.Domain.Name+"/", nil)
	srReq2.Host = prevBody.Domain.Name
	srReq2.SetBasicAuth("musteri", "DemoPass123")
	srW2 := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srW2, srReq2)
	if srW2.Code != http.StatusOK || srW2.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("expected 200 + noindex with valid Basic Auth, got code=%d robots=%q", srW2.Code, srW2.Header().Get("X-Robots-Tag"))
	}

	// Caddyfile must also include X-Robots-Tag "noindex, nofollow"
	cadRec := doReq(srv, "GET", "/api/v1/domains/"+prevBody.Domain.ID+"/caddyfile", adminTok, nil, nil)
	if !strings.Contains(cadRec.Body.String(), `X-Robots-Tag \"noindex, nofollow\"`) {
		t.Fatalf("expected Caddyfile to contain X-Robots-Tag noindex, got: %s", cadRec.Body.String())
	}

	// 4. Write mock wp-config.php to verify SwapDomainName rewrites WP URLs
	wpCfgPath := filepath.Join(prevBody.Domain.DocumentRoot, "wp-config.php")
	_ = os.WriteFile(wpCfgPath, []byte("define('WP_HOME', 'https://anadolu-mobilya-preview.tulparpreview.test');\n"), 0o640)

	// 5. Swap preview domain to real production domain
	swapRec := doReq(srv, "POST", "/api/v1/domains/"+prevBody.Domain.ID+"/swap-domain", adminTok, map[string]any{
		"new_domain":   "anadolumobilya.com",
		"auto_publish": false,
	}, nil)
	if swapRec.Code != http.StatusOK {
		t.Fatalf("swap domain failed: %d %s", swapRec.Code, swapRec.Body.String())
	}
	var swapBody struct {
		Domain struct {
			Name      string `json:"name"`
			IsPreview bool   `json:"is_preview"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(swapRec.Body.Bytes(), &swapBody)
	if swapBody.Domain.Name != "anadolumobilya.com" || swapBody.Domain.IsPreview {
		t.Fatalf("expected swapped production domain, got: %+v", swapBody)
	}

	// Demo tunnel should be closed after swap, wp-config updated, and SiteRouter no longer sends noindex
	tunRec := doReq(srv, "GET", "/api/v1/domains/"+prevBody.Domain.ID+"/preview-tunnel", adminTok, nil, nil)
	if !strings.Contains(tunRec.Body.String(), `"active":false`) {
		t.Fatalf("expected preview tunnel closed after swap, got: %s", tunRec.Body.String())
	}
	wpAfter, _ := os.ReadFile(wpCfgPath)
	if !strings.Contains(string(wpAfter), "https://anadolumobilya.com") {
		t.Fatalf("expected wp-config.php URL updated after swap, got: %s", string(wpAfter))
	}
	prodReq := httptest.NewRequest("GET", "http://anadolumobilya.com/", nil)
	prodReq.Host = "anadolumobilya.com"
	prodReq.SetBasicAuth("musteri", "DemoPass123")
	prodW := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(prodW, prodReq)
	if prodW.Code != http.StatusOK || prodW.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("expected production domain 200 without noindex, got code=%d robots=%q", prodW.Code, prodW.Header().Get("X-Robots-Tag"))
	}
}
