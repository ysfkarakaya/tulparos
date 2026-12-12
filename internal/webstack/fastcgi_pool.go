package webstack

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

func (p *FastCGIPool) superviseWorker(ctx context.Context, addr string) {
	backoff := 200 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		cmd := exec.CommandContext(ctx, p.cfg.BinaryPath, "-b", addr)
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

// WriteValidateAndReload implements Validate-Before-Reload for Caddy site configs (plan.md §11.1):
// writes candidate config to a temp file, runs `caddy validate` when caddyBin exists, and atomically swaps.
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
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = exec.CommandContext(rctx, caddyBin, "reload", "--config", finalPath, "--adapter", "caddyfile").Run()
	}
	return validated, nil
}
