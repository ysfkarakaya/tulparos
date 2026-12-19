package webmail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/smtp"
	"net/textproto"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/mail"
)

// ProFolder represents a mail folder with unread & total counts.
type ProFolder struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Role   string `json:"role"` // inbox | starred | sent | drafts | archive | junk | trash | custom
	Unread int    `json:"unread"`
	Total  int    `json:"total"`
}

// ProAttachment represents a downloadable attachment on a message.
type ProAttachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// ProMessage is the unified message model returned by Local, IMAP, and JMAP transports.
type ProMessage struct {
	ID             string          `json:"id"`
	Folder         string          `json:"folder"`
	Subject        string          `json:"subject"`
	FromName       string          `json:"from_name"`
	FromAddr       string          `json:"from_addr"`
	To             []string        `json:"to"`
	CC             []string        `json:"cc"`
	BCC            []string        `json:"bcc,omitempty"`
	ReplyTo        string          `json:"reply_to,omitempty"`
	Snippet        string          `json:"snippet"`
	TextBody       string          `json:"text_body,omitempty"`
	HTMLBody       string          `json:"html_body,omitempty"`
	RawHeaders     string          `json:"raw_headers,omitempty"`
	IsSeen         bool            `json:"is_seen"`
	IsStarred      bool            `json:"is_starred"`
	IsDraft        bool            `json:"is_draft"`
	HasAttachments bool            `json:"has_attachments"`
	SizeBytes      int64           `json:"size_bytes"`
	InReplyTo      string          `json:"in_reply_to,omitempty"`
	ReceivedAt     string          `json:"received_at"`
	Attachments    []ProAttachment `json:"attachments,omitempty"`
}

// UploadAttachment holds an uploaded attachment during send/draft save.
type UploadAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// SendPayload represents an outgoing email with HTML, plaintext, CC/BCC, and attachments.
type SendPayload struct {
	FromName    string
	FromAddr    string
	To          []string
	CC          []string
	BCC         []string
	Subject     string
	TextBody    string
	HTMLBody    string
	InReplyTo   string
	Attachments []UploadAttachment
}

// IMAPConfig describes an upstream IMAP/SMTP mail server.
type IMAPConfig struct {
	IMAPHost string
	IMAPPort int
	IMAPTLS  bool
	SMTPHost string
	SMTPPort int
	SMTPTLS  bool
}

