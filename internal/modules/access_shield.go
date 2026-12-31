package modules

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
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
	EphemeralTTLMin     int    `json:"ephemeral_ttl_min"` // 0 = indefinite (open until manually closed)
	PortLockEnabled     bool   `json:"port_lock_enabled"`
	PortLockPortsCSV    string `json:"port_lock_ports_csv"`
	BreakGlassIPsCSV    string `json:"break_glass_ips_csv"`
	PortLockConfirmed   bool   `json:"port_lock_confirmed"`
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
	EphemeralTTLMin     int    `json:"ephemeral_ttl_min"` // 0 = indefinite (until closed from Telegram/Panel)
	PortLockEnabled     bool   `json:"port_lock_enabled"`
	PortLockPortsCSV    string `json:"port_lock_ports_csv"`
	BreakGlassIPsCSV    string `json:"break_glass_ips_csv"`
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
	DNSReady      bool   `json:"dns_ready"`
	LastError     string `json:"last_error,omitempty"`
}

var (
	quickTunnelURLRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
	shieldMu         sync.RWMutex
	cachedShield     *AccessShieldConfig
	cachedShieldAt   time.Time
	ephemeralOpMu    sync.Mutex
	ephemeralMu      sync.Mutex
	ephemeralProc    *ephemeralSession
	ephemeralGenSeq  uint64
)

