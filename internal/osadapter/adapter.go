package osadapter

import (
	"context"
	"net"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

// ServiceSpec describes a managed OS service to register under Windows SCM or Linux systemd.
type ServiceSpec struct {
	Name        string
	DisplayName string
	Description string
	ExecPath    string
	Args        []string
	WorkDir     string
	Env         map[string]string
	Category    string
	Port        int
}

// ServiceStatus represents the runtime state of a managed TulparOS service.
type ServiceStatus struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category"` // core | web | dns | mail | database | sftp
	Status      string `json:"status"`   // running | stopped | degraded | not_installed
	Port        int    `json:"port,omitempty"`
	Managed     bool   `json:"managed"`
	Simulated   bool   `json:"simulated"`
}

// FirewallRule represents a managed port/IP rule.
type FirewallRule struct {
	Name      string `json:"name"`
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"` // tcp | udp
	Action    string `json:"action"`   // allow | deny
	SourceIP  string `json:"source_ip,omitempty"`
	InsertTop bool   `json:"insert_top,omitempty"`
	Enabled   bool   `json:"enabled"`
}

// SystemMetrics holds read-only host and TulparOS runtime telemetry.
type SystemMetrics struct {
	Hostname       string  `json:"hostname"`
	LocalIP        string  `json:"local_ip"`
	OS             string  `json:"os"`
	Platform       string  `json:"platform"`
	Arch           string  `json:"arch"`
	UptimeSeconds  uint64  `json:"uptime_seconds"`
	CPUPercent     float64 `json:"cpu_percent"`
	CPUCores       int     `json:"cpu_cores"`
	MemUsedBytes        uint64  `json:"mem_used_bytes"`
	MemTotalBytes       uint64  `json:"mem_total_bytes"`
	MemPercent          float64 `json:"mem_percent"`
	MemAppBytes         uint64  `json:"mem_app_bytes,omitempty"`
	MemBalloonBytes     uint64  `json:"mem_balloon_bytes,omitempty"`
	MemBalloonSrc       string  `json:"mem_balloon_src,omitempty"`
	MemBalloonEstimated bool    `json:"mem_balloon_estimated,omitempty"`
	DiskUsedBytes       uint64  `json:"disk_used_bytes"`
	DiskTotalBytes uint64  `json:"disk_total_bytes"`
	DiskPercent    float64 `json:"disk_percent"`
	NetBytesRecv   uint64  `json:"net_bytes_recv"`
	NetBytesSent   uint64  `json:"net_bytes_sent"`
	PanelRAMMB     float64 `json:"panel_ram_mb"`
	Goroutines     int     `json:"goroutines"`
}

// DoctorPortCheck reports port availability and conflict hints (e.g., HTTP.sys / systemd-resolved).
type DoctorPortCheck struct {
	Port      int    `json:"port"`
	Role      string `json:"role"`
	Available bool   `json:"available"`
	Hint      string `json:"hint,omitempty"`
}

// ResourceLimitSpec defines per-tenant CPU/RAM/IO/Process isolation ceilings (plan.md §10).
type ResourceLimitSpec struct {
	Tenant      string `json:"tenant"`
	CPUQuotaPct int    `json:"cpu_quota_pct"`
	RAMLimitMB  int    `json:"ram_limit_mb"`
	IOWeight    int    `json:"io_weight"`
	MaxProcs    int    `json:"max_procs"`
}

// OSAdapter abstracts all operating-system specific operations (plan.md §10).
type OSAdapter interface {
	Mode() string // sandbox | windows | linux
	DefaultRootDir() string
	IsElevated() bool

	// ServiceManager
	InstallService(ctx context.Context, spec ServiceSpec) error
	UninstallService(ctx context.Context, name string) error
	ListServices(ctx context.Context) ([]ServiceStatus, error)
	StartService(ctx context.Context, name string) error
	StopService(ctx context.Context, name string) error
	RestartService(ctx context.Context, name string) error

	// FirewallManager
	AddFirewallRule(ctx context.Context, rule FirewallRule) error
	RemoveFirewallRule(ctx context.Context, name string) error
	ListFirewallRules(ctx context.Context) ([]FirewallRule, error)
	UnbanIP(ctx context.Context, ip string) error
	EnsureFirewallEnabled(ctx context.Context) error

	// UserIsolator
	EnsureUser(ctx context.Context, username string) error
	RemoveUser(ctx context.Context, username string) error

	// ResourceLimiter (Windows Job Objects / Linux cgroups v2 / Sandbox)
	ApplyResourceLimit(ctx context.Context, spec ResourceLimitSpec) (engine string, err error)

	// Diagnostics & Metrics
	CollectMetrics(ctx context.Context) (SystemMetrics, error)
	DiagnosePortConflict(ctx context.Context, port int) string
}

// CollectHostMetrics gathers read-only host metrics safely via gopsutil (works on Windows & Linux).
func CollectHostMetrics(ctx context.Context, diskPath string) (SystemMetrics, error) {
	m := SystemMetrics{
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		CPUCores:   runtime.NumCPU(),
		LocalIP:    detectLocalIP(),
		Goroutines: runtime.NumGoroutine(),
	}

	if info, err := host.InfoWithContext(ctx); err == nil {
		m.Hostname = info.Hostname
		m.Platform = info.Platform
		if info.PlatformVersion != "" {
			m.Platform = info.Platform + " " + info.PlatformVersion
		}
		m.UptimeSeconds = info.Uptime
	}

	if pcts, err := cpu.PercentWithContext(ctx, 100*time.Millisecond, false); err == nil && len(pcts) > 0 {
		m.CPUPercent = pcts[0]
	}

	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.MemUsedBytes = vm.Used
		m.MemTotalBytes = vm.Total
		m.MemPercent = vm.UsedPercent
		hv := DetectHypervisorMemory(vm.Used)
		m.MemAppBytes = hv.AppBytes
		m.MemBalloonBytes = hv.BalloonBytes
		m.MemBalloonSrc = hv.BalloonSrc
		m.MemBalloonEstimated = hv.BalloonEstimated
	}

	if diskPath == "" {
		if runtime.GOOS == "windows" {
			diskPath = "C:\\"
		} else {
			diskPath = "/"
		}
	}
	if du, err := disk.UsageWithContext(ctx, diskPath); err == nil {
		m.DiskUsedBytes = du.Used
		m.DiskTotalBytes = du.Total
		m.DiskPercent = du.UsedPercent
	}

	if counters, err := gnet.IOCountersWithContext(ctx, false); err == nil && len(counters) > 0 {
		m.NetBytesRecv = counters[0].BytesRecv
		m.NetBytesSent = counters[0].BytesSent
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	m.PanelRAMMB = float64(ms.Alloc) / (1024 * 1024)

	return m, nil
}

func detectLocalIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil {
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					return ip4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}