// BuildMIMEMessage constructs a standards-compliant RFC 5322 + MIME multipart email.
func BuildMIMEMessage(p SendPayload) ([]byte, string, error) {
	if len(p.To) == 0 {
		return nil, "", errors.New("at least one recipient is required")
	}
	if strings.ContainsAny(p.Subject, "\r\n") || strings.ContainsAny(p.FromAddr, "\r\n") {
		return nil, "", errors.New("invalid header characters")
	}
	msgIDRand := make([]byte, 10)
	_, _ = rand.Read(msgIDRand)
	domain := "tulparos.local"
	if parts := strings.SplitN(p.FromAddr, "@", 2); len(parts) == 2 && parts[1] != "" {
		domain = parts[1]
	}
	messageID := fmt.Sprintf("<%s.%d@%s>", hex.EncodeToString(msgIDRand), time.Now().Unix(), domain)

	fromHeader := p.FromAddr
	if strings.TrimSpace(p.FromName) != "" {
		fromHeader = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("utf-8", strings.TrimSpace(p.FromName)), p.FromAddr)
	}

	var buf bytes.Buffer
	writeHeader := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			buf.WriteString(k + ": " + v + "\r\n")
		}
	}
	writeHeader("Message-ID", messageID)
	writeHeader("Date", time.Now().UTC().Format(time.RFC1123Z))
	writeHeader("From", fromHeader)
	writeHeader("To", strings.Join(p.To, ", "))
	if len(p.CC) > 0 {
		writeHeader("Cc", strings.Join(p.CC, ", "))
	}
	writeHeader("Subject", mime.QEncoding.Encode("utf-8", p.Subject))
	if strings.TrimSpace(p.InReplyTo) != "" {
		writeHeader("In-Reply-To", strings.TrimSpace(p.InReplyTo))
		writeHeader("References", strings.TrimSpace(p.InReplyTo))
	}
	writeHeader("MIME-Version", "1.0")
	writeHeader("X-Mailer", "TulparOS Pro Webmail")

	plain := p.TextBody
	if strings.TrimSpace(plain) == "" && strings.TrimSpace(p.HTMLBody) != "" {
		plain = StripHTMLTags(p.HTMLBody)
	}

	if len(p.Attachments) == 0 && strings.TrimSpace(p.HTMLBody) == "" {
		writeHeader("Content-Type", `text/plain; charset="utf-8"`)
		writeHeader("Content-Transfer-Encoding", "base64")
		buf.WriteString("\r\n")
		writeBase64Lines(&buf, []byte(plain))
		return buf.Bytes(), messageID, nil
	}

	mixed := multipart.NewWriter(&buf)
	if len(p.Attachments) > 0 {
		writeHeader("Content-Type", fmt.Sprintf(`multipart/mixed; boundary="%s"`, mixed.Boundary()))
		buf.WriteString("\r\n")

		// Alternative body inside mixed
		var altBuf bytes.Buffer
		alt := multipart.NewWriter(&altBuf)
		_ = writeAlternativeBody(alt, plain, p.HTMLBody)
		_ = alt.Close()

		h := textproto.MIMEHeader{}
		h.Set("Content-Type", fmt.Sprintf(`multipart/alternative; boundary="%s"`, alt.Boundary()))
		part, err := mixed.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		_, _ = part.Write(altBuf.Bytes())

		for _, att := range p.Attachments {
			safeName := filepath.Base(strings.ReplaceAll(att.Filename, `"`, ""))
			if safeName == "" || safeName == "." {
				safeName = "attachment.bin"
			}
			ct := att.ContentType
			if ct == "" {
				ct = "application/octet-stream"
			}
			ah := textproto.MIMEHeader{}
			ah.Set("Content-Type", fmt.Sprintf(`%s; name="%s"`, ct, mime.QEncoding.Encode("utf-8", safeName)))
			ah.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, mime.QEncoding.Encode("utf-8", safeName)))
			ah.Set("Content-Transfer-Encoding", "base64")
			ap, err := mixed.CreatePart(ah)
			if err != nil {
				return nil, "", err
			}
			var enc bytes.Buffer
			writeBase64Lines(&enc, att.Data)
			_, _ = ap.Write(enc.Bytes())
		}
		_ = mixed.Close()
		return buf.Bytes(), messageID, nil
	}

	// HTML + plain without attachments
	alt := multipart.NewWriter(&buf)
	writeHeader("Content-Type", fmt.Sprintf(`multipart/alternative; boundary="%s"`, alt.Boundary()))
	buf.WriteString("\r\n")
	if err := writeAlternativeBody(alt, plain, p.HTMLBody); err != nil {
		return nil, "", err
	}
	_ = alt.Close()
	return buf.Bytes(), messageID, nil
}

func writeAlternativeBody(w *multipart.Writer, plain, html string) error {
	ph := textproto.MIMEHeader{}
	ph.Set("Content-Type", `text/plain; charset="utf-8"`)
	ph.Set("Content-Transfer-Encoding", "base64")
	pp, err := w.CreatePart(ph)
	if err != nil {
		return err
	}
	var pb bytes.Buffer
	writeBase64Lines(&pb, []byte(plain))
	_, _ = pp.Write(pb.Bytes())

	if strings.TrimSpace(html) != "" {
		hh := textproto.MIMEHeader{}
		hh.Set("Content-Type", `text/html; charset="utf-8"`)
		hh.Set("Content-Transfer-Encoding", "base64")
		hp, err := w.CreatePart(hh)
		if err != nil {
			return err
		}
		var hb bytes.Buffer
		writeBase64Lines(&hb, []byte(html))
		_, _ = hp.Write(hb.Bytes())
	}
	return nil
}