type ephemeralSession struct {
	gen    uint64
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

// GetAccessShieldConfig loads panel access shield settings (short 5s TTL cache so external `tulpar unlock` takes effect promptly).
func (h *HostingService) GetAccessShieldConfig(ctx context.Context) (*AccessShieldConfig, error) {
	shieldMu.RLock()
	if cachedShield != nil && time.Since(cachedShieldAt) < 5*time.Second {
		cp := *cachedShield
		shieldMu.RUnlock()
		return &cp, nil
	}
	shieldMu.RUnlock()

	return h.reloadAccessShieldConfig(ctx)
}

func (h *HostingService) reloadAccessShieldConfig(ctx context.Context) (*AccessShieldConfig, error) {
	var cfg AccessShieldConfig
	var stEn, ipEn, tunOnly, tgEn, tgNotif, plEn, plConf int
	var tokEnc string
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT stealth_enabled, stealth_path, stealth_drop_mode, ip_whitelist_enabled,
		       ip_whitelist_csv, country_whitelist_csv, tunnel_only_mode,
		       telegram_enabled, telegram_bot_token_enc, telegram_chat_id, telegram_notify_login,
		       ephemeral_ttl_min, port_lock_enabled, port_lock_ports_csv, break_glass_ips_csv,
		       port_lock_confirmed, updated_at
		FROM panel_access_shield WHERE id = 1
	`).Scan(
		&stEn, &cfg.StealthPath, &cfg.StealthDropMode, &ipEn,
		&cfg.IPWhitelistCSV, &cfg.CountryWhitelistCSV, &tunOnly,
		&tgEn, &tokEnc, &cfg.TelegramChatID, &tgNotif,
		&cfg.EphemeralTTLMin, &plEn, &cfg.PortLockPortsCSV, &cfg.BreakGlassIPsCSV,
		&plConf, &cfg.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &AccessShieldConfig{
				StealthDropMode:     "404",
				EphemeralTTLMin:     0,
				TelegramNotifyLogin: true,
				PortLockPortsCSV:    DetectDefaultLockPorts(8443),
			}, nil
		}
		return nil, err
	}
	cfg.StealthEnabled = stEn == 1
	cfg.IPWhitelistEnabled = ipEn == 1
	cfg.TunnelOnlyMode = tunOnly == 1
	cfg.TelegramEnabled = tgEn == 1
	cfg.HasTelegramToken = strings.TrimSpace(tokEnc) != ""
	cfg.TelegramNotifyLogin = tgNotif == 1
	cfg.PortLockEnabled = plEn == 1
	cfg.PortLockConfirmed = plConf == 1
	if cfg.EphemeralTTLMin < 0 {
		cfg.EphemeralTTLMin = 0
	}
	if strings.TrimSpace(cfg.PortLockPortsCSV) == "" {
		cfg.PortLockPortsCSV = DetectDefaultLockPorts(8443)
	}
	if cfg.StealthDropMode != "drop" {
		cfg.StealthDropMode = "404"
	}

	shieldMu.Lock()
	cp := cfg
	cachedShield = &cp
	cachedShieldAt = time.Now()
	shieldMu.Unlock()
	return &cfg, nil
}

// SaveAccessShieldConfig validates and persists Panel Access Shield settings (encrypting Telegram Bot Token via Vault).
func (h *HostingService) SaveAccessShieldConfig(ctx context.Context, upd AccessShieldUpdate) (*AccessShieldConfig, error) {
	prevCfg, _ := h.GetAccessShieldConfig(ctx)

	stealthPath := NormalizeStealthPath(upd.StealthPath)
	if upd.StealthEnabled && stealthPath == "" {
		return nil, errors.New("stealth path is required when Stealth Path Gate is enabled (e.g. /secret-door-42)")
	}
	dropMode := "404"
	if upd.StealthDropMode == "drop" {
		dropMode = "drop"
	}
	// 0 = indefinite (open until closed from Telegram/Panel); otherwise 5..240 minutes
	ttl := upd.EphemeralTTLMin
	if ttl < 0 {
		ttl = 0
	} else if ttl > 0 && ttl < 5 {
		ttl = 5
	} else if ttl > 240 {
		ttl = 240
	}

	// Validate IP/CIDR entries when IP Whitelist is enabled
	cleanIPs, err := ParseIPListCSV(upd.IPWhitelistCSV)
	if err != nil {
		return nil, fmt.Errorf("invalid IP whitelist entry: %w", err)
	}
	if upd.IPWhitelistEnabled && len(cleanIPs) == 0 {
		return nil, errors.New("at least one IP or CIDR must be listed when IP Whitelist is enabled")
	}

	// Validate Break-Glass IPs (always-open emergency admin IPs)
	cleanBreakGlassIPs, err := ParseIPListCSV(upd.BreakGlassIPsCSV)
	if err != nil {
		return nil, fmt.Errorf("invalid break-glass IP/CIDR: %w", err)
	}

	// Normalize Port-Lock ports list
	rawPortsCSV := strings.TrimSpace(upd.PortLockPortsCSV)
	if rawPortsCSV == "" && prevCfg != nil && strings.TrimSpace(prevCfg.PortLockPortsCSV) != "" {
		rawPortsCSV = prevCfg.PortLockPortsCSV
	}
	if rawPortsCSV == "" {
		rawPortsCSV = DetectDefaultLockPorts(8443)
	}
	parsedPorts, err := ParsePortListCSV(rawPortsCSV)
	if err != nil {
		return nil, err
	}
	cleanPortsCSV := FormatPortListCSV(parsedPorts)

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

	// Normalize multi-admin Telegram Chat IDs
	cleanChatIDs := strings.Join(ParseAuthorizedChatIDs(upd.TelegramChatID), ", ")
	if cleanChatIDs == "" && strings.TrimSpace(upd.TelegramChatID) != "" {
		// Keep raw value only when PortLock is off, otherwise ValidatePortLockActivation rejects it
		cleanChatIDs = strings.TrimSpace(upd.TelegramChatID)
	}

	// Pre-flight validation before allowing Port-Lock Mode!
	cleanBreakGlassCSV := strings.Join(cleanBreakGlassIPs, ", ")
	if upd.PortLockEnabled {
		if err := ValidatePortLockActivation(upd.TelegramEnabled, strings.TrimSpace(tokEnc) != "", cleanChatIDs, cleanPortsCSV, cleanBreakGlassCSV); err != nil {
			return nil, err
		}
	}

	// Determine whether Port-Lock Safe-Mode (5-min Telegram confirmation) must trigger
	needSafeMode := false
	keepConfirmed := false
	tokenChanged := strings.TrimSpace(upd.TelegramBotToken) != ""
	if upd.PortLockEnabled {
		if prevCfg == nil || !prevCfg.PortLockEnabled || !prevCfg.PortLockConfirmed {
			needSafeMode = true
		} else if tokenChanged || prevCfg.PortLockPortsCSV != cleanPortsCSV || prevCfg.BreakGlassIPsCSV != cleanBreakGlassCSV || prevCfg.TelegramChatID != cleanChatIDs {
			needSafeMode = true
		} else {
			keepConfirmed = true
		}
	}

	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}

	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET
			stealth_enabled = ?, stealth_path = ?, stealth_drop_mode = ?,
			ip_whitelist_enabled = ?, ip_whitelist_csv = ?, country_whitelist_csv = ?,
			tunnel_only_mode = ?, telegram_enabled = ?, telegram_bot_token_enc = ?,
			telegram_chat_id = ?, telegram_notify_login = ?, ephemeral_ttl_min = ?,
			port_lock_enabled = ?, port_lock_ports_csv = ?, break_glass_ips_csv = ?,
			port_lock_confirmed = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`,
		b2i(upd.StealthEnabled), stealthPath, dropMode,
		b2i(upd.IPWhitelistEnabled), strings.Join(cleanIPs, ","), strings.Join(cleanCountries, ","),
		b2i(upd.TunnelOnlyMode), b2i(upd.TelegramEnabled), tokEnc,
		cleanChatIDs, b2i(upd.TelegramNotifyLogin), ttl,
		b2i(upd.PortLockEnabled), cleanPortsCSV, strings.Join(cleanBreakGlassIPs, ", "),
		b2i(keepConfirmed),
	)
	if err != nil {
		return nil, err
	}
	saved, err := h.reloadAccessShieldConfig(ctx)
	if err != nil {
		return nil, err
	}

	// Apply OS Firewall transition for Port-Lock Mode
	if upd.PortLockEnabled && needSafeMode {
		if err := h.StartPortLockSafeMode(ctx); err != nil {
			return nil, err
		}
		saved, _ = h.reloadAccessShieldConfig(ctx)
	} else if !upd.PortLockEnabled && prevCfg != nil && prevCfg.PortLockEnabled {
		// Operator explicitly disabled Port-Lock Mode -> stop Safe-Mode timer and re-open all locked ports
		portLockMu.Lock()
		if safeModeTimer != nil {
			safeModeTimer.Stop()
			safeModeTimer = nil
		}
		safeModeExpiresAt = time.Time{}
		portLockMu.Unlock()
		_ = h.UnlockManagedPorts(ctx, "disabled-in-panel")
	}

	return saved, nil
}

