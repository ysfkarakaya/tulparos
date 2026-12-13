package plugin

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/dop251/goja"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

const pluginJSTimeout = 3 * time.Second

func runVMWithTimeout(vm *goja.Runtime, fn func() (goja.Value, error)) (goja.Value, error) {
	vm.ClearInterrupt()
	timer := time.AfterFunc(pluginJSTimeout, func() {
		vm.Interrupt("plugin execution timeout exceeded")
	})
	defer func() {
		timer.Stop()
		vm.ClearInterrupt()
	}()
	return fn()
}

// SandboxJSRuntime executes a Tier 1 JavaScript plugin safely inside a Goja VM (plan.md §7.2).
// Every JS invocation is serialized per VM instance so concurrent hooks remain 100% thread-safe.
type SandboxJSRuntime struct {
	mu       sync.Mutex
	vm       *goja.Runtime
	manifest *Manifest
	config   map[string]any
	logs     []string
}

// LoadSandboxJS compiles and loads a JS plugin script, binding permission-checked tulpar.* APIs.
func LoadSandboxJS(
	manifest *Manifest,
	script string,
	cfg map[string]any,
	grantedPerms []string,
	bus *hooks.Bus,
	logger *slog.Logger,
) (*SandboxJSRuntime, error) {
	vm := goja.New()
	rt := &SandboxJSRuntime{
		vm:       vm,
		manifest: manifest,
		config:   cfg,
		logs:     []string{},
	}

	tulparObj := vm.NewObject()

	_ = tulparObj.Set("log", func(msg string) {
		rt.logs = append(rt.logs, msg)
		if len(rt.logs) > 50 {
			rt.logs = rt.logs[len(rt.logs)-50:]
		}
		if logger != nil {
			logger.Info("plugin.log", "plugin", manifest.ID, "msg", msg)
		}
	})

	_ = tulparObj.Set("getConfig", func() map[string]any {
		return rt.config
	})

	_ = tulparObj.Set("addAction", func(hookName string, fn goja.Callable) error {
		needed := "hooks:subscribe:" + hookName
		if !hasPerm(grantedPerms, needed) && !hasPerm(grantedPerms, "hooks:subscribe:*") {
			return fmt.Errorf("permission denied for action %s (needs %s)", hookName, needed)
		}
		bus.AddAction(hookName, manifest.ID, 10, func(_ context.Context, payload map[string]any) error {
			rt.mu.Lock()
			defer rt.mu.Unlock()
			_, err := runVMWithTimeout(rt.vm, func() (goja.Value, error) {
				return fn(goja.Undefined(), rt.vm.ToValue(payload))
			})
			return err
		})
		return nil
	})

	_ = tulparObj.Set("addFilter", func(filterName string, fn goja.Callable) error {
		needed := "filters:register:" + filterName
		if !hasPerm(grantedPerms, needed) && !hasPerm(grantedPerms, "filters:register:*") {
			return fmt.Errorf("permission denied for filter %s (needs %s)", filterName, needed)
		}
		bus.AddFilter(filterName, manifest.ID, 10, func(_ context.Context, value any, meta map[string]any) (any, error) {
			rt.mu.Lock()
			defer rt.mu.Unlock()
			res, err := runVMWithTimeout(rt.vm, func() (goja.Value, error) {
				return fn(goja.Undefined(), rt.vm.ToValue(value), rt.vm.ToValue(meta))
			})
			if err != nil {
				return value, err
			}
			return res.Export(), nil
		})
		return nil
	})

	_ = vm.Set("tulpar", tulparObj)

	if _, err := runVMWithTimeout(vm, func() (goja.Value, error) {
		return vm.RunString(script)
	}); err != nil {
		bus.UnregisterPlugin(manifest.ID)
		return nil, fmt.Errorf("evaluate sandbox-js plugin %s: %w", manifest.ID, err)
	}
	return rt, nil
}

// UpdateConfig hot-updates plugin config inside the running VM.
func (r *SandboxJSRuntime) UpdateConfig(cfg map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.config = cfg
}

// Logs returns recent plugin log lines.
func (r *SandboxJSRuntime) Logs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.logs...)
}

func hasPerm(granted []string, perm string) bool {
	return slices.Contains(granted, perm)
}
