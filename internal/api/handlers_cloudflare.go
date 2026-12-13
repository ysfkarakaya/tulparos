package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

func (s *Server) handleCloudflareStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.hostingSvc.GetCloudflareStatus(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cloudflare": st})
}

func (s *Server) handleCloudflareConnect(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		APIToken       string `json:"api_token"`
		AutoDNSSync    bool   `json:"auto_dns_sync"`
		DefaultProxied bool   `json:"default_proxied"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	st, err := s.hostingSvc.ConnectCloudflare(r.Context(), req.APIToken, req.AutoDNSSync, req.DefaultProxied)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.connected", st.AccountName, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"cloudflare": st})
}

func (s *Server) handleCloudflarePrefs(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		AutoDNSSync    bool `json:"auto_dns_sync"`
		DefaultProxied bool `json:"default_proxied"`
		AutoTunnel     bool `json:"auto_tunnel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	st, err := s.hostingSvc.UpdateCloudflarePrefs(r.Context(), req.AutoDNSSync, req.DefaultProxied, req.AutoTunnel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cloudflare": st})
}

func (s *Server) handleCloudflareDisconnect(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	if err := s.hostingSvc.DisconnectCloudflare(r.Context()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.disconnected", "account", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "disconnected"})
}

func (s *Server) handleCloudflareZones(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	zones, err := s.hostingSvc.ListCloudflareZones(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"zones": zones})
}

func (s *Server) handleCloudflareAddZone(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		Domain string `json:"domain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	zone, err := s.hostingSvc.AddZoneToCloudflare(r.Context(), req.Domain)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.zone_added", zone.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"zone": zone})
}

func (s *Server) handleCloudflareSyncDNS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	domainID := chi.URLParam(r, "id")
	if _, ok := s.requireAuthorizedDomainID(w, r, domainID); !ok {
		return
	}
	var req struct {
		Proxied *bool `json:"proxied"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	pushed, zoneID, err := s.hostingSvc.PushDNSToCloudflare(r.Context(), domainID, req.Proxied)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.dns_pushed", domainID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"pushed": pushed, "zone_id": zoneID})
}

func (s *Server) handleCloudflarePullDNS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	domainID := chi.URLParam(r, "id")
	if _, ok := s.requireAuthorizedDomainID(w, r, domainID); !ok {
		return
	}
	imported, err := s.hostingSvc.PullDNSFromCloudflare(r.Context(), domainID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.dns_pulled", domainID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

func (s *Server) handleCloudflareOneClickTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		DomainID    string `json:"domain_id"`
		Hostname    string `json:"hostname"`
		LocalTarget string `json:"local_target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if req.DomainID != "" {
		if _, ok := s.requireAuthorizedDomainID(w, r, req.DomainID); !ok {
			return
		}
	}
	if req.LocalTarget == "" || req.LocalTarget == "http://127.0.0.1:80" {
		req.LocalTarget = s.defaultTunnelTarget()
	}
	res, err := s.hostingSvc.CreateOneClickCloudflareTunnel(r.Context(), ac.User.ID, req.DomainID, req.Hostname, req.LocalTarget)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.tunnel_1click", res.Tunnel.PublicHostname, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleCloudflareSyncTunnels(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	imported, err := s.hostingSvc.SyncCloudflareTunnels(r.Context(), ac.User.ID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.tunnels_synced", "account", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

func (s *Server) handleCloudflareConnectorMode(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		Live        bool `json:"live"`
		AutoInstall bool `json:"auto_install"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	st, err := s.hostingSvc.SetCloudflareLiveConnector(r.Context(), req.Live, req.AutoInstall)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	modeStr := "sandbox"
	if req.Live {
		modeStr = "live"
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.connector_mode", modeStr, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"cloudflare": st})
}

func (s *Server) handleCloudflareConnectorInstall(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	binPath, st, err := s.hostingSvc.InstallCloudflaredBinary(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cloudflare.connector_installed", binPath, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"binary_path": binPath, "cloudflare": st})
}

func (s *Server) handleGetTunnelLogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "tunnels", id) {
		return
	}
	logs := s.hostingSvc.GetTunnelLogs(id)
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

// Close stops all background workers, watchdog, managed connector child processes, and the Site Router cleanly.
func (s *Server) Close() {
	if s.bgCancel != nil {
		s.bgCancel()
	}
	if s.fcgiMgr != nil {
		s.fcgiMgr.StopAll()
	}
	if s.siteRouter != nil {
		s.siteRouter.Stop()
	}
	if s.hostingSvc != nil {
		s.hostingSvc.CloseEphemeralPanelTunnel("server shutdown")
		modules.CloseAllSitePreviewTunnels()
		s.hostingSvc.StopAllConnectors()
	}
}
