package webstack

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FastCGIPoolConfig configures a Windows php-cgi.exe (or cross-platform FastCGI) worker pool
// solving the single-request php-cgi limitation on Windows (plan.md §11.5 #1).
type FastCGIPoolConfig struct {
	Channel    string   // e.g. "8.3"
	BinaryPath string   // e.g. "C:\\TulparOS\\runtimes\\php\\8.3\\php-cgi.exe"
	BasePort   int      // e.g. 9100
	Workers    int      // number of concurrent php-cgi workers
	OSUser     string   // optional Linux OS user (e.g. "tulpar_u_alice") for per-tenant kernel UID/GID isolation
	Env        []string // extra env such as PHP_FCGI_MAX_REQUESTS=500
}

// FastCGIPool supervises N php-cgi worker processes with automatic restart backoff.
type FastCGIPool struct {
	cfg      FastCGIPoolConfig
	mu       sync.Mutex
	cancel   context.CancelFunc
	running  bool
	restarts int
}

// FastCGIPortForChannel returns a deterministic non-overlapping base port per PHP version channel.
// Each version needs two consecutive ports. Leave room for additional workers.
func FastCGIPortForChannel(channel string) int {
	if !phpChannel.MatchString(channel) {
		return 0
	}
	a, b, _ := strings.Cut(channel, ".")
	major, _ := strconv.Atoi(a)
	minor, _ := strconv.Atoi(b)
	return 19000 + (major*100+minor)*4
}

// FastCGIPortForTenant returns a deterministic even base port in [24000, 31998]
// (4,000 two-port slots cleanly separated from shared 21800..22999 pools and Linux 32768+ ephemeral ports)
// for a per-tenant isolated (tenantKey, channel) PHP FastCGI pool.
func FastCGIPortForTenant(tenantKey, channel string) int {
	if strings.TrimSpace(tenantKey) == "" || !phpChannel.MatchString(channel) {
		return 0
	}
	sum := sha256.Sum256([]byte("tulpar-fcgi-tenant:" + strings.TrimSpace(tenantKey) + ":" + channel))
	slot := int(binary.BigEndian.Uint32(sum[:4]) % 4000)
	return 24000 + slot*2
}

// FastCGIPoolManager manages multiple PHP version FastCGI pools dynamically on-demand,
// avoiding idle RAM consumption for unused PHP versions.
type FastCGIPoolManager struct {
	mu          sync.Mutex
	runtimesDir string
	workers     int
	pools       map[string]*FastCGIPool
}

// NewFastCGIPoolManager constructs an on-demand multi-PHP FastCGI pool manager.
func NewFastCGIPoolManager(runtimesDir string, workersPerPool int) *FastCGIPoolManager {
	if workersPerPool <= 0 || workersPerPool > 4 {
		workersPerPool = 2
	}
	return &FastCGIPoolManager{
		runtimesDir: runtimesDir,
		workers:     workersPerPool,
		pools:       make(map[string]*FastCGIPool),
	}
}

// EnsurePool lazily starts a FastCGI pool for the given PHP channel if its php-cgi binary exists.
func (m *FastCGIPoolManager) EnsurePool(ctx context.Context, channel string) (*FastCGIPool, error) {
	if channel == "" {
		channel = "8.3"
	}
	m.mu.Lock()
	if existing, ok := m.pools[channel]; ok {
		m.mu.Unlock()
		return existing, nil
	}
	binary, _, ok := resolvePHP(ctx, m.runtimesDir, channel, true)
	if !ok {
		m.mu.Unlock()
		return nil, fmt.Errorf("PHP CGI %s unavailable", channel)
	}
	pool := NewFastCGIPool(FastCGIPoolConfig{
		Channel:    channel,
		BinaryPath: binary,
		BasePort:   FastCGIPortForChannel(channel),
		Workers:    m.workers,
	})
	m.pools[channel] = pool
	m.mu.Unlock()

	if err := pool.Start(ctx); err != nil {
		m.mu.Lock()
		delete(m.pools, channel)
		m.mu.Unlock()
		return nil, err
	}
	return pool, nil
}

