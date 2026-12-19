package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/filemgr"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

func (s *Server) sitesBaseDir() string {
	return filepath.Join(s.cfg.DataDir, "sites")
}

func (s *Server) buildSiteConfig(ctx context.Context, d *core.Domain) webstack.SiteConfig {
	rules, _ := s.coreSvc.ListDomainRedirects(ctx, d.ID)
	rds := make([]webstack.SiteRedirect, 0, len(rules))
	for _, r := range rules {
		if r.Enabled {
			rds = append(rds, webstack.SiteRedirect{SourcePath: r.SourcePath, TargetURL: r.TargetURL, StatusCode: r.StatusCode})
		}
	}
	isAdminOwner := false
	if d.UserID == "admin" {
		isAdminOwner = true
	} else if d.UserID != "" {
		if u, uErr := s.coreSvc.GetUserByID(ctx, d.UserID); uErr == nil && u != nil && u.Role == core.RoleAdmin {
			isAdminOwner = true
		}
	}
	return webstack.SiteConfig{
		Domain:           d.Name,
		DocumentRoot:     d.EffectiveDocumentRoot(),
		RuntimeType:      d.RuntimeType,
		RuntimeVersion:   d.RuntimeVersion,
		ProxyTarget:      d.ProxyTarget,
		SSLEnabled:       d.SSLEnabled,
		ForceHTTPS:       d.ForceHTTPS,
		MaintenanceMode:  d.MaintenanceMode,
		SecurityHeaders:  d.SecurityHeaders,
		DirectoryListing: d.DirectoryListing,
		NoIndex:          d.IsPreview,
		IPAddress:        d.IPAddress,
		IsAdminOwner:     isAdminOwner,
		Redirects:        rds,
	}
}

// syncDomainCaddy renders the Caddy site config and applies it via Validate-Before-Reload.
// In Sandbox mode, writes the candidate site file under <DataDir>/caddy/sites without touching any host Caddy process.
func (s *Server) syncDomainCaddy(ctx context.Context, d *core.Domain) (validated bool, err error) {
	if d == nil {
		return false, nil
	}
	siteCfg := s.buildSiteConfig(ctx, d)
	caddyBin := s.resolveLiveCaddyBinary()

	var owner *core.User
	if d.UserID != "" && d.UserID != "admin" {
		owner, _ = s.coreSvc.GetUserByID(ctx, d.UserID)
	}
	tenantOSUser := s.ensureTenantOSUser(ctx, owner)
	if tenantOSUser != "" && d.DocumentRoot != "" {
		_ = webstack.ApplyTenantDirOwnership(d.DocumentRoot, tenantOSUser)
	}

	if !s.cfg.Sandbox && d.RuntimeType == "php" {
		fcgiReady := false
		if s.fcgiMgr != nil {
			if tenantOSUser != "" && owner != nil {
				if _, basePort, pErr := s.fcgiMgr.EnsureTenantPool(s.bgCtx, owner.ID, tenantOSUser, d.RuntimeVersion); pErr == nil && basePort > 0 {
					siteCfg.FastCGIPort = basePort
					siteCfg.TenantOSUser = tenantOSUser
					fcgiReady = true
				}
			} else if _, pErr := s.fcgiMgr.EnsurePool(s.bgCtx, d.RuntimeVersion); pErr == nil {
				fcgiReady = true
			}
		}
		// On Linux hosts using FrankenPHP (no php-cgi), route Caddy PHP traffic cleanly through TulparOS SiteRouter!
		if !fcgiReady && s.siteRouter != nil {
			st := s.siteRouter.Status()
			if !st.Running {
				if sErr := s.siteRouter.Start("127.0.0.1", 8088); sErr == nil {
					st = s.siteRouter.Status()
				}
			}
			if st.Running && st.ListenAddr != "" {
				siteCfg.PHPProxyFallback = st.ListenAddr
			}
		}
	}

	rendered, err := s.webDriver.RenderConfig(ctx, siteCfg)
	if err != nil {
		return false, err
	}
	sitesDir := filepath.Join(s.cfg.DataDir, "caddy", "sites")
	return webstack.WriteValidateAndReload(ctx, sitesDir, caddyBin, d.Name, rendered)
}

// --- Domains & Web/Caddy ---