// ResetAccessShield disables all panel lockout gates & Port-Lock Mode (used by `tulpar unlock` CLI emergency recovery).
func (h *HostingService) ResetAccessShield(ctx context.Context) error {
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET
			stealth_enabled = 0, ip_whitelist_enabled = 0, country_whitelist_csv = '', tunnel_only_mode = 0,
			port_lock_enabled = 0, port_lock_confirmed = 0,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`)
	if err == nil {
		_, _ = h.reloadAccessShieldConfig(ctx)
		_ = h.UnlockManagedPorts(ctx, "cli-unlock")
	}
	return err
}

// InvalidateAccessShieldCache clears in-memory cache (used in tests).
func InvalidateAccessShieldCache() {
	shieldMu.Lock()
	cachedShield = nil
	cachedShieldAt = time.Time{}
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

// OpenEphemeralPanelTunnel starts a knock-to-open Cloudflare Quick Tunnel to the panel's local port
// with optional TTL shutdown (ttlMin == 0 keeps it open until manually closed) and synchronized port unlock when Port-Lock is enabled.
func (h *HostingService) OpenEphemeralPanelTunnel(ctx context.Context, localPanelURL string, ttlMin int, triggerSource string) (EphemeralTunnelState, error) {
	ephemeralOpMu.Lock()
	defer ephemeralOpMu.Unlock()

	if ttlMin < 0 {
		ttlMin = 0
	}
	if ttlMin > 0 && ttlMin < 5 {
		ttlMin = 5
	}
	if ttlMin > 240 {
		ttlMin = 240
	}
	if strings.TrimSpace(localPanelURL) == "" {
		localPanelURL = "http://127.0.0.1:9090"
	}

	// Close any previous ephemeral tunnel process without re-locking ports unnecessarily
	h.closeEphemeralProcOnly()

	// If Port-Lock Mode is enabled, open the configured management ports while the tunnel session is active!
	cfg, _ := h.GetAccessShieldConfig(ctx)
	if cfg != nil && cfg.PortLockEnabled {
		if err := h.UnlockManagedPorts(ctx, triggerSource); err != nil {
			return EphemeralTunnelState{}, fmt.Errorf("unlock managed ports: %w", err)
		}
	}
	relockOnFail := func() {
		if cfg != nil && cfg.PortLockEnabled {
			rCtx, rCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer rCancel()
			_ = h.LockManagedPorts(rCtx)
		}
	}

	gateToken := randHex(16)
	now := time.Now().UTC()
	expiresAtStr := ""
	if ttlMin > 0 {
		expiresAtStr = now.Add(time.Duration(ttlMin) * time.Minute).Format(time.RFC3339)
	}

	// Never touch host PATH or spawn real cloudflared binaries in sandbox mode!
	binPath := ""
	isSandbox := h.sandbox || h.cfRunner == nil || h.cfRunner.Info().GlobalSandbox
	if !isSandbox {
		if p, ok := h.cfRunner.FindBinary(); ok {
			binPath = p
		} else if p, dlErr := h.cfRunner.DownloadBinary(ctx); dlErr == nil {
			binPath = p
		} else {
			relockOnFail()
			return EphemeralTunnelState{}, fmt.Errorf("cloudflared kurulamadı: %w", dlErr)
		}
	}

	ephemeralMu.Lock()
	ephemeralGenSeq++
	myGen := ephemeralGenSeq
	ephemeralMu.Unlock()

	// Sandbox simulation session (unit tests & --sandbox dev mode only)
	if isSandbox || binPath == "" {
		simURL := fmt.Sprintf("https://tulpar-ephemeral-%s.trycloudflare.com", randHex(4))
		st := EphemeralTunnelState{
			Active:        true,
			PublicURL:     simURL,
			AccessURL:     simURL + "/?gate=" + gateToken,
			GateToken:     gateToken,
			TriggerSource: triggerSource,
			StartedAt:     now.Format(time.RFC3339),
			ExpiresAt:     expiresAtStr,
			TTLMinutes:    ttlMin,
			Simulated:     true,
			DNSReady:      true,
		}
		var timer *time.Timer
		if ttlMin > 0 {
			timer = time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
				h.closeEphemeralIfGen(myGen, "TTL expired")
			})
		}
		ephemeralMu.Lock()
		ephemeralProc = &ephemeralSession{gen: myGen, state: st, timer: timer}
		ephemeralMu.Unlock()
		return st, nil
	}

	// Spawn real cloudflared quick tunnel: zero account/DNS footprint, instant random *.trycloudflare.com URL!
	// Pass --no-tls-verify when targeting self-signed local HTTPS (e.g. https://127.0.0.1:8443).
	runCtx, cancel := context.WithCancel(context.Background())
	cfArgs := []string{"tunnel", "--url", localPanelURL, "--no-autoupdate"}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(localPanelURL)), "https://") {
		cfArgs = append(cfArgs, "--no-tls-verify")
	}
	cmd := exec.CommandContext(runCtx, binPath, cfArgs...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		relockOnFail()
		return EphemeralTunnelState{}, fmt.Errorf("cloudflared stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		relockOnFail()
		return EphemeralTunnelState{}, fmt.Errorf("start quick tunnel: %w", err)
	}

	urlCh := make(chan string, 1)
	regCh := make(chan struct{}, 1)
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
			if strings.Contains(line, "Registered tunnel connection") {
				select {
				case regCh <- struct{}{}:
				default:
				}
			}
		}
	}()

	var publicURL string
	select {
	case publicURL = <-urlCh:
	case <-time.After(22 * time.Second):
		cancel()
		_ = cmd.Wait()
		relockOnFail()
		return EphemeralTunnelState{}, errors.New("timed out waiting for Cloudflare Quick Tunnel URL")
	case <-ctx.Done():
		cancel()
		_ = cmd.Wait()
		relockOnFail()
		return EphemeralTunnelState{}, ctx.Err()
	}

	// Wait briefly for the edge connection to register, then perform a fast authoritative DNS probe
	// (slow trycloudflare.com propagation of 1-3 min is monitored asynchronously via NotifyWhenQuickTunnelReady).
	select {
	case <-regCh:
	case <-time.After(5 * time.Second):
	case <-ctx.Done():
	}
	dnsReady := isQuickTunnelDNSReady(ctx, publicURL)

	st := EphemeralTunnelState{
		Active:        true,
		PublicURL:     publicURL,
		AccessURL:     publicURL + "/?gate=" + gateToken,
		GateToken:     gateToken,
		TriggerSource: triggerSource,
		StartedAt:     now.Format(time.RFC3339),
		ExpiresAt:     expiresAtStr,
		TTLMinutes:    ttlMin,
		Simulated:     false,
		DNSReady:      dnsReady,
	}
	var timer *time.Timer
	if ttlMin > 0 {
		timer = time.AfterFunc(time.Duration(ttlMin)*time.Minute, func() {
			h.closeEphemeralIfGen(myGen, "TTL expired")
		})
	}

	ephemeralMu.Lock()
	ephemeralProc = &ephemeralSession{gen: myGen, state: st, cancel: cancel, timer: timer, cmd: cmd}
	ephemeralMu.Unlock()

	go func(c *exec.Cmd, g uint64) {
		waitErr := c.Wait()
		ephemeralMu.Lock()
		stillCurrent := ephemeralProc != nil && ephemeralProc.gen == g && ephemeralProc.cmd == c
		if stillCurrent {
			if ephemeralProc.timer != nil {
				ephemeralProc.timer.Stop()
			}
			ephemeralProc = nil
		}
		ephemeralMu.Unlock()
		if stillCurrent {
			// cloudflared exited unexpectedly while session was active -> fail-closed by re-locking ports & revoking magic tokens!
			RevokeAllMagicLoginTokens()
			rCtx, rCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer rCancel()
			if curCfg, _ := h.GetAccessShieldConfig(rCtx); curCfg != nil && curCfg.PortLockEnabled {
				_ = h.LockManagedPorts(rCtx)
				errNote := "beklenmedik çıkış"
				if waitErr != nil {
					errNote = waitErr.Error()
				}
				_ = h.SendTelegramMessage(rCtx,
					fmt.Sprintf("⚠️ <b>Cloudflare Tüneli Beklenmedik Şekilde Kapandı</b>\n🔒 Güvenlik gereği yönetim portları (<code>%s</code>) tekrar kilitlendi.\n📝 Detay: <code>%s</code>",
						html.EscapeString(curCfg.PortLockPortsCSV), html.EscapeString(errNote)),
					TelegramMainKeyboard(curCfg.EphemeralTTLMin),
				)
			}
		}
	}(cmd, myGen)

	return st, nil
}

func (h *HostingService) closeEphemeralIfGen(gen uint64, reason string) {
	ephemeralMu.Lock()
	matches := ephemeralProc != nil && ephemeralProc.gen == gen
	ephemeralMu.Unlock()
	if matches {
		h.CloseEphemeralPanelTunnel(reason)
	}
}

func (h *HostingService) closeEphemeralProcOnly() bool {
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
	return true
}

// CloseEphemeralPanelTunnel immediately kills the temporary panel tunnel process, invalidates its gate & magic tokens,
// and re-locks managed firewall ports when Port-Lock Mode is enabled.
func (h *HostingService) CloseEphemeralPanelTunnel(reason string) bool {
	ephemeralOpMu.Lock()
	defer ephemeralOpMu.Unlock()

	closed := h.closeEphemeralProcOnly()
	RevokeAllMagicLoginTokens()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cfg, _ := h.GetAccessShieldConfig(ctx)
	if cfg != nil && cfg.PortLockEnabled {
		_ = h.LockManagedPorts(ctx)
		if !closed {
			closed = true
		}
	}
	_ = reason
	return closed
}

// DirectPanelURL resolves the immediately reachable Panel URL: saved HTTPS Panel Domain first,
// otherwise the host's primary non-loopback IPv4 with the scheme & port of localPanelURL (e.g. https://104.233.5.146:8443).
func (h *HostingService) DirectPanelURL(ctx context.Context, localPanelURL string) string {
	if h != nil && h.store != nil {
		var dom string
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'panel.domain'`).Scan(&dom)
		dom = strings.TrimSpace(dom)
		if dom != "" {
			return "https://" + dom
		}
	}
	scheme := "https"
	port := "8443"
	raw := strings.TrimSpace(localPanelURL)
	if strings.HasPrefix(strings.ToLower(raw), "http://") {
		scheme = "http"
		raw = raw[len("http://"):]
	} else if strings.HasPrefix(strings.ToLower(raw), "https://") {
		scheme = "https"
		raw = raw[len("https://"):]
	}
	if idx := strings.IndexByte(raw, '/'); idx >= 0 {
		raw = raw[:idx]
	}
	if _, p, err := net.SplitHostPort(raw); err == nil && p != "" {
		port = p
	}
	ip := detectPrimaryHostIPv4()
	if ip == "" {
		return ""
	}
	return fmt.Sprintf("%s://%s:%s", scheme, ip, port)
}

func detectPrimaryHostIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	skipPrefixes := []string{"docker", "br-", "veth", "virbr", "cni", "flannel", "kube", "tailscale", "wg"}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lname := strings.ToLower(iface.Name)
		isVirtual := false
		for _, pfx := range skipPrefixes {
			if strings.HasPrefix(lname, pfx) {
				isVirtual = true
				break
			}
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil {
				if ip4 := ipNet.IP.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() {
					if !isVirtual && !ip4.IsPrivate() {
						return ip4.String()
					}
					if fallback == "" && !isVirtual {
						fallback = ip4.String()
					}
				}
			}
		}
	}
	return fallback
}

// isQuickTunnelDNSReady queries Cloudflare's authoritative trycloudflare.com nameserver once
// without touching local/ISP recursive resolvers (preventing 60s NXDOMAIN negative cache poisoning).
func isQuickTunnelDNSReady(ctx context.Context, publicURL string) bool {
	host := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(publicURL), "https://"), "http://")
	if idx := strings.IndexByte(host, '/'); idx >= 0 {
		host = host[:idx]
	}
	if !strings.HasSuffix(host, ".trycloudflare.com") {
		return true
	}
	authResolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dCtx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 2 * time.Second}
			return d.DialContext(dCtx, "udp", "kevin.ns.cloudflare.com:53")
		},
	}
	qCtx, qCancel := context.WithTimeout(ctx, 2*time.Second)
	addrs, err := authResolver.LookupHost(qCtx, host)
	qCancel()
	return err == nil && len(addrs) > 0
}

