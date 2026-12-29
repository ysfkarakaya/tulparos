package modules

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

// PortLockSafeModeDuration controls how long an operator has to confirm a new Port-Lock
// activation via Telegram before TulparOS automatically rolls back and re-opens the ports.
var PortLockSafeModeDuration = 5 * time.Minute

// PortLockRuntimeState exposes live firewall lock state and Safe-Mode confirmation status.
type PortLockRuntimeState struct {
	Enabled           bool     `json:"enabled"`
	Confirmed         bool     `json:"confirmed"`
	SafeModePending   bool     `json:"safe_mode_pending"`
	SafeModeExpiresAt string   `json:"safe_mode_expires_at,omitempty"`
	PortsLocked       bool     `json:"ports_locked"`
	UnlockedBy        string   `json:"unlocked_by,omitempty"`
	UnlockedAt        string   `json:"unlocked_at,omitempty"`
	Ports             []int    `json:"ports"`
	BreakGlassIPs     []string `json:"break_glass_ips"`
	LastError         string   `json:"last_error,omitempty"`
}

var (
	portLockMu         sync.Mutex
	portLockState      PortLockRuntimeState
	safeModeTimer      *time.Timer
	safeModeExpiresAt  time.Time
	lastAppliedPorts   []int
	lastAppliedBGIPs   []string
)

// ResetPortLockRuntime clears in-memory runtime timers/state (used in unit tests).
func ResetPortLockRuntime() {
	portLockMu.Lock()
	defer portLockMu.Unlock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	portLockState = PortLockRuntimeState{}
	lastAppliedPorts = nil
	lastAppliedBGIPs = nil
}

// ParsePortListCSV parses a comma/space separated list of TCP ports (1..65535), deduplicated and sorted.
func ParsePortListCSV(csv string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	for _, tok := range strings.FieldsFunc(csv, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		p, err := strconv.Atoi(tok)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid TCP port in port lock list: %q", tok)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Ints(out)
	return out, nil
}

// FormatPortListCSV formats ports as a clean comma-separated string.
func FormatPortListCSV(ports []int) string {
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		parts = append(parts, strconv.Itoa(p))
	}
	return strings.Join(parts, ",")
}

// ParseAuthorizedChatIDs parses comma/semicolon/whitespace separated numeric Telegram Chat IDs.
func ParseAuthorizedChatIDs(csv string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range strings.FieldsFunc(csv, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if _, err := strconv.ParseInt(tok, 10, 64); err != nil {
			continue
		}
		if !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	return out
}

// IsAuthorizedChatID returns true if chatID is present in the comma-separated allowlist.
func IsAuthorizedChatID(chatID, csv string) bool {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return false
	}
	for _, id := range ParseAuthorizedChatIDs(csv) {
		if id == chatID {
			return true
		}
	}
	return false
}

