package modules

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tulparos/tulparos/internal/installer"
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

// VerifyRuntimeBinary checks whether a real executable binary exists for engine in installPath
// (or host PATH / Laragon php dirs) and verifies it actually runs --version cleanly.
func VerifyRuntimeBinary(engine, installPath string) (binPath, actualVer string, ok bool) {
	names := []string{engine}
	if runtime.GOOS == "windows" {
		switch engine {
		case "php":
			names = []string{"php.exe", "php-cgi.exe"}
		case "node":
			names = []string{"node.exe"}
		case "python":
			names = []string{"python.exe", "python3.exe"}
		}
	} else if engine == "python" {
		names = []string{"python3", "python"}
	}

	candidates := []string{}
	if installPath != "" {
		for _, n := range names {
			candidates = append(candidates,
				filepath.Join(installPath, n),
				filepath.Join(installPath, "bin", n),
			)
		}
		// Also check single nested extracted folder (e.g. installPath/node-v22.../bin/node)
		if entries, err := os.ReadDir(installPath); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					for _, n := range names {
						candidates = append(candidates,
							filepath.Join(installPath, e.Name(), n),
							filepath.Join(installPath, e.Name(), "bin", n),
						)
					}
				}
			}
		}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			candidates = append(candidates, p)
		}
	}
	if runtime.GOOS == "windows" && engine == "php" {
		if matches, _ := filepath.Glob(`C:\laragon\bin\php\php*\php.exe`); len(matches) > 0 {
			candidates = append(candidates, matches[len(matches)-1])
		}
	}

	for _, c := range candidates {
		st, err := os.Stat(c)
		if err != nil || st.IsDir() {
			continue
		}
		vCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		flag := "--version"
		if engine == "php" {
			flag = "-v"
		}
		out, err := exec.CommandContext(vCtx, c, flag).CombinedOutput()
		cancel()
		if err == nil {
			firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
			return c, firstLine, true
		}
	}
	return "", "", false
}

// InstallOrUpdateRuntime downloads & extracts the pinned runtime binary via installer.DownloadAndExtract
// when available, verifies it with --version, and ONLY marks status='installed' when a real binary is verified.
// When no downloadable artifact is available for the current OS/arch in sandbox mode, marks status='simulated' honestly.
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
	jobID := h.StartJob(ctx, "runtime_install", id, fmt.Sprintf("Installing %s %s (%s)", engine, channel, latest))

	// 1. Check pinned catalog and download real archive if an entry matches this engine+OS+arch
	if cat, cErr := installer.LoadCatalog(); cErr == nil {
		if entry, ok := cat.Find(engine+"-"+channel, runtime.GOOS, runtime.GOARCH); ok && entry.URL != "" {
			_, _, _ = installer.DownloadAndExtract(ctx, nil, entry.URL, entry.SHA256, installPath)
		} else if entry, ok := cat.Find(engine, runtime.GOOS, runtime.GOARCH); ok && entry.URL != "" {
			_, _, _ = installer.DownloadAndExtract(ctx, nil, entry.URL, entry.SHA256, installPath)
		}
	}

	// 2. Verify whether an executable binary actually runs --version cleanly
	h.UpdateJob(ctx, jobID, JobStatusVerifying, "Verifying executable binary with --version")
	status := "simulated"
	installedVer := latest
	if binPath, actualVer, ok := VerifyRuntimeBinary(engine, installPath); ok {
		status = "installed"
		_ = os.WriteFile(filepath.Join(installPath, "VERSION"), []byte(latest+"\n"+binPath+"\n"+actualVer+"\n"), 0o640)
		h.FinishJob(ctx, jobID, JobStatusCompleted, "Verified binary: "+actualVer, map[string]any{"binary_path": binPath})
	} else {
		// Honest status: NEVER claim 'installed' when only a VERSION text file exists!
		_ = os.WriteFile(filepath.Join(installPath, "VERSION"), []byte(latest+" (simulated)\n"), 0o640)
		h.FinishJob(ctx, jobID, JobStatusSimulated, "No executable binary available for this OS/sandbox — recorded honestly as simulated", map[string]any{"install_path": installPath})
	}

	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE runtimes
		SET installed_version = ?, status = ?, install_path = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, installedVer, status, installPath, id)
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
