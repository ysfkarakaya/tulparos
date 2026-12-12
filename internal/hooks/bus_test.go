package hooks

import (
	"context"
	"testing"
)

func TestActionsFiltersPriorityAndUnregister(t *testing.T) {
	ctx := context.Background()
	bus := NewBus()

	var order []string
	bus.AddAction("domain.created", "p2", 20, func(_ context.Context, _ map[string]any) error {
		order = append(order, "p2")
		return nil
	})
	bus.AddAction("domain.created", "p1", 5, func(_ context.Context, _ map[string]any) error {
		order = append(order, "p1")
		return nil
	})
	// Panicking plugin must not prevent other plugins or crash host
	bus.AddAction("domain.created", "bad", 10, func(_ context.Context, _ map[string]any) error {
		panic("boom")
	})

	errs := bus.DoAction(ctx, "domain.created", map[string]any{"domain": "example.com"})
	if len(errs) != 1 {
		t.Fatalf("expected 1 recovered error, got %d", len(errs))
	}
	if len(order) != 2 || order[0] != "p1" || order[1] != "p2" {
		t.Fatalf("unexpected priority execution order: %v", order)
	}

	// Filter chain
	bus.AddFilter("webserver.site_config.filter", "waf", 10, func(_ context.Context, val any, _ map[string]any) (any, error) {
		return val.(string) + "\n\theader X-WAF TulparGuard", nil
	})
	out, _ := bus.ApplyFilters(ctx, "webserver.site_config.filter", "example.com {", nil)
	if out.(string) != "example.com {\n\theader X-WAF TulparGuard" {
		t.Fatalf("unexpected filter output: %q", out)
	}

	// Unregister removes plugin cleanly
	bus.UnregisterPlugin("waf")
	out2, _ := bus.ApplyFilters(ctx, "webserver.site_config.filter", "example.com {", nil)
	if out2.(string) != "example.com {" {
		t.Fatalf("expected filter removed after unregister, got %q", out2)
	}
}
