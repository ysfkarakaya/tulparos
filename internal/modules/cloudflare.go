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
	"net"
	"net/http"
	"strings"
	"time"
)

const defaultCloudflareAPI = "https://api.cloudflare.com/client/v4"

// CloudflareStatus represents the sanitized Cloudflare integration state returned to UI (never exposes raw token).
type CloudflareStatus struct {
	Connected      bool                     `json:"connected"`
	DemoMode       bool                     `json:"demo_mode"`
	AccountID      string                   `json:"account_id"`
	AccountName    string                   `json:"account_name"`
	AutoDNSSync    bool                     `json:"auto_dns_sync"`
	DefaultProxied bool                     `json:"default_proxied"`
	AutoTunnel     bool                     `json:"auto_tunnel"`
	LiveConnector  bool                     `json:"live_connector"`
	VerifiedAt     string                   `json:"verified_at"`
	Connector      CloudflaredConnectorInfo `json:"connector"`
}

// AutoTunnelResult reports each automated step completed when provisioning a 1-click Cloudflare Tunnel.
type AutoTunnelResult struct {
	Tunnel            *TunnelItem `json:"tunnel"`
	CNameTarget       string      `json:"cname_target"`
	PublicURL         string      `json:"public_url"`
	ZoneID            string      `json:"zone_id"`
	IngressConfigured bool        `json:"ingress_configured"`
	DNSUpserted       bool        `json:"dns_upserted"`
	ConnectorStatus   string      `json:"connector_status"`
	Steps             []string    `json:"steps"`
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
	var autoSync, defProx, autoTun, liveConn int
	connInfo := CloudflaredConnectorInfo{Mode: "sandbox", BinaryAvailable: false}
	if h.cfRunner != nil {
		connInfo = h.cfRunner.Info()
	}
	err = h.store.Reader.QueryRowContext(ctx, `
		SELECT api_token_enc, account_id, account_name, auto_dns_sync, default_proxied, auto_tunnel, live_connector, verified_at
		FROM cloudflare_config WHERE id = 1
	`).Scan(&enc, &accID, &accName, &autoSync, &defProx, &autoTun, &liveConn, &verAt)
	if err != nil || enc == "" {
		return "", "", &CloudflareStatus{Connected: false, AutoDNSSync: true, DefaultProxied: true, AutoTunnel: false, LiveConnector: false, Connector: connInfo}, nil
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
		AutoTunnel:     autoTun == 1,
		LiveConnector:  liveConn == 1,
		VerifiedAt:     verAt,
		Connector:      connInfo,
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

// UpdateCloudflarePrefs updates auto_dns_sync, default_proxied, and auto_tunnel without requiring re-entering the token.
func (h *HostingService) UpdateCloudflarePrefs(ctx context.Context, autoDNSSync, defaultProxied, autoTunnel bool) (*CloudflareStatus, error) {
	a, p, at := 0, 0, 0
	if autoDNSSync {
		a = 1
	}
	if defaultProxied {
		p = 1
	}
	if autoTunnel {
		at = 1
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE cloudflare_config SET auto_dns_sync = ?, default_proxied = ?, auto_tunnel = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
	`, a, p, at)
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
	host := strings.ToLower(strings.TrimSpace(domainName))
	// 1. Prefer longest matching existing zone in the account (handles .com.tr, .co.uk, nested subdomains accurately)
	if res, err := cfDo(ctx, http.MethodGet, "/zones?per_page=50", token, nil); err == nil {
		var zones []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(res, &zones) == nil {
			bestID, bestLen := "", 0
			for _, z := range zones {
				zn := strings.ToLower(z.Name)
				if host == zn || strings.HasSuffix(host, "."+zn) {
					if len(zn) > bestLen {
						bestID = z.ID
						bestLen = len(zn)
					}
				}
			}
			if bestID != "" {
				return bestID, nil
			}
		}
	}
	// 2. Fallback exact root lookup or create
	root := rootDomainName(host)
	if res, err := cfDo(ctx, http.MethodGet, "/zones?name="+root, token, nil); err == nil {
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
		// Never push private LAN / loopback IPs (192.168.x.x, 10.x.x.x, 127.x.x.x) to public Cloudflare DNS
		if (rec.RecordType == "A" || rec.RecordType == "AAAA") && isPrivateIP(rec.Value) {
			continue
		}
		// Never push local placeholder NS records to Cloudflare (Cloudflare manages authoritative NS)
		if rec.RecordType == "NS" {
			continue
		}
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

// CreateOneClickCloudflareTunnel provisions (or reuses) a Cloudflare Tunnel via API, configures
// remote ingress, upserts the Proxied DNS CNAME (<tunnel_id>.cfargotunnel.com), saves the encrypted
// tunnel token in TulparOS, and automatically starts the local cloudflared connector!
func (h *HostingService) CreateOneClickCloudflareTunnel(ctx context.Context, userID, domainID, hostname, localTarget string) (*AutoTunnelResult, error) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" && domainID != "" {
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT name FROM domains WHERE id = ?`, domainID).Scan(&hostname)
	}
	if hostname == "" {
		return nil, errors.New("public hostname or domain is required")
	}
	if strings.TrimSpace(localTarget) == "" {
		localTarget = "http://127.0.0.1:80"
	}

	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return nil, errors.New("connect your Cloudflare API token first")
	}

	tunName := "tulpar-" + sanitizeIdent(hostname)
	var cfTunnelID, cfTunnelToken, zoneID string
	var ingressOK, dnsOK bool
	steps := []string{}

	if st.DemoMode {
		cfTunnelID = "demo-" + randHex(8)
		cfTunnelToken = "eyJ0dWxwYXIiOiJkZW1vIn0." + randHex(16)
		zoneID = "cfz_demo_" + sanitizeIdent(rootDomainName(hostname))
		ingressOK = true
		dnsOK = true
		steps = append(steps,
			"Tunnel created in Cloudflare (Demo)",
			"Remote ingress configured: https://"+hostname+" → "+localTarget,
			"Proxied CNAME synced: "+hostname+" → "+cfTunnelID+".cfargotunnel.com",
		)
	} else {
		if accID == "" {
			return nil, errors.New("Cloudflare account ID not found on token; grant Account:Cloudflare Tunnel:Edit permission")
		}

		// 1. Reuse existing active tunnel with same name if present, otherwise create a new one
		if listRaw, lErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel?name="+tunName+"&is_deleted=false", token, nil); lErr == nil {
			var existingTuns []struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(listRaw, &existingTuns) == nil && len(existingTuns) > 0 {
				cfTunnelID = existingTuns[0].ID
				steps = append(steps, "Existing Cloudflare Tunnel reused: "+tunName)
			}
		}

		if cfTunnelID == "" {
			secretBytes := make([]byte, 32)
			_, _ = rand.Read(secretBytes)
			tunSecretB64 := base64.StdEncoding.EncodeToString(secretBytes)

			res, err := cfDo(ctx, http.MethodPost, "/accounts/"+accID+"/cfd_tunnel", token, map[string]any{
				"name":          tunName,
				"tunnel_secret": tunSecretB64,
				"config_src":    "cloudflare",
			})
			if err != nil {
				return nil, fmt.Errorf("create cloudflare tunnel: %w", err)
			}
			var created struct {
				ID    string `json:"id"`
				Token string `json:"token"`
			}
			if err := json.Unmarshal(res, &created); err != nil || created.ID == "" {
				return nil, errors.New("unexpected Cloudflare tunnel response")
			}
			cfTunnelID = created.ID
			cfTunnelToken = created.Token
			steps = append(steps, "Cloudflare Tunnel created: "+tunName)
		}

		// Fetch connector token explicitly if not returned inline
		if cfTunnelToken == "" {
			if tRaw, tErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/token", token, nil); tErr == nil {
				_ = json.Unmarshal(tRaw, &cfTunnelToken)
			}
		}

		// 2. Configure remote ingress rule (hostname + automatic www.<root> -> localTarget)
		ingressRules := []map[string]any{
			{"hostname": hostname, "service": localTarget},
		}
		isRoot := hostname == rootDomainName(hostname)
		if isRoot {
			ingressRules = append(ingressRules, map[string]any{
				"hostname": "www." + hostname,
				"service":  localTarget,
			})
		}
		ingressRules = append(ingressRules, map[string]any{"service": "http_status:404"})

		if _, iErr := cfDo(ctx, http.MethodPut, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, map[string]any{
			"config": map[string]any{"ingress": ingressRules},
		}); iErr == nil {
			ingressOK = true
			if isRoot {
				steps = append(steps, "Remote ingress configured: https://"+hostname+" (+ www) → "+localTarget)
			} else {
				steps = append(steps, "Remote ingress configured: https://"+hostname+" → "+localTarget)
			}
		}

		// 3. Upsert Proxied CNAME record in Cloudflare DNS (both @ and www when root domain)
		cnameVal := cfTunnelID + ".cfargotunnel.com"
		if zID, zErr := h.findOrCreateZoneID(ctx, token, accID, hostname); zErr == nil {
			zoneID = zID
			upsertTargets := []string{hostname}
			if isRoot {
				upsertTargets = append(upsertTargets, "www."+hostname)
			}
			for _, targetHost := range upsertTargets {
				if h.upsertCloudflareCNAME(ctx, token, zoneID, targetHost, cnameVal) == nil {
					dnsOK = true
					steps = append(steps, "Proxied CNAME synced: "+targetHost+" → "+cnameVal)
				}
			}
		}
	}

	// Mirror CNAME locally in TulparOS DNS if domainID was selected
	if domainID != "" {
		_, _ = h.AddDNSRecord(ctx, DNSRecord{
			DomainID: domainID, RecordType: "CNAME", Name: "@",
			Value: cfTunnelID + ".cfargotunnel.com", TTL: 300, Proxied: true,
		})
	}

	item, err := h.createTunnelWithCF(ctx, userID, domainID, "cloudflare", tunName, hostname, localTarget, cfTunnelToken, cfTunnelID)
	if err != nil {
		return nil, err
	}
	steps = append(steps, "Local cloudflared connector: "+item.ConnectorStatus)

	return &AutoTunnelResult{
		Tunnel:            item,
		CNameTarget:       cfTunnelID + ".cfargotunnel.com",
		PublicURL:         "https://" + hostname,
		ZoneID:            zoneID,
		IngressConfigured: ingressOK,
		DNSUpserted:       dnsOK,
		ConnectorStatus:   item.ConnectorStatus,
		Steps:             steps,
	}, nil
}

