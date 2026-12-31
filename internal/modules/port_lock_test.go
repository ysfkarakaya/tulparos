package modules

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestTelegramPortLockSafeModeMultiAdminAndIndefiniteTunnel(t *testing.T) {
	InvalidateAccessShieldCache()
	ResetPortLockRuntime()
	defer func() {
		InvalidateAccessShieldCache()
		ResetPortLockRuntime()
	}()

	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatal(err)
	}

	adapter := osadapter.NewSandbox()
	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))
	svc.SetAdapter(adapter)

	var mu sync.Mutex
	var sentTo []string
	var sentBodies []string
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		sentBodies = append(sentBodies, string(body))
		if strings.Contains(string(body), `"chat_id":"111111"`) {
			sentTo = append(sentTo, "111111")
		}
		if strings.Contains(string(body), `"chat_id":"222222"`) {
			sentTo = append(sentTo, "222222")
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgSrv.Close()

	origTG := TelegramAPIBaseURL
	TelegramAPIBaseURL = tgSrv.URL
	defer func() { TelegramAPIBaseURL = origTG }()

	origDur := PortLockSafeModeDuration
	PortLockSafeModeDuration = 120 * time.Millisecond
	defer func() { PortLockSafeModeDuration = origDur }()

	ctx := context.Background()

	// 1. Enabling Port-Lock without Telegram must fail safely
	_, err = svc.SaveAccessShieldConfig(ctx, AccessShieldUpdate{
		PortLockEnabled:  true,
		PortLockPortsCSV: "8443,21,22,25416",
	})
	if err == nil {
		t.Fatal("expected error when enabling port lock without Telegram configured")
	}

	// 1b. Group (negative) Chat IDs, wildcard break-glass 0.0.0.0/0, and web ports 80/443 must be rejected
	if len(ParseAuthorizedChatIDs("-1001234567, 111111")) != 1 {
		t.Fatal("expected negative group chat ID to be rejected")
	}
	if err := ValidatePortLockActivation(true, true, "111111", "80,8443", ""); err == nil {
		t.Fatal("expected locking web port 80 to be rejected")
	}
	if err := ValidatePortLockActivation(true, true, "111111", "8443", "0.0.0.0/0"); err == nil {
		t.Fatal("expected wildcard 0.0.0.0/0 break-glass IP to be rejected")
	}

	// 2. Enabling Port-Lock with 2 authorized Chat IDs + Break-Glass IP triggers Safe-Mode
	cfg, err := svc.SaveAccessShieldConfig(ctx, AccessShieldUpdate{
		TelegramEnabled:  true,
		TelegramBotToken: "99999:MOCKTOKEN",
		TelegramChatID:   "111111, 222222",
		EphemeralTTLMin:  0, // Indefinite (open until closed)
		PortLockEnabled:  true,
		PortLockPortsCSV: "8443, 21, 22, 25416",
		BreakGlassIPsCSV: "198.51.100.10",
	})
	if err != nil {
		t.Fatalf("save port lock failed: %v", err)
	}
	if !cfg.PortLockEnabled || cfg.PortLockConfirmed {
		t.Fatalf("expected port_lock_enabled=true and confirmed=false during Safe-Mode, got %+v", cfg)
	}

	// Verify firewall has DENY + Break-Glass ALLOW rules
	rules, _ := adapter.ListFirewallRules(ctx)
	hasDeny25416 := false
	hasBG25416 := false
	for _, r := range rules {
		if r.Name == "TulparOS-PortLock-Deny-25416" && r.Action == "deny" {
			hasDeny25416 = true
		}
		if r.Name == "TulparOS-PortLock-BG-25416-0" && r.Action == "allow" && r.SourceIP == "198.51.100.10" {
			hasBG25416 = true
		}
	}
	if !hasDeny25416 || !hasBG25416 {
		t.Fatalf("expected deny & break-glass rules for 25416, got %+v", rules)
	}

	// Verify broadcast went to BOTH authorized Telegram admins
	mu.Lock()
	bothNotified := len(sentTo) >= 2
	mu.Unlock()
	if !bothNotified {
		t.Fatalf("expected Safe-Mode prompt sent to both authorized admins, sentTo=%v", sentTo)
	}

	// 3. Wait for Safe-Mode timeout without confirmation -> must auto-rollback & re-open ports!
	time.Sleep(220 * time.Millisecond)
	afterTimeout, _ := svc.GetAccessShieldConfig(ctx)
	if afterTimeout.PortLockEnabled {
		t.Fatal("expected Safe-Mode timeout to automatically disable port_lock_enabled")
	}
	rulesAfterRollback, _ := adapter.ListFirewallRules(ctx)
	hasOpen25416 := false
	for _, r := range rulesAfterRollback {
		if r.Name == "TulparOS-PortLock-Deny-25416" {
			t.Fatal("expected deny rule removed after Safe-Mode rollback")
		}
		if r.Name == "TulparOS-PortLock-Open-25416" && r.Action == "allow" {
			hasOpen25416 = true
		}
	}
	if !hasOpen25416 {
		t.Fatalf("expected port 25416 explicitly opened after rollback, rules=%+v", rulesAfterRollback)
	}

	// 4. Re-enable with longer window, verify stale button nonce is rejected, then confirm with valid nonce via 2nd admin
	PortLockSafeModeDuration = 3 * time.Second
	_, err = svc.SaveAccessShieldConfig(ctx, AccessShieldUpdate{
		TelegramEnabled:  true,
		TelegramChatID:   "111111, 222222",
		EphemeralTTLMin:  0,
		PortLockEnabled:  true,
		PortLockPortsCSV: "8443, 21, 22, 25416",
		BreakGlassIPsCSV: "198.51.100.10",
	})
	if err != nil {
		t.Fatalf("re-enable port lock failed: %v", err)
	}

	// Stale/wrong nonce must NOT confirm
	svc.ProcessTelegramCommand(ctx, "99999:MOCKTOKEN", "222222", []string{"111111", "222222"}, "Admin2 (@admin2)", "https://127.0.0.1:8443", 0, "portlock:confirm:wrongnonce", "cb-bad")
	stillUnconfirmed, _ := svc.GetAccessShieldConfig(ctx)
	if stillUnconfirmed.PortLockConfirmed {
		t.Fatal("expected wrong nonce to be rejected")
	}

	// Confirm via /onayla (no stale nonce)
	svc.ProcessTelegramCommand(ctx, "99999:MOCKTOKEN", "222222", []string{"111111", "222222"}, "Admin2 (@admin2)", "https://127.0.0.1:8443", 0, "/onayla", "cb-1")
	confirmedCfg, _ := svc.GetAccessShieldConfig(ctx)
	if !confirmedCfg.PortLockEnabled || !confirmedCfg.PortLockConfirmed {
		t.Fatalf("expected confirmed port lock, got %+v", confirmedCfg)
	}

	// 5. Open access via Telegram (indefinite TTL = 0) -> opens ports + tunnel with no expiration
	svc.ProcessTelegramCommand(ctx, "99999:MOCKTOKEN", "222222", []string{"111111", "222222"}, "Admin2 (@admin2)", "https://127.0.0.1:8443", 0, "ephemeral:open:0", "cb-2")
	eph := GetEphemeralTunnelState()
	if !eph.Active || eph.TTLMinutes != 0 || eph.ExpiresAt != "" {
		t.Fatalf("expected active indefinite tunnel (TTL=0, ExpiresAt=''), got %+v", eph)
	}
	plState := svc.GetPortLockState(ctx)
	if plState.PortsLocked {
		t.Fatalf("expected ports unlocked while tunnel is open, got %+v", plState)
	}

	// 6. Close access via Telegram -> closes tunnel + re-locks all management ports (keeping break-glass IP)
	svc.ProcessTelegramCommand(ctx, "99999:MOCKTOKEN", "111111", []string{"111111", "222222"}, "Admin1 (@admin1)", "https://127.0.0.1:8443", 0, "ephemeral:close", "cb-3")
	if GetEphemeralTunnelState().Active {
		t.Fatal("expected ephemeral tunnel closed after Telegram close")
	}
	plAfterClose := svc.GetPortLockState(ctx)
	if !plAfterClose.PortsLocked {
		t.Fatalf("expected ports re-locked after Telegram close, got %+v", plAfterClose)
	}

	// 7. Round 2 security regressions:
	// 7a. Any /0 CIDR (even with non-zero host bits) must be rejected
	if err := ValidatePortLockActivation(true, true, "111111", "8443", "10.0.0.0/0"); err == nil {
		t.Fatal("expected /0 IPv4 CIDR to be rejected")
	}
	if err := ValidatePortLockActivation(true, true, "111111", "8443", "2001:db8::/0"); err == nil {
		t.Fatal("expected /0 IPv6 CIDR to be rejected")
	}

	// 7b. Stale rollback callback nonce must NOT disable an already-confirmed Port-Lock
	svc.ProcessTelegramCommand(ctx, "99999:MOCKTOKEN", "111111", []string{"111111", "222222"}, "Admin1 (@admin1)", "https://127.0.0.1:8443", 0, "portlock:rollback:stale-nonce-123", "cb-stale-rb")
	stillEnabled, _ := svc.GetAccessShieldConfig(ctx)
	if !stillEnabled.PortLockEnabled {
		t.Fatal("expected stale rollback callback nonce to be rejected after confirmation")
	}

	// 7c. Shrinking PortLockPortsCSV must re-open the removed port (25416)
	_, err = svc.SaveAccessShieldConfig(ctx, AccessShieldUpdate{
		TelegramEnabled:  true,
		TelegramChatID:   "111111, 222222",
		EphemeralTTLMin:  0,
		PortLockEnabled:  true,
		PortLockPortsCSV: "8443, 21, 22",
		BreakGlassIPsCSV: "198.51.100.10",
	})
	if err != nil {
		t.Fatalf("shrink port lock list failed: %v", err)
	}
	rulesAfterShrink, _ := adapter.ListFirewallRules(ctx)
	reopenedRemoved := false
	for _, r := range rulesAfterShrink {
		if r.Name == "TulparOS-PortLock-Deny-25416" {
			t.Fatal("expected removed port 25416 deny rule to be removed on list shrink")
		}
		if r.Name == "TulparOS-PortLock-Open-25416" && r.Action == "allow" {
			reopenedRemoved = true
		}
	}
	if !reopenedRemoved {
		t.Fatalf("expected removed port 25416 to be explicitly reopened on list shrink, rules=%+v", rulesAfterShrink)
	}

	// 7d. Background polling inbox captures pairing /start code from unauthorized 2nd/3rd admin
	code := CreateTelegramPairingCode()
	if !recordPairingFromPolling("/start "+code, "333333", "Admin3 (@admin3user)") {
		t.Fatalf("expected recordPairingFromPolling to match active pairing code %s", code)
	}
	paired, ok := takePairedFromInbox(code)
	if !ok || paired.ChatID != "333333" || paired.SenderName != "Admin3 (@admin3user)" {
		t.Fatalf("expected paired admin from polling inbox, got ok=%v paired=%+v", ok, paired)
	}
	if _, again := takePairedFromInbox(code); again {
		t.Fatal("expected paired inbox entry to be consumed once")
	}
}
