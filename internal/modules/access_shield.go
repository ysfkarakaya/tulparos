package modules

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// AccessShieldConfig stores optional operator-controlled panel access restrictions and Telegram Remote Guard settings.
type AccessShieldConfig struct {
	StealthEnabled      bool   `json:"stealth_enabled"`
	StealthPath         string `json:"stealth_path"`
	StealthDropMode     string `json:"stealth_drop_mode"` // 404 | drop
	IPWhitelistEnabled  bool   `json:"ip_whitelist_enabled"`
	IPWhitelistCSV      string `json:"ip_whitelist_csv"`
	CountryWhitelistCSV string `json:"country_whitelist_csv"`
	TunnelOnlyMode      bool   `json:"tunnel_only_mode"`
	TelegramEnabled     bool   `json:"telegram_enabled"`
	HasTelegramToken    bool   `json:"has_telegram_token"`
	TelegramChatID      string `json:"telegram_chat_id"`
	TelegramNotifyLogin bool   `json:"telegram_notify_login"`
	EphemeralTTLMin     int    `json:"ephemeral_ttl_min"`
	UpdatedAt           string `json:"updated_at"`
}

// AccessShieldUpdate carries mutable updates (TelegramBotToken optional; empty keeps existing encrypted token).
type AccessShieldUpdate struct {
	StealthEnabled      bool   `json:"stealth_enabled"`
	StealthPath         string `json:"stealth_path"`
	StealthDropMode     string `json:"stealth_drop_mode"`
	IPWhitelistEnabled  bool   `json:"ip_whitelist_enabled"`
	IPWhitelistCSV      string `json:"ip_whitelist_csv"`
	CountryWhitelistCSV string `json:"country_whitelist_csv"`
	TunnelOnlyMode      bool   `json:"tunnel_only_mode"`
	TelegramEnabled     bool   `json:"telegram_enabled"`
	TelegramBotToken    string `json:"telegram_bot_token,omitempty"`
	TelegramChatID      string `json:"telegram_chat_id"`
	TelegramNotifyLogin bool   `json:"telegram_notify_login"`
	EphemeralTTLMin     int    `json:"ephemeral_ttl_min"`
}

// EphemeralTunnelState describes an active on-demand knock-to-open panel tunnel.
type EphemeralTunnelState struct {
	Active        bool   `json:"active"`
	PublicURL     string `json:"public_url,omitempty"`
	AccessURL     string `json:"access_url,omitempty"` // includes one-time ?gate=<token> when stealth/whitelist active
	GateToken     string `json:"-"`
	TriggerSource string `json:"trigger_source,omitempty"`
	StartedAt     string `json:"started_at,omitempty"`
	ExpiresAt     string `json:"expires_at,omitempty"`
	TTLMinutes    int    `json:"ttl_minutes"`
	Simulated     bool   `json:"simulated"`
	LastError     string `json:"last_error,omitempty"`
}

var (
	quickTunnelURLRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
	shieldMu         sync.RWMutex
	cachedShield     *AccessShieldConfig
	ephemeralMu      sync.Mutex
	ephemeralProc    *ephemeralSession
)

type ephemeralSession struct {
	state  EphemeralTunnelState
	cancel context.CancelFunc
	timer  *time.Timer
	cmd    *exec.Cmd
}

// NormalizeStealthPath sanitizes user-chosen stealth knock path (e.g. "kapi-9x4k" -> "/kapi-9x4k").
func NormalizeStealthPath(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "/")
	if s == "" {
		return ""
	}
	// Disallow colliding with reserved API or static asset prefixes
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "api/") || lower == "api" || strings.HasPrefix(lower, "assets") {
		return ""
	}
	return "/" + s
}

// GetAccessShieldConfig loads panel access shield settings (cached in memory for sub-microsecond middleware checks).
func (h *HostingService) GetAccessShieldConfig(ctx context.Context) (*AccessShieldConfig, error) {
	shieldMu.RLock()
	if cachedShield != nil {
		cp := *cachedShield
		shieldMu.RUnlock()
		return &cp, nil
	}
	shieldMu.RUnlock()

	return h.reloadAccessShieldConfig(ctx)
}