// SyncCloudflareTunnels imports existing active tunnels from the connected Cloudflare account into TulparOS.
func (h *HostingService) SyncCloudflareTunnels(ctx context.Context, userID string) (imported int, err error) {
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return 0, errors.New("Cloudflare is not connected")
	}
	if st.DemoMode {
		return 0, nil
	}
	if accID == "" {
		return 0, errors.New("Cloudflare account ID not found on token")
	}

	raw, err := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel?is_deleted=false&per_page=50", token, nil)
	if err != nil {
		return 0, err
	}
	var remoteTuns []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &remoteTuns); err != nil {
		return 0, err
	}

	// Collect already-known cf_tunnel_id or names in TulparOS
	known := map[string]bool{}
	rows, _ := h.store.Reader.QueryContext(ctx, `SELECT cf_tunnel_id, name FROM tunnels WHERE provider = 'cloudflare'`)
	if rows != nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var cid, nm string
			if rows.Scan(&cid, &nm) == nil {
				if cid != "" {
					known[cid] = true
				}
				known["name:"+nm] = true
			}
		}
	}

	for _, rt := range remoteTuns {
		if known[rt.ID] || known["name:"+rt.Name] {
			continue
		}
		hostname := rt.Name + ".cfargotunnel.com"
		target := "http://127.0.0.1:80"
		if cfgRaw, cErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+rt.ID+"/configurations", token, nil); cErr == nil {
			var cfg struct {
				Config struct {
					Ingress []struct {
						Hostname string `json:"hostname"`
						Service  string `json:"service"`
					} `json:"ingress"`
				} `json:"config"`
			}
			if json.Unmarshal(cfgRaw, &cfg) == nil {
				for _, rule := range cfg.Config.Ingress {
					if rule.Hostname != "" {
						hostname = rule.Hostname
						if rule.Service != "" {
							target = rule.Service
						}
						break
					}
				}
			}
		}
		tunTok := ""
		if tRaw, tErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+rt.ID+"/token", token, nil); tErr == nil {
			_ = json.Unmarshal(tRaw, &tunTok)
		}
		if _, cErr := h.createTunnelWithCF(ctx, userID, "", "cloudflare", rt.Name, hostname, target, tunTok, rt.ID); cErr == nil {
			imported++
		}
	}
	return imported, nil
}

