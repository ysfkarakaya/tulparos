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

func TestProWebmailSuiteAndDatabaseDomainBinding(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()

	setupRec := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "rootadmin", "email": "root@mailpro.test", "password": "StrongPass#2026", "locale": "tr", "seed_demo": false,
	}, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	var setupRes struct{ Token string `json:"token"` }
	_ = json.Unmarshal(setupRec.Body.Bytes(), &setupRes)
	tok := setupRes.Token

	// 1. Create domain + 2 mailboxes (alice & bob) + 1 database linked to domain
	domRec := doReq(srv, "POST", "/api/v1/domains", tok, map[string]any{
		"name": "mailpro.test", "runtime_type": "php", "runtime_version": "8.3",
	}, nil)
	if domRec.Code != http.StatusCreated {
		t.Fatalf("create domain failed: %d %s", domRec.Code, domRec.Body.String())
	}
	var domBody struct {
		Domain struct{ ID string `json:"id"` } `json:"domain"`
	}
	_ = json.Unmarshal(domRec.Body.Bytes(), &domBody)
	domID := domBody.Domain.ID

	dbRec := doReq(srv, "POST", "/api/v1/databases", tok, map[string]any{
		"engine": "mariadb", "domain_id": domID, "db_name": "mailpro_db", "db_user": "mailpro_usr", "password": "StrongDbPassword123!",
	}, nil)
	if dbRec.Code != http.StatusCreated {
		t.Fatalf("create db failed: %d %s", dbRec.Code, dbRec.Body.String())
	}
	// Verify GET /api/v1/databases returns enriched domain_name!
	listDB := doReq(srv, "GET", "/api/v1/databases", tok, nil, nil)
	if listDB.Code != http.StatusOK || !strings.Contains(listDB.Body.String(), `"domain_name":"mailpro.test"`) {
		t.Fatalf("expected enriched domain_name in GET /api/v1/databases, got: %d %s", listDB.Code, listDB.Body.String())
	}

	mkBox := func(local string) string {
		r := doReq(srv, "POST", "/api/v1/domains/"+domID+"/mailboxes", tok, map[string]any{
			"local_part": local, "password": "MailPassword123!", "quota_mb": 512, "hourly_limit": 50,
		}, nil)
		if r.Code != http.StatusCreated {
			t.Fatalf("create mailbox %s failed: %d %s", local, r.Code, r.Body.String())
		}
		var mb struct {
			Mailbox struct{ ID string `json:"id"` } `json:"mailbox"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &mb)
		return mb.Mailbox.ID
	}
	aliceID := mkBox("alice")
	bobID := mkBox("bob")

	// 2. Webmail Engines Catalog
	engRec := doReq(srv, "GET", "/api/v1/mail/webmail/engines", tok, nil, nil)
	if engRec.Code != http.StatusOK || !strings.Contains(engRec.Body.String(), `"roundcube"`) || !strings.Contains(engRec.Body.String(), `"snappymail"`) {
		t.Fatalf("expected roundcube and snappymail in engines list: %d %s", engRec.Code, engRec.Body.String())
	}

	// 3. Connect Devices XML downloads (.mobileconfig & autoconfig.xml)
	ccRec := doReq(srv, "GET", "/api/v1/mailboxes/"+aliceID+"/client-config?format=mobileconfig", tok, nil, nil)
	if ccRec.Code != http.StatusOK || !strings.Contains(ccRec.Body.String(), "alice@mailpro.test") {
		t.Fatalf("mobileconfig failed: %d", ccRec.Code)
	}
	tbRec := doReq(srv, "GET", "/api/v1/mailboxes/"+aliceID+"/client-config?format=autoconfig", tok, nil, nil)
	if tbRec.Code != http.StatusOK || !strings.Contains(tbRec.Body.String(), "mail.mailpro.test") {
		t.Fatalf("autoconfig failed: %d", tbRec.Code)
	}

	// 4. Bob creates a custom folder, inbox filter rule & auto-responder!
	if r := doReq(srv, "POST", "/api/v1/webmail/boxes/"+bobID+"/folders", tok, map[string]any{"name": "Faturalar"}, nil); r.Code != http.StatusCreated {
		t.Fatalf("create folder failed: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(srv, "PUT", "/api/v1/webmail/boxes/"+bobID+"/prefs", tok, map[string]any{
		"display_name":       "Bob Finans",
		"signature_html":     "<strong>Bob</strong>",
		"auto_reply_enabled": true,
		"auto_reply_subject": "Otomatik Yanıt: Tatildeyim",
		"auto_reply_body":    "Pazartesi döneceğim.",
		"filters": []map[string]any{
			{"name": "Fatura Kuralı", "field": "subject", "contains": "fatura", "action": "move", "target": "faturalar", "enabled": true},
		},
	}, nil); r.Code != http.StatusOK {
		t.Fatalf("save bob prefs failed: %d %s", r.Code, r.Body.String())
	}

	// 5. Alice sends multipart email WITH attachment to Bob
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	_ = mw.WriteField("to", "bob@mailpro.test")
	_ = mw.WriteField("subject", "Nisan Fatura Özeti")
	_ = mw.WriteField("html_body", "<p>Ekte <strong>fatura</strong> yer alıyor.</p>")
	_ = mw.WriteField("text_body", "Ekte fatura yer alıyor.")
	fw, _ := mw.CreateFormFile("attachments", "fatura-2026.txt")
	_, _ = fw.Write([]byte("FATURA-CONTENT-999"))
	_ = mw.Close()

	sendReq := httptest.NewRequest("POST", "/api/v1/webmail/boxes/"+aliceID+"/send", &mp)
	sendReq.Header.Set("Authorization", "Bearer "+tok)
	sendReq.Header.Set("Content-Type", mw.FormDataContentType())
	sendRec := httptest.NewRecorder()
	srv.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("multipart webmail send failed: %d %s", sendRec.Code, sendRec.Body.String())
	}

	// 6. Verify Bob's filter routed the email into "faturalar" folder AND attachment downloads cleanly!
	bobMsgs := doReq(srv, "GET", "/api/v1/webmail/boxes/"+bobID+"/messages?folder=faturalar", tok, nil, nil)
	if bobMsgs.Code != http.StatusOK || !strings.Contains(bobMsgs.Body.String(), "Nisan Fatura") {
		t.Fatalf("expected filter to move mail into faturalar: %d %s", bobMsgs.Code, bobMsgs.Body.String())
	}
	var listRes struct {
		Messages []struct{ ID string `json:"id"` } `json:"messages"`
	}
	_ = json.Unmarshal(bobMsgs.Body.Bytes(), &listRes)
	if len(listRes.Messages) == 0 {
		t.Fatal("expected at least 1 message in bob faturalar")
	}
	readRes := doReq(srv, "GET", "/api/v1/webmail/boxes/"+bobID+"/messages/"+listRes.Messages[0].ID, tok, nil, nil)
	if readRes.Code != http.StatusOK || !strings.Contains(readRes.Body.String(), "fatura-2026.txt") {
		t.Fatalf("expected attachment metadata on read: %d %s", readRes.Code, readRes.Body.String())
	}
	var fullMsg struct {
		Message struct {
			Attachments []struct{ ID string `json:"id"` } `json:"attachments"`
		} `json:"message"`
	}
	_ = json.Unmarshal(readRes.Body.Bytes(), &fullMsg)
	if len(fullMsg.Message.Attachments) != 1 {
		t.Fatalf("expected 1 attachment, got %d", len(fullMsg.Message.Attachments))
	}
	attRec := doReq(srv, "GET", "/api/v1/webmail/boxes/"+bobID+"/attachments/"+fullMsg.Message.Attachments[0].ID, tok, nil, nil)
	if attRec.Code != http.StatusOK || attRec.Body.String() != "FATURA-CONTENT-999" {
		t.Fatalf("attachment download mismatch: %d %q", attRec.Code, attRec.Body.String())
	}

	// 7. Verify Bob's Auto-Responder delivered an automatic reply back into Alice's Inbox!
	aliceInbox := doReq(srv, "GET", "/api/v1/webmail/boxes/"+aliceID+"/messages?folder=inbox", tok, nil, nil)
	if aliceInbox.Code != http.StatusOK || !strings.Contains(aliceInbox.Body.String(), "Otomatik Yanıt: Tatildeyim") {
		t.Fatalf("expected Bob auto-responder in Alice inbox: %d %s", aliceInbox.Code, aliceInbox.Body.String())
	}

	// 8. Contacts CRUD + Bulk Star/Delete
	if r := doReq(srv, "POST", "/api/v1/webmail/boxes/"+aliceID+"/contacts", tok, map[string]any{
		"name": "Bob Finans", "email": "bob@mailpro.test", "company": "Tulpar",
	}, nil); r.Code != http.StatusOK {
		t.Fatalf("contact create failed: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(srv, "POST", "/api/v1/webmail/boxes/"+bobID+"/messages/bulk", tok, map[string]any{
		"action": "star", "ids": []string{listRes.Messages[0].ID},
	}, nil); r.Code != http.StatusOK {
		t.Fatalf("bulk star failed: %d %s", r.Code, r.Body.String())
	}

	// 9. Standalone Webmail Client: Login with mailbox credentials ONLY (NO panel auth!)
	badLogin := doReq(srv, "POST", "/api/v1/wm-client/login", "", map[string]any{
		"email": "alice@mailpro.test", "password": "WrongPassword!",
	}, nil)
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong mailbox password, got %d", badLogin.Code)
	}

	goodLogin := doReq(srv, "POST", "/api/v1/wm-client/login", "", map[string]any{
		"email": "alice@mailpro.test", "password": "MailPassword123!",
	}, nil)
	if goodLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 on standalone mailbox login, got %d %s", goodLogin.Code, goodLogin.Body.String())
	}
	var wmCookie *http.Cookie
	for _, c := range goodLogin.Result().Cookies() {
		if c.Name == wmSessionCookieName {
			wmCookie = c
		}
	}
	if wmCookie == nil || wmCookie.Value == "" {
		t.Fatalf("expected %s cookie on standalone login", wmSessionCookieName)
	}

	// Standalone cookie accesses /api/v1/wm-client/state for alice ONLY
	wmStateReq := httptest.NewRequest("GET", "/api/v1/wm-client/state", nil)
	wmStateReq.AddCookie(wmCookie)
	wmStateRec := httptest.NewRecorder()
	srv.ServeHTTP(wmStateRec, wmStateReq)
	if wmStateRec.Code != http.StatusOK || !strings.Contains(wmStateRec.Body.String(), "alice@mailpro.test") {
		t.Fatalf("standalone state failed: %d %s", wmStateRec.Code, wmStateRec.Body.String())
	}

	// SECURITY: Standalone webmail cookie MUST NOT grant access to TulparOS panel APIs!
	panelEscapeReq := httptest.NewRequest("GET", "/api/v1/domains", nil)
	panelEscapeReq.AddCookie(wmCookie)
	panelEscapeRec := httptest.NewRecorder()
	srv.ServeHTTP(panelEscapeRec, panelEscapeReq)
	if panelEscapeRec.Code != http.StatusUnauthorized {
		t.Fatalf("SECURITY BREACH: standalone webmail cookie accessed /api/v1/domains: %d", panelEscapeRec.Code)
	}

	// SECURITY: Changing mailbox password MUST immediately revoke standalone webmail session!
	if r := doReq(srv, "PATCH", "/api/v1/mailboxes/"+aliceID, tok, map[string]any{
		"quota_mb": 512, "hourly_limit": 50, "password": "BrandNewMailPassword99!",
	}, nil); r.Code != http.StatusOK {
		t.Fatalf("mailbox password update failed: %d %s", r.Code, r.Body.String())
	}
	revokedReq := httptest.NewRequest("GET", "/api/v1/wm-client/state", nil)
	revokedReq.AddCookie(wmCookie)
	revokedRec := httptest.NewRecorder()
	srv.ServeHTTP(revokedRec, revokedReq)
	if revokedRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old webmail session revoked after password change, got %d", revokedRec.Code)
	}

	// 10. Panel Single-Use SSO Handoff -> works once, replay rejected!
	ssoCreate := doReq(srv, "POST", "/api/v1/webmail/boxes/"+bobID+"/sso", tok, nil, nil)
	if ssoCreate.Code != http.StatusOK || !strings.Contains(ssoCreate.Body.String(), "/webmail?sso=") {
		t.Fatalf("create SSO failed: %d %s", ssoCreate.Code, ssoCreate.Body.String())
	}
	var ssoOut struct{ URL string `json:"url"` }
	_ = json.Unmarshal(ssoCreate.Body.Bytes(), &ssoOut)
	ssoTok := strings.TrimPrefix(ssoOut.URL, "/webmail?sso=")

	ex1 := doReq(srv, "POST", "/api/v1/wm-client/sso-exchange", "", map[string]any{"token": ssoTok}, nil)
	if ex1.Code != http.StatusOK || !strings.Contains(ex1.Body.String(), "bob@mailpro.test") {
		t.Fatalf("SSO exchange failed: %d %s", ex1.Code, ex1.Body.String())
	}
	ex2 := doReq(srv, "POST", "/api/v1/wm-client/sso-exchange", "", map[string]any{"token": ssoTok}, nil)
	if ex2.Code != http.StatusUnauthorized {
		t.Fatalf("expected SSO token replay rejected (401), got %d", ex2.Code)
	}
}
