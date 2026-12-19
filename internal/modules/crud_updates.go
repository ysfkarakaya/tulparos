package modules

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/netguard"
)

// UpdateDNSRecord updates an existing DNS zone entry.
func (h *HostingService) UpdateDNSRecord(ctx context.Context, id string, rec DNSRecord) error {
	rec.RecordType = strings.ToUpper(strings.TrimSpace(rec.RecordType))
	rec.Name = strings.TrimSpace(rec.Name)
	rec.Value = strings.TrimSpace(rec.Value)
	if rec.RecordType == "" || rec.Name == "" || rec.Value == "" {
		return errors.New("type, name, and value are required")
	}
	if rec.TTL <= 0 {
		rec.TTL = 3600
	}
	res, err := h.store.Writer.ExecContext(ctx, `
		UPDATE dns_records SET record_type = ?, name = ?, value = ?, ttl = ?, priority = ? WHERE id = ?
	`, rec.RecordType, rec.Name, rec.Value, rec.TTL, rec.Priority, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("dns record not found")
	}
	return nil
}

// UpdateMailbox updates mailbox quota, hourly outbound limit, forwarder, and optional password.
func (h *HostingService) UpdateMailbox(ctx context.Context, id string, quotaMB, hourlyLimit int, forwardTo, newPassword string) error {
	if quotaMB <= 0 {
		quotaMB = 1024
	}
	if hourlyLimit <= 0 {
		hourlyLimit = 100
	}
	if strings.TrimSpace(newPassword) != "" {
		if len(newPassword) < 8 {
			return errors.New("password must be at least 8 characters")
		}
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return err
		}
		res, err := h.store.Writer.ExecContext(ctx, `
			UPDATE mailboxes SET quota_mb = ?, hourly_limit = ?, forward_to = ?, password_hash = ? WHERE id = ?
		`, quotaMB, hourlyLimit, strings.TrimSpace(forwardTo), hash, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errors.New("mailbox not found")
		}
		var addr string
		if h.store.Reader.QueryRowContext(ctx, `SELECT address FROM mailboxes WHERE id = ?`, id).Scan(&addr) == nil && addr != "" {
			_, _ = h.syncStalwartUpdateMailbox(ctx, addr, newPassword, quotaMB)
		}
		return nil
	}
	res, err := h.store.Writer.ExecContext(ctx, `
		UPDATE mailboxes SET quota_mb = ?, hourly_limit = ?, forward_to = ? WHERE id = ?
	`, quotaMB, hourlyLimit, strings.TrimSpace(forwardTo), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("mailbox not found")
	}
	var addr string
	if h.store.Reader.QueryRowContext(ctx, `SELECT address FROM mailboxes WHERE id = ?`, id).Scan(&addr) == nil && addr != "" {
		_, _ = h.syncStalwartUpdateMailbox(ctx, addr, "", quotaMB)
	}
	return nil
}

// UpdateDatabase updates remote_access flag and optionally rotates the database password.
func (h *HostingService) UpdateDatabase(ctx context.Context, id string, remoteAccess bool, newPassword string) error {
	return h.UpdateDatabaseRecord(ctx, id, nil, &remoteAccess, newPassword)
}