var multiPartTLDs = map[string]bool{
	"com.tr": true, "org.tr": true, "net.tr": true, "gen.tr": true, "web.tr": true, "gov.tr": true, "edu.tr": true, "biz.tr": true, "info.tr": true,
	"co.uk": true, "org.uk": true, "ac.uk": true, "gov.uk": true,
	"com.br": true, "com.au": true, "co.jp": true, "com.cn": true, "co.nz": true, "co.za": true, "com.mx": true,
}

func rootDomainName(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	last2 := parts[len(parts)-2] + "." + parts[len(parts)-1]
	if multiPartTLDs[last2] && len(parts) >= 3 {
		return parts[len(parts)-3] + "." + last2
	}
	return last2
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func isPrivateIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}

func (h *HostingService) upsertCloudflareCNAME(ctx context.Context, token, zoneID, fqdn, target string) error {
	dnsPayload := map[string]any{
		"type":    "CNAME",
		"name":    fqdn,
		"content": target,
		"proxied": true,
		"ttl":     1,
	}
	existingID := ""
	if exRaw, eErr := cfDo(ctx, http.MethodGet, "/zones/"+zoneID+"/dns_records?name="+fqdn, token, nil); eErr == nil {
		var recs []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		}
		if json.Unmarshal(exRaw, &recs) == nil {
			for _, r := range recs {
				if r.Type == "CNAME" || r.Type == "A" || r.Type == "AAAA" {
					if existingID == "" {
						existingID = r.ID
					} else {
						_, _ = cfDo(ctx, http.MethodDelete, "/zones/"+zoneID+"/dns_records/"+r.ID, token, nil)
					}
				}
			}
		}
	}
	if existingID != "" {
		_, err := cfDo(ctx, http.MethodPut, "/zones/"+zoneID+"/dns_records/"+existingID, token, dnsPayload)
		return err
	}
	_, err := cfDo(ctx, http.MethodPost, "/zones/"+zoneID+"/dns_records", token, dnsPayload)
	return err
}