func writeBase64Lines(w *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for i := 0; i < len(enc); i += 76 {
		end := i + 76
		if end > len(enc) {
			end = len(enc)
		}
		w.WriteString(enc[i:end] + "\r\n")
	}
}

// SendViaSMTP transmits a MIME message via TLS (465) or STARTTLS (587) SMTP server.
func SendViaSMTP(ctx context.Context, host string, port int, implicitTLS bool, username, password string, from string, recipients []string, rawMIME []byte) error {
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{Timeout: 12 * time.Second}

	var conn net.Conn
	var err error
	if implicitTLS || port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp connect failed: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp handshake failed: %w", err)
	}
	defer func() { _ = client.Close() }()

	if !implicitTLS && port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("smtp starttls failed: %w", err)
			}
		}
	}
	if username != "" {
		auth := smtp.PlainAuth("", username, password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth failed: %w", err)
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range recipients {
		rcpt = strings.TrimSpace(rcpt)
		if rcpt == "" {
			continue
		}
		if err := client.Rcpt(rcpt); err != nil {
			return err
		}
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write(rawMIME); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	// DATA was accepted. A lost QUIT response must not trigger a duplicate.
	_ = client.Quit()
	return nil
}

// --- Real IMAP Client Operations (powered by emersion/go-imap/v2) ---

func dialIMAP(cfg IMAPConfig, username, password string) (*imapclient.Client, error) {
	addr := net.JoinHostPort(cfg.IMAPHost, fmt.Sprintf("%d", cfg.IMAPPort))
	var c *imapclient.Client
	var err error
	if cfg.IMAPTLS || cfg.IMAPPort == 993 {
		c, err = imapclient.DialTLS(addr, &imapclient.Options{
			TLSConfig: &tls.Config{ServerName: cfg.IMAPHost, MinVersion: tls.VersionTLS12},
		})
	} else {
		c, err = imapclient.DialStartTLS(addr, &imapclient.Options{
			TLSConfig: &tls.Config{ServerName: cfg.IMAPHost, MinVersion: tls.VersionTLS12},
		})
		if err != nil {
			c, err = imapclient.DialInsecure(addr, nil)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("imap connect failed: %w", err)
	}
	if err := c.Login(username, password).Wait(); err != nil {
		_ = c.Close()
		return nil, ErrLogin
	}
	return c, nil
}

// VerifyIMAPLogin verifies credentials against an upstream IMAP server.
func VerifyIMAPLogin(cfg IMAPConfig, username, password string) error {
	c, err := dialIMAP(cfg, username, password)
	if err != nil {
		return err
	}
	_ = c.Logout().Wait()
	_ = c.Close()
	return nil
}

// IMAPListFolders returns IMAP folders with unread and total counts.
func IMAPListFolders(cfg IMAPConfig, username, password string) ([]ProFolder, error) {
	c, err := dialIMAP(cfg, username, password)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()

	mboxes, err := c.List("", "*", nil).Collect()
	if err != nil {
		return nil, err
	}
	out := make([]ProFolder, 0, len(mboxes))
	for _, mb := range mboxes {
		role := classifyIMAPFolder(mb.Mailbox, mb.Attrs)
		st, _ := c.Status(mb.Mailbox, &imap.StatusOptions{NumMessages: true, NumUnseen: true}).Wait()
		var total, unread int
		if st != nil {
			if st.NumMessages != nil {
				total = int(*st.NumMessages)
			}
			if st.NumUnseen != nil {
				unread = int(*st.NumUnseen)
			}
		}
		out = append(out, ProFolder{
			Slug:   mb.Mailbox,
			Name:   mb.Mailbox,
			Role:   role,
			Total:  total,
			Unread: unread,
		})
	}
	return out, nil
}

func imapPage(ids []imap.UID, page, size int) []imap.UID {
	if page < 1 || size < 1 || len(ids) == 0 || page-1 > (len(ids)-1)/size {
		return nil
	}
	end := len(ids) - (page-1)*size
	return ids[max(end-size, 0):end]
}

func imapAttachment(body imap.BodyStructure) bool {
	if body == nil {
		return false
	}
	found := false
	body.Walk(func(_ []int, part imap.BodyStructure) bool {
		if single, ok := part.(*imap.BodyStructureSinglePart); ok && single.Filename() != "" {
			found = true
		}
		if d := part.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			found = true
		}
		return !found
	})
	return found
}

func IMAPListMessages(cfg IMAPConfig, username, password, mailboxName, query, filter string, page, limit int) ([]ProMessage, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 35
	}
	c, err := dialIMAP(cfg, username, password)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()

	if mailboxName == "" || strings.EqualFold(mailboxName, "inbox") {
		mailboxName = "INBOX"
	}
	sel, err := c.Select(mailboxName, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, 0, err
	}
	if sel.NumMessages == 0 {
		return []ProMessage{}, 0, nil
	}

	criteria := &imap.SearchCriteria{}
	if q := strings.TrimSpace(query); q != "" {
		criteria.Text = []string{q}
	}
	switch filter {
	case "unread":
		criteria.NotFlag = []imap.Flag{imap.FlagSeen}
	case "starred":
		criteria.Flag = []imap.Flag{imap.FlagFlagged}
	}
	found, err := c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, 0, err
	}
	ids := found.AllUIDs()
	structure := &imap.FetchItemBodyStructure{Extended: true}
	if filter == "attachments" {
		var with []imap.UID
		for len(ids) > 0 {
			n := min(100, len(ids))
			batch, e := c.Fetch(imap.UIDSetNum(ids[:n]...), &imap.FetchOptions{UID: true, BodyStructure: structure}).Collect()
			if e != nil {
				return nil, 0, e
			}
			for _, m := range batch {
				if imapAttachment(m.BodyStructure) {
					with = append(with, m.UID)
				}
			}
			ids = ids[n:]
		}
		ids = with
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	total := len(ids)
	selected := imapPage(ids, page, limit)
	if len(selected) == 0 {
		return []ProMessage{}, total, nil
	}
	seqSet := imap.UIDSetNum(selected...)
	fetchOpts := &imap.FetchOptions{
		UID:           true,
		BodyStructure: structure,
		Flags:         true,
		Envelope:      true,
		RFC822Size:    true,
		InternalDate:  true,
	}
	msgs, err := c.Fetch(seqSet, fetchOpts).Collect()
	if err != nil {
		return nil, 0, err
	}
	out := make([]ProMessage, 0, len(msgs))
	for _, m := range msgs {
		if m.Envelope == nil {
			continue
		}
		pm := ProMessage{
			ID:         fmt.Sprintf("imap:%s:%d", mailboxName, m.UID),
			Folder:     mailboxName,
			Subject:    m.Envelope.Subject,
			SizeBytes:  m.RFC822Size,
			ReceivedAt: m.InternalDate.UTC().Format(time.RFC3339),
			To:         imapAddresses(m.Envelope.To),
			CC:         imapAddresses(m.Envelope.Cc),
		}
		if len(m.Envelope.From) > 0 {
			pm.FromName = m.Envelope.From[0].Name
			pm.FromAddr = m.Envelope.From[0].Addr()
		}
		for _, fl := range m.Flags {
			if fl == imap.FlagSeen {
				pm.IsSeen = true
			}
			if fl == imap.FlagFlagged {
				pm.IsStarred = true
			}
			if fl == imap.FlagDraft {
				pm.IsDraft = true
			}
		}
		pm.HasAttachments = imapAttachment(m.BodyStructure)
		out = append(out, pm)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt > out[j].ReceivedAt })
	return out, total, nil
}

