package gdrive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const filesURL = "https://www.googleapis.com/drive/v3/files"
const folderType = "application/vnd.google-apps.folder"
const chunkSize int64 = 8 << 20

type copyInfo struct {
	CheckState, CheckedAt                           string
	File, Name, Domain, Scope, Date, Folder, Backup string
	Bytes                                           int64
}

func (s *Service) folders(ctx context.Context, c credentials) ([]folder, error) {
	out := []folder{}
	q := url.Values{"q": {"trashed = false and mimeType = '" + folderType + "'"}, "fields": {"nextPageToken,files(id,name)"}, "pageSize": {"1000"}, "orderBy": {"name"}}
	for {
		res, err := s.request(ctx, "GET", filesURL+"?"+q.Encode(), c.Access, nil, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Next  string `json:"nextPageToken"`
			Files []folder
		}
		if err = decode(res, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Files...)
		if page.Next == "" {
			return out, nil
		}
		q.Set("pageToken", page.Next)
	}
}
func (s *Service) selectFolder(ctx context.Context, c *credentials, in input) error {
	var f folder
	if name := strings.TrimSpace(in.Name); name != "" {
		if len(name) > 180 {
			return errors.New("folder")
		}
		b, _ := json.Marshal(map[string]string{"name": name, "mimeType": folderType})
		res, err := s.request(ctx, "POST", filesURL+"?fields=id,name", c.Access, strings.NewReader(string(b)), map[string]string{"Content-Type": "application/json"})
		if err != nil {
			return err
		}
		if err = decode(res, &f); err != nil {
			return err
		}
	} else {
		all, err := s.folders(ctx, *c)
		if err != nil {
			return err
		}
		for _, candidate := range all {
			if candidate.ID == in.Folder {
				f = candidate
				break
			}
		}
	}
	if f.ID == "" {
		return errors.New("folder")
	}
	c.Folder = f.ID
	c.FolderName = f.Name
	return s.save(ctx, *c)
}
func (s *Service) copies(ctx context.Context, c credentials) ([]copyInfo, error) {
	rows, err := s.store.Reader.QueryContext(ctx, "SELECT file_id,filename,domain_name,scope,created_at,folder,backup_id,bytes,check_state,checked_at FROM drive_copies WHERE account=? ORDER BY created_at DESC LIMIT 500", c.Account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []copyInfo{}
	for rows.Next() {
		var x copyInfo
		if err = rows.Scan(&x.File, &x.Name, &x.Domain, &x.Scope, &x.Date, &x.Folder, &x.Backup, &x.Bytes, &x.CheckState, &x.CheckedAt); err != nil {
			return nil, err
		}
		list = append(list, x)
	}
	return list, rows.Err()
}

func (s *Service) upload(ctx context.Context, c *credentials, id string) error {
	if c.Folder == "" {
		return errors.New("folder")
	}
	var path, domain, name, scope string
	err := s.store.Reader.QueryRowContext(ctx, `SELECT archive_path,coalesce(domain_id,''),domain_name,scope FROM backups
 WHERE id=? AND engine='zip-local' AND target='local' AND status='completed' AND NOT EXISTS
 (SELECT 1 FROM drive_copies WHERE account=? AND backup_id=? AND folder=?)`, id, c.Account, id, c.Folder).Scan(&path, &domain, &name, &scope)
	if err != nil || filepath.Clean(filepath.Dir(path)) != filepath.Clean(s.dir) {
		return errors.New("archive")
	}
	file, err := os.Open(path)
	if err != nil {
		return errors.New("archive")
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil || size == 0 {
		return errors.New("archive")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	meta, _ := json.Marshal(map[string]any{"name": filepath.Base(path), "parents": []string{c.Folder}, "appProperties": map[string]string{"tulparBackup": id}})
	res, err := s.request(ctx, "POST", "https://www.googleapis.com/upload/drive/v3/files?uploadType=resumable&fields=id,size,sha256Checksum", c.Access, strings.NewReader(string(meta)), map[string]string{"Content-Type": "application/json; charset=UTF-8", "X-Upload-Content-Type": "application/zip", "X-Upload-Content-Length": fmt.Sprint(size)})
	if err != nil {
		return err
	}
	location := res.Header.Get("Location")
	if err = decode(res, nil); err != nil {
		return err
	}
	u, err := url.Parse(location)
	if err != nil || u.Scheme != "https" || u.Host != "www.googleapis.com" || u.User != nil {
		return errors.New("session")
	}
	var remote struct {
		ID   string
		Size int64  `json:"size,string"`
		Hash string `json:"sha256Checksum"`
	}
	// Probe the session after a transient failure instead of resending committed bytes.
	var offset int64
	failures := 0
	probe := false
	for {
		if !s.active(ctx) {
			return errors.New("inactive")
		}
		if err = s.refresh(ctx, c, false); err != nil {
			return err
		}
		n := min(chunkSize, size-offset)
		var body io.Reader
		span := fmt.Sprintf("bytes */%d", size)
		if !probe && n > 0 {
			body = io.NewSectionReader(file, offset, n)
			span = fmt.Sprintf("bytes %d-%d/%d", offset, offset+n-1, size)
		}
		req, err := newChunk(ctx, location, c.Access, body, span, n)
		if err != nil {
			return err
		}
		reply, err := s.client.Do(req)
		if err != nil || reply.StatusCode >= 500 || reply.StatusCode == 429 || reply.StatusCode == 401 {
			if reply != nil {
				reply.Body.Close()
				if reply.StatusCode == 401 {
					c.Expiry = time.Time{}
				}
			}
			failures++
			if failures > 3 {
				return errors.New("network")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(failures) * time.Second):
			}
			probe = true
			continue
		}
		if reply.StatusCode != 308 {
			if err = decode(reply, &remote); err != nil {
				return err
			}
			break
		}
		reply.Body.Close()
		var next int64
		if r := reply.Header.Get("Range"); r != "" {
			var last int64
			if _, err = fmt.Sscanf(r, "bytes=0-%d", &last); err != nil {
				return errors.New("session")
			}
			next = last + 1
		}
		if next < offset || next > size || (!probe && next == offset) || next == size {
			return errors.New("session")
		}
		if next > offset {
			failures = 0
		}
		offset = next
		probe = false
	}
	if remote.ID == "" || remote.Size != size || remote.Hash != digest {
		return errors.New("integrity")
	}
	_, err = s.store.Writer.ExecContext(ctx, `INSERT INTO drive_copies(file_id,account,backup_id,domain_id,domain_name,scope,filename,folder,bytes,digest) VALUES(?,?,?,?,?,?,?,?,?,?)`, remote.ID, c.Account, id, domain, name, scope, filepath.Base(path), c.Folder, size, digest)
	return err
}
func newChunk(ctx context.Context, location, token string, body io.Reader, span string, n int64) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "PUT", location, body)
	if err != nil {
		return nil, errors.New("session")
	}
	if body != nil {
		req.ContentLength = n
	}
	req.Header.Set("Content-Range", span)
	req.Header.Set("Content-Type", "application/zip")
	req.Header.Set("Authorization", "Bearer "+token)
	return req, nil
}

