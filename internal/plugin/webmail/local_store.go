package webmail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Contact represents an address book entry for a mailbox.
type Contact struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Company   string `json:"company"`
	Phone     string `json:"phone"`
	Notes     string `json:"notes"`
	Favorite  bool   `json:"favorite"`
	CreatedAt string `json:"created_at"`
}

// MailFilterRule defines an automated inbox rule (like Sieve / Roundcube Filters).
type MailFilterRule struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Field    string `json:"field"`    // from | subject | body
	Contains string `json:"contains"` // case-insensitive substring
	Action   string `json:"action"`   // move | star | mark_read | trash
	Target   string `json:"target"`   // folder slug if Action == "move"
	Enabled  bool   `json:"enabled"`
}

// Prefs stores per-mailbox display name, HTML signature, auto-responder, and inbox filters.
type Prefs struct {
	DisplayName      string           `json:"display_name"`
	SignatureHTML    string           `json:"signature_html"`
	AutoReplyEnabled bool             `json:"auto_reply_enabled"`
	AutoReplySubject string           `json:"auto_reply_subject"`
	AutoReplyBody    string           `json:"auto_reply_body"`
	AutoReplyStart   string           `json:"auto_reply_start"`
	AutoReplyEnd     string           `json:"auto_reply_end"`
	Filters          []MailFilterRule `json:"filters"`
}

// LocalStore implements cPanel/Plesk-grade webmail storage backed by TulparOS SQLite + isolated attachment files.
type LocalStore struct {
	reader  *sql.DB
	writer  *sql.DB
	dataDir string
}

func NewLocalStore(reader, writer *sql.DB, dataDir string) *LocalStore {
	return &LocalStore{reader: reader, writer: writer, dataDir: dataDir}
}

var systemFolders = []struct {
	Slug string
	Name string
	Role string
}{
	{"inbox", "Gelen Kutusu", "inbox"},
	{"starred", "Yıldızlı", "starred"},
	{"sent", "Gönderilenler", "sent"},
	{"drafts", "Taslaklar", "drafts"},
	{"archive", "Arşiv", "archive"},
	{"junk", "Spam", "junk"},
	{"trash", "Çöp Kutusu", "trash"},
}

var slugCleanRe = regexp.MustCompile(`[^a-z0-9_-]+`)

// EnsureSeeded creates a welcome message for a brand-new mailbox if it has zero messages yet.
func (s *LocalStore) EnsureSeeded(ctx context.Context, mailboxID, address string) {
	var count int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM webmail_messages WHERE mailbox_id = ?`, mailboxID).Scan(&count); err != nil || count > 0 {
		return
	}
	parts := strings.SplitN(address, "@", 2)
	domain := "tulparos.local"
	if len(parts) == 2 && parts[1] != "" {
		domain = parts[1]
	}
	subject := "TulparOS Pro Webmail hesabınız hazır — " + address
	htmlBody := fmt.Sprintf(`<div style="font-family:Inter,system-ui,-apple-system,sans-serif;max-width:620px;line-height:1.6;color:#1e293b">
  <h2 style="margin:0 0 12px;color:#0ea5e9">TulparOS Pro Webmail'e Hoş Geldiniz</h2>
  <p><strong>%s</strong> posta kutunuz kullanıma hazır. Bu gelişmiş webmail arayüzünden:</p>
  <ul>
    <li>Zengin HTML düzenleyici, CC/BCC ve dosya ekleri ile e-posta gönderebilir,</li>
    <li>Klasörler, yıldızlama, arşiv, spam ve otomatik gelen kutusu kuralları oluşturabilir,</li>
    <li>Adres defterinizi, e-posta imzanızı ve otomatik tatil yanıtlayıcınızı yönetebilir,</li>
    <li>Dilerseniz yönetici panelinden <strong>Roundcube</strong> veya <strong>SnappyMail</strong> açık kaynak motorlarını tek tıkla kurup kullanabilirsiniz.</li>
  </ul>
  <p style="font-size:13px;color:#64748b;border-top:1px solid #e2e8f0;padding-top:10px;margin-top:18px">
    IMAP: <code>mail.%s:993 (SSL/TLS)</code> · SMTP: <code>mail.%s:465 (SSL/TLS)</code>
  </p>
</div>`, address, domain, domain)
	textBody := StripHTMLTags(htmlBody)
	snippet := makeSnippet(textBody)
	toJSON, _ := json.Marshal([]string{address})
	headers := fmt.Sprintf("From: TulparOS Posta <postmaster@%s>\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nX-Mailer: TulparOS Pro Webmail\r\n",
		domain, address, subject, time.Now().UTC().Format(time.RFC1123Z))

	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO webmail_messages
			(id, mailbox_id, folder, subject, from_name, from_addr, to_addrs, snippet, text_body, html_body, raw_headers, is_seen, size_bytes)
		VALUES (?, ?, 'inbox', ?, 'TulparOS Posta', ?, ?, ?, ?, ?, ?, 0, ?)
	`, uuid.NewString(), mailboxID, subject, "postmaster@"+domain, string(toJSON), snippet, textBody, htmlBody, headers, len(htmlBody)+len(textBody))
}

