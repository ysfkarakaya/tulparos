package modules

import (
	"archive/zip"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/filemgr"
)

// --- 1. 1-Click Backup Restore & Retention Policies ---

// BackupPolicy defines an automatic scheduled backup + retention pruning rule.
type BackupPolicy struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	DomainID       string `json:"domain_id,omitempty"`
	DomainName     string `json:"domain_name"`
	ScheduleCron   string `json:"schedule_cron"`
	Scope          string `json:"scope"`
	Target         string `json:"target"`
	RetentionCount int    `json:"retention_count"`
	Enabled        bool   `json:"enabled"`
	LastRunAt      string `json:"last_run_at,omitempty"`
	LastStatus     string `json:"last_status,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// RestoreResult describes the verified outcome of a 1-click backup restore.
type RestoreResult struct {
	BackupID       string   `json:"backup_id"`
	DomainName     string   `json:"domain_name"`
	RestoredFiles  int      `json:"restored_files"`
	ImportedSQL    []string `json:"imported_sql"`
	PendingSQL     []string `json:"pending_sql"`
	SafetySnapshot string   `json:"safety_snapshot,omitempty"`
	Status         string   `json:"status"`
}

// RestoreBackup safely verifies and restores a local ZIP or remote Restic backup archive into domain.DocumentRoot.
func (h *HostingService) RestoreBackup(ctx context.Context, actor *core.User, backupID string, targetDomain *core.Domain) (*RestoreResult, error) {
	var archivePath, engine, target, snapshot, domName, scope string
	var domID sql.NullString
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT archive_path, engine, target, snapshot_id, domain_name, scope, domain_id
		FROM backups WHERE id = ?
	`, backupID).Scan(&archivePath, &engine, &target, &snapshot, &domName, &scope, &domID)
	if err != nil {
		return nil, errors.New("backup record not found")
	}
	if !domID.Valid || domID.String == "" {
		return nil, errors.New("panel archives cannot be restored into a single domain")
	}
	if targetDomain == nil {
		return nil, errors.New("a target domain is required for 1-click restore")
	}

	jobID := h.StartJob(ctx, "backup.restore", targetDomain.Name, "Verifying archive before restore")
	fail := func(e error) (*RestoreResult, error) {
		h.FinishJob(ctx, jobID, JobStatusFailed, e.Error(), map[string]any{"backup_id": backupID})
		return nil, e
	}

	zipToOpen := archivePath
	tempCleanup := ""
	if engine == "restic" {
		repo := backupRepository(target)
		if repo == "" || snapshot == "" {
			return fail(errors.New("restic repository or snapshot ID missing"))
		}
		tmpFile, tErr := os.CreateTemp("", "tulpar-restore-*.zip")
		if tErr != nil {
			return fail(tErr)
		}
		tmpPath := tmpFile.Name()
		cmd := resticCommand(ctx, repo, "dump", snapshot, "/backup.zip")
		cmd.Stdout = tmpFile
		runErr := cmd.Run()
		_ = tmpFile.Close()
		if runErr != nil {
			_ = os.Remove(tmpPath)
			return fail(fmt.Errorf("restic dump failed: %w", runErr))
		}
		zipToOpen = tmpPath
		tempCleanup = tmpPath
		defer func() { _ = os.Remove(tempCleanup) }()
	}

	if _, vErr := verifyZipArchive(zipToOpen); vErr != nil {
		return fail(fmt.Errorf("cannot restore corrupt backup archive: %w", vErr))
	}

	h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 35, "Creating pre-restore safety snapshot")
	safetyPath := ""
	if scope != "database" {
		entries, readErr := os.ReadDir(targetDomain.DocumentRoot)
		if readErr != nil && !os.IsNotExist(readErr) {
			return fail(fmt.Errorf("cannot inspect restore destination: %w", readErr))
		}
		if len(entries) > 0 {
			// Reuse the verified, listed backup format so the previous state can be recovered.
			safety, err := h.CreateBackup(ctx, actor, targetDomain, "local", "files")
			if err != nil {
				return fail(fmt.Errorf("pre-restore file backup failed: %w", err))
			}
			safetyPath = safety.ArchivePath
		}
	}

	zr, err := zip.OpenReader(zipToOpen)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = zr.Close() }()

	if err := os.MkdirAll(targetDomain.DocumentRoot, 0o750); err != nil {
		return fail(err)
	}

	h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 65, "Restoring site files & SQL dumps")
	restoredFiles := 0
	importedSQL := []string{}
	pendingSQL := []string{}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(strings.TrimLeft(f.Name, "/"))
		if strings.HasPrefix(name, "files/") {
			rel := strings.TrimPrefix(name, "files/")
			if rel == "" {
				continue
			}
			dest, jErr := filemgr.SafeJoin(targetDomain.DocumentRoot, rel)
			if jErr != nil {
				return fail(fmt.Errorf("zip-slip blocked during restore: %s", f.Name))
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
				return fail(err)
			}
			rc, oErr := f.Open()
			if oErr != nil {
				return fail(oErr)
			}
			out, cErr := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
			if cErr != nil {
				_ = rc.Close()
				return fail(cErr)
			}
			_, cpErr := io.Copy(out, rc)
			if closeErr := out.Close(); cpErr == nil {
				cpErr = closeErr
			}
			_ = rc.Close()
			if cpErr != nil {
				return fail(cpErr)
			}
			restoredFiles++
		} else if strings.HasPrefix(name, "databases/") && strings.HasSuffix(strings.ToLower(name), ".sql") {
			sqlBase := filepath.Base(name)
			tmpSQL, tErr := os.CreateTemp("", "tulpar-sql-*.sql")
			if tErr != nil {
				pendingSQL = append(pendingSQL, sqlBase)
				continue
			}
			rc, oErr := f.Open()
			if oErr == nil {
				_, _ = io.Copy(tmpSQL, rc)
				_ = rc.Close()
			}
			_ = tmpSQL.Close()
			importedDB, _, _ := h.tryImportMigrationSQL(ctx, actor.ID, targetDomain.Name, tmpSQL.Name())
			if importedDB != "" {
				importedSQL = append(importedSQL, importedDB)
			} else {
				// Save SQL copy inside _restored_sql folder so operator has immediate access
				sqlSaveDir := filepath.Join(targetDomain.DocumentRoot, "_restored_sql")
				_ = os.MkdirAll(sqlSaveDir, 0o750)
				if b, rErr := os.ReadFile(tmpSQL.Name()); rErr == nil {
					_ = os.WriteFile(filepath.Join(sqlSaveDir, sqlBase), b, 0o640)
				}
				pendingSQL = append(pendingSQL, sqlBase)
			}
			_ = os.Remove(tmpSQL.Name())
		}
	}

	status := "completed"
	if restoredFiles == 0 && len(importedSQL) == 0 && len(pendingSQL) == 0 {
		return fail(errors.New("archive has no restorable domain files or SQL dumps"))
	}
	if len(pendingSQL) > 0 {
		status = "pending_sql_import"
	}
	res := &RestoreResult{
		BackupID:       backupID,
		DomainName:     targetDomain.Name,
		RestoredFiles:  restoredFiles,
		ImportedSQL:    importedSQL,
		PendingSQL:     pendingSQL,
		SafetySnapshot: safetyPath,
		Status:         status,
	}
	h.FinishJob(ctx, jobID, JobStatusCompleted, fmt.Sprintf("Restored %d files into %s", restoredFiles, targetDomain.Name), map[string]any{
		"backup_id": backupID, "restored_files": restoredFiles, "imported_sql": len(importedSQL), "pending_sql": len(pendingSQL),
	})
	h.AddNotification(ctx, actor.ID, "ok", "backup",
		"Yedek Geri Yüklendi: "+targetDomain.Name,
		fmt.Sprintf("%d dosya geri yüklendi (%d SQL aktarıldı, %d bekleyen).", restoredFiles, len(importedSQL), len(pendingSQL)),
		"/domains/"+targetDomain.Name+"/backups")
	return res, nil
}

