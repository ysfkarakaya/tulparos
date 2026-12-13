package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

// --- Domainless Preview & Staging Publishing Handlers ---

func (s *Server) handleGetPreviewConfig(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	cfg := s.hostingSvc.GetPreviewConfig(r.Context())
	cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context())
	routerRunning := false
	routerURL := ""
	if s.siteRouter != nil {
		st := s.siteRouter.Status()
		routerRunning = st.Running
		routerURL = st.TargetURL
	}

	// Filter active quick tunnels strictly to domains accessible to the caller
	allActive := modules.ListSitePreviewTunnels()
	visibleActive := make([]modules.SitePreviewTunnelState, 0, len(allActive))
	for _, st := range allActive {
		if ac.User.Role == core.RoleAdmin {
			visibleActive = append(visibleActive, st)
			continue
		}
		if dom, err := s.coreSvc.GetDomain(r.Context(), st.DomainID); err == nil && s.coreSvc.CanAccessDomain(r.Context(), &ac.User, dom) {
			visibleActive = append(visibleActive, st)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"config":               cfg,
		"cloudflare_connected": cfSt != nil && cfSt.Connected,
		"site_router_running":  routerRunning,
		"site_router_url":      routerURL,
		"active_tunnels":       visibleActive,
	})
}

func (s *Server) handleSavePreviewConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req modules.PreviewConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid preview config payload"})
		return
	}
	cfg, err := s.hostingSvc.SavePreviewConfig(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "preview.config_saved", cfg.BaseDomain, r.RemoteAddr, cfg.NamingMode)
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

func (s *Server) handleSyncWildcardPreview(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	// Ensure SiteRouter is listening so wildcard Cloudflare Tunnel traffic reaches sites immediately
	if s.siteRouter != nil && !s.siteRouter.Status().Running {
		_ = s.siteRouter.Start("127.0.0.1", 8088)
	}
	res, cfg, err := s.hostingSvc.SyncWildcardPreviewCloudflare(r.Context(), ac.User.ID, s.defaultTunnelTarget())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "preview.wildcard_synced", "*."+cfg.BaseDomain, r.RemoteAddr, res.Mode)
	writeJSON(w, http.StatusOK, map[string]any{
		"config":  cfg,
		"publish": res,
	})
}