func (s *LocalStore) ListFolders(ctx context.Context, mailboxID, address string) ([]ProFolder, error) {
	s.EnsureSeeded(ctx, mailboxID, address)

	// Counts per folder
	counts := map[string][2]int{} // slug -> [total, unread]
	rows, err := s.reader.QueryContext(ctx, `
		SELECT folder, COUNT(1), SUM(CASE WHEN is_seen = 0 THEN 1 ELSE 0 END)
		FROM webmail_messages WHERE mailbox_id = ? GROUP BY folder
	`, mailboxID)
	if err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var f string
			var tot, unr int
			if rows.Scan(&f, &tot, &unr) == nil {
				counts[f] = [2]int{tot, unr}
			}
		}
	}
	var starredTot, starredUnr int
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(1), COALESCE(SUM(CASE WHEN is_seen = 0 THEN 1 ELSE 0 END), 0)
		FROM webmail_messages WHERE mailbox_id = ? AND is_starred = 1 AND folder != 'trash'
	`, mailboxID).Scan(&starredTot, &starredUnr)

	out := make([]ProFolder, 0, len(systemFolders)+4)
	for _, sf := range systemFolders {
		c := counts[sf.Slug]
		if sf.Slug == "starred" {
			c = [2]int{starredTot, starredUnr}
		}
		out = append(out, ProFolder{
			Slug:   sf.Slug,
			Name:   sf.Name,
			Role:   sf.Role,
			Total:  c[0],
			Unread: c[1],
		})
	}

	cRows, err := s.reader.QueryContext(ctx, `SELECT slug, name FROM webmail_folders WHERE mailbox_id = ? ORDER BY name ASC`, mailboxID)
	if err == nil {
		defer func() { _ = cRows.Close() }()
		for cRows.Next() {
			var slug, name string
			if cRows.Scan(&slug, &name) == nil {
				c := counts[slug]
				out = append(out, ProFolder{
					Slug:   slug,
					Name:   name,
					Role:   "custom",
					Total:  c[0],
					Unread: c[1],
				})
			}
		}
	}
	return out, nil
}

func (s *LocalStore) CreateFolder(ctx context.Context, mailboxID, name string) (*ProFolder, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 48 {
		return nil, errors.New("folder name must be 1-48 characters")
	}
	slug := strings.Trim(slugCleanRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		slug = "folder-" + uuid.NewString()[:6]
	}
	for _, sf := range systemFolders {
		if sf.Slug == slug {
			return nil, errors.New("reserved folder name")
		}
	}
	_, err := s.writer.ExecContext(ctx, `INSERT INTO webmail_folders (id, mailbox_id, slug, name, role) VALUES (?, ?, ?, ?, 'custom')`,
		uuid.NewString(), mailboxID, slug, name)
	if err != nil {
		return nil, errors.New("folder already exists")
	}
	return &ProFolder{Slug: slug, Name: name, Role: "custom"}, nil
}

func (s *LocalStore) DeleteFolder(ctx context.Context, mailboxID, slug string) error {
	for _, sf := range systemFolders {
		if sf.Slug == slug {
			return errors.New("system folders cannot be deleted")
		}
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET folder = 'archive' WHERE mailbox_id = ? AND folder = ?`, mailboxID, slug)
	_, err := s.writer.ExecContext(ctx, `DELETE FROM webmail_folders WHERE mailbox_id = ? AND slug = ?`, mailboxID, slug)
	return err
}

