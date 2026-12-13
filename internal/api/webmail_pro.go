package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
)

func (s *Server) webmailStore() *webmail.LocalStore {
	return webmail.NewLocalStore(s.store.Reader, s.store.Writer, s.cfg.DataDir)
}

func (s *Server) activeWebmailTransport(cfg modules.WebmailConfig) string {
	switch strings.ToLower(strings.TrimSpace(cfg.Transport)) {
	case "imap":
		if strings.TrimSpace(cfg.IMAPHost) != "" {
			return "imap"
		}
	case "jmap":
		origin := strings.TrimSpace(cfg.JMAPOrigin)
		if origin == "" {
			origin = strings.TrimSpace(os.Getenv("TULPAR_JMAP_ORIGIN"))
		}
		if webmail.New(origin, s.cfg.Sandbox) != nil {
			return "jmap"
		}
	case "local":
		return "local"
	}
	// auto mode: prefer configured IMAP if host set, otherwise local hybrid store
	if strings.TrimSpace(cfg.IMAPHost) != "" && cfg.Transport != "local" {
		return "imap"
	}
	return "local"
}

func (s *Server) listAllDomainNames(ctx context.Context) []string {
	rows, err := s.store.Reader.QueryContext(ctx, `SELECT name FROM domains ORDER BY name ASC`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil && name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (s *Server) getMailboxMeta(ctx context.Context, mailboxID string) (address, domainID string, quotaMB, usedMB, hourlyLimit int, err error) {
	err = s.store.Reader.QueryRowContext(ctx, `
		SELECT address, domain_id, quota_mb, used_mb, hourly_limit FROM mailboxes WHERE id = ? AND status = 'active'
	`, mailboxID).Scan(&address, &domainID, &quotaMB, &usedMB, &hourlyLimit)
	return
}

// --- 1. Open-Source Webmail Engine Manager (Roundcube / SnappyMail / Built-in) ---

func (s *Server) handleListWebmailEngines(w http.ResponseWriter, r *http.Request) {
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	engines := webmail.ListEngines(s.cfg.DataDir, cfg.Provider)
	jmapOrigin := strings.TrimSpace(cfg.JMAPOrigin)
	if jmapOrigin == "" {
		jmapOrigin = strings.TrimSpace(os.Getenv("TULPAR_JMAP_ORIGIN"))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"engines":          engines,
		"config":           cfg,
		"active_transport": s.activeWebmailTransport(cfg),
		"jmap_ready":       webmail.New(jmapOrigin, s.cfg.Sandbox) != nil,
	})
}

func (s *Server) handleInstallWebmailEngine(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	engineID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "engine")))
	if engineID != webmail.EngineRoundcube && engineID != webmail.EngineSnappyMail {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported webmail engine (use roundcube or snappymail)"})
		return
	}
	var req struct {
		Activate bool `json:"activate"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	mailCfg := webmail.EngineMailSettings{
		IMAPHost: cfg.IMAPHost,
		IMAPPort: cfg.IMAPPort,
		IMAPTLS:  cfg.IMAPTLS,
		SMTPHost: cfg.SMTPHost,
		SMTPPort: cfg.SMTPPort,
		SMTPTLS:  cfg.SMTPTLS,
		Domains:  s.listAllDomainNames(r.Context()),
	}

	jobID := s.hostingSvc.StartJob(r.Context(), "webmail.install", engineID, "Açık kaynak webmail motoru indiriliyor: "+engineID)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	meta, err := webmail.InstallEngine(ctx, s.cfg.DataDir, engineID, mailCfg, "")
	if err != nil {
		s.hostingSvc.FinishJob(context.Background(), jobID, "failed", err.Error(), nil)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.hostingSvc.FinishJob(context.Background(), jobID, "completed", fmt.Sprintf("%s v%s kuruldu (sha256: %s)", engineID, meta.Version, meta.SHA256[:12]), map[string]any{"version": meta.Version, "sha256": meta.SHA256})

	if req.Activate {
		cfg.Enabled = true
		cfg.Provider = engineID
		_ = s.hostingSvc.SaveWebmailConfig(r.Context(), cfg)
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "webmail.engine.installed", engineID, r.RemoteAddr, meta.Version)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "installed",
		"meta":    meta,
		"engines": webmail.ListEngines(s.cfg.DataDir, cfg.Provider),
		"config":  cfg,
	})
}

func (s *Server) handleUninstallWebmailEngine(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	engineID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "engine")))
	if engineID != webmail.EngineRoundcube && engineID != webmail.EngineSnappyMail {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot uninstall built-in engine"})
		return
	}
	if err := webmail.UninstallEngine(s.cfg.DataDir, engineID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if cfg.Provider == engineID {
		cfg.Provider = webmail.EngineBuiltin
		_ = s.hostingSvc.SaveWebmailConfig(r.Context(), cfg)
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "webmail.engine.uninstalled", engineID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "uninstalled",
		"engines": webmail.ListEngines(s.cfg.DataDir, cfg.Provider),
		"config":  cfg,
	})
}

func (s *Server) handleActivateWebmailEngine(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	engineID := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "engine")))
	if engineID != webmail.EngineBuiltin && engineID != webmail.EngineRoundcube && engineID != webmail.EngineSnappyMail {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid engine id"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if engineID != webmail.EngineBuiltin {
		engines := webmail.ListEngines(s.cfg.DataDir, cfg.Provider)
		foundInstalled := false
		for _, e := range engines {
			if e.ID == engineID && e.Installed {
				foundInstalled = true
			}
		}
		if !foundInstalled {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "engine must be installed before activation"})
			return
		}
		_ = webmail.ConfigureEngine(s.cfg.DataDir, engineID, webmail.EngineMailSettings{
			IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
			SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
			Domains: s.listAllDomainNames(r.Context()),
		})
	}
	cfg.Enabled = true
	cfg.Provider = engineID
	if err := s.hostingSvc.SaveWebmailConfig(r.Context(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "webmail.engine.activated", engineID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "activated",
		"engines": webmail.ListEngines(s.cfg.DataDir, cfg.Provider),
		"config":  cfg,
	})
}

// --- 2. Connect Devices / Client Auto-Config (.mobileconfig & autoconfig.xml) ---

func (s *Server) handleMailboxClientConfig(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	jmapOrigin := strings.TrimSpace(cfg.JMAPOrigin)
	if jmapOrigin == "" {
		jmapOrigin = strings.TrimSpace(os.Getenv("TULPAR_JMAP_ORIGIN"))
	}
	cc := webmail.BuildClientConfig(address, cfg.IMAPHost, cfg.IMAPPort, cfg.IMAPTLS, cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS, cfg.URL, jmapOrigin)

	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format"))) {
	case "mobileconfig":
		xmlDoc := webmail.RenderAppleMobileConfig(cc)
		safeFile := strings.ReplaceAll(cc.Email, "@", "_") + ".mobileconfig"
		w.Header().Set("Content-Type", "application/x-apple-aspen-config; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeFile))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write([]byte(xmlDoc))
		return
	case "autoconfig":
		xmlDoc := webmail.RenderThunderbirdAutoConfig(cc)
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="autoconfig-%s.xml"`, cc.Domain))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write([]byte(xmlDoc))
		return
	default:
		writeJSON(w, http.StatusOK, map[string]any{"client_config": cc})
	}
}

