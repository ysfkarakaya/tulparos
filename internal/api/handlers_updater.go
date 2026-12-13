package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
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

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	jobs, err := s.hostingSvc.ListJobs(r.Context(), 60)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.hostingSvc.CancelJob(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

func (s *Server) handleSystemReconcile(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	srRunning := false
	srAddr := ""
	if s.siteRouter != nil {
		st := s.siteRouter.Status()
		srRunning = st.Running
		srAddr = st.ListenAddr
	}
	rep, err := s.hostingSvc.ReconcileSystem(r.Context(), modules.ReconcileInput{
		Sandbox:           s.cfg.Sandbox,
		SiteRouterRunning: srRunning,
		SiteRouterAddr:    srAddr,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": rep})
}
