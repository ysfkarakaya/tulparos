package osadapter

import (
	"context"
	"testing"
)

func TestSandboxServiceLifecycle(t *testing.T) {
	ctx := context.Background()
	sb := NewSandbox()

	if sb.Mode() != "sandbox" {
		t.Fatalf("got mode %q, want sandbox", sb.Mode())
	}

	services, err := sb.ListServices(ctx)
	if err != nil || len(services) == 0 {
		t.Fatalf("ListServices failed: len=%d err=%v", len(services), err)
	}

	if err := sb.StopService(ctx, "TulparOS-Caddy"); err != nil {
		t.Fatalf("StopService failed: %v", err)
	}
	if err := sb.StartService(ctx, "TulparOS-Caddy"); err != nil {
		t.Fatalf("StartService failed: %v", err)
	}
	if err := sb.StopService(ctx, "TulparOS-Core"); err == nil {
		t.Fatalf("expected error stopping TulparOS-Core")
	}

	metrics, err := sb.CollectMetrics(ctx)
	if err != nil {
		t.Fatalf("CollectMetrics failed: %v", err)
	}
	if metrics.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", metrics.CPUCores)
	}
}