func (s *Server) handleListDomains(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	domains, err := s.coreSvc.ListDomains(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"domains": domains})
}

func (s *Server) handleCreateDomain(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		core.Domain
		Blueprint            string `json:"blueprint"` // blank | laravel | coming_soon | static_spa | node_proxy
		AutoCloudflare       *bool  `json:"auto_cloudflare"`
		AutoCloudflareTunnel *bool  `json:"auto_cloudflare_tunnel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid domain payload"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Blueprint), "laravel") && strings.TrimSpace(req.CustomRootSubpath) == "" {
		req.CustomRootSubpath = "public"
	}
	if strings.TrimSpace(req.ProxyTarget) != "" {
		if _, pErr := webstack.ValidateProxyTarget(req.ProxyTarget, ac.User.Role == core.RoleAdmin); pErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": pErr.Error()})
			return
		}
	}
	created, err := s.coreSvc.CreateDomain(r.Context(), &ac.User, s.sitesBaseDir(), req.Domain)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Blueprint) != "" {
		core.ApplyDomainBlueprint(created.DocumentRoot, created.Name, req.Blueprint)
	}
	caddyValidated, applyErr := s.syncDomainCaddy(r.Context(), created)
	if applyErr != nil {
		writeJSON(w, 502, map[string]any{"error": "Caddy configuration not applied", "domain": created, "caddy_validated": false})
		return
	}

	// Optional automatic Cloudflare Zone + DNS sync + Automatic Tunnel if connected
	cfSynced := 0
	cfTunnelCreated := false
	if cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context()); cfSt != nil && cfSt.Connected {
		wantSync := cfSt.AutoDNSSync
		if req.AutoCloudflare != nil {
			wantSync = *req.AutoCloudflare
		}
		if wantSync {
			m, _ := s.adapter.CollectMetrics(r.Context())
			ip := m.LocalIP
			if ip == "" {
				ip = "127.0.0.1"
			}
			_, _ = s.hostingSvc.ApplyDefaultDNSTemplate(r.Context(), created, ip)
			if n, _, sErr := s.hostingSvc.PushDNSToCloudflare(r.Context(), created.ID, nil); sErr == nil {
				cfSynced = n
			}
		}

		wantTunnel := cfSt.AutoTunnel
		if req.AutoCloudflareTunnel != nil {
			wantTunnel = *req.AutoCloudflareTunnel
		}
		if wantTunnel {
			if _, tErr := s.hostingSvc.CreateOneClickCloudflareTunnel(r.Context(), ac.User.ID, created.ID, created.Name, s.defaultTunnelTarget()); tErr == nil {
				cfTunnelCreated = true
			}
		}
	}

	// Fire WordPress-style domain.created action hook across all active plugins!
	s.hookBus.DoAction(r.Context(), "domain.created", map[string]any{
		"id":      created.ID,
		"name":    created.Name,
		"runtime": created.RuntimeType,
		"user":    ac.User.Username,
	})

	s.coreSvc.EmitWebhookEvent(r.Context(), "domain.created", map[string]any{
		"id":      created.ID,
		"name":    created.Name,
		"runtime": created.RuntimeType,
		"user":    ac.User.Username,
	})

	impName := ""
	if ac.Impersonator != nil {
		impName = ac.Impersonator.Username
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName, "domain.created", created.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{
		"domain":            created,
		"caddy_validated":   caddyValidated,
		"cloudflare_synced": cfSynced,
		"cloudflare_tunnel": cfTunnelCreated,
	})
}

func (s *Server) loadAuthorizedDomain(w http.ResponseWriter, r *http.Request) (*core.Domain, *core.AuthContext, bool) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	d, err := s.coreSvc.GetDomain(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "domain not found"})
		return nil, ac, false
	}
	if !s.coreSvc.CanAccessDomain(r.Context(), &ac.User, d) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return nil, ac, false
	}
	return d, ac, true
}

func (s *Server) handleUpdateDomain(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	// Decode into a copy of current domain so omitted fields are never wiped!
	req := *d
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid update payload"})
		return
	}
	if req.RuntimeType == "" {
		req.RuntimeType = d.RuntimeType
	}
	if req.RuntimeVersion == "" {
		req.RuntimeVersion = d.RuntimeVersion
	}
	if req.PHPExtensions == nil {
		req.PHPExtensions = d.PHPExtensions
	}
	if req.IPAddress == "" {
		req.IPAddress = d.IPAddress
	}
	if strings.TrimSpace(req.ProxyTarget) != "" {
		if _, pErr := webstack.ValidateProxyTarget(req.ProxyTarget, ac.User.Role == core.RoleAdmin); pErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": pErr.Error()})
			return
		}
	}

	updated, err := s.coreSvc.UpdateDomain(r.Context(), d.ID, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	caddyValidated, applyErr := s.syncDomainCaddy(r.Context(), updated)
	if applyErr != nil {
		if _, err := s.coreSvc.UpdateDomain(r.Context(), d.ID, *d); err != nil {
			writeJSON(w, 500, map[string]string{"error": "Caddy failed and saved configuration could not be restored"})
			return
		}
		writeJSON(w, 502, map[string]any{"error": "Caddy configuration not applied", "domain": updated, "caddy_validated": false})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "domain.updated", updated.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"domain": updated, "caddy_validated": caddyValidated})
}

func (s *Server) handleListSubdomains(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	subs, err := s.coreSvc.ListSubdomains(r.Context(), d)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subdomains": subs})
}

func (s *Server) handleCreateSubdomain(w http.ResponseWriter, r *http.Request) {
	parent, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Prefix               string `json:"prefix"`
		Type                 string `json:"type"` // subdomain | alias
		RuntimeType          string `json:"runtime_type"`
		RuntimeVersion       string `json:"runtime_version"`
		ProxyTarget          string `json:"proxy_target"`
		AutoDNS              *bool  `json:"auto_dns"`
		AutoCloudflareTunnel bool   `json:"auto_cloudflare_tunnel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid subdomain payload"})
		return
	}
	if strings.TrimSpace(req.ProxyTarget) != "" {
		if _, pErr := webstack.ValidateProxyTarget(req.ProxyTarget, ac.User.Role == core.RoleAdmin); pErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": pErr.Error()})
			return
		}
	}
	created, err := s.coreSvc.CreateSubdomain(r.Context(), &ac.User, parent, s.sitesBaseDir(), req.Prefix, req.Type, req.RuntimeType, req.RuntimeVersion, req.ProxyTarget)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_, applyErr := s.syncDomainCaddy(r.Context(), created)
	if applyErr != nil {
		writeJSON(w, 502, map[string]any{"error": "Caddy configuration not applied", "domain": created, "caddy_validated": false})
		return
	}

	// Automatically add local DNS CNAME record to parent zone unless disabled
	wantDNS := req.AutoDNS == nil || *req.AutoDNS
	if wantDNS && created.Type == "subdomain" {
		subLabel := strings.TrimSuffix(created.Name, "."+parent.Name)
		if subLabel != "" && subLabel != created.Name {
			_, _ = s.hostingSvc.AddDNSRecord(r.Context(), modules.DNSRecord{
				DomainID:   parent.ID,
				RecordType: "CNAME",
				Name:       subLabel,
				Value:      parent.Name,
				TTL:        300,
				Proxied:    true,
			})
		}
	}

	// Automatic Cloudflare Zero-Friction Publishing:
	// If Cloudflare is connected, immediately attach to parent's active shared Tunnel (+ Proxied CNAME)
	// or push the new CNAME straight into Cloudflare DNS!
	var publishRes *modules.PublishHostnameResult
	if wantDNS || req.AutoCloudflareTunnel {
		if pRes, pErr := s.hostingSvc.AttachHostnameToCloudflare(
			r.Context(), ac.User.ID, created.ID, parent.ID, created.Name, s.defaultTunnelTarget(), req.AutoCloudflareTunnel,
		); pErr == nil {
			publishRes = pRes
		}
	}
	cfTunnelCreated := publishRes != nil && (publishRes.Mode == "shared_tunnel" || publishRes.Mode == "new_tunnel")
	cfDNSSynced := publishRes != nil && publishRes.DNSUpserted

	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "subdomain.created", created.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{
		"subdomain":             created,
		"cloudflare_tunnel":     cfTunnelCreated,
		"cloudflare_dns_synced": cfDNSSynced,
		"publish":               publishRes,
	})
}