// IMAPReadMessage fetches and MIME-parses an individual IMAP message by UID.
func IMAPReadMessage(cfg IMAPConfig, username, password, mailboxName string, uid uint32) (*ProMessage, error) {
	c, err := dialIMAP(cfg, username, password)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()
	if _, err := c.Select(mailboxName, nil).Wait(); err != nil {
		return nil, err
	}
	uidSet := imap.UIDSetNum(imap.UID(uid))
	bodySection := &imap.FetchItemBodySection{}
	msgs, err := c.Fetch(uidSet, &imap.FetchOptions{
		UID:         true,
		Flags:       true,
		Envelope:    true,
		RFC822Size:  true,
		BodySection: []*imap.FetchItemBodySection{bodySection},
	}).Collect()
	if err != nil || len(msgs) == 0 {
		return nil, errors.New("message not found")
	}
	m := msgs[0]
	raw := m.FindBodySection(bodySection)
	pm := &ProMessage{
		ID:         fmt.Sprintf("imap:%s:%d", mailboxName, uid),
		Folder:     mailboxName,
		SizeBytes:  m.RFC822Size,
		ReceivedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if m.Envelope != nil {
		pm.Subject = m.Envelope.Subject
		pm.To = imapAddresses(m.Envelope.To)
		pm.CC = imapAddresses(m.Envelope.Cc)
		if !m.Envelope.Date.IsZero() {
			pm.ReceivedAt = m.Envelope.Date.UTC().Format(time.RFC3339)
		}
		if len(m.Envelope.From) > 0 {
			pm.FromName = m.Envelope.From[0].Name
			pm.FromAddr = m.Envelope.From[0].Addr()
		}
	}
	if len(raw) > 0 {
		if mr, err := mail.CreateReader(bytes.NewReader(raw)); err == nil {
			attIdx := 0
			for {
				p, err := mr.NextPart()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					break
				}
				switch h := p.Header.(type) {
				case *mail.InlineHeader:
					ct, _, _ := h.ContentType()
					b, _ := io.ReadAll(io.LimitReader(p.Body, 2<<20))
					if strings.HasPrefix(ct, "text/html") {
						pm.HTMLBody = string(b)
					} else if strings.HasPrefix(ct, "text/plain") {
						pm.TextBody = string(b)
					}
				case *mail.AttachmentHeader:
					attIdx++
					fn, _ := h.Filename()
					ct, _, _ := h.ContentType()
					b, _ := io.ReadAll(io.LimitReader(p.Body, 10<<20))
					pm.HasAttachments = true
					pm.Attachments = append(pm.Attachments, ProAttachment{
						ID:          fmt.Sprintf("part-%d", attIdx),
						Filename:    fn,
						ContentType: ct,
						SizeBytes:   int64(len(b)),
					})
				}
			}
		}
	}
	pm.IsSeen = true
	return pm, nil
}

