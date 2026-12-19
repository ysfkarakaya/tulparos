package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

// --- Packages & Users & Webhooks CRUD ---

func (s *Server) handleUpdatePackage(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	var req core.Package
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	pkg, err := s.coreSvc.UpdatePackage(r.Context(), &ac.User, id, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "package.updated", pkg.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"package": pkg})
}

func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if err := s.coreSvc.DeletePackage(r.Context(), &ac.User, id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "package.deleted", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	var req struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		Role      string `json:"role"`
		PackageID string `json:"package_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	u, err := s.coreSvc.UpdateUser(r.Context(), &ac.User, id, req.Email, req.Password, req.Role, req.PackageID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "user.updated", u.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	targetUser, _ := s.coreSvc.GetUserByID(r.Context(), id)
	if err := s.coreSvc.DeleteUser(r.Context(), &ac.User, id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.cleanupTenantOSUser(r.Context(), targetUser)
	if err := s.flushDomainCleanup(r.Context(), id); err != nil {
		writeJSON(w, 502, map[string]string{"error": "account removed, service cleanup pending"})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "user.deleted", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	var req struct {
		Name    string `json:"name"`
		URL     string `json:"url"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.coreSvc.UpdateWebhook(r.Context(), ac.User.ID, id, req.Name, req.URL, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "webhook.updated", req.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// --- Hosting Modules (DNS, Mail, DB, SFTP, Cron) Update Handlers ---

func (s *Server) handleUpdateDNS(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "dns_records", id) {
		return
	}
	var req modules.DNSRecord
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateDNSRecord(r.Context(), id, req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if domID := s.hostingSvc.DomainIDForDNSRecord(r.Context(), id); domID != "" {
		if d, err := s.coreSvc.GetDomain(r.Context(), domID); err == nil && d != nil {
			_ = s.hostingSvc.SyncDomainZoneFile(r.Context(), s.cfg.DataDir, d)
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "dns.updated", req.RecordType+" "+req.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateMailbox(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	var req struct {
		QuotaMB     int    `json:"quota_mb"`
		HourlyLimit int    `json:"hourly_limit"`
		ForwardTo   string `json:"forward_to"`
		Password    string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateMailbox(r.Context(), id, req.QuotaMB, req.HourlyLimit, req.ForwardTo, req.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "mailbox.updated", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateDatabase(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	var req struct {
		DomainID     *string `json:"domain_id"`
		RemoteAccess *bool   `json:"remote_access"`
		Password     string  `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if req.DomainID != nil {
		if _, ok := s.requireAuthorizedDomainID(w, r, *req.DomainID); !ok {
			return
		}
	}
	if err := s.hostingSvc.UpdateDatabaseRecord(r.Context(), id, req.DomainID, req.RemoteAccess, req.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "database.updated", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateSFTP(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "sftp_accounts", id) {
		return
	}
	var req struct {
		QuotaMB  int    `json:"quota_mb"`
		ReadOnly bool   `json:"read_only"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateSFTPAccount(r.Context(), id, req.QuotaMB, req.ReadOnly, req.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "sftp.updated", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateCron(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "cron_jobs", id) {
		return
	}
	var req struct {
		Name     string `json:"name"`
		Schedule string `json:"schedule"`
		Command  string `json:"command"`
		Enabled  bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateCronJob(r.Context(), id, req.Name, req.Schedule, req.Command, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "cron.updated", req.Name, extractClientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// --- Faz 5 Ecosystem Update / Delete Handlers ---

func (s *Server) handleUpdateTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "tunnels", id) {
		return
	}
	var req struct {
		Name           string `json:"name"`
		PublicHostname string `json:"public_hostname"`
		LocalTarget    string `json:"local_target"`
		Token          string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateTunnel(r.Context(), id, req.Name, req.PublicHostname, req.LocalTarget, req.Token); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "tunnel.updated", req.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateGitDeploy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "git_deploys", id) {
		return
	}
	var req struct {
		RepoURL  string `json:"repo_url"`
		Branch   string `json:"branch"`
		BuildCmd string `json:"build_cmd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateGitDeploy(r.Context(), id, req.RepoURL, req.Branch, req.BuildCmd); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "git.updated", id, extractClientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateAlertChannel(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "alert_channels", id) {
		return
	}
	var req struct {
		Name    string `json:"name"`
		Target  string `json:"target"`
		Events  string `json:"events"`
		Secret  string `json:"secret"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateAlertChannel(r.Context(), id, req.Name, req.Target, req.Events, req.Secret, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "alert.updated", req.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.UpdateRemoteNode(r.Context(), id, req.Name, req.Host, req.Port); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "node.updated", req.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleDeleteMigration(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "migration_jobs", id) {
		return
	}
	if err := s.hostingSvc.DeleteMigration(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
