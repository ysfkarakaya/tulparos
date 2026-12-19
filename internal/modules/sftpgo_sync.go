package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type sftpgoAdminCreds struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *HostingService) resolveSFTPGoCreds(ctx context.Context) (sftpgoAdminCreds, bool) {
	var raw string
	var enc int
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT value, encrypted FROM settings WHERE key = 'sftp.admin.sftpgo'`).Scan(&raw, &enc); err == nil && raw != "" {
		if enc == 1 && h.vault != nil {
			if dec, dErr := h.vault.Decrypt(raw); dErr == nil {
				raw = dec
			}
		}
		var c sftpgoAdminCreds
		if json.Unmarshal([]byte(raw), &c) == nil && strings.TrimSpace(c.URL) != "" && c.Password != "" {
			if c.Username == "" {
				c.Username = "admin"
			}
			c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
			return c, true
		}
	}
	envURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TULPAR_SFTPGO_URL")), "/")
	envPass := os.Getenv("TULPAR_SFTPGO_PASS")
	envUser := strings.TrimSpace(os.Getenv("TULPAR_SFTPGO_USER"))
	if envUser == "" {
		envUser = "admin"
	}
	if envURL != "" && envPass != "" {
		return sftpgoAdminCreds{URL: envURL, Username: envUser, Password: envPass}, true
	}
	return sftpgoAdminCreds{}, false
}

func sftpgoFetchToken(ctx context.Context, creds sftpgoAdminCreds) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, creds.URL+"/api/v2/token", nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(creds.Username, creds.Password)
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sftpgo token request returned HTTP %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("invalid sftpgo token response")
	}
	return out.AccessToken, nil
}

func sftpgoRequest(ctx context.Context, creds sftpgoAdminCreds, method, path string, body any) (int, error) {
	token, err := sftpgoFetchToken(ctx, creds)
	if err != nil {
		return 0, err
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		r = bytes.NewReader(b)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, creds.URL+path, r)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.StatusCode, nil
	}
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.StatusCode, fmt.Errorf("sftpgo %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(snippet)))
}

func sftpgoPerms(readOnly bool) map[string][]string {
	if readOnly {
		return map[string][]string{"/": {"list", "download"}}
	}
	return map[string][]string{"/": {"*"}}
}

func (h *HostingService) syncSFTPGoCreateUser(ctx context.Context, username, password, homeDir string, quotaMB int, readOnly bool) (bool, error) {
	if h.sandbox {
		return false, nil
	}
	creds, ok := h.resolveSFTPGoCreds(ctx)
	if !ok {
		return false, fmt.Errorf("sftpgo is not configured")
	}
	payload := map[string]any{
		"status":      1,
		"username":    username,
		"password":    password,
		"home_dir":    homeDir,
		"quota_size":  int64(quotaMB) * 1024 * 1024,
		"permissions": sftpgoPerms(readOnly),
	}
	_, err := sftpgoRequest(ctx, creds, http.MethodPost, "/api/v2/users", payload)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (h *HostingService) syncSFTPGoUpdateUser(ctx context.Context, username, newPassword, homeDir string, quotaMB int, readOnly bool) (bool, error) {
	if h.sandbox || strings.TrimSpace(username) == "" {
		return false, nil
	}
	creds, ok := h.resolveSFTPGoCreds(ctx)
	if !ok {
		return false, fmt.Errorf("sftpgo is not configured")
	}
	payload := map[string]any{
		"status":      1,
		"username":    username,
		"home_dir":    homeDir,
		"quota_size":  int64(quotaMB) * 1024 * 1024,
		"permissions": sftpgoPerms(readOnly),
	}
	if strings.TrimSpace(newPassword) != "" {
		payload["password"] = newPassword
	}
	_, err := sftpgoRequest(ctx, creds, http.MethodPut, "/api/v2/users/"+url.PathEscape(username), payload)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (h *HostingService) syncSFTPGoDeleteUser(ctx context.Context, username string) (bool, error) {
	if h.sandbox || strings.TrimSpace(username) == "" {
		return false, nil
	}
	creds, ok := h.resolveSFTPGoCreds(ctx)
	if !ok {
		return false, fmt.Errorf("sftpgo is not configured")
	}
	status, err := sftpgoRequest(ctx, creds, http.MethodDelete, "/api/v2/users/"+url.PathEscape(username), nil)
	if err != nil && status != http.StatusNotFound {
		return false, err
	}
	return true, nil
}
