package plugin

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

func TestPluginMarketplaceInstallActivateFilterAndUninstall(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	bus := hooks.NewBus()
	mgr := NewManager(store, bus, filepath.Join(tmp, "plugins"), false, nil)

	rec, err := mgr.InstallFromMarketplace(ctx, "tulpar-waf-headers", nil)
	if err != nil || rec.ID != "tulpar-waf-headers" {
		t.Fatalf("InstallFromMarketplace failed: %v", err)
	}

	if err := mgr.Activate(ctx, "tulpar-waf-headers"); err != nil {
		t.Fatalf("Activate failed: %v", err)
	}

	// Verify sandbox-js filter actually modifies Caddyfile config!
	baseCfg := "example.com {\n\troot * /sites/example.com/public_html\n}"
	filtered, errs := bus.ApplyFilters(ctx, "webserver.site_config.filter", baseCfg, map[string]any{"domain": "example.com"})
	if len(errs) > 0 {
		t.Fatalf("filter errors: %v", errs)
	}
	if !strings.Contains(filtered.(string), "Strict-Transport-Security") {
		t.Fatalf("expected WAF HSTS header injected by JS plugin, got:\n%s", filtered)
	}

	// Verify UI Slots dynamically exposed
	slots := mgr.ActiveUISlots(ctx)
	if len(slots) != 2 {
		t.Fatalf("expected 2 UI slots from active WAF plugin, got %d", len(slots))
	}

	// Uninstall cleans hooks & slots with zero trace
	if err := mgr.Uninstall(ctx, "tulpar-waf-headers"); err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	after, _ := bus.ApplyFilters(ctx, "webserver.site_config.filter", baseCfg, nil)
	if after.(string) != baseCfg {
		t.Fatalf("expected baseCfg untouched after uninstall, got:\n%s", after)
	}
}
