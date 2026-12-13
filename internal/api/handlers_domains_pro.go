package api

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/filemgr"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

// --- File Manager Pro Handlers (Upload, Download, Rename, Copy, Compress, Extract) ---

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 110*1024*1024)
	if err := r.ParseMultipartForm(16 * 1024 * 1024); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart upload parse failed: " + err.Error()})
		return
	}
	dirRel := r.FormValue("path")
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		files = r.MultipartForm.File["file"]
	}
	if len(files) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no files uploaded"})
		return
	}
	uploaded := make([]filemgr.Entry, 0, len(files))
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		ent, uErr := filemgr.SaveUpload(d.DocumentRoot, dirRel, fh.Filename, f, 100*1024*1024)
		_ = f.Close()
		if uErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": uErr.Error()})
			return
		}
		uploaded = append(uploaded, ent)
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "file.uploaded", fmt.Sprintf("%s (%d files)", d.Name, len(uploaded)), r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"uploaded": uploaded, "count": len(uploaded)})
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	target, err := filemgr.SafeJoin(d.DocumentRoot, rel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}
	inline := r.URL.Query().Get("inline") == "1"
	ext := strings.ToLower(filepath.Ext(target))
	safeInlineExts := map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
		".ico": true, ".pdf": true, ".txt": true, ".css": true, ".json": true,
		".mp3": true, ".mp4": true, ".woff": true, ".woff2": true,
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if inline && safeInlineExts[ext] {
		if ct := mime.TypeByExtension(ext); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(filepath.Base(target), `"`, "")))
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(filepath.Base(target), `"`, "")))
	}
	http.ServeFile(w, r, target)
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid rename payload"})
		return
	}
	if err := filemgr.Rename(d.DocumentRoot, req.From, req.To); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "file.renamed", d.Name+":"+req.From+"->"+req.To, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "renamed"})
}

func (s *Server) handleFileCopy(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid copy payload"})
		return
	}
	if err := filemgr.Copy(d.DocumentRoot, req.From, req.To); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "file.copied", d.Name+":"+req.From+"->"+req.To, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]string{"status": "copied"})
}

func (s *Server) handleFileCompress(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Paths   []string `json:"paths"`
		DestZip string   `json:"dest_zip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid compress payload"})
		return
	}
	dest := strings.TrimSpace(req.DestZip)
	if dest == "" {
		dest = "archive.zip"
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	if err := filemgr.ZipMultiple(d.DocumentRoot, req.Paths, dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "file.compressed", d.Name+":"+dest, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]string{"status": "compressed", "archive": dest})
}

func (s *Server) handleFileExtract(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Archive string `json:"archive"`
		Dest    string `json:"dest"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid extract payload"})
		return
	}
	if err := filemgr.ExtractArchive(d.DocumentRoot, req.Archive, req.Dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "file.extracted", d.Name+":"+req.Archive, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "extracted"})
}

// --- Domain Pro Handlers (Bulk Actions, Clone to Subdomain, Live Logs, Protections, Disk) ---