// --- 3. Pro Webmail Client Workspace Endpoints ---

func (s *Server) decodeIMAPSessionPassword(r *http.Request, mailboxID string) (string, bool) {
	tok := strings.TrimSpace(r.Header.Get("X-Webmail-Token"))
	if tok == "" {
		tok = strings.TrimSpace(r.URL.Query().Get("wm_token"))
	}
	if tok == "" {
		return "", false
	}
	raw, err := s.vault.Decrypt(tok)
	if err != nil {
		return "", false
	}
	var sess struct {
		UserID    string `json:"u"`
		MailboxID string `json:"m"`
		Password  string `json:"p"`
		Expiry    int64  `json:"e"`
	}
	ac := getAuth(r)
	if json.Unmarshal([]byte(raw), &sess) != nil || sess.Expiry <= time.Now().Unix() || sess.UserID != ac.User.ID || sess.MailboxID != mailboxID {
		return "", false
	}
	return sess.Password, true
}

func (s *Server) handleProWebmailSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox inactive or not found"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	transport := s.activeWebmailTransport(cfg)
	if transport != "imap" {
		writeJSON(w, http.StatusOK, map[string]any{"transport": transport, "authenticated": true})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req) != nil || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password is required for IMAP login"})
		return
	}
	key := "webmail-imap:" + id
	if blocked, _ := s.bfGuard.Check(key); blocked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many failed attempts, try again later"})
		return
	}
	imapCfg := webmail.IMAPConfig{
		IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
		SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
	}
	if err := webmail.VerifyIMAPLogin(imapCfg, address, req.Password); err != nil {
		s.bfGuard.RecordFailure(key)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "IMAP login failed: " + err.Error()})
		return
	}
	s.bfGuard.Reset(key)
	ac := getAuth(r)
	raw, _ := json.Marshal(map[string]any{
		"u": ac.User.ID, "m": id, "p": req.Password, "e": time.Now().Add(45 * time.Minute).Unix(),
	})
	tok, err := s.vault.Encrypt(string(raw))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session encrypt failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transport": "imap", "authenticated": true, "token": tok})
}

