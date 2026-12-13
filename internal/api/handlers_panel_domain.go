package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/installer"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

const (
	settingPanelDomain = "panel.domain"
	panelCaddySiteKey  = "_tulpar_panel"
)

var validPanelDomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

func normalizePanelDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if idx := strings.IndexAny(d, "/:?#"); idx >= 0 {
		d = d[:idx]
	}
	d = strings.TrimSuffix(d, ".")
	if len(d) < 4 || len(d) > 253 || !validPanelDomainRe.MatchString(d) {
		return "", fmt.Errorf("invalid panel domain %q: expected a valid hostname like panel.example.com", raw)
	}
	return d, nil
}

func renderPanelCaddyConfig(domain string, panelPort int) string {
	if panelPort <= 0 {
		panelPort = 8443
	}
	return fmt.Sprintf(`# Managed by TulparOS — Panel Custom Domain & Automatic Let's Encrypt HTTPS
%s {
	encode zstd gzip
	header {
		Strict-Transport-Security "max-age=31536000; includeSubDomains"
		X-Frame-Options "SAMEORIGIN"
		X-Content-Type-Options "nosniff"
		Referrer-Policy "strict-origin-when-cross-origin"
		-Server
	}
	handle /phpmyadmin* {
		reverse_proxy 127.0.0.1:%d {
			header_up X-Forwarded-Proto {scheme}
			header_up X-Real-IP {remote_host}
		}
	}
	reverse_proxy 127.0.0.1:%d {
		header_up X-Forwarded-Proto {scheme}
		header_up X-Real-IP {remote_host}
	}
}
`, domain, panelPort, panelPort)
}

func (s *Server) resolveLiveCaddyBinary() string {
	if s.cfg.Sandbox {
		return ""
	}
	rootDir := filepath.Dir(s.cfg.DataDir)
	if b := installer.FindBinaryInTree(filepath.Join(rootDir, "services", "caddy"), "caddy"); b != "" {
		return b
	}
	if p, err := exec.LookPath("caddy"); err == nil {
		return p
	}
	return ""
}

func (s *Server) getSavedPanelDomain(ctx context.Context) string {
	var val string
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingPanelDomain).Scan(&val)
	return strings.TrimSpace(val)
}

func (s *Server) handleGetPanelDomain(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	dom := s.getSavedPanelDomain(r.Context())
	caddyFile := filepath.Join(s.cfg.DataDir, "caddy", "sites", panelCaddySiteKey+".caddy")
	_, statErr := os.Stat(caddyFile)
	httpsURL := ""
	if dom != "" {
		httpsURL = "https://" + dom
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"domain":       dom,
		"https_url":    httpsURL,
		"panel_port":   s.cfg.Port,
		"caddy_file":   caddyFile,
		"caddy_active": dom != "" && statErr == nil,
		"sandbox":      s.cfg.Sandbox,
	})
}