// handlePublishDomainLive provides 1-click live Cloudflare DNS + Shared/New Tunnel + Site Router publishing for any domain/subdomain.
func (s *Server) handlePublishDomainLive(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	// Ensure Site Router is running if available
	if s.siteRouter != nil && !s.siteRouter.Status().Running {
		_ = s.siteRouter.Start("127.0.0.1", 8088)
	}
	res, err := s.hostingSvc.AttachHostnameToCloudflare(
		r.Context(), ac.User.ID, d.ID, d.ParentDomainID, d.Name, s.defaultTunnelTarget(), true,
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.published_live", d.Name+" ("+res.Mode+")", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"publish": res})
}

func (s *Server) handleUpdateDomainPHPSettings(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var cfg core.DomainPHPSettings
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid php settings payload"})
		return
	}
	updated, err := s.coreSvc.UpdateDomainPHPSettings(r.Context(), d, cfg)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.php_settings_updated", updated.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"domain": updated})
}

func (s *Server) handleListDomainRedirects(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	list, err := s.coreSvc.ListDomainRedirects(r.Context(), d.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"redirects": list})
}

func (s *Server) handleCreateDomainRedirect(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		SourcePath string `json:"source_path"`
		TargetURL  string `json:"target_url"`
		StatusCode int    `json:"status_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid redirect payload"})
		return
	}
	rec, err := s.coreSvc.CreateDomainRedirect(r.Context(), d.ID, req.SourcePath, req.TargetURL, req.StatusCode)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_, applyErr := s.syncDomainCaddy(r.Context(), d)
	if applyErr != nil {
		writeJSON(w, 502, map[string]any{"error": "Caddy configuration not applied", "domain": d, "caddy_validated": false})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.redirect_added", d.Name+" "+rec.SourcePath+" -> "+rec.TargetURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"redirect": rec})
}

func (s *Server) handleDeleteDomainRedirect(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rid := chi.URLParam(r, "rid")
	if err := s.coreSvc.DeleteDomainRedirect(r.Context(), d.ID, rid); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	_, applyErr := s.syncDomainCaddy(r.Context(), d)
	if applyErr != nil {
		writeJSON(w, 502, map[string]any{"error": "Caddy configuration not applied", "domain": d, "caddy_validated": false})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.redirect_deleted", d.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleDeleteDomain(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	if err := s.coreSvc.DeleteDomain(r.Context(), d); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := s.flushDomainCleanup(r.Context(), d.UserID); err != nil {
		writeJSON(w, 502, map[string]string{"error": "domain removed, service cleanup pending"})
		return
	}
	s.hookBus.DoAction(r.Context(), "domain.deleted", map[string]any{"id": d.ID, "name": d.Name})
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "domain.deleted", d.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleDomainCaddyfile(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rendered, err := s.webDriver.RenderConfig(r.Context(), s.buildSiteConfig(r.Context(), d))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"driver":    s.webDriver.Name(),
		"caddyfile": rendered,
	})
}

// --- Smart Web File Manager (Path Traversal Protected) ---

func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	entries, err := filemgr.List(d.DocumentRoot, rel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "entries": entries})
}

// Serialize editor reads and conditional writes within this panel process.
var editorMu sync.RWMutex

func editorETag(text string) string { return fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(text))) }

func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	editorMu.RLock()
	content, err := filemgr.ReadFile(d.DocumentRoot, rel)
	editorMu.RUnlock()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		writeJSON(w, 415, map[string]string{"error": "Only UTF-8 text can be edited"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", editorETag(content))
	writeJSON(w, http.StatusOK, map[string]string{"path": rel, "content": content})
}

func (s *Server) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if len(req.Content) > 2*1024*1024 {
		writeJSON(w, 413, map[string]string{"error": "2 MiB editor limit"})
		return
	}
	editorMu.Lock()
	defer editorMu.Unlock()
	if expected := r.Header.Get("If-Match"); expected != "" {
		current, err := filemgr.ReadFile(d.DocumentRoot, req.Path)
		if err != nil || editorETag(current) != expected {
			writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "file changed"})
			return
		}
	}
	if r.Header.Get("If-None-Match") == "*" {
		path, err := filemgr.SafeJoin(d.DocumentRoot, req.Path)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if _, err = os.Lstat(path); !os.IsNotExist(err) {
			writeJSON(w, 412, map[string]string{"error": "file exists"})
			return
		}
	}
	if err := filemgr.WriteFile(d.DocumentRoot, req.Path, req.Content); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("ETag", editorETag(req.Content))
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := filemgr.Mkdir(d.DocumentRoot, req.Path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "created"})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if err := filemgr.Delete(d.DocumentRoot, rel); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleFileZip(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Source string `json:"source"`
		Dest   string `json:"dest"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if req.Dest == "" {
		req.Dest = strings.TrimSuffix(req.Source, "/") + ".zip"
	}
	if err := filemgr.Zip(d.DocumentRoot, req.Source, req.Dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "zipped", "dest": req.Dest})
}

