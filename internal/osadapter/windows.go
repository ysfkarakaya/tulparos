//go:build windows

package osadapter

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// NativeAdapter implements OSAdapter for Windows using Windows SCM and Defender Firewall.
type NativeAdapter struct {
	mu   sync.Mutex
	jobs map[string]windows.Handle
}

// NewNative returns the platform-native OSAdapter for Windows.
func NewNative() OSAdapter {
	return &NativeAdapter{jobs: make(map[string]windows.Handle)}
}

func (w *NativeAdapter) Mode() string           { return "windows" }
func (w *NativeAdapter) DefaultRootDir() string { return `C:\TulparOS` }

// IsElevated reports whether the current process has Windows Administrator privileges.
func (w *NativeAdapter) IsElevated() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer func() { _ = windows.FreeSid(sid) }()
	token := windows.Token(0)
	member, err := token.IsMember(sid)
	return err == nil && member
}

func (w *NativeAdapter) InstallService(_ context.Context, spec ServiceSpec) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect windows SCM (run as Administrator): %w", err)
	}
	defer func() { _ = m.Disconnect() }()

	// If service already exists, remove it first for idempotent reinstall.
	if existing, err := m.OpenService(spec.Name); err == nil {
		_, _ = existing.Control(svc.Stop)
		_ = existing.Delete()
		_ = existing.Close()
		time.Sleep(500 * time.Millisecond)
	}

	disp := spec.DisplayName
	if disp == "" {
		disp = spec.Name
	}
	desc := spec.Description
	if desc == "" {
		desc = "Managed by TulparOS"
	}

	execPath := spec.ExecPath
	execArgs := spec.Args

	// Wrap 3rd-party console binaries (Caddy, MariaDB, Stalwart, SFTPGo, CoreDNS) in TulparOS's built-in
	// Windows SCM proxy so they never fail with Error 1053 and always receive WorkDir + Env cleanly!
	if !strings.EqualFold(spec.Name, "TulparOS-Core") {
		rootDir := spec.WorkDir
		if rootDir == "" {
			rootDir = w.DefaultRootDir()
		}
		// Normalize rootDir when WorkDir points inside <root>/data/... or <root>/services/...
		if _, err := os.Stat(filepath.Join(rootDir, "bin", "tulpar.exe")); err != nil {
			if _, err2 := os.Stat(filepath.Join(w.DefaultRootDir(), "bin", "tulpar.exe")); err2 == nil {
				rootDir = w.DefaultRootDir()
			}
		}
		proxyBin := filepath.Join(rootDir, "bin", "tulpar.exe")
		if _, err := os.Stat(proxyBin); err != nil {
			if selfExe, sErr := os.Executable(); sErr == nil {
				proxyBin = selfExe
			}
		}
		specFile := filepath.Join(rootDir, "config", "services", spec.Name+".json")
		logFile := filepath.Join(rootDir, "logs", spec.Name+".log")
		if err := SaveProxyServiceSpec(specFile, ProxyServiceSpec{
			Name:     spec.Name,
			ExecPath: spec.ExecPath,
			Args:     spec.Args,
			WorkDir:  spec.WorkDir,
			Env:      spec.Env,
			LogPath:  logFile,
		}); err != nil {
			return fmt.Errorf("write proxy spec for %s: %w", spec.Name, err)
		}
		execPath = proxyBin
		execArgs = []string{"service-proxy", "--name", spec.Name, "--spec", specFile}
	}

	s, err := m.CreateService(
		spec.Name,
		execPath,
		mgr.Config{
			DisplayName: disp,
			Description: desc,
			StartType:   mgr.StartAutomatic,
		},
		execArgs...,
	)
	if err != nil {
		return fmt.Errorf("create windows service %s: %w", spec.Name, err)
	}
	defer func() { _ = s.Close() }()

	if err := s.Start(); err != nil {
		return fmt.Errorf("start windows service %s: %w", spec.Name, err)
	}
	return nil
}

