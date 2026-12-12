package modules

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// CloudflaredConnectorInfo describes local cloudflared daemon status for a tunnel.
type CloudflaredConnectorInfo struct {
	Mode            string `json:"mode"`             // sandbox | live
	BinaryAvailable bool   `json:"binary_available"` // true when cloudflared binary is detected (or sandbox simulated)
	BinaryPath      string `json:"binary_path"`
	ActiveCount     int    `json:"active_count"`
}

type cfProc struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	status string // connected | sandbox_connected | binary_missing | stopped | error
}

// CloudflaredManager supervises local cloudflared tunnel connector processes safely.
// In Sandbox mode it never spawns host processes or touches the network/filesystem.
type CloudflaredManager struct {
	mu      sync.Mutex
	sandbox bool
	binDir  string
	procs   map[string]*cfProc
}

// NewCloudflaredManager creates a Cloudflared process manager.
func NewCloudflaredManager(binDir string, sandbox bool) *CloudflaredManager {
	return &CloudflaredManager{
		sandbox: sandbox,
		binDir:  binDir,
		procs:   make(map[string]*cfProc),
	}
}

// SetSandbox switches between simulated sandbox connectors and real local cloudflared processes.
func (m *CloudflaredManager) SetSandbox(sandbox bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sandbox = sandbox
}

// FindBinary locates cloudflared in TulparOS bin directory or system PATH.
func (m *CloudflaredManager) FindBinary() (string, bool) {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name = "cloudflared.exe"
	}
	if m.binDir != "" {
		cand := filepath.Join(m.binDir, name)
		if p, err := exec.LookPath(cand); err == nil {
			return p, true
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, true
	}
	return "", false
}

// Info returns overall cloudflared connector runtime metadata.
func (m *CloudflaredManager) Info() CloudflaredConnectorInfo {
	m.mu.Lock()
	sandbox := m.sandbox
	active := 0
	for _, p := range m.procs {
		if p.status == "connected" || p.status == "sandbox_connected" {
			active++
		}
	}
	m.mu.Unlock()

	if sandbox {
		return CloudflaredConnectorInfo{
			Mode:            "sandbox",
			BinaryAvailable: true,
			BinaryPath:      "sandbox://cloudflared-simulated",
			ActiveCount:     active,
		}
	}
	p, ok := m.FindBinary()
	return CloudflaredConnectorInfo{
		Mode:            "live",
		BinaryAvailable: ok,
		BinaryPath:      p,
		ActiveCount:     active,
	}
}

// Start launches (or simulates in sandbox) a cloudflared connector for tunnelID using rawToken.
// The raw token is passed directly via process args/stdin and is never logged.
func (m *CloudflaredManager) Start(tunnelID, rawToken string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if prev, ok := m.procs[tunnelID]; ok {
		if prev.cancel != nil {
			prev.cancel()
		}
		delete(m.procs, tunnelID)
	}

	if strings.TrimSpace(rawToken) == "" {
		return "token_missing"
	}

	if m.sandbox {
		m.procs[tunnelID] = &cfProc{status: "sandbox_connected"}
		return "sandbox_connected"
	}

	binPath, ok := m.FindBinary()
	if !ok {
		m.procs[tunnelID] = &cfProc{status: "binary_missing"}
		return "binary_missing"
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binPath, "tunnel", "--no-autoupdate", "run", "--token", rawToken)
	if err := cmd.Start(); err != nil {
		cancel()
		m.procs[tunnelID] = &cfProc{status: "error"}
		return "error"
	}

	proc := &cfProc{cancel: cancel, cmd: cmd, status: "connected"}
	m.procs[tunnelID] = proc

	go func(id string, c *exec.Cmd) {
		_ = c.Wait()
		m.mu.Lock()
		defer m.mu.Unlock()
		if cur, exists := m.procs[id]; exists && cur.cmd == c {
			cur.status = "stopped"
		}
	}(tunnelID, cmd)

	return "connected"
}

// Stop terminates the local connector for tunnelID if running.
func (m *CloudflaredManager) Stop(tunnelID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.procs[tunnelID]; ok {
		if prev.cancel != nil {
			prev.cancel()
		}
		delete(m.procs, tunnelID)
	}
}

// Status returns the live connector state for a specific tunnelID (or empty if unmanaged).
func (m *CloudflaredManager) Status(tunnelID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.procs[tunnelID]; ok {
		return p.status
	}
	return ""
}