// PublishHostnameResult reports every automated step taken when publishing a domain or subdomain via Cloudflare.
type PublishHostnameResult struct {
	Hostname        string   `json:"hostname"`
	PublicURL       string   `json:"public_url"`
	Mode            string   `json:"mode"` // shared_tunnel | new_tunnel | dns_only | local_only
	CNameTarget     string   `json:"cname_target,omitempty"`
	DNSUpserted     bool     `json:"dns_upserted"`
	IngressUpdated  bool     `json:"ingress_updated"`
	Steps           []string `json:"steps"`
}

// AttachHostnameToCloudflare automatically publishes a subdomain (or domain) on Cloudflare:
// 1. If a parent/root domain already has an active Cloudflare Tunnel, appends an ingress rule
//    for hostname -> localTarget onto that SAME shared tunnel (zero extra cloudflared process!)
//    and upserts the Proxied CNAME (<cf_tunnel_id>.cfargotunnel.com) in Cloudflare DNS immediately.
// 2. If no shared tunnel exists and createTunnelIfMissing is true, runs CreateOneClickCloudflareTunnel.
// 3. Otherwise pushes the domain's DNS records to Cloudflare DNS if connected.
func (h *HostingService) AttachHostnameToCloudflare(
	ctx context.Context,
	userID, domainID, parentDomainID, hostname, localTarget string,
	createTunnelIfMissing bool,
) (*PublishHostnameResult, error) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	res := &PublishHostnameResult{
		Hostname:  hostname,
		PublicURL: "https://" + hostname,
		Mode:      "local_only",
		Steps:     []string{},
	}

	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected {
		return res, nil
	}
	if strings.TrimSpace(localTarget) == "" {
		localTarget = "http://127.0.0.1:8088"
	}

	// Look for an existing active Cloudflare Tunnel on the parent domain or same root domain!
	root := rootDomainName(hostname)
	var sharedCFTunnelID, sharedTarget string
	_ = h.store.Reader.QueryRowContext(ctx, `
		SELECT cf_tunnel_id, local_target FROM tunnels
		WHERE provider = 'cloudflare' AND cf_tunnel_id != '' AND status = 'running'
		  AND (domain_id = ? OR LOWER(public_hostname) = ? OR LOWER(public_hostname) LIKE ?)
		ORDER BY created_at ASC LIMIT 1
	`, parentDomainID, root, "%."+root).Scan(&sharedCFTunnelID, &sharedTarget)

	if sharedCFTunnelID != "" {
		if strings.TrimSpace(sharedTarget) != "" {
			localTarget = sharedTarget
		}
		cnameVal := sharedCFTunnelID + ".cfargotunnel.com"
		res.Mode = "shared_tunnel"
		res.CNameTarget = cnameVal

		if st.DemoMode {
			res.IngressUpdated = true
			res.DNSUpserted = true
			res.Steps = append(res.Steps,
				"Shared Cloudflare Tunnel ingress updated (Demo): "+hostname+" → "+localTarget,
				"Proxied CNAME synced in Cloudflare DNS: "+hostname+" → "+cnameVal,
			)
			return res, nil
		}

		// 1. Read existing ingress rules on the shared tunnel, upsert hostname rule, preserve all other hostnames!
		if accID != "" {
			if err := h.upsertSharedTunnelIngress(ctx, token, accID, sharedCFTunnelID, hostname, localTarget); err == nil {
				res.IngressUpdated = true
				res.Steps = append(res.Steps, "Aktif Cloudflare Tüneli ingress listesine eklendi: "+hostname+" → "+localTarget)
			} else {
				res.Steps = append(res.Steps, "Tünel ingress uyarısı: "+err.Error())
			}
		}

		// 2. Upsert Proxied CNAME in Cloudflare DNS Zone (e.g. test.servisdefterim.com -> <tunnel_id>.cfargotunnel.com)
		if zID, zErr := h.findOrCreateZoneID(ctx, token, accID, hostname); zErr == nil {
			if uErr := h.upsertCloudflareCNAME(ctx, token, zID, hostname, cnameVal); uErr == nil {
				res.DNSUpserted = true
				res.Steps = append(res.Steps, "Cloudflare DNS Proxied CNAME eklendi: "+hostname+" → "+cnameVal)
			} else {
				res.Steps = append(res.Steps, "Cloudflare DNS uyarısı: "+uErr.Error())
			}
		}

		// Mirror CNAME locally on the parent domain zone so TulparOS DNS table stays in sync too
		if parentDomainID != "" {
			subLabel := strings.TrimSuffix(hostname, "."+root)
			if subLabel != "" && subLabel != hostname {
				_, _ = h.store.Writer.ExecContext(ctx, `DELETE FROM dns_records WHERE domain_id = ? AND LOWER(name) = ? AND record_type IN ('A','AAAA','CNAME')`, parentDomainID, subLabel)
				_, _ = h.AddDNSRecord(ctx, DNSRecord{
					DomainID: parentDomainID, RecordType: "CNAME", Name: subLabel,
					Value: cnameVal, TTL: 300, Proxied: true,
				})
			}
		}
		if domainID != "" {
			_, _ = h.store.Writer.ExecContext(ctx, `DELETE FROM dns_records WHERE domain_id = ? AND name = '@' AND record_type IN ('A','AAAA','CNAME')`, domainID)
			_, _ = h.AddDNSRecord(ctx, DNSRecord{
				DomainID: domainID, RecordType: "CNAME", Name: "@",
				Value: cnameVal, TTL: 300, Proxied: true,
			})
		}
		return res, nil
	}

	// No shared tunnel exists yet: either provision a brand-new 1-click tunnel or push plain DNS records
	if createTunnelIfMissing {
		tunRes, tErr := h.CreateOneClickCloudflareTunnel(ctx, userID, domainID, hostname, localTarget)
		if tErr != nil {
			return res, tErr
		}
		res.Mode = "new_tunnel"
		res.CNameTarget = tunRes.CNameTarget
		res.DNSUpserted = tunRes.DNSUpserted
		res.IngressUpdated = tunRes.IngressConfigured
		res.Steps = append(res.Steps, tunRes.Steps...)
		return res, nil
	}

	// Plain Cloudflare DNS push for parent zone (e.g. CNAME test -> root)
	pushTargetID := parentDomainID
	if pushTargetID == "" {
		pushTargetID = domainID
	}
	if pushTargetID != "" {
		if n, _, pErr := h.PushDNSToCloudflare(ctx, pushTargetID, nil); pErr == nil && n > 0 {
			res.Mode = "dns_only"
			res.DNSUpserted = true
			res.Steps = append(res.Steps, fmt.Sprintf("Cloudflare DNS'e %d kayıt otomatik senkronlandı", n))
		}
	}
	return res, nil
}

