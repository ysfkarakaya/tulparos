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

type stalwartAdminCreds struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *HostingService) resolveStalwartCreds(ctx context.Context) (stalwartAdminCreds, bool) {
	var raw string
	var enc int
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT value, encrypted FROM settings WHERE key = 'mail.admin.stalwart'`).Scan(&raw, &enc); err == nil && raw != "" {
		if enc == 1 && h.vault != nil {
			if dec, dErr := h.vault.Decrypt(raw); dErr == nil {
				raw = dec
			}
		}
		var c stalwartAdminCreds
		if json.Unmarshal([]byte(raw), &c) == nil && strings.TrimSpace(c.URL) != "" && c.Password != "" {
			if c.Username == "" {
				c.Username = "admin"
			}
			c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
			return c, true
		}
	}
	envURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TULPAR_STALWART_URL")), "/")
	envPass := os.Getenv("TULPAR_STALWART_PASS")
	envUser := strings.TrimSpace(os.Getenv("TULPAR_STALWART_USER"))
	if envUser == "" {
		envUser = "admin"
	}
	if envURL != "" && envPass != "" {
		return stalwartAdminCreds{URL: envURL, Username: envUser, Password: envPass}, true
	}
	return stalwartAdminCreds{}, false
}

func stalwartRequest(ctx context.Context, creds stalwartAdminCreds, method, path string, body any) (int, error) {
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
	req.SetBasicAuth(creds.Username, creds.Password)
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
	return resp.StatusCode, fmt.Errorf("stalwart %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(snippet)))
}

// syncStalwartCreateMailbox ensures domain principal and mailbox principal exist in Stalwart Mail.
// Returns (synced bool, err error). In sandbox mode or when Stalwart is not configured, returns (false, nil).
func (h *HostingService) syncStalwartCreateMailbox(ctx context.Context, domainName, address, password string, quotaMB int) (bool, error) {
	if h.sandbox {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	// 1. Ensure domain principal exists (ignore 409 Conflict if already created)
	status, err := stalwartRequest(ctx, creds, http.MethodPost, "/api/principal", map[string]any{
		"type": "domain",
		"name": strings.ToLower(strings.TrimSpace(domainName)),
	})
	if err != nil && status != http.StatusConflict {
		return false, err
	}

	// 2. Create individual mailbox principal
	quotaBytes := int64(quotaMB) * 1024 * 1024
	_, err = stalwartRequest(ctx, creds, http.MethodPost, "/api/principal", map[string]any{
		"type":    "individual",
		"name":    address,
		"secrets": []string{password},
		"emails":  []string{address},
		"quota":   quotaBytes,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// syncStalwartUpdateMailbox updates password/quota in Stalwart Mail when live & configured.
func (h *HostingService) syncStalwartUpdateMailbox(ctx context.Context, address, newPassword string, quotaMB int) (bool, error) {
	if h.sandbox || strings.TrimSpace(address) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	ops := []map[string]any{
		{"action": "set", "field": "quota", "value": int64(quotaMB) * 1024 * 1024},
	}
	if strings.TrimSpace(newPassword) != "" {
		ops = append(ops, map[string]any{"action": "set", "field": "secrets", "value": []string{newPassword}})
	}
	_, err := stalwartRequest(ctx, creds, http.MethodPatch, "/api/principal/"+url.PathEscape(address), ops)
	if err != nil {
		return false, err
	}
	return true, nil
}

// syncStalwartDeleteMailbox removes a mailbox principal from Stalwart Mail when live & configured.
func (h *HostingService) syncStalwartDeleteMailbox(ctx context.Context, address string) (bool, error) {
	if h.sandbox || strings.TrimSpace(address) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	status, err := stalwartRequest(ctx, creds, http.MethodDelete, "/api/principal/"+url.PathEscape(address), nil)
	if err != nil && status != http.StatusNotFound {
		return false, err
	}
	return true, nil
}

// SyncDKIMToStalwart pushes a domain's RSA-2048 DKIM signing key to Stalwart Mail Admin API.
func (h *HostingService) SyncDKIMToStalwart(ctx context.Context, domainName, selector, privateKeyPEM string) (bool, error) {
	if h.sandbox || strings.TrimSpace(privateKeyPEM) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, nil
	}
	_, err := stalwartRequest(ctx, creds, http.MethodPost, "/api/dkim", map[string]any{
		"domain":      strings.ToLower(strings.TrimSpace(domainName)),
		"selector":    selector,
		"algorithm":   "rsa-sha256",
		"private_key": privateKeyPEM,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}
