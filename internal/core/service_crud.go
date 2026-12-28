package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/netguard"
)

// UpdatePackage modifies an existing hosting package owned by the actor (or any package for admins).
func (s *Service) UpdatePackage(ctx context.Context, actor *User, id string, p Package) (*Package, error) {
	if actor.Role == RoleCustomer {
		return nil, errors.New("forbidden: customers cannot edit packages")
	}
	var ownerID string
	if err := s.store.Reader.QueryRowContext(ctx, `SELECT owner_id FROM packages WHERE id = ?`, id).Scan(&ownerID); err != nil {
		return nil, errors.New("package not found")
	}
	if actor.Role == RoleReseller && ownerID != actor.ID {
		return nil, errors.New("forbidden: you can only edit your own packages")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return nil, errors.New("package name is required")
	}
	if p.QuotaPolicy != "hard" {
		p.QuotaPolicy = "soft"
	}
	if len(p.AllowedRuntimes) == 0 {
		p.AllowedRuntimes = []string{"static", "php", "node"}
	}
	rtJSON, _ := json.Marshal(p.AllowedRuntimes)

	_, err := s.store.Writer.ExecContext(ctx, `
		UPDATE packages
		SET name = ?, disk_mb = ?, bandwidth_mb = ?, max_inodes = ?, quota_policy = ?,
		    max_domains = ?, max_subdomains = ?, max_databases = ?, max_mailboxes = ?,
		    hourly_mail_limit = ?, max_ftp_accounts = ?, max_cron_jobs = ?,
		    cpu_limit_pct = ?, ram_limit_mb = ?, allowed_runtimes_json = ?
		WHERE id = ?
	`, p.Name, p.DiskMB, p.BandwidthMB, p.MaxInodes, p.QuotaPolicy,
		p.MaxDomains, p.MaxSubdomains, p.MaxDatabases, p.MaxMailboxes,
		p.HourlyMailLimit, p.MaxFTPAccounts, p.MaxCronJobs,
		p.CPULimitPct, p.RAMLimitMB, string(rtJSON), id)
	if err != nil {
		return nil, err
	}
	p.ID = id
	p.OwnerID = ownerID
	return &p, nil
}

// DeletePackage deletes a hosting package if no active accounts are assigned to it.
func (s *Service) DeletePackage(ctx context.Context, actor *User, id string) error {
	if actor.Role == RoleCustomer {
		return errors.New("forbidden: customers cannot delete packages")
	}
	var ownerID string
	if err := s.store.Reader.QueryRowContext(ctx, `SELECT owner_id FROM packages WHERE id = ?`, id).Scan(&ownerID); err != nil {
		return errors.New("package not found")
	}
	if actor.Role == RoleReseller && ownerID != actor.ID {
		return errors.New("forbidden: you can only delete your own packages")
	}
	var assigned int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM subscriptions WHERE package_id = ?`, id).Scan(&assigned)
	if assigned > 0 {
		return fmt.Errorf("cannot delete package: %d account(s) currently assigned; reassign them first", assigned)
	}
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM packages WHERE id = ?`, id)
	return err
}

// UpdateUser updates an account's email, optional password, role (admin only), and assigned package.
func (s *Service) UpdateUser(ctx context.Context, actor *User, targetID, email, newPassword, role, packageID string) (*User, error) {
	target, err := s.GetUserByID(ctx, targetID)
	if err != nil {
		return nil, errors.New("account not found")
	}
	if target.ID != actor.ID && !CanManageUser(actor, target) {
		return nil, errors.New("forbidden: cannot edit this account")
	}

	email = strings.TrimSpace(email)
	if email == "" {
		email = target.Email
	}
	nextRole := target.Role
	if actor.Role == RoleAdmin && target.ID != actor.ID && (role == RoleReseller || role == RoleCustomer) {
		nextRole = role
	}

	if strings.TrimSpace(newPassword) != "" {
		if len(newPassword) < 8 {
			return nil, errors.New("password must be at least 8 characters")
		}
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return nil, err
		}
		if _, err := s.store.Writer.ExecContext(ctx, `UPDATE users SET email = ?, role = ?, password_hash = ? WHERE id = ?`, email, nextRole, hash, targetID); err != nil {
			return nil, err
		}
		// Revoke existing sessions whenever password changes so stolen tokens cannot persist.
		_, _ = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, targetID)
	} else {
		if _, err := s.store.Writer.ExecContext(ctx, `UPDATE users SET email = ?, role = ? WHERE id = ?`, email, nextRole, targetID); err != nil {
			return nil, err
		}
		if nextRole != target.Role {
			_, _ = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, targetID)
		}
	}

	if strings.TrimSpace(packageID) != "" {
		if actor.Role == RoleCustomer || (actor.Role != RoleAdmin && target.ID == actor.ID) {
			return nil, errors.New("forbidden: cannot modify hosting package")
		}
		var pkgOwnerID string
		if err := s.store.Reader.QueryRowContext(ctx, `SELECT owner_id FROM packages WHERE id = ?`, packageID).Scan(&pkgOwnerID); err != nil {
			return nil, errors.New("package not found")
		}
		if actor.Role == RoleReseller && pkgOwnerID != actor.ID {
			return nil, errors.New("forbidden: resellers can only assign their own packages")
		}
		var subCount int
		_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM subscriptions WHERE user_id = ?`, targetID).Scan(&subCount)
		if subCount > 0 {
			_, _ = s.store.Writer.ExecContext(ctx, `UPDATE subscriptions SET package_id = ? WHERE user_id = ?`, packageID, targetID)
		} else {
			_, _ = s.store.Writer.ExecContext(ctx, `INSERT INTO subscriptions (user_id, package_id) VALUES (?, ?)`, targetID, packageID)
		}
	}
	return s.GetUserByID(ctx, targetID)
}

// DeleteUser removes a managed reseller or customer account (never self or root admin).
func (s *Service) DeleteUser(ctx context.Context, actor *User, targetID string) error {
	if actor.ID == targetID {
		return errors.New("cannot delete your own active account")
	}
	target, err := s.GetUserByID(ctx, targetID)
	if err != nil {
		return errors.New("account not found")
	}
	if target.Role == RoleAdmin {
		return errors.New("cannot delete an admin account")
	}
	if !CanManageUser(actor, target) {
		return errors.New("forbidden: cannot delete this account")
	}
	_, err = s.store.Writer.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, targetID)
	return err
}

// UpdateWebhook updates an outbound webhook's name, target URL, and enabled flag.
func (s *Service) UpdateWebhook(ctx context.Context, userID, id, name, targetURL string, enabled bool) error {
	name = strings.TrimSpace(name)
	targetURL = strings.TrimSpace(targetURL)
	if name == "" || targetURL == "" {
		return errors.New("webhook name and URL are required")
	}
	allowPrivate := false
	if u, uErr := s.GetUserByID(ctx, userID); uErr == nil && u != nil && u.Role == RoleAdmin {
		allowPrivate = true
	}
	if _, err := netguard.ValidateOutboundURL(targetURL, allowPrivate); err != nil {
		return fmt.Errorf("invalid webhook URL: %w", err)
	}
	en := 0
	if enabled {
		en = 1
	}
	res, err := s.store.Writer.ExecContext(ctx, `
		UPDATE webhooks SET name = ?, url = ?, enabled = ? WHERE id = ? AND user_id = ?
	`, name, targetURL, en, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("webhook not found")
	}
	return nil
}