func (s *LocalStore) ListMessages(ctx context.Context, mailboxID, folder, filter, query string, page, pageSize int) ([]ProMessage, int, error) {
	if folder == "" {
		folder = "inbox"
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 30
	}
	where := []string{"mailbox_id = ?"}
	args := []any{mailboxID}
	if folder == "starred" {
		where = append(where, "is_starred = 1 AND folder != 'trash'")
	} else {
		where = append(where, "folder = ?")
		args = append(args, folder)
	}
	switch filter {
	case "unread":
		where = append(where, "is_seen = 0")
	case "starred":
		where = append(where, "is_starred = 1")
	case "attachments":
		where = append(where, "has_attachments = 1")
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		where = append(where, "(subject LIKE ? OR from_name LIKE ? OR from_addr LIKE ? OR to_addrs LIKE ? OR text_body LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	clause := strings.Join(where, " AND ")

	var total int
	_ = s.reader.QueryRowContext(ctx, "SELECT COUNT(1) FROM webmail_messages WHERE "+clause, args...).Scan(&total)

	offset := (page - 1) * pageSize
	qArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, folder, subject, from_name, from_addr, to_addrs, cc_addrs, reply_to, snippet,
		       is_seen, is_starred, is_draft, has_attachments, size_bytes, in_reply_to, received_at
		FROM webmail_messages
		WHERE `+clause+`
		ORDER BY received_at DESC, created_at DESC
		LIMIT ? OFFSET ?
	`, qArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	out := []ProMessage{}
	for rows.Next() {
		var m ProMessage
		var toRaw, ccRaw string
		var seen, starred, draft, hasAtt int
		if err := rows.Scan(&m.ID, &m.Folder, &m.Subject, &m.FromName, &m.FromAddr, &toRaw, &ccRaw, &m.ReplyTo, &m.Snippet,
			&seen, &starred, &draft, &hasAtt, &m.SizeBytes, &m.InReplyTo, &m.ReceivedAt); err == nil {
			_ = json.Unmarshal([]byte(toRaw), &m.To)
			_ = json.Unmarshal([]byte(ccRaw), &m.CC)
			m.IsSeen = seen == 1
			m.IsStarred = starred == 1
			m.IsDraft = draft == 1
			m.HasAttachments = hasAtt == 1
			out = append(out, m)
		}
	}
	return out, total, nil
}

func (s *LocalStore) GetMessage(ctx context.Context, mailboxID, msgID string, markSeen bool) (*ProMessage, error) {
	var m ProMessage
	var toRaw, ccRaw, bccRaw string
	var seen, starred, draft, hasAtt int
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, folder, subject, from_name, from_addr, to_addrs, cc_addrs, bcc_addrs, reply_to,
		       snippet, text_body, html_body, raw_headers, is_seen, is_starred, is_draft, has_attachments,
		       size_bytes, in_reply_to, received_at
		FROM webmail_messages WHERE id = ? AND mailbox_id = ?
	`, msgID, mailboxID).Scan(&m.ID, &m.Folder, &m.Subject, &m.FromName, &m.FromAddr, &toRaw, &ccRaw, &bccRaw, &m.ReplyTo,
		&m.Snippet, &m.TextBody, &m.HTMLBody, &m.RawHeaders, &seen, &starred, &draft, &hasAtt,
		&m.SizeBytes, &m.InReplyTo, &m.ReceivedAt)
	if err != nil {
		return nil, errors.New("message not found")
	}
	_ = json.Unmarshal([]byte(toRaw), &m.To)
	_ = json.Unmarshal([]byte(ccRaw), &m.CC)
	_ = json.Unmarshal([]byte(bccRaw), &m.BCC)
	m.IsSeen = seen == 1
	m.IsStarred = starred == 1
	m.IsDraft = draft == 1
	m.HasAttachments = hasAtt == 1

	if markSeen && !m.IsSeen {
		_, _ = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_seen = 1 WHERE id = ? AND mailbox_id = ?`, msgID, mailboxID)
		m.IsSeen = true
	}

	attRows, err := s.reader.QueryContext(ctx, `
		SELECT id, filename, content_type, size_bytes FROM webmail_attachments WHERE message_id = ? AND mailbox_id = ? ORDER BY created_at ASC
	`, msgID, mailboxID)
	if err == nil {
		defer func() { _ = attRows.Close() }()
		for attRows.Next() {
			var a ProAttachment
			if attRows.Scan(&a.ID, &a.Filename, &a.ContentType, &a.SizeBytes) == nil {
				m.Attachments = append(m.Attachments, a)
			}
		}
	}
	return &m, nil
}

func (s *LocalStore) GetAttachmentPath(ctx context.Context, mailboxID, attID string) (filename, contentType, diskPath string, err error) {
	err = s.reader.QueryRowContext(ctx, `
		SELECT filename, content_type, storage_path FROM webmail_attachments WHERE id = ? AND mailbox_id = ?
	`, attID, mailboxID).Scan(&filename, &contentType, &diskPath)
	return
}

func (s *LocalStore) StoreMessage(ctx context.Context, mailboxID, folder string, p SendPayload, isSeen, isDraft bool, rawHeaders string) (*ProMessage, error) {
	msgID := uuid.NewString()
	plain := p.TextBody
	if strings.TrimSpace(plain) == "" && strings.TrimSpace(p.HTMLBody) != "" {
		plain = StripHTMLTags(p.HTMLBody)
	}
	snippet := makeSnippet(plain)
	toJSON, _ := json.Marshal(p.To)
	ccJSON, _ := json.Marshal(p.CC)
	bccJSON, _ := json.Marshal(p.BCC)

	var totalSize int64 = int64(len(plain) + len(p.HTMLBody) + len(rawHeaders))
	for _, a := range p.Attachments {
		totalSize += int64(len(a.Data))
	}

	seenInt, draftInt, hasAttInt := 0, 0, 0
	if isSeen {
		seenInt = 1
	}
	if isDraft {
		draftInt = 1
	}
	if len(p.Attachments) > 0 {
		hasAttInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO webmail_messages
			(id, mailbox_id, folder, subject, from_name, from_addr, to_addrs, cc_addrs, bcc_addrs,
			 snippet, text_body, html_body, raw_headers, is_seen, is_draft, has_attachments, size_bytes, in_reply_to, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, msgID, mailboxID, folder, p.Subject, p.FromName, p.FromAddr, string(toJSON), string(ccJSON), string(bccJSON),
		snippet, plain, p.HTMLBody, rawHeaders, seenInt, draftInt, hasAttInt, totalSize, p.InReplyTo, now)
	if err != nil {
		return nil, err
	}

	var savedAtts []ProAttachment
	if len(p.Attachments) > 0 {
		attDir := filepath.Join(s.dataDir, "webmail_attachments", mailboxID)
		_ = os.MkdirAll(attDir, 0o750)
		for _, a := range p.Attachments {
			attID := uuid.NewString()
			safeName := filepath.Base(strings.TrimSpace(a.Filename))
			if safeName == "" || safeName == "." {
				safeName = "file.bin"
			}
			diskPath := filepath.Join(attDir, attID)
			if wErr := os.WriteFile(diskPath, a.Data, 0o640); wErr == nil {
				ct := a.ContentType
				if ct == "" {
					ct = "application/octet-stream"
				}
				_, _ = s.writer.ExecContext(ctx, `
					INSERT INTO webmail_attachments (id, message_id, mailbox_id, filename, content_type, size_bytes, storage_path)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`, attID, msgID, mailboxID, safeName, ct, len(a.Data), diskPath)
				savedAtts = append(savedAtts, ProAttachment{
					ID: attID, Filename: safeName, ContentType: ct, SizeBytes: int64(len(a.Data)),
				})
			}
		}
	}

	s.refreshQuotaUsage(ctx, mailboxID)

	return &ProMessage{
		ID: msgID, Folder: folder, Subject: p.Subject, FromName: p.FromName, FromAddr: p.FromAddr,
		To: p.To, CC: p.CC, BCC: p.BCC, Snippet: snippet, TextBody: plain, HTMLBody: p.HTMLBody,
		RawHeaders: rawHeaders, IsSeen: isSeen, IsDraft: isDraft, HasAttachments: len(savedAtts) > 0,
		SizeBytes: totalSize, InReplyTo: p.InReplyTo, ReceivedAt: now, Attachments: savedAtts,
	}, nil
}

// DeliverLocalCopy delivers an email directly to any matching TulparOS recipient mailbox (with filter & auto-reply execution!).
func (s *LocalStore) DeliverLocalCopy(ctx context.Context, p SendPayload, rawHeaders string) int {
	n, _, _ := s.DeliverRecipients(ctx, p, rawHeaders)
	return n
}

func (s *LocalStore) DeliverRecipients(ctx context.Context, p SendPayload, rawHeaders string) (int, []string, error) {
	var external []string
	allRcpts := make([]string, 0, len(p.To)+len(p.CC)+len(p.BCC))
	allRcpts = append(allRcpts, p.To...)
	allRcpts = append(allRcpts, p.CC...)
	allRcpts = append(allRcpts, p.BCC...)
	seen := map[string]bool{}
	delivered := 0
	for _, rcpt := range allRcpts {
		addr := strings.ToLower(strings.TrimSpace(rcpt))
		if addr == "" || seen[addr] {
			continue
		}
		seen[addr] = true
		var targetBoxID string
		if err := s.reader.QueryRowContext(ctx, `SELECT id FROM mailboxes WHERE lower(address) = ? AND status = 'active'`, addr).Scan(&targetBoxID); err != nil {
			if err != sql.ErrNoRows {
				return delivered, nil, err
			}
			external = append(external, addr)
			continue
		}
		// Apply recipient's inbox filters!
		destFolder := "inbox"
		markSeen := false
		star := false
		prefs := s.GetPrefs(ctx, targetBoxID)
		for _, rule := range prefs.Filters {
			if !rule.Enabled || strings.TrimSpace(rule.Contains) == "" {
				continue
			}
			var hay string
			switch rule.Field {
			case "from":
				hay = p.FromName + " " + p.FromAddr
			case "subject":
				hay = p.Subject
			default:
				hay = p.TextBody + " " + p.HTMLBody
			}
			if strings.Contains(strings.ToLower(hay), strings.ToLower(rule.Contains)) {
				switch rule.Action {
				case "move":
					if rule.Target != "" {
						destFolder = rule.Target
					}
				case "trash":
					destFolder = "trash"
				case "mark_read":
					markSeen = true
				case "star":
					star = true
				}
			}
		}
		stored, err := s.StoreMessage(ctx, targetBoxID, destFolder, p, markSeen, false, rawHeaders)
		if err != nil {
			return delivered, nil, err
		}
		{
			delivered++
			if star {
				_, _ = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_starred = 1 WHERE id = ?`, stored.ID)
			}
			// Trigger Out-of-Office Auto-Responder (prevent loops by skipping auto-replies)
			if prefs.AutoReplyEnabled && strings.TrimSpace(prefs.AutoReplyBody) != "" &&
				!strings.EqualFold(addr, p.FromAddr) && !strings.HasPrefix(strings.ToLower(p.Subject), "otomatik yanıt:") &&
				!strings.HasPrefix(strings.ToLower(p.Subject), "auto-reply:") && isWithinDateWindow(prefs.AutoReplyStart, prefs.AutoReplyEnd) {
				var senderBoxID string
				if err := s.reader.QueryRowContext(ctx, `SELECT id FROM mailboxes WHERE lower(address) = ? AND status = 'active'`, strings.ToLower(p.FromAddr)).Scan(&senderBoxID); err == nil {
					replySubj := prefs.AutoReplySubject
					if strings.TrimSpace(replySubj) == "" {
						replySubj = "Otomatik Yanıt: " + p.Subject
					}
					_, _ = s.StoreMessage(ctx, senderBoxID, "inbox", SendPayload{
						FromName: prefs.DisplayName,
						FromAddr: addr,
						To:       []string{p.FromAddr},
						Subject:  replySubj,
						TextBody: prefs.AutoReplyBody,
					}, false, false, "Auto-Submitted: auto-replied\r\n")
				}
			}
		}
	}
	return delivered, external, nil
}

