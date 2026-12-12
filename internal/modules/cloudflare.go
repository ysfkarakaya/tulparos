package modules

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultCloudflareAPI = "https://api.cloudflare.com/client/v4"

// CloudflareStatus represents the sanitized Cloudflare integration state returned to UI (never exposes raw token).
type CloudflareStatus struct {
	Connected      bool   `json:"connected"`
	DemoMode       bool   `json:"demo_mode"`
	AccountID      string `json:"account_id"`
	AccountName    string `json:"account_name"`
	AutoDNSSync    bool   `json:"auto_dns_sync"`
	DefaultProxied bool   `json:"default_proxied"`
	VerifiedAt     string `json:"verified_at"`
}

// CloudflareZone represents a domain zone in the connected Cloudflare account.
type CloudflareZone struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	NameServers []string `json:"name_servers"`
	Plan        string   `json:"plan"`
}

type cfAPIResponse struct {
	Success bool            `json:"success"`
	Errors  []struct{ Message string `json:"message"` } `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

// CloudflareBaseURL overrides the API endpoint for unit testing; defaults to https://api.cloudflare.com/client/v4.
var CloudflareBaseURL = defaultCloudflareAPI

func cfHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

func isDemoCFToken(tok string) bool {
	return strings.HasPrefix(strings.TrimSpace(tok), "cf_demo_")
}

func cfDo(ctx context.Context, method, path, token string, body any) (json.RawMessage, error) {
	base := CloudflareBaseURL
	if base == "" {
		base = defaultCloudflareAPI
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TulparOS/1.0")

	resp, err := cfHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloudflare api unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var env cfAPIResponse
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("cloudflare returned invalid JSON (HTTP %d)", resp.StatusCode)
	}
	if !env.Success || resp.StatusCode >= 400 {
		if len(env.Errors) > 0 && env.Errors[0].Message != "" {
			return nil, errors.New("Cloudflare: " + env.Errors[0].Message)
		}
		return nil, fmt.Errorf("Cloudflare API error (HTTP %d)", resp.StatusCode)
	}
	return env.Result, nil
}

func (h *HostingService) loadCloudflareToken(ctx context.Context) (token, accountID string, status *CloudflareStatus, err error) {
	var enc, accID, accName, verAt string
	var autoSync, defProx int
	err = h.store.Reader.QueryRowContext(ctx, `
		SELECT api_token_enc, account_id, account_name, auto_dns_sync, default_proxied, verified_at
		FROM cloudflare_config WHERE id = 1
	`).Scan(&enc, &accID, &accName, &autoSync, &defProx, &verAt)
	if err != nil || enc == "" {
		return "", "", &CloudflareStatus{Connected: false, AutoDNSSync: true, DefaultProxied: true}, nil
	}
	plain := enc
	if h.vault != nil {
		if dec, dErr := h.vault.Decrypt(enc); dErr == nil {
			plain = dec
		}
	}
	st := &CloudflareStatus{
		Connected:      plain != "",
		DemoMode:       isDemoCFToken(plain),
		AccountID:      accID,
		AccountName:    accName,
		AutoDNSSync:    autoSync == 1,
		DefaultProxied: defProx == 1,
		VerifiedAt:     verAt,
	}
	return plain, accID, st, nil
}

// GetCloudflareStatus returns connection status without leaking the API token.
func (h *HostingService) GetCloudflareStatus(ctx context.Context) (*CloudflareStatus, error) {
	_, _, st, err := h.loadCloudflareToken(ctx)
	return st, err
}

// ConnectCloudflare verifies a Cloudflare API Token against Cloudflare API v4 (or sandbox cf_demo_ token)
// and persists it encrypted with AES-256-GCM.
func (h *HostingService) ConnectCloudflare(ctx context.Context, rawToken string, autoDNSSync, defaultProxied bool) (*CloudflareStatus, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, errors.New("Cloudflare API token is required")
	}

	var accID, accName string
	if isDemoCFToken(rawToken) {
		accID = "demo-acc-" + randHex(4)
		accName = "TulparOS Sandbox Demo Account"
	} else {
		// 1. Verify token
		if _, err := cfDo(ctx, http.MethodGet, "/user/tokens/verify", rawToken, nil); err != nil {
			return nil, fmt.Errorf("token verification failed: %w", err)
		}
		// 2. Fetch primary account ID & name
		res, err := cfDo(ctx, http.MethodGet, "/accounts?per_page=5", rawToken, nil)
		if err == nil {
			var accounts []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if json.Unmarshal(res, &accounts) == nil && len(accounts) > 0 {
				accID = accounts[0].ID
				accName = accounts[0].Name
			}
		}
		if accName == "" {
			accName = "Cloudflare Connected Account"
		}
	}

	enc := rawToken
	if h.vault != nil {
		var err error
		enc, err = h.vault.Encrypt(rawToken)
		if err != nil {
			return nil, err
		}
	}
	autoInt, proxInt := 0, 0
	if autoDNSSync {
		autoInt = 1
	}
	if defaultProxied {
		proxInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := h.store.Writer.ExecContext(ctx, `
		INSERT INTO cloudflare_config (id, api_token_enc, account_id, account_name, auto_dns_sync, default_proxied, verified_at, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			api_token_enc = excluded.api_token_enc,
			account_id = excluded.account_id,
			account_name = excluded.account_name,
			auto_dns_sync = excluded.auto_dns_sync,
			default_proxied = excluded.default_proxied,
			verified_at = excluded.verified_at,
			updated_at = excluded.updated_at
	`, enc, accID, accName, autoInt, proxInt, now, now)
	if err != nil {
		return nil, err
	}
	return h.GetCloudflareStatus(ctx)
}

// UpdateCloudflarePrefs updates auto_dns_sync and default_proxied without requiring re-entering the token.
func (h *HostingService) UpdateCloudflarePrefs(ctx context.Context, autoDNSSync, defaultProxied bool) (*CloudflareStatus, error) {
	a, p := 0, 0
	if autoDNSSync {
		a = 1
	}
	if defaultProxied {
		p = 1
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE cloudflare_config SET auto_dns_sync = ?, default_proxied = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
	`, a, p)
	if err != nil {
		return nil, err
	}
	return h.GetCloudflareStatus(ctx)
}