// upsertSharedTunnelIngress reads the tunnel's current ingress list, updates/adds hostname -> service,
// and keeps every other hostname rule intact.
func (h *HostingService) upsertSharedTunnelIngress(ctx context.Context, token, accID, cfTunnelID, hostname, service string) error {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	var existing []map[string]any
	if cfgRaw, err := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, nil); err == nil {
		var parsed struct {
			Config struct {
				Ingress []map[string]any `json:"ingress"`
			} `json:"config"`
		}
		if json.Unmarshal(cfgRaw, &parsed) == nil {
			existing = parsed.Config.Ingress
		}
	}

	out := make([]map[string]any, 0, len(existing)+2)
	replaced := false
	for _, r := range existing {
		hStr, _ := r["hostname"].(string)
		if hStr == "" {
			continue // catch-all will be re-appended at the end
		}
		if strings.EqualFold(strings.TrimSpace(hStr), hostname) {
			out = append(out, map[string]any{"hostname": hostname, "service": service})
			replaced = true
		} else {
			out = append(out, r)
		}
	}
	if !replaced {
		out = append(out, map[string]any{"hostname": hostname, "service": service})
	}
	out = append(out, map[string]any{"service": "http_status:404"})

	_, err := cfDo(ctx, http.MethodPut, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, map[string]any{
		"config": map[string]any{"ingress": out},
	})
	return err
}