// Rehydrate only verified copies registered by this installation. Never overwrite a live site here.
func (s *Service) recoverCopy(ctx context.Context, c credentials, fileID, owner string) error {
	var domain, name, scope, digest string
	var size int64
	err := s.store.Reader.QueryRowContext(ctx, "SELECT domain_id,domain_name,scope,bytes,digest FROM drive_copies WHERE account=? AND file_id=?", c.Account, fileID).Scan(&domain, &name, &scope, &size, &digest)
	if err != nil {
		return errors.New("archive")
	}
	res, err := s.request(ctx, "GET", filesURL+"/"+url.PathEscape(fileID)+"?alt=media", c.Access, nil, nil)
	if err != nil {
		return err
	}
	if res.StatusCode != 200 {
		return decode(res, nil)
	}
	defer res.Body.Close()
	tmp, err := os.CreateTemp(s.dir, ".drive-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(res.Body, size+1))
	closeErr := tmp.Close()
	if err != nil || closeErr != nil || n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return errors.New("integrity")
	}
	id := uuid.NewString()
	path := filepath.Join(s.dir, "drive-"+id+".zip")
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	_, err = s.store.Writer.ExecContext(ctx, `INSERT INTO backups(id,user_id,domain_id,domain_name,engine,target,scope,archive_path,size_mb,snapshot_id,status)
 VALUES(?,?,(SELECT id FROM domains WHERE id=?),?,'zip-local','local',?,?,?,?,'completed')`, id, owner, domain, name, scope, path, float64(size)/(1<<20), "drive-"+id[:8])
	if err != nil {
		os.Remove(path)
	}
	return err
}

func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.syncOne(ctx)
		}
	}
}
func (s *Service) syncOne(ctx context.Context) {
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()
	if !s.active(ctx) {
		return
	}
	c, err := s.load(ctx)
	if err != nil || c.Since == "" || c.Folder == "" {
		return
	}
	var id string
	err = s.store.Reader.QueryRowContext(ctx, `SELECT id FROM backups b WHERE b.created_at>=? AND b.target='local' AND b.engine='zip-local' AND b.status='completed'
 AND b.snapshot_id NOT LIKE 'drive-%' AND (?='' OR b.domain_id=?) AND NOT EXISTS(SELECT 1 FROM drive_copies d WHERE d.account=? AND d.backup_id=b.id AND d.folder=?) ORDER BY b.id <= ?, b.id LIMIT 1`, c.Since, c.Filter, c.Filter, c.Account, c.Folder, s.lastAttempt).Scan(&id)
	if err != nil {
		return
	}
	// Rotate after each attempt so a missing archive cannot block other backups.
	s.lastAttempt = id
	if err = s.refresh(ctx, &c, false); err == nil {
		err = s.upload(ctx, &c, id)
	}
	s.lastError = publicError(err)
}

// Compare provider metadata against the original local upload receipt.
func (s *Service) checkCopy(ctx context.Context, c credentials, id string) (string, error) {
	var size int64
	var digest string
	if err := s.store.Reader.QueryRowContext(ctx, "SELECT bytes,digest FROM drive_copies WHERE account=? AND file_id=?", c.Account, id).Scan(&size, &digest); err != nil {
		return "", errors.New("archive")
	}
	res, err := s.request(ctx, "GET", filesURL+"/"+url.PathEscape(id)+"?fields=id,size,sha256Checksum,trashed&supportsAllDrives=true", c.Access, nil, nil)
	if err != nil {
		return "", err
	}
	state := ""
	if res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		state = "unavailable"
	} else {
		var info struct {
			ID      string
			Trashed bool
			Size    int64  `json:"size,string"`
			Hash    string `json:"sha256Checksum"`
		}
		if err = decode(res, &info); err != nil {
			return "", err
		}
		switch {
		case info.ID != id:
			return "", errors.New("integrity")
		case info.Trashed:
			state = "trashed"
		case info.Hash == "":
			state = "unknown"
		case info.Size != size || info.Hash != digest:
			state = "changed"
		default:
			state = "matched"
		}
	}
	_, err = s.store.Writer.ExecContext(ctx, "UPDATE drive_copies SET check_state=?,checked_at=? WHERE account=? AND file_id=?", state, time.Now().UTC().Format(time.RFC3339), c.Account, id)
	return state, err
}