// ParseIPListCSV validates and normalizes a comma-separated IP/CIDR list.
func ParseIPListCSV(csv string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(csv, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err != nil {
				return nil, fmt.Errorf("invalid CIDR: %q", p)
			}
		} else if net.ParseIP(p) == nil {
			return nil, fmt.Errorf("invalid IP address: %q", p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

// DetectDefaultLockPorts builds the smart default management port list (panel port, FTP 21, SSH 22 + detected sshd port, SFTPGo 2022).
func DetectDefaultLockPorts(panelPort int) string {
	seen := map[int]bool{
		21:   true,
		22:   true,
		2022: true,
	}
	if panelPort >= 1 && panelPort <= 65535 {
		seen[panelPort] = true
	} else {
		seen[8443] = true
	}
	for _, sshPort := range detectLocalSSHPorts() {
		seen[sshPort] = true
	}
	var ports []int
	for p := range seen {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	return FormatPortListCSV(ports)
}

func detectLocalSSHPorts() []int {
	if runtime.GOOS != "linux" {
		return nil
	}
	files := []string{"/etc/ssh/sshd_config"}
	if extra, err := filepath.Glob("/etc/ssh/sshd_config.d/*.conf"); err == nil {
		files = append(files, extra...)
	}
	seen := map[int]bool{}
	var out []int
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.EqualFold(fields[0], "Port") {
				if p, err := strconv.Atoi(fields[1]); err == nil && p >= 1 && p <= 65535 && !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
		_ = f.Close()
	}
	return out
}

// GetPortLockState returns a snapshot of the live port-lock & Safe-Mode state.
func (h *HostingService) GetPortLockState(ctx context.Context) PortLockRuntimeState {
	cfg, _ := h.GetAccessShieldConfig(ctx)
	portLockMu.Lock()
	st := portLockState
	if !safeModeExpiresAt.IsZero() && time.Now().UTC().Before(safeModeExpiresAt) {
		st.SafeModePending = true
		st.SafeModeExpiresAt = safeModeExpiresAt.Format(time.RFC3339)
	} else {
		st.SafeModePending = false
		st.SafeModeExpiresAt = ""
	}
	portLockMu.Unlock()

	if cfg != nil {
		st.Enabled = cfg.PortLockEnabled
		st.Confirmed = cfg.PortLockConfirmed
		if ports, err := ParsePortListCSV(cfg.PortLockPortsCSV); err == nil {
			st.Ports = ports
		}
		if ips, err := ParseIPListCSV(cfg.BreakGlassIPsCSV); err == nil {
			st.BreakGlassIPs = ips
		}
	}
	if st.Ports == nil {
		st.Ports = []int{}
	}
	if st.BreakGlassIPs == nil {
		st.BreakGlassIPs = []string{}
	}
	return st
}

// ClearPortLockRulesViaAdapter removes all TulparOS-PortLock-* rules from the OS firewall.
func ClearPortLockRulesViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int, bgCount int) {
	if adapter == nil {
		return
	}
	// On Linux UFW, removing by prefix deletes every rule whose comment contains "TulparOS-PortLock-".
	_ = adapter.RemoveFirewallRule(ctx, "TulparOS-PortLock-")
	// For Windows netsh & SandboxAdapter (exact-name deletion), remove each rule explicitly.
	if bgCount < 16 {
		bgCount = 16
	}
	for _, p := range ports {
		_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-Deny-%d", p))
		_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-Open-%d", p))
		for i := 0; i < bgCount; i++ {
			_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-BG-%d-%d", p, i))
		}
	}
}

// UnlockPortsViaAdapter removes all port-lock deny rules and explicitly opens each port in the OS firewall.
// Used by both Telegram unlock and `tulpar unlock` emergency CLI recovery.
func UnlockPortsViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int) error {
	if adapter == nil {
		return nil
	}
	ClearPortLockRulesViaAdapter(ctx, adapter, ports, 32)
	var firstErr error
	for _, p := range ports {
		err := adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
			Name:      fmt.Sprintf("TulparOS-PortLock-Open-%d", p),
			Port:      p,
			Protocol:  "tcp",
			Action:    "allow",
			InsertTop: true,
			Enabled:   true,
		})
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// LockPortsViaAdapter closes all given ports externally while keeping Break-Glass IPs allowed above the deny rules.
func LockPortsViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int, breakGlassIPs []string) error {
	if adapter == nil {
		return nil
	}
	if err := adapter.EnsureFirewallEnabled(ctx); err != nil {
		return err
	}
	ClearPortLockRulesViaAdapter(ctx, adapter, ports, len(breakGlassIPs)+8)

	for _, p := range ports {
		// Insert DENY first at position 1, then insert Break-Glass ALLOW rules at position 1
		// so Break-Glass IPs always evaluate BEFORE the DENY rule in UFW.
		if err := adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
			Name:      fmt.Sprintf("TulparOS-PortLock-Deny-%d", p),
			Port:      p,
			Protocol:  "tcp",
			Action:    "deny",
			InsertTop: true,
			Enabled:   true,
		}); err != nil {
			return err
		}
		for i, ip := range breakGlassIPs {
			if err := adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
				Name:      fmt.Sprintf("TulparOS-PortLock-BG-%d-%d", p, i),
				Port:      p,
				Protocol:  "tcp",
				Action:    "allow",
				SourceIP:  ip,
				InsertTop: true,
				Enabled:   true,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// LockManagedPorts locks the configured management ports externally (preserving Break-Glass IPs).
func (h *HostingService) LockManagedPorts(ctx context.Context) error {
	cfg, err := h.GetAccessShieldConfig(ctx)
	if err != nil || cfg == nil {
		return err
	}
	ports, err := ParsePortListCSV(cfg.PortLockPortsCSV)
	if err != nil {
		return err
	}
	bgIPs, err := ParseIPListCSV(cfg.BreakGlassIPsCSV)
	if err != nil {
		return err
	}
	portLockMu.Lock()
	prevPorts := append([]int(nil), lastAppliedPorts...)
	portLockMu.Unlock()
	if len(prevPorts) > 0 {
		ClearPortLockRulesViaAdapter(ctx, h.adapter, prevPorts, len(lastAppliedBGIPs)+8)
	}

	if err := LockPortsViaAdapter(ctx, h.adapter, ports, bgIPs); err != nil {
		portLockMu.Lock()
		portLockState.LastError = err.Error()
		portLockMu.Unlock()
		return err
	}
	portLockMu.Lock()
	portLockState.PortsLocked = true
	portLockState.UnlockedBy = ""
	portLockState.UnlockedAt = ""
	portLockState.LastError = ""
	lastAppliedPorts = append([]int(nil), ports...)
	lastAppliedBGIPs = append([]string(nil), bgIPs...)
	portLockMu.Unlock()
	return nil
}

// UnlockManagedPorts temporarily opens the configured management ports in the OS firewall.
func (h *HostingService) UnlockManagedPorts(ctx context.Context, unlockedBy string) error {
	cfg, _ := h.GetAccessShieldConfig(ctx)
	var ports []int
	if cfg != nil {
		ports, _ = ParsePortListCSV(cfg.PortLockPortsCSV)
	}
	portLockMu.Lock()
	for _, p := range lastAppliedPorts {
		found := false
		for _, cur := range ports {
			if cur == p {
				found = true
				break
			}
		}
		if !found {
			ports = append(ports, p)
		}
	}
	portLockMu.Unlock()

	if err := UnlockPortsViaAdapter(ctx, h.adapter, ports); err != nil {
		portLockMu.Lock()
		portLockState.LastError = err.Error()
		portLockMu.Unlock()
		return err
	}
	portLockMu.Lock()
	portLockState.PortsLocked = false
	portLockState.UnlockedBy = unlockedBy
	portLockState.UnlockedAt = time.Now().UTC().Format(time.RFC3339)
	portLockState.LastError = ""
	portLockMu.Unlock()
	return nil
}

// StartPortLockSafeMode locks the ports and starts the 5-minute dead-man's switch confirmation timer.
// If no authorized Telegram operator confirms before timeout, RollbackPortLock automatically re-opens all ports.
func (h *HostingService) StartPortLockSafeMode(ctx context.Context) error {
	if err := h.LockManagedPorts(ctx); err != nil {
		return err
	}

	cfg, _ := h.GetAccessShieldConfig(ctx)
	portsCSV := ""
	bgCSV := ""
	if cfg != nil {
		portsCSV = cfg.PortLockPortsCSV
		bgCSV = cfg.BreakGlassIPsCSV
	}

	dur := PortLockSafeModeDuration
	if dur <= 0 {
		dur = 5 * time.Minute
	}
	exp := time.Now().UTC().Add(dur)

	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
	}
	safeModeExpiresAt = exp
	safeModeTimer = time.AfterFunc(dur, func() {
		rCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = h.RollbackPortLock(rCtx, "5 dakika içinde Telegram onayı alınmadı (Safe Mode otomatik geri alma)")
	})
	portLockMu.Unlock()

	bgNote := "Yok"
	if strings.TrimSpace(bgCSV) != "" {
		bgNote = bgCSV
	}
	msg := fmt.Sprintf(
		"🛡️ <b>TulparOS Port Kilidi Aktifleştirildi (Safe Mode)</b>\n\n"+
			"🔒 <b>Kapatılan Portlar:</b> <code>%s</code>\n"+
			"🛟 <b>Her Zaman Açık Kurtarma IP'leri:</b> <code>%s</code>\n\n"+
			"⏳ <b>5 dakika içinde onaylamazsan portlar otomatik geri açılacak!</b>",
		portsCSV, bgNote,
	)
	kb := [][]map[string]string{
		{{"text": "✅ Port Kilidini Onayla (Kalıcı Yap)", "callback_data": "portlock:confirm"}},
		{{"text": "↩️ İptal Et & Portları Geri Aç", "callback_data": "portlock:rollback"}},
	}
	if err := h.SendTelegramMessage(ctx, msg, kb); err != nil {
		// Could not even reach Telegram right now — roll back immediately instead of waiting 5 minutes!
		_ = h.RollbackPortLock(ctx, "Telegram onay mesajı gönderilemedi: "+err.Error())
		return fmt.Errorf("Telegram onay mesajı gönderilemedi, port kilidi güvenlik amacıyla geri alındı: %w", err)
	}
	return nil
}

// ConfirmPortLockSafeMode cancels the 5-minute rollback timer and marks Port-Lock as permanently confirmed.
func (h *HostingService) ConfirmPortLockSafeMode(ctx context.Context, confirmedBy string) error {
	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	portLockMu.Unlock()

	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET port_lock_confirmed = 1,
		       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`)
	if err != nil {
		return err
	}
	_, _ = h.reloadAccessShieldConfig(ctx)
	_ = confirmedBy
	return nil
}

// RollbackPortLock disables Port-Lock mode and immediately re-opens all locked ports in the OS firewall.
func (h *HostingService) RollbackPortLock(ctx context.Context, reason string) error {
	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	portLockMu.Unlock()

	cfg, _ := h.GetAccessShieldConfig(ctx)
	portsCSV := ""
	if cfg != nil {
		portsCSV = cfg.PortLockPortsCSV
	}

	_, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET port_lock_enabled = 0, port_lock_confirmed = 0,
		       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1
	`)
	if err != nil {
		return err
	}
	_, _ = h.reloadAccessShieldConfig(ctx)
	unlockErr := h.UnlockManagedPorts(ctx, "rollback")

	if reason != "" {
		nCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = h.SendTelegramMessage(nCtx,
			fmt.Sprintf("↩️ <b>Port Kilidi Geri Alındı</b>\n🔓 <b>Açılan Portlar:</b> <code>%s</code>\n📝 <b>Sebep:</b> %s", portsCSV, reason),
			nil,
		)
	}
	return unlockErr
}

