//go:build linux

package osadapter

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// NativeAdapter implements OSAdapter for Ubuntu/Debian Linux using systemd and ufw.
type NativeAdapter struct{}

// NewNative returns the platform-native OSAdapter for Linux.
func NewNative() OSAdapter {
	return &NativeAdapter{}
}

func (l *NativeAdapter) Mode() string           { return "linux" }
func (l *NativeAdapter) DefaultRootDir() string { return "/opt/tulparos" }
func (l *NativeAdapter) IsElevated() bool       { return os.Geteuid() == 0 }

func (l *NativeAdapter) unitPath(name string) string {
	return filepath.Join("/etc/systemd/system", name+".service")
}

func (l *NativeAdapter) InstallService(ctx context.Context, spec ServiceSpec) error {
	desc := spec.Description
	if desc == "" {
		desc = spec.DisplayName
	}
	if desc == "" {
		desc = spec.Name
	}
	execStart := spec.ExecPath
	if len(spec.Args) > 0 {
		execStart += " " + strings.Join(spec.Args, " ")
	}
	workDir := spec.WorkDir
	if workDir == "" {
		workDir = filepath.Dir(spec.ExecPath)
	}

	envLines := ""
	for k, v := range spec.Env {
		if strings.ContainsAny(k+v, "\r\n\"") {
			continue
		}
		envLines += fmt.Sprintf("Environment=\"%s=%s\"\n", k, v)
	}
	unit := fmt.Sprintf(`[Unit]
Description=%s
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=%s
%sExecStart=%s
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
`, desc, workDir, envLines, execStart)

	unitMode := os.FileMode(0o644)
	if len(spec.Env) > 0 {
		unitMode = 0o600
	}
	if err := os.WriteFile(l.unitPath(spec.Name), []byte(unit), unitMode); err != nil {
		return fmt.Errorf("write systemd unit %s: %w", spec.Name, err)
	}

	for _, args := range [][]string{
		{"daemon-reload"},
		{"enable", "--now", spec.Name + ".service"},
	} {
		cmd := exec.CommandContext(ctx, "systemctl", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %v: %w (%s)", args, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (l *NativeAdapter) UninstallService(ctx context.Context, name string) error {
	_ = exec.CommandContext(ctx, "systemctl", "disable", "--now", name+".service").Run()
	_ = os.Remove(l.unitPath(name))
	_ = exec.CommandContext(ctx, "systemctl", "daemon-reload").Run()
	return nil
}

func (l *NativeAdapter) ListServices(ctx context.Context) ([]ServiceStatus, error) {
	matches, _ := filepath.Glob("/etc/systemd/system/TulparOS-*.service")
	out := make([]ServiceStatus, 0, len(matches))
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".service")
		st := "stopped"
		if err := exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", name+".service").Run(); err == nil {
			st = "running"
		}
		out = append(out, ServiceStatus{
			Name:        name,
			DisplayName: name,
			Category:    inferCategory(name),
			Status:      st,
			Managed:     true,
		})
	}
	return out, nil
}

func (l *NativeAdapter) StartService(ctx context.Context, name string) error {
	return exec.CommandContext(ctx, "systemctl", "start", name+".service").Run()
}

func (l *NativeAdapter) StopService(ctx context.Context, name string) error {
	return exec.CommandContext(ctx, "systemctl", "stop", name+".service").Run()
}

func (l *NativeAdapter) RestartService(ctx context.Context, name string) error {
	return exec.CommandContext(ctx, "systemctl", "restart", name+".service").Run()
}

func deleteUFWGlobalPortRules(ctx context.Context, port int, proto string) {
	out, err := exec.CommandContext(ctx, "ufw", "status", "numbered").Output()
	if err != nil {
		return
	}
	target := fmt.Sprintf("%d/%s", port, proto)
	var nums []string
	for _, line := range strings.Split(string(out), "\n") {
		start := strings.Index(line, "[")
		end := strings.Index(line, "]")
		if start < 0 || end <= start {
			continue
		}
		num := strings.TrimSpace(line[start+1 : end])
		rest := strings.TrimSpace(line[end+1:])
		if idx := strings.Index(rest, "#"); idx >= 0 {
			rest = strings.TrimSpace(rest[:idx])
		}
		fields := strings.Fields(rest)
		if len(fields) < 4 || fields[0] != target {
			continue
		}
		if strings.Contains(rest, "Anywhere") {
			nums = append(nums, num)
		}
	}
	for i := len(nums) - 1; i >= 0; i-- {
		_ = exec.CommandContext(ctx, "ufw", "--force", "delete", nums[i]).Run()
	}
}

