package modules

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestSFTPGoRESTSyncLifecycle(t *testing.T) {
	var mu sync.Mutex
	calls := []string{}
	users := map[string]map[string]any{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.Method+" "+r.URL.Path)

		if r.URL.Path == "/api/v2/token" && r.Method == http.MethodGet {
			u, p, ok := r.BasicAuth()
			if !ok || u != "admin" || p != "sftp-secret-pass" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "jwt-test-token"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer jwt-test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/users":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			uname, _ := body["username"].(string)
			users[uname] = body
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v2/users/"):
			uname := strings.TrimPrefix(r.URL.Path, "/api/v2/users/")
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			users[uname] = body
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v2/users/"):
			uname := strings.TrimPrefix(r.URL.Path, "/api/v2/users/")
			delete(users, uname)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "tulpar.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(filepath.Join(dir, "master.key"))
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}

	credsJSON, _ := json.Marshal(sftpgoAdminCreds{
		URL:      srv.URL,
		Username: "admin",
		Password: "sftp-secret-pass",
	})
	enc, err := vault.Encrypt(string(credsJSON))
	if err != nil {
		t.Fatalf("encrypt creds: %v", err)
	}
	if _, err := store.Writer.Exec(`INSERT INTO settings (key, value, encrypted) VALUES ('sftp.admin.sftpgo', ?, 1)`, enc); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	// Non-sandbox service to verify live REST sync path.
	svc := NewHostingService(store, vault, dir)
	svc.SetSandboxMode(false)

	ctx := context.Background()
	synced, err := svc.syncSFTPGoCreateUser(ctx, "deploy_user", "Pass#1234", filepath.Join(dir, "sites", "demo"), 512, false)
	if err != nil || !synced {
		t.Fatalf("expected create sync success, got synced=%v err=%v", synced, err)
	}
	mu.Lock()
	created := users["deploy_user"]
	mu.Unlock()
	if created == nil {
		t.Fatalf("expected deploy_user in mock SFTPGo")
	}

	synced, err = svc.syncSFTPGoUpdateUser(ctx, "deploy_user", "NewPass#999", filepath.Join(dir, "sites", "demo"), 1024, true)
	if err != nil || !synced {
		t.Fatalf("expected update sync success, got synced=%v err=%v", synced, err)
	}
	mu.Lock()
	perms, _ := users["deploy_user"]["permissions"].(map[string]any)
	rootPerms, _ := perms["/"].([]any)
	mu.Unlock()
	if len(rootPerms) != 2 {
		t.Fatalf("expected read_only permissions [list, download], got %v", rootPerms)
	}

	synced, err = svc.syncSFTPGoDeleteUser(ctx, "deploy_user")
	if err != nil || !synced {
		t.Fatalf("expected delete sync success, got synced=%v err=%v", synced, err)
	}
	mu.Lock()
	_, stillExists := users["deploy_user"]
	callCount := len(calls)
	mu.Unlock()
	if stillExists {
		t.Fatalf("expected deploy_user to be deleted from SFTPGo")
	}
	if callCount < 6 {
		t.Fatalf("expected token + create/update/delete calls, got %d (%v)", callCount, calls)
	}
}
