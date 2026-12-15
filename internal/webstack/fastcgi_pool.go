package webstack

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
)

// FastCGIPoolConfig configures a Windows php-cgi.exe (or cross-platform FastCGI) worker pool
// solving the single-request php-cgi limitation on Windows (plan.md §11.5 #1).
type FastCGIPoolConfig struct {
	Channel    string   // e.g. "8.3"
	BinaryPath string   // e.g. "C:\\TulparOS\\runtimes\\php\\8.3\\php-cgi.exe"
	BasePort   int      // e.g. 9100
	Workers    int      // number of concurrent php-cgi workers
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
		applyUnprivilegedPHPCred(cmd)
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

// WriteValidateAndReload implements Validate-Before-Reload for Caddy site configs (plan.md §11.1):
// writes candidate config to a temp file, runs `caddy validate` when caddyBin exists, atomically swaps,
// and reloads the root Caddyfile (importing all sites) so other live domains are never dropped.
func WriteValidateAndReload(ctx context.Context, sitesDir, caddyBin, domainName, content string) (validated bool, err error) {
	if err := os.MkdirAll(sitesDir, 0o750); err != nil {
		return false, err
	}
	finalPath := filepath.Join(sitesDir, domainName+".caddy")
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
		// Fallback copy on cross-device rename
		if wErr := os.WriteFile(finalPath, []byte(content), 0o640); wErr != nil {
			return validated, wErr
		}
	}
	if validated && caddyBin != "" {
		// Prefer root <root>/config/Caddyfile (imports sites/*.caddy) so all domains remain served!
		dataDir := filepath.Dir(filepath.Dir(sitesDir))
		reloadTarget := ResolveMainCaddyfile(dataDir)
		if reloadTarget == "" {
			reloadTarget = finalPath
		}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = exec.CommandContext(rctx, caddyBin, "reload", "--config", reloadTarget, "--adapter", "caddyfile").Run()
	}
	return validated, nil
}
