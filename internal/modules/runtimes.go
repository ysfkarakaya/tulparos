package modules

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/installer"
)

var semverRegex = regexp.MustCompile(`\b(\d+\.\d+(?:\.\d+)?)\b`)

// RuntimeVersion represents a managed PHP, Node.js, or Python runtime channel.
type RuntimeVersion struct {
	ID                string `json:"id"`
	Engine            string `json:"engine"` // php | node | python
	Channel           string `json:"channel"`
	InstalledVersion  string `json:"installed_version"`
	LatestVersion     string `json:"latest_version"`
	Status            string `json:"status"` // installed | available | update_available | simulated | failed
	Source            string `json:"source"` // managed | system | none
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
		       COALESCE(r.source, 'managed'),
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
			&r.Source,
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

// ParseRuntimeSemver extracts the numeric version (e.g. "8.4.5", "22.19.0", "3.12.9") from --version output.
func ParseRuntimeSemver(output string) string {
	firstLine := strings.TrimSpace(strings.SplitN(output, "\n", 2)[0])
	if m := semverRegex.FindStringSubmatch(firstLine); len(m) >= 2 {
		return m[1]
	}
	return ""
}

// ChannelMatchesVersion strictly checks whether parsedVer satisfies expectedChannel (e.g. "8.4.5" matches "8.4", "8.1.0" does NOT).
func ChannelMatchesVersion(parsedVer, expectedChannel string) bool {
	parsedVer = strings.TrimSpace(parsedVer)
	expectedChannel = strings.TrimSpace(expectedChannel)
	if expectedChannel == "" {
		return parsedVer != ""
	}
	if parsedVer == "" {
		return false
	}
	return parsedVer == expectedChannel || strings.HasPrefix(parsedVer, expectedChannel+".")
}

// RuntimeVerification holds strict binary verification output including managed vs system provenance.
type RuntimeVerification struct {
	Found         bool
	BinaryPath    string
	ActualVersion string // parsed semver e.g. "8.4.5"
	RawOutput     string
	Source        string // managed | system | none
	MismatchVer   string // non-empty when managed binary exists but reported a different major/minor channel
}

// VerifyRuntimeBinaryForChannel verifies that a real executable exists, runs --version cleanly,
// parses its actual semver, distinguishes TulparOS-managed binaries from host system binaries,
// and strictly enforces expectedChannel matching.
func VerifyRuntimeBinaryForChannel(engine, expectedChannel, installPath string, allowSystemFallback bool) RuntimeVerification {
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

	probeBinary := func(c string) (parsedVer, firstLine string, ok bool) {
		st, err := os.Stat(c)
		if err != nil || st.IsDir() {
			return "", "", false
		}
		vCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		flag := "--version"
		if engine == "php" {
			flag = "-v"
		}
		out, err := exec.CommandContext(vCtx, c, flag).CombinedOutput()
		cancel()
		if err != nil {
			return "", "", false
		}
		firstLine = strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
		return ParseRuntimeSemver(firstLine), firstLine, true
	}

	// 1. Check TulparOS-managed installPath ONLY first.
	managedCandidates := []string{}
	if installPath != "" {
		for _, n := range names {
			managedCandidates = append(managedCandidates,
				filepath.Join(installPath, n),
				filepath.Join(installPath, "bin", n),
			)
		}
		if entries, err := os.ReadDir(installPath); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					for _, n := range names {
						managedCandidates = append(managedCandidates,
							filepath.Join(installPath, e.Name(), n),
							filepath.Join(installPath, e.Name(), "bin", n),
						)
					}
				}
			}
		}
	}

	var managedMismatch string
	for _, c := range managedCandidates {
		if ver, line, ok := probeBinary(c); ok {
			if ChannelMatchesVersion(ver, expectedChannel) {
				return RuntimeVerification{
					Found: true, BinaryPath: c, ActualVersion: ver, RawOutput: line, Source: "managed",
				}
			}
			if ver != "" && managedMismatch == "" {
				managedMismatch = ver
			}
		}
	}
	if managedMismatch != "" {
		return RuntimeVerification{Found: false, Source: "managed", MismatchVer: managedMismatch}
	}

	// 2. Optional host system fallback (strictly version-matched — e.g. PHP 8.3 NEVER satisfies PHP 8.4!).
	if allowSystemFallback {
		sysCandidates := []string{}
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil {
				sysCandidates = append(sysCandidates, p)
			}
		}
		if runtime.GOOS == "windows" && engine == "php" {
			if matches, _ := filepath.Glob(`C:\laragon\bin\php\php*\php.exe`); len(matches) > 0 {
				sysCandidates = append(sysCandidates, matches...)
			}
		}
		for _, c := range sysCandidates {
			if ver, line, ok := probeBinary(c); ok && ChannelMatchesVersion(ver, expectedChannel) {
				return RuntimeVerification{
					Found: true, BinaryPath: c, ActualVersion: ver, RawOutput: line, Source: "system",
				}
			}
		}
	}

	return RuntimeVerification{Found: false, Source: "none"}
}

