package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func publicError(err error) string {
	if err == nil {
		return ""
	}
	switch err.Error() {
	case "denied", "expired", "credentials", "redirect", "network", "session", "archive", "folder", "integrity", "account", "invalid_grant", "invalid_client", "google_400", "google_401", "google_403", "google_404", "google_429", "google_507", "inactive":
		return err.Error()
	}
	return "failed"
}
func (s *Service) Handle(w http.ResponseWriter, r *http.Request, user, session, action string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	ctx := r.Context()
	if !s.mu.TryLock() {
		http.Error(w, `{"error":"busy"}`, 409)
		return
	}
	defer s.mu.Unlock()
	if !s.active(ctx) {
		http.Error(w, `{"error":"inactive"}`, 403)
		return
	}
	if r.Method == "GET" && action == "callback" {
		err := s.finish(ctx, r.URL.Query(), session)
		result := "connected"
		if err != nil {
			result = publicError(err)
		}
		http.Redirect(w, r, "/plugins?drive="+result, http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	var in input
	if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in) != nil {
		http.Error(w, `{"error":"request"}`, 400)
		return
	}
	out, err := s.execute(ctx, user, session, r.Header.Get("Origin"), action, in)
	if err != nil {
		w.WriteHeader(400)
		out = map[string]any{"error": publicError(err)}
	}
	_ = json.NewEncoder(w).Encode(out)
}
func (s *Service) execute(ctx context.Context, user, session, origin, action string, in input) (map[string]any, error) {
	out := map[string]any{"ok": true}
	switch action {
	case "authorize":
		link, err := s.begin(in, session, origin)
		out["url"] = link
		return out, err
	case "manual":
		if in.ClientID == "" || in.Secret == "" || in.Refresh == "" {
			return nil, errors.New("credentials")
		}
		s.pending = nil
		return out, s.connect(ctx, credentials{ID: in.ClientID, Secret: in.Secret, Refresh: in.Refresh}, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {in.Refresh}})
	case "disconnect":
		s.pending = nil
		_, err := s.store.Writer.ExecContext(ctx, "DELETE FROM drive_connection WHERE plugin_id=?", ID)
		s.lastError = ""
		return out, err
	}
	c, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if action == "status" {
		out["connected"] = c.Refresh != ""
		out["email"] = c.Email
		out["folder"] = c.Folder
		out["folderName"] = c.FolderName
		out["expires"] = c.Expiry
		out["since"] = c.Since
		out["filter"] = c.Filter
		out["lastError"] = s.lastError
		out["copies"], err = s.copies(ctx, c)
		return out, err
	}
	if action == "revoke" {
		res, err := s.request(ctx, "POST", "https://oauth2.googleapis.com/revoke", "", strings.NewReader(url.Values{"token": {c.Refresh}}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if err != nil {
			return nil, err
		}
		if err = decode(res, nil); err != nil {
			return nil, err
		}
		return s.execute(ctx, user, session, origin, "disconnect", input{})
	}
	if action == "auto" {
		c.Since = ""
		c.Filter = ""
		if in.Auto {
			if c.Folder == "" {
				return nil, errors.New("folder")
			}
			c.Since = time.Now().UTC().Format(time.RFC3339)
			c.Filter = in.Filter
		}
		s.lastError = ""
		return out, s.save(ctx, c)
	}
	if err = s.refresh(ctx, &c, action == "refresh"); err != nil {
		return nil, err
	}
	switch action {
	case "refresh", "test":
		var who identity
		who, err = s.about(ctx, &c)
		out["quota"] = who.Storage
	case "folders":
		out["folders"], err = s.folders(ctx, c)
	case "folder":
		err = s.selectFolder(ctx, &c, in)
	case "upload":
		err = s.upload(ctx, &c, in.Backup)
	case "check":
		out["state"], err = s.checkCopy(ctx, c, in.File)
	case "recover":
		err = s.recoverCopy(ctx, c, in.File, user)
	default:
		err = errors.New("request")
	}
	return out, err
}
