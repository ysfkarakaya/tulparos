package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

func TestWatchdogRecoversStoppedService(t *testing.T) {
	ctx := context.Background()
	sb := osadapter.NewSandbox()

	if err := sb.StopService(ctx, "TulparOS-Caddy"); err != nil {
		t.Fatal(err)
	}

	wd := NewWatchdog(sb, time.Second, nil)
	wd.Watch("TulparOS-Caddy")

	if err := wd.CheckOnce(ctx); err != nil {
		t.Fatalf("CheckOnce failed: %v", err)
	}

	services, _ := sb.ListServices(ctx)
	for _, s := range services {
		if s.Name == "TulparOS-Caddy" && s.Status != "running" {
			t.Fatalf("expected TulparOS-Caddy to recover to running, got %s", s.Status)
		}
	}
}

func TestValidateAndApplyConfigProtectsLiveConfig(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "Caddyfile")
	if err := os.WriteFile(cfgPath, []byte("good-config"), 0o640); err != nil {
		t.Fatal(err)
	}

	// 1. Invalid config must be rejected before touching live file.
	err := ValidateAndApplyConfig(
		cfgPath,
		[]byte("broken-syntax"),
		func(_ string) error { return errors.New("syntax error on line 1") },
		nil,
	)
	if err == nil {
		t.Fatalf("expected validation error")
	}
	got, _ := os.ReadFile(cfgPath)
	if string(got) != "good-config" {
		t.Fatalf("live config corrupted after failed validation: %q", string(got))
	}

	// 2. Reload failure must roll back to previous good config.
	err = ValidateAndApplyConfig(
		cfgPath,
		[]byte("new-config-bad-reload"),
		func(_ string) error { return nil },
		func() error { return errors.New("port bind failed") },
	)
	if err == nil {
		t.Fatalf("expected reload rollback error")
	}
	got, _ = os.ReadFile(cfgPath)
	if string(got) != "good-config" {
		t.Fatalf("rollback failed: got %q, want good-config", string(got))
	}
}