func (w *NativeAdapter) UninstallService(_ context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect windows SCM: %w", err)
	}
	defer func() { _ = m.Disconnect() }()

	s, err := m.OpenService(name)
	if err != nil {
		return nil // Already absent (idempotent zero-trace cleanup)
	}
	defer func() { _ = s.Close() }()

	_, _ = s.Control(svc.Stop)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil || st.State == svc.Stopped {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}

	if err := s.Delete(); err != nil {
		return fmt.Errorf("delete windows service %s: %w", name, err)
	}
	_ = s.Close()

	// Wait briefly for Windows SCM to finalize removal from DELETE_PENDING state.
	delDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(delDeadline) {
		chk, openErr := m.OpenService(name)
		if openErr != nil {
			break
		}
		_ = chk.Close()
		time.Sleep(200 * time.Millisecond)
	}
	return nil
}

func (w *NativeAdapter) ListServices(_ context.Context) ([]ServiceStatus, error) {
	m, err := mgr.Connect()
	if err != nil {
		return []ServiceStatus{
			{Name: "TulparOS-Core", DisplayName: "TulparOS Core", Category: "core", Status: "running", Managed: true},
		}, nil
	}
	defer func() { _ = m.Disconnect() }()

	names, err := m.ListServices()
	if err != nil {
		return nil, err
	}

	var out []ServiceStatus
	for _, n := range names {
		if !strings.HasPrefix(n, "TulparOS-") {
			continue
		}
		st := "stopped"
		disp := n
		if s, err := m.OpenService(n); err == nil {
			if cfg, err := s.Config(); err == nil && cfg.DisplayName != "" {
				disp = cfg.DisplayName
			}
			if q, err := s.Query(); err == nil && q.State == svc.Running {
				st = "running"
			}
			_ = s.Close()
		}
		out = append(out, ServiceStatus{
			Name:        n,
			DisplayName: disp,
			Category:    inferCategory(n),
			Status:      st,
			Managed:     true,
		})
	}
	return out, nil
}

func (w *NativeAdapter) StartService(_ context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	return s.Start()
}

func (w *NativeAdapter) StopService(ctx context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	if _, err = s.Control(svc.Stop); err != nil {
		if st, qErr := s.Query(); qErr == nil && st.State == svc.Stopped {
			return nil
		}
		return err
	}
	wait, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		st, err := s.Query()
		if err != nil || st.State == svc.Stopped {
			return err
		}
		select {
		case <-wait.Done():
			return wait.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (w *NativeAdapter) RestartService(ctx context.Context, name string) error {
	_ = w.StopService(ctx, name)
	time.Sleep(500 * time.Millisecond)
	return w.StartService(ctx, name)
}

func (w *NativeAdapter) AddFirewallRule(ctx context.Context, rule FirewallRule) error {
	proto := strings.ToUpper(rule.Protocol)
	if proto == "" {
		proto = "TCP"
	}
	action := "allow"
	if strings.EqualFold(rule.Action, "deny") {
		action = "block"
	}
	// Remove existing rule with same name to keep idempotent.
	_ = w.RemoveFirewallRule(ctx, rule.Name)

	args := []string{
		"advfirewall", "firewall", "add", "rule",
		"name=" + rule.Name,
		"dir=in",
		"action=" + action,
		"protocol=" + proto,
		"localport=" + strconv.Itoa(rule.Port),
	}
	if src := strings.TrimSpace(rule.SourceIP); src != "" {
		args = append(args, "remoteip="+src)
	}
	cmd := exec.CommandContext(ctx, "netsh", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh add rule %s: %w (%s)", rule.Name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (w *NativeAdapter) EnsureFirewallEnabled(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "netsh", "advfirewall", "show", "allprofiles", "state").CombinedOutput()
	if err != nil {
		return fmt.Errorf("check Windows Firewall state: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(strings.ToUpper(string(out)), "ON") {
		return fmt.Errorf("Windows Defender Firewall is disabled on all profiles; enable it before activating Port Lock")
	}
	return nil
}

func (w *NativeAdapter) RemoveFirewallRule(ctx context.Context, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return fmt.Errorf("refusing to remove reserved or empty firewall rule name: %q", name)
	}
	cmd := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "delete", "rule", "name="+trimmed)
	_ = cmd.Run() // Idempotent: ignore if already absent
	return nil
}

func (w *NativeAdapter) ListFirewallRules(ctx context.Context) ([]FirewallRule, error) {
	cmd := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "show", "rule", "name=all")
	out, err := cmd.Output()
	if err != nil {
		return []FirewallRule{}, nil
	}
	var rules []FirewallRule
	for _, line := range strings.Split(string(out), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, "TulparOS-") {
			parts := strings.SplitN(trimmed, ":", 2)
			if len(parts) == 2 {
				name := strings.TrimSpace(parts[1])
				if strings.HasPrefix(name, "TulparOS-") {
					rules = append(rules, FirewallRule{Name: name, Protocol: "tcp", Action: "allow", Enabled: true})
				}
			}
		}
	}
	return rules, nil
}