func (s *Server) handleSavePanelDomain(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		Domain string `json:"domain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
		return
	}
	dom, err := normalizePanelDomain(req.Domain)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	sitesDir := filepath.Join(s.cfg.DataDir, "caddy", "sites")
	rendered := renderPanelCaddyConfig(dom, s.cfg.Port)
	caddyBin := s.resolveLiveCaddyBinary()
	validated, err := webstack.WriteValidateAndReload(r.Context(), sitesDir, caddyBin, panelCaddySiteKey, rendered)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("caddy apply failed: %v", err)})
		return
	}

	_, err = s.store.Writer.ExecContext(r.Context(),
		`INSERT INTO settings (key, value, encrypted) VALUES (?, ?, 0)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`,
		settingPanelDomain, dom,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.panel_domain_set", dom, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"domain":          dom,
		"https_url":       "https://" + dom,
		"panel_port":      s.cfg.Port,
		"caddy_file":      filepath.Join(sitesDir, panelCaddySiteKey+".caddy"),
		"caddy_active":    true,
		"caddy_validated": validated,
		"sandbox":         s.cfg.Sandbox,
	})
}

func (s *Server) handleDeletePanelDomain(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	sitesDir := filepath.Join(s.cfg.DataDir, "caddy", "sites")
	caddyFile := filepath.Join(sitesDir, panelCaddySiteKey+".caddy")
	_ = os.Remove(caddyFile)

	if caddyBin := s.resolveLiveCaddyBinary(); caddyBin != "" {
		_ = webstack.ReloadCaddyMain(r.Context(), s.cfg.DataDir, caddyBin)
	}

	_, _ = s.store.Writer.ExecContext(r.Context(), `DELETE FROM settings WHERE key = ?`, settingPanelDomain)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.panel_domain_removed", "", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"status": "removed", "domain": ""})
}

// ChecklistItem represents one step in the First-Run Server Readiness Checklist.
type ChecklistItem struct {
	ID        string `json:"id"`
	TitleKey  string `json:"title_key"`
	DescKey   string `json:"desc_key"`
	Done      bool   `json:"done"`
	NavTarget string `json:"nav_target"`
	Detail    string `json:"detail,omitempty"`
}

func (s *Server) handleSystemChecklist(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx := r.Context()

	panelDom := s.getSavedPanelDomain(ctx)

	var domainCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM domains`).Scan(&domainCount)

	var dbCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosted_databases`).Scan(&dbCount)
	var pmaURL string
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'database.phpmyadmin'`).Scan(&pmaURL)
	_, pmaInstalledErr := os.Stat(filepath.Join(s.cfg.DataDir, "apps", "phpmyadmin", "index.php"))
	pmaReady := strings.TrimSpace(pmaURL) != "" || pmaInstalledErr == nil

	var policyCount, backupCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_policies WHERE enabled = 1`).Scan(&policyCount)
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM backups`).Scan(&backupCount)

	var totpCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND totp_enabled = 1`).Scan(&totpCount)
	var shieldCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM panel_access_shield WHERE stealth_enabled = 1 OR ip_whitelist_enabled = 1 OR telegram_enabled = 1`).Scan(&shieldCount)
	shieldActive := shieldCount > 0

	var alertCount int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_channels`).Scan(&alertCount)

	items := []ChecklistItem{
		{
			ID:        "panel_domain",
			TitleKey:  "about.checklist.panelDomainTitle",
			DescKey:   "about.checklist.panelDomainDesc",
			Done:      panelDom != "",
			NavTarget: "about",
			Detail:    panelDom,
		},
		{
			ID:        "first_domain",
			TitleKey:  "about.checklist.firstDomainTitle",
			DescKey:   "about.checklist.firstDomainDesc",
			Done:      domainCount > 0,
			NavTarget: "domains",
			Detail:    fmt.Sprintf("%d", domainCount),
		},
		{
			ID:        "database_ready",
			TitleKey:  "about.checklist.databaseTitle",
			DescKey:   "about.checklist.databaseDesc",
			Done:      dbCount > 0 || pmaReady,
			NavTarget: "databases",
			Detail:    fmt.Sprintf("%d DB", dbCount),
		},
		{
			ID:        "backup_policy",
			TitleKey:  "about.checklist.backupTitle",
			DescKey:   "about.checklist.backupDesc",
			Done:      policyCount > 0 || backupCount > 0,
			NavTarget: "backups",
			Detail:    fmt.Sprintf("%d", policyCount+backupCount),
		},
		{
			ID:        "security_hardening",
			TitleKey:  "about.checklist.securityTitle",
			DescKey:   "about.checklist.securityDesc",
			Done:      totpCount > 0 || shieldActive,
			NavTarget: "security",
		},
		{
			ID:        "alert_channel",
			TitleKey:  "about.checklist.alertsTitle",
			DescKey:   "about.checklist.alertsDesc",
			Done:      alertCount > 0,
			NavTarget: "security",
			Detail:    fmt.Sprintf("%d", alertCount),
		},
	}

	completed := 0
	for _, it := range items {
		if it.Done {
			completed++
		}
	}
	percent := 0
	if len(items) > 0 {
		percent = (completed * 100) / len(items)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"completed": completed,
		"total":     len(items),
		"percent":   percent,
		"items":     items,
	})
}

// handleProxyPMA serves installed phpMyAdmin via TulparOS SiteRouter on /phpmyadmin/*
// so both direct IP:Port and custom HTTPS panel domains work out-of-the-box without extra config.
func (s *Server) handleProxyPMA(w http.ResponseWriter, r *http.Request) {
	pmaIndex := filepath.Join(s.cfg.DataDir, "apps", "phpmyadmin", "index.php")
	if _, err := os.Stat(pmaIndex); err != nil {
		http.Error(w, "phpMyAdmin is not installed yet. Install it from Databases -> phpMyAdmin.", http.StatusNotFound)
		return
	}
	if s.siteRouter == nil {
		http.Error(w, "site router unavailable", http.StatusServiceUnavailable)
		return
	}
	st := s.siteRouter.Status()
	if !st.Running {
		if err := s.siteRouter.Start("127.0.0.1", 8088); err != nil {
			http.Error(w, fmt.Sprintf("failed to start PHP router for phpMyAdmin: %v", err), http.StatusBadGateway)
			return
		}
		st = s.siteRouter.Status()
	}
	target, err := url.Parse("http://" + st.ListenAddr)
	if err != nil {
		http.Error(w, "invalid router address", http.StatusInternalServerError)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ServeHTTP(w, r)
}
