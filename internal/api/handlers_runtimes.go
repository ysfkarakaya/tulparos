package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

func (s *Server) runtimesBaseDir() string {
	return filepath.Join(s.cfg.DataDir, "runtimes")
}

func (s *Server) handleListRuntimes(w http.ResponseWriter, r *http.Request) {
	list, err := s.hostingSvc.ListRuntimes(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runtimes": list})
}

func (s *Server) handleCheckRuntimeUpdates(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	autoUpdated, list, err := s.hostingSvc.CheckRuntimeUpdates(r.Context(), s.runtimesBaseDir())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "runtime.check_updates", "catalog", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"auto_updated": autoUpdated,
		"runtimes":     list,
	})
}

func (s *Server) handleInstallRuntime(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	rt, err := s.hostingSvc.InstallOrUpdateRuntime(r.Context(), id, s.runtimesBaseDir())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "runtime.installed", rt.ID+" ("+rt.InstalledVersion+")", r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"runtime": rt})
}

func (s *Server) handleSetDefaultRuntime(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	rt, err := s.hostingSvc.SetDefaultRuntime(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "runtime.set_default", rt.ID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"runtime": rt})
}

func (s *Server) handlePatchRuntime(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		AutoUpdate        bool   `json:"auto_update"`
		MemoryLimit       string `json:"memory_limit"`
		UploadMaxFilesize string `json:"upload_max_filesize"`
		MaxExecutionTime  int    `json:"max_execution_time"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	rt, err := s.hostingSvc.UpdateRuntimeSettings(r.Context(), id, req.AutoUpdate, req.MemoryLimit, req.UploadMaxFilesize, req.MaxExecutionTime)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "runtime.updated", rt.ID, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"runtime": rt})
}

func (s *Server) handleUninstallRuntime(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.hostingSvc.UninstallRuntime(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "runtime.uninstalled", id, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "uninstalled"})
}
