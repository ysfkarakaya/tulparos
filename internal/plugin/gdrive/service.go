// Package gdrive implements the optional Google Drive backup provider.
// Only the native adapter handles the OAuth credentials, never plugin JS.
package gdrive

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

const ID = "tulpar-google-drive"
const callback = "/api/v1/drive/callback"
const scope = "https://www.googleapis.com/auth/drive.file"

type Service struct {
	store       *db.Store
	vault       *secrets.Vault
	dir         string
	client      *http.Client
	mu          sync.Mutex
	pending     *flow
	lastError   string
	lastAttempt string
}
type flow struct {
	State, Verifier, Session, Redirect, ID, Secret string
	Until                                          time.Time
}
type credentials struct {
	ID, Secret, Refresh, Access, Email, Account, Folder, FolderName, Since, Filter string
	Expiry                                                                         time.Time
}
type input struct {
	ClientID, Secret, Refresh, Redirect, Name, Folder, Backup, File, Filter string
	Auto                                                                    bool
}
type folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type identity struct {
	User struct {
		Email   string `json:"emailAddress"`
		Account string `json:"permissionId"`
	} `json:"user"`
	Storage map[string]string `json:"storageQuota"`
}

func New(store *db.Store, vault *secrets.Vault, dir string) *Service {
	return &Service{store: store, vault: vault, dir: dir, client: &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (s *Service) active(ctx context.Context) bool {
	var raw string
	if s.store.Reader.QueryRowContext(ctx, "SELECT granted_permissions_json FROM plugins WHERE id=? AND status='active'", ID).Scan(&raw) != nil {
		return false
	}
	var permissions []string
	if json.Unmarshal([]byte(raw), &permissions) != nil {
		return false
	}
	granted := map[string]bool{}
	for _, p := range permissions {
		granted[p] = true
	}
	return granted["backups:read"] && granted["network:google-drive"] && granted["vault:drive"]
}
func (s *Service) load(ctx context.Context) (credentials, error) {
	var c credentials
	var sealed string
	err := s.store.Reader.QueryRowContext(ctx, "SELECT sealed FROM drive_connection WHERE plugin_id=?", ID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	raw, err := s.vault.Decrypt(sealed)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(raw), &c)
	return c, err
}
func (s *Service) save(ctx context.Context, c credentials) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	sealed, err := s.vault.Encrypt(string(raw))
	if err != nil {
		return err
	}
	_, err = s.store.Writer.ExecContext(ctx, "INSERT INTO drive_connection(plugin_id,sealed) VALUES(?,?) ON CONFLICT(plugin_id) DO UPDATE SET sealed=excluded.sealed", ID, sealed)
	return err
}
func (s *Service) begin(in input, session, origin string) (string, error) {
	u, err := url.Parse(in.Redirect)
	if err != nil || u.User != nil || u.Host == "" || in.Redirect != origin+callback || u.Path != callback || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return "", errors.New("redirect")
	}
	if in.ClientID == "" || in.Secret == "" || session == "" {
		return "", errors.New("credentials")
	}
	f := &flow{State: rand.Text(), Verifier: rand.Text() + rand.Text(), Session: session, Redirect: in.Redirect, ID: in.ClientID, Secret: in.Secret, Until: time.Now().Add(10 * time.Minute)}
	s.pending = f
	digest := sha256.Sum256([]byte(f.Verifier))
	q := url.Values{"client_id": {f.ID}, "redirect_uri": {f.Redirect}, "response_type": {"code"}, "scope": {scope}, "access_type": {"offline"}, "prompt": {"consent select_account"}, "state": {f.State}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}, "code_challenge_method": {"S256"}}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nil
}
func (s *Service) request(ctx context.Context, method, endpoint, token string, body io.Reader, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, errors.New("request")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New("network")
	}
	return res, nil
}
func decode(res *http.Response, out any) error {
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&e)
		if e.Error == "invalid_grant" || e.Error == "invalid_client" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("google_%d", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}
func (s *Service) token(ctx context.Context, c *credentials, form url.Values) error {
	form.Set("client_id", c.ID)
	form.Set("client_secret", c.Secret)
	res, err := s.request(ctx, "POST", "https://oauth2.googleapis.com/token", "", strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil {
		return err
	}
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Seconds int    `json:"expires_in"`
	}
	if err = decode(res, &t); err != nil {
		return err
	}
	if t.Refresh != "" {
		c.Refresh = t.Refresh
	}
	if c.Refresh == "" || t.Access == "" || t.Seconds <= 0 {
		return errors.New("credentials")
	}
	c.Access = t.Access
	c.Expiry = time.Now().Add(time.Duration(t.Seconds) * time.Second)
	return nil
}
func (s *Service) refresh(ctx context.Context, c *credentials, force bool) error {
	if c.Refresh == "" {
		return errors.New("credentials")
	}
	if !force && time.Until(c.Expiry) > 2*time.Minute {
		return nil
	}
	if err := s.token(ctx, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh}}); err != nil {
		return err
	}
	return s.save(ctx, *c)
}
func (s *Service) about(ctx context.Context, c *credentials) (identity, error) {
	var who identity
	res, err := s.request(ctx, "GET", "https://www.googleapis.com/drive/v3/about?fields=user(emailAddress,permissionId),storageQuota", c.Access, nil, nil)
	if err != nil {
		return who, err
	}
	if err = decode(res, &who); err != nil {
		return who, err
	}
	if who.User.Account == "" || (c.Account != "" && c.Account != who.User.Account) {
		return who, errors.New("account")
	}
	c.Account = who.User.Account
	c.Email = who.User.Email
	return who, nil
}
func (s *Service) connect(ctx context.Context, c credentials, form url.Values) error {
	if err := s.token(ctx, &c, form); err != nil {
		return err
	}
	if _, err := s.about(ctx, &c); err != nil {
		return err
	}
	s.lastError = ""
	return s.save(ctx, c)
}
func (s *Service) finish(ctx context.Context, q url.Values, session string) error {
	f := s.pending
	if f == nil || session == "" || f.Session != session || q.Get("state") != f.State || time.Now().After(f.Until) {
		return errors.New("expired")
	}
	s.pending = nil
	if q.Get("code") == "" {
		return errors.New("denied")
	}
	return s.connect(ctx, credentials{ID: f.ID, Secret: f.Secret}, url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "code_verifier": {f.Verifier}, "redirect_uri": {f.Redirect}})
}
