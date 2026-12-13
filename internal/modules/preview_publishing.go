package modules

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

// PreviewConfig stores global operator settings for domainless site publishing.
type PreviewConfig struct {
	Enabled              bool   `json:"enabled"`
	BaseDomain           string `json:"base_domain"`            // e.g. tulpardemo.com (Tier 1 wildcard preview)
	NamingMode           string `json:"naming_mode"`            // "subdomain" (<slug>.<base>) | "dashed" (<slug>-preview.<base>)
	AutoNoIndex          bool   `json:"auto_noindex"`           // emit X-Robots-Tag: noindex, nofollow on preview sites
	WildcardTunnelSynced bool   `json:"wildcard_tunnel_synced"` // true when *.<base_domain> is attached to Cloudflare Tunnel
	PublicIP             string `json:"public_ip"`              // optional public IPv4 for sslip.io fallback
	SSLIPEnabled         bool   `json:"sslip_enabled"`          // allow <slug>.<ip-dashed>.sslip.io when no base_domain set
	DefaultDemoTTLMin    int    `json:"default_demo_ttl_min"`   // default TTL for per-site trycloudflare.com quick tunnel
}

// SitePreviewTunnelState describes a per-domain temporary Cloudflare Quick Tunnel (*.trycloudflare.com).
type SitePreviewTunnelState struct {
	DomainID   string `json:"domain_id"`
	DomainName string `json:"domain_name"`
	Active     bool   `json:"active"`
	PublicURL  string `json:"public_url,omitempty"`
	TargetURL  string `json:"target_url,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	TTLMinutes int    `json:"ttl_minutes,omitempty"`
	Simulated  bool   `json:"simulated,omitempty"`
	LastError  string `json:"last_error,omitempty"`
}

type sitePreviewSession struct {
	state  SitePreviewTunnelState
	cancel context.CancelFunc
	timer  *time.Timer
}

var (
	sitePreviewMu       sync.Mutex
	sitePreviewSessions = map[string]*sitePreviewSession{}
	validBaseDomainRe   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	slugCleanRe         = regexp.MustCompile(`[^a-z0-9-]+`)
)

func defaultPreviewConfig() PreviewConfig {
	return PreviewConfig{
		Enabled:           true,
		NamingMode:        "subdomain",
		AutoNoIndex:       true,
		SSLIPEnabled:      true,
		DefaultDemoTTLMin: 30,
	}
}

// GetPreviewConfig loads global domainless preview publishing configuration.
func (h *HostingService) GetPreviewConfig(ctx context.Context) PreviewConfig {
	cfg := defaultPreviewConfig()
	var raw string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'preview.config'`).Scan(&raw); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.NamingMode != "dashed" {
		cfg.NamingMode = "subdomain"
	}
	if cfg.DefaultDemoTTLMin < 5 || cfg.DefaultDemoTTLMin > 120 {
		cfg.DefaultDemoTTLMin = 30
	}
	return cfg
}