func (s *Server) handleFileUnzip(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Source string `json:"source"`
		Dest   string `json:"dest"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := filemgr.Unzip(d.DocumentRoot, req.Source, req.Dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "unzipped"})
}

// --- SSH & Deploy Keys ---

func (s *Server) handleListSSHKeys(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	keys, err := s.coreSvc.ListSSHKeys(r.Context(), ac.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ssh_keys": keys})
}

func (s *Server) handleAddSSHKey(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Name      string `json:"name"`
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	k, err := s.coreSvc.AddSSHPublicKey(r.Context(), ac.User.ID, req.Name, req.PublicKey)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ssh_key": k})
}

func (s *Server) handleDeleteSSHKey(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if err := s.coreSvc.DeleteSSHKey(r.Context(), ac.User.ID, chi.URLParam(r, "id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleGenerateDeployKey(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	priv, key, err := s.coreSvc.GenerateDeployKey(r.Context(), ac.User.ID, d.ID, d.Name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "ssh.deploy_key_created", d.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{
		"ssh_key":     key,
		"private_pem": priv,
	})
}

// --- WordPress-Style Plugins & Marketplace ---

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	list, err := s.pluginMgr.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plugins": list})
}

func (s *Server) handlePluginMarketplace(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": s.pluginMgr.Marketplace(r.Context())})
}

func (s *Server) handlePluginUISlots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"slots": s.pluginMgr.ActiveUISlots(r.Context())})
}

func (s *Server) handleInstallPlugin(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required to install plugins"})
		return
	}
	var req struct {
		PluginID    string   `json:"plugin_id"`
		Permissions []string `json:"permissions"`
		AutoActive  bool     `json:"auto_activate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	rec, err := s.pluginMgr.InstallFromMarketplace(r.Context(), req.PluginID, req.Permissions)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.AutoActive {
		_ = s.pluginMgr.Activate(r.Context(), rec.ID)
		rec, _ = s.pluginMgr.Get(r.Context(), rec.ID)
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "plugin.installed", rec.ID, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"plugin": rec})
}

