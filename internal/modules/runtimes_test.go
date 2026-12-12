package modules

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)

func TestRuntimeManagerLifecycle(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	svc := NewHostingService(store, vault, tmp)
	rtDir := filepath.Join(tmp, "runtimes")

	svc.SeedDefaultRuntimes(ctx, rtDir)
	list, err := svc.ListRuntimes(ctx)
	if err != nil {
		t.Fatalf("list runtimes: %v", err)
	}
	if len(list) < 7 {
		t.Fatalf("expected >=7 seeded runtimes, got %d", len(list))
	}

	// Cannot set an uninstalled runtime as default
	if _, err := svc.SetDefaultRuntime(ctx, "php-8.4"); err == nil {
		t.Fatalf("expected error setting available runtime as default")
	}

	// Install php-8.4 (marks 'installed' ONLY if a real executable php binary is verified, else honestly 'simulated')
	rt, err := svc.InstallOrUpdateRuntime(ctx, "php-8.4", rtDir)
	if err != nil {
		t.Fatalf("install php-8.4: %v", err)
	}
	if (rt.Status != "installed" && rt.Status != "simulated") || rt.InstalledVersion != "8.4.5" {
		t.Fatalf("unexpected runtime install state: %+v", rt)
	}

	// Set php-8.4 as default
	rt, err = svc.SetDefaultRuntime(ctx, "php-8.4")
	if err != nil || !rt.IsDefault {
		t.Fatalf("set default php-8.4 failed: %v, %+v", err, rt)
	}

	// Refuses uninstalling default runtime
	if err := svc.UninstallRuntime(ctx, "php-8.4"); err == nil {
		t.Fatalf("expected error uninstalling default runtime")
	}

	// Update php.ini settings and auto-update flag
	rt, err = svc.UpdateRuntimeSettings(ctx, "php-8.4", false, "512M", "128M", 120)
	if err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if rt.AutoUpdate || rt.MemoryLimit != "512M" || rt.UploadMaxFilesize != "128M" || rt.MaxExecutionTime != 120 {
		t.Fatalf("settings mismatch: %+v", rt)
	}

	// CheckRuntimeUpdates should auto-update php-8.3 (which had update_available & auto_update=true) and discover php-8.5
	autoUpdated, updatedList, err := svc.CheckRuntimeUpdates(ctx, rtDir)
	if err != nil {
		t.Fatalf("check updates: %v", err)
	}
	if len(autoUpdated) == 0 {
		t.Fatalf("expected php-8.3 to auto-update")
	}
	found85 := false
	for _, r := range updatedList {
		if r.ID == "php-8.5" {
			found85 = true
		}
		if r.ID == "php-8.3" && r.Status != "installed" && r.Status != "simulated" {
			t.Fatalf("expected php-8.3 to be installed or simulated after auto-update, got %s", r.Status)
		}
	}
	if !found85 {
		t.Fatalf("expected php-8.5 to be discovered by CheckRuntimeUpdates")
	}

	// Uninstall non-default php-8.2 succeeds
	if err := svc.UninstallRuntime(ctx, "php-8.2"); err != nil {
		t.Fatalf("uninstall php-8.2: %v", err)
	}
}
