package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

func (s *Server) restoreSiteRouter(ctx context.Context) {
	if s.siteRouter == nil {
		return
	}
	var enabled, port int
	var host string
	err := s.store.Reader.QueryRowContext(ctx, `SELECT enabled, listen_host, listen_port FROM site_router_config WHERE id = 1`).Scan(&enabled, &host, &port)
	if err != nil {
		return
	}
	if enabled == 1 {
		_ = s.siteRouter.Start(host, port)
	}
}

func (s *Server) defaultTunnelTarget() string {
	if s.siteRouter != nil {
		st := s.siteRouter.Status()
		if st.Running && st.TargetURL != "" {
			return st.TargetURL
		}
	}
	return "http://127.0.0.1:80"
}

func (s *Server) handleSiteRouterStatus(w http.ResponseWriter, r *http.Request) {
	var enabled, port int
	var host string
	_ = s.store.Reader.QueryRowContext(r.Context(), `SELECT enabled, listen_host, listen_port FROM site_router_config WHERE id = 1`).Scan(&enabled, &host, &port)
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 {
		port = 8088
	}
	st := s.siteRouter.Status()
	if !st.Running {
		st.ListenHost = host
		st.ListenPort = port
		st.ListenAddr = fmt.Sprintf("%s:%d", host, port)
		st.TargetURL = "http://" + st.ListenAddr
	}
	writeJSON(w, http.StatusOK, map[string]any{"router": st, "enabled": enabled == 1})
}

func (s *Server) handleSiteRouterToggle(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		Enabled     bool `json:"enabled"`
		Port        int  `json:"port"`
		SyncTunnels bool `json:"sync_tunnels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	port := req.Port
	if port < 1 || port > 65535 {
		_ = s.store.Reader.QueryRowContext(r.Context(), `SELECT listen_port FROM site_router_config WHERE id = 1`).Scan(&port)
		if port < 1 || port > 65535 {
			port = 8088
		}
	}
	host := "127.0.0.1"
	prevTarget := s.siteRouter.Status().TargetURL

	if req.Enabled {
		if err := s.siteRouter.Start(host, port); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else {
		s.siteRouter.Stop()
	}

	enInt := 0
	if req.Enabled {
		enInt = 1
	}
	_, _ = s.store.Writer.ExecContext(r.Context(), `
		INSERT INTO site_router_config (id, enabled, listen_host, listen_port, updated_at)
		VALUES (1, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		ON CONFLICT(id) DO UPDATE SET
			enabled = excluded.enabled,
			listen_host = excluded.listen_host,
			listen_port = excluded.listen_port,
			updated_at = excluded.updated_at
	`, enInt, host, port)

	syncedTunnels := 0
	newTarget := fmt.Sprintf("http://%s:%d", host, port)
	if req.Enabled && req.SyncTunnels {
		tunnels, _ := s.hostingSvc.ListTunnels(r.Context(), ac.User.ID, true)
		for _, tu := range tunnels {
			if tu.Provider == "cloudflare" && tu.CFTunnelID != "" {
				// Update default/previous local targets to point directly to the live Site Router
				if tu.LocalTarget == "http://127.0.0.1:80" || tu.LocalTarget == prevTarget || tu.LocalTarget == "" {
					if err := s.hostingSvc.UpdateTunnel(r.Context(), tu.ID, tu.Name, tu.PublicHostname, newTarget, ""); err == nil {
						syncedTunnels++
					}
				}
			}
		}
	}

	action := "site_router.stopped"
	if req.Enabled {
		action = "site_router.started"
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), action, newTarget, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"router":         s.siteRouter.Status(),
		"synced_tunnels": syncedTunnels,
	})
}

func (s *Server) handleSiteRouterLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": s.siteRouter.Logs()})
}
