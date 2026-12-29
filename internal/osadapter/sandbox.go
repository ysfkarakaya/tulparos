package osadapter

import (
	"context"
	"fmt"
	"sync"
)

// SandboxAdapter simulates OS services, firewall rules, and users strictly in memory
// so developers can build & test TulparOS without touching host services or ports.
type SandboxAdapter struct {
	mu       sync.RWMutex
	services map[string]*ServiceStatus
	order    []string
	rules    map[string]FirewallRule
	users    map[string]bool
	banned   map[string]bool
}

// NewSandbox creates a pre-populated in-memory SandboxAdapter.
func NewSandbox() *SandboxAdapter {
	initial := []ServiceStatus{
		{Name: "TulparOS-Core", DisplayName: "TulparOS Core", Category: "core", Status: "running", Port: 9090, Managed: true, Simulated: true},
		{Name: "TulparOS-Caddy", DisplayName: "Caddy Web & SSL", Category: "web", Status: "running", Port: 443, Managed: true, Simulated: true},
		{Name: "TulparOS-CoreDNS", DisplayName: "CoreDNS Server", Category: "dns", Status: "running", Port: 53, Managed: true, Simulated: true},
		{Name: "TulparOS-Stalwart", DisplayName: "Stalwart Mail", Category: "mail", Status: "running", Port: 587, Managed: true, Simulated: true},
		{Name: "TulparOS-MariaDB", DisplayName: "MariaDB Server", Category: "database", Status: "running", Port: 3306, Managed: true, Simulated: true},
		{Name: "TulparOS-SFTPGo", DisplayName: "SFTPGo File Transfer", Category: "sftp", Status: "stopped", Port: 2022, Managed: true, Simulated: true},
	}

	svcMap := make(map[string]*ServiceStatus, len(initial))
	order := make([]string, 0, len(initial))
	for i := range initial {
		s := initial[i]
		svcMap[s.Name] = &s
		order = append(order, s.Name)
	}

	rules := map[string]FirewallRule{
		"TulparOS-Panel": {Name: "TulparOS-Panel", Port: 8443, Protocol: "tcp", Action: "allow", Enabled: true},
		"TulparOS-HTTP":  {Name: "TulparOS-HTTP", Port: 80, Protocol: "tcp", Action: "allow", Enabled: true},
		"TulparOS-HTTPS": {Name: "TulparOS-HTTPS", Port: 443, Protocol: "tcp", Action: "allow", Enabled: true},
	}

	return &SandboxAdapter{
		services: svcMap,
		order:    order,
		rules:    rules,
		users:    make(map[string]bool),
		banned:   make(map[string]bool),
	}
}

func (s *SandboxAdapter) Mode() string           { return "sandbox" }
func (s *SandboxAdapter) DefaultRootDir() string { return ".dev-data/sandbox-root" }
func (s *SandboxAdapter) IsElevated() bool       { return true }

func (s *SandboxAdapter) InstallService(_ context.Context, spec ServiceSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.services[spec.Name]; !exists {
		s.order = append(s.order, spec.Name)
	}
	cat := spec.Category
	if cat == "" {
		cat = "core"
	}
	disp := spec.DisplayName
	if disp == "" {
		disp = spec.Name
	}
	s.services[spec.Name] = &ServiceStatus{
		Name:        spec.Name,
		DisplayName: disp,
		Category:    cat,
		Status:      "running",
		Port:        spec.Port,
		Managed:     true,
		Simulated:   true,
	}
	return nil
}

func (s *SandboxAdapter) UninstallService(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.services, name)
	filtered := s.order[:0]
	for _, n := range s.order {
		if n != name {
			filtered = append(filtered, n)
		}
	}
	s.order = filtered
	return nil
}

func (s *SandboxAdapter) ListServices(_ context.Context) ([]ServiceStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]ServiceStatus, 0, len(s.order))
	for _, name := range s.order {
		if svc, ok := s.services[name]; ok {
			out = append(out, *svc)
		}
	}
	return out, nil
}

func (s *SandboxAdapter) StartService(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	svc, ok := s.services[name]
	if !ok {
		return fmt.Errorf("service not found: %s", name)
	}
	svc.Status = "running"
	return nil
}

func (s *SandboxAdapter) StopService(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	svc, ok := s.services[name]
	if !ok {
		return fmt.Errorf("service not found: %s", name)
	}
	if name == "TulparOS-Core" {
		return fmt.Errorf("cannot stop core service in sandbox")
	}
	svc.Status = "stopped"
	return nil
}

func (s *SandboxAdapter) RestartService(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	svc, ok := s.services[name]
	if !ok {
		return fmt.Errorf("service not found: %s", name)
	}
	svc.Status = "running"
	return nil
}

func (s *SandboxAdapter) AddFirewallRule(_ context.Context, rule FirewallRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules[rule.Name] = rule
	return nil
}

func (s *SandboxAdapter) RemoveFirewallRule(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rules, name)
	return nil
}

func (s *SandboxAdapter) ListFirewallRules(_ context.Context) ([]FirewallRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]FirewallRule, 0, len(s.rules))
	for _, r := range s.rules {
		out = append(out, r)
	}
	return out, nil
}

func (s *SandboxAdapter) UnbanIP(_ context.Context, ip string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.banned, ip)
	return nil
}

func (s *SandboxAdapter) EnsureFirewallEnabled(_ context.Context) error {
	return nil
}

func (s *SandboxAdapter) EnsureUser(_ context.Context, username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[username] = true
	return nil
}

func (s *SandboxAdapter) RemoveUser(_ context.Context, username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, username)
	return nil
}

func (s *SandboxAdapter) ApplyResourceLimit(_ context.Context, _ ResourceLimitSpec) (string, error) {
	return "sandbox-limiter", nil
}

func (s *SandboxAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error) {
	return CollectHostMetrics(ctx, "")
}

func (s *SandboxAdapter) DiagnosePortConflict(_ context.Context, _ int) string {
	return ""
}
