package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/plugin/phpmyadmin"
)

// phpMyAdmin uses its own authentication. Only the database name is
// forwarded. The panel never proxies requests to the configured URL.
func normalizePMA(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(raw, "\\#") {
		return "", false
	}
	if !strings.HasSuffix(u.Path, "/index.php") {
		u.Path = strings.TrimRight(u.Path, "/") + "/index.php"
		u.RawPath = ""
	}
	return u.String(), true
}

func (s *Server) currentPMAURL(ctx context.Context) string {
	var raw string
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'database.phpmyadmin'`).Scan(&raw)
	if strings.TrimSpace(raw) != "" {
		return raw
	}
	// If local phpMyAdmin is installed, expose the built-in /phpmyadmin/index.php route automatically!
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "apps", "phpmyadmin", "index.php")); err == nil {
		return "/phpmyadmin/index.php"
	}
	return ""
}

func pmaDBHostPort() (string, string) {
	host := strings.TrimSpace(os.Getenv("TULPAR_MYSQL_ADMIN_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	port := strings.TrimSpace(os.Getenv("TULPAR_MYSQL_ADMIN_PORT"))
	if port == "" {
		port = "3306"
	}
	return host, port
}

func (s *Server) handleGetPMAStatus(w http.ResponseWriter, r *http.Request) {
	host, port := pmaDBHostPort()
	st := phpmyadmin.GetStatus(s.cfg.DataDir, host, port, s.currentPMAURL(r.Context()))
	writeJSON(w, http.StatusOK, map[string]any{"phpmyadmin": st})
}

func (s *Server) handleInstallPMA(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	host, port := pmaDBHostPort()
	jobID := s.hostingSvc.StartJob(r.Context(), "phpmyadmin.install", "phpmyadmin", "phpMyAdmin indiriliyor ve yapılandırılıyor")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	st, err := phpmyadmin.Install(ctx, s.cfg.DataDir, host, port, "")
	if err != nil {
		s.hostingSvc.FinishJob(context.Background(), jobID, "failed", err.Error(), nil)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.hostingSvc.FinishJob(context.Background(), jobID, "completed", fmt.Sprintf("phpMyAdmin v%s kuruldu (sha256: %s)", st.Version, st.SHA256[:12]), map[string]any{"version": st.Version, "sha256": st.SHA256})
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "database.phpmyadmin.installed", "phpMyAdmin", r.RemoteAddr, st.Version)
	st.ExternalURL = s.currentPMAURL(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"status": "installed", "phpmyadmin": st})
}

func (s *Server) handleUninstallPMA(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if err := phpmyadmin.Uninstall(s.cfg.DataDir); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "database.phpmyadmin.uninstalled", "phpMyAdmin", r.RemoteAddr, "")
	host, port := pmaDBHostPort()
	writeJSON(w, http.StatusOK, map[string]any{"status": "uninstalled", "phpmyadmin": phpmyadmin.GetStatus(s.cfg.DataDir, host, port, s.currentPMAURL(r.Context()))})
}

func (s *Server) handleSavePMA(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		URL *string `json:"url"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.URL == nil {
		writeJSON(w, 400, map[string]string{"error": "invalid_url"})
		return
	}
	address, ok := normalizePMA(*req.URL)
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "invalid_url"})
		return
	}
	_, err := s.store.Writer.ExecContext(r.Context(), `INSERT INTO settings(key,value,encrypted) VALUES ('database.phpmyadmin',?,0) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, address)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "save_failed"})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "database.phpmyadmin.updated", "phpMyAdmin", r.RemoteAddr, "")
	writeJSON(w, 200, map[string]string{"url": address})
}
