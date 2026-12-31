package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

const stealthGateCookieName = "tulpar_gate"

// Official Cloudflare IPv4 and IPv6 edge ranges (https://www.cloudflare.com/ips/).
var cloudflareTrustedCIDRs = mustParseCIDRs([]string{
	// IPv4
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	// IPv6
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
})

func mustParseCIDRs(cidrs []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func parsePeerIP(remoteAddr string) net.IP {
	raw := strings.TrimSpace(remoteAddr)
	if raw == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		raw = host
	}
	raw = strings.Trim(raw, "[]")
	return net.ParseIP(raw)
}

func isTrustedProxyIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, cidr := range cloudflareTrustedCIDRs {
		if cidr.Contains(ip) {
			return true
		}
	}
	if extra := strings.TrimSpace(os.Getenv("TULPAR_TRUSTED_PROXIES")); extra != "" {
		for _, raw := range strings.Split(extra, ",") {
			entry := strings.TrimSpace(raw)
			if entry == "" {
				continue
			}
			if strings.Contains(entry, "/") {
				if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(ip) {
					return true
				}
			} else if p := net.ParseIP(entry); p != nil && p.Equal(ip) {
				return true
			}
		}
	}
	return false
}

// extractClientIP returns the verified client IP.
// Forwarding headers (CF-Connecting-IP, X-Forwarded-For) are trusted ONLY when the
// direct TCP peer is loopback (local cloudflared/reverse proxy), Cloudflare, or TULPAR_TRUSTED_PROXIES.
func extractClientIP(r *http.Request) string {
	peer := parsePeerIP(r.RemoteAddr)
	if isTrustedProxyIP(peer) {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			if parsed := net.ParseIP(cfIP); parsed != nil {
				return parsed.String()
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback net.IP
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := net.ParseIP(strings.TrimSpace(parts[i]))
				if candidate == nil {
					continue
				}
				fallback = candidate
				if !isTrustedProxyIP(candidate) {
					return candidate.String()
				}
			}
			if fallback != nil {
				return fallback.String()
			}
		}
	}
	if peer != nil {
		return peer.String()
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// extractClientCountry returns the Cloudflare CF-IPCountry header only when the peer is a trusted proxy.
func extractClientCountry(r *http.Request) string {
	if !isTrustedProxyIP(parsePeerIP(r.RemoteAddr)) {
		return ""
	}
	return strings.TrimSpace(r.Header.Get("CF-IPCountry"))
}

func dropOrHideRequest(w http.ResponseWriter, dropMode string) {
	if dropMode == "drop" {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
	}
	// Stealth 404 with zero TulparOS headers or branding
	w.Header().Del("X-Powered-By")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("404 page not found\n"))
}

