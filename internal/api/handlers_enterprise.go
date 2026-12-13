package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

// --- 1. 1-Click Backup Restore & Retention Policies ---

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	s.handleBackupSelection(w, r, false)
}
func (s *Server) handleInspectBackup(w http.ResponseWriter, r *http.Request) {
	s.handleBackupSelection(w, r, true)
}
func (s *Server) handleBackupSelection(w http.ResponseWriter, r *http.Request, inspect bool) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backups", id) {
		return
	}
	var req *struct {
		DomainID string `json:"domain_id"`
		modules.RestoreOptions
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req == nil || dec.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "invalid restore request"})
		return
	}

	// Fall back to backup's recorded domain_id if omitted
	domID := strings.TrimSpace(req.DomainID)
	if domID == "" {
		_ = s.store.Reader.QueryRowContext(r.Context(), `SELECT COALESCE(domain_id,'') FROM backups WHERE id = ?`, id).Scan(&domID)
	}
	if domID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target domain_id is required to restore backup"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, domID)
	if !ok || dom == nil {
		return
	}
	if inspect {
		entries, err := s.hostingSvc.InspectBackup(r.Context(), id, dom)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"entries": entries})
		return
	}
	res, err := s.hostingSvc.RestoreSelection(r.Context(), &ac.User, id, dom, req.RestoreOptions)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "backup.restored", dom.Name, r.RemoteAddr, id)
	writeJSON(w, http.StatusOK, map[string]any{"restore": res})
}

func (s *Server) handleListBackupPolicies(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListBackupPolicies(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": list, "timezone": time.Now().Format("MST -07:00")})
}

func (s *Server) handleCreateBackupPolicy(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		DomainID       string `json:"domain_id"`
		ScheduleCron   string `json:"schedule_cron"`
		Scope          string `json:"scope"`
		Target         string `json:"target"`
		RetentionCount int    `json:"retention_count"`
		Enabled        *bool  `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid backup policy payload"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, req.DomainID)
	if !ok {
		return
	}
	en := req.Enabled == nil || *req.Enabled
	pol, err := s.hostingSvc.SaveBackupPolicy(r.Context(), &ac.User, dom, req.ScheduleCron, req.Scope, req.Target, req.RetentionCount, en)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"policy": pol})
}

func (s *Server) handleDeleteBackupPolicy(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backup_policies", id) {
		return
	}
	if err := s.hostingSvc.DeleteBackupPolicy(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 2. Domain Uptime & SSL Monitor + Live Analytics ---

func (s *Server) handleListDomainMonitors(w http.ResponseWriter, r *http.Request) {
	domains, err := s.coreSvc.ListDomains(r.Context(), &getAuth(r).User)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "cannot list domains"})
		return
	}
	all := s.hostingSvc.ListDomainMonitors(r.Context())
	visible := map[string]modules.DomainMonitorStatus{}
	for _, domain := range domains {
		if st, ok := all[domain.ID]; ok {
			visible[domain.ID] = st
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitors": visible})
}

func (s *Server) handleGetDomainMonitor(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	st, err := s.hostingSvc.GetDomainMonitor(r.Context(), d)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitor": st, "sandbox": s.cfg.Sandbox})
}

func (s *Server) handleCheckDomainMonitor(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		CheckURL string `json:"check_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	st, err := s.hostingSvc.CheckDomainHealth(r.Context(), d, req.CheckURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitor": st, "sandbox": s.cfg.Sandbox})
}