// ListBackupPolicies lists scheduled backup policies visible to actor.
func (h *HostingService) ListBackupPolicies(ctx context.Context, actor *core.User) ([]BackupPolicy, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, `
			SELECT id, user_id, COALESCE(domain_id,''), domain_name, schedule_cron, scope, target, retention_count, enabled, COALESCE(last_run_at,''), last_status, created_at
			FROM backup_policies ORDER BY created_at DESC
		`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, `
			SELECT id, user_id, COALESCE(domain_id,''), domain_name, schedule_cron, scope, target, retention_count, enabled, COALESCE(last_run_at,''), last_status, created_at
			FROM backup_policies WHERE user_id = ? ORDER BY created_at DESC
		`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []BackupPolicy{}
	for rows.Next() {
		var p BackupPolicy
		var en int
		if err := rows.Scan(&p.ID, &p.UserID, &p.DomainID, &p.DomainName, &p.ScheduleCron, &p.Scope, &p.Target, &p.RetentionCount, &en, &p.LastRunAt, &p.LastStatus, &p.CreatedAt); err == nil {
			p.Enabled = en == 1
			out = append(out, p)
		}
	}
	return out, nil
}

// SaveBackupPolicy creates or updates an automatic backup retention policy.
func (h *HostingService) SaveBackupPolicy(ctx context.Context, actor *core.User, domain *core.Domain, scheduleCron, scope, target string, retention int, enabled bool) (*BackupPolicy, error) {
	if strings.TrimSpace(scheduleCron) == "" {
		scheduleCron = "0 3 * * *"
	}
	if len(strings.Fields(scheduleCron)) != 5 {
		return nil, errors.New("schedule_cron must be a 5-field cron expression (e.g. '0 3 * * *')")
	}
	if scope == "" {
		scope = "full"
	}
	if target == "" {
		target = "local"
	}
	if retention < 1 {
		retention = 7
	}
	if retention > 90 {
		retention = 90
	}
	domID := ""
	domName := "panel-all"
	if domain != nil {
		domID = domain.ID
		domName = domain.Name
	} else if actor.Role != core.RoleAdmin {
		return nil, errors.New("admin role required for panel-wide backup policy")
	}
	id := uuid.NewString()
	enInt := 0
	if enabled {
		enInt = 1
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		INSERT INTO backup_policies (id, user_id, domain_id, domain_name, schedule_cron, scope, target, retention_count, enabled)
		VALUES (?, ?, NULLIF(?,''), ?, ?, ?, ?, ?, ?)
	`, id, actor.ID, domID, domName, scheduleCron, scope, target, retention, enInt)
	if err != nil {
		return nil, err
	}
	return &BackupPolicy{
		ID: id, UserID: actor.ID, DomainID: domID, DomainName: domName,
		ScheduleCron: scheduleCron, Scope: scope, Target: target,
		RetentionCount: retention, Enabled: enabled, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// DeleteBackupPolicy removes a scheduled backup policy.
func (h *HostingService) DeleteBackupPolicy(ctx context.Context, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM backup_policies WHERE id = ?`, id)
	return err
}