// DisconnectCloudflare wipes the stored Cloudflare token and configuration.
func (h *HostingService) DisconnectCloudflare(ctx context.Context) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM cloudflare_config WHERE id = 1`)
	return err
}

// ListCloudflareZones returns all zones in the connected Cloudflare account.
func (h *HostingService) ListCloudflareZones(ctx context.Context) ([]CloudflareZone, error) {
	token, _, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return nil, errors.New("Cloudflare is not connected")
	}
	if st.DemoMode {
		// Reflect local TulparOS domains as active demo Cloudflare zones
		rows, _ := h.store.Reader.QueryContext(ctx, `SELECT id, name FROM domains ORDER BY created_at DESC`)
		out := []CloudflareZone{}
		if rows != nil {
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var id, name string
				if rows.Scan(&id, &name) == nil {
					out = append(out, CloudflareZone{
						ID:          "cfz_" + id[:minInt(8, len(id))],
						Name:        name,
						Status:      "active",
						NameServers: []string{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"},
						Plan:        "Free",
					})
				}
			}
		}
		return out, nil
	}

	res, err := cfDo(ctx, http.MethodGet, "/zones?per_page=50", token, nil)
	if err != nil {
		return nil, err
	}
	var rawZones []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Status      string   `json:"status"`
		NameServers []string `json:"name_servers"`
		Plan        struct {
			Name string `json:"name"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(res, &rawZones); err != nil {
		return nil, err
	}
	out := make([]CloudflareZone, 0, len(rawZones))
	for _, z := range rawZones {
		out = append(out, CloudflareZone{
			ID: z.ID, Name: z.Name, Status: z.Status, NameServers: z.NameServers, Plan: z.Plan.Name,
		})
	}
	return out, nil
}

// AddZoneToCloudflare adds a domain to Cloudflare and returns its assigned NS1/NS2 nameservers.
func (h *HostingService) AddZoneToCloudflare(ctx context.Context, domainName string) (*CloudflareZone, error) {
	domainName = rootDomainName(domainName)
	if domainName == "" {
		return nil, errors.New("valid domain name required")
	}
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return nil, errors.New("Cloudflare is not connected")
	}
	if st.DemoMode {
		return &CloudflareZone{
			ID:          "cfz_" + randHex(6),
			Name:        domainName,
			Status:      "pending",
			NameServers: []string{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"},
			Plan:        "Free",
		}, nil
	}

	payload := map[string]any{"name": domainName, "type": "full"}
	if accID != "" {
		payload["account"] = map[string]string{"id": accID}
	}
	res, err := cfDo(ctx, http.MethodPost, "/zones", token, payload)
	if err != nil {
		return nil, err
	}
	var z struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Status      string   `json:"status"`
		NameServers []string `json:"name_servers"`
	}
	if err := json.Unmarshal(res, &z); err != nil {
		return nil, err
	}
	return &CloudflareZone{ID: z.ID, Name: z.Name, Status: z.Status, NameServers: z.NameServers, Plan: "Free"}, nil
}

