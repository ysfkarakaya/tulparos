package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
)

const wmSessionCookieName = "tulpar_wm_session"

type wmSessionCtxKey struct{}

type wmSession struct {
	MailboxID string `json:"m"`
	Address   string `json:"a"`
	DomainID  string `json:"d"`
	PassRev   string `json:"r"`
	IMAPPass  string `json:"p,omitempty"`
	Expiry    int64  `json:"e"`
}

type wmSSOEntry struct {
	MailboxID string
	ExpiresAt time.Time
}

var (
	wmSSOMu     sync.Mutex
	wmSSOTokens = map[string]wmSSOEntry{}
)

func createWMSSOToken(mailboxID string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	now := time.Now()
	wmSSOMu.Lock()
	for k, v := range wmSSOTokens {
		if now.After(v.ExpiresAt) {
			delete(wmSSOTokens, k)
		}
	}
	wmSSOTokens[tok] = wmSSOEntry{
		MailboxID: mailboxID,
		ExpiresAt: now.Add(60 * time.Second),
	}
	wmSSOMu.Unlock()
	return tok
}

func consumeWMSSOToken(tok string) (string, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return "", false
	}
	wmSSOMu.Lock()
	entry, ok := wmSSOTokens[tok]
	delete(wmSSOTokens, tok)
	wmSSOMu.Unlock()
	if !ok || time.Now().After(entry.ExpiresAt) {
		return "", false
	}
	return entry.MailboxID, true
}

func (s *Server) setWMSessionCookie(w http.ResponseWriter, r *http.Request, sess wmSession) error {
	raw, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	enc, err := s.vault.Encrypt(string(raw))
	if err != nil {
		return err
	}
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     wmSessionCookieName,
		Value:    enc,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS,
		MaxAge:   8 * 3600,
	})
	return nil
}

func clearWMSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     wmSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) readWMSession(r *http.Request) (*wmSession, bool) {
	c, err := r.Cookie(wmSessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil, false
	}
	dec, err := s.vault.Decrypt(c.Value)
	if err != nil {
		return nil, false
	}
	var sess wmSession
	if json.Unmarshal([]byte(dec), &sess) != nil || sess.MailboxID == "" || sess.Expiry <= time.Now().Unix() {
		return nil, false
	}
	// Verify mailbox is still active and password revision matches (instant revocation on password change/delete!)
	var addr, domID, passHash string
	if err := s.store.Reader.QueryRowContext(r.Context(),
		`SELECT address, domain_id, password_hash FROM mailboxes WHERE id = ? AND status = 'active'`,
		sess.MailboxID,
	).Scan(&addr, &domID, &passHash); err != nil {
		return nil, false
	}
	if passHash != sess.PassRev {
		return nil, false
	}
	sess.Address = addr
	sess.DomainID = domID
	return &sess, true
}

func (s *Server) requireWMSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.readWMSession(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "webmail_auth_required"})
			return
		}
		if !isSameOriginCSRFAllowed(r, s.cfg.Dev) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "CSRF origin validation failed"})
			return
		}
		ctx := context.WithValue(r.Context(), wmSessionCtxKey{}, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func getWMSession(r *http.Request) *wmSession {
	v, _ := r.Context().Value(wmSessionCtxKey{}).(*wmSession)
	return v
}

// --- Panel-Side Single-Use SSO Launcher (opens /webmail in a new tab without retyping password) ---

func (s *Server) handleCreateWebmailSSO(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	address, _, _, _, _, err := s.getMailboxMeta(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mailbox not found or inactive"})
		return
	}
	tok := createWMSSOToken(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"url":        "/webmail?sso=" + tok,
		"direct_url": "/webmail",
		"address":    address,
	})
}

// --- Public Standalone Webmail Auth Endpoints (ZERO panel credentials required!) ---

func (s *Server) handleWMClientMe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	brandName, brandAccent := "TulparOS", "#0ea5e9"
	var rawBrand string
	if err := s.store.Reader.QueryRowContext(r.Context(), `SELECT COALESCE(branding_json,'') FROM users WHERE role='admin' ORDER BY created_at ASC LIMIT 1`).Scan(&rawBrand); err == nil && rawBrand != "" {
		var b struct {
			BrandName   string `json:"brand_name"`
			AccentColor string `json:"accent_color"`
		}
		if json.Unmarshal([]byte(rawBrand), &b) == nil {
			if b.BrandName != "" {
				brandName = b.BrandName
			}
			if b.AccentColor != "" {
				brandAccent = b.AccentColor
			}
		}
	}

	sess, ok := s.readWMSession(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"brand":         map[string]string{"name": brandName, "accent": brandAccent},
			"transport":     s.activeWebmailTransport(cfg),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"mailbox":       map[string]string{"id": sess.MailboxID, "address": sess.Address},
		"brand":         map[string]string{"name": brandName, "accent": brandAccent},
		"transport":     s.activeWebmailTransport(cfg),
	})
}