// EnforcePortLockOnStartup ensures fail-closed behavior after a reboot when confirmed,
// and fail-safe rollback if the server restarted during an unconfirmed Safe-Mode window.
func (h *HostingService) EnforcePortLockOnStartup(ctx context.Context) {
	cfg, err := h.GetAccessShieldConfig(ctx)
	if err != nil || cfg == nil || !cfg.PortLockEnabled {
		return
	}
	if !cfg.PortLockConfirmed {
		_ = h.RollbackPortLock(ctx, "Sunucu onaylanmamış Safe Mode sırasında yeniden başladı")
		return
	}
	_ = h.LockManagedPorts(ctx)
}

// ValidatePortLockActivation checks prerequisites before enabling Port-Lock Mode.
func ValidatePortLockActivation(telegramEnabled bool, hasToken bool, chatIDCSV, portsCSV string) error {
	if !telegramEnabled || !hasToken {
		return errors.New("Port Kilidi açılmadan önce Telegram Uzaktan Erişim Kalkanı aktif edilmeli ve Bot Token kaydedilmelidir")
	}
	if len(ParseAuthorizedChatIDs(chatIDCSV)) == 0 {
		return errors.New("Port Kilidi için en az bir geçerli yetkili Telegram Chat ID tanımlanmalıdır")
	}
	ports, err := ParsePortListCSV(portsCSV)
	if err != nil {
		return err
	}
	if len(ports) == 0 {
		return errors.New("Kilitlenecek en az bir TCP port belirtilmelidir (örn. 8443,21,22,2022,25416)")
	}
	return nil
}
