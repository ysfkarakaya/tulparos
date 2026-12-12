package modules

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

// Validate every term, including the ones that follow a valid list element.
func validBackupSchedule(expr string) bool {
	limits := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	fields := strings.Fields(expr)
	if len(fields) != len(limits) || len(expr) > 256 {
		return false
	}
	for i, field := range fields {
		for _, term := range strings.Split(field, ",") {
			base, step, hasStep := strings.Cut(term, "/")
			if hasStep {
				n, err := strconv.Atoi(step)
				if err != nil || n < 1 || base != "*" && !strings.Contains(base, "-") {
					return false
				}
			}
			if base == "*" {
				continue
			}
			lo, hi, isRange := strings.Cut(base, "-")
			x, err := strconv.Atoi(lo)
			if err != nil || x < limits[i][0] || x > limits[i][1] {
				return false
			}
			if isRange {
				y, err := strconv.Atoi(hi)
				if err != nil || y < x || y > limits[i][1] || i == 4 && y == 7 {
					return false
				}
			}
		}
	}
	return true
}

func validBackupOptions(scope, target string) bool {
	switch scope {
	case "files", "full", "database", "snapshot":
	default:
		return false
	}
	switch target {
	case "local", "s3", "r2", "sftp":
		return true
	}
	return false
}

// A late tick or restart catches the newest due slot only, with a 24-hour bound.
// Cron fields refer to the server clock. The persistent claim uses UTC.
func backupSlot(p BackupPolicy, now time.Time) (time.Time, bool) {
	if !p.Enabled || !validBackupSchedule(p.ScheduleCron) {
		return time.Time{}, false
	}
	created, err := time.Parse(time.RFC3339, p.CreatedAt)
	if err != nil {
		return time.Time{}, false
	}
	after := created.Truncate(time.Minute).Add(-time.Minute)
	if resumed, err := time.Parse(time.RFC3339, p.ResumedAt); err == nil && resumed.After(after) {
		after = resumed.Truncate(time.Minute)
	}
	if p.LastRunAt != "" {
		last, err := time.Parse(time.RFC3339, p.LastRunAt)
		if err != nil {
			return time.Time{}, false
		}
		if last.After(after) {
			after = last
		}
	}
	slot := now.Truncate(time.Minute)
	for i := 0; i < 1440 && slot.After(after); i++ {
		if CronMatches(p.ScheduleCron, slot) {
			return slot, true
		}
		slot = slot.Add(-time.Minute)
	}
	return time.Time{}, false
}

func (h *HostingService) runBackupClock(ctx context.Context, sandbox bool) {
	_, err := h.store.Writer.ExecContext(ctx, "UPDATE backup_policies SET last_status='interrupted' WHERE last_status='running'")
	if err != nil {
		slog.Warn("backup recovery", "error", err)
	}
	for ctx.Err() == nil {
		h.RunDueBackupPolicies(ctx, time.Now(), sandbox)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute))):
		}
	}
}

func (h *HostingService) RunDueBackupPolicies(ctx context.Context, now time.Time, sandbox bool) int {
	policies, err := h.ListBackupPolicies(ctx, &core.User{Role: core.RoleAdmin})
	if err != nil {
		slog.Error("backup schedules unavailable", "error", err)
		return 0
	}
	count := 0
	for _, p := range policies {
		if ctx.Err() != nil {
			break
		}
		slot, due := backupSlot(p, now)
		if !due {
			continue
		}
		stamp := slot.UTC().Format(time.RFC3339)
		result, err := h.store.Writer.ExecContext(ctx, `UPDATE backup_policies SET last_run_at=?,last_status='running'
     WHERE id=? AND enabled=1 AND last_status!='running' AND (last_run_at IS NULL OR last_run_at<?)`, stamp, p.ID, stamp)
		if err != nil {
			slog.Error("backup claim failed", "policy", p.ID, "error", err)
			continue
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			continue
		}
		count++
		status, runErr := h.runScheduledBackup(ctx, p, slot, sandbox)
		if ctx.Err() != nil {
			break
		}
		if _, err = h.store.Writer.ExecContext(ctx, "UPDATE backup_policies SET last_status=? WHERE id=? AND last_run_at=?", status, p.ID, stamp); err != nil {
			slog.Error("backup status update", "error", err)
		}
		if runErr != nil {
			slog.Warn("scheduled backup", "policy", p.ID, "state", status, "error", runErr)
			h.AddNotification(ctx, p.UserID, "warn", "backup", "Yedek takvimi · "+p.DomainName, status+" · "+p.ScheduleCron, "/backups")
		}
	}
	return count
}

