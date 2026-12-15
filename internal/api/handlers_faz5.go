package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

func impName(ac *core.AuthContext) string {
	if ac != nil && ac.Impersonator != nil {
		return ac.Impersonator.Username
	}
	return ""
}

// --- 1. Tunnels (Cloudflare Tunnel / Tailscale) ---

func (s *Server) handleListTunnels(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListTunnels(r.Context(), ac.User.ID, ac.User.Role == core.RoleAdmin)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": list})
}

func (s *Server) handleCreateTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		DomainID       string `json:"domain_id"`
		Provider       string `json:"provider"`
		Name           string `json:"name"`
		PublicHostname string `json:"public_hostname"`
		LocalTarget    string `json:"local_target"`
		Token          string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if _, ok := s.requireAuthorizedDomainID(w, r, req.DomainID); !ok {
		return
	}
	item, err := s.hostingSvc.CreateTunnel(r.Context(), ac.User.ID, req.DomainID, req.Provider, req.Name, req.PublicHostname, req.LocalTarget, req.Token)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "tunnel.created", item.Provider+":"+item.PublicHostname, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"tunnel": item})
}

func (s *Server) handleToggleTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "tunnels", id) {
		return
	}
	next, err := s.hostingSvc.ToggleTunnel(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "tunnel."+next, id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": next})
}