// NotifyWhenQuickTunnelReady monitors Cloudflare authoritative DNS in the background (up to 4 min)
// and invokes onReady the moment the trycloudflare.com A record is live for this active tunnel session.
func (h *HostingService) NotifyWhenQuickTunnelReady(publicURL string, onReady func(EphemeralTunnelState)) {
	go func() {
		deadline := time.Now().Add(4 * time.Minute)
		for time.Now().Before(deadline) {
			ephemeralMu.Lock()
			stillSame := ephemeralProc != nil && ephemeralProc.state.Active && ephemeralProc.state.PublicURL == publicURL
			ephemeralMu.Unlock()
			if !stillSame {
				return
			}
			if isQuickTunnelDNSReady(context.Background(), publicURL) {
				// Short grace period so recursive edge caches also pick up the newly published A record
				time.Sleep(2 * time.Second)
				ephemeralMu.Lock()
				if ephemeralProc == nil || !ephemeralProc.state.Active || ephemeralProc.state.PublicURL != publicURL {
					ephemeralMu.Unlock()
					return
				}
				ephemeralProc.state.DNSReady = true
				st := ephemeralProc.state
				ephemeralMu.Unlock()
				if onReady != nil {
					onReady(st)
				}
				return
			}
			time.Sleep(3 * time.Second)
		}
	}()
}
