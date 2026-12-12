package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/modules"
)

const stealthGateCookieName = "tulpar_gate"

func extractClientIP(r *http.Request) string {
	if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" && net.ParseIP(cfIP) != nil {
		return cfIP
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if net.ParseIP(first) != nil {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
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

		// Public machine-to-machine webhooks and agent heartbeats bypass human login gates
		if strings.HasPrefix(r.URL.Path, "/api/v1/webhooks/git/") || r.URL.Path == "/api/v1/agent/heartbeat" || r.URL.Path == "/api/v1/health" {
			next.ServeHTTP(w, r)
			return
		}

		// One-time Ephemeral Tunnel gate token (?gate=<token>) unlocks Stealth Path & IP Whitelist for this browser!
		if qGate := strings.TrimSpace(r.URL.Query().Get("gate")); qGate != "" && modules.VerifyEphemeralGateToken(qGate) {
			http.SetCookie(w, &http.Cookie{
				Name:     stealthGateCookieName,
				Value:    "ephemeral:" + qGate,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				Secure:   !s.cfg.Dev,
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

		// 1. Tunnel-Only Mode: allow only when an Ephemeral Tunnel is open or request comes via valid ephemeral cookie or localhost
		clientIP := extractClientIP(r)
		if cfg.TunnelOnlyMode && !ephemeralAuthorized {
			isLocal := clientIP == "127.0.0.1" || clientIP == "::1"
			if !isLocal {
				dropOrHideRequest(w, cfg.StealthDropMode)
				return
			}
		}

		// 2. Country Whitelist (Cloudflare CF-IPCountry header)
		if strings.TrimSpace(cfg.CountryWhitelistCSV) != "" && !ephemeralAuthorized {
			if !modules.IsCountryAllowed(r.Header.Get("CF-IPCountry"), cfg.CountryWhitelistCSV) {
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
		if cfg.StealthEnabled && cfg.StealthPath != "" && !ephemeralAuthorized {
			expectedSig := s.hostingSvc.ComputeGateSignature(cfg.StealthPath)

			// Knock URL hit -> issue signed gate cookie and redirect to panel login!
			if r.URL.Path == cfg.StealthPath || r.URL.Path == cfg.StealthPath+"/" {
				http.SetCookie(w, &http.Cookie{
					Name:     stealthGateCookieName,
					Value:    expectedSig,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Secure:   !s.cfg.Dev,
					MaxAge:   3600 * 12,
				})
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}

			// Allow API keys (programmatic automation) or valid gate cookie
			hasGate := false
			if c, cErr := r.Cookie(stealthGateCookieName); cErr == nil && c.Value == expectedSig {
				hasGate = true
			} else if strings.TrimSpace(r.Header.Get("X-API-Key")) != "" {
				hasGate = true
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
		"shield":    cfg,
		"ephemeral": modules.GetEphemeralTunnelState(),
		"your_ip":   extractClientIP(r),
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
			Secure:   !s.cfg.Dev,
			MaxAge:   3600 * 12,
		})
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.access_shield_updated",
		fmt.Sprintf("stealth=%v ip_wl=%v tg=%v", cfg.StealthEnabled, cfg.IPWhitelistEnabled, cfg.TelegramEnabled), r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"shield":    cfg,
		"ephemeral": modules.GetEphemeralTunnelState(),
	})
}

func (s *Server) handleOpenEphemeralTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		TTLMinutes int `json:"ttl_minutes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cfg, _ := s.hostingSvc.GetAccessShieldConfig(r.Context())
	ttl := req.TTLMinutes
	if ttl <= 0 && cfg != nil {
		ttl = cfg.EphemeralTTLMin
	}
	panelURL := fmt.Sprintf("http://127.0.0.1:%d", s.cfg.Port)
	st, err := s.hostingSvc.OpenEphemeralPanelTunnel(r.Context(), panelURL, ttl, "panel-ui")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.ephemeral_tunnel_opened", st.PublicURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"ephemeral": st})
}

func (s *Server) handleCloseEphemeralTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	s.hostingSvc.CloseEphemeralPanelTunnel("panel-ui")
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.ephemeral_tunnel_closed", "ephemeral", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"ephemeral": modules.GetEphemeralTunnelState()})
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