// PruneBackupsForDomain enforces retention_count by deleting oldest excess backups for a domain.
func (h *HostingService) PruneBackupsForDomain(ctx context.Context, domainID string, keep int) int {
	if keep < 1 {
		return 0
	}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id FROM backups WHERE COALESCE(domain_id,'') = ? ORDER BY created_at DESC LIMIT -1 OFFSET ?
	`, domainID, keep)
	if err != nil {
		return 0
	}
	var toDelete []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			toDelete = append(toDelete, id)
		}
	}
	_ = rows.Close()
	for _, id := range toDelete {
		_ = h.DeleteBackup(ctx, id)
	}
	return len(toDelete)
}

// --- 2. Domain Uptime & SSL Expiry Monitor ---

// DomainMonitorStatus captures live HTTP uptime, latency, and TLS certificate expiration for a domain.
type DomainMonitorStatus struct {
	DomainID         string  `json:"domain_id"`
	DomainName       string  `json:"domain_name,omitempty"`
	Enabled          bool    `json:"enabled"`
	CheckURL         string  `json:"check_url"`
	LastStatusCode   int     `json:"last_status_code"`
	LastLatencyMs    int     `json:"last_latency_ms"`
	SSLDaysLeft      int     `json:"ssl_days_left"`
	SSLIssuer        string  `json:"ssl_issuer"`
	UptimeChecks     int     `json:"uptime_checks"`
	UptimeOK         int     `json:"uptime_ok"`
	UptimePct        float64 `json:"uptime_pct"`
	ConsecutiveFails int     `json:"consecutive_fails"`
	LastCheckedAt    string  `json:"last_checked_at"`
	LastError        string  `json:"last_error,omitempty"`
}

// GetDomainMonitor returns the latest uptime & SSL status for domainID.
func (h *HostingService) GetDomainMonitor(ctx context.Context, domain *core.Domain) (*DomainMonitorStatus, error) {
	st := &DomainMonitorStatus{
		DomainID:    domain.ID,
		DomainName:  domain.Name,
		Enabled:     true,
		CheckURL:    defaultCheckURL(domain),
		SSLDaysLeft: -1,
		UptimePct:   100,
	}
	var en int
	var lastChecked sql.NullString
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT enabled, check_url, last_status_code, last_latency_ms, ssl_days_left, ssl_issuer,
		       uptime_checks, uptime_ok, consecutive_fails, last_checked_at, last_error
		FROM domain_monitors WHERE domain_id = ?
	`, domain.ID).Scan(
		&en, &st.CheckURL, &st.LastStatusCode, &st.LastLatencyMs, &st.SSLDaysLeft, &st.SSLIssuer,
		&st.UptimeChecks, &st.UptimeOK, &st.ConsecutiveFails, &lastChecked, &st.LastError,
	)
	if err == nil {
		st.Enabled = en == 1
		if lastChecked.Valid {
			st.LastCheckedAt = lastChecked.String
		}
		if st.CheckURL == "" {
			st.CheckURL = defaultCheckURL(domain)
		}
		if st.UptimeChecks > 0 {
			st.UptimePct = (float64(st.UptimeOK) / float64(st.UptimeChecks)) * 100.0
		}
	}
	return st, nil
}