func (s *Server) handleDomainAnalytics(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var sum webstack.DomainAnalyticsSummary
	if s.siteRouter != nil {
		sum = s.siteRouter.DomainAnalytics(d.Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{"analytics": sum})
}

// --- 3. Built-in SQL Database Explorer ---

func (s *Server) handleDatabaseTables(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	res, err := s.hostingSvc.ListDatabaseTables(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) handleDatabaseQuery(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid SQL payload"})
		return
	}
	res, err := s.hostingSvc.RunDatabaseQuery(r.Context(), id, req.Query)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

func (s *Server) handleDatabaseExport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	sqlOut, dbName, err := s.hostingSvc.ExportDatabaseSQL(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/sql; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.sql"`, dbName))
	_, _ = w.Write([]byte(sqlOut))
}

func (s *Server) handleDatabaseImport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	var req struct {
		SQL string `json:"sql"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid SQL import payload"})
		return
	}
	if err := s.hostingSvc.ImportDatabaseSQL(r.Context(), id, req.SQL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "imported"})
}

// --- 4. Built-in Node.js / Python App Process Manager (PM2-Style) ---

func (s *Server) handleListAppProcesses(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	domID := strings.TrimSpace(r.URL.Query().Get("domain_id"))
	if domID != "" {
		if _, ok := s.requireAuthorizedDomainID(w, r, domID); !ok {
			return
		}
	}
	list, err := s.hostingSvc.ListAppProcesses(r.Context(), &ac.User, domID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processes": list})
}

func (s *Server) handleCreateAppProcess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		modules.AppProcess
		BindProxy bool `json:"bind_proxy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid app process payload"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, req.DomainID)
	if !ok || dom == nil {
		if ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "domain_id is required"})
		}
		return
	}
	proc, err := s.hostingSvc.CreateAppProcess(r.Context(), &ac.User, dom, req.AppProcess)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.BindProxy {
		upd := *dom
		upd.RuntimeType = proc.Runtime
		if upd.RuntimeType != "node" && upd.RuntimeType != "python" {
			upd.RuntimeType = "proxy"
		}
		upd.ProxyTarget = fmt.Sprintf("http://127.0.0.1:%d", proc.Port)
		if updated, uErr := s.coreSvc.UpdateDomain(r.Context(), dom.ID, upd); uErr == nil {
			_, _ = s.syncDomainCaddy(r.Context(), updated)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"process": proc})
}

func (s *Server) handleStartAppProcess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "app_processes", id) {
		return
	}
	proc, err := s.hostingSvc.StartAppProcess(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"process": proc})
}

func (s *Server) handleStopAppProcess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "app_processes", id) {
		return
	}
	s.hostingSvc.StopAppProcess(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

func (s *Server) handleAppProcessLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "app_processes", id) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": s.hostingSvc.GetAppProcessLogs(id)})
}

func (s *Server) handleDeleteAppProcess(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "app_processes", id) {
		return
	}
	if err := s.hostingSvc.DeleteAppProcess(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 5. Webmail Config & Test Email Sender ---

func (s *Server) handleGetWebmailConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"webmail": s.hostingSvc.GetWebmailConfig(r.Context()), "jmap": webmail.New(os.Getenv("TULPAR_JMAP_ORIGIN"), s.cfg.Sandbox) != nil})
}

func (s *Server) handleSaveWebmailConfig(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var cfg modules.WebmailConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid webmail config"})
		return
	}
	if err := s.hostingSvc.SaveWebmailConfig(r.Context(), cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// Auto-sync any installed Roundcube/SnappyMail configs with updated IMAP/SMTP endpoints
	mailCfg := webmail.EngineMailSettings{
		IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
		SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
		Domains: s.listAllDomainNames(r.Context()),
	}
	for _, eng := range []string{webmail.EngineRoundcube, webmail.EngineSnappyMail} {
		_ = webmail.ConfigureEngine(s.cfg.DataDir, eng, mailCfg)
	}
	writeJSON(w, http.StatusOK, map[string]any{"webmail": cfg})
}

func (s *Server) handleSendTestEmail(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid test email payload"})
		return
	}
	status, detail, err := s.hostingSvc.SendTestEmail(r.Context(), req.From, req.To)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": status, "error": detail})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "detail": detail})
}

// --- 6. Topbar Notifications Center ---

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	items, unread, err := s.hostingSvc.ListNotifications(r.Context(), ac.User.ID, 40)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": items, "unread": unread})
}

func (s *Server) handleReadNotification(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	_ = s.hostingSvc.MarkNotificationRead(r.Context(), ac.User.ID, id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "read"})
}

func (s *Server) handleReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	_ = s.hostingSvc.MarkAllNotificationsRead(r.Context(), ac.User.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "all_read"})
}

func (s *Server) handleDeleteNotification(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	_ = s.hostingSvc.DeleteNotification(r.Context(), ac.User.ID, id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 7. 1-Click App Catalog ---

func (s *Server) handleListAppCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"catalog": modules.ListAppCatalog()})
}

