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
	"sync"
	"time"
)

type stalwartAdminCreds struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

var (
	stalwartListenersOnceMu sync.Mutex
	stalwartListenersDone   = map[string]bool{}
)

func splitEmailAddress(address, fallbackDomain string) (localPart, domainName string) {
	addr := strings.ToLower(strings.TrimSpace(address))
	if at := strings.LastIndexByte(addr, '@'); at > 0 && at < len(addr)-1 {
		return addr[:at], addr[at+1:]
	}
	return addr, strings.ToLower(strings.TrimSpace(fallbackDomain))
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

func stalwartRequest(ctx context.Context, creds stalwartAdminCreds, method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		r = bytes.NewReader(b)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, creds.URL+path, r)
	if err != nil {
		return 0, nil, err
	}
	req.SetBasicAuth(creds.Username, creds.Password)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.StatusCode, respBody, nil
	}
	snippet := strings.TrimSpace(string(respBody))
	if len(snippet) > 512 {
		snippet = snippet[:512]
	}
	return resp.StatusCode, respBody, fmt.Errorf("stalwart %s %s returned HTTP %d: %s", method, path, resp.StatusCode, snippet)
}

// stalwartJMAPCall executes a Stalwart v1.x management JMAP call (`POST /jmap` with `urn:stalwart:jmap`).
// Returns (supported bool, responses, err). If the server returns 404/405 or non-JMAP response, supported=false.
func stalwartJMAPCall(ctx context.Context, creds stalwartAdminCreds, methodCalls [][]any) (bool, [][]json.RawMessage, error) {
	payload := map[string]any{
		"using":       []string{"urn:ietf:params:jmap:core", "urn:stalwart:jmap"},
		"methodCalls": methodCalls,
	}
	status, body, err := stalwartRequest(ctx, creds, http.MethodPost, "/jmap", payload)
	if err != nil {
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
			return false, nil, nil
		}
		return true, nil, err
	}
	var res struct {
		MethodResponses [][]json.RawMessage `json:"methodResponses"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.MethodResponses) == 0 {
		return false, nil, nil
	}
	for _, mr := range res.MethodResponses {
		if len(mr) >= 2 {
			var name string
			_ = json.Unmarshal(mr[0], &name)
			if name == "error" {
				return true, nil, fmt.Errorf("stalwart JMAP error: %s", string(mr[1]))
			}
		}
	}
	return true, res.MethodResponses, nil
}

// ensureStalwartV1Listeners ensures Stalwart v1.3.2 does NOT steal port 443 from Caddy,
// restricts HTTP admin API to 127.0.0.1:8080, and provides 127.0.0.1:143 (IMAP) + [::]:587 (submission).
// Returns true when listeners are verified/updated (or server does not use Stalwart v1 JMAP).
func ensureStalwartV1Listeners(ctx context.Context, creds stalwartAdminCreds) bool {
	stalwartListenersOnceMu.Lock()
	if stalwartListenersDone[creds.URL] {
		stalwartListenersOnceMu.Unlock()
		return true
	}
	stalwartListenersOnceMu.Unlock()

	supported, res, err := stalwartJMAPCall(ctx, creds, [][]any{
		{"x:NetworkListener/get", map[string]any{"ids": nil}, "lg"},
	})
	if !supported {
		return true
	}
	if err != nil || len(res) == 0 || len(res[0]) < 2 {
		return false
	}
	var lr struct {
		List []struct {
			ID   string          `json:"id"`
			Name string          `json:"name"`
			Bind map[string]bool `json:"bind"`
		} `json:"list"`
	}
	if json.Unmarshal(res[0][1], &lr) != nil || len(lr.List) == 0 {
		return false
	}
	byName := map[string]struct {
		ID   string
		Bind map[string]bool
	}{}
	for _, item := range lr.List {
		byName[item.Name] = struct {
			ID   string
			Bind map[string]bool
		}{ID: item.ID, Bind: item.Bind}
	}
	var destroyIDs []string
	updates := map[string]any{}
	creates := map[string]any{}
	if l, ok := byName["https"]; ok {
		for addr, enabled := range l.Bind {
			if enabled && strings.HasSuffix(addr, ":443") {
				destroyIDs = append(destroyIDs, l.ID)
				break
			}
		}
	}
	if l, ok := byName["http"]; ok {
		needsLoopbackOnly := !l.Bind["127.0.0.1:8080"]
		for addr, enabled := range l.Bind {
			if enabled && addr != "127.0.0.1:8080" {
				needsLoopbackOnly = true
				break
			}
		}
		if needsLoopbackOnly {
			updates[l.ID] = map[string]any{"bind": map[string]bool{"127.0.0.1:8080": true}}
		}
	}
	if _, ok := byName["imap"]; !ok {
		creates["imap1"] = map[string]any{
			"name": "imap", "protocol": "imap",
			"bind": map[string]bool{"127.0.0.1:143": true}, "useTls": false, "implicitTls": false,
		}
	}
	if _, ok := byName["submission"]; !ok {
		creates["sub1"] = map[string]any{
			"name": "submission", "protocol": "smtp",
			"bind": map[string]bool{"[::]:587": true}, "useTls": true, "implicitTls": false,
		}
	}
	patch := map[string]any{}
	if len(destroyIDs) > 0 {
		patch["destroy"] = destroyIDs
	}
	if len(updates) > 0 {
		patch["update"] = updates
	}
	if len(creates) > 0 {
		patch["create"] = creates
	}
	if len(patch) > 0 {
		if _, _, setErr := stalwartJMAPCall(ctx, creds, [][]any{{"x:NetworkListener/set", patch, "lf"}}); setErr != nil {
			return false
		}
	}
	stalwartListenersOnceMu.Lock()
	stalwartListenersDone[creds.URL] = true
	stalwartListenersOnceMu.Unlock()
	return true
}

// EnsureStalwartListenersOnStartup reconciles Stalwart v1.x network listeners shortly after
// TulparOS-Core starts so a fresh Stalwart install frees :443 for Caddy and binds :8080 to loopback
// even before the first mailbox is provisioned.
func (h *HostingService) EnsureStalwartListenersOnStartup(ctx context.Context) {
	if h.sandbox {
		return
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return
	}
	for attempt := 0; attempt < 6; attempt++ {
		if ensureStalwartV1Listeners(ctx, creds) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func jmapEnsureDomainID(ctx context.Context, creds stalwartAdminCreds, dom string) (bool, string, error) {
	supported, res, err := stalwartJMAPCall(ctx, creds, [][]any{
		{"x:Domain/query", map[string]any{"filter": map[string]any{"name": dom}, "limit": 1}, "dq"},
	})
	if !supported || err != nil {
		return supported, "", err
	}
	if len(res) > 0 && len(res[0]) >= 2 {
		var qr struct {
			IDs []string `json:"ids"`
		}
		_ = json.Unmarshal(res[0][1], &qr)
		if len(qr.IDs) > 0 {
			return true, qr.IDs[0], nil
		}
	}
	_, dRes, dErr := stalwartJMAPCall(ctx, creds, [][]any{
		{"x:Domain/set", map[string]any{
			"create": map[string]any{"d1": map[string]any{"name": dom}},
		}, "dc"},
	})
	if dErr != nil {
		return true, "", dErr
	}
	if len(dRes) > 0 && len(dRes[0]) >= 2 {
		var setRes struct {
			Created map[string]struct {
				ID string `json:"id"`
			} `json:"created"`
			NotCreated map[string]any `json:"notCreated"`
		}
		_ = json.Unmarshal(dRes[0][1], &setRes)
		if c, ok := setRes.Created["d1"]; ok && c.ID != "" {
			return true, c.ID, nil
		}
		if len(setRes.NotCreated) > 0 {
			return true, "", fmt.Errorf("stalwart JMAP create domain %s failed: %v", dom, setRes.NotCreated)
		}
	}
	return true, "", fmt.Errorf("stalwart JMAP create domain %s returned no id", dom)
}

func jmapFindAccountID(ctx context.Context, creds stalwartAdminCreds, localPart, dom string) (bool, string, error) {
	supported, domRes, err := stalwartJMAPCall(ctx, creds, [][]any{
		{"x:Domain/query", map[string]any{"filter": map[string]any{"name": dom}, "limit": 1}, "dq"},
		{"x:Account/get", map[string]any{"ids": nil}, "ag"},
	})
	if !supported || err != nil {
		return supported, "", err
	}
	domID := ""
	if len(domRes) > 0 && len(domRes[0]) >= 2 {
		var qr struct {
			IDs []string `json:"ids"`
		}
		_ = json.Unmarshal(domRes[0][1], &qr)
		if len(qr.IDs) > 0 {
			domID = qr.IDs[0]
		}
	}
	if len(domRes) > 1 && len(domRes[1]) >= 2 {
		var gr struct {
			List []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				DomainID string `json:"domainId"`
			} `json:"list"`
		}
		_ = json.Unmarshal(domRes[1][1], &gr)
		for _, a := range gr.List {
			if strings.EqualFold(a.Name, localPart) && (domID == "" || a.DomainID == domID) {
				return true, a.ID, nil
			}
		}
	}
	return true, "", nil
}

// syncStalwartCreateMailbox ensures domain and mailbox exist in Stalwart Mail.
// Verified live against Stalwart v1.3.2 JMAP (`POST /jmap` with `x:Domain/set` + `x:Account/set` using
// local-part `name`, `domainId`, and `credentials: {"0": {"@type":"Password","secret":"..."}}`),
// with fallback to legacy `/api/principal` for Stalwart <0.16.
func (h *HostingService) syncStalwartCreateMailbox(ctx context.Context, domainName, address, password string, quotaMB int) (bool, error) {
	if h.sandbox {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	localPart, dom := splitEmailAddress(address, domainName)
	quotaBytes := int64(quotaMB) * 1024 * 1024

	// 1. Try Stalwart v1.x JMAP Management API first
	supported, domID, err := jmapEnsureDomainID(ctx, creds, dom)
	if err != nil {
		return false, err
	}
	if supported {
		ensureStalwartV1Listeners(ctx, creds)
		acctPayload := map[string]any{
			"@type":    "User",
			"name":     localPart,
			"domainId": domID,
			"credentials": map[string]any{
				"0": map[string]any{"@type": "Password", "secret": password},
			},
		}
		_, aRes, aErr := stalwartJMAPCall(ctx, creds, [][]any{
			{"x:Account/set", map[string]any{
				"create": map[string]any{"a1": acctPayload},
			}, "c2"},
		})
		if aErr != nil {
			return false, aErr
		}
		if len(aRes) > 0 && len(aRes[0]) >= 2 {
			var setRes struct {
				NotCreated map[string]any `json:"notCreated"`
			}
			_ = json.Unmarshal(aRes[0][1], &setRes)
			if len(setRes.NotCreated) > 0 {
				return false, fmt.Errorf("stalwart JMAP create account %s failed: %v", address, setRes.NotCreated)
			}
		}
		return true, nil
	}

	// 2. Legacy Stalwart <0.16 REST fallback
	status, _, err := stalwartRequest(ctx, creds, http.MethodPost, "/api/principal", map[string]any{
		"type": "domain",
		"name": dom,
	})
	if err != nil && status != http.StatusConflict {
		return false, err
	}
	_, _, err = stalwartRequest(ctx, creds, http.MethodPost, "/api/principal", map[string]any{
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

// syncStalwartUpdateMailbox updates password/quota in Stalwart Mail (v1.x JMAP with legacy REST fallback).
func (h *HostingService) syncStalwartUpdateMailbox(ctx context.Context, address, newPassword string, quotaMB int) (bool, error) {
	if h.sandbox || strings.TrimSpace(address) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	localPart, dom := splitEmailAddress(address, "")
	quotaBytes := int64(quotaMB) * 1024 * 1024

	supported, acctID, err := jmapFindAccountID(ctx, creds, localPart, dom)
	if err != nil {
		return false, err
	}
	if supported {
		if acctID == "" {
			return false, fmt.Errorf("stalwart account not found: %s", address)
		}
		patch := map[string]any{}
		if strings.TrimSpace(newPassword) != "" {
			patch["credentials"] = map[string]any{
				"0": map[string]any{"@type": "Password", "secret": newPassword},
			}
		}
		if len(patch) == 0 {
			return true, nil
		}
		_, uRes, uErr := stalwartJMAPCall(ctx, creds, [][]any{
			{"x:Account/set", map[string]any{
				"update": map[string]any{acctID: patch},
			}, "u1"},
		})
		if uErr != nil {
			return false, uErr
		}
		if len(uRes) > 0 && len(uRes[0]) >= 2 {
			var setRes struct {
				NotUpdated map[string]any `json:"notUpdated"`
			}
			_ = json.Unmarshal(uRes[0][1], &setRes)
			if len(setRes.NotUpdated) > 0 {
				return false, fmt.Errorf("stalwart JMAP update account %s failed: %v", address, setRes.NotUpdated)
			}
		}
		return true, nil
	}

	ops := []map[string]any{
		{"action": "set", "field": "quota", "value": quotaBytes},
	}
	if strings.TrimSpace(newPassword) != "" {
		ops = append(ops, map[string]any{"action": "set", "field": "secrets", "value": []string{newPassword}})
	}
	_, _, err = stalwartRequest(ctx, creds, http.MethodPatch, "/api/principal/"+url.PathEscape(address), ops)
	if err != nil {
		return false, err
	}
	return true, nil
}

// syncStalwartDeleteMailbox removes a mailbox from Stalwart Mail (v1.x JMAP with legacy REST fallback).
func (h *HostingService) syncStalwartDeleteMailbox(ctx context.Context, address string) (bool, error) {
	if h.sandbox || strings.TrimSpace(address) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, fmt.Errorf("stalwart is not configured")
	}
	localPart, dom := splitEmailAddress(address, "")

	supported, acctID, err := jmapFindAccountID(ctx, creds, localPart, dom)
	if err != nil {
		return false, err
	}
	if supported {
		if acctID == "" {
			return true, nil
		}
		_, dRes, dErr := stalwartJMAPCall(ctx, creds, [][]any{
			{"x:Account/set", map[string]any{
				"destroy": []string{acctID},
			}, "d1"},
		})
		if dErr != nil {
			return false, dErr
		}
		if len(dRes) > 0 && len(dRes[0]) >= 2 {
			var setRes struct {
				NotDestroyed map[string]any `json:"notDestroyed"`
			}
			_ = json.Unmarshal(dRes[0][1], &setRes)
			if len(setRes.NotDestroyed) > 0 {
				return false, fmt.Errorf("stalwart JMAP destroy account %s failed: %v", address, setRes.NotDestroyed)
			}
		}
		return true, nil
	}

	status, _, err := stalwartRequest(ctx, creds, http.MethodDelete, "/api/principal/"+url.PathEscape(address), nil)
	if err != nil && status != http.StatusNotFound {
		return false, err
	}
	return true, nil
}

// SyncDKIMToStalwart pushes a domain's RSA-2048 DKIM signing key to Stalwart Mail.
// Verified live against Stalwart v1.3.2 (`x:DkimSignature/set` with `@type: "Dkim1RsaSha256"`, `domainId`, `selector`,
// `privateKey: {"@type": "Text", "secret": pem}`) and strictly inspects `notCreated`.
func (h *HostingService) SyncDKIMToStalwart(ctx context.Context, domainName, selector, privateKeyPEM string) (bool, error) {
	if h.sandbox || strings.TrimSpace(privateKeyPEM) == "" {
		return false, nil
	}
	creds, ok := h.resolveStalwartCreds(ctx)
	if !ok {
		return false, nil
	}
	dom := strings.ToLower(strings.TrimSpace(domainName))

	supported, domID, err := jmapEnsureDomainID(ctx, creds, dom)
	if err != nil {
		return false, err
	}
	if supported {
		_, dkRes, dkErr := stalwartJMAPCall(ctx, creds, [][]any{
			{"x:DkimSignature/set", map[string]any{
				"create": map[string]any{
					"k1": map[string]any{
						"@type":    "Dkim1RsaSha256",
						"domainId": domID,
						"selector": selector,
						"privateKey": map[string]any{
							"@type":  "Text",
							"secret": privateKeyPEM,
						},
					},
				},
			}, "dk1"},
		})
		if dkErr != nil {
			return false, dkErr
		}
		if len(dkRes) > 0 && len(dkRes[0]) >= 2 {
			var setRes struct {
				NotCreated map[string]any `json:"notCreated"`
			}
			_ = json.Unmarshal(dkRes[0][1], &setRes)
			if len(setRes.NotCreated) > 0 {
				return false, fmt.Errorf("stalwart JMAP create DKIM for %s failed: %v", dom, setRes.NotCreated)
			}
		}
		return true, nil
	}

	_, _, err = stalwartRequest(ctx, creds, http.MethodPost, "/api/dkim", map[string]any{
		"domain":      dom,
		"selector":    selector,
		"algorithm":   "rsa-sha256",
		"private_key": privateKeyPEM,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}