func (s *Server) handleProWebmailState(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, domainID, quotaMB, usedMB, hourlyLimit, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	transport := s.activeWebmailTransport(cfg)
	store := s.webmailStore()

	// Sibling mailboxes in the same domain (for quick mailbox switcher like Plesk/Roundcube)
	type sibling struct {
		ID      string `json:"id"`
		Address string `json:"address"`
	}
	siblings := []sibling{}
	if rows, err := s.store.Reader.QueryContext(r.Context(), `SELECT id, address FROM mailboxes WHERE domain_id = ? AND status = 'active' ORDER BY address ASC`, domainID); err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var sb sibling
			if rows.Scan(&sb.ID, &sb.Address) == nil {
				siblings = append(siblings, sb)
			}
		}
	}

	var folders []webmail.ProFolder
	needsPassword := false
	if transport == "imap" {
		pw, ok := s.decodeIMAPSessionPassword(r, id)
		if !ok {
			needsPassword = true
		} else {
			imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
			if list, lErr := webmail.IMAPListFolders(imapCfg, address, pw); lErr == nil {
				folders = list
			} else {
				needsPassword = true
			}
		}
	}
	if folders == nil && !needsPassword {
		folders, _ = store.ListFolders(r.Context(), id, address)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox": map[string]any{
			"id":           id,
			"address":      address,
			"quota_mb":     quotaMB,
			"used_mb":      usedMB,
			"hourly_limit": hourlyLimit,
		},
		"siblings":       siblings,
		"transport":      transport,
		"needs_password": needsPassword,
		"folders":        folders,
		"prefs":          store.GetPrefs(r.Context(), id),
		"engines":        webmail.ListEngines(s.cfg.DataDir, cfg.Provider),
		"webmail_config": cfg,
	})
}

func (s *Server) handleProWebmailCreateFolder(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
		return
	}
	folder, err := s.webmailStore().CreateFolder(r.Context(), id, req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"folder": folder})
}

func (s *Server) handleProWebmailDeleteFolder(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	slug := chi.URLParam(r, "slug")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	if err := s.webmailStore().DeleteFolder(r.Context(), id, slug); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleProWebmailListMessages(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		return
	}
	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if s.activeWebmailTransport(cfg) == "imap" {
		pw, ok := s.decodeIMAPSessionPassword(r, id)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "imap_auth_required"})
			return
		}
		imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
		msgs, iErr := webmail.IMAPListMessages(imapCfg, address, pw, folder, query, 40)
		if iErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": iErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "total": len(msgs), "page": 1, "page_size": 40})
		return
	}

	store := s.webmailStore()
	store.EnsureSeeded(r.Context(), id, address)
	msgs, total, err := store.ListMessages(r.Context(), id, folder, filter, query, page, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "total": total, "page": page, "page_size": 30})
}

func (s *Server) handleProWebmailGetMessage(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	msgID := chi.URLParam(r, "msgId")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if s.activeWebmailTransport(cfg) == "imap" && strings.HasPrefix(msgID, "imap:") {
		pw, ok := s.decodeIMAPSessionPassword(r, id)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "imap_auth_required"})
			return
		}
		parts := strings.SplitN(msgID, ":", 3)
		if len(parts) != 3 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid imap message id"})
			return
		}
		uid, _ := strconv.ParseUint(parts[2], 10, 32)
		imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
		msg, iErr := webmail.IMAPReadMessage(imapCfg, address, pw, parts[1], uint32(uid))
		if iErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": iErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"message": msg})
		return
	}

	msg, err := s.webmailStore().GetMessage(r.Context(), id, msgID, true)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "message not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleProWebmailDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	attID := chi.URLParam(r, "attId")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	fn, ct, diskPath, err := s.webmailStore().GetAttachmentPath(r.Context(), id, attID)
	if err != nil || diskPath == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	cleanBase := filepath.Clean(filepath.Join(s.cfg.DataDir, "webmail_attachments", id)) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(diskPath), cleanBase) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid attachment path"})
		return
	}
	data, err := os.ReadFile(diskPath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment file missing"})
		return
	}
	safeName := filepath.Base(strings.ReplaceAll(fn, `"`, ""))
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func parseEmailList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if a, err := mail.ParseAddress(p); err == nil && a.Address != "" {
			out = append(out, a.Address)
		}
	}
	return out
}