// SavePreviewConfig validates and stores global domainless preview publishing configuration.
func (h *HostingService) SavePreviewConfig(ctx context.Context, in PreviewConfig) (PreviewConfig, error) {
	prev := h.GetPreviewConfig(ctx)
	cfg := in
	cfg.BaseDomain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(cfg.BaseDomain, "*.")))
	if cfg.BaseDomain != "" && !validBaseDomainRe.MatchString(cfg.BaseDomain) {
		return prev, fmt.Errorf("invalid preview base domain: %q", cfg.BaseDomain)
	}
	if cfg.BaseDomain != prev.BaseDomain {
		cfg.WildcardTunnelSynced = false
	}
	if cfg.NamingMode != "dashed" {
		cfg.NamingMode = "subdomain"
	}
	cfg.PublicIP = strings.TrimSpace(cfg.PublicIP)
	if cfg.PublicIP != "" {
		ip := net.ParseIP(cfg.PublicIP)
		if ip == nil || ip.To4() == nil {
			return prev, fmt.Errorf("public_ip must be a valid IPv4 address (got %q)", cfg.PublicIP)
		}
		cfg.PublicIP = ip.To4().String()
	}
	if cfg.DefaultDemoTTLMin < 5 {
		cfg.DefaultDemoTTLMin = 30
	}
	if cfg.DefaultDemoTTLMin > 120 {
		cfg.DefaultDemoTTLMin = 120
	}
	b, _ := json.Marshal(cfg)
	_, err := h.store.Writer.ExecContext(ctx, `
		INSERT INTO settings (key, value, encrypted) VALUES ('preview.config', ?, 0)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, string(b))
	if err != nil {
		return prev, err
	}
	return cfg, nil
}

// SanitizePreviewSlug normalizes a project name into a clean DNS label slug.
func SanitizePreviewSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	replacer := strings.NewReplacer(
		"ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u",
		" ", "-", "_", "-", ".", "-",
	)
	s = replacer.Replace(s)
	s = slugCleanRe.ReplaceAllString(s, "")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "-")
	if len(s) > 36 {
		s = strings.Trim(s[:36], "-")
	}
	if len(s) < 2 {
		s = "site-" + randHex(3)
	}
	return s
}

// GeneratePreviewHostname computes the best preview hostname for a domainless site based on PreviewConfig:
//   - Tier 1A (subdomain): <slug>.<base_domain>
//   - Tier 1B (dashed):    <slug>-preview.<base_domain> (single-level wildcard SSL compatible on Cloudflare Free)
//   - Tier 2  (sslip):     <slug>.<ip-dashed>.sslip.io (when public IPv4 is available and sslip_enabled)
//   - Local   (local):     <slug>.preview.local (works with SiteRouter + 1-click trycloudflare.com Quick Tunnel)
func (h *HostingService) GeneratePreviewHostname(ctx context.Context, cfg PreviewConfig, projectName, detectedIP string) (hostname, slug, mode string, err error) {
	baseSlug := SanitizePreviewSlug(projectName)

	build := func(candidateSlug string) (string, string) {
		if cfg.BaseDomain != "" {
			if cfg.NamingMode == "dashed" {
				return candidateSlug + "-preview." + cfg.BaseDomain, "wildcard_dashed"
			}
			return candidateSlug + "." + cfg.BaseDomain, "wildcard_subdomain"
		}
		if cfg.SSLIPEnabled {
			ipStr := strings.TrimSpace(cfg.PublicIP)
			if ipStr == "" {
				ipStr = strings.TrimSpace(detectedIP)
			}
			if parsed := net.ParseIP(ipStr); parsed != nil && parsed.To4() != nil && !isPrivateIP(parsed.To4().String()) {
				dashedIP := strings.ReplaceAll(parsed.To4().String(), ".", "-")
				return candidateSlug + "." + dashedIP + ".sslip.io", "sslip"
			}
		}
		return candidateSlug + ".preview.local", "local_quick_tunnel"
	}

	slug = baseSlug
	for attempt := 0; attempt < 5; attempt++ {
		hostname, mode = build(slug)
		var count int
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM domains WHERE LOWER(name) = ?`, strings.ToLower(hostname)).Scan(&count)
		if count == 0 {
			return hostname, slug, mode, nil
		}
		slug = baseSlug + "-" + randHex(2)
	}
	return "", "", "", errors.New("could not generate unique preview hostname")
}

// SyncWildcardPreviewCloudflare attaches *.<base_domain> to the panel's shared Cloudflare Tunnel -> SiteRouter.
func (h *HostingService) SyncWildcardPreviewCloudflare(ctx context.Context, actorUserID, localTarget string) (*PublishHostnameResult, PreviewConfig, error) {
	cfg := h.GetPreviewConfig(ctx)
	if cfg.BaseDomain == "" {
		return nil, cfg, errors.New("configure a default preview base_domain first")
	}
	wildcardHost := "*." + cfg.BaseDomain
	res, err := h.AttachHostnameToCloudflare(ctx, actorUserID, "", "", wildcardHost, localTarget, true)
	if err != nil {
		return nil, cfg, err
	}
	if res.DNSUpserted || res.IngressUpdated || res.Mode == "shared_tunnel" || res.Mode == "created_tunnel" {
		cfg.WildcardTunnelSynced = true
		cfg, _ = h.SavePreviewConfig(ctx, cfg)
	}
	return res, cfg, nil
}

// GetSitePreviewTunnel returns the active temporary Quick Tunnel state for domainID (if any).
func GetSitePreviewTunnel(domainID string) SitePreviewTunnelState {
	sitePreviewMu.Lock()
	defer sitePreviewMu.Unlock()
	if sess, ok := sitePreviewSessions[domainID]; ok && sess != nil {
		return sess.state
	}
	return SitePreviewTunnelState{DomainID: domainID, Active: false}
}

// ListSitePreviewTunnels returns all currently active per-domain Quick Tunnel sessions.
func ListSitePreviewTunnels() []SitePreviewTunnelState {
	sitePreviewMu.Lock()
	defer sitePreviewMu.Unlock()
	out := make([]SitePreviewTunnelState, 0, len(sitePreviewSessions))
	for _, sess := range sitePreviewSessions {
		if sess != nil && sess.state.Active {
			out = append(out, sess.state)
		}
	}
	return out
}

// CloseSitePreviewTunnel stops an active per-domain Quick Tunnel cleanly.
func CloseSitePreviewTunnel(domainID, reason string) {
	sitePreviewMu.Lock()
	sess := sitePreviewSessions[domainID]
	delete(sitePreviewSessions, domainID)
	sitePreviewMu.Unlock()

	if sess != nil {
		if sess.timer != nil {
			sess.timer.Stop()
		}
		if sess.cancel != nil {
			sess.cancel()
		}
	}
	_ = reason
}