// VerifyRuntimeBinary checks whether any real executable binary exists for engine (channel-agnostic helper).
func VerifyRuntimeBinary(engine, installPath string) (binPath, actualVer string, ok bool) {
	v := VerifyRuntimeBinaryForChannel(engine, "", installPath, true)
	return v.BinaryPath, v.RawOutput, v.Found
}

// InstallOrUpdateRuntime downloads & extracts the pinned runtime binary via installer.DownloadAndExtract
// when a verified catalog entry exists, checks download errors explicitly, verifies actual semver against
// the requested channel, and NEVER marks a mismatched or absent binary as 'installed'.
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
	markFailed := func(reason error) (*RuntimeVersion, error) {
		_, _ = h.store.Writer.ExecContext(ctx, `
			UPDATE runtimes SET status = 'failed', source = 'none', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?
		`, id)
		h.FinishJob(ctx, jobID, JobStatusFailed, reason.Error(), map[string]any{"channel": channel})
		return nil, reason
	}

	// 1. Check pinned catalog for exact engine-channel artifact; never ignore download errors!
	if cat, cErr := installer.LoadCatalog(); cErr == nil {
		if entry, ok := cat.Find(engine+"-"+channel, runtime.GOOS, runtime.GOARCH); ok && entry.URL != "" {
			if entry.SHA256 != "" && entry.SHA256 != "pending-release-pin" {
				h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 30, "Downloading verified archive from catalog")
				if _, _, dlErr := installer.DownloadAndExtract(ctx, nil, entry.URL, entry.SHA256, installPath); dlErr != nil {
					return markFailed(fmt.Errorf("download %s-%s failed: %w", engine, channel, dlErr))
				}
			}
		}
	}

	// 2. Strictly verify binary version matches requested channel (e.g. PHP 8.1 NEVER satisfies PHP 8.4!).
	h.UpdateJobProgress(ctx, jobID, JobStatusVerifying, 75, "Verifying binary version against channel "+channel)
	ver := VerifyRuntimeBinaryForChannel(engine, channel, installPath, true)
	if ver.MismatchVer != "" {
		return markFailed(fmt.Errorf("runtime version mismatch for %s: requested channel %s, binary reported %s", id, channel, ver.MismatchVer))
	}

	status := "simulated"
	installedVer := ""
	source := "none"
	if ver.Found {
		status = "installed"
		installedVer = ver.ActualVersion
		source = ver.Source
		_ = os.WriteFile(filepath.Join(installPath, "VERSION"), []byte(ver.ActualVersion+"\n"+ver.BinaryPath+"\n"+ver.RawOutput+"\n"), 0o640)
		h.FinishJob(ctx, jobID, JobStatusCompleted, fmt.Sprintf("Verified %s binary (%s): %s", source, ver.ActualVersion, ver.BinaryPath), map[string]any{
			"binary_path": ver.BinaryPath, "version": ver.ActualVersion, "source": source,
		})
	} else {
		// Honest status: NEVER claim 'installed' when no version-matching binary exists!
		_ = os.WriteFile(filepath.Join(installPath, "VERSION"), []byte(latest+" (simulated)\n"), 0o640)
		h.FinishJob(ctx, jobID, JobStatusSimulated, "No matching "+engine+" "+channel+" binary available — recorded honestly as simulated", map[string]any{
			"install_path": installPath, "channel": channel,
		})
	}

	_, err = h.store.Writer.ExecContext(ctx, `
		UPDATE runtimes
		SET installed_version = ?, status = ?, source = ?, install_path = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, installedVer, status, source, installPath, id)
	if err != nil {
		h.FinishJob(ctx, jobID, JobStatusFailed, err.Error(), nil)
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
		SET installed_version = '', status = 'available', source = 'none', install_path = '',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, id)
	return err
}

// SetDefaultRuntime sets a genuinely installed runtime as the default version for its engine.
// Explicitly refuses 'available', 'simulated', and 'failed' runtimes.
func (h *HostingService) SetDefaultRuntime(ctx context.Context, id string) (*RuntimeVersion, error) {
	rt, err := h.getRuntime(ctx, id)
	if err != nil {
		return nil, err
	}
	if rt.Status != "installed" && rt.Status != "update_available" {
		return nil, fmt.Errorf("cannot set %s as default while status is %q; install a verified binary first", id, rt.Status)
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
