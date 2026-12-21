package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
)

type queuedMessage struct {
	Recipients []string
	MIME       []byte
}

func (h *HostingService) EnqueueMail(ctx context.Context, domainID, sender, recipient, subject string) (*MailQueueItem, error) {
	raw, _, err := webmail.BuildMIMEMessage(webmail.SendPayload{FromAddr: sender, To: []string{recipient}, Subject: subject, TextBody: subject})
	if err != nil {
		return nil, err
	}
	return h.QueueMIME(ctx, domainID, sender, []string{recipient}, subject, raw)
}

func (h *HostingService) QueueMIME(ctx context.Context, domainID, sender string, recipients []string, subject string, raw []byte) (*MailQueueItem, error) {
	if h.vault == nil || len(recipients) == 0 || len(raw) == 0 {
		return nil, errors.New("mail payload or vault unavailable")
	}
	for _, address := range append([]string{sender}, recipients...) {
		if _, err := mail.ParseAddress(address); err != nil {
			return nil, errors.New("invalid mail address")
		}
	}
	data, err := json.Marshal(queuedMessage{Recipients: recipients, MIME: raw})
	if err != nil {
		return nil, err
	}
	encrypted, err := h.vault.Encrypt(string(data))
	if err != nil {
		return nil, err
	}
	// Do not expose envelope-only recipients in queue listings.
	recipient := recipients[0]
	if len(recipients) > 1 {
		recipient = "Multiple recipients"
	}
	id := newModID("mq")
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = h.store.Writer.ExecContext(ctx, `INSERT INTO mail_queue(id, domain_id,sender,recipient,subject,payload_enc) VALUES(?,NULLIF(?,''),?,?,?,?)`, id, domainID, sender, recipient, subject, encrypted)
	if err != nil {
		return nil, err
	}
	return &MailQueueItem{ID: id, DomainID: domainID, Sender: sender, Recipient: recipient, Subject: subject, Status: "queued", CreatedAt: now, UpdatedAt: now}, nil
}

func (h *HostingService) RetryMailQueueItem(ctx context.Context, id string) error {
	return h.submitQueued(ctx, id, func(from string, msg queuedMessage) error {
		if h.sandbox {
			return errors.New("outbound SMTP disabled in sandbox")
		}
		cfg, err := h.getSMTPRelayWithSecret(ctx)
		if err != nil || !cfg.Enabled || cfg.Host == "" || cfg.Port <= 0 {
			return errors.New("configure SMTP relay before retrying")
		}
		return webmail.SendViaSMTP(ctx, cfg.Host, cfg.Port, cfg.Port == 465, cfg.Username, cfg.Password, from, msg.Recipients, msg.MIME)
	})
}

func (h *HostingService) submitQueued(ctx context.Context, id string, send func(string, queuedMessage) error) error {
	claim, err := h.store.Writer.ExecContext(ctx, `UPDATE mail_queue SET submitting=1,attempts=attempts+1,
	last_error='Delivery unconfirmed. Check relay logs before retrying.' WHERE id=? AND status IN ('queued','deferred','failed') AND submitting=0 AND payload_enc<>''`, id)
	if err != nil {
		return err
	}
	if n, _ := claim.RowsAffected(); n != 1 {
		return errors.New("missing, legacy, already submitted or in-flight message")
	}
	var sender, encrypted string
	var msg queuedMessage
	err = h.store.Reader.QueryRowContext(ctx, "SELECT sender,payload_enc FROM mail_queue WHERE id=?", id).Scan(&sender, &encrypted)
	if err == nil {
		var plain string
		plain, err = h.vault.Decrypt(encrypted)
		if err == nil {
			err = json.Unmarshal([]byte(plain), &msg)
		}
	}
	if err == nil {
		err = send(sender, msg)
	}
	status, note := "sent", ""
	if err != nil {
		status, note = "deferred", "SMTP submission not accepted"
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	res, updateErr := h.store.Writer.ExecContext(finish, `UPDATE mail_queue SET submitting=0,status=?,last_error=?,updated_at=?,
	payload_enc=CASE WHEN ?='sent' THEN '' ELSE payload_enc END WHERE id=? AND submitting=1`, status, note, time.Now().UTC().Format(time.RFC3339), status, id)
	if updateErr != nil {
		return errors.Join(err, updateErr)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("delivery state uncertain")
	}
	return err
}
