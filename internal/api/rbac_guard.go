package api

import (
	"context"
	"net/http"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

// requireAdmin enforces that the authenticated caller has the RoleAdmin role.
// Used to protect host-privileged operations (cron, app processes, git deploy) until OS user isolation is enabled.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	ac := getAuth(r)
	if ac == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return false
	}
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return false
	}
	return true
}

// canAccessOwner checks strict multi-tenant isolation:
// Admin -> all; Customer -> own resources only; Reseller -> own + direct customers' resources.
func (s *Server) canAccessOwner(ctx context.Context, actor *core.User, ownerID string) bool {
	if actor == nil {
		return false
	}
	if actor.Role == core.RoleAdmin {
		return true
	}
	if ownerID == "" {
		return false
	}
	if actor.ID == ownerID {
		return true
	}
	if actor.Role == core.RoleReseller {
		owner, err := s.coreSvc.GetUserByID(ctx, ownerID)
		return err == nil && owner != nil && owner.ParentID == actor.ID
	}
	return false
}

// requireOwnedRow verifies tenant access for a resource row by table name + ID and writes 403/404 if unauthorized.
func (s *Server) requireOwnedRow(w http.ResponseWriter, r *http.Request, table, id string) bool {
	ac := getAuth(r)
	if ac == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return false
	}
	if ac.User.Role == core.RoleAdmin {
		return true
	}

	var ownerID string
	var err error
	switch table {
	case "dns_records":
		err = s.store.Reader.QueryRowContext(r.Context(), `
			SELECT d.user_id FROM dns_records r JOIN domains d ON d.id = r.domain_id WHERE r.id = ?
		`, id).Scan(&ownerID)
	case "mailboxes":
		err = s.store.Reader.QueryRowContext(r.Context(), `
			SELECT d.user_id FROM mailboxes m JOIN domains d ON d.id = m.domain_id WHERE m.id = ?
		`, id).Scan(&ownerID)
	case "hosted_databases", "sftp_accounts", "backups", "backup_policies", "app_processes", "cron_jobs", "tunnels", "wordpress_sites", "git_deploys", "migration_jobs", "alert_channels":
		err = s.store.Reader.QueryRowContext(r.Context(), `SELECT user_id FROM `+table+` WHERE id = ?`, id).Scan(&ownerID)
	default:
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return false
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "resource not found"})
		return false
	}
	if !s.canAccessOwner(r.Context(), &ac.User, ownerID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: resource belongs to another tenant"})
		return false
	}
	return true
}

// requireAuthorizedDomainID verifies domainID belongs to actor (or actor is Admin / parent Reseller).
func (s *Server) requireAuthorizedDomainID(w http.ResponseWriter, r *http.Request, domainID string) (*core.Domain, bool) {
	ac := getAuth(r)
	if domainID == "" {
		return nil, true
	}
	dom, err := s.coreSvc.GetDomain(r.Context(), domainID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "domain not found"})
		return nil, false
	}
	if !s.coreSvc.CanAccessDomain(r.Context(), &ac.User, dom) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: domain belongs to another tenant"})
		return nil, false
	}
	return dom, true
}
