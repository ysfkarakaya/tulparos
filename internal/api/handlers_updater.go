package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/installer"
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

func (s *Server) handleSystemUpdateRelease(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	if s.cfg.Sandbox {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "sandbox mode active: release binary self-update is disabled to protect the development host",
		})
		return
	}

	rootDir := filepath.Dir(s.cfg.DataDir)
	jobID := s.hostingSvc.StartJob(r.Context(), "system_release_update", "tulparos", "downloading latest GitHub release")
	mgr := installer.NewManager(s.adapter)
	res, err := mgr.UpdateFromLatestRelease(r.Context(), installer.LatestReleaseUpdateOptions{
		RootDir:  rootDir,
		RepoSlug: modules.DefaultGitHubRepo,
		APIBase:  modules.GitHubAPIBase,
	})
	if err != nil {
		s.hostingSvc.FinishJob(r.Context(), jobID, "failed", err.Error(), nil)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.hostingSvc.FinishJob(r.Context(), jobID, "completed", fmt.Sprintf("updated to %s (restart service to activate)", res.TagName), map[string]any{
		"tag_name":    res.TagName,
		"asset_name":  res.AssetName,
		"binary_path": res.BinaryPath,
	})
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.release_updated", res.TagName, r.RemoteAddr, "")
	info := modules.CheckForUpdates(r.Context(), s.serverModeLabel(), s.cfg.DataDir)
	writeJSON(w, http.StatusOK, map[string]any{"result": res, "about": info, "job_id": jobID})
}

// handleSystemRestart triggers an asynchronous restart of TulparOS-Core so staged binary
// updates become active with minimal downtime after responding cleanly to the browser.
func (s *Server) handleSystemRestart(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	if s.cfg.Sandbox {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "sandbox mode active: OS service restart is disabled",
		})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.restart_requested", "TulparOS-Core", extractClientIP(r), "")
	writeJSON(w, http.StatusAccepted, map[string]any{"restarting": true, "service": "TulparOS-Core"})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(350 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = s.adapter.RestartService(ctx, "TulparOS-Core")
	}()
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
