package modules

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestStalwartMailboxAndDKIMSync(t *testing.T) {
	var mu sync.Mutex
	var calls []string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "StalwartSecret#2026" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":"ok"}`))
	}))
	defer ts.Close()

	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	vault, err := secrets.OpenOrCreate(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatal(err)
	}

	// Store encrypted mail.admin.stalwart credentials just like BootstrapStackComponent does
	rawCreds, _ := json.Marshal(map[string]string{
		"url": ts.URL, "username": "admin", "password": "StalwartSecret#2026",
	})
	encCreds, _ := vault.Encrypt(string(rawCreds))
	_, err = store.Writer.Exec(`INSERT INTO settings (key, value, encrypted) VALUES ('mail.admin.stalwart', ?, 1)`, encCreds)
	if err != nil {
		t.Fatal(err)
	}

	svc := NewHostingService(store, vault, filepath.Join(dir, "backups"))
	svc.SetSandboxMode(false) // Live sync mode

	ctx := context.Background()
	_, err = store.Writer.Exec(`INSERT INTO users (id, username, email, password_hash, role, status) VALUES ('u1', 'root', 'root@test.local', 'hash', 'admin', 'active')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Writer.Exec(`INSERT INTO domains (id, user_id, name, runtime_type, runtime_version, document_root, status) VALUES ('d1', 'u1', 'live-mail.test', 'static', '8.3', ?, 'active')`, dir)
	if err != nil {
		t.Fatal(err)
	}
	dom := &core.Domain{ID: "d1", UserID: "u1", Name: "live-mail.test"}

	// 1. ApplyDefaultDNSTemplate generates DKIM key and syncs to Stalwart POST /api/dkim
	if _, err := svc.ApplyDefaultDNSTemplate(ctx, dom, "203.0.113.10"); err != nil {
		t.Fatalf("ApplyDefaultDNSTemplate failed: %v", err)
	}

	// 2. CreateMailbox creates domain + individual principal in Stalwart
	mb, err := svc.CreateMailbox(ctx, dom, "info", "MailPass#2026", 512, 100, "")
	if err != nil {
		t.Fatalf("CreateMailbox failed: %v", err)
	}

	// 3. UpdateMailbox patches Stalwart principal
	if err := svc.UpdateMailbox(ctx, mb.ID, 1024, 200, "", "NewMailPass#2026"); err != nil {
		t.Fatalf("UpdateMailbox failed: %v", err)
	}

	// 4. DeleteMailbox deletes Stalwart principal
	if err := svc.DeleteMailbox(ctx, mb.ID); err != nil {
		t.Fatalf("DeleteMailbox failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	joined := ""
	for _, c := range calls {
		joined += c + "\n"
	}
	wantSubstrs := []string{
		"POST /api/dkim",
		"POST /api/principal",
		"PATCH /api/principal/info@live-mail.test",
		"DELETE /api/principal/info@live-mail.test",
	}
	for _, w := range wantSubstrs {
		found := false
		for _, c := range calls {
			if c == w {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected Stalwart API call %q, got:\n%s", w, joined)
		}
	}
}

func TestStalwartV1JMAPManagementSync(t *testing.T) {
	var mu sync.Mutex
	var jmapMethods []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jmap" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		var req struct {
			MethodCalls [][]json.RawMessage `json:"methodCalls"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var method string
		if len(req.MethodCalls) > 0 && len(req.MethodCalls[0]) > 0 {
			_ = json.Unmarshal(req.MethodCalls[0][0], &method)
		}
		mu.Lock()
		jmapMethods = append(jmapMethods, method)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch method {
		case "x:Domain/query":
			_, _ = w.Write([]byte(`{"methodResponses":[["x:Domain/query",{"ids":[]},"q1"]]}`))
		case "x:Domain/set":
			_, _ = w.Write([]byte(`{"methodResponses":[["x:Domain/set",{"created":{"d1":{"id":"dom-1"}}},"c1"]]}`))
		case "x:Account/query":
			_, _ = w.Write([]byte(`{"methodResponses":[["x:Account/query",{"ids":["acc-1"]},"q1"]]}`))
		case "x:Account/set":
			_, _ = w.Write([]byte(`{"methodResponses":[["x:Account/set",{"created":{"a1":{"id":"acc-1"}},"updated":{"acc-1":null},"destroyed":["acc-1"]},"c2"]]}`))
		case "x:DkimSignature/set":
			_, _ = w.Write([]byte(`{"methodResponses":[["x:DkimSignature/set",{"created":{"k1":{"id":"dk-1"}}},"dk1"]]}`))
		default:
			_, _ = w.Write([]byte(`{"methodResponses":[["ok",{},"0"]]}`))
		}
	}))
	defer ts.Close()

	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	vault, err := secrets.OpenOrCreate(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TULPAR_STALWART_URL", ts.URL)
	t.Setenv("TULPAR_STALWART_PASS", "StalwartSecret#2026")
	svc := NewHostingService(store, vault, filepath.Join(dir, "backups"))
	svc.SetSandboxMode(false)

	ctx := context.Background()
	if ok, err := svc.syncStalwartCreateMailbox(ctx, "jmap.test", "hello@jmap.test", "Pass#2026", 512); !ok || err != nil {
		t.Fatalf("JMAP create failed: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.syncStalwartUpdateMailbox(ctx, "hello@jmap.test", "NewPass#2026", 1024); !ok || err != nil {
		t.Fatalf("JMAP update failed: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.syncStalwartDeleteMailbox(ctx, "hello@jmap.test"); !ok || err != nil {
		t.Fatalf("JMAP delete failed: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.SyncDKIMToStalwart(ctx, "jmap.test", "tulpar", "-----BEGIN RSA PRIVATE KEY-----\nTEST\n-----END RSA PRIVATE KEY-----"); !ok || err != nil {
		t.Fatalf("JMAP DKIM failed: ok=%v err=%v", ok, err)
	}
}