func (s *Server) handleInstallCatalogApp(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		AppID string `json:"app_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid app install payload"})
		return
	}
	res, err := s.hostingSvc.InstallCatalogApp(r.Context(), &ac.User, d, req.AppID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// Apply subpath or proxy_target automatically onto domain record!
	upd := *d
	changed := false
	if res.Subpath != "" && upd.CustomRootSubpath != res.Subpath {
		upd.CustomRootSubpath = res.Subpath
		changed = true
	}
	if res.ProxyTarget != "" {
		upd.ProxyTarget = res.ProxyTarget
		if req.AppID == "nextjs" {
			upd.RuntimeType = "node"
		} else if req.AppID == "fastapi" {
			upd.RuntimeType = "python"
		} else {
			upd.RuntimeType = "proxy"
		}
		changed = true
	}
	if changed {
		if updated, uErr := s.coreSvc.UpdateDomain(r.Context(), d.ID, upd); uErr == nil {
			_, _ = s.syncDomainCaddy(r.Context(), updated)
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "app.installed", d.Name+":"+req.AppID, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"install": res})
}

// --- 8. Server Migration Pack (.tulparpack Export / Import — Admin Only) ---

func (s *Server) handleExportTulparPack(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passphrase required"})
		return
	}
	raw, summary, err := s.hostingSvc.ExportTulparPack(r.Context(), req.Passphrase)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.pack_exported", fmt.Sprintf("%d domains", summary.DomainsFound), r.RemoteAddr, "")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tulparos-%s.tulparpack"`, time.Now().Format("20060102-1504")))
	_, _ = w.Write(raw)
}

func (s *Server) handleImportTulparPack(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 25*1024*1024)
	if err := r.ParseMultipartForm(8 * 1024 * 1024); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart .tulparpack upload required"})
		return
	}
	passphrase := r.FormValue("passphrase")
	dryRun := r.FormValue("dry_run") == "1" || r.FormValue("dry_run") == "true"
	f, _, err := r.FormFile("pack")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pack file field is required"})
		return
	}
	raw, rErr := io.ReadAll(f)
	_ = f.Close()
	if rErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": rErr.Error()})
		return
	}
	summary, err := s.hostingSvc.ImportTulparPack(r.Context(), &ac.User, s.sitesBaseDir(), raw, passphrase, dryRun)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !dryRun {
		s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.pack_imported", fmt.Sprintf("%d domains", summary.DomainsApplied), r.RemoteAddr, "")
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary})
}

func readEnabled(w http.ResponseWriter, r *http.Request) *bool {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Enabled == nil {
		writeJSON(w, 400, map[string]string{"error": "enabled is required"})
		return nil
	}
	return req.Enabled
}
func (s *Server) handlePolicyEnabled(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backup_policies", id) {
		return
	}
	enabled := readEnabled(w, r)
	if enabled == nil {
		return
	}
	// Resuming starts a new scheduling window without replaying paused slots.
	res, err := s.store.Writer.ExecContext(r.Context(), `UPDATE backup_policies SET enabled=?,resumed_at=CASE WHEN enabled=0 AND ? THEN strftime('%Y-%m-%dT%H:%M:%SZ','now') ELSE resumed_at END WHERE id=?`, *enabled, *enabled, id)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "policy update failed"})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, 404, map[string]string{"error": "unknown policy"})
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": *enabled})
}
func (s *Server) handleMonitorEnabled(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	enabled := readEnabled(w, r)
	if enabled == nil {
		return
	}
	if err := s.hostingSvc.SetMonitorEnabled(r.Context(), d, *enabled); err != nil {
		writeJSON(w, 500, map[string]string{"error": "monitor update failed"})
		return
	}
	s.handleGetDomainMonitor(w, r)
}

func (s *Server) handleVerifyBackup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backups", id) {
		return
	}
	size, err := s.hostingSvc.VerifyBackup(r.Context(), id)
	if err != nil {
		writeJSON(w, 422, map[string]string{"error": "backup verification failed"})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "backup.verified", id, r.RemoteAddr, "")
	writeJSON(w, 200, map[string]any{"verified": true, "bytes": size})
}

func (s *Server) handleRehearseBackup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backups", id) {
		return
	}
	report, err := s.hostingSvc.RehearseBackup(r.Context(), id)
	if err != nil {
		writeJSON(w, 422, map[string]string{"error": "backup rehearsal failed"})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "backup.rehearsed", id, r.RemoteAddr, "")
	writeJSON(w, 200, report)
}
