package api

import (
	"context"
	"path/filepath"
	"runtime"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/installer"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

// ensureTenantOSUser provisions a dedicated Linux system user (tulpar_u_<username>)
// for non-admin hosting accounts on live Linux hosts and records it in install-manifest.json
// so Zero-Trace uninstall cleans it up cleanly. Returns "" on Windows, sandbox, or admin accounts.
func (s *Server) ensureTenantOSUser(ctx context.Context, u *core.User) string {
	if s.cfg.Sandbox || runtime.GOOS != "linux" || u == nil || u.Role == core.RoleAdmin {
		return ""
	}
	osUser := webstack.TenantOSUsername(u.Username)
	if err := s.adapter.EnsureUser(ctx, osUser); err != nil {
		if s.logger != nil {
			s.logger.Warn("tenant OS user provision failed; falling back to shared unprivileged PHP user", "user", osUser, "err", err)
		}
		return ""
	}
	if mf, mErr := installer.LoadManifest(filepath.Dir(s.cfg.DataDir)); mErr == nil && mf != nil {
		mf.RecordOSUser(osUser)
		_ = mf.Save()
	}
	return osUser
}

// cleanupTenantOSUser stops isolated PHP pools and removes the Linux OS user for a deleted tenant.
func (s *Server) cleanupTenantOSUser(ctx context.Context, u *core.User) {
	if u == nil {
		return
	}
	if s.fcgiMgr != nil {
		s.fcgiMgr.StopTenantPools(u.ID)
	}
	if s.cfg.Sandbox || runtime.GOOS != "linux" || u.Role == core.RoleAdmin {
		return
	}
	osUser := webstack.TenantOSUsername(u.Username)
	_ = s.adapter.RemoveUser(ctx, osUser)
	if mf, mErr := installer.LoadManifest(filepath.Dir(s.cfg.DataDir)); mErr == nil && mf != nil {
		mf.RemoveOSUser(osUser)
		_ = mf.Save()
	}
}