// RemoveHostnameFromCloudflare removes a deleted subdomain's Cloudflare DNS record and shared tunnel ingress rule.
func (h *HostingService) RemoveHostnameFromCloudflare(ctx context.Context, hostname string) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" || hostname == rootDomainName(hostname) {
		return // Never auto-delete root domain zone records from here
	}
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected || st.DemoMode {
		return
	}
	// 1. Delete Cloudflare DNS CNAME/A records for this subdomain
	if zID, zErr := h.findOrCreateZoneID(ctx, token, accID, hostname); zErr == nil {
		if exRaw, eErr := cfDo(ctx, http.MethodGet, "/zones/"+zID+"/dns_records?name="+hostname, token, nil); eErr == nil {
			var recs []struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			}
			if json.Unmarshal(exRaw, &recs) == nil {
				for _, r := range recs {
					if r.Type == "CNAME" || r.Type == "A" || r.Type == "AAAA" {
						_, _ = cfDo(ctx, http.MethodDelete, "/zones/"+zID+"/dns_records/"+r.ID, token, nil)
					}
				}
			}
		}
	}
	// 2. Remove hostname from any shared Cloudflare Tunnel ingress
	if accID == "" {
		return
	}
	root := rootDomainName(hostname)
	var cfTunnelID string
	_ = h.store.Reader.QueryRowContext(ctx, `
		SELECT cf_tunnel_id FROM tunnels
		WHERE provider = 'cloudflare' AND cf_tunnel_id != ''
		  AND (LOWER(public_hostname) = ? OR LOWER(public_hostname) LIKE ?)
		ORDER BY created_at ASC LIMIT 1
	`, root, "%."+root).Scan(&cfTunnelID)
	if cfTunnelID == "" {
		return
	}
	if cfgRaw, cErr := cfDo(ctx, http.MethodGet, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, nil); cErr == nil {
		var parsed struct {
			Config struct {
				Ingress []map[string]any `json:"ingress"`
			} `json:"config"`
		}
		if json.Unmarshal(cfgRaw, &parsed) == nil && len(parsed.Config.Ingress) > 0 {
			filtered := make([]map[string]any, 0, len(parsed.Config.Ingress))
			for _, r := range parsed.Config.Ingress {
				hStr, _ := r["hostname"].(string)
				if strings.EqualFold(strings.TrimSpace(hStr), hostname) {
					continue
				}
				filtered = append(filtered, r)
			}
			_, _ = cfDo(ctx, http.MethodPut, "/accounts/"+accID+"/cfd_tunnel/"+cfTunnelID+"/configurations", token, map[string]any{
				"config": map[string]any{"ingress": filtered},
			})
		}
	}
}