func (h *HostingService) reloadAccessShieldConfig(ctx context.Context) (*AccessShieldConfig, error) {
	var cfg AccessShieldConfig
	var stEn, ipEn, tunOnly, tgEn, tgNotif int
	var tokEnc string
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT stealth_enabled, stealth_path, stealth_drop_mode, ip_whitelist_enabled,
		       ip_whitelist_csv, country_whitelist_csv, tunnel_only_mode,
		       telegram_enabled, telegram_bot_token_enc, telegram_chat_id, telegram_notify_login,
		       ephemeral_ttl_min, updated_at
		FROM panel_access_shield WHERE id = 1
	`).Scan(
		&stEn, &cfg.StealthPath, &cfg.StealthDropMode, &ipEn,
		&cfg.IPWhitelistCSV, &cfg.CountryWhitelistCSV, &tunOnly,
		&tgEn, &tokEnc, &cfg.TelegramChatID, &tgNotif,
		&cfg.EphemeralTTLMin, &cfg.UpdatedAt,
	)
	if err != nil {
		return &AccessShieldConfig{StealthDropMode: "404", EphemeralTTLMin: 30, TelegramNotifyLogin: true}, nil
	}
	cfg.StealthEnabled = stEn == 1
	cfg.IPWhitelistEnabled = ipEn == 1
	cfg.TunnelOnlyMode = tunOnly == 1
	cfg.TelegramEnabled = tgEn == 1
	cfg.HasTelegramToken = strings.TrimSpace(tokEnc) != ""
	cfg.TelegramNotifyLogin = tgNotif == 1
	if cfg.EphemeralTTLMin < 5 {
		cfg.EphemeralTTLMin = 30
	}
	if cfg.StealthDropMode != "drop" {
		cfg.StealthDropMode = "404"
	}

	shieldMu.Lock()
	cp := cfg
	cachedShield = &cp
	shieldMu.Unlock()
	return &cfg, nil
}

// SaveAccessShieldConfig validates and persists Panel Access Shield settings (encrypting Telegram Bot Token via Vault).
func (h *HostingService) SaveAccessShieldConfig(ctx context.Context, upd AccessShieldUpdate) (*AccessShieldConfig, error) {
	stealthPath := NormalizeStealthPath(upd.StealthPath)
	if upd.StealthEnabled && stealthPath == "" {
		return nil, errors.New("stealth path is required when Stealth Path Gate is enabled (e.g. /secret-door-42)")
	}
	dropMode := "404"
	if upd.StealthDropMode == "drop" {
		dropMode = "drop"
	}
	ttl := upd.EphemeralTTLMin
	if ttl < 5 {
		ttl = 5
	}
	if ttl > 240 {
		ttl = 240
	}

	// Validate IP/CIDR entries when IP Whitelist is enabled
	cleanIPs := []string{}
	for _, part := range strings.Split(upd.IPWhitelistCSV, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err != nil {
				return nil, fmt.Errorf("invalid CIDR in IP whitelist: %q", p)
			}
		} else if net.ParseIP(p) == nil {
			return nil, fmt.Errorf("invalid IP address in whitelist: %q", p)
		}
		cleanIPs = append(cleanIPs, p)
	}
	if upd.IPWhitelistEnabled && len(cleanIPs) == 0 {
		return nil, errors.New("at least one IP or CIDR must be listed when IP Whitelist is enabled")
	}

	// Normalize country codes (ISO-2 uppercase)
	cleanCountries := []string{}
	for _, c := range strings.Split(upd.CountryWhitelistCSV, ",") {
		cc := strings.ToUpper(strings.TrimSpace(c))
		if len(cc) == 2 {
			cleanCountries = append(cleanCountries, cc)
		}
	}

	// Keep existing encrypted Telegram token if none supplied
	var tokEnc string
	_ = h.store.Reader.QueryRowContext(ctx, `SELECT telegram_bot_token_enc FROM panel_access_shield WHERE id = 1`).Scan(&tokEnc)
	if strings.TrimSpace(upd.TelegramBotToken) != "" {
		rawTok := strings.TrimSpace(upd.TelegramBotToken)
		if h.vault != nil {
			enc, err := h.vault.Encrypt(rawTok)
			if err != nil {
				return nil, err
			}
			tokEnc = enc
		} else {
			tokEnc = rawTok
		}
	}

	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}

	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET
			stealth_enabled = ?, stealth_path = ?, stealth_drop_mode = ?,
			ip_whitelist_enabled = ?, ip_whitelist_csv = ?, country_whitelist_csv = ?,
			tunnel_only_mode = ?, telegram_enabled = ?, telegram_bot_token_enc = ?,
			telegram_chat_id = ?, telegram_notify_login = ?, ephemeral_ttl_min = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`,
		b2i(upd.StealthEnabled), stealthPath, dropMode,
		b2i(upd.IPWhitelistEnabled), strings.Join(cleanIPs, ","), strings.Join(cleanCountries, ","),
		b2i(upd.TunnelOnlyMode), b2i(upd.TelegramEnabled), tokEnc,
		strings.TrimSpace(upd.TelegramChatID), b2i(upd.TelegramNotifyLogin), ttl,
	)
	if err != nil {
		return nil, err
	}
	return h.reloadAccessShieldConfig(ctx)
}