func (h *HostingService) findOrCreateZoneID(ctx context.Context, token, accID, domainName string) (string, error) {
	root := rootDomainName(domainName)
	res, err := cfDo(ctx, http.MethodGet, "/zones?name="+root, token, nil)
	if err == nil {
		var zones []struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(res, &zones) == nil && len(zones) > 0 {
			return zones[0].ID, nil
		}
	}
	z, err := h.AddZoneToCloudflare(ctx, root)
	if err != nil {
		return "", err
	}
	return z.ID, nil
}

// PushDNSToCloudflare synchronizes all TulparOS dns_records for domainID up to Cloudflare DNS.
func (h *HostingService) PushDNSToCloudflare(ctx context.Context, domainID string, proxiedOverride *bool) (pushed int, zoneID string, err error) {
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return 0, "", errors.New("Cloudflare is not connected")
	}
	var domName string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT name FROM domains WHERE id = ?`, domainID).Scan(&domName); err != nil {
		return 0, "", errors.New("domain not found")
	}
	records, err := h.ListDNSRecords(ctx, domainID)
	if err != nil {
		return 0, "", err
	}
	proxied := st.DefaultProxied
	if proxiedOverride != nil {
		proxied = *proxiedOverride
	}

	if st.DemoMode {
		return len(records), "cfz_demo_" + sanitizeIdent(domName), nil
	}

	zoneID, err = h.findOrCreateZoneID(ctx, token, accID, domName)
	if err != nil {
		return 0, "", err
	}

	// Fetch existing CF records to update in place rather than duplicate
	existing := map[string]string{} // "TYPE|FQDN" -> record_id
	if exRaw, eErr := cfDo(ctx, http.MethodGet, "/zones/"+zoneID+"/dns_records?per_page=100", token, nil); eErr == nil {
		var list []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(exRaw, &list) == nil {
			for _, r := range list {
				existing[strings.ToUpper(r.Type)+"|"+strings.ToLower(r.Name)] = r.ID
			}
		}
	}

	for _, rec := range records {
		fqdn := rec.Name
		if fqdn == "@" || fqdn == "" {
			fqdn = domName
		} else if !strings.Contains(fqdn, ".") {
			fqdn = fqdn + "." + domName
		}
		canProxy := rec.RecordType == "A" || rec.RecordType == "AAAA" || rec.RecordType == "CNAME"
		payload := map[string]any{
			"type":    rec.RecordType,
			"name":    fqdn,
			"content": rec.Value,
			"ttl":     rec.TTL,
			"proxied": canProxy && proxied,
		}
		if rec.RecordType == "MX" || rec.RecordType == "SRV" {
			payload["priority"] = rec.Priority
		}
		key := strings.ToUpper(rec.RecordType) + "|" + strings.ToLower(fqdn)
		if cfRecID, ok := existing[key]; ok {
			if _, pErr := cfDo(ctx, http.MethodPut, "/zones/"+zoneID+"/dns_records/"+cfRecID, token, payload); pErr == nil {
				pushed++
			}
		} else {
			if _, pErr := cfDo(ctx, http.MethodPost, "/zones/"+zoneID+"/dns_records", token, payload); pErr == nil {
				pushed++
			}
		}
	}
	return pushed, zoneID, nil
}

// PullDNSFromCloudflare imports DNS records from Cloudflare Zone into TulparOS dns_records.
func (h *HostingService) PullDNSFromCloudflare(ctx context.Context, domainID string) (imported int, err error) {
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return 0, errors.New("Cloudflare is not connected")
	}
	var domName string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT name FROM domains WHERE id = ?`, domainID).Scan(&domName); err != nil {
		return 0, errors.New("domain not found")
	}
	if st.DemoMode {
		_, _ = h.AddDNSRecord(ctx, DNSRecord{DomainID: domainID, RecordType: "A", Name: "@", Value: "104.21.10.5", TTL: 300, Proxied: true})
		_, _ = h.AddDNSRecord(ctx, DNSRecord{DomainID: domainID, RecordType: "CNAME", Name: "www", Value: domName, TTL: 300, Proxied: true})
		return 2, nil
	}

	zoneID, err := h.findOrCreateZoneID(ctx, token, accID, domName)
	if err != nil {
		return 0, err
	}
	raw, err := cfDo(ctx, http.MethodGet, "/zones/"+zoneID+"/dns_records?per_page=100", token, nil)
	if err != nil {
		return 0, err
	}
	var cfRecs []struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Content  string `json:"content"`
		TTL      int    `json:"ttl"`
		Priority int    `json:"priority"`
		Proxied  bool   `json:"proxied"`
	}
	if err := json.Unmarshal(raw, &cfRecs); err != nil {
		return 0, err
	}
	for _, r := range cfRecs {
		rel := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(r.Name), "."+strings.ToLower(domName)), strings.ToLower(domName))
		if rel == "" {
			rel = "@"
		}
		if _, aErr := h.AddDNSRecord(ctx, DNSRecord{
			DomainID: domainID, RecordType: r.Type, Name: rel, Value: r.Content,
			TTL: r.TTL, Priority: r.Priority, Proxied: r.Proxied,
		}); aErr == nil {
			imported++
		}
	}
	return imported, nil
}