func (s *Server) handleWMClientLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid login payload"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" || len(req.Password) > 1024 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email and password are required"})
		return
	}

	bfKey := "wm-login:" + email + ":" + extractClientIP(r)
	if blocked, _ := s.bfGuard.Check(bfKey); blocked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "locked"})
		return
	}

	var id, addr, domID, passHash string
	err := s.store.Reader.QueryRowContext(r.Context(),
		`SELECT id, address, domain_id, password_hash FROM mailboxes WHERE lower(address) = ? AND status = 'active'`,
		email,
	).Scan(&id, &addr, &domID, &passHash)
	if err != nil || !auth.VerifyPassword(req.Password, passHash) {
		s.bfGuard.RecordFailure(bfKey)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login"})
		return
	}

	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	imapPass := ""
	if s.activeWebmailTransport(cfg) == "imap" {
		imapCfg := webmail.IMAPConfig{
			IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
			SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
		}
		if err := webmail.VerifyIMAPLogin(imapCfg, addr, req.Password); err != nil {
			s.bfGuard.RecordFailure(bfKey)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login"})
			return
		}
		imapPass = req.Password
	}

	s.bfGuard.Reset(bfKey)
	sess := wmSession{
		MailboxID: id,
		Address:   addr,
		DomainID:  domID,
		PassRev:   passHash,
		IMAPPass:  imapPass,
		Expiry:    time.Now().Add(8 * time.Hour).Unix(),
	}
	if err := s.setWMSessionCookie(w, r, sess); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session failed"})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), addr, "", "webmail.standalone.login", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"mailbox":       map[string]string{"id": id, "address": addr},
	})
}