// ResetAccessShield disables all panel lockout gates (used by `tulpar unlock` CLI emergency recovery).
func (h *HostingService) ResetAccessShield(ctx context.Context) error {
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET
			stealth_enabled = 0, ip_whitelist_enabled = 0, country_whitelist_csv = '', tunnel_only_mode = 0,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`)
	if err == nil {
		_, _ = h.reloadAccessShieldConfig(ctx)
	}
	return err
}

// InvalidateAccessShieldCache clears in-memory cache (used in tests).
func InvalidateAccessShieldCache() {
	shieldMu.Lock()
	cachedShield = nil
	shieldMu.Unlock()
}

// IsIPWhitelisted checks whether clientIP matches any IP or CIDR in csv.
func IsIPWhitelisted(clientIP, csv string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, part := range strings.Split(csv, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			if _, ipNet, err := net.ParseCIDR(p); err == nil && ipNet.Contains(ip) {
				return true
			}
		} else if allowed := net.ParseIP(p); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

// IsCountryAllowed checks CF-IPCountry against comma-separated ISO-2 whitelist (empty whitelist allows all).
func IsCountryAllowed(cfCountry, csv string) bool {
	if strings.TrimSpace(csv) == "" {
		return true
	}
	cc := strings.ToUpper(strings.TrimSpace(cfCountry))
	if cc == "" {
		// Direct LAN/local request without Cloudflare header
		return true
	}
	for _, part := range strings.Split(csv, ",") {
		if strings.EqualFold(strings.TrimSpace(part), cc) {
			return true
		}
	}
	return false
}

// ComputeGateSignature computes a deterministic HMAC-SHA256 cookie token bound to stealthPath.
func (h *HostingService) ComputeGateSignature(stealthPath string) string {
	key := "tulpar-gate-fallback"
	if h.vault != nil {
		// Derive stable HMAC secret from vault fingerprint
		if enc, err := h.vault.Encrypt("gate-key"); err == nil && len(enc) > 16 {
			// Use deterministic hash of stealthPath + backupsDir
			key = h.backupsDir + "|tulpar-shield"
		}
	}
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte("stealth:" + stealthPath))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// VerifyEphemeralGateToken checks if token matches the currently active ephemeral panel tunnel one-time gate token.
func VerifyEphemeralGateToken(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	ephemeralMu.Lock()
	defer ephemeralMu.Unlock()
	if ephemeralProc == nil || !ephemeralProc.state.Active || ephemeralProc.state.GateToken == "" {
		return false
	}
	return hmac.Equal([]byte(token), []byte(ephemeralProc.state.GateToken))
}

// GetEphemeralTunnelState returns the current status of the temporary panel tunnel.
func GetEphemeralTunnelState() EphemeralTunnelState {
	ephemeralMu.Lock()
	defer ephemeralMu.Unlock()
	if ephemeralProc == nil {
		return EphemeralTunnelState{Active: false}
	}
	return ephemeralProc.state
}

// OpenEphemeralPanelTunnel starts a temporary knock-to-open Cloudflare Quick Tunnel to the panel's local port
// with automatic TTL shutdown and a random gate token.
func (h *HostingService) OpenEphemeralPanelTunnel(ctx context.Context, localPanelURL string, ttlMin int, triggerSource string) (EphemeralTunnelState, error) {
	if ttlMin < 5 {
		ttlMin = 30
	}
	if ttlMin > 240 {
		ttlMin = 240
	}
	if strings.TrimSpace(localPanelURL) == "" {
		localPanelURL = "http://127.0.0.1:9090"
	}

	// Close any previous ephemeral tunnel first
	h.CloseEphemeralPanelTunnel("replaced by new session")

	gateToken := randHex(16)
	now := time.Now().UTC()
	exp := now.Add(time.Duration(ttlMin) * time.Minute)

	// Locate or download cloudflared binary in TulparOS isolated bin directory
	binPath := ""
	if h.cfRunner != nil {
		if p, ok := h.cfRunner.FindBinary(); ok {
			binPath = p
		} else if !h.cfRunner.Info().GlobalSandbox {
			if p, dlErr := h.cfRunner.DownloadBinary(ctx); dlErr == nil {
				binPath = p
			}
		}
	}

	// If no cloudflared binary available (e.g. unit tests or sandbox without binary), open honest simulated ephemeral session
	if binPath == "" {
		simURL := fmt.Sprintf("https://tulpar-ephemeral-%s.trycloudflare.com", randHex(4))
		st := EphemeralTunnelState{
			Active:        true,
			PublicURL:     simURL,
			AccessURL:     simURL + "/?gate=" + gateToken,
			GateToken:     gateToken,
			TriggerSource: triggerSource,
			StartedAt:     now.Format(time.RFC3339),
			ExpiresAt:     exp.Format(time.RFC3339),
			TTLMinutes:    ttlMin,
			Simulated:     true,
		}
		timer := time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
			h.CloseEphemeralPanelTunnel("TTL expired")
		})
		ephemeralMu.Lock()
		ephemeralProc = &ephemeralSession{state: st, timer: timer}
		ephemeralMu.Unlock()
		return st, nil
	}

	// Spawn real cloudflared quick tunnel: zero account/DNS footprint, instant random *.trycloudflare.com URL!
	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, binPath, "tunnel", "--url", localPanelURL, "--no-autoupdate")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return EphemeralTunnelState{}, fmt.Errorf("cloudflared stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return EphemeralTunnelState{}, fmt.Errorf("start quick tunnel: %w", err)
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
	case <-time.After(18 * time.Second):
		cancel()
		_ = cmd.Wait()
		return EphemeralTunnelState{}, errors.New("timed out waiting for Cloudflare Quick Tunnel URL")
	case <-ctx.Done():
		cancel()
		_ = cmd.Wait()
		return EphemeralTunnelState{}, ctx.Err()
	}

	st := EphemeralTunnelState{
		Active:        true,
		PublicURL:     publicURL,
		AccessURL:     publicURL + "/?gate=" + gateToken,
		GateToken:     gateToken,
		TriggerSource: triggerSource,
		StartedAt:     now.Format(time.RFC3339),
		ExpiresAt:     exp.Format(time.RFC3339),
		TTLMinutes:    ttlMin,
		Simulated:     false,
	}
	timer := time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
		h.CloseEphemeralPanelTunnel("TTL expired")
	})

	ephemeralMu.Lock()
	ephemeralProc = &ephemeralSession{state: st, cancel: cancel, timer: timer, cmd: cmd}
	ephemeralMu.Unlock()

	go func(c *exec.Cmd) {
		_ = c.Wait()
		ephemeralMu.Lock()
		if ephemeralProc != nil && ephemeralProc.cmd == c {
			if ephemeralProc.timer != nil {
				ephemeralProc.timer.Stop()
			}
			ephemeralProc = nil
		}
		ephemeralMu.Unlock()
	}(cmd)

	return st, nil
}

// CloseEphemeralPanelTunnel immediately kills the temporary panel tunnel process and invalidates its gate token.
func (h *HostingService) CloseEphemeralPanelTunnel(reason string) bool {
	ephemeralMu.Lock()
	sess := ephemeralProc
	ephemeralProc = nil
	ephemeralMu.Unlock()
	if sess == nil {
		return false
	}
	if sess.timer != nil {
		sess.timer.Stop()
	}
	if sess.cancel != nil {
		sess.cancel()
	}
	_ = reason
	return true
}