// EnsureTenantPool lazily starts a dedicated PHP FastCGI pool running strictly under osUser's UID/GID
// for the given (tenantKey, channel) pair, returning the pool and its assigned base port.
func (m *FastCGIPoolManager) EnsureTenantPool(ctx context.Context, tenantKey, osUser, channel string) (*FastCGIPool, int, error) {
	if channel == "" {
		channel = "8.3"
	}
	tenantKey = strings.TrimSpace(tenantKey)
	if tenantKey == "" {
		p, err := m.EnsurePool(ctx, channel)
		return p, FastCGIPortForChannel(channel), err
	}
	poolKey := "tenant:" + tenantKey + ":" + channel
	basePort := FastCGIPortForTenant(tenantKey, channel)
	if basePort == 0 {
		return nil, 0, fmt.Errorf("invalid PHP channel %q for tenant pool", channel)
	}

	m.mu.Lock()
	if existing, ok := m.pools[poolKey]; ok {
		m.mu.Unlock()
		return existing, existing.cfg.BasePort, nil
	}
	binary, _, ok := resolvePHP(ctx, m.runtimesDir, channel, true)
	if !ok {
		m.mu.Unlock()
		return nil, 0, fmt.Errorf("PHP CGI %s unavailable", channel)
	}
	// Resolve rare hash collision with another active pool by probing next even slot.
	usedPorts := make(map[int]bool, len(m.pools))
	for _, p := range m.pools {
		usedPorts[p.cfg.BasePort] = true
	}
	for usedPorts[basePort] {
		basePort += 2
		if basePort > 31998 {
			basePort = 24000
		}
	}
	workers := m.workers
	if workers > 2 {
		workers = 2
	}
	pool := NewFastCGIPool(FastCGIPoolConfig{
		Channel:    channel,
		BinaryPath: binary,
		BasePort:   basePort,
		Workers:    workers,
		OSUser:     strings.TrimSpace(osUser),
	})
	m.pools[poolKey] = pool
	m.mu.Unlock()

	if err := pool.Start(ctx); err != nil {
		m.mu.Lock()
		delete(m.pools, poolKey)
		m.mu.Unlock()
		return nil, 0, err
	}
	return pool, basePort, nil
}

// StopTenantPools gracefully terminates all isolated PHP FastCGI pools owned by tenantKey.
func (m *FastCGIPoolManager) StopTenantPools(tenantKey string) {
	tenantKey = strings.TrimSpace(tenantKey)
	if tenantKey == "" {
		return
	}
	prefix := "tenant:" + tenantKey + ":"
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, p := range m.pools {
		if strings.HasPrefix(k, prefix) {
			p.Stop()
			delete(m.pools, k)
		}
	}
}

// StopAll gracefully shuts down all active PHP FastCGI pools.
func (m *FastCGIPoolManager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch, p := range m.pools {
		p.Stop()
		delete(m.pools, ch)
	}
}

// ActiveChannels returns all PHP channels that currently have running FastCGI pools.
func (m *FastCGIPoolManager) ActiveChannels() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.pools))
	for ch, p := range m.pools {
		if running, _, _ := p.Stats(); running {
			out = append(out, ch)
		}
	}
	return out
}

// NewFastCGIPool creates a FastCGI worker pool supervisor.
func NewFastCGIPool(cfg FastCGIPoolConfig) *FastCGIPool {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.BasePort <= 0 {
		cfg.BasePort = 9100
	}
	return &FastCGIPool{cfg: cfg}
}

// Upstreams returns the 127.0.0.1:PORT list that Caddy php_fastcgi load-balances across.
func (p *FastCGIPool) Upstreams() []string {
	out := make([]string, 0, p.cfg.Workers)
	for i := 0; i < p.cfg.Workers; i++ {
		out = append(out, fmt.Sprintf("127.0.0.1:%d", p.cfg.BasePort+i))
	}
	return out
}

// Start launches all configured FastCGI workers in supervised goroutines.
func (p *FastCGIPool) Start(parent context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		return nil
	}
	if _, err := os.Stat(p.cfg.BinaryPath); err != nil {
		return fmt.Errorf("php-cgi binary not found at %s: %w", p.cfg.BinaryPath, err)
	}
	ctx, cancel := context.WithCancel(parent)
	p.cancel = cancel
	p.running = true

	for i := 0; i < p.cfg.Workers; i++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p.cfg.BasePort+i)
		go p.superviseWorker(ctx, addr)
	}
	return nil
}

// Stop gracefully terminates all supervised workers.
func (p *FastCGIPool) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.running = false
}

// Stats returns pool running status and total restart count.
func (p *FastCGIPool) Stats() (running bool, workers int, restarts int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running, p.cfg.Workers, p.restarts
}

// DefaultPHPDisableFunctions lists OS command execution functions disabled in managed PHP pools
// to prevent customer web shells from escaping into host commands.
const DefaultPHPDisableFunctions = "exec,passthru,shell_exec,system,proc_open,popen,pcntl_exec"