func isWithinDateWindow(startStr, endStr string) bool {
	today := time.Now().UTC().Format("2006-01-02")
	if strings.TrimSpace(startStr) != "" && today < strings.TrimSpace(startStr) {
		return false
	}
	if strings.TrimSpace(endStr) != "" && today > strings.TrimSpace(endStr) {
		return false
	}
	return true
}

func (s *LocalStore) BulkAction(ctx context.Context, mailboxID, action string, ids []string, targetFolder string) (int64, error) {
	if action == "empty_trash" {
		s.cleanupAttachmentsForFolder(ctx, mailboxID, "trash")
		res, err := s.writer.ExecContext(ctx, `DELETE FROM webmail_messages WHERE mailbox_id = ? AND folder = 'trash'`, mailboxID)
		if err != nil {
			return 0, err
		}
		s.refreshQuotaUsage(ctx, mailboxID)
		n, _ := res.RowsAffected()
		return n, nil
	}
	if len(ids) == 0 {
		return 0, nil
	}
	var affected int64
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		var res sql.Result
		var err error
		switch action {
		case "mark_read":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_seen = 1 WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "mark_unread":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_seen = 0 WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "star":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_starred = 1 WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "unstar":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET is_starred = 0 WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "archive":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET folder = 'archive' WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "spam":
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET folder = 'junk' WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
		case "move":
			if targetFolder == "" || targetFolder == "starred" {
				return affected, errors.New("target folder required")
			}
			res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET folder = ? WHERE id = ? AND mailbox_id = ?`, targetFolder, id, mailboxID)
		case "delete":
			// First delete moves to trash; if already in trash or drafts, permanently delete!
			var curFolder string
			_ = s.reader.QueryRowContext(ctx, `SELECT folder FROM webmail_messages WHERE id = ? AND mailbox_id = ?`, id, mailboxID).Scan(&curFolder)
			if curFolder == "trash" || curFolder == "drafts" {
				s.cleanupAttachmentsForMessage(ctx, mailboxID, id)
				res, err = s.writer.ExecContext(ctx, `DELETE FROM webmail_messages WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
			} else {
				res, err = s.writer.ExecContext(ctx, `UPDATE webmail_messages SET folder = 'trash' WHERE id = ? AND mailbox_id = ?`, id, mailboxID)
			}
		default:
			return affected, fmt.Errorf("unsupported bulk action: %s", action)
		}
		if err != nil {
			return affected, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			affected += n
		}
	}
	s.refreshQuotaUsage(ctx, mailboxID)
	return affected, nil
}