// accessShieldMiddleware enforces optional Stealth Path Gate, IP/CIDR Whitelist, Country Filter, and Tunnel-Only Mode.
// When all options are disabled (default), it adds near-zero overhead and lets traffic through normally.
func (s *Server) accessShieldMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg, err := s.hostingSvc.GetAccessShieldConfig(r.Context())
		if err != nil || cfg == nil {
			next.ServeHTTP(w, r)
			return
		}
		if !cfg.StealthEnabled && !cfg.IPWhitelistEnabled && !cfg.TunnelOnlyMode && strings.TrimSpace(cfg.CountryWhitelistCSV) == "" {
			next.ServeHTTP(w, r)
			return
		}

		// Public machine-to-machine webhooks, health, and single-use Magic Login bypass human stealth gates (verified strictly inside handler)
		if strings.HasPrefix(r.URL.Path, "/api/v1/webhooks/git/") ||
			r.URL.Path == "/api/v1/agent/heartbeat" ||
			r.URL.Path == "/api/v1/health" ||
			r.URL.Path == "/api/v1/auth/magic" {
			next.ServeHTTP(w, r)
			return
		}

		// One-time Ephemeral Tunnel gate token (?gate=<token>) unlocks Stealth Path & IP Whitelist for this browser!
		if qGate := strings.TrimSpace(r.URL.Query().Get("gate")); qGate != "" && modules.VerifyEphemeralGateToken(qGate) {
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			http.SetCookie(w, &http.Cookie{
				Name:     stealthGateCookieName,
				Value:    "ephemeral:" + qGate,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				Secure:   isRequestHTTPS(r),
				MaxAge:   3600 * 4,
			})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}

		// Check if request carries a valid active Ephemeral Tunnel gate cookie (bypasses IP/Stealth while ephemeral tunnel is open!)
		ephemeralAuthorized := false
		if c, cErr := r.Cookie(stealthGateCookieName); cErr == nil && strings.HasPrefix(c.Value, "ephemeral:") {
			if modules.VerifyEphemeralGateToken(strings.TrimPrefix(c.Value, "ephemeral:")) {
				ephemeralAuthorized = true
			}
		}

		// 1. Tunnel-Only Mode: allow only when an Ephemeral Tunnel is open or request comes directly from localhost
		peer := parsePeerIP(r.RemoteAddr)
		clientIP := extractClientIP(r)
		if cfg.TunnelOnlyMode && !ephemeralAuthorized {
			isLocal := peer != nil && peer.IsLoopback() && (clientIP == "127.0.0.1" || clientIP == "::1")
			if !isLocal {
				dropOrHideRequest(w, cfg.StealthDropMode)
				return
			}
		}

		// 2. Country Whitelist (Cloudflare CF-IPCountry header — trusted only from trusted proxies)
		if strings.TrimSpace(cfg.CountryWhitelistCSV) != "" && !ephemeralAuthorized {
			if !modules.IsCountryAllowed(extractClientCountry(r), cfg.CountryWhitelistCSV) {
				dropOrHideRequest(w, cfg.StealthDropMode)
				return
			}
		}

		// 3. IP / CIDR Whitelist
		if cfg.IPWhitelistEnabled && !ephemeralAuthorized {
			if !modules.IsIPWhitelisted(clientIP, cfg.IPWhitelistCSV) {
				dropOrHideRequest(w, cfg.StealthDropMode)
				return
			}
		}

		// 4. Stealth Path Gate (Secret Knock URL, e.g. /secret-door-42)
		isWebmailClientReq := r.URL.Path == "/webmail" ||
			strings.HasPrefix(r.URL.Path, "/webmail/") ||
			strings.HasPrefix(r.URL.Path, "/api/v1/wm-client/") ||
			((strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/favicon.png") && strings.Contains(r.Header.Get("Referer"), "/webmail"))
		if cfg.StealthEnabled && cfg.StealthPath != "" && !ephemeralAuthorized && !isWebmailClientReq {
			expectedSig := s.hostingSvc.ComputeGateSignature(cfg.StealthPath)

			// Knock URL hit -> issue signed gate cookie and redirect to panel login!
			if r.URL.Path == cfg.StealthPath || r.URL.Path == cfg.StealthPath+"/" {
				http.SetCookie(w, &http.Cookie{
					Name:     stealthGateCookieName,
					Value:    expectedSig,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Secure:   isRequestHTTPS(r),
					MaxAge:   3600 * 12,
				})
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}

			// Allow valid API keys (programmatic automation) or valid gate cookie
			hasGate := false
			if c, cErr := r.Cookie(stealthGateCookieName); cErr == nil && c.Value == expectedSig {
				hasGate = true
			} else if apiKey := strings.TrimSpace(r.Header.Get("X-API-Key")); apiKey != "" {
				if _, kErr := s.coreSvc.ResolveAPIKey(r.Context(), apiKey); kErr == nil {
					hasGate = true
				}
			}
			if !hasGate {
				dropOrHideRequest(w, cfg.StealthDropMode)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// --- Access Shield & Ephemeral Tunnel API Handlers (Admin Only) ---

func (s *Server) localPanelURL() string {
	scheme := "http"
	if s.cfg.TLSEnabled {
		scheme = "https"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", scheme, s.cfg.Port)
}

func (s *Server) handleGetAccessShield(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	cfg, err := s.hostingSvc.GetAccessShieldConfig(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shield":              cfg,
		"ephemeral":           modules.GetEphemeralTunnelState(),
		"port_lock":           s.hostingSvc.GetPortLockState(r.Context()),
		"detected_lock_ports": modules.DetectDefaultLockPorts(s.cfg.Port),
		"your_ip":             extractClientIP(r),
	})
}

func (s *Server) handleSaveAccessShield(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req modules.AccessShieldUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid access shield payload"})
		return
	}
	cfg, err := s.hostingSvc.SaveAccessShieldConfig(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// If operator just enabled Stealth Path, immediately grant their current browser the gate cookie so they don't get locked out!
	if cfg.StealthEnabled && cfg.StealthPath != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     stealthGateCookieName,
			Value:    s.hostingSvc.ComputeGateSignature(cfg.StealthPath),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isRequestHTTPS(r),
			MaxAge:   3600 * 12,
		})
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.access_shield_updated",
		fmt.Sprintf("stealth=%v ip_wl=%v tg=%v port_lock=%v ports=%s", cfg.StealthEnabled, cfg.IPWhitelistEnabled, cfg.TelegramEnabled, cfg.PortLockEnabled, cfg.PortLockPortsCSV), r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"shield":    cfg,
		"ephemeral": modules.GetEphemeralTunnelState(),
		"port_lock": s.hostingSvc.GetPortLockState(r.Context()),
	})
}