// ListDomainMonitors returns map[domainID]DomainMonitorStatus for quick badge rendering in Domain List.
func (h *HostingService) ListDomainMonitors(ctx context.Context) map[string]DomainMonitorStatus {
	out := map[string]DomainMonitorStatus{}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT domain_id, enabled, check_url, last_status_code, last_latency_ms, ssl_days_left, ssl_issuer,
		       uptime_checks, uptime_ok, consecutive_fails, COALESCE(last_checked_at,''), last_error
		FROM domain_monitors
	`)
	if err != nil {
		return out
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var st DomainMonitorStatus
		var en int
		if err := rows.Scan(&st.DomainID, &en, &st.CheckURL, &st.LastStatusCode, &st.LastLatencyMs, &st.SSLDaysLeft, &st.SSLIssuer,
			&st.UptimeChecks, &st.UptimeOK, &st.ConsecutiveFails, &st.LastCheckedAt, &st.LastError); err == nil {
			st.Enabled = en == 1
			if st.UptimeChecks > 0 {
				st.UptimePct = (float64(st.UptimeOK) / float64(st.UptimeChecks)) * 100.0
			} else {
				st.UptimePct = 100
			}
			out[st.DomainID] = st
		}
	}
	return out
}

func defaultCheckURL(d *core.Domain) string {
	if d.SSLEnabled {
		return "https://" + d.Name
	}
	return "http://" + d.Name
}

// CheckDomainHealth executes a real live HTTP + TLS certificate probe for a domain and alerts on downtime or expiring SSL.
func (h *HostingService) CheckDomainHealth(ctx context.Context, domain *core.Domain, customURL string) (*DomainMonitorStatus, error) {
	prev, _ := h.GetDomainMonitor(ctx, domain)
	checkURL := strings.TrimSpace(customURL)
	if checkURL == "" && prev != nil && prev.CheckURL != "" {
		checkURL = prev.CheckURL
	}
	if checkURL == "" {
		checkURL = defaultCheckURL(domain)
	}

	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // Allow inspecting even self-signed/expiring certs
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TulparOS-UptimeMonitor/1.0")

	start := time.Now()
	resp, reqErr := client.Do(req)
	latencyMs := int(time.Since(start).Milliseconds())

	statusCode := 0
	sslDays := -1
	sslIssuer := ""
	lastErr := ""
	ok := false

	if reqErr != nil {
		lastErr = reqErr.Error()
	} else {
		statusCode = resp.StatusCode
		if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
			cert := resp.TLS.PeerCertificates[0]
			sslDays = int(time.Until(cert.NotAfter).Hours() / 24)
			sslIssuer = cert.Issuer.CommonName
			if sslIssuer == "" && len(cert.Issuer.Organization) > 0 {
				sslIssuer = cert.Issuer.Organization[0]
			}
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		ok = statusCode >= 200 && statusCode < 400
		if !ok {
			lastErr = fmt.Sprintf("HTTP %d", statusCode)
		}
	}

	checks := prev.UptimeChecks + 1
	okCount := prev.UptimeOK
	fails := prev.ConsecutiveFails
	if ok {
		okCount++
		fails = 0
	} else {
		fails++
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)

	_, err = h.store.Writer.ExecContext(ctx, `
		INSERT INTO domain_monitors (domain_id, enabled, check_url, last_status_code, last_latency_ms, ssl_days_left, ssl_issuer, uptime_checks, uptime_ok, consecutive_fails, last_checked_at, last_error)
		VALUES (?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(domain_id) DO UPDATE SET
			check_url = excluded.check_url,
			last_status_code = excluded.last_status_code,
			last_latency_ms = excluded.last_latency_ms,
			ssl_days_left = excluded.ssl_days_left,
			ssl_issuer = excluded.ssl_issuer,
			uptime_checks = excluded.uptime_checks,
			uptime_ok = excluded.uptime_ok,
			consecutive_fails = excluded.consecutive_fails,
			last_checked_at = excluded.last_checked_at,
			last_error = excluded.last_error
	`, domain.ID, checkURL, statusCode, latencyMs, sslDays, sslIssuer, checks, okCount, fails, nowStr, lastErr)
	if err != nil {
		return nil, err
	}

	// Alert on 2nd consecutive failure or SSL expiring within 14 days
	if fails == 2 {
		msg := fmt.Sprintf("Site yanıt vermiyor: %s (%s)", domain.Name, lastErr)
		h.AddNotification(ctx, domain.UserID, "danger", "uptime", "Site Kesintisi: "+domain.Name, msg, "/domains/"+domain.Name+"/web")
		h.NotifyAlertChannels(ctx, "TulparOS Uptime Uyarısı", msg)
	}
	if sslDays >= 0 && sslDays <= 14 {
		msg := fmt.Sprintf("%s SSL sertifikasının bitmesine %d gün kaldı (%s)", domain.Name, sslDays, sslIssuer)
		h.AddNotification(ctx, domain.UserID, "warn", "ssl", "SSL Süresi Yaklaşıyor: "+domain.Name, msg, "/domains/"+domain.Name+"/web")
		h.NotifyAlertChannels(ctx, "TulparOS SSL Uyarısı", msg)
	}

	return h.GetDomainMonitor(ctx, domain)
}
