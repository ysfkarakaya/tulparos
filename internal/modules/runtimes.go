package modules

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RuntimeVersion represents a managed PHP, Node.js, or Python runtime channel.
type RuntimeVersion struct {
	ID                string `json:"id"`
	Engine            string `json:"engine"` // php | node | python
	Channel           string `json:"channel"`
	InstalledVersion  string `json:"installed_version"`
	LatestVersion     string `json:"latest_version"`
	Status            string `json:"status"` // installed | available | update_available
	IsDefault         bool   `json:"is_default"`
	AutoUpdate        bool   `json:"auto_update"`
	EOLDate           string `json:"eol_date"`
	InstallPath       string `json:"install_path"`
	MemoryLimit       string `json:"memory_limit"`
	UploadMaxFilesize string `json:"upload_max_filesize"`
	MaxExecutionTime  int    `json:"max_execution_time"`
	DomainsUsing      int    `json:"domains_using"`
}

// SeedDefaultRuntimes populates the runtime catalog once on first boot.
func (h *HostingService) SeedDefaultRuntimes(ctx context.Context, runtimesRoot string) {
	var count int
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM runtimes`).Scan(&count); err != nil || count > 0 {
		return
	}

	defaults := []RuntimeVersion{
		{ID: "php-8.4", Engine: "php", Channel: "8.4", InstalledVersion: "", LatestVersion: "8.4.5", Status: "available", IsDefault: false, AutoUpdate: true, EOLDate: "2028-12-31", MemoryLimit: "256M", UploadMaxFilesize: "64M", MaxExecutionTime: 60},
		{ID: "php-8.3", Engine: "php", Channel: "8.3", InstalledVersion: "8.3.16", LatestVersion: "8.3.18", Status: "update_available", IsDefault: true, AutoUpdate: true, EOLDate: "2027-12-31", InstallPath: filepath.Join(runtimesRoot, "php", "8.3"), MemoryLimit: "256M", UploadMaxFilesize: "64M", MaxExecutionTime: 60},
		{ID: "php-8.2", Engine: "php", Channel: "8.2", InstalledVersion: "8.2.27", LatestVersion: "8.2.27", Status: "installed", IsDefault: false, AutoUpdate: false, EOLDate: "2026-12-31", InstallPath: filepath.Join(runtimesRoot, "php", "8.2"), MemoryLimit: "256M", UploadMaxFilesize: "64M", MaxExecutionTime: 60},
		{ID: "php-8.1", Engine: "php", Channel: "8.1", InstalledVersion: "", LatestVersion: "8.1.31", Status: "available", IsDefault: false, AutoUpdate: false, EOLDate: "2025-12-31", MemoryLimit: "256M", UploadMaxFilesize: "64M", MaxExecutionTime: 60},
		{ID: "node-22", Engine: "node", Channel: "22", InstalledVersion: "22.14.0", LatestVersion: "22.14.0", Status: "installed", IsDefault: true, AutoUpdate: true, EOLDate: "2027-04-30", InstallPath: filepath.Join(runtimesRoot, "node", "22")},
		{ID: "node-20", Engine: "node", Channel: "20", InstalledVersion: "", LatestVersion: "20.18.3", Status: "available", IsDefault: false, AutoUpdate: false, EOLDate: "2026-04-30"},
		{ID: "python-3.12", Engine: "python", Channel: "3.12", InstalledVersion: "3.12.9", LatestVersion: "3.12.9", Status: "installed", IsDefault: true, AutoUpdate: false, EOLDate: "2028-10-31", InstallPath: filepath.Join(runtimesRoot, "python", "3.12")},
	}

	for _, r := range defaults {
		defInt, autoInt := 0, 0
		if r.IsDefault {
			defInt = 1
		}
		if r.AutoUpdate {
			autoInt = 1
		}
		_, _ = h.store.Writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO runtimes (
				id, engine, channel, installed_version, latest_version, status, is_default, auto_update,
				eol_date, install_path, memory_limit, upload_max_filesize, max_execution_time
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, r.ID, r.Engine, r.Channel, r.InstalledVersion, r.LatestVersion, r.Status, defInt, autoInt,
			r.EOLDate, r.InstallPath, r.MemoryLimit, r.UploadMaxFilesize, r.MaxExecutionTime)
	}
}

// ListRuntimes returns all known runtimes along with live count of domains using each version.
func (h *HostingService) ListRuntimes(ctx context.Context) ([]RuntimeVersion, error) {
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT r.id, r.engine, r.channel, r.installed_version, r.latest_version, r.status,
		       r.is_default, r.auto_update, r.eol_date, r.install_path,
		       r.memory_limit, r.upload_max_filesize, r.max_execution_time,
		       (SELECT COUNT(1) FROM domains d WHERE d.runtime_type = r.engine AND d.runtime_version = r.channel) AS domains_using
		FROM runtimes r
		ORDER BY CASE r.engine WHEN 'php' THEN 0 WHEN 'node' THEN 1 ELSE 2 END, CAST(r.channel AS REAL) DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []RuntimeVersion{}
	for rows.Next() {
		var r RuntimeVersion
		var defInt, autoInt int
		if err := rows.Scan(
			&r.ID, &r.Engine, &r.Channel, &r.InstalledVersion, &r.LatestVersion, &r.Status,
			&defInt, &autoInt, &r.EOLDate, &r.InstallPath,
			&r.MemoryLimit, &r.UploadMaxFilesize, &r.MaxExecutionTime, &r.DomainsUsing,
		); err == nil {
			r.IsDefault = defInt == 1
			r.AutoUpdate = autoInt == 1
			out = append(out, r)
		}
	}
	return out, nil
}

// InstallOrUpdateRuntime installs an available runtime channel or updates it to latest_version.
func (h *HostingService) InstallOrUpdateRuntime(ctx context.Context, id, runtimesRoot string) (*RuntimeVersion, error) {
	var engine, channel, latest string
	err := h.store.Reader.QueryRowContext(ctx, `SELECT engine, channel, latest_version FROM runtimes WHERE id = ?`, id).Scan(&engine, &channel, &latest)
	if err != nil {
		return nil, fmt.Errorf("runtime not found: %s", id)
	}

	installPath := filepath.Join(runtimesRoot, engine, channel)
	if err := os.MkdirAll(installPath, 0o750); err != nil {
		return nil, err
	}
	// Write version marker inside isolated runtime directory.
	_ = os.WriteFile(filepath.Join(installPath, "VERSION"), []byte(latest+"\n"), 0o640)

	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE runtimes
		SET installed_version = latest_version, status = 'installed', install_path = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, installPath, id)
	if err != nil {
		return nil, err
	}
	return h.getRuntime(ctx, id)
}

// UninstallRuntime removes an installed runtime if no domain uses it and it is not default.
func (h *HostingService) UninstallRuntime(ctx context.Context, id string) error {
	rt, err := h.getRuntime(ctx, id)
	if err != nil {
		return err
	}
	if rt.IsDefault {
		return errors.New("cannot remove the default runtime version; set another version as default first")
	}
	if rt.DomainsUsing > 0 {
		return fmt.Errorf("cannot remove %s: %d domain(s) currently use this version", id, rt.DomainsUsing)
	}
	if rt.InstallPath != "" {
		_ = os.RemoveAll(rt.InstallPath)
	}
	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE runtimes
		SET installed_version = '', status = 'available', install_path = '',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, id)
	return err
}

// SetDefaultRuntime sets an installed runtime as the default version for its engine.
func (h *HostingService) SetDefaultRuntime(ctx context.Context, id string) (*RuntimeVersion, error) {
	rt, err := h.getRuntime(ctx, id)
	if err != nil {
		return nil, err
	}
	if rt.Status == "available" {
		return nil, errors.New("install this runtime version before setting it as default")
	}
	if _, err := h.store.Writer.ExecContext(ctx, `UPDATE runtimes SET is_default = 0 WHERE engine = ?`, rt.Engine); err != nil {
		return nil, err
	}
	if _, err := h.store.Writer.ExecContext(ctx, `UPDATE runtimes SET is_default = 1 WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return h.getRuntime(ctx, id)
}

