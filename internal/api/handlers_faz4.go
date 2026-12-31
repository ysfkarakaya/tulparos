package api

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

// --- DNS ---

func (s *Server) handleListDNS(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	recs, err := s.hostingSvc.ListDNSRecords(r.Context(), d.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": recs})
}

func (s *Server) handleAddDNS(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req modules.DNSRecord
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid DNS record"})
		return
	}
	req.DomainID = d.ID
	rec, err := s.hostingSvc.AddDNSRecord(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_ = s.hostingSvc.SyncDomainZoneFile(r.Context(), s.cfg.DataDir, d)
	cfSynced := 0
	if cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context()); cfSt != nil && cfSt.Connected && cfSt.AutoDNSSync {
		if n, _, sErr := s.hostingSvc.PushDNSToCloudflare(r.Context(), d.ID, nil); sErr == nil {
			cfSynced = n
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "dns.record_added", d.Name+" "+rec.RecordType, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"record": rec, "cloudflare_synced": cfSynced})
}

func (s *Server) handleDeleteDNS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "dns_records", id) {
		return
	}
	domID := s.hostingSvc.DomainIDForDNSRecord(r.Context(), id)
	if err := s.hostingSvc.DeleteDNSRecord(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if domID != "" {
		if d, err := s.coreSvc.GetDomain(r.Context(), domID); err == nil && d != nil {
			_ = s.hostingSvc.SyncDomainZoneFile(r.Context(), s.cfg.DataDir, d)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func validTemplateIPv4(addr netip.Addr) bool {
	if !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	octets := addr.As4()
	shared := octets[0] == 100 && octets[1] >= 64 && octets[1] <= 127
	return octets[0] > 0 && octets[0] < 224 && !shared
}

func (s *Server) handleApplyDNSTemplate(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	_, latest := s.collector.Snapshot()
	// Older clients post without a body. Domain Hub lets administrators
	// supply the external IPv4 when the server is behind NAT.
	ip := latest.LocalIP
	if r.ContentLength != 0 {
		var req struct {
			Address *string `json:"ip_address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid DNS template"})
			return
		}
		if req.Address != nil {
			addr, err := netip.ParseAddr(strings.TrimSpace(*req.Address))
			if err != nil || !validTemplateIPv4(addr) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid DNS IPv4 address"})
				return
			}
			ip = addr.String()
		}
	}
	recs, err := s.hostingSvc.ApplyDefaultDNSTemplate(r.Context(), d, ip)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_ = s.hostingSvc.SyncDomainZoneFile(r.Context(), s.cfg.DataDir, d)
	cfSynced := 0
	if cfSt, _ := s.hostingSvc.GetCloudflareStatus(r.Context()); cfSt != nil && cfSt.Connected && cfSt.AutoDNSSync {
		if n, _, sErr := s.hostingSvc.PushDNSToCloudflare(r.Context(), d.ID, nil); sErr == nil {
			cfSynced = n
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "dns.template_applied", d.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"records": recs, "cloudflare_synced": cfSynced})
}

func (s *Server) handleExportBIND(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	zone, err := s.hostingSvc.ExportBINDZone(r.Context(), d)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"domain": d.Name, "zone": zone})
}

// --- Mail (Stalwart + DKIM/SPF/DMARC + SMTP Relay) ---

func (s *Server) handleListMailboxes(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	list, err := s.hostingSvc.ListMailboxes(r.Context(), d.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mailboxes": list})
}

func (s *Server) handleCreateMailbox(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		LocalPart   string `json:"local_part"`
		Password    string `json:"password"`
		QuotaMB     int    `json:"quota_mb"`
		HourlyLimit int    `json:"hourly_limit"`
		ForwardTo   string `json:"forward_to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	mb, err := s.hostingSvc.CreateMailbox(r.Context(), d, req.LocalPart, req.Password, req.QuotaMB, req.HourlyLimit, req.ForwardTo)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "mail.created", mb.Address, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"mailbox": mb})
}

func (s *Server) handleDeleteMailbox(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	if err := s.hostingSvc.DeleteMailbox(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleMailHealth(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.hostingSvc.MailHealthCheck(r.Context(), d))
}

func (s *Server) handleGetSMTPRelay(w http.ResponseWriter, r *http.Request) {
	cfg, _ := s.hostingSvc.GetSMTPRelay(r.Context())
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSaveSMTPRelay(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var cfg modules.SMTPRelayConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid relay payload"})
		return
	}
	if err := s.hostingSvc.SaveSMTPRelay(r.Context(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "mail.relay_updated", cfg.Host, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

// --- Databases (MariaDB / PostgreSQL / Valkey) ---

func (s *Server) handleListDatabases(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListDatabases(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	pma := s.currentPMAURL(r.Context())
	if pma != "" && !strings.HasPrefix(pma, "/") {
		pma, _ = normalizePMA(pma)
	}
	writeJSON(w, http.StatusOK, map[string]any{"databases": list, "phpmyadmin_url": pma})
}

func (s *Server) handleCreateDatabase(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		DomainID     string `json:"domain_id"`
		Engine       string `json:"engine"`
		DBName       string `json:"db_name"`
		DBUser       string `json:"db_user"`
		Password     string `json:"password"`
		RemoteAccess bool   `json:"remote_access"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, req.DomainID)
	if !ok {
		return
	}
	owner := ac.User.ID
	if dom != nil {
		owner = dom.UserID
	}
	created, err := s.hostingSvc.CreateDomainDatabase(r.Context(), owner, req.DomainID, req.Engine, req.DBName, req.DBUser, req.Password, req.RemoteAccess)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "database.created", created.Engine+":"+created.DBName, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"database": created})
}

func (s *Server) handleToggleDBRemote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	var req struct {
		RemoteAccess bool `json:"remote_access"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.hostingSvc.ToggleDatabaseRemote(r.Context(), id, req.RemoteAccess); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleDeleteDatabase(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "hosted_databases", id) {
		return
	}
	if err := s.hostingSvc.DeleteDatabase(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- SFTPGo Chroot ---

func (s *Server) handleListSFTP(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListSFTP(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": list})
}

func (s *Server) handleCreateSFTP(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		DomainID string `json:"domain_id"`
		Username string `json:"username"`
		Password string `json:"password"`
		QuotaMB  int    `json:"quota_mb"`
		ReadOnly bool   `json:"read_only"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, req.DomainID)
	if !ok {
		return
	}
	acc, err := s.hostingSvc.CreateSFTP(r.Context(), &ac.User, dom, req.Username, req.Password, req.QuotaMB, req.ReadOnly)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "sftp.created", acc.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"account": acc})
}

func (s *Server) handleDeleteSFTP(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "sftp_accounts", id) {
		return
	}
	if err := s.hostingSvc.DeleteSFTP(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Backups & Snapshots (Restic) ---

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	list, err := s.hostingSvc.ListBackups(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": list})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		DomainID string `json:"domain_id"`
		Target   string `json:"target"`
		Scope    string `json:"scope"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	dom, ok := s.requireAuthorizedDomainID(w, r, req.DomainID)
	if !ok {
		return
	}
	bk, err := s.hostingSvc.CreateBackup(r.Context(), &ac.User, dom, req.Target, req.Scope)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.hookBus.DoAction(r.Context(), "backup.completed", map[string]any{"id": bk.ID, "domain": bk.DomainName, "target": bk.Target})
	s.coreSvc.EmitWebhookEvent(r.Context(), "backup.created", bk)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "backup.created", bk.DomainName+" ("+bk.Scope+")", r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"backup": bk})
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "backups", id) {
		return
	}
	if err := s.hostingSvc.DeleteBackup(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Unified Firewall (Windows Defender / Linux UFW / Sandbox) ---

func (s *Server) handleListFirewall(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rules, err := s.adapter.ListFirewallRules(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": s.adapter.Mode(), "rules": rules})
}

func (s *Server) handleAddFirewall(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		Port     int    `json:"port"`
		Protocol string `json:"protocol"`
		Action   string `json:"action"`
		SourceIP string `json:"source_ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid firewall rule"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.EqualFold(name, "all") || len(name) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid firewall rule name"})
		return
	}
	for _, ch := range name {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.') {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rule name may only contain letters, digits, '-', '_', '.'"})
			return
		}
	}
	if !strings.HasPrefix(name, "TulparOS-") {
		name = "TulparOS-" + name
	}
	if req.Port < 1 || req.Port > 65535 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "port must be between 1 and 65535"})
		return
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "protocol must be tcp or udp"})
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "allow"
	}
	if action != "allow" && action != "deny" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be allow or deny"})
		return
	}
	srcIP := strings.TrimSpace(req.SourceIP)
	if srcIP != "" {
		if _, err := modules.ParseIPListCSV(srcIP); err != nil || strings.Contains(srcIP, ",") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "source_ip must be a single valid IP or CIDR"})
			return
		}
	}
	rule := osadapter.FirewallRule{
		Name:     name,
		Port:     req.Port,
		Protocol: proto,
		Action:   action,
		SourceIP: srcIP,
		Enabled:  true,
	}
	if err := s.adapter.AddFirewallRule(r.Context(), rule); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "firewall.rule_added", rule.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"rule": rule})
}

func (s *Server) handleDeleteFirewall(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	if !strings.HasPrefix(name, "TulparOS-") || strings.EqualFold(name, "all") || strings.ContainsAny(name, " \t\r\n") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only TulparOS-* firewall rules may be deleted via API"})
		return
	}
	if err := s.adapter.RemoveFirewallRule(r.Context(), name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "firewall.rule_removed", name, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Cron / Task Scheduler with Run Now & Execution History ---

func (s *Server) handleListCrons(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	list, err := s.hostingSvc.ListCrons(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"crons": list})
}

func (s *Server) handleCreateCron(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		Name     string `json:"name"`
		Schedule string `json:"schedule"`
		Command  string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	c, err := s.hostingSvc.CreateCron(r.Context(), &ac.User, req.Name, req.Schedule, req.Command)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "cron.created", c.Name, extractClientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"cron": c})
}

func (s *Server) handleRunCronNow(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "cron_jobs", id) {
		return
	}
	c, err := s.hostingSvc.RunCronNow(r.Context(), id, s.cfg.Sandbox)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "cron.run_now", c.Name, extractClientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"cron": c})
}

func (s *Server) handleDeleteCron(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "cron_jobs", id) {
		return
	}
	if err := s.hostingSvc.DeleteCron(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleCheckDKIM(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]string{"state": s.hostingSvc.CheckPublishedDKIM(r.Context(), d)})
}