// Omitted PATCH fields stay unchanged. Reassignment cannot transfer ownership.
func (h *HostingService) UpdateDatabaseRecord(ctx context.Context, id string, domainID *string, remoteAccess *bool, newPassword string) error {
	var encrypted *string
	if newPassword != "" {
		if len(newPassword) < 8 {
			return errors.New("password must be at least 8 characters")
		}
		if h.vault == nil {
			return errors.New("vault unavailable")
		}
		secret, err := h.vault.Encrypt(newPassword)
		if err != nil {
			return err
		}
		encrypted = &secret
	}
	res, err := h.store.Writer.ExecContext(ctx, `UPDATE hosted_databases SET
  remote_access=COALESCE(?,remote_access),password_enc=COALESCE(?,password_enc),
  domain_id=CASE WHEN ? IS NULL THEN domain_id ELSE NULLIF(?,'') END
  WHERE id=? AND (COALESCE(?,'')='' OR EXISTS(SELECT 1 FROM domains d WHERE d.id=? AND d.user_id=hosted_databases.user_id))`, remoteAccess, encrypted, domainID, domainID, id, domainID, domainID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("database_owner_mismatch")
	}
	// Sync updated remote_access / password to live MariaDB / PostgreSQL engine
	if remoteAccess != nil || newPassword != "" {
		var engine, dbName, dbUser, passEnc string
		var rem int
		if qErr := h.store.Reader.QueryRowContext(ctx, `SELECT engine, db_name, db_user, password_enc, remote_access FROM hosted_databases WHERE id = ?`, id).Scan(&engine, &dbName, &dbUser, &passEnc, &rem); qErr == nil {
			passPlain := newPassword
			if passPlain == "" && h.vault != nil && passEnc != "" {
				if dec, dErr := h.vault.Decrypt(passEnc); dErr == nil {
					passPlain = dec
				}
			}
			_ = h.syncDatabaseAccessEngine(ctx, engine, dbName, dbUser, passPlain, rem == 1)
		}
	}
	return nil
}

// UpdateSFTPAccount updates quota, read_only mode, and optional password for an SFTPGo account.
func (h *HostingService) UpdateSFTPAccount(ctx context.Context, id string, quotaMB int, readOnly bool, newPassword string) error {
	if quotaMB <= 0 {
		quotaMB = 5120
	}
	ro := 0
	if readOnly {
		ro = 1
	}
	if strings.TrimSpace(newPassword) != "" {
		if len(newPassword) < 8 {
			return errors.New("password must be at least 8 characters")
		}
		enc := newPassword
		if h.vault != nil {
			var err error
			enc, err = h.vault.Encrypt(newPassword)
			if err != nil {
				return err
			}
		}
		_, err := h.store.Writer.ExecContext(ctx, `UPDATE sftp_accounts SET quota_mb = ?, read_only = ?, password_enc = ? WHERE id = ?`, quotaMB, ro, enc, id)
		if err == nil {
			var uname, homeDir string
			if h.store.Reader.QueryRowContext(ctx, `SELECT username, home_dir FROM sftp_accounts WHERE id = ?`, id).Scan(&uname, &homeDir) == nil && uname != "" {
				_, _ = h.syncSFTPGoUpdateUser(ctx, uname, newPassword, homeDir, quotaMB, readOnly)
			}
		}
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `UPDATE sftp_accounts SET quota_mb = ?, read_only = ? WHERE id = ?`, quotaMB, ro, id)
	if err == nil {
		var uname, homeDir string
		if h.store.Reader.QueryRowContext(ctx, `SELECT username, home_dir FROM sftp_accounts WHERE id = ?`, id).Scan(&uname, &homeDir) == nil && uname != "" {
			_, _ = h.syncSFTPGoUpdateUser(ctx, uname, "", homeDir, quotaMB, readOnly)
		}
	}
	return err
}

// UpdateCronJob edits name, schedule, command, and enabled state of a scheduled task.
func (h *HostingService) UpdateCronJob(ctx context.Context, id, name, schedule, command string, enabled bool) error {
	if !validBackupSchedule(schedule) { return errors.New("invalid cron schedule") }
	name = strings.TrimSpace(name)
	schedule = strings.TrimSpace(schedule)
	command = strings.TrimSpace(command)
	if name == "" || schedule == "" || command == "" {
		return errors.New("name, schedule, and command are required")
	}
	en := 0
	if enabled {
		en = 1
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE cron_jobs SET name = ?, schedule = ?, command = ?, enabled = ? WHERE id = ?
	`, name, schedule, command, en, id)
	return err
}

// UpdateTunnel edits tunnel name, public hostname, local target, and optional encrypted token.
func (h *HostingService) UpdateTunnel(ctx context.Context, id, name, hostname, localTarget, newToken string) error {
	name = strings.TrimSpace(name)
	hostname = strings.TrimSpace(hostname)
	localTarget = strings.TrimSpace(localTarget)
	if name == "" || hostname == "" || localTarget == "" {
		return errors.New("name, public hostname, and local target are required")
	}
	if strings.TrimSpace(newToken) != "" && h.vault != nil {
		enc, err := h.vault.Encrypt(strings.TrimSpace(newToken))
		if err != nil {
			return err
		}
		_, err = h.store.Writer.ExecContext(ctx, `
			UPDATE tunnels SET name = ?, public_hostname = ?, local_target = ?, token_enc = ? WHERE id = ?
		`, name, hostname, localTarget, enc, id)
		if err == nil {
			h.SyncTunnelIngress(ctx, id, hostname, localTarget)
		}
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE tunnels SET name = ?, public_hostname = ?, local_target = ? WHERE id = ?
	`, name, hostname, localTarget, id)
	if err == nil {
		h.SyncTunnelIngress(ctx, id, hostname, localTarget)
	}
	return err
}

