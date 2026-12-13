package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
)

type mailboxSession struct {
	User, Box, Revision, Origin, Password string
	Expiry                                int64
}

func (s *Server) reserveSubmission(ctx context.Context, id string) bool {
	minute := time.Now().Unix() / 60
	tx, err := s.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM webmail_attempts WHERE mailbox_id=? AND minute<?", id, minute-60); err != nil {
		return false
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO webmail_attempts (mailbox_id,minute,attempts)
 SELECT id,?,1 FROM mailboxes WHERE id=? AND status='active' AND
 (SELECT COALESCE(SUM(attempts),0) FROM webmail_attempts WHERE mailbox_id=?) < hourly_limit
 ON CONFLICT(mailbox_id,minute) DO UPDATE SET attempts=attempts+1`, minute, id, id)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1 && tx.Commit() == nil
}

func (s *Server) handleWebmail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, key string) { writeJSON(w, code, map[string]string{"error": key}) }
	id := chi.URLParam(r, "id")
	if !s.requireOwnedRow(w, r, "mailboxes", id) {
		return
	}
	origin := os.Getenv("TULPAR_JMAP_ORIGIN")
	client := webmail.New(origin, s.cfg.Sandbox)
	if client == nil {
		fail(503, "setup")
		return
	}
	ac := getAuth(r)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	var address, rev string
	if err := s.store.Reader.QueryRowContext(ctx, "SELECT address,password_hash FROM mailboxes WHERE id=? AND status='active'", id).Scan(&address, &rev); err != nil {
		fail(403, "inactive")
		return
	}
	var req struct {
		webmail.Input
		Password, Token string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req) != nil {
		fail(400, "invalid")
		return
	}
	key := "webmail:" + id
	if blocked, _ := s.bfGuard.Check(key); blocked {
		fail(429, "locked")
		return
	}
	var ticket mailboxSession
	if req.Token != "" {
		raw, err := s.vault.Decrypt(req.Token)
		if err != nil || json.Unmarshal([]byte(raw), &ticket) != nil || ticket.Expiry <= time.Now().Unix() || ticket.User != ac.User.ID || ticket.Box != id || ticket.Revision != rev || ticket.Origin != origin {
			fail(401, "expired")
			return
		}
	} else {
		if req.Action != "list" || req.Password == "" || len(req.Password) > 1024 {
			fail(401, "login")
			return
		}
		ticket = mailboxSession{ac.User.ID, id, rev, origin, req.Password, time.Now().Add(15 * time.Minute).Unix()}
	}
	if req.Action == "send" && !s.reserveSubmission(ctx, id) {
		fail(429, "limit")
		return
	}
	result, err := client.Run(ctx, address, ticket.Password, req.Input)
	switch err {
	case nil:
	case webmail.ErrLogin:
		s.bfGuard.RecordFailure(key)
		fail(401, "login")
		return
	case webmail.ErrInvalid:
		fail(400, "invalid")
		return
	case webmail.ErrSubmission:
		fail(502, "submission")
		return
	default:
		fail(502, "unavailable")
		return
	}
	s.bfGuard.Reset(key)
	if req.Token == "" {
		raw, _ := json.Marshal(ticket)
		req.Token, err = s.vault.Encrypt(string(raw))
		if err != nil {
			fail(500, "unavailable")
			return
		}
	}
	if req.Action == "send" {
		s.coreSvc.RecordAudit(ctx, ac.User.Username, impName(ac), "webmail.submitted", id, r.RemoteAddr, "")
	}
	writeJSON(w, 200, map[string]any{"result": result, "token": req.Token})
}