func (s *Server) handleCreatePreviewDomain(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		ProjectName       string `json:"project_name"`
		RuntimeType       string `json:"runtime_type"`
		RuntimeVersion    string `json:"runtime_version"`
		CustomRootSubpath string `json:"custom_root_subpath"`
		Blueprint         string `json:"blueprint"`
		ProtectUsername   string `json:"protect_username"`
		ProtectPassword   string `json:"protect_password"`
		OpenDemoTunnel    bool   `json:"open_demo_tunnel"`
		DemoTTLMinutes    int    `json:"demo_ttl_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid preview site payload"})
		return
	}
	cfg := s.hostingSvc.GetPreviewConfig(r.Context())
	if !cfg.Enabled {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "domainless preview publishing is disabled by administrator"})
		return
	}

	m, _ := s.adapter.CollectMetrics(r.Context())
	hostname, slug, mode, err := s.hostingSvc.GeneratePreviewHostname(r.Context(), cfg, req.ProjectName, m.LocalIP)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	rtType := strings.TrimSpace(req.RuntimeType)
	if rtType == "" {
		rtType = "static"
	}
	sslOn := mode == "wildcard_subdomain" || mode == "wildcard_dashed"

	dom, err := s.coreSvc.CreateDomain(r.Context(), &ac.User, s.sitesBaseDir(), core.Domain{
		Name:              hostname,
		Type:              "primary",
		RuntimeType:       rtType,
		RuntimeVersion:    req.RuntimeVersion,
		CustomRootSubpath: req.CustomRootSubpath,
		SSLEnabled:        sslOn,
		ForceHTTPS:        sslOn,
		IsPreview:         true,
		PreviewSlug:       slug,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if strings.TrimSpace(req.Blueprint) != "" {
		core.ApplyDomainBlueprint(dom.DocumentRoot, dom.Name, req.Blueprint)
	}
	_, _ = s.syncDomainCaddy(r.Context(), dom)
	_, _ = s.hostingSvc.ApplyDefaultDNSTemplate(r.Context(), dom, m.LocalIP)

	var prot *core.DomainProtection
	if strings.TrimSpace(req.ProtectUsername) != "" && strings.TrimSpace(req.ProtectPassword) != "" {
		prot, _ = s.coreSvc.CreateDomainProtection(r.Context(), dom.ID, "/", req.ProtectUsername, req.ProtectPassword, "TulparOS Preview")
	}

	// Ensure SiteRouter is listening for preview traffic
	if s.siteRouter != nil && !s.siteRouter.Status().Running {
		_ = s.siteRouter.Start("127.0.0.1", 8088)
	}

	// Tier 1: if wildcard preview domain is configured and Cloudflare connected without wildcard sync yet, attach per-host route
	var publishRes any
	if (mode == "wildcard_subdomain" || mode == "wildcard_dashed") && !cfg.WildcardTunnelSynced {
		if cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context()); cfSt != nil && cfSt.Connected {
			if pRes, pErr := s.hostingSvc.AttachHostnameToCloudflare(r.Context(), ac.User.ID, dom.ID, "", dom.Name, s.defaultTunnelTarget(), false); pErr == nil {
				publishRes = pRes
			}
		}
	}

	// Tier 2: optional instant trycloudflare.com Quick Tunnel demo link
	var demoTunnel *modules.SitePreviewTunnelState
	if req.OpenDemoTunnel {
		ttl := req.DemoTTLMinutes
		if ttl <= 0 {
			ttl = cfg.DefaultDemoTTLMin
		}
		if st, tErr := s.hostingSvc.OpenSitePreviewTunnel(r.Context(), dom, s.defaultTunnelTarget(), ttl); tErr == nil {
			demoTunnel = &st
		}
	}

	previewURL := "https://" + dom.Name
	if mode == "sslip" {
		previewURL = "http://" + dom.Name
	} else if demoTunnel != nil && demoTunnel.PublicURL != "" {
		previewURL = demoTunnel.PublicURL
	} else if mode == "local_quick_tunnel" {
		previewURL = s.defaultTunnelTarget()
	}

	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.preview_created", dom.Name, r.RemoteAddr, mode)
	writeJSON(w, http.StatusCreated, map[string]any{
		"domain":      dom,
		"mode":        mode,
		"preview_url": previewURL,
		"protection":  prot,
		"publish":     publishRes,
		"demo_tunnel": demoTunnel,
	})
}

func (s *Server) handleGetSitePreviewTunnel(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": modules.GetSitePreviewTunnel(d.ID)})
}

func (s *Server) handleOpenSitePreviewTunnel(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		TTLMinutes int `json:"ttl_minutes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cfg := s.hostingSvc.GetPreviewConfig(r.Context())
	ttl := req.TTLMinutes
	if ttl <= 0 {
		ttl = cfg.DefaultDemoTTLMin
	}
	if s.siteRouter != nil && !s.siteRouter.Status().Running {
		_ = s.siteRouter.Start("127.0.0.1", 8088)
	}
	st, err := s.hostingSvc.OpenSitePreviewTunnel(r.Context(), d, s.defaultTunnelTarget(), ttl)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.preview_tunnel_opened", d.Name+" -> "+st.PublicURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": st})
}

func (s *Server) handleCloseSitePreviewTunnel(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	modules.CloseSitePreviewTunnel(d.ID, "user closed")
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.preview_tunnel_closed", d.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": modules.GetSitePreviewTunnel(d.ID)})
}

func (s *Server) handleSwapDomain(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		NewDomain   string `json:"new_domain"`
		AutoPublish bool   `json:"auto_publish"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid swap domain payload"})
		return
	}

	oldName := d.Name
	modules.CloseSitePreviewTunnel(d.ID, "swapped to production domain")

	updated, err := s.coreSvc.SwapDomainName(r.Context(), d, req.NewDomain)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Clean up old Caddyfile and write fresh production Caddyfile (without noindex)
	_ = os.Remove(filepath.Join(s.cfg.DataDir, "caddy", "sites", oldName+".caddy"))
	_, _ = s.syncDomainCaddy(r.Context(), updated)

	m, _ := s.adapter.CollectMetrics(r.Context())
	_, _ = s.hostingSvc.ApplyDefaultDNSTemplate(r.Context(), updated, m.LocalIP)

	var publishRes any
	if req.AutoPublish && ac.User.Role == core.RoleAdmin {
		if cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context()); cfSt != nil && cfSt.Connected {
			if pRes, pErr := s.hostingSvc.AttachHostnameToCloudflare(r.Context(), ac.User.ID, updated.ID, "", updated.Name, s.defaultTunnelTarget(), true); pErr == nil {
				publishRes = pRes
			}
		}
	}

	s.hookBus.DoAction(r.Context(), "domain.swapped", map[string]any{"id": updated.ID, "old_name": oldName, "new_name": updated.Name})
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.swapped", oldName+" -> "+updated.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"domain":   updated,
		"old_name": oldName,
		"publish":  publishRes,
	})
}