func (s *Server) handleDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "tunnels", id) {
		return
	}
	if err := s.hostingSvc.DeleteTunnel(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "tunnel.deleted", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 2. WordPress Toolkit & Staging ---

func (s *Server) handleListWordPress(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListWordPress(r.Context(), ac.User.ID, ac.User.Role == core.RoleAdmin)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": list})
}

func (s *Server) handleInstallWordPress(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		DomainID   string `json:"domain_id"`
		SiteTitle  string `json:"site_title"`
		AdminUser  string `json:"admin_user"`
		AdminEmail string `json:"admin_email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if _, ok := s.requireAuthorizedDomainID(w, r, req.DomainID); !ok {
		return
	}
	site, err := s.hostingSvc.InstallWordPress(r.Context(), ac.User.ID, req.DomainID, req.SiteTitle, req.AdminUser, req.AdminEmail)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "wordpress.installed", site.SiteURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"site": site})
}

func (s *Server) handleCloneWordPressStaging(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "wordpress_sites", id) {
		return
	}
	stg, err := s.hostingSvc.CloneWordPressStaging(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "wordpress.cloned_staging", stg.SiteURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"site": stg})
}

func (s *Server) handlePushWordPressLive(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "wordpress_sites", id) {
		return
	}
	liveURL, err := s.hostingSvc.PushStagingToLive(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "wordpress.pushed_live", liveURL, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "pushed", "live_url": liveURL})
}

func (s *Server) handlePatchWordPress(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "wordpress_sites", id) {
		return
	}
	var req struct {
		DebugMode  *bool `json:"debug_mode"`
		AutoUpdate *bool `json:"auto_update"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DebugMode == nil || req.AutoUpdate == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.PatchWordPress(r.Context(), id, *req.DebugMode, *req.AutoUpdate); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleDeleteWordPress(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "wordpress_sites", id) {
		return
	}
	if err := s.hostingSvc.DeleteWordPress(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "wordpress.deleted", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 3. Git Auto-Deploy ---

func (s *Server) handleListGitDeploys(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	list, err := s.hostingSvc.ListGitDeploys(r.Context(), ac.User.ID, ac.User.Role == core.RoleAdmin)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deploys": list})
}

func (s *Server) handleCreateGitDeploy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		DomainID string `json:"domain_id"`
		RepoURL  string `json:"repo_url"`
		Branch   string `json:"branch"`
		BuildCmd string `json:"build_cmd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if _, ok := s.requireAuthorizedDomainID(w, r, req.DomainID); !ok {
		return
	}
	item, secret, err := s.hostingSvc.CreateGitDeploy(r.Context(), ac.User.ID, req.DomainID, req.RepoURL, req.Branch, req.BuildCmd)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "git.created", item.DomainName+"@"+item.Branch, extractClientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"deploy": item, "webhook_secret": secret})
}

func (s *Server) handleTriggerGitDeploy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "git_deploys", id) {
		return
	}
	item, err := s.hostingSvc.TriggerGitDeploy(r.Context(), id, "manual:"+ac.User.Username)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "git.deployed", item.DomainName+"#"+item.LastCommit, extractClientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"deploy": item})
}

func (s *Server) handleDeleteGitDeploy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "git_deploys", id) {
		return
	}
	if err := s.hostingSvc.DeleteGitDeploy(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// Public inbound webhook endpoint for GitHub (X-Hub-Signature-256) / GitLab (X-Gitlab-Token).
func (s *Server) handlePublicGitWebhook(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot read payload"})
		return
	}
	item, err := s.hostingSvc.VerifyAndTriggerGitWebhook(
		r.Context(),
		token,
		r.Header.Get("X-Hub-Signature-256"),
		r.Header.Get("X-Gitlab-Token"),
		body,
	)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), "git-webhook", "", "git.webhook_deploy", item.DomainName+"#"+item.LastCommit, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"status": "deployed", "commit": item.LastCommit})
}

// --- 4. cPanel / Plesk Migration Importer ---

func (s *Server) handleListMigrations(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListMigrations(r.Context(), ac.User.ID, ac.User.Role == core.RoleAdmin)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"migrations": list})
}

func (s *Server) handleRunMigration(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role == core.RoleCustomer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin or reseller role required for migration imports"})
		return
	}
	var sourcePanel, archiveName, targetDomain string
	var tmpZipPath string

	if r.Header.Get("Content-Type") != "" && len(r.Header.Get("Content-Type")) >= 19 && r.Header.Get("Content-Type")[:19] == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, modules.MaxMigrationArchiveBytes)
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or oversized multipart archive: " + err.Error()})
			return
		}
		sourcePanel = r.FormValue("source_panel")
		targetDomain = r.FormValue("target_domain")
		if f, fh, err := r.FormFile("archive"); err == nil {
			defer func() { _ = f.Close() }()
			archiveName = fh.Filename
			tmp, tErr := os.CreateTemp("", "tulpar-mig-*.zip")
			if tErr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "temp staging failed"})
				return
			}
			tmpZipPath = tmp.Name()
			defer func() { _ = os.Remove(tmpZipPath) }()
			if _, cErr := io.Copy(tmp, f); cErr != nil {
				_ = tmp.Close()
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "upload interrupted: " + cErr.Error()})
				return
			}
			_ = tmp.Close()
		}
	} else {
		var req struct {
			SourcePanel  string `json:"source_panel"`
			ArchiveName  string `json:"archive_name"`
			TargetDomain string `json:"target_domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
			return
		}
		sourcePanel = req.SourcePanel
		archiveName = req.ArchiveName
		targetDomain = req.TargetDomain
	}

	targetDomain = strings.ToLower(strings.TrimSpace(targetDomain))
	if targetDomain != "" && ac.User.Role != core.RoleAdmin {
		var existingDomID string
		if qErr := s.store.Reader.QueryRowContext(r.Context(), `SELECT id FROM domains WHERE LOWER(name) = ?`, targetDomain).Scan(&existingDomID); qErr == nil && existingDomID != "" {
			if _, ok := s.requireAuthorizedDomainID(w, r, existingDomID); !ok {
				return
			}
		}
	}

	var (
		job *modules.MigrationJob
		err error
	)
	if tmpZipPath != "" {
		job, err = s.hostingSvc.RunMigrationImportFile(r.Context(), ac.User.ID, sourcePanel, archiveName, targetDomain, tmpZipPath)
	} else {
		job, err = s.hostingSvc.RunMigrationImport(r.Context(), ac.User.ID, sourcePanel, archiveName, targetDomain, nil)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "migration."+job.Status, job.SourcePanel+":"+job.TargetDomain, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"migration": job})
}

// --- 5. Security Advisor & Alert Channels ---

func (s *Server) handleSecurityAdvisor(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	fwRules, _ := s.adapter.ListFirewallRules(r.Context())
	rep, err := s.hostingSvc.GetSecurityAdvisor(r.Context(), s.vault != nil, ac.User.TOTPEnabled, len(fwRules))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	channels, _ := s.hostingSvc.ListAlertChannels(r.Context(), ac.User.ID, ac.User.Role == core.RoleAdmin)
	writeJSON(w, http.StatusOK, map[string]any{"advisor": rep, "channels": channels})
}

