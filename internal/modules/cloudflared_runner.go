package modules

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// CloudflaredConnectorInfo describes local cloudflared daemon status.
type CloudflaredConnectorInfo struct {
	Mode            string `json:"mode"`             // sandbox | live
	GlobalSandbox   bool   `json:"global_sandbox"`   // true when server started with --sandbox
	LiveOverride    bool   `json:"live_override"`    // true when user explicitly enabled live cloudflared
	BinaryAvailable bool   `json:"binary_available"` // true when real cloudflared binary exists on disk
	BinaryPath      string `json:"binary_path"`
	ActiveCount     int    `json:"active_count"`
}

type cfProc struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	pid    int
	status string // connected | sandbox_connected | binary_missing | stopped | error
	logs   []string
}

// CloudflaredManager supervises local cloudflared tunnel connector processes safely.
// In Sandbox mode it defaults to simulation, unless the user explicitly enables LiveOverride,
// in which case it runs cloudflared strictly as a managed child process from TulparOS's isolated bin dir.
type CloudflaredManager struct {
	mu           sync.Mutex
	sandbox      bool
	liveOverride bool
	binDir       string
	procs        map[string]*cfProc
}

// NewCloudflaredManager creates a Cloudflared process manager.
func NewCloudflaredManager(binDir string, sandbox bool) *CloudflaredManager {
	return &CloudflaredManager{
		sandbox: sandbox,
		binDir:  binDir,
		procs:   make(map[string]*cfProc),
	}
}

// SetSandbox sets the global server sandbox flag.
func (m *CloudflaredManager) SetSandbox(sandbox bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sandbox = sandbox
}

// SetLiveOverride enables or disables real cloudflared execution even while global sandbox is active.
func (m *CloudflaredManager) SetLiveOverride(live bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.liveOverride = live
}

func (m *CloudflaredManager) isEffectivelyLiveLocked() bool {
	return !m.sandbox || m.liveOverride
}

// FindBinary locates cloudflared in TulparOS's isolated bin directory or system PATH.
func (m *CloudflaredManager) FindBinary() (string, bool) {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name = "cloudflared.exe"
	}
	if m.binDir != "" {
		cand := filepath.Join(m.binDir, name)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Size() > 1024*1024 {
			return cand, true
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, true
	}
	return "", false
}

// CloudflaredDownloadURL returns the official Cloudflare GitHub release URL for the current OS/Arch.
func CloudflaredDownloadURL() (string, string, error) {
	const base = "https://github.com/cloudflare/cloudflared/releases/latest/download/"
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "arm64" {
			return base + "cloudflared-windows-arm64.exe", "cloudflared.exe", nil
		}
		return base + "cloudflared-windows-amd64.exe", "cloudflared.exe", nil
	case "linux":
		switch runtime.GOARCH {
		case "arm64":
			return base + "cloudflared-linux-arm64", "cloudflared", nil
		case "amd64":
			return base + "cloudflared-linux-amd64", "cloudflared", nil
		}
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return base + "cloudflared-darwin-arm64.tgz", "cloudflared", nil
		}
	}
	return "", "", fmt.Errorf("unsupported platform %s/%s for automatic cloudflared download", runtime.GOOS, runtime.GOARCH)
}

// DownloadBinary fetches the official cloudflared binary strictly into TulparOS's isolated bin directory.
// Never touches OS directories, Windows Services, or Registry (100% Zero-Trace).
func (m *CloudflaredManager) DownloadBinary(ctx context.Context) (string, error) {
	if m.binDir == "" {
		return "", errors.New("bin directory not configured")
	}
	if p, ok := m.FindBinary(); ok {
		return p, nil
	}
	dlURL, binName, err := CloudflaredDownloadURL()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(m.binDir, 0o750); err != nil {
		return "", err
	}
	dest := filepath.Join(m.binDir, binName)
	tmp := dest + ".download"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "TulparOS/1.0")

	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cloudflared download failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cloudflared download returned HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	written, copyErr := io.Copy(f, io.LimitReader(resp.Body, 150<<20))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || written < 1024*1024 {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		return "", errors.New("downloaded cloudflared binary appears incomplete")
	}

	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dest, 0o755)
	}
	return dest, nil
}

