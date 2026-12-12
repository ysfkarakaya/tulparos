package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnterprisePlatformSuiteEndToEnd(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// 1. Setup admin + custom White-Label branding
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@ent.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	tok := setupRes.Token

	// Set White-Label brand -> new domain welcome & unmapped host pages should include custom brand!
	_ = doReq(srv, "PATCH", "/api/v1/branding", tok, map[string]any{
		"brand_name": "AnadoluCloud", "accent_color": "#0ea5e9",
	}, nil)

	// 2. Create domain -> check White-Label welcome page!
	dRec := doReq(srv, "POST", "/api/v1/domains", tok, map[string]any{
		"name": "ent.test", "runtime_type": "static", "ssl_enabled": true,
	}, nil)
	if dRec.Code != http.StatusCreated {
		t.Fatalf("create domain failed: %d %s", dRec.Code, dRec.Body.String())
	}
	var dRes struct {
		Domain struct{ ID string } `json:"domain"`
	}
	_ = json.Unmarshal(dRec.Body.Bytes(), &dRes)
	domID := dRes.Domain.ID

	idxRec := doReq(srv, "GET", "/api/v1/domains/"+domID+"/files/content?path=index.html", tok, nil, nil)
	if !strings.Contains(idxRec.Body.String(), "AnadoluCloud") {
		t.Fatalf("expected White-Label brand 'AnadoluCloud' in welcome page, got: %s", idxRec.Body.String()[:min(300, idxRec.Body.Len())])
	}

	// 3. 1-Click Backup + Modify File + 1-Click Restore verifies file restored back!
	_ = doReq(srv, "PUT", "/api/v1/domains/"+domID+"/files/content", tok, map[string]any{
		"path": "important.txt", "content": "ORIGINAL-RESTORE-PAYLOAD",
	}, nil)
	bkRec := doReq(srv, "POST", "/api/v1/backups", tok, map[string]any{"domain_id": domID, "target": "local", "scope": "files"}, nil)
	if bkRec.Code != http.StatusCreated {
		t.Fatalf("create backup failed: %d %s", bkRec.Code, bkRec.Body.String())
	}
	var bkRes struct {
		Backup struct{ ID string } `json:"backup"`
	}
	_ = json.Unmarshal(bkRec.Body.Bytes(), &bkRes)
	// Corrupt / overwrite file, then 1-click restore!
	_ = doReq(srv, "PUT", "/api/v1/domains/"+domID+"/files/content", tok, map[string]any{
		"path": "important.txt", "content": "OVERWRITTEN-BY-ACCIDENT",
	}, nil)
	for _, action := range []string{"verify", "rehearse"} {
		rec := doReq(srv, "POST", "/api/v1/backups/"+bkRes.Backup.ID+"/"+action, tok, nil, nil)
		if rec.Code != 200 {
			t.Fatal(action, rec.Body.String())
		}
	}
	unchanged := doReq(srv, "GET", "/api/v1/domains/"+domID+"/files/content?path=important.txt", tok, nil, nil)
	if !strings.Contains(unchanged.Body.String(), "OVERWRITTEN-BY-ACCIDENT") {
		t.Fatal("drill changed live file")
	}
	restRec := doReq(srv, "POST", "/api/v1/backups/"+bkRes.Backup.ID+"/restore", tok, map[string]any{"domain_id": domID}, nil)
	if restRec.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", restRec.Code, restRec.Body.String())
	}
	afterRec := doReq(srv, "GET", "/api/v1/domains/"+domID+"/files/content?path=important.txt", tok, nil, nil)
	if !strings.Contains(afterRec.Body.String(), "ORIGINAL-RESTORE-PAYLOAD") {
		t.Fatalf("expected restored original content, got: %s", afterRec.Body.String())
	}

	var restored struct {
		Restore struct {
			Safety string `json:"safety_snapshot"`
		} `json:"restore"`
	}
	if err := json.Unmarshal(restRec.Body.Bytes(), &restored); err != nil {
		t.Fatal(err)
	}
	safety, err := zip.OpenReader(restored.Restore.Safety)
	if err != nil {
		t.Fatal(err)
	}
	defer safety.Close()
	before, err := safety.Open("files/important.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
	original, err := io.ReadAll(before)
	if err != nil || string(original) != "OVERWRITTEN-BY-ACCIDENT" {
		t.Fatalf("incorrect pre-restore copy: %q %v", original, err)
	}
	panel := doReq(srv, "POST", "/api/v1/backups", tok, map[string]any{"target": "local", "scope": "full"}, nil)
	if panel.Code != http.StatusCreated {
		t.Fatal(panel.Body.String())
	}
	if err := json.Unmarshal(panel.Body.Bytes(), &bkRes); err != nil {
		t.Fatal(err)
	}
	rejected := doReq(srv, "POST", "/api/v1/backups/"+bkRes.Backup.ID+"/restore", tok, map[string]any{"domain_id": domID}, nil)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("unexpected panel restore response: %s", rejected.Body.String())
	}

	// 4. Backup Retention Policy CRUD
	polRec := doReq(srv, "POST", "/api/v1/backup-policies", tok, map[string]any{
		"domain_id": domID, "schedule_cron": "0 3 * * *", "scope": "files", "target": "local", "retention_count": 7,
	}, nil)
	if polRec.Code != http.StatusCreated {
		t.Fatalf("create policy failed: %d %s", polRec.Code, polRec.Body.String())
	}
	if r := doReq(srv, "GET", "/api/v1/backup-policies", tok, nil, nil); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "0 3 * * *") {
		t.Fatalf("list policies failed: %d %s", r.Code, r.Body.String())
	}

	// 5. Uptime Monitor against a live local httptest server
	liveTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	}))
	defer liveTarget.Close()
	monRec := doReq(srv, "POST", "/api/v1/domains/"+domID+"/monitor/check", tok, map[string]any{"check_url": liveTarget.URL}, nil)
	if monRec.Code != http.StatusOK || !strings.Contains(monRec.Body.String(), `"last_status_code":200`) {
		t.Fatalf("uptime check failed: %d %s", monRec.Code, monRec.Body.String())
	}

	// 6. Site Analytics after hitting SiteRouter via trusted local proxy
	sr1 := httptest.NewRequest("GET", "http://ent.test/", nil)
	sr1.Host = "ent.test"
	sr1.RemoteAddr = "127.0.0.1:4444"
	sr1.Header.Set("CF-Connecting-IP", "198.51.100.44")
	srv.siteRouter.ServeHTTP(httptest.NewRecorder(), sr1)
	anRec := doReq(srv, "GET", "/api/v1/domains/"+domID+"/analytics", tok, nil, nil)
	if anRec.Code != http.StatusOK || !strings.Contains(anRec.Body.String(), "198.51.100.44") {
		t.Fatalf("analytics failed: %d %s", anRec.Code, anRec.Body.String())
	}

	// 7. 1-Click App Catalog (Laravel + n8n) & PM2 App Process creation
	catRec := doReq(srv, "GET", "/api/v1/apps/catalog", tok, nil, nil)
	if catRec.Code != http.StatusOK || !strings.Contains(catRec.Body.String(), "uptime-kuma") {
		t.Fatalf("catalog failed: %d", catRec.Code)
	}
	instRec := doReq(srv, "POST", "/api/v1/domains/"+domID+"/apps/install", tok, map[string]any{"app_id": "n8n"}, nil)
	if instRec.Code != http.StatusCreated || !strings.Contains(instRec.Body.String(), "docker-compose.yml") {
		t.Fatalf("install n8n failed: %d %s", instRec.Code, instRec.Body.String())
	}
	procRec := doReq(srv, "POST", "/api/v1/apps/processes", tok, map[string]any{
		"domain_id": domID, "name": "api-worker", "runtime": "node", "command": "echo hello", "auto_restart": false,
	}, nil)
	if procRec.Code != http.StatusCreated {
		t.Fatalf("create app process failed: %d %s", procRec.Code, procRec.Body.String())
	}

	// 8. Webmail Config & Test Email
	if r := doReq(srv, "PUT", "/api/v1/mail/webmail", tok, map[string]any{"enabled": true, "provider": "snappymail", "url": "https://mail.ent.test"}, nil); r.Code != http.StatusOK {
		t.Fatalf("save webmail failed: %d", r.Code)
	}
	if r := doReq(srv, "POST", "/api/v1/mail/send-test", tok, map[string]any{"from": "info@ent.test", "to": "user@example.com"}, nil); r.Code != http.StatusOK {
		t.Fatalf("send test email failed: %d %s", r.Code, r.Body.String())
	}

	// 9. Notifications Center (restore & app install already generated notifications!)
	ntfRec := doReq(srv, "GET", "/api/v1/notifications", tok, nil, nil)
	if ntfRec.Code != http.StatusOK || !strings.Contains(ntfRec.Body.String(), "Yedek Geri Yüklendi") {
		t.Fatalf("expected restore notification, got: %d %s", ntfRec.Code, ntfRec.Body.String())
	}
	if r := doReq(srv, "POST", "/api/v1/notifications/read-all", tok, nil, nil); r.Code != http.StatusOK {
		t.Fatalf("read-all notifications failed: %d", r.Code)
	}

	// 10. Server Migration Pack (.tulparpack Export -> Wrong Passphrase rejected -> Dry-Run Import verified!)
	expRec := doReq(srv, "POST", "/api/v1/system/export-pack", tok, map[string]any{"passphrase": "SuperSecretPack#2026"}, nil)
	if expRec.Code != http.StatusOK || !strings.Contains(expRec.Body.String(), `"format": "tulparpack"`) {
		t.Fatalf("export pack failed: %d %s", expRec.Code, expRec.Body.String())
	}
	packBytes := expRec.Body.Bytes()

	uploadPack := func(pass string, dry string) *httptest.ResponseRecorder {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		_ = mw.WriteField("passphrase", pass)
		_ = mw.WriteField("dry_run", dry)
		fw, _ := mw.CreateFormFile("pack", "backup.tulparpack")
		_, _ = fw.Write(packBytes)
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/system/import-pack", &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	if bad := uploadPack("WrongPassphrase123", "1"); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected wrong passphrase to fail with 400, got %d", bad.Code)
	}
	good := uploadPack("SuperSecretPack#2026", "1")
	if good.Code != http.StatusOK || !strings.Contains(good.Body.String(), `"domains_found":1`) {
		t.Fatalf("dry-run import pack failed: %d %s", good.Code, good.Body.String())
	}
}