func (l *NativeAdapter) AddFirewallRule(ctx context.Context, rule FirewallRule) error {
	if _, err := exec.LookPath("ufw"); err != nil {
		if rule.InsertTop {
			return fmt.Errorf("ufw is not installed on host")
		}
		return nil // ufw not installed on host; skip gracefully for standard installer rules
	}
	if rule.Port < 1 || rule.Port > 65535 {
		return fmt.Errorf("invalid port: %d", rule.Port)
	}
	proto := strings.ToLower(rule.Protocol)
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" {
		return fmt.Errorf("invalid protocol: %q", proto)
	}
	action := "allow"
	if strings.EqualFold(rule.Action, "deny") {
		action = "deny"
	}
	srcIP := strings.TrimSpace(rule.SourceIP)
	// UFW skips inserting a global DENY/ALLOW rule if an opposite global Anywhere rule already exists for the same port/proto.
	// Clear conflicting global Anywhere rules first so Port-Lock DENY and Unlock ALLOW always take effect on both IPv4 and IPv6.
	if rule.InsertTop && srcIP == "" {
		deleteUFWGlobalPortRules(ctx, rule.Port, proto)
	}
	var args []string
	if rule.InsertTop {
		// Use `ufw prepend` so IPv4 and IPv6 rules each go to the top of their respective family table
		// without failing on empty tables or falling back to appending below DENY rules.
		args = append(args, "prepend")
	}
	args = append(args, action)
	if srcIP != "" {
		args = append(args, "from", srcIP, "to", "any", "port", strconv.Itoa(rule.Port), "proto", proto)
	} else if rule.InsertTop {
		args = append(args, "proto", proto, "to", "any", "port", strconv.Itoa(rule.Port))
	} else {
		args = append(args, fmt.Sprintf("%d/%s", rule.Port, proto))
	}
	args = append(args, "comment", rule.Name)
	cmd := exec.CommandContext(ctx, "ufw", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ufw %s %d/%s: %w (%s)", action, rule.Port, proto, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func detectSSHDListenPortsLinux() []int {
	files := []string{"/etc/ssh/sshd_config"}
	if extra, err := filepath.Glob("/etc/ssh/sshd_config.d/*.conf"); err == nil {
		files = append(files, extra...)
	}
	seen := map[int]bool{22: true}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.EqualFold(fields[0], "Port") {
				if p, err := strconv.Atoi(fields[1]); err == nil && p >= 1 && p <= 65535 {
					seen[p] = true
				}
			}
		}
	}
	var out []int
	for p := range seen {
		out = append(out, p)
	}
	return out
}

func (l *NativeAdapter) EnsureFirewallEnabled(ctx context.Context) error {
	if _, err := exec.LookPath("ufw"); err != nil {
		return fmt.Errorf("ufw is not installed on host; cannot enforce port lock")
	}
	out, err := exec.CommandContext(ctx, "ufw", "status").Output()
	if err == nil && strings.Contains(strings.ToLower(string(out)), "status: active") {
		return nil
	}
	_ = exec.CommandContext(ctx, "ufw", "default", "deny", "incoming").Run()
	_ = exec.CommandContext(ctx, "ufw", "default", "allow", "outgoing").Run()
	// Always preserve detected SSH ports + hosting ports BEFORE enabling UFW so a custom sshd port
	// not present in the lock list can NEVER be accidentally locked out!
	for _, sshPort := range detectSSHDListenPortsLinux() {
		_ = exec.CommandContext(ctx, "ufw", "allow", fmt.Sprintf("%d/tcp", sshPort), "comment", "TulparOS-SSH-Safe").Run()
	}
	for _, spec := range []string{"80/tcp", "443/tcp", "25/tcp", "465/tcp", "587/tcp", "993/tcp", "53/tcp", "53/udp"} {
		_ = exec.CommandContext(ctx, "ufw", "allow", spec, "comment", "TulparOS-Hosting-Base").Run()
	}
	if enOut, enErr := exec.CommandContext(ctx, "ufw", "--force", "enable").CombinedOutput(); enErr != nil {
		return fmt.Errorf("ufw enable: %w (%s)", enErr, strings.TrimSpace(string(enOut)))
	}
	return nil
}