func (s *LocalStore) DeleteDraft(ctx context.Context, mailboxID, draftID string) {
	if draftID == "" {
		return
	}
	s.cleanupAttachmentsForMessage(ctx, mailboxID, draftID)
	_, _ = s.writer.ExecContext(ctx, `DELETE FROM webmail_messages WHERE id = ? AND mailbox_id = ? AND is_draft = 1`, draftID, mailboxID)
}

func (s *LocalStore) cleanupAttachmentsForMessage(ctx context.Context, mailboxID, msgID string) {
	rows, err := s.reader.QueryContext(ctx, `SELECT storage_path FROM webmail_attachments WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID)
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil && p != "" {
			_ = os.Remove(p)
		}
	}
}

func (s *LocalStore) cleanupAttachmentsForFolder(ctx context.Context, mailboxID, folder string) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT a.storage_path FROM webmail_attachments a
		JOIN webmail_messages m ON m.id = a.message_id
		WHERE m.mailbox_id = ? AND m.folder = ?
	`, mailboxID, folder)
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil && p != "" {
			_ = os.Remove(p)
		}
	}
}

func (s *LocalStore) refreshQuotaUsage(ctx context.Context, mailboxID string) {
	var totalBytes int64
	if err := s.reader.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM webmail_messages WHERE mailbox_id = ?`, mailboxID).Scan(&totalBytes); err == nil {
		mb := int((totalBytes + (1<<20 - 1)) / (1 << 20))
		if totalBytes > 0 && mb == 0 {
			mb = 1
		}
		_, _ = s.writer.ExecContext(ctx, `UPDATE mailboxes SET used_mb = ? WHERE id = ?`, mb, mailboxID)
	}
}

// --- Contacts CRUD ---

func (s *LocalStore) ListContacts(ctx context.Context, mailboxID, query string) ([]Contact, error) {
	var rows *sql.Rows
	var err error
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		rows, err = s.reader.QueryContext(ctx, `
			SELECT id, name, email, company, phone, notes, favorite, created_at
			FROM webmail_contacts WHERE mailbox_id = ? AND (name LIKE ? OR email LIKE ? OR company LIKE ?)
			ORDER BY favorite DESC, name ASC
		`, mailboxID, like, like, like)
	} else {
		rows, err = s.reader.QueryContext(ctx, `
			SELECT id, name, email, company, phone, notes, favorite, created_at
			FROM webmail_contacts WHERE mailbox_id = ?
			ORDER BY favorite DESC, name ASC
		`, mailboxID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		var fav int
		if rows.Scan(&c.ID, &c.Name, &c.Email, &c.Company, &c.Phone, &c.Notes, &fav, &c.CreatedAt) == nil {
			c.Favorite = fav == 1
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *LocalStore) UpsertContact(ctx context.Context, mailboxID string, c Contact) (*Contact, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Email = strings.TrimSpace(c.Email)
	if c.Name == "" || !validAddress(c.Email) {
		return nil, errors.New("valid name and email are required")
	}
	fav := 0
	if c.Favorite {
		fav = 1
	}
	if c.ID == "" {
		c.ID = uuid.NewString()
		c.CreatedAt = time.Now().UTC().Format(time.RFC3339)
		_, err := s.writer.ExecContext(ctx, `
			INSERT INTO webmail_contacts (id, mailbox_id, name, email, company, phone, notes, favorite, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, c.ID, mailboxID, c.Name, c.Email, c.Company, c.Phone, c.Notes, fav, c.CreatedAt)
		return &c, err
	}
	_, err := s.writer.ExecContext(ctx, `
		UPDATE webmail_contacts SET name = ?, email = ?, company = ?, phone = ?, notes = ?, favorite = ?
		WHERE id = ? AND mailbox_id = ?
	`, c.Name, c.Email, c.Company, c.Phone, c.Notes, fav, c.ID, mailboxID)
	return &c, err
}

