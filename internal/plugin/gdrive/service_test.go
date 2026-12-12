package gdrive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}
func setup(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	vault, err := secrets.NewFromKey(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Writer.Exec(`INSERT INTO plugins(id,name,version,status,manifest_json,granted_permissions_json) VALUES ('tulpar-google-drive','Drive','1','active','{}','["backups:read","network:google-drive","vault:drive"]');
 INSERT INTO users(id,username,email,password_hash,role) VALUES ('owner','demo','demo@example.test','dummy','admin')`)
	if err != nil {
		t.Fatal(err)
	}
	return New(store, vault, dir)
}

func TestOAuthFlow(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	origin := "https://panel.example.test"
	in := input{ClientID: "demo", Secret: "dummy-secret", Redirect: origin + callback}
	if _, err := s.begin(in, "session", "https://other.example.test"); err == nil {
		t.Fatal("redirect mismatch accepted")
	}
	link, err := s.begin(in, "session", origin)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("access_type") != "offline" || q.Get("scope") != scope || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || strings.Contains(link, in.Secret) {
		t.Fatal("incorrect consent URL")
	}
	params := url.Values{"code": {"dummy-code"}, "state": {q.Get("state")}}
	if s.finish(ctx, params, "other") == nil || s.finish(ctx, url.Values{}, "session") == nil {
		t.Fatal("invalid callback accepted")
	}
	calls := 0
	s.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/token":
			calls++
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if calls == 1 {
				if len(r.Form.Get("code_verifier")) < 43 || r.Form.Get("code") != "dummy-code" {
					t.Fatal("missing verifier")
				}
				return reply(200, `{"access_token":"dummy-access","expires_in":3600,"refresh_token":"dummy-refresh"}`), nil
			}
			if r.Form.Get("refresh_token") != "dummy-refresh" {
				t.Fatal("refresh token lost")
			}
			return reply(200, `{"access_token":"new-access","expires_in":3600}`), nil
		case "/drive/v3/about":
			return reply(200, `{"user":{"permissionId":"account","emailAddress":"demo@example.test"}}`), nil
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		return nil, nil
	})
	if err = s.finish(ctx, params, "session"); err != nil {
		t.Fatal(err)
	}
	if s.finish(ctx, params, "session") == nil {
		t.Fatal("callback reused")
	}
	c, err := s.load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.refresh(ctx, &c, false); err != nil || calls != 1 {
		t.Fatal("fresh token refreshed")
	}
	c.Expiry = time.Now()
	if err = s.refresh(ctx, &c, false); err != nil || calls != 2 || c.Refresh != "dummy-refresh" || c.Access != "new-access" {
		t.Fatal("renewal failed")
	}
	status, err := s.execute(ctx, "owner", "session", origin, "status", input{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(status)
	var sealed string
	if err = s.store.Reader.QueryRow("SELECT sealed FROM drive_connection").Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{in.Secret, c.Access, c.Refresh} {
		if strings.Contains(string(raw)+sealed, key) {
			t.Fatal("secret exposed")
		}
	}
	if _, err = s.store.Writer.Exec("DELETE FROM plugins"); err != nil {
		t.Fatal(err)
	}
	if c, err = s.load(ctx); err != nil || c.Refresh != "" || s.active(ctx) {
		t.Fatal("uninstall left credentials")
	}
}

func TestDriveTransfer(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	c := credentials{Account: "account", Folder: "folder", Access: "access", Refresh: "dummy", Expiry: time.Now().Add(time.Hour), Since: "2020-01-01T00:00:00Z"}
	if err := s.save(ctx, c); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("z"), int(chunkSize)+12)
	path := filepath.Join(s.dir, "test.zip")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := s.store.Writer.Exec(`INSERT INTO backups(id,user_id,domain_name,engine,target,scope,archive_path,snapshot_id) VALUES('bk','owner','panel-all','zip-local','local','full',?,'test')`, path)
	if err != nil {
		t.Fatal(err)
	}
	chunks := 0
	broken := true
	s.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Fatal("missing access token")
		}
		switch r.URL.Path {
		case "/upload/drive/v3/files":
			res := reply(200, "")
			res.Header.Set("Location", "https://www.googleapis.com/session")
			return res, nil
		case "/session":
			chunks++
			switch chunks {
			case 1:
				n, _ := io.Copy(io.Discard, r.Body)
				if n != chunkSize {
					t.Fatal(n)
				}
				return reply(503, ""), nil
			case 2:
				if !strings.HasPrefix(r.Header.Get("Content-Range"), "bytes */") {
					t.Fatal("missing resumable status probe")
				}
				res := reply(308, "")
				res.Header.Set("Range", fmt.Sprintf("bytes=0-%d", chunkSize-1))
				return res, nil
			case 3:
				n, _ := io.Copy(io.Discard, r.Body)
				if n != 12 {
					t.Fatal(n)
				}
				return reply(200, fmt.Sprintf(`{"id":"remote","size":"%d","sha256Checksum":"%x"}`, len(data), sha256.Sum256(data))), nil
			}
		case "/drive/v3/files/remote":
			if broken {
				return reply(200, "incomplete"), nil
			}
			return reply(200, string(data)), nil
		}
		t.Fatalf("unexpected request %s", r.URL.Path)
		return nil, nil
	})
	s.syncOne(ctx)
	if s.lastError != "" || chunks != 3 {
		t.Fatalf("sync failed %q chunks=%d", s.lastError, chunks)
	}
	s.syncOne(ctx)
	if chunks != 3 {
		t.Fatal("duplicate upload")
	}
	if err = s.recoverCopy(ctx, c, "remote", "owner"); err == nil {
		t.Fatal("accepted corrupt copy")
	}
	broken = false
	if err = s.recoverCopy(ctx, c, "remote", "owner"); err != nil {
		t.Fatal(err)
	}
	var recovered string
	if err = s.store.Reader.QueryRow("SELECT archive_path FROM backups WHERE snapshot_id LIKE 'drive-%'").Scan(&recovered); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(recovered)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("recovered file differs")
	}
	s.syncOne(ctx)
}

func TestCopyStatus(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	c := credentials{Account: "owner"}
	_, err := s.store.Writer.Exec("INSERT INTO drive_copies(file_id,account,backup_id,domain_id,domain_name,scope,filename,folder,bytes,digest) VALUES('item','owner','id','domain','sample.test','files','f.zip','folder',123,'abcd')")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		code        int
		body, state string
	}{
		{200, `{"id":"item","size":"123","sha256Checksum":"abcd"}`, "matched"},
		{200, `{"id":"item","size":"123","sha256Checksum":"ffff"}`, "changed"},
		{200, `{"id":"item","trashed":true}`, "trashed"},
		{200, `{"id":"item"}`, "unknown"},
		{404, "", "unavailable"},
		{429, "", ""},
	} {
		s.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/drive/v3/files/item" || r.URL.Query().Get("alt") != "" || r.Method != "GET" {
				t.Fatal(r.URL)
			}
			return reply(v.code, v.body), nil
		})
		if _, err = s.checkCopy(ctx, credentials{Account: "different"}, "item"); err == nil {
			t.Fatal("wrong account accepted")
		}
		state, e := s.checkCopy(ctx, c, "item")
		if state != v.state || (e != nil) != (v.code == 429) {
			t.Fatal(state, e)
		}
		list, e := s.copies(ctx, c)
		want := v.state
		if v.code == 429 {
			want = "unavailable"
		}
		if e != nil || len(list) != 1 || list[0].CheckState != want || list[0].CheckedAt == "" {
			t.Fatal(list, e)
		}
	}
}