// UpdateGitDeploy edits repository URL, branch, and build command.
func (h *HostingService) UpdateGitDeploy(ctx context.Context, id, repoURL, branch, buildCmd string) error {
	repoURL = strings.TrimSpace(repoURL)
	branch = strings.TrimSpace(branch)
	if repoURL == "" || branch == "" {
		return errors.New("repository URL and branch are required")
	}
	if err := ValidateGitSource(repoURL, branch); err != nil {
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE git_deploys SET repo_url = ?, branch = ?, build_cmd = ? WHERE id = ?
	`, repoURL, branch, strings.TrimSpace(buildCmd), id)
	return err
}

// UpdateAlertChannel edits an alert channel's name, target, events, enabled flag, and optional secret.
func (h *HostingService) UpdateAlertChannel(ctx context.Context, id, name, target, events, newSecret string, enabled bool) error {
	name = strings.TrimSpace(name)
	target = strings.TrimSpace(target)
	if name == "" || target == "" {
		return errors.New("name and target are required")
	}
	var provider, ownerID string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT provider, user_id FROM alert_channels WHERE id = ?`, id).Scan(&provider, &ownerID); err != nil {
		return errors.New("alert channel not found")
	}
	allowPrivate := false
	var role string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, ownerID).Scan(&role); err == nil && role == core.RoleAdmin {
		allowPrivate = true
	}
	provLower := strings.ToLower(strings.TrimSpace(provider))
	if provLower == "webhook" || provLower == "discord" || (provLower == "telegram" && (strings.HasPrefix(strings.ToLower(target), "http://") || strings.HasPrefix(strings.ToLower(target), "https://"))) {
		if _, err := netguard.ValidateOutboundURL(target, allowPrivate); err != nil {
			return fmt.Errorf("alert target blocked by SSRF policy: %w", err)
		}
	}
	en := 0
	if enabled {
		en = 1
	}
	if strings.TrimSpace(newSecret) != "" && h.vault != nil {
		enc, err := h.vault.Encrypt(strings.TrimSpace(newSecret))
		if err != nil {
			return err
		}
		_, err = h.store.Writer.ExecContext(ctx, `
			UPDATE alert_channels SET name = ?, target = ?, events = ?, enabled = ?, secret_enc = ? WHERE id = ?
		`, name, target, events, en, enc, id)
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE alert_channels SET name = ?, target = ?, events = ?, enabled = ? WHERE id = ?
	`, name, target, events, en, id)
	return err
}

// UpdateRemoteNode edits a remote node's display name, host, and agent port.
func (h *HostingService) UpdateRemoteNode(ctx context.Context, id, name, host string, port int) error {
	name = strings.TrimSpace(name)
	host = strings.TrimSpace(host)
	if name == "" || host == "" {
		return errors.New("node name and host are required")
	}
	if port <= 0 {
		port = 8443
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE remote_nodes SET name = ?, host = ?, port = ? WHERE id = ?
	`, name, host, port, id)
	return err
}

// DeleteMigration removes a historical migration job record.
func (h *HostingService) DeleteMigration(ctx context.Context, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM migration_jobs WHERE id = ?`, id)
	return err
}
