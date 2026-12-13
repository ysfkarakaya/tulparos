package plugin

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

func TestSandboxJSInfiniteLoopInterruptedByTimeout(t *testing.T) {
	m := &Manifest{
		ID:      "loop-test",
		Name:    "Loop Test",
		Version: "1.0.0",
		Runtime: "sandbox-js",
		Entry:   "main.js",
	}
	bus := hooks.NewBus()
	start := time.Now()
	_, err := LoadSandboxJS(m, "while (true) {}", nil, nil, bus, slog.Default())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("expected infinite loop JS plugin to fail with timeout error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "timeout") {
		t.Fatalf("expected timeout error, got: %v", err)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}
