package api

import (
	"net/http"

	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/modules"
)

func (s *Server) serverModeLabel() string {
	if s.cfg.Sandbox {
		return "sandbox"
	}
	return "production"
}

func (s *Server) handleSystemAbout(w http.ResponseWriter, r *http.Request) {
	info := modules.GetSystemAbout(r.Context(), s.serverModeLabel(), s.cfg.DataDir)
	writeJSON(w, http.StatusOK, map[string]any{"about": info})
}

func (s *Server) handleSystemUpdateCheck(w http.ResponseWriter, r *http.Request) {
	info := modules.CheckForUpdates(r.Context(), s.serverModeLabel(), s.cfg.DataDir)
	writeJSON(w, http.StatusOK, map[string]any{"about": info})
}

func (s *Server) handleSystemUpdateApply(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	res, err := modules.ApplyGitUpdate(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.update_applied", res.PreviousCommit+" -> "+res.NewCommit, r.RemoteAddr, "")
	info := modules.CheckForUpdates(r.Context(), s.serverModeLabel(), s.cfg.DataDir)
	writeJSON(w, http.StatusOK, map[string]any{"result": res, "about": info})
}