func (s *Server) handleUploadPluginZip(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multipart upload"})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing 'file' zip upload"})
		return
	}
	defer func() { _ = file.Close() }()

	tmpFile, err := os.CreateTemp("", "tulpar-plugin-*.zip")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	_, _ = io.Copy(tmpFile, io.LimitReader(file, 20<<20))
	_ = tmpFile.Close()

	rec, err := s.pluginMgr.InstallFromZip(r.Context(), tmpPath, nil)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "plugin.uploaded", rec.ID, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"plugin": rec})
}

func (s *Server) handleActivatePlugin(active bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := getAuth(r)
		if ac.User.Role != core.RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
			return
		}
		id := chi.URLParam(r, "id")
		var err error
		if active {
			err = s.pluginMgr.Activate(r.Context(), id)
		} else {
			err = s.pluginMgr.Deactivate(r.Context(), id)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		act := "plugin.deactivated"
		if active {
			act = "plugin.activated"
		}
		s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", act, id, r.RemoteAddr, "")
		rec, _ := s.pluginMgr.Get(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"plugin": rec})
	}
}

func (s *Server) handleUpdatePluginConfig(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	var cfg map[string]any
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid config json"})
		return
	}
	if err := s.pluginMgr.UpdateConfig(r.Context(), id, cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleUninstallPlugin(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.pluginMgr.Uninstall(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "plugin.uninstalled", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "uninstalled"})
}