func (s *Server) handleWMClientSSOExchange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req struct {
		Token string `json:"token"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid sso payload"})
		return
	}
	mailboxID, ok := consumeWMSSOToken(req.Token)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "expired"})
		return
	}
	var addr, domID, passHash string
	if err := s.store.Reader.QueryRowContext(r.Context(),
		`SELECT address, domain_id, password_hash FROM mailboxes WHERE id = ? AND status = 'active'`,
		mailboxID,
	).Scan(&addr, &domID, &passHash); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "inactive"})
		return
	}
	sess := wmSession{
		MailboxID: mailboxID,
		Address:   addr,
		DomainID:  domID,
		PassRev:   passHash,
		Expiry:    time.Now().Add(8 * time.Hour).Unix(),
	}
	if err := s.setWMSessionCookie(w, r, sess); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"mailbox":       map[string]string{"id": mailboxID, "address": addr},
	})
}

func (s *Server) handleWMClientLogout(w http.ResponseWriter, _ *http.Request) {
	clearWMSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// --- Standalone Mailbox-Scoped Endpoints (STRICTLY isolated to sess.MailboxID!) ---

func (s *Server) handleWMClientIMAPUnlock(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	var req struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req) != nil || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password required"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	imapCfg := webmail.IMAPConfig{
		IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
		SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
	}
	if err := webmail.VerifyIMAPLogin(imapCfg, sess.Address, req.Password); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login"})
		return
	}
	updated := *sess
	updated.IMAPPass = req.Password
	_ = s.setWMSessionCookie(w, r, updated)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleWMClientState(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	address, _, quotaMB, usedMB, hourlyLimit, err := s.getMailboxMeta(r.Context(), sess.MailboxID)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "inactive"})
		return
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	transport := s.activeWebmailTransport(cfg)
	store := s.webmailStore()

	var folders []webmail.ProFolder
	needsPassword := false
	if transport == "imap" {
		if sess.IMAPPass == "" {
			needsPassword = true
		} else {
			imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
			if list, lErr := webmail.IMAPListFolders(imapCfg, address, sess.IMAPPass); lErr == nil {
				folders = list
			} else {
				needsPassword = true
			}
		}
	}
	if folders == nil && !needsPassword {
		folders, _ = store.ListFolders(r.Context(), sess.MailboxID, address)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mailbox": map[string]any{
			"id":           sess.MailboxID,
			"address":      address,
			"quota_mb":     quotaMB,
			"used_mb":      usedMB,
			"hourly_limit": hourlyLimit,
		},
		"siblings":       []any{}, // Strictly isolated: standalone mailbox user sees ONLY their own mailbox!
		"transport":      transport,
		"needs_password": needsPassword,
		"folders":        folders,
		"prefs":          store.GetPrefs(r.Context(), sess.MailboxID),
		"engines":        webmail.ListEngines(s.cfg.DataDir, cfg.Provider),
		"webmail_config": cfg,
	})
}

func (s *Server) handleWMClientCreateFolder(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	var req struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
		return
	}
	folder, err := s.webmailStore().CreateFolder(r.Context(), sess.MailboxID, req.Name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"folder": folder})
}

func (s *Server) handleWMClientDeleteFolder(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	slug := chi.URLParam(r, "slug")
	if err := s.webmailStore().DeleteFolder(r.Context(), sess.MailboxID, slug); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleWMClientListMessages(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if s.activeWebmailTransport(cfg) == "imap" {
		if sess.IMAPPass == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "imap_auth_required"})
			return
		}
		imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
		msgs, iErr := webmail.IMAPListMessages(imapCfg, sess.Address, sess.IMAPPass, folder, query, 40)
		if iErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": iErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "total": len(msgs), "page": 1, "page_size": 40})
		return
	}
	store := s.webmailStore()
	store.EnsureSeeded(r.Context(), sess.MailboxID, sess.Address)
	msgs, total, err := store.ListMessages(r.Context(), sess.MailboxID, folder, filter, query, page, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "total": total, "page": page, "page_size": 30})
}

func (s *Server) handleWMClientGetMessage(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	msgID := chi.URLParam(r, "msgId")
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	if s.activeWebmailTransport(cfg) == "imap" && strings.HasPrefix(msgID, "imap:") {
		if sess.IMAPPass == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "imap_auth_required"})
			return
		}
		parts := strings.SplitN(msgID, ":", 3)
		if len(parts) != 3 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid imap id"})
			return
		}
		uid, _ := strconv.ParseUint(parts[2], 10, 32)
		imapCfg := webmail.IMAPConfig{IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS}
		msg, iErr := webmail.IMAPReadMessage(imapCfg, sess.Address, sess.IMAPPass, parts[1], uint32(uid))
		if iErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": iErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"message": msg})
		return
	}
	msg, err := s.webmailStore().GetMessage(r.Context(), sess.MailboxID, msgID, true)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "message not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleWMClientDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	attID := chi.URLParam(r, "attId")
	fn, ct, diskPath, err := s.webmailStore().GetAttachmentPath(r.Context(), sess.MailboxID, attID)
	if err != nil || diskPath == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	cleanBase := filepath.Clean(filepath.Join(s.cfg.DataDir, "webmail_attachments", sess.MailboxID)) + string(os.PathSeparator)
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

func (s *Server) handleWMClientSend(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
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
	if !s.reserveSubmission(r.Context(), sess.MailboxID) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "hourly outbound mail limit reached"})
		return
	}
	store := s.webmailStore()
	prefs := store.GetPrefs(r.Context(), sess.MailboxID)
	payload := webmail.SendPayload{
		FromName: prefs.DisplayName, FromAddr: sess.Address, To: to, CC: cc, BCC: bcc,
		Subject: subject, TextBody: textBody, HTMLBody: htmlBody, InReplyTo: inReplyTo, Attachments: atts,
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
	if s.activeWebmailTransport(cfg) == "imap" && strings.TrimSpace(cfg.SMTPHost) != "" && sess.IMAPPass != "" {
		if sErr := webmail.SendViaSMTP(r.Context(), cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS, sess.Address, sess.IMAPPass, sess.Address, allRcpts, rawMIME); sErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SMTP gönderim hatası: " + sErr.Error()})
			return
		}
		deliveryMode = "smtp"
		deliveryNote = "SMTP sunucusu üzerinden gönderildi (" + cfg.SMTPHost + ")"
	}
	if deliveryMode == "local" {
		if rEnabled, rHost, rPort, rUser, rPass := s.hostingSvc.GetSMTPRelayCredentials(r.Context()); rEnabled && rHost != "" && rPort > 0 {
			if sErr := webmail.SendViaSMTP(r.Context(), rHost, rPort, rPort == 465, rUser, rPass, sess.Address, allRcpts, rawMIME); sErr == nil {
				deliveryMode = "smtp-relay"
				deliveryNote = "SMTP Relay üzerinden gönderildi (" + rHost + ")"
			} else {
				_, _ = s.hostingSvc.EnqueueMail(r.Context(), sess.DomainID, sess.Address, strings.Join(to, ", "), subject)
				deliveryNote = "SMTP Relay başarısız, kuyruğa alındı: " + sErr.Error()
			}
		}
	}
	rawHeaders := fmt.Sprintf("Message-ID: %s\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		msgIDHeader, sess.Address, strings.Join(to, ", "), subject, time.Now().UTC().Format(time.RFC1123Z))
	sentMsg, err := store.StoreMessage(r.Context(), sess.MailboxID, "sent", payload, true, false, rawHeaders)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if draftID != "" {
		store.DeleteDraft(r.Context(), sess.MailboxID, draftID)
	}
	localDelivered := store.DeliverLocalCopy(r.Context(), payload, rawHeaders)
	if deliveryMode == "local" {
		if localDelivered > 0 {
			deliveryNote = fmt.Sprintf("Yerel posta kutusuna anında teslim edildi (%d alıcı)", localDelivered)
		} else {
			_, _ = s.hostingSvc.EnqueueMail(r.Context(), sess.DomainID, sess.Address, strings.Join(to, ", "), subject)
			deliveryNote = "Gönderilenlere kaydedildi ve dış teslimat için mail kuyruğuna eklendi"
		}
	}
	s.coreSvc.RecordAudit(r.Context(), sess.Address, "", "webmail.standalone.sent", sess.MailboxID, r.RemoteAddr, deliveryMode)
	writeJSON(w, http.StatusOK, map[string]any{"message": sentMsg, "delivery_mode": deliveryMode, "detail": deliveryNote})
}

func (s *Server) handleWMClientSaveDraft(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	to, cc, bcc, subject, textBody, htmlBody, inReplyTo, draftID, atts, err := parseProSendRequest(w, r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	store := s.webmailStore()
	if draftID != "" {
		store.DeleteDraft(r.Context(), sess.MailboxID, draftID)
	}
	prefs := store.GetPrefs(r.Context(), sess.MailboxID)
	msg, err := store.StoreMessage(r.Context(), sess.MailboxID, "drafts", webmail.SendPayload{
		FromName: prefs.DisplayName, FromAddr: sess.Address, To: to, CC: cc, BCC: bcc,
		Subject: subject, TextBody: textBody, HTMLBody: htmlBody, InReplyTo: inReplyTo, Attachments: atts,
	}, true, true, "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": msg})
}

func (s *Server) handleWMClientBulk(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	var req struct {
		Action       string   `json:"action"`
		IDs          []string `json:"ids"`
		TargetFolder string   `json:"target_folder"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid bulk payload"})
		return
	}
	n, err := s.webmailStore().BulkAction(r.Context(), sess.MailboxID, req.Action, req.IDs, req.TargetFolder)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected": n})
}