func (s *Server) handleApplySecurityFix(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	checkID := chi.URLParam(r, "id")
	if err := s.hostingSvc.ApplySecurityFix(r.Context(), checkID, ac.User.Username); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "security.fix_applied", checkID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "fixed"})
}

func (s *Server) handleCreateAlertChannel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Provider string `json:"provider"`
		Name     string `json:"name"`
		Target   string `json:"target"`
		Secret   string `json:"secret"`
		Events   string `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	ch, err := s.hostingSvc.CreateAlertChannel(r.Context(), ac.User.ID, req.Provider, req.Name, req.Target, req.Secret, req.Events)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "alert.channel_added", ch.Provider+":"+ch.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"channel": ch})
}

func (s *Server) handleTestAlertChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "alert_channels", id) {
		return
	}
	ts, err := s.hostingSvc.TestAlertChannel(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "last_sent": ts})
}

func (s *Server) handleDeleteAlertChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "alert_channels", id) {
		return
	}
	if err := s.hostingSvc.DeleteAlertChannel(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 6. Multi-Server RemoteAgent & Resource Isolation ---

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	m, _ := s.adapter.CollectMetrics(r.Context())
	s.hostingSvc.EnsureLocalNode(r.Context(), m.Hostname, m.LocalIP, m.CPUPercent, m.MemPercent, m.DiskPercent)
	nodes, err := s.hostingSvc.ListNodes(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	limits, _ := s.hostingSvc.ListResourceLimits(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "limits": limits})
}

func (s *Server) handleAddNode(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		Name   string `json:"name"`
		Host   string `json:"host"`
		Port   int    `json:"port"`
		OSType string `json:"os_type"`
		Arch   string `json:"arch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	node, token, err := s.hostingSvc.AddRemoteNode(r.Context(), req.Name, req.Host, req.Port, req.OSType, req.Arch)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "node.added", node.Name+" ("+node.OSType+")", r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{
		"node":          node,
		"agent_token":   token,
		"agent_command": "tulpar agent --controller https://" + r.Host + " --token " + token,
	})
}

func (s *Server) handlePingNode(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		CPUPct  float64 `json:"cpu_pct"`
		MemPct  float64 `json:"mem_pct"`
		DiskPct float64 `json:"disk_pct"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	node, err := s.hostingSvc.PingNode(r.Context(), id, req.CPUPct, req.MemPct, req.DiskPct)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": node})
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.hostingSvc.DeleteNode(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "node.deleted", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleApplyResourceLimit(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		UserID      string `json:"user_id"`
		CPUQuotaPct int    `json:"cpu_quota_pct"`
		RAMLimitMB  int    `json:"ram_limit_mb"`
		IOWeight    int    `json:"io_weight"`
		MaxProcs    int    `json:"max_procs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	rec, err := s.hostingSvc.ApplyUserResourceLimit(r.Context(), s.adapter, req.UserID, req.CPUQuotaPct, req.RAMLimitMB, req.IOWeight, req.MaxProcs)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "resources.limit_applied", rec.Username+" ("+rec.Engine+")", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"limit": rec})
}

func (s *Server) handleRollbackGit(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "git_deploys", id) {
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Version == "" {
		writeJSON(w, 400, map[string]string{"error": "missing version"})
		return
	}
	var domain string
	if s.store.Reader.QueryRowContext(r.Context(), "SELECT domain_id FROM git_deploys WHERE id=?", id).Scan(&domain) != nil {
		writeJSON(w, 404, map[string]string{"error": "unknown deployment"})
		return
	}
	if _, ok := s.requireAuthorizedDomainID(w, r, domain); !ok {
		return
	}
	if err := s.hostingSvc.RollbackGit(r.Context(), id, req.Version); err != nil {
		writeJSON(w, 409, map[string]string{"error": "release unavailable or files changed"})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "git.rollback", id, r.RemoteAddr, "")
	writeJSON(w, 200, map[string]bool{"ok": true})
}