func (h *HostingService) runScheduledBackup(ctx context.Context, p BackupPolicy, slot time.Time, sandbox bool) (string, error) {
	if !validBackupOptions(p.Scope, p.Target) || p.RetentionCount < 1 {
		return "failed", errors.New("invalid policy")
	}
	if sandbox && (p.Target != "local" || p.Scope == "snapshot" && backupRepository("local") != "") {
		return "skipped", errors.New("remote backups disabled in sandbox")
	}
	svc := core.NewService(h.store, h.vault)
	actor, err := svc.GetUserByID(ctx, p.UserID)
	if err != nil || actor.Status != "active" {
		return "skipped", errors.New("inactive account")
	}
	var domain *core.Domain
	if p.DomainID != "" {
		domain, err = svc.GetDomain(ctx, p.DomainID)
		if err != nil || domain == nil || !svc.CanAccessDomain(ctx, actor, domain) {
			return "skipped", errors.New("domain no longer accessible")
		}
	} else if actor.Role != core.RoleAdmin || p.DomainName != "panel-all" {
		return "skipped", errors.New("panel access denied")
	}
	b, err := h.CreateBackup(ctx, actor, domain, p.Target, p.Scope)
	if err != nil {
		return "failed", err
	}
	// CreateBackup has already read the completed archive back before returning.
	_, err = h.store.Writer.ExecContext(ctx, "INSERT INTO scheduled_backups(backup_id,policy_id,slot) VALUES(?,?,?)", b.ID, p.ID, slot.Unix())
	if err != nil {
		return "retention_warning", err
	}
	if domain != nil && os.Getenv("TULPAR_BACKUP_DRILL") == "1" {
		if _, err = h.RehearseBackup(ctx, b.ID); err != nil {
			return "failed", err
		}
	}
	if err = h.pruneScheduled(ctx, p, b.Engine); err != nil {
		return "retention_warning", err
	}
	return "completed", nil
}

func (h *HostingService) pruneScheduled(ctx context.Context, p BackupPolicy, engine string) error {
	rows, err := h.store.Reader.QueryContext(ctx, `SELECT b.id,b.archive_path,b.snapshot_id FROM scheduled_backups s
 JOIN backups b ON b.id=s.backup_id WHERE s.policy_id=? AND b.user_id=? AND COALESCE(b.domain_id,'')=?
 AND b.target=? AND b.scope=? AND b.engine=? AND b.status='completed'
 ORDER BY s.slot DESC LIMIT -1 OFFSET ?`, p.ID, p.UserID, p.DomainID, p.Target, p.Scope, engine, p.RetentionCount)
	if err != nil {
		return err
	}
	defer rows.Close()
	type old struct{ id, path, snapshot string }
	var expired []old
	for rows.Next() {
		var b old
		if err = rows.Scan(&b.id, &b.path, &b.snapshot); err != nil {
			return err
		}
		expired = append(expired, b)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, b := range expired {
		var active int
		if err = h.store.Reader.QueryRowContext(ctx, "SELECT enabled FROM backup_policies WHERE id=?", p.ID).Scan(&active); err != nil || active != 1 {
			return err
		}
		switch engine {
		case "zip-local":
			if filepath.Clean(filepath.Dir(b.path)) != filepath.Clean(h.backupsDir) || !strings.HasSuffix(b.path, "-"+b.snapshot+".zip") {
				return errors.New("invalid scheduled archive path")
			}
			if err = os.Remove(b.path); err != nil && !os.IsNotExist(err) {
				return err
			}
		case "restic":
			repo := backupRepository(p.Target)
			if _, err = hex.DecodeString(b.snapshot); err != nil || len(b.snapshot) != 64 || repo == "" {
				return errors.New("retention requires a full restic snapshot ID")
			}
			if err = resticCommand(ctx, repo, "forget", b.snapshot).Run(); err != nil {
				return fmt.Errorf("forget snapshot: %w", err)
			}
		default:
			return errors.New("unknown archive engine")
		}
		if _, err = h.store.Writer.ExecContext(ctx, "DELETE FROM backups WHERE id=?", b.id); err != nil {
			return err
		}
	}
	return nil
}
