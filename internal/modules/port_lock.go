package modules

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"html"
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
	// portLockOpMu serializes ALL firewall lock/unlock/confirm/rollback transitions so concurrent
	// Telegram/UI/TTL calls can never race on UFW rule indices or lastApplied slices.
	portLockOpMu      sync.Mutex
	portLockMu        sync.Mutex
	portLockState     PortLockRuntimeState
	safeModeTimer     *time.Timer
	safeModeExpiresAt time.Time
	safeModeNonce     string
	lastAppliedPorts  []int
	lastAppliedBGIPs  []string
)

// ResetPortLockRuntime clears in-memory runtime timers/state (used in unit tests).
func ResetPortLockRuntime() {
	portLockOpMu.Lock()
	defer portLockOpMu.Unlock()
	portLockMu.Lock()
	defer portLockMu.Unlock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	safeModeNonce = ""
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

// ParseAuthorizedChatIDs parses comma/semicolon/whitespace separated POSITIVE numeric Telegram private user IDs.
// Negative group/channel IDs are intentionally rejected so group members cannot escalate to admin.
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
		id, err := strconv.ParseInt(tok, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		norm := strconv.FormatInt(id, 10)
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

// IsAuthorizedChatID returns true if chatID is a positive private user ID present in the allowlist.
func IsAuthorizedChatID(chatID, csv string) bool {
	id, err := strconv.ParseInt(strings.TrimSpace(chatID), 10, 64)
	if err != nil || id <= 0 {
		return false
	}
	norm := strconv.FormatInt(id, 10)
	for _, allowed := range ParseAuthorizedChatIDs(csv) {
		if allowed == norm {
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
// On Linux UFW this performs ONE single prefix pass instead of O(ports * bgCount) subprocesses.
func ClearPortLockRulesViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int, bgCount int) error {
	if adapter == nil {
		return nil
	}
	if adapter.Mode() == "linux" {
		return adapter.RemoveFirewallRule(ctx, "TulparOS-PortLock-")
	}
	// Windows netsh and SandboxAdapter require exact rule names.
	if bgCount < 8 {
		bgCount = 8
	}
	for _, p := range ports {
		_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-Deny-%d", p))
		_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-DenyV6-%d", p))
		_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-Open-%d", p))
		for i := 0; i < bgCount; i++ {
			_ = adapter.RemoveFirewallRule(ctx, fmt.Sprintf("TulparOS-PortLock-BG-%d-%d", p, i))
		}
	}
	return nil
}

// UnlockPortsViaAdapter removes all port-lock deny rules and explicitly opens each port in the OS firewall.
// Used by both Telegram unlock, Safe-Mode rollback, and `tulpar unlock` emergency CLI recovery.
func UnlockPortsViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int) error {
	if adapter == nil {
		return nil
	}
	if err := ClearPortLockRulesViaAdapter(ctx, adapter, ports, 16); err != nil {
		return err
	}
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

// LockPortsViaAdapter closes all given ports externally while keeping Break-Glass IPs allowed.
// On Linux UFW: prepends DENY then prepends Break-Glass ALLOW above it (both IPv4 & IPv6).
// On Windows Defender Firewall: computes IPv4 complement ranges for the Block rule because explicit Block beats Allow.
func LockPortsViaAdapter(ctx context.Context, adapter osadapter.OSAdapter, ports []int, breakGlassIPs []string) error {
	if adapter == nil {
		return nil
	}
	if err := adapter.EnsureFirewallEnabled(ctx); err != nil {
		return err
	}
	if err := ClearPortLockRulesViaAdapter(ctx, adapter, ports, len(breakGlassIPs)+8); err != nil {
		return err
	}

	isWindows := adapter.Mode() == "windows"
	winComplement := ""
	if isWindows && len(breakGlassIPs) > 0 {
		winComplement = osadapter.ComputeIPv4ComplementRanges(breakGlassIPs)
	}

	for _, p := range ports {
		if isWindows && winComplement != "" {
			// Windows Firewall: block only the complement of Break-Glass IPv4 ranges, plus IPv6 ::/0 if no IPv6 BG IP,
			// so Break-Glass Allow rules are NEVER overridden by a global Block rule.
			if err := adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
				Name:     fmt.Sprintf("TulparOS-PortLock-Deny-%d", p),
				Port:     p,
				Protocol: "tcp",
				Action:   "deny",
				SourceIP: winComplement,
				Enabled:  true,
			}); err != nil {
				return err
			}
			hasIPv6BG := false
			for _, ip := range breakGlassIPs {
				if strings.Contains(ip, ":") {
					hasIPv6BG = true
					break
				}
			}
			if !hasIPv6BG {
				if err := adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
					Name:     fmt.Sprintf("TulparOS-PortLock-DenyV6-%d", p),
					Port:     p,
					Protocol: "tcp",
					Action:   "deny",
					SourceIP: "::/0",
					Enabled:  true,
				}); err != nil {
					return err
				}
			}
		} else {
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
	portLockOpMu.Lock()
	defer portLockOpMu.Unlock()
	return h.lockManagedPortsLocked(ctx)
}

func (h *HostingService) lockManagedPortsLocked(ctx context.Context) error {
	cfg, err := h.GetAccessShieldConfig(ctx)
	if err != nil || cfg == nil {
		return err
	}
	// Re-check PortLockEnabled under portLockOpMu so a timed-out tunnel open can NEVER re-lock
	// ports after Safe-Mode already rolled back or admin disabled Port-Lock!
	if !cfg.PortLockEnabled {
		return nil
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
	prevBGCount := len(lastAppliedBGIPs)
	portLockMu.Unlock()

	// If any port was REMOVED from the lock list (e.g. [22, 8443] -> [8443]), explicitly re-open
	// the removed port so it is never stranded closed when its original allow rule was cleared.
	curSet := map[int]bool{}
	for _, p := range ports {
		curSet[p] = true
	}
	var removedPorts []int
	for _, p := range prevPorts {
		if !curSet[p] {
			removedPorts = append(removedPorts, p)
		}
	}

	if len(prevPorts) > 0 && h.adapter != nil && h.adapter.Mode() != "linux" {
		_ = ClearPortLockRulesViaAdapter(ctx, h.adapter, prevPorts, prevBGCount+4)
	}

	if err := LockPortsViaAdapter(ctx, h.adapter, ports, bgIPs); err != nil {
		portLockMu.Lock()
		portLockState.LastError = err.Error()
		portLockMu.Unlock()
		return err
	}
	for _, rp := range removedPorts {
		_ = h.adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
			Name:      fmt.Sprintf("TulparOS-PortLock-Open-%d", rp),
			Port:      rp,
			Protocol:  "tcp",
			Action:    "allow",
			InsertTop: true,
			Enabled:   true,
		})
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
	portLockOpMu.Lock()
	defer portLockOpMu.Unlock()
	return h.unlockManagedPortsLocked(ctx, unlockedBy)
}

func (h *HostingService) unlockManagedPortsLocked(ctx context.Context, unlockedBy string) error {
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

	var unlockErr error
	for attempt := 0; attempt < 3; attempt++ {
		unlockErr = UnlockPortsViaAdapter(ctx, h.adapter, ports)
		if unlockErr == nil {
			break
		}
		select {
		case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
		case <-ctx.Done():
			break
		}
	}
	if unlockErr != nil {
		portLockMu.Lock()
		portLockState.LastError = unlockErr.Error()
		portLockMu.Unlock()
		return unlockErr
	}
	portLockMu.Lock()
	portLockState.PortsLocked = false
	portLockState.UnlockedBy = unlockedBy
	portLockState.UnlockedAt = time.Now().UTC().Format(time.RFC3339)
	portLockState.LastError = ""
	portLockMu.Unlock()
	return nil
}

// StartPortLockSafeMode arms the 5-minute dead-man's switch timer BEFORE applying any firewall DENY rules,
// uses an independent context immune to browser disconnects, and immediately rolls back on any partial failure.
func (h *HostingService) StartPortLockSafeMode(_ context.Context) error {
	portLockOpMu.Lock()
	opCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	cfg, _ := h.GetAccessShieldConfig(opCtx)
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
	nonce := randHex(10)
	exp := time.Now().UTC().Add(dur)

	// 1. Arm rollback timer FIRST before mutating any firewall rules so a partial lock can never strand SSH!
	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
	}
	safeModeNonce = nonce
	safeModeExpiresAt = exp
	safeModeTimer = time.AfterFunc(dur, func() {
		rCtx, rCancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer rCancel()
		_ = h.RollbackPortLock(rCtx, nonce, "5 dakika içinde Telegram onayı alınmadı (Safe Mode otomatik geri alma)")
	})
	portLockMu.Unlock()

	// 2. Apply firewall lock; on any failure immediately unlock & cancel Safe-Mode!
	if err := h.lockManagedPortsLocked(opCtx); err != nil {
		portLockOpMu.Unlock()
		_ = h.RollbackPortLock(context.Background(), nonce, "Firewall kilit uygulanamadı: "+err.Error())
		return err
	}
	portLockOpMu.Unlock()

	bgNote := "Yok"
	if strings.TrimSpace(bgCSV) != "" {
		bgNote = bgCSV
	}
	msg := fmt.Sprintf(
		"🛡️ <b>TulparOS Port Kilidi Aktifleştirildi (Safe Mode)</b>\n\n"+
			"🔒 <b>Kapatılan Portlar:</b> <code>%s</code>\n"+
			"🛟 <b>Her Zaman Açık Kurtarma IP'leri:</b> <code>%s</code>\n\n"+
			"⏳ <b>5 dakika içinde onaylamazsan portlar otomatik geri açılacak!</b>",
		html.EscapeString(portsCSV), html.EscapeString(bgNote),
	)
	kb := [][]map[string]string{
		{{"text": "✅ Port Kilidini Onayla (Kalıcı Yap)", "callback_data": "portlock:confirm:" + nonce}},
		{{"text": "↩️ İptal Et & Portları Geri Aç", "callback_data": "portlock:rollback:" + nonce}},
	}
	if err := h.SendTelegramMessage(opCtx, msg, kb); err != nil {
		_ = h.RollbackPortLock(context.Background(), nonce, "Telegram onay mesajı gönderilemedi: "+err.Error())
		return fmt.Errorf("Telegram onay mesajı gönderilemedi, port kilidi güvenlik amacıyla geri alındı: %w", err)
	}
	return nil
}

// ConfirmPortLockSafeMode verifies the activation nonce, atomically confirms Port-Lock in DB,
// and only then cancels the 5-minute rollback timer.
func (h *HostingService) ConfirmPortLockSafeMode(ctx context.Context, nonce, confirmedBy string) error {
	portLockOpMu.Lock()
	defer portLockOpMu.Unlock()

	portLockMu.Lock()
	curNonce := safeModeNonce
	pending := !safeModeExpiresAt.IsZero() && time.Now().UTC().Before(safeModeExpiresAt)
	portLockMu.Unlock()

	if !pending || curNonce == "" {
		return errors.New("onay bekleyen aktif bir Safe Mode oturumu bulunamadı")
	}
	if nonce != "" && nonce != curNonce {
		return errors.New("bu onay butonu eski bir oturuma ait ve geçersiz")
	}

	res, err := h.store.Writer.ExecContext(ctx, `
		UPDATE panel_access_shield SET port_lock_confirmed = 1,
		       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = 1 AND port_lock_enabled = 1 AND port_lock_confirmed = 0
	`)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return errors.New("port kilidi zaten onaylanmış veya geri alınmış")
	}

	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	safeModeNonce = ""
	portLockMu.Unlock()

	_, _ = h.reloadAccessShieldConfig(ctx)
	_ = confirmedBy
	return nil
}