// Info returns overall cloudflared connector runtime metadata.
func (m *CloudflaredManager) Info() CloudflaredConnectorInfo {
	m.mu.Lock()
	globalSandbox := m.sandbox
	liveOverride := m.liveOverride
	live := m.isEffectivelyLiveLocked()
	active := 0
	for _, p := range m.procs {
		if p.status == "connected" || p.status == "sandbox_connected" {
			active++
		}
	}
	m.mu.Unlock()

	binPath, binOK := m.FindBinary()
	mode := "sandbox"
	if live {
		mode = "live"
	}
	if !live && !binOK {
		binPath = filepath.Join(m.binDir, "cloudflared")
		if runtime.GOOS == "windows" {
			binPath += ".exe"
		}
	}

	return CloudflaredConnectorInfo{
		Mode:            mode,
		GlobalSandbox:   globalSandbox,
		LiveOverride:    liveOverride,
		BinaryAvailable: binOK,
		BinaryPath:      binPath,
		ActiveCount:     active,
	}
}

func appendLogLocked(p *cfProc, line, secretToken string) {
	if secretToken != "" {
		line = strings.ReplaceAll(line, secretToken, "[REDACTED]")
	}
	p.logs = append(p.logs, line)
	if len(p.logs) > 120 {
		p.logs = p.logs[len(p.logs)-120:]
	}
}

// Start launches (or simulates in sandbox) a cloudflared connector for tunnelID using rawToken.
// The raw token is never logged.
func (m *CloudflaredManager) Start(tunnelID, rawToken string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if prev, ok := m.procs[tunnelID]; ok {
		if prev.cancel != nil {
			prev.cancel()
		}
		delete(m.procs, tunnelID)
	}

	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return "token_missing"
	}

	ts := time.Now().Format("15:04:05")
	if !m.isEffectivelyLiveLocked() {
		m.procs[tunnelID] = &cfProc{
			status: "sandbox_connected",
			logs: []string{
				fmt.Sprintf("[%s] [sandbox] cloudflared simülasyon modunda aktif (ana PC'de gerçek süreç başlatılmadı).", ts),
				fmt.Sprintf("[%s] [sandbox] Gerçek bağlantı için Cloudflare kartından 'Gerçek cloudflared Bağlayıcısı' anahtarını açabilirsiniz.", ts),
			},
		}
		return "sandbox_connected"
	}

	binPath, ok := m.FindBinary()
	if !ok {
		m.procs[tunnelID] = &cfProc{
			status: "binary_missing",
			logs: []string{
				fmt.Sprintf("[%s] [error] cloudflared bulunamadı. Cloudflare panelinden 'cloudflared İndir' butonuna tıklayın.", ts),
			},
		}
		return "binary_missing"
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binPath, "tunnel", "--no-autoupdate", "run", "--token", rawToken)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()

	if err := cmd.Start(); err != nil {
		cancel()
		m.procs[tunnelID] = &cfProc{
			status: "error",
			logs:   []string{fmt.Sprintf("[%s] [error] cloudflared başlatılamadı: %v", ts, err)},
		}
		return "error"
	}

	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	proc := &cfProc{
		cancel: cancel,
		cmd:    cmd,
		pid:    pid,
		status: "connected",
		logs: []string{
			fmt.Sprintf("[%s] [live] cloudflared başlatıldı (PID %d, binary: %s)", ts, pid, binPath),
		},
	}
	m.procs[tunnelID] = proc

	streamPipe := func(r io.Reader) {
		if r == nil {
			return
		}
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := sc.Text()
			m.mu.Lock()
			if cur, exists := m.procs[tunnelID]; exists && cur == proc {
				appendLogLocked(cur, line, rawToken)
			}
			m.mu.Unlock()
		}
	}
	go streamPipe(stdout)
	go streamPipe(stderr)

	go func(id string, c *exec.Cmd) {
		err := c.Wait()
		m.mu.Lock()
		defer m.mu.Unlock()
		if cur, exists := m.procs[id]; exists && cur.cmd == c {
			cur.status = "stopped"
			msg := fmt.Sprintf("[%s] [live] cloudflared süreci sonlandı", time.Now().Format("15:04:05"))
			if err != nil {
				msg += ": " + err.Error()
			}
			appendLogLocked(cur, msg, rawToken)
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

// StopAll terminates all running cloudflared child processes cleanly (Zero-Trace shutdown).
func (m *CloudflaredManager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, p := range m.procs {
		if p.cancel != nil {
			p.cancel()
		}
		delete(m.procs, id)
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

// Logs returns the captured recent log lines for a tunnel connector.
func (m *CloudflaredManager) Logs(tunnelID string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.procs[tunnelID]; ok {
		out := make([]string, len(p.logs))
		copy(out, p.logs)
		return out
	}
	return []string{"Henüz cloudflared bağlayıcı logu yok (tünel başlatıldığında burada canlı görünür)."}
}