// CloseAllSitePreviewTunnels terminates all active per-domain Quick Tunnels during server shutdown.
func CloseAllSitePreviewTunnels() {
	sitePreviewMu.Lock()
	sessions := make([]*sitePreviewSession, 0, len(sitePreviewSessions))
	for id, sess := range sitePreviewSessions {
		sessions = append(sessions, sess)
		delete(sitePreviewSessions, id)
	}
	sitePreviewMu.Unlock()

	for _, sess := range sessions {
		if sess.timer != nil {
			sess.timer.Stop()
		}
		if sess.cancel != nil {
			sess.cancel()
		}
	}
}

// OpenSitePreviewTunnel opens a zero-domain, zero-account temporary HTTPS demo link (*.trycloudflare.com)
// routing directly to TulparOS SiteRouter with --http-host-header <domain.Name> and automatic TTL shutdown.
func (h *HostingService) OpenSitePreviewTunnel(ctx context.Context, domain *core.Domain, siteRouterURL string, ttlMin int) (SitePreviewTunnelState, error) {
	if domain == nil || domain.ID == "" || domain.Name == "" {
		return SitePreviewTunnelState{}, errors.New("valid domain is required")
	}
	if ttlMin < 5 {
		ttlMin = 30
	}
	if ttlMin > 120 {
		ttlMin = 120
	}
	if strings.TrimSpace(siteRouterURL) == "" {
		siteRouterURL = "http://127.0.0.1:8088"
	}

	CloseSitePreviewTunnel(domain.ID, "replaced")

	now := time.Now().UTC()
	exp := now.Add(time.Duration(ttlMin) * time.Minute)

	binPath := ""
	if h.cfRunner != nil && !h.cfRunner.Info().GlobalSandbox {
		if p, ok := h.cfRunner.FindBinary(); ok {
			binPath = p
		} else if p, dlErr := h.cfRunner.DownloadBinary(ctx); dlErr == nil {
			binPath = p
		}
	}

	// Sandbox / no-binary honest simulation mode
	if binPath == "" {
		slug := SanitizePreviewSlug(strings.Split(domain.Name, ".")[0])
		simURL := fmt.Sprintf("https://%s-demo-%s.trycloudflare.com", slug, randHex(3))
		st := SitePreviewTunnelState{
			DomainID:   domain.ID,
			DomainName: domain.Name,
			Active:     true,
			PublicURL:  simURL,
			TargetURL:  siteRouterURL,
			StartedAt:  now.Format(time.RFC3339),
			ExpiresAt:  exp.Format(time.RFC3339),
			TTLMinutes: ttlMin,
			Simulated:  true,
		}
		timer := time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
			CloseSitePreviewTunnel(domain.ID, "TTL expired")
		})
		sitePreviewMu.Lock()
		sitePreviewSessions[domain.ID] = &sitePreviewSession{state: st, timer: timer}
		sitePreviewMu.Unlock()
		return st, nil
	}

	// Spawn real cloudflared quick tunnel with --http-host-header so SiteRouter matches this exact domain!
	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, binPath,
		"tunnel",
		"--url", siteRouterURL,
		"--http-host-header", domain.Name,
		"--no-autoupdate",
	)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return SitePreviewTunnelState{}, fmt.Errorf("cloudflared stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return SitePreviewTunnelState{}, fmt.Errorf("start site preview quick tunnel: %w", err)
	}

	urlCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			if m := quickTunnelURLRe.FindString(line); m != "" {
				select {
				case urlCh <- m:
				default:
				}
			}
		}
	}()

	var publicURL string
	select {
	case publicURL = <-urlCh:
	case <-time.After(20 * time.Second):
		cancel()
		_ = cmd.Wait()
		return SitePreviewTunnelState{}, errors.New("timed out waiting for trycloudflare.com preview URL")
	case <-ctx.Done():
		cancel()
		_ = cmd.Wait()
		return SitePreviewTunnelState{}, ctx.Err()
	}

	st := SitePreviewTunnelState{
		DomainID:   domain.ID,
		DomainName: domain.Name,
		Active:     true,
		PublicURL:  publicURL,
		TargetURL:  siteRouterURL,
		StartedAt:  now.Format(time.RFC3339),
		ExpiresAt:  exp.Format(time.RFC3339),
		TTLMinutes: ttlMin,
		Simulated:  false,
	}
	timer := time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
		CloseSitePreviewTunnel(domain.ID, "TTL expired")
	})

	sess := &sitePreviewSession{state: st, cancel: cancel, timer: timer}
	sitePreviewMu.Lock()
	sitePreviewSessions[domain.ID] = sess
	sitePreviewMu.Unlock()

	go func(domID string, expected *sitePreviewSession) {
		_ = cmd.Wait()
		sitePreviewMu.Lock()
		if sitePreviewSessions[domID] == expected {
			delete(sitePreviewSessions, domID)
		}
		sitePreviewMu.Unlock()
	}(domain.ID, sess)

	return st, nil
}