func (s *Server) handleWMClientListContacts(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	list, err := s.webmailStore().ListContacts(r.Context(), sess.MailboxID, r.URL.Query().Get("q"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contacts": list})
}

func (s *Server) handleWMClientUpsertContact(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	var c webmail.Contact
	if json.NewDecoder(r.Body).Decode(&c) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid contact payload"})
		return
	}
	saved, err := s.webmailStore().UpsertContact(r.Context(), sess.MailboxID, c)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contact": saved})
}

func (s *Server) handleWMClientDeleteContact(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	contactID := chi.URLParam(r, "contactId")
	if err := s.webmailStore().DeleteContact(r.Context(), sess.MailboxID, contactID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleWMClientGetPrefs(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	writeJSON(w, http.StatusOK, map[string]any{"prefs": s.webmailStore().GetPrefs(r.Context(), sess.MailboxID)})
}

func (s *Server) handleWMClientSavePrefs(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	var p webmail.Prefs
	if json.NewDecoder(r.Body).Decode(&p) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid prefs payload"})
		return
	}
	if err := s.webmailStore().SavePrefs(r.Context(), sess.MailboxID, p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prefs": s.webmailStore().GetPrefs(r.Context(), sess.MailboxID)})
}

func (s *Server) handleWMClientClientConfig(w http.ResponseWriter, r *http.Request) {
	sess := getWMSession(r)
	cfg := s.hostingSvc.GetWebmailConfig(r.Context())
	jmapOrigin := strings.TrimSpace(cfg.JMAPOrigin)
	if jmapOrigin == "" {
		jmapOrigin = strings.TrimSpace(os.Getenv("TULPAR_JMAP_ORIGIN"))
	}
	cc := webmail.BuildClientConfig(sess.Address, cfg.IMAPHost, cfg.IMAPPort, cfg.IMAPTLS, cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS, cfg.URL, jmapOrigin)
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
