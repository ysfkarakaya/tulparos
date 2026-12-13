package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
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