func effectivePHPDisableFunctions() string {
	if v, ok := os.LookupEnv("TULPAR_PHP_DISABLE_FUNCTIONS"); ok {
		return strings.TrimSpace(v)
	}
	return DefaultPHPDisableFunctions
}

func (p *FastCGIPool) superviseWorker(ctx context.Context, addr string) {
	backoff := 200 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		args := []string{"-d", "expose_php=0"}
		if dis := effectivePHPDisableFunctions(); dis != "" {
			args = append(args, "-d", "disable_functions="+dis)
		}
		args = append(args, "-b", addr)
		cmd := exec.CommandContext(ctx, p.cfg.BinaryPath, args...)
		applyTenantPHPCred(cmd, p.cfg.OSUser)
		cmd.Env = append(os.Environ(), "PHP_FCGI_MAX_REQUESTS=500")
		cmd.Env = append(cmd.Env, p.cfg.Env...)
		_ = cmd.Run()

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			p.mu.Lock()
			p.restarts++
			p.mu.Unlock()
			if backoff < 5*time.Second {
				backoff *= 2
			}
		}
	}
}

// ResolveMainCaddyfile locates the root Caddyfile (<root>/config/Caddyfile) that imports all site blocks.
func ResolveMainCaddyfile(dataDir string) string {
	candidates := []string{
		filepath.Join(filepath.Dir(dataDir), "config", "Caddyfile"),
		filepath.Join(dataDir, "caddy", "Caddyfile"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// ReloadCaddyMain reloads the root Caddyfile so all active domains and panel routes stay live together.
func ReloadCaddyMain(ctx context.Context, dataDir, caddyBin string) error {
	if caddyBin == "" {
		return nil
	}
	mainCfg := ResolveMainCaddyfile(dataDir)
	if mainCfg == "" {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(rctx, caddyBin, "reload", "--config", mainCfg, "--adapter", "caddyfile").CombinedOutput()
	if err != nil {
		return fmt.Errorf("caddy reload %s: %w (%s)", mainCfg, err, strings.TrimSpace(string(out)))
	}
	return nil
}

var caddyPublish sync.Mutex

// WriteValidateAndReload implements Validate-Before-Reload for Caddy site configs (plan.md §11.1):
// writes candidate config to a temp file, runs `caddy validate` when caddyBin exists, atomically swaps,
// and reloads the root Caddyfile (importing all sites) so other live domains are never dropped.
func WriteValidateAndReload(ctx context.Context, sitesDir, caddyBin, domainName, content string) (validated bool, err error) {
	if err := os.MkdirAll(sitesDir, 0o750); err != nil {
		return false, err
	}
	caddyPublish.Lock()
	defer caddyPublish.Unlock()
	finalPath := filepath.Join(sitesDir, domainName+".caddy")
	old, readErr := os.ReadFile(finalPath)
	if readErr != nil && !os.IsNotExist(readErr) {
		return false, readErr
	}
	tmpPath := finalPath + ".candidate"
	if err := os.WriteFile(tmpPath, []byte(content), 0o640); err != nil {
		return false, err
	}
	defer func() { _ = os.Remove(tmpPath) }()

	if caddyBin != "" {
		if _, statErr := os.Stat(caddyBin); statErr == nil {
			vctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			out, vErr := exec.CommandContext(vctx, caddyBin, "validate", "--config", tmpPath, "--adapter", "caddyfile").CombinedOutput()
			if vErr != nil {
				return false, fmt.Errorf("caddy validate rejected config (live site untouched): %s", string(out))
			}
			validated = true
		}
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return false, err
	}
	if !validated {
		return false, nil
	}
	dataDir := filepath.Dir(filepath.Dir(sitesDir))
	main := ResolveMainCaddyfile(dataDir)
	if main == "" {
		main = finalPath
	}
	for _, op := range []string{"validate", "reload"} {
		child, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, err := exec.CommandContext(child, caddyBin, op, "--config", main, "--adapter", "caddyfile").CombinedOutput()
		cancel()
		if err != nil {
			var undo error
			if readErr == nil {
				undo = os.WriteFile(tmpPath, old, 0640)
				if undo == nil {
					undo = os.Rename(tmpPath, finalPath)
				}
			} else {
				undo = os.Remove(finalPath)
			}
			return false, errors.Join(fmt.Errorf("Caddy %s failed: %w (%s)", op, err, strings.TrimSpace(string(out))), undo)
		}
	}
	return true, nil
}
