package webstack

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestV060TenantOSUsernameSanitization(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"alice", "tulpar_u_alice"},
		{"Alice.Smith-01", "tulpar_u_alice_smith_01"},
		{"  Bob@Corp! ", "tulpar_u_bob_corp"},
	}
	for _, tc := range cases {
		got := TenantOSUsername(tc.in)
		if got != tc.want {
			t.Fatalf("TenantOSUsername(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if !strings.HasPrefix(got, "tulpar_u_") {
			t.Fatalf("expected tulpar_u_ prefix for %q, got %q", tc.in, got)
		}
		if len(got) > 32 {
			t.Fatalf("expected <= 32 chars for Linux useradd, got %d (%q)", len(got), got)
		}
	}

	// Long usernames must truncate cleanly to <= 32 chars and stay collision-resistant
	long1 := TenantOSUsername("verylongcustomeraccountname_alpha_2026")
	long2 := TenantOSUsername("verylongcustomeraccountname_beta_2026")
	if len(long1) > 32 || len(long2) > 32 {
		t.Fatalf("long usernames exceeded 32 chars: %q (%d), %q (%d)", long1, len(long1), long2, len(long2))
	}
	if long1 == long2 {
		t.Fatalf("expected distinct hash suffixes for long usernames, both got %q", long1)
	}
	if !strings.HasPrefix(long1, "tulpar_u_") || !strings.HasPrefix(long2, "tulpar_u_") {
		t.Fatalf("missing tulpar_u_ prefix: %q %q", long1, long2)
	}
}

func TestV060FastCGIPortForTenantRangeAndIsolation(t *testing.T) {
	pAlice83 := FastCGIPortForTenant("user-alice", "8.3")
	pAlice84 := FastCGIPortForTenant("user-alice", "8.4")
	pBob83 := FastCGIPortForTenant("user-bob", "8.3")

	for name, port := range map[string]int{"alice-8.3": pAlice83, "alice-8.4": pAlice84, "bob-8.3": pBob83} {
		if port < 24000 || port > 31998 {
			t.Fatalf("%s port %d outside isolated range [24000, 31998]", name, port)
		}
		if port%2 != 0 {
			t.Fatalf("%s port %d must be even (2-port slot)", name, port)
		}
		if port == FastCGIPortForChannel("8.3") || port == FastCGIPortForChannel("8.4") {
			t.Fatalf("%s port %d collided with shared channel port", name, port)
		}
	}
	if pAlice83 != FastCGIPortForTenant("user-alice", "8.3") {
		t.Fatalf("FastCGIPortForTenant must be deterministic")
	}
	if pAlice83 == pBob83 {
		t.Fatalf("expected distinct ports for alice vs bob, both got %d", pAlice83)
	}
	if pAlice83 == pAlice84 {
		t.Fatalf("expected distinct ports for 8.3 vs 8.4, both got %d", pAlice83)
	}
}

func TestV060CaddyRenderWithIsolatedTenantPool(t *testing.T) {
	drv := NewCaddyDriver(nil)
	port := FastCGIPortForTenant("cust-1", "8.3")
	osUser := TenantOSUsername("alice")
	cfg, err := drv.RenderConfig(context.Background(), SiteConfig{
		Domain:         "alice.example.com",
		DocumentRoot:   "/opt/tulparos/data/sites/alice.example.com",
		RuntimeType:    "php",
		RuntimeVersion: "8.3",
		FastCGIPort:    port,
		TenantOSUser:   osUser,
	})
	if err != nil {
		t.Fatalf("RenderConfig failed: %v", err)
	}
	wantUpstream := fmt.Sprintf("php_fastcgi 127.0.0.1:%d 127.0.0.1:%d", port, port+1)
	if !strings.Contains(cfg, wantUpstream) {
		t.Fatalf("expected isolated upstream %q in Caddyfile, got:\n%s", wantUpstream, cfg)
	}
	if !strings.Contains(cfg, "Isolated Tenant Pool (tulpar_u_alice)") {
		t.Fatalf("expected tenant isolation marker in Caddyfile, got:\n%s", cfg)
	}
}
