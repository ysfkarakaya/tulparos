package supervisor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

// AlertFunc is invoked when a service crashes repeatedly (>= MaxConsecutiveFailures).
type AlertFunc func(serviceName string, failures int, lastErr error)

// Watchdog monitors critical managed services and restarts them with backoff (plan.md §11.1).
type Watchdog struct {
	adapter                osadapter.OSAdapter
	watched                map[string]bool
	failures               map[string]int
	MaxConsecutiveFailures int
	Interval               time.Duration
	OnAlert                AlertFunc
	mu                     sync.Mutex
}

// NewWatchdog creates a Service Watchdog bound to an OSAdapter.
func NewWatchdog(adapter osadapter.OSAdapter, interval time.Duration, onAlert AlertFunc) *Watchdog {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &Watchdog{
		adapter:                adapter,
		watched:                make(map[string]bool),
		failures:               make(map[string]int),
		MaxConsecutiveFailures: 3,
		Interval:               interval,
		OnAlert:                onAlert,
	}
}

// Watch enables auto-recovery monitoring for a service name.
func (w *Watchdog) Watch(serviceName string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watched[serviceName] = true
}

// Unwatch disables auto-recovery for a service (e.g., when intentionally stopped by admin).
func (w *Watchdog) Unwatch(serviceName string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.watched, serviceName)
	delete(w.failures, serviceName)
}

// CheckOnce inspects all watched services and attempts restart on stopped/degraded ones.
func (w *Watchdog) CheckOnce(ctx context.Context) error {
	services, err := w.adapter.ListServices(ctx)
	if err != nil {
		return err
	}

	statusByName := make(map[string]string, len(services))
	for _, s := range services {
		statusByName[s.Name] = s.Status
	}

	w.mu.Lock()
	names := make([]string, 0, len(w.watched))
	for n := range w.watched {
		names = append(names, n)
	}
	w.mu.Unlock()

	for _, name := range names {
		if statusByName[name] == "running" {
			w.mu.Lock()
			w.failures[name] = 0
			w.mu.Unlock()
			continue
		}

		restartErr := w.adapter.RestartService(ctx, name)
		w.mu.Lock()
		if restartErr == nil {
			w.failures[name] = 0
			w.mu.Unlock()
			continue
		}
		w.failures[name]++
		count := w.failures[name]
		alert := w.OnAlert
		threshold := w.MaxConsecutiveFailures
		w.mu.Unlock()

		if count >= threshold && alert != nil {
			alert(name, count, restartErr)
		}
	}
	return nil
}

// Start runs the Watchdog loop in the background until ctx is cancelled.
func (w *Watchdog) Start(ctx context.Context) {
	ticker := time.NewTicker(w.Interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = w.CheckOnce(ctx)
			}
		}
	}()
}

// ValidateAndApplyConfig writes candidate config to a temp file, validates syntax via validateFn,
// swaps atomically, and rolls back automatically if reloadFn fails (plan.md §11.1).
func ValidateAndApplyConfig(
	targetPath string,
	content []byte,
	validateFn func(candidatePath string) error,
	reloadFn func() error,
) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o750); err != nil {
		return fmt.Errorf("ensure config dir: %w", err)
	}

	candidate := targetPath + ".candidate"
	if err := os.WriteFile(candidate, content, 0o640); err != nil {
		return fmt.Errorf("write candidate config: %w", err)
	}
	defer func() { _ = os.Remove(candidate) }()

	if validateFn != nil {
		if err := validateFn(candidate); err != nil {
			return fmt.Errorf("config validation rejected (live config untouched): %w", err)
		}
	}

	var prevBytes []byte
	hadPrev := false
	if existing, err := os.ReadFile(targetPath); err == nil {
		prevBytes = existing
		hadPrev = true
	}

	if err := os.Rename(candidate, targetPath); err != nil {
		return fmt.Errorf("commit validated config: %w", err)
	}

	if reloadFn != nil {
		if err := reloadFn(); err != nil {
			if hadPrev {
				_ = os.WriteFile(targetPath, prevBytes, 0o640)
			} else {
				_ = os.Remove(targetPath)
			}
			return fmt.Errorf("service reload failed (rolled back to last good config): %w", err)
		}
	}
	return nil
}