// RollbackPortLock unlocks OS firewall ports FIRST (with retries), then disables Port-Lock in DB.
// If nonce != "", rejects stale buttons or calls when Port-Lock is not pending/active.
func (h *HostingService) RollbackPortLock(ctx context.Context, nonce, reason string) error {
	portLockOpMu.Lock()
	defer portLockOpMu.Unlock()

	cfg, _ := h.GetAccessShieldConfig(ctx)
	portLockMu.Lock()
	curNonce := safeModeNonce
	pending := !safeModeExpiresAt.IsZero() && time.Now().UTC().Before(safeModeExpiresAt)
	portLockMu.Unlock()

	if nonce != "" && nonce != curNonce {
		return errors.New("bu iptal butonu eski bir oturuma ait ve geçersiz")
	}
	if nonce == "" && !pending && (cfg == nil || !cfg.PortLockEnabled) {
		return errors.New("iptal edilecek aktif bir port kilidi yok")
	}

	portLockMu.Lock()
	if safeModeTimer != nil {
		safeModeTimer.Stop()
		safeModeTimer = nil
	}
	safeModeExpiresAt = time.Time{}
	safeModeNonce = ""
	portLockMu.Unlock()

	portsCSV := ""
	if cfg != nil {
		portsCSV = cfg.PortLockPortsCSV
	}

	// 1. Unlock firewall FIRST using an independent 45s context so DB errors can never leave SSH locked!
	fwCtx, fwCancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer fwCancel()
	unlockErr := h.unlockManagedPortsLocked(fwCtx, "rollback")

	// 2. Only persist disabled state in DB if firewall unlock actually succeeded (never claim disabled while DENY remains!)
	var dbErr error
	if unlockErr == nil {
		_, dbErr = h.store.Writer.ExecContext(fwCtx, `
			UPDATE panel_access_shield SET port_lock_enabled = 0, port_lock_confirmed = 0,
			       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			WHERE id = 1
		`)
		if dbErr == nil {
			_, _ = h.reloadAccessShieldConfig(fwCtx)
		}
	}

	if reason != "" {
		nCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if unlockErr != nil {
			_ = h.SendTelegramMessage(nCtx,
				fmt.Sprintf("⚠️ <b>Port Kilidi Geri Alma Hatası!</b>\nFirewall portları açılamadı: <code>%s</code>\nKonsoldan <code>tulpar unlock</code> çalıştırın.", html.EscapeString(unlockErr.Error())),
				nil,
			)
		} else {
			_ = h.SendTelegramMessage(nCtx,
				fmt.Sprintf("↩️ <b>Port Kilidi Geri Alındı</b>\n🔓 <b>Açılan Portlar:</b> <code>%s</code>\n📝 <b>Sebep:</b> %s",
					html.EscapeString(portsCSV), html.EscapeString(reason)),
				nil,
			)
		}
	}
	if unlockErr != nil {
		return unlockErr
	}
	return dbErr
}