func (s *Server) handleBulkDomains(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"` // set_php | maintenance_on | maintenance_off | ssl_on | ssl_off
		Value  string   `json:"value"`  // PHP version for set_php
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ids and action are required"})
		return
	}
	updated := 0
	for _, id := range req.IDs {
		d, err := s.coreSvc.GetDomain(r.Context(), id)
		if err != nil || !s.coreSvc.CanAccessDomain(r.Context(), &ac.User, d) {
			continue
		}
		upd := *d
		switch req.Action {
		case "set_php":
			if strings.TrimSpace(req.Value) == "" {
				continue
			}
			upd.RuntimeType = "php"
			upd.RuntimeVersion = strings.TrimSpace(req.Value)
		case "maintenance_on":
			upd.MaintenanceMode = true
		case "maintenance_off":
			upd.MaintenanceMode = false
		case "ssl_on":
			upd.SSLEnabled = true
			upd.ForceHTTPS = true
		case "ssl_off":
			upd.SSLEnabled = false
			upd.ForceHTTPS = false
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported bulk action: " + req.Action})
			return
		}
		if res, uErr := s.coreSvc.UpdateDomain(r.Context(), d.ID, upd); uErr == nil {
			_, _ = s.syncDomainCaddy(r.Context(), res)
			updated++
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.bulk_"+req.Action, fmt.Sprintf("%d domains", updated), r.RemoteAddr, req.Value)
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (s *Server) handleCloneDomain(w http.ResponseWriter, r *http.Request) {
	src, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		Prefix      string `json:"prefix"`
		CopyFiles   *bool  `json:"copy_files"`
		AutoPublish *bool  `json:"auto_publish"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid clone payload"})
		return
	}
	wantFiles := req.CopyFiles == nil || *req.CopyFiles
	cloned, copiedCount, err := s.coreSvc.CloneDomainToSubdomain(r.Context(), &ac.User, src, s.sitesBaseDir(), req.Prefix, wantFiles)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_, _ = s.syncDomainCaddy(r.Context(), cloned)

	wantPub := req.AutoPublish == nil || *req.AutoPublish
	var pubRes any
	if wantPub {
		parentID := cloned.ParentDomainID
		if pRes, pErr := s.hostingSvc.AttachHostnameToCloudflare(
			r.Context(), ac.User.ID, cloned.ID, parentID, cloned.Name, s.defaultTunnelTarget(), false,
		); pErr == nil {
			pubRes = pRes
		}
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.cloned", src.Name+" -> "+cloned.Name, r.RemoteAddr, fmt.Sprintf("files=%d", copiedCount))
	writeJSON(w, http.StatusCreated, map[string]any{
		"domain":       cloned,
		"copied_files": copiedCount,
		"publish":      pubRes,
	})
}

func (s *Server) handleDomainLogs(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	errorsOnly := r.URL.Query().Get("errors_only") == "1" || r.URL.Query().Get("errors_only") == "true"
	var entries []webstack.DomainLogEntry
	if s.siteRouter != nil {
		entries = s.siteRouter.DomainLogs(d.Name, errorsOnly)
	}
	if entries == nil {
		entries = []webstack.DomainLogEntry{}
	}
	// Also read up to 80 trailing lines of local PHP / error log if present (strictly refusing symlinks)
	phpErrorLines := []string{}
	safeReadRegular := func(p string) ([]byte, bool) {
		st, err := os.Lstat(p)
		if err != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return nil, false
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 {
			return nil, false
		}
		return b, true
	}
	candidates := []string{}
	if eff, err := filemgr.SafeJoin(d.EffectiveDocumentRoot(), "error_log"); err == nil {
		candidates = append(candidates, eff)
	}
	if rootErr, err := filemgr.SafeJoin(d.DocumentRoot, "error_log"); err == nil {
		candidates = append(candidates, rootErr)
	}
	if parentLogs, err := filemgr.SafeJoin(filepath.Dir(d.DocumentRoot), "logs/error.log"); err == nil {
		candidates = append(candidates, parentLogs)
	}
	for _, cand := range candidates {
		if b, ok := safeReadRegular(cand); ok {
			rawLines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(rawLines) > 80 {
				rawLines = rawLines[len(rawLines)-80:]
			}
			phpErrorLines = append(phpErrorLines, rawLines...)
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":         entries,
		"php_error_lines": phpErrorLines,
	})
}

func (s *Server) handleListDomainProtections(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	list, err := s.coreSvc.ListDomainProtections(r.Context(), d.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"protections": list})
}

func (s *Server) handleCreateDomainProtection(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	var req struct {
		PathPrefix string `json:"path_prefix"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		Realm      string `json:"realm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid protection payload"})
		return
	}
	prot, err := s.coreSvc.CreateDomainProtection(r.Context(), d.ID, req.PathPrefix, req.Username, req.Password, req.Realm)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.protection_added", d.Name+prot.PathPrefix, r.RemoteAddr, prot.Username)
	writeJSON(w, http.StatusCreated, map[string]any{"protection": prot})
}

func (s *Server) handleDeleteDomainProtection(w http.ResponseWriter, r *http.Request) {
	d, ac, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	pid := chi.URLParam(r, "pid")
	if err := s.coreSvc.DeleteDomainProtection(r.Context(), d.ID, pid); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "domain.protection_deleted", d.Name, r.RemoteAddr, pid)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleDomainDiskUsage(w http.ResponseWriter, r *http.Request) {
	d, _, ok := s.loadAuthorizedDomain(w, r)
	if !ok {
		return
	}
	bytes, count := filemgr.DirUsage(d.DocumentRoot)
	writeJSON(w, http.StatusOK, map[string]any{
		"bytes":      bytes,
		"size_mb":    float64(bytes) / (1024.0 * 1024.0),
		"file_count": count,
	})
}