func (l *NativeAdapter) RemoveFirewallRule(ctx context.Context, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("firewall rule name is required")
	}
	if _, err := exec.LookPath("ufw"); err != nil {
		return nil
	}
	// Find rule numbers tagged with comment=<name> in reverse order in a single UFW listing pass.
	// Prefix mode (trailing "-") matches all rules in a group (e.g. "TulparOS-PortLock-");
	// otherwise match the exact comment token so "TulparOS-80" never deletes "TulparOS-8080".
	prefixMode := strings.HasSuffix(trimmed, "-")
	out, err := exec.CommandContext(ctx, "ufw", "status", "numbered").Output()
	if err != nil {
		return err
	}
	var nums []string
	for _, line := range strings.Split(string(out), "\n") {
		hashIdx := strings.Index(line, "#")
		if hashIdx < 0 {
			continue
		}
		comment := strings.TrimSpace(line[hashIdx+1:])
		matched := false
		if prefixMode {
			matched = strings.HasPrefix(comment, trimmed)
		} else {
			matched = comment == trimmed
		}
		if matched {
			start := strings.Index(line, "[")
			end := strings.Index(line, "]")
			if start >= 0 && end > start {
				nums = append(nums, strings.TrimSpace(line[start+1:end]))
			}
		}
	}
	var firstErr error
	for i := len(nums) - 1; i >= 0; i-- {
		if delOut, delErr := exec.CommandContext(ctx, "ufw", "--force", "delete", nums[i]).CombinedOutput(); delErr != nil && firstErr == nil {
			firstErr = fmt.Errorf("ufw delete %s: %w (%s)", nums[i], delErr, strings.TrimSpace(string(delOut)))
		}
	}
	return firstErr
}

func (l *NativeAdapter) ListFirewallRules(ctx context.Context) ([]FirewallRule, error) {
	if _, err := exec.LookPath("ufw"); err != nil {
		return []FirewallRule{}, nil
	}
	out, err := exec.CommandContext(ctx, "ufw", "status").Output()
	if err != nil {
		return []FirewallRule{}, nil
	}
	var rules []FirewallRule
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "TulparOS-") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		portPart := strings.Split(fields[0], "/")
		p, _ := strconv.Atoi(portPart[0])
		proto := "tcp"
		if len(portPart) > 1 {
			proto = portPart[1]
		}
		action := "allow"
		if strings.Contains(line, "DENY") || strings.Contains(line, "REJECT") {
			action = "deny"
		}
		idx := strings.Index(line, "TulparOS-")
		name := strings.Fields(line[idx:])[0]
		rules = append(rules, FirewallRule{Name: name, Port: p, Protocol: proto, Action: action, Enabled: true})
	}
	return rules, nil
}

func (l *NativeAdapter) UnbanIP(ctx context.Context, ip string) error {
	if _, err := exec.LookPath("ufw"); err != nil {
		return nil
	}
	_ = exec.CommandContext(ctx, "ufw", "delete", "deny", "from", ip).Run()
	return nil
}

func (l *NativeAdapter) EnsureUser(ctx context.Context, username string) error {
	if exec.CommandContext(ctx, "id", "-u", username).Run() == nil {
		return nil
	}
	return exec.CommandContext(ctx, "useradd", "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", username).Run()
}

func (l *NativeAdapter) RemoveUser(ctx context.Context, username string) error {
	if !strings.HasPrefix(username, "tulpar_") {
		return fmt.Errorf("refusing to delete non-tulpar OS user: %s", username)
	}
	_ = exec.CommandContext(ctx, "userdel", username).Run()
	return nil
}

// ApplyResourceLimit configures Linux cgroups v2 systemd slice ceilings (plan.md §10).
func (l *NativeAdapter) ApplyResourceLimit(ctx context.Context, spec ResourceLimitSpec) (string, error) {
	if !l.IsElevated() {
		return "linux-cgroups-v2", fmt.Errorf("applying Linux cgroups v2 limits requires root/elevated privileges")
	}
	slice := "tulpar-" + spec.Tenant + ".slice"
	out, err := exec.CommandContext(
		ctx, "systemctl", "set-property", slice,
		fmt.Sprintf("CPUQuota=%d%%", spec.CPUQuotaPct),
		fmt.Sprintf("MemoryMax=%dM", spec.RAMLimitMB),
		fmt.Sprintf("IOWeight=%d", spec.IOWeight),
		fmt.Sprintf("TasksMax=%d", spec.MaxProcs),
	).CombinedOutput()
	if err != nil {
		return "linux-cgroups-v2", fmt.Errorf("systemctl set-property %s failed: %w (%s)", slice, err, strings.TrimSpace(string(out)))
	}
	return "linux-cgroups-v2", nil
}

func (l *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error) {
	return CollectHostMetrics(ctx, "/")
}

// DiagnosePortConflict detects Ubuntu systemd-resolved Port 53 conflicts (plan.md §11.5 #4).
func (l *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string {
	if port == 53 {
		if err := exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "systemd-resolved").Run(); err == nil {
			return "systemd-resolved active on 127.0.0.53:53 — TulparOS DNS binds to interface IP without disabling systemd-resolved"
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