// EnforcePortLockOnStartup ensures fail-closed behavior after a reboot when confirmed,
// and fail-safe rollback if the server restarted during an unconfirmed Safe-Mode window.
func (h *HostingService) EnforcePortLockOnStartup(ctx context.Context) {
	cfg, err := h.GetAccessShieldConfig(ctx)
	if err != nil || cfg == nil || !cfg.PortLockEnabled {
		return
	}
	if !cfg.PortLockConfirmed {
		_ = h.RollbackPortLock(ctx, "", "Sunucu onaylanmamış Safe Mode sırasında yeniden başladı")
		return
	}
	_ = h.LockManagedPorts(ctx)
}

// ValidatePortLockActivation checks prerequisites and rejects dangerous misconfigurations
// (missing Telegram, non-private Chat IDs, wildcard Break-Glass 0.0.0.0/0, or locking web ports 80/443).
func ValidatePortLockActivation(telegramEnabled bool, hasToken bool, chatIDCSV, portsCSV, breakGlassCSV string) error {
	if !telegramEnabled || !hasToken {
		return errors.New("Port Kilidi açılmadan önce Telegram Uzaktan Erişim Kalkanı aktif edilmeli ve Bot Token kaydedilmelidir")
	}
	if len(ParseAuthorizedChatIDs(chatIDCSV)) == 0 {
		return errors.New("Port Kilidi için en az bir geçerli pozitif özel Telegram kullanıcı Chat ID tanımlanmalıdır (grup ID kabul edilmez)")
	}
	ports, err := ParsePortListCSV(portsCSV)
	if err != nil {
		return err
	}
	if len(ports) == 0 {
		return errors.New("Kilitlenecek en az bir TCP port belirtilmelidir (örn. 8443,21,22,2022,25416)")
	}
	for _, p := range ports {
		if p == 80 || p == 443 {
			return fmt.Errorf("Web portları (%d) Port Kilidi listesine eklenemez; yalnızca yönetim portlarını (8443, 21, 22, 2022, 25416 vb.) kilitleyin", p)
		}
	}
	bgIPs, err := ParseIPListCSV(breakGlassCSV)
	if err != nil {
		return err
	}
	for _, ip := range bgIPs {
		if strings.Contains(ip, "/") {
			if _, ipNet, pErr := net.ParseCIDR(ip); pErr == nil {
				if ones, _ := ipNet.Mask.Size(); ones == 0 {
					return errors.New("Break-Glass IP listesinde /0 (tüm internet) aralığı kullanılamaz")
				}
			}
		}
	}
	return nil
}