// CreateOneClickCloudflareTunnel provisions a Cloudflare Tunnel via API, attaches the DNS CNAME
// (<tunnel_id>.cfargotunnel.com, Proxied=true), and saves the encrypted tunnel token in TulparOS in 1 click!
func (h *HostingService) CreateOneClickCloudflareTunnel(ctx context.Context, userID, domainID, hostname, localTarget string) (*TunnelItem, string, error) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" && domainID != "" {
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT name FROM domains WHERE id = ?`, domainID).Scan(&hostname)
	}
	if hostname == "" {
		return nil, "", errors.New("public hostname or domain is required")
	}
	if strings.TrimSpace(localTarget) == "" {
		localTarget = "http://127.0.0.1:80"
	}

	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return nil, "", errors.New("connect your Cloudflare API token first")
	}

	tunName := "tulpar-" + sanitizeIdent(hostname)
	var cfTunnelID, cfTunnelToken string

	if st.DemoMode {
		cfTunnelID = "demo-" + randHex(8)
		cfTunnelToken = "eyJ0dWxwYXIiOiJkZW1vIn0." + randHex(16)
	} else {
		if accID == "" {
			return nil, "", errors.New("Cloudflare account ID not found on token; grant Account:Cloudflare Tunnel:Edit permission")
		}
		secretBytes := make([]byte, 32)
		_, _ = rand.Read(secretBytes)
		tunSecretB64 := base64.StdEncoding.EncodeToString(secretBytes)

		// 1. Create Tunnel on Cloudflare
		res, err := cfDo(ctx, http.MethodPost, "/accounts/"+accID+"/cfd_tunnel", token, map[string]any{
			"name":          tunName,
			"tunnel_secret": tunSecretB64,
			"config_src":    "cloudflare",
		})
		if err != nil {
			return nil, "", fmt.Errorf("create cloudflare tunnel: %w", err)
		}
		var created struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
		if err := json.Unmarshal(res, &created); err != nil || created.ID == "" {
			return nil, "", errors.New("unexpected Cloudflare tunnel response")
		}
		cfTunnelID = created.ID
		cfTunnelToken = created.Token

		// Fetch token explicitly if not returned inline
		if cfTunnelToken == "" {
			if tRaw, tErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/token", token, nil); tErr == nil {
				_ = json.Unmarshal(tRaw, &cfTunnelToken)
			}
		}

		// 2. Configure remote ingress rule (hostname -> localTarget)
		_, _ = cfDo(ctx, http.MethodPut, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, map[string]any{
			"config": map[string]any{
				"ingress": []map[string]any{
					{"hostname": hostname, "service": localTarget},
					{"service": "http_status:404"},
				},
			},
		})

		// 3. Automatically create Proxied CNAME record in Cloudflare DNS
		if zoneID, zErr := h.findOrCreateZoneID(ctx, token, accID, hostname); zErr == nil {
			_, _ = cfDo(ctx, http.MethodPost, "/zones/"+zoneID+"/dns_records", token, map[string]any{
				"type":    "CNAME",
				"name":    hostname,
				"content": cfTunnelID + ".cfargotunnel.com",
				"proxied": true,
				"ttl":     1,
			})
		}
	}

	// Mirror CNAME locally in TulparOS DNS if domainID was selected
	if domainID != "" {
		_, _ = h.AddDNSRecord(ctx, DNSRecord{
			DomainID: domainID, RecordType: "CNAME", Name: "@",
			Value: cfTunnelID + ".cfargotunnel.com", TTL: 300, Proxied: true,
		})
	}

	item, err := h.CreateTunnel(ctx, userID, domainID, "cloudflare", tunName, hostname, localTarget, cfTunnelToken)
	if err != nil {
		return nil, "", err
	}
	return item, cfTunnelID + ".cfargotunnel.com", nil
}

func rootDomainName(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	return parts[len(parts)-2] + "." + parts[len(parts)-1]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