// SyncTunnelIngress updates remote Cloudflare Tunnel ingress rules whenever a managed tunnel is edited,
// while preserving any attached subdomain ingress rules on the same tunnel.
func (h *HostingService) SyncTunnelIngress(ctx context.Context, tunnelID, hostname, localTarget string) {
	var cfTunnelID string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT cf_tunnel_id FROM tunnels WHERE id = ?`, tunnelID).Scan(&cfTunnelID); err != nil || cfTunnelID == "" {
		return
	}
	token, accID, st, err := h.loadCloudflareToken(ctx)
	if err != nil || !st.Connected || st.DemoMode || accID == "" {
		return
	}
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	_ = h.upsertSharedTunnelIngress(ctx, token, accID, cfTunnelID, hostname, localTarget)
	if hostname == rootDomainName(hostname) {
		_ = h.upsertSharedTunnelIngress(ctx, token, accID, cfTunnelID, "www."+hostname, localTarget)
	}
}

// SetCloudflareLiveConnector toggles real cloudflared execution ON/OFF at runtime and restarts all running tunnels.
func (h *HostingService) SetCloudflareLiveConnector(ctx context.Context, enabled, autoInstall bool) (*CloudflareStatus, error) {
	if h.cfRunner == nil {
		return nil, errors.New("cloudflared manager not initialized")
	}
	if enabled && autoInstall {
		if _, ok := h.cfRunner.FindBinary(); !ok {
			if _, err := h.cfRunner.DownloadBinary(ctx); err != nil {
				return nil, err
			}
		}
	}
	v := 0
	if enabled {
		v = 1
	}
	_, _ = h.store.Writer.ExecContext(ctx, `
		UPDATE cloudflare_config SET live_connector = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
	`, v)

	h.cfRunner.StopAll()
	h.cfRunner.SetLiveOverride(enabled)
	h.restartRunningCloudflareTunnels(ctx)
	return h.GetCloudflareStatus(ctx)
}

// InstallCloudflaredBinary downloads the official cloudflared binary strictly into TulparOS's isolated bin dir.
func (h *HostingService) InstallCloudflaredBinary(ctx context.Context) (string, *CloudflareStatus, error) {
	if h.cfRunner == nil {
		return "", nil, errors.New("cloudflared manager not initialized")
	}
	path, err := h.cfRunner.DownloadBinary(ctx)
	if err != nil {
		return "", nil, err
	}
	h.restartRunningCloudflareTunnels(ctx)
	st, _ := h.GetCloudflareStatus(ctx)
	return path, st, nil
}

// RestoreCloudflareConnectors restores saved live_connector mode and starts running Cloudflare tunnels on boot.
func (h *HostingService) RestoreCloudflareConnectors(ctx context.Context) {
	if h.cfRunner == nil {
		return
	}
	_, _, st, err := h.loadCloudflareToken(ctx)
	if err == nil && st != nil && st.LiveConnector {
		h.cfRunner.SetLiveOverride(true)
	}
	h.restartRunningCloudflareTunnels(ctx)
}

// StopAllConnectors terminates all child cloudflared processes cleanly on shutdown.
func (h *HostingService) StopAllConnectors() {
	if h.cfRunner != nil {
		h.cfRunner.StopAll()
	}
}

// GetTunnelLogs returns recent captured cloudflared stdout/stderr log lines for a tunnel.
func (h *HostingService) GetTunnelLogs(tunnelID string) []string {
	if h.cfRunner == nil {
		return []string{}
	}
	return h.cfRunner.Logs(tunnelID)
}

func (h *HostingService) restartRunningCloudflareTunnels(ctx context.Context) {
	if h.cfRunner == nil {
		return
	}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, token_enc FROM tunnels WHERE provider = 'cloudflare' AND status = 'running' AND token_enc != ''
	`)
	if err != nil {
		return
	}
	type pair struct{ id, enc string }
	var list []pair
	for rows.Next() {
		var p pair
		if rows.Scan(&p.id, &p.enc) == nil {
			list = append(list, p)
		}
	}
	_ = rows.Close()

	for _, p := range list {
		plain := p.enc
		if h.vault != nil {
			if dec, dErr := h.vault.Decrypt(p.enc); dErr == nil {
				plain = dec
			}
		}
		connStatus := h.cfRunner.Start(p.id, plain)
		_, _ = h.store.Writer.ExecContext(ctx, `UPDATE tunnels SET connector_status = ? WHERE id = ?`, connStatus, p.id)
	}
}
