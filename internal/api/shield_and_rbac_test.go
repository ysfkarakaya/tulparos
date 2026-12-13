package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/config"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func newTestAPIServer(t *testing.T) (*Server, func()) {
	t.Helper()
	modules.InvalidateAccessShieldCache()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.DataDir = tmp
	cfg.Sandbox = true
	cfg.Dev = true
	srv := NewServer(cfg, store, vault, osadapter.NewSandbox(), nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return srv, func() {
		srv.Close()
		_ = store.Close()
		modules.InvalidateAccessShieldCache()
	}
}

func doReq(srv http.Handler, method, path, token string, body any, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var rBody io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rBody = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rBody)
	req.RemoteAddr = "127.0.0.1:54321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestAccessShieldEphemeralTunnelAndTelegram(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// Setup admin
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@tulpar.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	adminTok := setupRes.Token

	// Mock Telegram Bot API
	tgHit := false
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "inline_keyboard") && strings.Contains(string(raw), "ephemeral:open") {
			tgHit = true
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgSrv.Close()
	origTG := modules.TelegramAPIBaseURL
	modules.TelegramAPIBaseURL = tgSrv.URL
	defer func() { modules.TelegramAPIBaseURL = origTG }()

	// Enable Stealth Path + IP Whitelist + Country Whitelist + Telegram
	rec = doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"stealth_enabled":       true,
		"stealth_path":          "/gizli-kapi-99",
		"stealth_drop_mode":     "404",
		"ip_whitelist_enabled":  true,
		"ip_whitelist_csv":      "127.0.0.1, 10.20.30.0/24",
		"country_whitelist_csv": "TR",
		"telegram_enabled":      true,
		"telegram_bot_token":    "12345:TESTTOKEN",
		"telegram_chat_id":      "99887766",
		"telegram_notify_login": true,
		"ephemeral_ttl_min":     30,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("save shield failed: %d %s", rec.Code, rec.Body.String())
	}

	// 1. Direct access to /api/v1/auth/me without stealth gate cookie -> hidden 404!
	recBlocked := doReq(srv, "GET", "/api/v1/auth/me", adminTok, nil, nil)
	if recBlocked.Code != http.StatusNotFound {
		t.Fatalf("expected stealth 404 without gate cookie, got %d", recBlocked.Code)
	}

	// 2. Non-whitelisted IP hitting stealth door -> blocked 404!
	recBadIP := doReq(srv, "GET", "/gizli-kapi-99", "", nil, map[string]string{"X-Forwarded-For": "203.0.113.55"})
	if recBadIP.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-whitelisted IP, got %d", recBadIP.Code)
	}

	// 3. Non-whitelisted Country -> blocked 404!
	recBadCC := doReq(srv, "GET", "/gizli-kapi-99", "", nil, map[string]string{"CF-IPCountry": "US"})
	if recBadCC.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-TR country, got %d", recBadCC.Code)
	}

	// 4. Allowed IP + Allowed Country hits stealth door -> 302 + sets tulpar_gate cookie -> unlocks panel!
	recKnock := doReq(srv, "GET", "/gizli-kapi-99", "", nil, map[string]string{"X-Forwarded-For": "10.20.30.42", "CF-IPCountry": "TR"})
	if recKnock.Code != http.StatusFound || len(recKnock.Result().Cookies()) == 0 {
		t.Fatalf("expected 302 + gate cookie on stealth door, got %d cookies=%d", recKnock.Code, len(recKnock.Result().Cookies()))
	}
	gateCookie := recKnock.Result().Cookies()[0]

	recAllowed := doReq(srv, "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{"X-Forwarded-For": "10.20.30.42", "CF-IPCountry": "TR"}, gateCookie)
	if recAllowed.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid stealth gate cookie, got %d: %s", recAllowed.Code, recAllowed.Body.String())
	}

	// 5. Telegram test dispatches interactive inline buttons
	recTG := doReq(srv, "POST", "/api/v1/security/telegram/test", adminTok, nil, nil, gateCookie)
	if recTG.Code != http.StatusOK || !tgHit {
		t.Fatalf("expected Telegram test message with inline keyboard, code=%d hit=%v body=%s", recTG.Code, tgHit, recTG.Body.String())
	}

	// 6. Ephemeral Panel Tunnel opens & ?gate=<token> unlocks even from an outside IP until closed!
	recOpen := doReq(srv, "POST", "/api/v1/security/ephemeral-tunnel/open", adminTok, map[string]any{"ttl_minutes": 15}, nil, gateCookie)
	if recOpen.Code != http.StatusOK {
		t.Fatalf("open ephemeral tunnel failed: %d %s", recOpen.Code, recOpen.Body.String())
	}
	var ephRes struct {
		Ephemeral modules.EphemeralTunnelState `json:"ephemeral"`
	}
	_ = json.Unmarshal(recOpen.Body.Bytes(), &ephRes)
	if !ephRes.Ephemeral.Active || !strings.Contains(ephRes.Ephemeral.AccessURL, "?gate=") {
		t.Fatalf("unexpected ephemeral state: %+v", ephRes.Ephemeral)
	}
	gateParam := strings.SplitN(ephRes.Ephemeral.AccessURL, "?gate=", 2)[1]

	// Outside IP uses one-time ?gate=... -> gets ephemeral cookie -> accesses panel cleanly!
	recEphKnock := doReq(srv, "GET", "/?gate="+gateParam, "", nil, map[string]string{"X-Forwarded-For": "198.51.100.77"})
	if recEphKnock.Code != http.StatusFound || len(recEphKnock.Result().Cookies()) == 0 {
		t.Fatalf("expected ephemeral gate redirect, got %d", recEphKnock.Code)
	}
	ephCookie := recEphKnock.Result().Cookies()[0]
	recEphOK := doReq(srv, "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{"X-Forwarded-For": "198.51.100.77"}, ephCookie)
	if recEphOK.Code != http.StatusOK {
		t.Fatalf("expected outside IP with active ephemeral cookie to succeed, got %d", recEphOK.Code)
	}

	// Close ephemeral tunnel -> outside IP cookie MUST immediately be rejected (404)!
	recClose := doReq(srv, "POST", "/api/v1/security/ephemeral-tunnel/close", adminTok, nil, nil, gateCookie)
	if recClose.Code != http.StatusOK {
		t.Fatalf("close ephemeral failed: %d", recClose.Code)
	}
	recEphClosed := doReq(srv, "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{"X-Forwarded-For": "198.51.100.77"}, ephCookie)
	if recEphClosed.Code != http.StatusNotFound {
		t.Fatalf("expected closed ephemeral tunnel cookie to be rejected with 404, got %d", recEphClosed.Code)
	}
}

func TestMultiRoleFullModuleMatrixAndTenantIsolation(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// 1. Setup Admin (root) with demo reseller + customers
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@rbac.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": true,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var adminSetup struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminSetup)
	adminTok := adminSetup.Token

	// Create Reseller, CustomerA (under Reseller), and CustomerB (under Admin)
	pkgsRec := doReq(srv, "GET", "/api/v1/packages", adminTok, nil, nil)
	var pkgs struct {
		Packages []struct{ ID string `json:"id"` } `json:"packages"`
	}
	_ = json.Unmarshal(pkgsRec.Body.Bytes(), &pkgs)
	pkgID := pkgs.Packages[0].ID

	mkUser := func(actorTok, uname, email, role string) (id, tok string) {
		r := doReq(srv, "POST", "/api/v1/users", actorTok, map[string]any{
			"username": uname, "email": email, "password": "UserPass#2026", "role": role, "package_id": pkgID,
		}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("create user %s failed: %d %s", uname, r.Code, r.Body.String())
		}
		var uRes struct {
			User struct{ ID string `json:"id"` } `json:"user"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &uRes)
		l := doReq(srv, "POST", "/api/v1/auth/login", "", map[string]any{"login": uname, "password": "UserPass#2026"}, nil)
		if l.Code != http.StatusOK {
			t.Fatalf("login %s failed: %d %s", uname, l.Code, l.Body.String())
		}
		var lRes struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(l.Body.Bytes(), &lRes)
		return uRes.User.ID, lRes.Token
	}

	_, resellerTok := mkUser(adminTok, "bayi1", "bayi1@rbac.test", "reseller")
	_, custATok := mkUser(resellerTok, "musteri_a", "a@rbac.test", "customer")
	_, custBTok := mkUser(adminTok, "musteri_b", "b@rbac.test", "customer")

	// Helper to assert every role can comfortably use its own modules
	testOwnHostingWorkflow := func(roleLabel, tok, domName string) (domID, dnsID, mbID, dbID, bkID, cronID string) {
		// Create domain
		r := doReq(srv, "POST", "/api/v1/domains", tok, map[string]any{
			"name": domName, "runtime_type": "php", "runtime_version": "8.3", "ssl_enabled": true,
		}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create domain failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		var dRes struct{ Domain struct{ ID string `json:"id"` } `json:"domain"` }
		_ = json.Unmarshal(r.Body.Bytes(), &dRes)
		domID = dRes.Domain.ID

		// Subdomain
		r = doReq(srv, "POST", "/api/v1/domains/"+domID+"/subdomains", tok, map[string]any{"prefix": "blog", "runtime_type": "php"}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create subdomain failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		// Per-domain PHP.ini
		r = doReq(srv, "PUT", "/api/v1/domains/"+domID+"/php-settings", tok, map[string]any{"memory_limit": "512M", "upload_max_filesize": "128M"}, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("[%s] update php.ini failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		// Redirect
		r = doReq(srv, "POST", "/api/v1/domains/"+domID+"/redirects", tok, map[string]any{"source_path": "/old", "target_url": "/new", "status_code": 301}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create redirect failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		// DNS
		r = doReq(srv, "POST", "/api/v1/domains/"+domID+"/dns", tok, map[string]any{"record_type": "A", "name": "app", "value": "203.0.113.10", "ttl": 300}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] add DNS failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		var dnsRes struct{ Record struct{ ID string `json:"id"` } `json:"record"` }
		_ = json.Unmarshal(r.Body.Bytes(), &dnsRes)
		dnsID = dnsRes.Record.ID
		// Mailbox
		r = doReq(srv, "POST", "/api/v1/domains/"+domID+"/mailboxes", tok, map[string]any{"local_part": "info", "password": "MailPass#2026", "quota_mb": 512}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create mailbox failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		var mbRes struct{ Mailbox struct{ ID string `json:"id"` } `json:"mailbox"` }
		_ = json.Unmarshal(r.Body.Bytes(), &mbRes)
		mbID = mbRes.Mailbox.ID
		// Database
		dbSlug := strings.ReplaceAll(strings.Split(domName, ".")[0], "-", "_") + "_db"
		r = doReq(srv, "POST", "/api/v1/databases", tok, map[string]any{"engine": "mariadb", "db_name": dbSlug, "db_user": dbSlug + "u", "password": "DbPass#2026"}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create database failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		var dbRes struct{ Database struct{ ID string `json:"id"` } `json:"database"` }
		_ = json.Unmarshal(r.Body.Bytes(), &dbRes)
		dbID = dbRes.Database.ID
		// Domain Files Backup
		r = doReq(srv, "POST", "/api/v1/backups", tok, map[string]any{"domain_id": domID, "target": "local", "scope": "files"}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("[%s] create domain backup failed: %d %s", roleLabel, r.Code, r.Body.String())
		}
		var bkRes struct{ Backup struct{ ID string `json:"id"` } `json:"backup"` }
		_ = json.Unmarshal(r.Body.Bytes(), &bkRes)
		bkID = bkRes.Backup.ID
		// Cron (admin-only until OS user isolation is enabled)
		r = doReq(srv, "POST", "/api/v1/crons", tok, map[string]any{"name": "hourly", "schedule": "0 * * * *", "command": "echo ok"}, nil)
		if roleLabel == "admin" {
			if r.Code != http.StatusCreated {
				t.Fatalf("[%s] create cron failed: %d %s", roleLabel, r.Code, r.Body.String())
			}
			var crRes struct{ Cron struct{ ID string `json:"id"` } `json:"cron"` }
			_ = json.Unmarshal(r.Body.Bytes(), &crRes)
			cronID = crRes.Cron.ID
		} else if r.Code != http.StatusForbidden {
			t.Fatalf("[%s] SECURITY BREACH: non-admin allowed to create cron: got %d (%s)", roleLabel, r.Code, r.Body.String())
		}
		return
	}

	// Admin, Reseller, CustomerA, CustomerB ALL comfortably run their safe hosting stack; privileged exec features are Admin-only!
	admDom, admDNS, admMB, admDB, admBK, admCron := testOwnHostingWorkflow("admin", adminTok, "admin-site.test")
	testOwnHostingWorkflow("reseller", resellerTok, "bayi-site.test")
	custADom, _, _, _, _, _ := testOwnHostingWorkflow("customerA", custATok, "a-site.test")
	custBDom, custBDNS, custBMB, custBDB, custBBK, _ := testOwnHostingWorkflow("customerB", custBTok, "b-site.test")

	// Non-admins MUST be blocked (403) from creating App Processes or Git Deploys (run as panel OS user)
	for _, tc := range []struct {
		label, tok, domID string
	}{
		{"reseller", resellerTok, custADom},
		{"customerA", custATok, custADom},
		{"customerB", custBTok, custBDom},
	} {
		if r := doReq(srv, "POST", "/api/v1/apps/processes", tc.tok, map[string]any{
			"domain_id": tc.domID, "name": "pwn", "runtime": "node", "command": "id",
		}, nil); r.Code != http.StatusForbidden {
			t.Fatalf("[%s] SECURITY BREACH: non-admin allowed on POST /apps/processes: %d", tc.label, r.Code)
		}
		if r := doReq(srv, "POST", "/api/v1/git-deploys", tc.tok, map[string]any{
			"domain_id": tc.domID, "repo_url": "https://github.com/ysfkarakaya/tulparos.git", "branch": "main", "build_cmd": "id",
		}, nil); r.Code != http.StatusForbidden {
			t.Fatalf("[%s] SECURITY BREACH: non-admin allowed on POST /git-deploys: %d", tc.label, r.Code)
		}
	}

	t.Run("Webmail authorization and submission limits", func(t *testing.T) {
		path := "/api/v1/mailboxes/" + custBMB + "/webmail"
		t.Setenv("TULPAR_JMAP_ORIGIN", "")
		if r := doReq(srv, "POST", path, custATok, nil, nil); r.Code != http.StatusForbidden {
			t.Fatalf("cross-account webmail request: %d", r.Code)
		}
		if r := doReq(srv, "POST", path, custBTok, nil, nil); r.Code != http.StatusServiceUnavailable {
			t.Fatalf("no provider: %d", r.Code)
		}
		t.Setenv("TULPAR_JMAP_ORIGIN", "https://127.0.0.1")
		if r := doReq(srv, "POST", path, custBTok, map[string]any{"token": "invalid", "action": "send"}, nil); r.Code != http.StatusUnauthorized {
			t.Fatalf("invalid ticket: %d", r.Code)
		}
		if _, err := srv.store.Writer.Exec("UPDATE mailboxes SET hourly_limit=1 WHERE id=?", custBMB); err != nil {
			t.Fatal(err)
		}
		if !srv.reserveSubmission(t.Context(), custBMB) || srv.reserveSubmission(t.Context(), custBMB) {
			t.Fatal("hourly submission cap")
		}
	})

	t.Run("Database links and domain ownership", func(t *testing.T) {
		const target = "/api/v1/databases/phpmyadmin"
		cfg := map[string]any{"url": "https://db.example.test/pma/"}
		for _, tok := range []string{custATok, resellerTok} {
			if r := doReq(srv, "PUT", target, tok, cfg, nil); r.Code != http.StatusForbidden {
				t.Fatalf("non-admin PMA setup: %d", r.Code)
			}
		}
		if r := doReq(srv, "PUT", target, adminTok, cfg, nil); r.Code != http.StatusOK {
			t.Fatalf("admin PMA setup: %d %s", r.Code, r.Body)
		}
		if r := doReq(srv, "GET", "/api/v1/databases", custATok, nil, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "https://db.example.test/pma/index.php") {
			t.Fatalf("missing PMA link: %d", r.Code)
		}
		const dbPath = "/api/v1/databases/"
		for _, tc := range []struct {
			token, db, domain string
			code              int
		}{
			{custBTok, custBDB, admDom, http.StatusForbidden},
			{adminTok, admDB, custBDom, http.StatusBadRequest},
			{adminTok, admDB, admDom, http.StatusOK},
		} {
			r := doReq(srv, "PATCH", dbPath+tc.db, tc.token, map[string]any{"domain_id": tc.domain}, nil)
			if r.Code != tc.code {
				t.Fatalf("database binding: got %d, want %d (%s)", r.Code, tc.code, r.Body)
			}
		}
		var bound string
		if err := srv.store.Reader.QueryRow("SELECT domain_id FROM hosted_databases WHERE id=?", admDB).Scan(&bound); err != nil || bound != admDom {
			t.Fatalf("saved domain: %q, %v", bound, err)
		}
	})

	// Reseller CAN inspect/manage their own customerA's domain, but CANNOT touch customerB's domain!
	if r := doReq(srv, "GET", "/api/v1/domains/"+custADom+"/dns", resellerTok, nil, nil); r.Code != http.StatusOK {
		t.Fatalf("expected reseller to access own customerA domain, got %d", r.Code)
	}
	if r := doReq(srv, "GET", "/api/v1/domains/"+custBDom+"/dns", resellerTok, nil, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected reseller blocked from unrelated customerB domain (403), got %d", r.Code)
	}

	// Strict IDOR / Cross-Tenant Attack Matrix: CustomerA MUST be blocked (403) from touching Admin or CustomerB resources!
	idorChecks := []struct {
		method, path string
	}{
		{"DELETE", "/api/v1/domains/" + admDom},
		{"DELETE", "/api/v1/domains/" + custBDom},
		{"DELETE", "/api/v1/dns/" + admDNS},
		{"DELETE", "/api/v1/dns/" + custBDNS},
		{"DELETE", "/api/v1/mailboxes/" + admMB},
		{"DELETE", "/api/v1/mailboxes/" + custBMB},
		{"DELETE", "/api/v1/databases/" + admDB},
		{"DELETE", "/api/v1/databases/" + custBDB},
		{"DELETE", "/api/v1/backups/" + admBK},
		{"DELETE", "/api/v1/backups/" + custBBK},
		{"DELETE", "/api/v1/crons/" + admCron},
		{"POST", "/api/v1/crons/" + admCron + "/run"},
		// Admin-only control plane endpoints MUST return 403 for both Customer & Reseller!
		{"GET", "/api/v1/security/shield"},
		{"GET", "/api/v1/nodes"},
		{"GET", "/api/v1/system/reconcile"},
	}
	for _, chk := range idorChecks {
		if r := doReq(srv, chk.method, chk.path, custATok, nil, nil); r.Code != http.StatusForbidden {
			t.Fatalf("RBAC/IDOR BREACH for customerA on %s %s: expected 403, got %d (%s)", chk.method, chk.path, r.Code, r.Body.String())
		}
	}
	for _, adminPath := range []string{"/api/v1/security/shield", "/api/v1/nodes", "/api/v1/system/reconcile", "/api/v1/crons", "/api/v1/apps/processes", "/api/v1/git-deploys"} {
		if r := doReq(srv, "GET", adminPath, resellerTok, nil, nil); r.Code != http.StatusForbidden {
			t.Fatalf("RBAC BREACH for reseller on GET %s: expected 403, got %d", adminPath, r.Code)
		}
	}
	// CustomerA cannot create a panel-wide backup (domain_id == "")!
	if r := doReq(srv, "POST", "/api/v1/backups", custATok, map[string]any{"target": "local", "scope": "full"}, nil); r.Code == http.StatusCreated {
		t.Fatalf("SECURITY BREACH: customerA was allowed to create a panel-wide backup!")
	}
}

func TestSecurityHardeningIPSpoofingBruteForceAndWSOrigin(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// Setup admin
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@sec.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	adminTok := setupRes.Token

	doFrom := func(remoteAddr, method, path, token string, body any, headers map[string]string) *httptest.ResponseRecorder {
		var rBody io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rBody = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rBody)
		req.RemoteAddr = remoteAddr
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}

	// 1. Brute-force guard cannot be bypassed by rotating X-Forwarded-For / CF-Connecting-IP from an untrusted peer!
	for i := 0; i < 6; i++ {
		r := doFrom("198.51.100.25:40000", "POST", "/api/v1/auth/login", "", map[string]any{
			"login": "rootadmin", "password": "WrongPassword!",
		}, map[string]string{
			"X-Forwarded-For":  "203.0.113." + string(rune('1'+i)),
			"CF-Connecting-IP": "203.0.113." + string(rune('1'+i)),
		})
		if i == 5 && r.Code != http.StatusTooManyRequests {
			t.Fatalf("expected brute-force 429 lockout despite spoofed headers, got %d: %s", r.Code, r.Body.String())
		}
	}

	// 2. Tunnel-Only Mode + IP Whitelist + Country Whitelist cannot be bypassed by spoofed CF-Connecting-IP/CF-IPCountry!
	saveRec := doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"tunnel_only_mode":      true,
		"ip_whitelist_enabled":  true,
		"ip_whitelist_csv":      "127.0.0.1, 10.20.30.0/24",
		"country_whitelist_csv": "TR",
		"stealth_drop_mode":     "404",
	}, nil)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save shield failed: %d %s", saveRec.Code, saveRec.Body.String())
	}

	// Untrusted peer spoofing CF-Connecting-IP: 127.0.0.1 + CF-IPCountry: TR MUST be blocked!
	spoofTunnel := doFrom("198.51.100.77:55555", "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{
		"CF-Connecting-IP": "127.0.0.1",
		"X-Forwarded-For":  "127.0.0.1",
		"CF-IPCountry":     "TR",
	})
	if spoofTunnel.Code != http.StatusNotFound {
		t.Fatalf("SECURITY BREACH: untrusted peer bypassed Tunnel-Only Mode via spoofed headers! got %d", spoofTunnel.Code)
	}

	// Disable tunnel-only mode to test IP/Country whitelist separately
	saveRec = doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"tunnel_only_mode":      false,
		"ip_whitelist_enabled":  true,
		"ip_whitelist_csv":      "10.20.30.0/24",
		"country_whitelist_csv": "TR",
		"stealth_drop_mode":     "404",
	}, nil)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("update shield failed: %d", saveRec.Code)
	}

	// Untrusted peer spoofing whitelisted IP + TR country MUST be blocked!
	spoofWL := doFrom("198.51.100.77:55555", "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{
		"CF-Connecting-IP": "10.20.30.5",
		"CF-IPCountry":     "TR",
	})
	if spoofWL.Code != http.StatusNotFound {
		t.Fatalf("SECURITY BREACH: untrusted peer bypassed IP/Country whitelist via spoofed headers! got %d", spoofWL.Code)
	}

	// Real Cloudflare edge IP (104.16.1.5) forwarding whitelisted IP + TR country IS trusted!
	cfReal := doFrom("104.16.1.5:443", "GET", "/api/v1/auth/me", adminTok, nil, map[string]string{
		"CF-Connecting-IP": "10.20.30.5",
		"CF-IPCountry":     "TR",
	})
	if cfReal.Code != http.StatusOK {
		t.Fatalf("expected trusted Cloudflare peer with allowed client IP/country to succeed, got %d: %s", cfReal.Code, cfReal.Body.String())
	}

	// 3. WebSocket Terminal CheckOrigin rejects cross-origin requests in production mode!
	srv.cfg.Dev = false
	evilWS := httptest.NewRequest("GET", "https://panel.tulpar.test/api/v1/terminal/ws", nil)
	evilWS.Host = "panel.tulpar.test"
	evilWS.Header.Set("Origin", "https://evil.attacker.test")
	if srv.checkWSOrigin(evilWS) {
		t.Fatalf("SECURITY BREACH: WebSocket CheckOrigin accepted cross-origin request!")
	}

	goodWS := httptest.NewRequest("GET", "https://panel.tulpar.test/api/v1/terminal/ws", nil)
	goodWS.Host = "panel.tulpar.test"
	goodWS.Header.Set("Origin", "https://panel.tulpar.test")
	if !srv.checkWSOrigin(goodWS) {
		t.Fatalf("expected WebSocket CheckOrigin to allow same-origin request")
	}
}

func TestTelegramAutoChatIDMagicLoginAndSessions(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// Setup admin
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@magic.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	adminTok := setupRes.Token

	// 1. Mock Telegram getUpdates -> Auto Chat ID Detection
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getUpdates") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true,"result":[{"update_id":101,"message":{"chat":{"id":77441122,"username":"yusuf_op","first_name":"Yusuf"},"text":"/start"}}]}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgSrv.Close()
	origTG := modules.TelegramAPIBaseURL
	modules.TelegramAPIBaseURL = tgSrv.URL
	defer func() { modules.TelegramAPIBaseURL = origTG }()

	recDet := doReq(srv, "POST", "/api/v1/security/telegram/detect-chat-id", adminTok, map[string]any{
		"bot_token": "99999:MOCKBOTTOKEN",
	}, nil)
	if recDet.Code != http.StatusOK {
		t.Fatalf("detect chat id failed: %d %s", recDet.Code, recDet.Body.String())
	}
	var detRes struct {
		ChatID string `json:"chat_id"`
		Sender string `json:"sender"`
	}
	_ = json.Unmarshal(recDet.Body.Bytes(), &detRes)
	if detRes.ChatID != "77441122" || detRes.Sender == "" {
		t.Fatalf("unexpected detected chat: %+v", detRes)
	}

	// 2. Generate single-use Magic Login link (even with stealth enabled!)
	recSave := doReq(srv, "PUT", "/api/v1/security/shield", adminTok, map[string]any{
		"stealth_enabled":   true,
		"stealth_path":      "/gizli-magic-kapi",
		"stealth_drop_mode": "404",
	}, nil)
	if recSave.Code != http.StatusOK {
		t.Fatalf("enable stealth failed: %d %s", recSave.Code, recSave.Body.String())
	}
	recKnock := doReq(srv, "GET", "/gizli-magic-kapi", "", nil, nil)
	gateCookie := recKnock.Result().Cookies()[0]

	recMagic := doReq(srv, "POST", "/api/v1/security/magic-link", adminTok, nil, nil, gateCookie)
	if recMagic.Code != http.StatusOK {
		t.Fatalf("create magic link failed: %d %s", recMagic.Code, recMagic.Body.String())
	}
	var magicRes struct {
		MagicURL string `json:"magic_url"`
	}
	_ = json.Unmarshal(recMagic.Body.Bytes(), &magicRes)
	if !strings.Contains(magicRes.MagicURL, "/api/v1/auth/magic?token=") {
		t.Fatalf("unexpected magic URL: %s", magicRes.MagicURL)
	}
	magicPath := magicRes.MagicURL[strings.Index(magicRes.MagicURL, "/api/v1/auth/magic"):]

	// First use succeeds (302 + sets tulpar_session & tulpar_gate cookies!)
	recUse1 := doReq(srv, "GET", magicPath, "", nil, nil)
	if recUse1.Code != http.StatusFound {
		t.Fatalf("expected 302 on first magic login, got %d (%s)", recUse1.Code, recUse1.Body.String())
	}
	var magicSessionCookie, magicGateCookie *http.Cookie
	for _, c := range recUse1.Result().Cookies() {
		if c.Name == "tulpar_session" {
			magicSessionCookie = c
		}
		if c.Name == "tulpar_gate" {
			magicGateCookie = c
		}
	}
	if magicSessionCookie == nil || magicGateCookie == nil {
		t.Fatalf("expected both tulpar_session and tulpar_gate cookies, got %+v", recUse1.Result().Cookies())
	}
	// Verify magic session works on /api/v1/auth/me!
	recMe := doReq(srv, "GET", "/api/v1/auth/me", "", nil, nil, magicSessionCookie, magicGateCookie)
	if recMe.Code != http.StatusOK {
		t.Fatalf("magic session auth/me failed: %d %s", recMe.Code, recMe.Body.String())
	}

	// Second use (replay attack) MUST fail with 404!
	recUse2 := doReq(srv, "GET", magicPath, "", nil, nil)
	if recUse2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on magic token replay, got %d", recUse2.Code)
	}

	// 3. Active Sessions: list (should have >= 2 sessions: adminTok + magicSession), revoke single, revoke all others!
	recSess := doReq(srv, "GET", "/api/v1/auth/sessions", adminTok, nil, nil, gateCookie)
	if recSess.Code != http.StatusOK {
		t.Fatalf("list sessions failed: %d %s", recSess.Code, recSess.Body.String())
	}
	var sessRes struct {
		Sessions []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"sessions"`
	}
	_ = json.Unmarshal(recSess.Body.Bytes(), &sessRes)
	if len(sessRes.Sessions) < 2 {
		t.Fatalf("expected at least 2 active sessions, got %d", len(sessRes.Sessions))
	}

	// Revoke all other sessions -> magicSession MUST immediately become invalid (401), adminTok stays valid (200)!
	recRevAll := doReq(srv, "POST", "/api/v1/auth/sessions/revoke-all", adminTok, map[string]any{"keep_current": true}, nil, gateCookie)
	if recRevAll.Code != http.StatusOK {
		t.Fatalf("revoke-all failed: %d %s", recRevAll.Code, recRevAll.Body.String())
	}
	recMagicDead := doReq(srv, "GET", "/api/v1/auth/me", "", nil, nil, magicSessionCookie, magicGateCookie)
	if recMagicDead.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked magic session to return 401, got %d", recMagicDead.Code)
	}
	recAdminAlive := doReq(srv, "GET", "/api/v1/auth/me", adminTok, nil, nil, gateCookie)
	if recAdminAlive.Code != http.StatusOK {
		t.Fatalf("expected current admin session to stay alive, got %d", recAdminAlive.Code)
	}
}
