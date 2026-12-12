package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDomainsProFileManagerBulkCloneProtectionsAndLogs(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	// 1. Setup admin
	rec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@dompro.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	tok := setupRes.Token

	// 2. Create domain with Laravel Blueprint -> auto sets custom_root_subpath="public" and writes public/index.php
	rec = doReq(srv, "POST", "/api/v1/domains", tok, map[string]any{
		"name":            "prosite.test",
		"blueprint":       "laravel",
		"runtime_type":    "php",
		"runtime_version": "8.3",
		"ssl_enabled":     true,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create domain failed: %d %s", rec.Code, rec.Body.String())
	}
	var dRes struct {
		Domain struct {
			ID                string `json:"id"`
			CustomRootSubpath string `json:"custom_root_subpath"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dRes)
	domID := dRes.Domain.ID
	if dRes.Domain.CustomRootSubpath != "public" {
		t.Fatalf("expected laravel blueprint custom_root_subpath='public', got %q", dRes.Domain.CustomRootSubpath)
	}

	t.Run("editor revisions", func(t *testing.T) {
		endpoint := "/api/v1/domains/" + domID + "/files/content"
		save := func(content string, headers map[string]string, want int) {
			r := doReq(srv, "PUT", endpoint, tok, map[string]string{"path": "draft.ts", "content": content}, headers)
			if r.Code != want {
				t.Fatalf("save: %d %s", r.Code, r.Body.String())
			}
		}
		create := map[string]string{"If-None-Match": "*"}
		save("original", create, 200)
		save("duplicate", create, 412)
		read := func() string {
			r := doReq(srv, "GET", endpoint+"?path=draft.ts", tok, nil, nil)
			tag := r.Header().Get("ETag")
			if r.Code != 200 || tag == "" {
				t.Fatal(r.Code, tag)
			}
			return tag
		}
		match := map[string]string{"If-Match": read()}
		save("updated", match, 200)
		save("stale", match, 412)
		if read() != editorETag("updated") {
			t.Fatal("stale write replaced newer file")
		}
	})

	// 3. File Manager Pro: Multipart Upload -> Download -> Rename -> Copy -> Compress -> Extract
	var mb bytes.Buffer
	mw := multipart.NewWriter(&mb)
	_ = mw.WriteField("path", "public")
	fw, _ := mw.CreateFormFile("files", "hello.txt")
	_, _ = fw.Write([]byte("Merhaba TulparOS Pro File Manager!"))
	_ = mw.Close()

	upReq := httptest.NewRequest("POST", "/api/v1/domains/"+domID+"/files/upload", &mb)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+tok)
	upRec := httptest.NewRecorder()
	srv.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}

	// Download uploaded file
	dlRec := doReq(srv, "GET", "/api/v1/domains/"+domID+"/files/download?path=public/hello.txt", tok, nil, nil)
	if dlRec.Code != http.StatusOK || !strings.Contains(dlRec.Body.String(), "TulparOS Pro File Manager") {
		t.Fatalf("download failed: %d %s", dlRec.Code, dlRec.Body.String())
	}

	// Copy + Rename
	if r := doReq(srv, "POST", "/api/v1/domains/"+domID+"/files/copy", tok, map[string]any{"from": "public/hello.txt", "to": "public/copied.txt"}, nil); r.Code != http.StatusCreated {
		t.Fatalf("copy failed: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(srv, "POST", "/api/v1/domains/"+domID+"/files/rename", tok, map[string]any{"from": "public/copied.txt", "to": "public/renamed.txt"}, nil); r.Code != http.StatusOK {
		t.Fatalf("rename failed: %d %s", r.Code, r.Body.String())
	}

	// Compress multiple files -> Extract into subfolder
	if r := doReq(srv, "POST", "/api/v1/domains/"+domID+"/files/compress", tok, map[string]any{
		"paths": []string{"public/hello.txt", "public/renamed.txt"}, "dest_zip": "bundle.zip",
	}, nil); r.Code != http.StatusCreated {
		t.Fatalf("compress failed: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(srv, "POST", "/api/v1/domains/"+domID+"/files/extract", tok, map[string]any{
		"archive": "bundle.zip", "dest": "extracted",
	}, nil); r.Code != http.StatusOK {
		t.Fatalf("extract failed: %d %s", r.Code, r.Body.String())
	}
	dlExt := doReq(srv, "GET", "/api/v1/domains/"+domID+"/files/download?path=extracted/renamed.txt", tok, nil, nil)
	if dlExt.Code != http.StatusOK {
		t.Fatalf("expected extracted file to exist, got %d", dlExt.Code)
	}

	// Disk usage endpoint
	diskRec := doReq(srv, "GET", "/api/v1/domains/"+domID+"/disk", tok, nil, nil)
	if diskRec.Code != http.StatusOK {
		t.Fatalf("disk usage failed: %d", diskRec.Code)
	}

	// 4. Clone domain to staging subdomain (copies files & settings!)
	cloneRec := doReq(srv, "POST", "/api/v1/domains/"+domID+"/clone", tok, map[string]any{
		"prefix": "staging", "copy_files": true, "auto_publish": false,
	}, nil)
	if cloneRec.Code != http.StatusCreated {
		t.Fatalf("clone failed: %d %s", cloneRec.Code, cloneRec.Body.String())
	}
	var cloneRes struct {
		Domain      struct{ ID, Name string } `json:"domain"`
		CopiedFiles int                       `json:"copied_files"`
	}
	_ = json.Unmarshal(cloneRec.Body.Bytes(), &cloneRes)
	if cloneRes.Domain.Name != "staging.prosite.test" || cloneRes.CopiedFiles < 2 {
		t.Fatalf("unexpected clone result: %+v", cloneRes)
	}

	// 5. Bulk update PHP version across both domains
	bulkRec := doReq(srv, "POST", "/api/v1/domains/bulk", tok, map[string]any{
		"ids":    []string{domID, cloneRes.Domain.ID},
		"action": "set_php",
		"value":  "8.4",
	}, nil)
	if bulkRec.Code != http.StatusOK || !strings.Contains(bulkRec.Body.String(), `"updated":2`) {
		t.Fatalf("bulk update failed: %d %s", bulkRec.Code, bulkRec.Body.String())
	}

	// 6. Site Router Real Enforcement: IP Blocker (403) + Directory Basic Auth (401 -> 200) + Custom Maintenance (503) + Live Logs!
	// Create a static index inside public/admin/index.html + public/index.html
	_ = doReq(srv, "PUT", "/api/v1/domains/"+domID+"/files/content", tok, map[string]any{"path": "public/index.html", "content": "<h1>PUBLIC HOME</h1>"}, nil)
	_ = doReq(srv, "PUT", "/api/v1/domains/"+domID+"/files/content", tok, map[string]any{"path": "public/admin/index.html", "content": "<h1>SECRET ADMIN</h1>"}, nil)
	// Switch runtime to static so SiteRouter serves index.html directly without needing php binary in test
	_ = doReq(srv, "PATCH", "/api/v1/domains/"+domID, tok, map[string]any{
		"runtime_type":        "static",
		"blocked_ips_csv":     "203.0.113.99",
		"maintenance_title":   "Özel Bakım Başlığı",
		"maintenance_message": "5 dakika sonra yayındayız.",
	}, nil)
	// Add Basic Auth protection on /admin
	protRec := doReq(srv, "POST", "/api/v1/domains/"+domID+"/protections", tok, map[string]any{
		"path_prefix": "/admin", "username": "boss", "password": "Secret#123", "realm": "Admin Panel",
	}, nil)
	if protRec.Code != http.StatusCreated {
		t.Fatalf("create protection failed: %d %s", protRec.Code, protRec.Body.String())
	}

	// 6a. Blocked IP via trusted local cloudflared proxy -> 403 Forbidden
	srReq := httptest.NewRequest("GET", "http://prosite.test/", nil)
	srReq.Host = "prosite.test"
	srReq.RemoteAddr = "127.0.0.1:4444"
	srReq.Header.Set("CF-Connecting-IP", "203.0.113.99")
	srRec := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srRec, srReq)
	if srRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for blocked IP, got %d", srRec.Code)
	}
	// 6a-2. Blocked peer trying to spoof CF-Connecting-IP to an allowed IP MUST still be blocked (403)
	srSpoof := httptest.NewRequest("GET", "http://prosite.test/", nil)
	srSpoof.Host = "prosite.test"
	srSpoof.RemoteAddr = "203.0.113.99:55555"
	srSpoof.Header.Set("CF-Connecting-IP", "127.0.0.1")
	srSpoofRec := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srSpoofRec, srSpoof)
	if srSpoofRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when blocked peer spoofs CF-Connecting-IP, got %d", srSpoofRec.Code)
	}

	// 6b. Protected /admin without credentials -> 401 Unauthorized
	srReq2 := httptest.NewRequest("GET", "http://prosite.test/admin/", nil)
	srReq2.Host = "prosite.test"
	srReq2.RemoteAddr = "127.0.0.1:4444"
	srRec2 := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srRec2, srReq2)
	if srRec2.Code != http.StatusUnauthorized || !strings.Contains(srRec2.Header().Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("expected 401 Basic Auth on /admin, got %d hdr=%q", srRec2.Code, srRec2.Header().Get("WWW-Authenticate"))
	}

	// 6c. Protected /admin WITH valid credentials -> 200 OK
	srReq3 := httptest.NewRequest("GET", "http://prosite.test/admin/", nil)
	srReq3.Host = "prosite.test"
	srReq3.SetBasicAuth("boss", "Secret#123")
	srRec3 := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srRec3, srReq3)
	if srRec3.Code != http.StatusOK || !strings.Contains(srRec3.Body.String(), "SECRET ADMIN") {
		t.Fatalf("expected 200 on /admin with valid Basic Auth, got %d %s", srRec3.Code, srRec3.Body.String())
	}

	// 6d. Enable Maintenance Mode -> 503 with custom title & message
	_ = doReq(srv, "POST", "/api/v1/domains/bulk", tok, map[string]any{"ids": []string{domID}, "action": "maintenance_on"}, nil)
	srReq4 := httptest.NewRequest("GET", "http://prosite.test/", nil)
	srReq4.Host = "prosite.test"
	srRec4 := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srRec4, srReq4)
	if srRec4.Code != http.StatusServiceUnavailable || !strings.Contains(srRec4.Body.String(), "Özel Bakım Başlığı") {
		t.Fatalf("expected 503 custom maintenance page, got %d %s", srRec4.Code, srRec4.Body.String())
	}

	// 6e. Domain Live Logs API returns recorded entries & errors_only=1 filters strictly 4xx/5xx!
	logAll := doReq(srv, "GET", "/api/v1/domains/"+domID+"/logs", tok, nil, nil)
	logErr := doReq(srv, "GET", "/api/v1/domains/"+domID+"/logs?errors_only=1", tok, nil, nil)
	var allParsed, errParsed struct {
		Entries []struct {
			Status  int  `json:"status"`
			IsError bool `json:"is_error"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(logAll.Body.Bytes(), &allParsed)
	_ = json.Unmarshal(logErr.Body.Bytes(), &errParsed)
	if len(allParsed.Entries) < 4 {
		t.Fatalf("expected >=4 live domain log entries, got %d", len(allParsed.Entries))
	}
	if len(errParsed.Entries) < 3 {
		t.Fatalf("expected >=3 error entries (403, 401, 503), got %d", len(errParsed.Entries))
	}
	for _, e := range errParsed.Entries {
		if !e.IsError || e.Status < 400 {
			t.Fatalf("errors_only returned non-error status: %+v", e)
		}
	}

	// 6f. Unmapped host (DNS points here, no domain configured) -> 404 branded page with ZERO tenant leakage!
	srReqUnmapped := httptest.NewRequest("GET", "http://orphan.example.test/", nil)
	srReqUnmapped.Host = "orphan.example.test"
	srRecUnmapped := httptest.NewRecorder()
	srv.siteRouter.ServeHTTP(srRecUnmapped, srReqUnmapped)
	if srRecUnmapped.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unmapped host, got %d", srRecUnmapped.Code)
	}
	unmappedBody := srRecUnmapped.Body.String()
	if !strings.Contains(unmappedBody, "orphan.example.test") || !strings.Contains(unmappedBody, "Alan Adı Henüz Yapılandırılmadı") {
		t.Fatalf("expected branded unmapped host page, got: %s", unmappedBody[:min(200, len(unmappedBody))])
	}
	if strings.Contains(unmappedBody, "prosite.test") {
		t.Fatalf("SECURITY BREACH: unmapped host page leaked existing tenant domain prosite.test!")
	}
}
