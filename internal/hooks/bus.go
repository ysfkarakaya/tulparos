package hooks

import (
	"context"
	"sort"
	"sync"
)

// ActionHandler reacts to a core lifecycle event (WordPress add_action equivalent).
type ActionHandler func(ctx context.Context, payload map[string]any) error

// FilterHandler transforms a value along a priority chain (WordPress add_filter equivalent).
type FilterHandler func(ctx context.Context, value any, meta map[string]any) (any, error)

type actionEntry struct {
	pluginID string
	priority int
	fn       ActionHandler
}

type filterEntry struct {
	pluginID string
	priority int
	fn       FilterHandler
}

// Bus is the thread-safe WordPress-style Action & Filter event bus for TulparOS Core and Plugins.
type Bus struct {
	mu      sync.RWMutex
	actions map[string][]actionEntry
	filters map[string][]filterEntry
}

// NewBus creates an empty Hook & Filter bus.
func NewBus() *Bus {
	return &Bus{
		actions: make(map[string][]actionEntry),
		filters: make(map[string][]filterEntry),
	}
}

// AddAction registers a listener for hookName with ascending priority (default 10).
func (b *Bus) AddAction(hookName, pluginID string, priority int, fn ActionHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := append(b.actions[hookName], actionEntry{pluginID: pluginID, priority: priority, fn: fn})
	sort.SliceStable(list, func(i, j int) bool { return list[i].priority < list[j].priority })
	b.actions[hookName] = list
}

// AddFilter registers a value modifier for filterName with ascending priority.
func (b *Bus) AddFilter(filterName, pluginID string, priority int, fn FilterHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := append(b.filters[filterName], filterEntry{pluginID: pluginID, priority: priority, fn: fn})
	sort.SliceStable(list, func(i, j int) bool { return list[i].priority < list[j].priority })
	b.filters[filterName] = list
}

// UnregisterPlugin removes all actions and filters registered by pluginID (Zero-Leak deactivate/uninstall).
func (b *Bus) UnregisterPlugin(pluginID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for hook, entries := range b.actions {
		kept := entries[:0]
		for _, e := range entries {
			if e.pluginID != pluginID {
				kept = append(kept, e)
			}
		}
		b.actions[hook] = kept
	}
	for filter, entries := range b.filters {
		kept := entries[:0]
		for _, e := range entries {
			if e.pluginID != pluginID {
				kept = append(kept, e)
			}
		}
		b.filters[filter] = kept
	}
}

// DoAction executes all handlers subscribed to hookName, isolating errors per listener.
func (b *Bus) DoAction(ctx context.Context, hookName string, payload map[string]any) []error {
	b.mu.RLock()
	entries := append([]actionEntry(nil), b.actions[hookName]...)
	b.mu.RUnlock()

	var errs []error
	for _, e := range entries {
		if err := safeActionCall(ctx, e.fn, payload); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// ApplyFilters passes value through every registered filter in priority order.
// If a plugin filter fails or panics, the previous good value is preserved so core stays safe.
func (b *Bus) ApplyFilters(ctx context.Context, filterName string, value any, meta map[string]any) (any, []error) {
	b.mu.RLock()
	entries := append([]filterEntry(nil), b.filters[filterName]...)
	b.mu.RUnlock()

	cur := value
	var errs []error
	for _, e := range entries {
		next, err := safeFilterCall(ctx, e.fn, cur, meta)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		cur = next
	}
	return cur, errs
}

func safeActionCall(ctx context.Context, fn ActionHandler, payload map[string]any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &PanicError{Recovered: r}
		}
	}()
	return fn(ctx, payload)
}

func safeFilterCall(ctx context.Context, fn FilterHandler, val any, meta map[string]any) (out any, err error) {
	defer func() {
		if r := recover(); r != nil {
			out = val
			err = &PanicError{Recovered: r}
		}
	}()
	return fn(ctx, val, meta)
}

// PanicError wraps a recovered plugin panic so a buggy plugin can never crash TulparOS Core.
type PanicError struct {
	Recovered any
}

func (p *PanicError) Error() string { return "plugin panicked" }