func (s *LocalStore) DeleteContact(ctx context.Context, mailboxID, contactID string) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM webmail_contacts WHERE id = ? AND mailbox_id = ?`, contactID, mailboxID)
	return err
}

// --- Preferences (Signature, Auto-Responder, Inbox Filters) ---

func (s *LocalStore) GetPrefs(ctx context.Context, mailboxID string) Prefs {
	p := Prefs{Filters: []MailFilterRule{}}
	var ar int
	var filtersRaw string
	err := s.reader.QueryRowContext(ctx, `
		SELECT display_name, signature_html, auto_reply_enabled, auto_reply_subject, auto_reply_body, auto_reply_start, auto_reply_end, filters_json
		FROM webmail_prefs WHERE mailbox_id = ?
	`, mailboxID).Scan(&p.DisplayName, &p.SignatureHTML, &ar, &p.AutoReplySubject, &p.AutoReplyBody, &p.AutoReplyStart, &p.AutoReplyEnd, &filtersRaw)
	if err == nil {
		p.AutoReplyEnabled = ar == 1
		if filtersRaw != "" {
			_ = json.Unmarshal([]byte(filtersRaw), &p.Filters)
		}
	}
	if p.Filters == nil {
		p.Filters = []MailFilterRule{}
	}
	return p
}

func (s *LocalStore) SavePrefs(ctx context.Context, mailboxID string, p Prefs) error {
	if p.Filters == nil {
		p.Filters = []MailFilterRule{}
	}
	for i := range p.Filters {
		if p.Filters[i].ID == "" {
			p.Filters[i].ID = uuid.NewString()
		}
	}
	fJSON, _ := json.Marshal(p.Filters)
	ar := 0
	if p.AutoReplyEnabled {
		ar = 1
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO webmail_prefs (mailbox_id, display_name, signature_html, auto_reply_enabled, auto_reply_subject, auto_reply_body, auto_reply_start, auto_reply_end, filters_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(mailbox_id) DO UPDATE SET
			display_name = excluded.display_name,
			signature_html = excluded.signature_html,
			auto_reply_enabled = excluded.auto_reply_enabled,
			auto_reply_subject = excluded.auto_reply_subject,
			auto_reply_body = excluded.auto_reply_body,
			auto_reply_start = excluded.auto_reply_start,
			auto_reply_end = excluded.auto_reply_end,
			filters_json = excluded.filters_json,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, mailboxID, p.DisplayName, p.SignatureHTML, ar, p.AutoReplySubject, p.AutoReplyBody, p.AutoReplyStart, p.AutoReplyEnd, string(fJSON))
	return err
}

func makeSnippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) > 140 {
		return string(runes[:140]) + "…"
	}
	return s
}
