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
	var gotAcctLocalPart, gotAcctDomainID, gotDkimType, gotDkimKeyType string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jmap" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		var req struct {
			MethodCalls [][]json.RawMessage `json:"methodCalls"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		var responses []any
		for _, mc := range req.MethodCalls {
			if len(mc) < 3 {
				continue
			}
			var method, callID string
			_ = json.Unmarshal(mc[0], &method)
			_ = json.Unmarshal(mc[2], &callID)
			switch method {
			case "x:Domain/query":
				responses = append(responses, []any{"x:Domain/query", map[string]any{"ids": []string{"dom-1"}}, callID})
			case "x:NetworkListener/get":
				responses = append(responses, []any{"x:NetworkListener/get", map[string]any{"list": []any{}}, callID})
			case "x:Account/get":
				responses = append(responses, []any{"x:Account/get", map[string]any{
					"list": []map[string]any{{"id": "acc-1", "name": "hello", "domainId": "dom-1"}},
				}, callID})
			case "x:Account/set":
				var args struct {
					Create map[string]struct {
						Name        string         `json:"name"`
						DomainID    string         `json:"domainId"`
						Credentials map[string]any `json:"credentials"`
					} `json:"create"`
				}
				_ = json.Unmarshal(mc[1], &args)
				if a, ok := args.Create["a1"]; ok {
					mu.Lock()
					gotAcctLocalPart = a.Name
					gotAcctDomainID = a.DomainID
					mu.Unlock()
					if _, ok0 := a.Credentials["0"]; !ok0 {
						responses = append(responses, []any{"x:Account/set", map[string]any{"notCreated": map[string]any{"a1": "missing credentials.0"}}, callID})
						continue
					}
				}
				responses = append(responses, []any{"x:Account/set", map[string]any{
					"created": map[string]any{"a1": map[string]any{"id": "acc-1"}},
					"updated": map[string]any{"acc-1": nil},
					"destroyed": []string{"acc-1"},
				}, callID})
			case "x:DkimSignature/set":
				var args struct {
					Create map[string]struct {
						Type       string `json:"@type"`
						DomainID   string `json:"domainId"`
						PrivateKey struct {
							Type string `json:"@type"`
						} `json:"privateKey"`
					} `json:"create"`
				}
				_ = json.Unmarshal(mc[1], &args)
				if k, ok := args.Create["k1"]; ok {
					mu.Lock()
					gotDkimType = k.Type
					gotDkimKeyType = k.PrivateKey.Type
					mu.Unlock()
				}
				responses = append(responses, []any{"x:DkimSignature/set", map[string]any{
					"created": map[string]any{"k1": map[string]any{"id": "dk-1"}},
				}, callID})
			default:
				responses = append(responses, []any{method, map[string]any{}, callID})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": responses})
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
	if gotAcctLocalPart != "hello" || gotAcctDomainID != "dom-1" {
		t.Fatalf("expected localPart=hello domainId=dom-1, got name=%q domainId=%q", gotAcctLocalPart, gotAcctDomainID)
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
	if gotDkimType != "Dkim1RsaSha256" || gotDkimKeyType != "Text" {
		t.Fatalf("expected DKIM @type=Dkim1RsaSha256 privateKey.@type=Text, got %q / %q", gotDkimType, gotDkimKeyType)
	}
}