func classifyIMAPFolder(name string, attrs []imap.MailboxAttr) string {
	for _, a := range attrs {
		switch a {
		case imap.MailboxAttrSent:
			return "sent"
		case imap.MailboxAttrDrafts:
			return "drafts"
		case imap.MailboxAttrTrash:
			return "trash"
		case imap.MailboxAttrJunk:
			return "junk"
		case imap.MailboxAttrArchive:
			return "archive"
		}
	}
	low := strings.ToLower(name)
	switch {
	case low == "inbox":
		return "inbox"
	case strings.Contains(low, "sent"):
		return "sent"
	case strings.Contains(low, "draft"):
		return "drafts"
	case strings.Contains(low, "trash") || strings.Contains(low, "deleted"):
		return "trash"
	case strings.Contains(low, "spam") || strings.Contains(low, "junk"):
		return "junk"
	case strings.Contains(low, "archive"):
		return "archive"
	default:
		return "custom"
	}
}

func imapAddresses(list []imap.Address) []string {
	out := make([]string, 0, len(list))
	for _, a := range list {
		if a.Addr() != "" {
			out = append(out, a.Addr())
		}
	}
	return out
}

// StripHTMLTags extracts a clean plain-text preview from HTML content.
func StripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteByte(' ')
		case !inTag:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