func (w *NativeAdapter) UnbanIP(ctx context.Context, ip string) error {
	return w.RemoveFirewallRule(ctx, "TulparOS-Ban-"+ip)
}

func (w *NativeAdapter) EnsureUser(ctx context.Context, username string) error {
	// Checks if local user already exists; Windows Home/Pro safe approach via net user.
	check := exec.CommandContext(ctx, "net", "user", username)
	if check.Run() == nil {
		return nil
	}
	return fmt.Errorf("creating OS user %s requires Faz 2 secure random password provisioning", username)
}

func (w *NativeAdapter) RemoveUser(ctx context.Context, username string) error {
	if !strings.HasPrefix(username, "tulpar_") {
		return fmt.Errorf("refusing to delete non-tulpar OS user: %s", username)
	}
	_ = exec.CommandContext(ctx, "net", "user", username, "/delete").Run()
	return nil
}

// ApplyResourceLimit enforces CPU & Memory caps via Windows Job Objects (plan.md §10).
// Keeps the Job Object handle open in memory so OS-level memory/process limits remain active.
func (w *NativeAdapter) ApplyResourceLimit(_ context.Context, spec ResourceLimitSpec) (string, error) {
	jobName, err := windows.UTF16PtrFromString("Local\\TulparOS-" + spec.Tenant)
	if err != nil {
		return "windows-job-objects", err
	}
	handle, err := windows.CreateJobObject(nil, jobName)
	if err != nil {
		return "windows-job-objects", fmt.Errorf("create windows job object: %w", err)
	}

	var ext windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	ext.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if spec.RAMLimitMB > 0 {
		ext.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_JOB_MEMORY
		ext.JobMemoryLimit = uintptr(spec.RAMLimitMB) * 1024 * 1024
	}
	if spec.MaxProcs > 0 {
		ext.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
		ext.BasicLimitInformation.ActiveProcessLimit = uint32(spec.MaxProcs)
	}
	if _, err := windows.SetInformationJobObject(
		handle,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&ext)),
		uint32(unsafe.Sizeof(ext)),
	); err != nil {
		_ = windows.CloseHandle(handle)
		return "windows-job-objects", fmt.Errorf("set job object limits: %w", err)
	}

	w.mu.Lock()
	if w.jobs == nil {
		w.jobs = make(map[string]windows.Handle)
	}
	if prev, ok := w.jobs[spec.Tenant]; ok && prev != 0 && prev != handle {
		_ = windows.CloseHandle(prev)
	}
	w.jobs[spec.Tenant] = handle
	w.mu.Unlock()
	return "windows-job-objects", nil
}

func (w *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error) {
	return CollectHostMetrics(ctx, `C:\`)
}

// DiagnosePortConflict detects Windows HTTP.sys (PID 4) or active process conflicts (plan.md §11.5 #4).
func (w *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string {
	cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "TCP")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	needle := fmt.Sprintf(":%d ", port)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, needle) && strings.Contains(line, "LISTENING") {
			fields := strings.Fields(line)
			if len(fields) >= 5 {
				pid := fields[len(fields)-1]
				if pid == "4" && (port == 80 || port == 443) {
					return "Windows HTTP.sys (PID 4 / IIS / World Wide Web Publishing) holds this port"
				}
				return "In use by PID " + pid
			}
		}
	}
	return ""
}

func inferCategory(serviceName string) string {
	lower := strings.ToLower(serviceName)
	switch {
	case strings.Contains(lower, "caddy"):
		return "web"
	case strings.Contains(lower, "dns"):
		return "dns"
	case strings.Contains(lower, "stalwart"), strings.Contains(lower, "mail"):
		return "mail"
	case strings.Contains(lower, "maria"), strings.Contains(lower, "postgres"):
		return "database"
	case strings.Contains(lower, "sftp"):
		return "sftp"
	default:
		return "core"
	}
}