func (s *Server) handleOpenEphemeralTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		TTLMinutes *int `json:"ttl_minutes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cfg, _ := s.hostingSvc.GetAccessShieldConfig(r.Context())
	ttl := 0
	if req.TTLMinutes != nil {
		ttl = *req.TTLMinutes
	} else if cfg != nil {
		ttl = cfg.EphemeralTTLMin
	}
	st, err := s.hostingSvc.OpenEphemeralPanelTunnel(r.Context(), s.localPanelURL(), ttl, "panel-ui")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.ephemeral_tunnel_opened", st.PublicURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ephemeral": st,
		"port_lock": s.hostingSvc.GetPortLockState(r.Context()),
	})
}

func (s *Server) handleCloseEphemeralTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	s.hostingSvc.CloseEphemeralPanelTunnel("panel-ui")
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.ephemeral_tunnel_closed", "ephemeral", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ephemeral": modules.GetEphemeralTunnelState(),
		"port_lock": s.hostingSvc.GetPortLockState(r.Context()),
	})
}

func (s *Server) handleTestTelegramGuard(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	if err := s.hostingSvc.TestTelegramGuard(r.Context()); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

// handleCreateTelegramPairingCode generates a 5-minute single-use pairing code so only the operator
// who sends `/start <CODE>` from a private Telegram chat can pair their Chat ID.
func (s *Server) handleCreateTelegramPairingCode(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	code := modules.CreateTelegramPairingCode()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":        code,
		"expires_sec": 300,
	})
}

// handleDetectTelegramChatID auto-detects the operator's private Telegram Chat ID after they send `/start <CODE>` to their bot.
func (s *Server) handleDetectTelegramChatID(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		BotToken         string `json:"bot_token"`
		TelegramBotToken string `json:"telegram_bot_token"`
		PairingCode      string `json:"pairing_code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	tok := strings.TrimSpace(req.BotToken)
	if tok == "" {
		tok = strings.TrimSpace(req.TelegramBotToken)
	}
	chatID, sender, err := s.hostingSvc.DetectTelegramChatID(r.Context(), tok, req.PairingCode)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	cfg, _ := s.hostingSvc.GetAccessShieldConfig(r.Context())
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.telegram_chat_detected", chatID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"chat_id": chatID,
		"sender":  sender,
		"paired":  strings.TrimSpace(req.PairingCode) != "",
		"shield":  cfg,
	})
}

// handleCreateMagicLink generates a single-use 5-minute passwordless Admin login URL (optionally bound to active ephemeral tunnel).
func (s *Server) handleCreateMagicLink(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	tok := modules.CreateMagicLoginToken()
	eph := modules.GetEphemeralTunnelState()
	base := ""
	gateQuery := ""
	if eph.Active && eph.PublicURL != "" {
		base = strings.TrimRight(eph.PublicURL, "/")
		if eph.GateToken != "" {
			gateQuery = "&gate=" + eph.GateToken
		}
	}
	magicURL := fmt.Sprintf("%s/api/v1/auth/magic?token=%s%s", base, tok, gateQuery)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.magic_link_created", "5m-single-use", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"magic_url":   magicURL,
		"expires_sec": 300,
	})
}

// handleMagicLogin consumes a single-use 5-minute Magic Login token, verifies gate requirements first,
// issues gate + Admin session cookies, and redirects to "/".
func (s *Server) handleMagicLogin(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	qGate := strings.TrimSpace(r.URL.Query().Get("gate"))
	cfg, _ := s.hostingSvc.GetAccessShieldConfig(r.Context())
	// When Tunnel-Only Mode is active, verify a valid ephemeral gate token BEFORE consuming magic token or creating a session.
	if cfg != nil && cfg.TunnelOnlyMode {
		if qGate == "" || !modules.VerifyEphemeralGateToken(qGate) {
			dropOrHideRequest(w, cfg.StealthDropMode)
			return
		}
	}
	if !modules.ConsumeMagicLoginToken(tok) {
		dropOrHideRequest(w, "404")
		return
	}
	clientIP := extractClientIP(r)
	plainSession, user, err := s.coreSvc.CreatePrimaryAdminSession(r.Context(), clientIP, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Also grant stealth/ephemeral gate cookie so redirected "/" loads immediately even under Stealth Path / IP Whitelist!
	if qGate != "" && modules.VerifyEphemeralGateToken(qGate) {
		http.SetCookie(w, &http.Cookie{
			Name: stealthGateCookieName, Value: "ephemeral:" + qGate, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isRequestHTTPS(r), MaxAge: 3600 * 4,
		})
	} else if cfg != nil && cfg.StealthEnabled && cfg.StealthPath != "" {
		http.SetCookie(w, &http.Cookie{
			Name: stealthGateCookieName, Value: s.hostingSvc.ComputeGateSignature(cfg.StealthPath), Path: "/",
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isRequestHTTPS(r), MaxAge: 3600 * 12,
		})
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	setSessionCookie(w, r, plainSession, s.cfg.Dev)
	s.hostingSvc.NotifyTelegramLoginEvent(r.Context(), true, user.Username+" (Magic Login)", clientIP, "")
	http.Redirect(w, r, "/", http.StatusFound)
}

// --- Active Sessions Management ---

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.coreSvc.ListActiveSessions(r.Context(), ac)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/auth/sessions/"))
	if err := s.coreSvc.RevokeSessionByID(r.Context(), ac, id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "auth.session_revoked", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleRevokeAllSessions(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		IncludeCurrent bool `json:"include_current"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	keep := ac.SessionHash
	if req.IncludeCurrent {
		keep = ""
	}
	modules.RevokeAllMagicLoginTokens()
	n, err := s.coreSvc.RevokeAllSessions(r.Context(), &ac.User, keep)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "auth.sessions_revoked_all", fmt.Sprintf("%d", n), r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"revoked": n})
}