func parseProSendRequest(w http.ResponseWriter, r *http.Request) (to, cc, bcc []string, subject, textBody, htmlBody, inReplyTo, draftID string, atts []webmail.UploadAttachment, err error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<20) // 16 MiB total upload cap
		if err = r.ParseMultipartForm(12 << 20); err != nil {
			return
		}
		to = parseEmailList(r.FormValue("to"))
		cc = parseEmailList(r.FormValue("cc"))
		bcc = parseEmailList(r.FormValue("bcc"))
		subject = strings.TrimSpace(r.FormValue("subject"))
		textBody = r.FormValue("text_body")
		htmlBody = r.FormValue("html_body")
		inReplyTo = strings.TrimSpace(r.FormValue("in_reply_to"))
		draftID = strings.TrimSpace(r.FormValue("draft_id"))
		if r.MultipartForm != nil {
			for _, fh := range r.MultipartForm.File["attachments"] {
				if fh.Size > 10<<20 {
					err = fmt.Errorf("attachment %s exceeds 10 MiB limit", fh.Filename)
					return
				}
				f, openErr := fh.Open()
				if openErr != nil {
					continue
				}
				b, _ := io.ReadAll(io.LimitReader(f, 10<<20))
				_ = f.Close()
				atts = append(atts, webmail.UploadAttachment{
					Filename:    fh.Filename,
					ContentType: fh.Header.Get("Content-Type"),
					Data:        b,
				})
			}
		}
		return
	}

	var body struct {
		To        string `json:"to"`
		CC        string `json:"cc"`
		BCC       string `json:"bcc"`
		Subject   string `json:"subject"`
		TextBody  string `json:"text_body"`
		HTMLBody  string `json:"html_body"`
		InReplyTo string `json:"in_reply_to"`
		DraftID   string `json:"draft_id"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		return
	}
	to = parseEmailList(body.To)
	cc = parseEmailList(body.CC)
	bcc = parseEmailList(body.BCC)
	subject = strings.TrimSpace(body.Subject)
	textBody = body.TextBody
	htmlBody = body.HTMLBody
	inReplyTo = strings.TrimSpace(body.InReplyTo)
	draftID = strings.TrimSpace(body.DraftID)
	return
}

func (s *Server) handleProWebmailSend(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, domainID, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox inactive or not found"})
		return
	}
	to, cc, bcc, subject, textBody, htmlBody, inReplyTo, draftID, atts, err := parseProSendRequest(w, r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(to) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "valid recipient email address is required"})
		return
	}
	if subject == "" {
		subject = "(Konusuz)"
	}
	if !s.reserveSubmission(r.Context(), id) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "hourly outbound mail limit reached"})
		return
	}

	store := s.webmailStore()
	prefs := store.GetPrefs(r.Context(), id)
	payload := webmail.SendPayload{
		FromName:    prefs.DisplayName,
		FromAddr:    address,
		To:          to,
		CC:          cc,
		BCC:         bcc,
		Subject:     subject,
		TextBody:    textBody,
		HTMLBody:    htmlBody,
		InReplyTo:   inReplyTo,
		Attachments: atts,
	}
	rawMIME, msgIDHeader, err := webmail.BuildMIMEMessage(payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	allRcpts := append(append([]string{}, to...), cc...)
	allRcpts = append(allRcpts, bcc...)
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())

	deliveryMode := "local"
	var deliveryNote string

	// 1. Try configured SMTP server (when IMAP/SMTP session is active)
	if s.activeWebmailTransport(cfg) == "imap" && strings.TrimSpace(cfg.SMTPHost) != "" {
		if pw, ok := s.decodeIMAPSessionPassword(r, id); ok {
			if sErr := webmail.SendViaSMTP(r.Context(), cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS, address, pw, address, allRcpts, rawMIME); sErr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SMTP gönderim hatası: " + sErr.Error()})
				return
			}
			deliveryMode = "smtp"
			deliveryNote = "SMTP sunucusu üzerinden gönderildi (" + cfg.SMTPHost + ")"
		}
	}

	// 2. Otherwise try TulparOS global SMTP Relay if enabled
	if deliveryMode == "local" {
		if rEnabled, rHost, rPort, rUser, rPass := s.hostingSvc.GetSMTPRelayCredentials(r.Context()); rEnabled && rHost != "" && rPort > 0 {
			if sErr := webmail.SendViaSMTP(r.Context(), rHost, rPort, rPort == 465, rUser, rPass, address, allRcpts, rawMIME); sErr == nil {
				deliveryMode = "smtp-relay"
				deliveryNote = "SMTP Relay üzerinden gönderildi (" + rHost + ")"
			} else {
				_, _ = s.hostingSvc.EnqueueMail(r.Context(), domainID, address, strings.Join(to, ", "), subject)
				deliveryNote = "SMTP Relay başarısız, kuyruğa alındı: " + sErr.Error()
			}
		}
	}

	rawHeaders := fmt.Sprintf("Message-ID: %s\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		msgIDHeader, address, strings.Join(to, ", "), subject, time.Now().UTC().Format(time.RFC1123Z))

	// Store in sender's Sent folder & deliver copies to any local TulparOS recipient mailboxes
	sentMsg, err := store.StoreMessage(r.Context(), id, "sent", payload, true, false, rawHeaders)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if draftID != "" {
		store.DeleteDraft(r.Context(), id, draftID)
	}
	localDelivered := store.DeliverLocalCopy(r.Context(), payload, rawHeaders)
	if deliveryMode == "local" {
		if localDelivered > 0 {
			deliveryNote = fmt.Sprintf("Yerel posta kutusuna anında teslim edildi (%d alıcı)", localDelivered)
		} else {
			_, _ = s.hostingSvc.EnqueueMail(r.Context(), domainID, address, strings.Join(to, ", "), subject)
			deliveryNote = "Gönderilenlere kaydedildi ve dış teslimat için mail kuyruğuna eklendi"
		}
	}

	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "webmail.pro.sent", address, r.RemoteAddr, deliveryMode)
	writeJSON(w, http.StatusOK, map[string]any{
		"message":       sentMsg,
		"delivery_mode": deliveryMode,
		"detail":        deliveryNote,
	})
}

func (s *Server) handleProWebmailSaveDraft(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found"})
		return
	}
	to, cc, bcc, subject, textBody, htmlBody, inReplyTo, draftID, atts, err := parseProSendRequest(w, r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	store := s.webmailStore()
	if draftID != "" {
		store.DeleteDraft(r.Context(), id, draftID)
	}
	prefs := store.GetPrefs(r.Context(), id)
	msg, err := store.StoreMessage(r.Context(), id, "drafts", webmail.SendPayload{
		FromName: prefs.DisplayName, FromAddr: address, To: to, CC: cc, BCC: bcc,
		Subject: subject, TextBody: textBody, HTMLBody: htmlBody, InReplyTo: inReplyTo, Attachments: atts,
	}, true, true, "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": msg})
}

func (s *Server) handleProWebmailBulk(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	var req struct {
		Action       string   `json:"action"`
		IDs          []string `json:"ids"`
		TargetFolder string   `json:"target_folder"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid bulk payload"})
		return
	}
	n, err := s.webmailStore().BulkAction(r.Context(), id, req.Action, req.IDs, req.TargetFolder)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected": n})
}

func (s *Server) handleProWebmailListContacts(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	list, err := s.webmailStore().ListContacts(r.Context(), id, r.URL.Query().Get("q"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contacts": list})
}

func (s *Server) handleProWebmailUpsertContact(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	var c webmail.Contact
	if json.NewDecoder(r.Body).Decode(&c) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid contact payload"})
		return
	}
	saved, err := s.webmailStore().UpsertContact(r.Context(), id, c)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contact": saved})
}

func (s *Server) handleProWebmailDeleteContact(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	contactID := chi.URLParam(r, "contactId")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	if err := s.webmailStore().DeleteContact(r.Context(), id, contactID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleProWebmailGetPrefs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prefs": s.webmailStore().GetPrefs(r.Context(), id)})
}

func (s *Server) handleProWebmailSavePrefs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	var p webmail.Prefs
	if json.NewDecoder(r.Body).Decode(&p) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid prefs payload"})
		return
	}
	if err := s.webmailStore().SavePrefs(r.Context(), id, p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prefs": s.webmailStore().GetPrefs(r.Context(), id)})
}