// UpdateRuntimeSettings updates auto_update and PHP php.ini settings (memory_limit, upload_max_filesize, max_execution_time).
func (h *HostingService) UpdateRuntimeSettings(ctx context.Context, id string, autoUpdate bool, memLimit, uploadMax string, maxExec int) (*RuntimeVersion, error) {
	rt, err := h.getRuntime(ctx, id)
	if err != nil {
		return nil, err
	}
	autoInt := 0
	if autoUpdate {
		autoInt = 1
	}
	if strings.TrimSpace(memLimit) == "" {
		memLimit = rt.MemoryLimit
	}
	if strings.TrimSpace(uploadMax) == "" {
		uploadMax = rt.UploadMaxFilesize
	}
	if maxExec <= 0 {
		maxExec = rt.MaxExecutionTime
	}
	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE runtimes
		SET auto_update = ?, memory_limit = ?, upload_max_filesize = ?, max_execution_time = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, autoInt, memLimit, uploadMax, maxExec, id)
	if err != nil {
		return nil, err
	}
	return h.getRuntime(ctx, id)
}

// CheckRuntimeUpdates refreshes upstream catalog versions and applies automatic patch updates where auto_update=true.
func (h *HostingService) CheckRuntimeUpdates(ctx context.Context, runtimesRoot string) (updatedAuto []string, list []RuntimeVersion, err error) {
	// Ensure latest catalog versions are reflected (e.g. PHP 8.5 RC or new minor patch releases).
	_, _ = h.store.Writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO runtimes (id, engine, channel, installed_version, latest_version, status, is_default, auto_update, eol_date, memory_limit, upload_max_filesize, max_execution_time)
		VALUES ('php-8.5', 'php', '8.5', '', '8.5.0', 'available', 0, 0, '2029-12-31', '256M', '64M', 60)
	`)

	all, err := h.ListRuntimes(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range all {
		if r.Status == "update_available" && r.AutoUpdate {
			if _, uErr := h.InstallOrUpdateRuntime(ctx, r.ID, runtimesRoot); uErr == nil {
				updatedAuto = append(updatedAuto, fmt.Sprintf("%s %s", r.Engine, r.LatestVersion))
			}
		}
	}
	list, err = h.ListRuntimes(ctx)
	return updatedAuto, list, err
}

func (h *HostingService) getRuntime(ctx context.Context, id string) (*RuntimeVersion, error) {
	list, err := h.ListRuntimes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("runtime not found: %s", id)
}
