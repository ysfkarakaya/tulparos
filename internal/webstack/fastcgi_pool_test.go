package webstack

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFastCGIPoolAndCaddyValidateWrite(t *testing.T) {
	pool := NewFastCGIPool(FastCGIPoolConfig{
		Channel:    "8.3",
		BinaryPath: filepath.Join(t.TempDir(), "missing-php-cgi.exe"),
		BasePort:   9110,
		Workers:    3,
	})
	ups := pool.Upstreams()
	if len(ups) != 3 || ups[0] != "127.0.0.1:9110" || ups[2] != "127.0.0.1:9112" {
		t.Fatalf("unexpected upstreams: %v", ups)
	}
	if err := pool.Start(context.Background()); err == nil {
		t.Fatalf("expected error for missing binary")
	}

	sitesDir := filepath.Join(t.TempDir(), "caddy")
	validated, err := WriteValidateAndReload(context.Background(), sitesDir, "", "demo.test", "demo.test {\n\tfile_server\n}\n")
	if err != nil || validated {
		t.Fatalf("expected clean write without caddy binary: validated=%v err=%v", validated, err)
	}
	raw, err := os.ReadFile(filepath.Join(sitesDir, "demo.test.caddy"))
	if err != nil || len(raw) == 0 {
		t.Fatalf("expected written caddyfile: %v", err)
	}
}
