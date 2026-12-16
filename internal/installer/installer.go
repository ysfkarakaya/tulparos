package installer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/version"
)

// InstallOptions configures a TulparOS installation.
type InstallOptions struct {
	RootDir          string
	PanelPort        int
	SourceBinary     string
	RegisterService  bool
	AddFirewall      bool
	Profile          string // core (default) | minimal | web | full
	OnStackComponent func(name, destDir string)
	OSUsers          []string
	ScheduledTasks   []string
}

// UninstallOptions configures a Zero-Trace TulparOS removal.
type UninstallOptions struct {
	RootDir   string
	KeepData  bool
	BackupDir string
}

// UninstallReport summarizes every cleaned resource for Zero-Trace verification.
type UninstallReport struct {
	RootDir           string   `json:"root_dir"`
	ServicesRemoved   []string `json:"services_removed"`
	FirewallRemoved   []string `json:"firewall_removed"`
	UsersRemoved      []string `json:"users_removed"`
	BackupSavedTo     string   `json:"backup_saved_to,omitempty"`
	RootDirRemoved    bool     `json:"root_dir_removed"`
	DeferredSelfClean bool     `json:"deferred_self_clean"`
}

// UpdateOptions configures an atomic binary update with automatic DB backup and rollback (plan.md §11.1).
type UpdateOptions struct {
	RootDir         string
	CandidateBinary string
	ExpectedSHA256  string
	HealthCheckURL  string
	HealthProbeFn   func(ctx context.Context) error
}

// Manager orchestrates Zero-Trace install, uninstall, status, and atomic updates.
type Manager struct {
	adapter osadapter.OSAdapter
}

// NewManager creates an installer Manager bound to an OSAdapter.
func NewManager(adapter osadapter.OSAdapter) *Manager {
	return &Manager{adapter: adapter}
}

// BinaryName returns the platform-appropriate executable name.
func BinaryName() string {
	if runtime.GOOS == "windows" {
		return "tulpar.exe"
	}
	return "tulpar"
}

// Install creates the isolated TulparOS directory layout, copies the binary, registers OS artifacts,
// and commits install-manifest.json.
func (m *Manager) Install(ctx context.Context, opts InstallOptions) (*Manifest, error) {
	if opts.RootDir == "" {
		opts.RootDir = m.adapter.DefaultRootDir()
	}
	if opts.PanelPort <= 0 {
		opts.PanelPort = 8443
	}
	if opts.SourceBinary == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("locate current executable: %w", err)
		}
		opts.SourceBinary = exe
	}

	absRoot, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root dir: %w", err)
	}

	// 1. Create encapsulated TulparOS directory structure (plan.md §5.1).
	dirs := []string{
		"bin", "config", "data", filepath.Join("data", "certs"), filepath.Join("data", "backups"),
		"services", "runtimes", "plugins", "sites", "logs",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(absRoot, d), 0o750); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", d, err)
		}
	}

	// 2. Copy binary into <root>/bin/tulpar(.exe).
	targetBin := filepath.Join(absRoot, "bin", BinaryName())
	if sameFile(opts.SourceBinary, targetBin) == false {
		if err := copyFile(opts.SourceBinary, targetBin, 0o755); err != nil {
			return nil, fmt.Errorf("install binary: %w", err)
		}
	}

	// 3. Preserve pre-existing tulpar.yaml if present; otherwise write default config.
	cfgPath := filepath.Join(absRoot, "config", "tulpar.yaml")
	if _, statErr := os.Stat(cfgPath); os.IsNotExist(statErr) {
		cfgYAML := fmt.Sprintf("host: 0.0.0.0\nport: %d\ndata_dir: %s\nzero_telemetry: true\n",
			opts.PanelPort, filepath.ToSlash(filepath.Join(absRoot, "data")))
		if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o640); err != nil {
			return nil, fmt.Errorf("write tulpar.yaml: %w", err)
		}
	}

	// Incremental manifest persistence: save immediately so any subsequent failure can be cleanly rolled back.
	manifest := NewManifest(absRoot, version.Version, opts.PanelPort)
	manifest.RecordPathEntry(filepath.Join(absRoot, "bin"))
	for _, u := range opts.OSUsers {
		if err := m.adapter.EnsureUser(ctx, u); err != nil {
			return nil, fmt.Errorf("ensure OS user %s: %w", u, err)
		}
		manifest.RecordOSUser(u)
	}
	for _, tName := range opts.ScheduledTasks {
		manifest.RecordTask(tName)
	}
	if err := manifest.Save(); err != nil {
		return nil, fmt.Errorf("save initial install-manifest.json: %w", err)
	}

	// 4. Register firewall rules (recorded & saved incrementally in manifest for Zero-Trace rollback).
	if opts.AddFirewall {
		ruleName := fmt.Sprintf("TulparOS-Panel-%d", opts.PanelPort)
		if err := m.adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
			Name:     ruleName,
			Port:     opts.PanelPort,
			Protocol: "tcp",
			Action:   "allow",
			Enabled:  true,
		}); err != nil {
			return nil, fmt.Errorf("add firewall rule: %w", err)
		}
		manifest.RecordFirewallRule(ruleName)
		_ = manifest.Save()
	}

	// 5. Optional hosting stack profile provisioning (--profile minimal|web|full)
	// Provision & bootstrap stack BEFORE starting TulparOS-Core so Watchdog sees all stack services
	// in install-manifest.json and tulpar.db already holds MariaDB/Stalwart/SFTPGo vault credentials & PHP!
	if profile := strings.ToLower(strings.TrimSpace(opts.Profile)); profile != "" && profile != "core" {
		comps, pErr := ProfileComponents(profile)
		if pErr != nil {
			return nil, pErr
		}
		manifest.StackProfile = profile
		for _, comp := range comps {
			if _, _, cErr := InstallStackComponent(ctx, absRoot, comp, nil); cErr != nil {
				return nil, fmt.Errorf("install stack component %s: %w", comp, cErr)
			}
			manifest.RecordStackComponent(comp)
			if _, bErr := m.BootstrapStackComponent(ctx, manifest, absRoot, comp, opts.RegisterService, opts.AddFirewall, m.adapter.Mode() != "sandbox"); bErr != nil {
				return nil, fmt.Errorf("bootstrap stack component %s: %w", comp, bErr)
			}
			if opts.OnStackComponent != nil {
				opts.OnStackComponent(comp, ComponentTargetDir(absRoot, comp))
			}
			_ = manifest.Save()
		}
	}

	// 6. Register & start TulparOS-Core OS service last so it boots with the complete stack & manifest ready.
	if opts.RegisterService {
		svcName := "TulparOS-Core"
		spec := osadapter.ServiceSpec{
			Name:        svcName,
			DisplayName: "TulparOS Control Panel Core",
			Description: "TulparOS lightweight cross-platform hosting control plane",
			ExecPath:    targetBin,
			Args: []string{
				"serve",
				"--host", "0.0.0.0",
				"--port", fmt.Sprintf("%d", opts.PanelPort),
				"--data-dir", filepath.Join(absRoot, "data"),
			},
			WorkDir:  absRoot,
			Category: "core",
			Port:     opts.PanelPort,
		}
		if err := m.adapter.InstallService(ctx, spec); err != nil {
			// Roll back firewall if service install failed.
			for _, fw := range manifest.FirewallRules {
				_ = m.adapter.RemoveFirewallRule(ctx, fw)
			}
			return nil, fmt.Errorf("register core service: %w", err)
		}
		manifest.RecordService(svcName)
		_ = manifest.Save()
	}

	if err := manifest.Save(); err != nil {
		return nil, fmt.Errorf("save install-manifest.json: %w", err)
	}

	return manifest, nil
}

// Uninstall reverses every change tracked in install-manifest.json (plan.md §6.3).
func (m *Manager) Uninstall(ctx context.Context, opts UninstallOptions) (*UninstallReport, error) {
	if opts.RootDir == "" {
		opts.RootDir = m.adapter.DefaultRootDir()
	}
	absRoot, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root dir: %w", err)
	}

	manifest, err := LoadManifest(absRoot)
	if err != nil {
		return nil, fmt.Errorf("cannot uninstall without manifest at %s: %w", ManifestPath(absRoot), err)
	}

	report := &UninstallReport{RootDir: absRoot}

	// 1. Optional --keep-data backup of sites/, data/backups/, WAL-safe tulpar.db, master.key, and tulpar.yaml.
	if opts.KeepData {
		backupDir := opts.BackupDir
		if backupDir == "" {
			backupDir = absRoot + "-Backup-" + time.Now().Format("20060102-150405")
		}
		if err := copyDirIfExists(filepath.Join(absRoot, "sites"), filepath.Join(backupDir, "sites")); err != nil {
			return nil, fmt.Errorf("preserve sites: %w", err)
		}
		if err := copyDirIfExists(filepath.Join(absRoot, "data", "sites"), filepath.Join(backupDir, "sites")); err != nil {
			return nil, fmt.Errorf("preserve data/sites: %w", err)
		}
		if err := copyDirIfExists(filepath.Join(absRoot, "data", "backups"), filepath.Join(backupDir, "backups")); err != nil {
			return nil, fmt.Errorf("preserve backups: %w", err)
		}
		dbSrc := filepath.Join(absRoot, "data", "tulpar.db")
		if _, statErr := os.Stat(dbSrc); statErr == nil {
			if err := snapshotSQLiteWAL(ctx, dbSrc, filepath.Join(backupDir, "data", "tulpar.db")); err != nil {
				return nil, fmt.Errorf("preserve tulpar.db: %w", err)
			}
		}
		keySrc := filepath.Join(absRoot, "data", "master.key")
		if _, statErr := os.Stat(keySrc); statErr == nil {
			_ = copyFile(keySrc, filepath.Join(backupDir, "data", "master.key"), 0o600)
		}
		cfgSrc := filepath.Join(absRoot, "config", "tulpar.yaml")
		if _, statErr := os.Stat(cfgSrc); statErr == nil {
			_ = copyFile(cfgSrc, filepath.Join(backupDir, "config", "tulpar.yaml"), 0o640)
		}
		report.BackupSavedTo = backupDir
	}

	// 2. Stop & delete services in reverse order.
	for i := len(manifest.Services) - 1; i >= 0; i-- {
		svcName := manifest.Services[i]
		if err := m.adapter.UninstallService(ctx, svcName); err != nil {
			return nil, fmt.Errorf("uninstall service %s: %w", svcName, err)
		}
		report.ServicesRemoved = append(report.ServicesRemoved, svcName)
	}

	// 3. Remove firewall rules in reverse order.
	for i := len(manifest.FirewallRules) - 1; i >= 0; i-- {
		fwName := manifest.FirewallRules[i]
		if err := m.adapter.RemoveFirewallRule(ctx, fwName); err != nil {
			return nil, fmt.Errorf("remove firewall rule %s: %w", fwName, err)
		}
		report.FirewallRemoved = append(report.FirewallRemoved, fwName)
	}

	// 4. Remove managed OS users in reverse order.
	for i := len(manifest.OSUsers) - 1; i >= 0; i-- {
		user := manifest.OSUsers[i]
		if err := m.adapter.RemoveUser(ctx, user); err != nil {
			return nil, fmt.Errorf("remove OS user %s: %w", user, err)
		}
		report.UsersRemoved = append(report.UsersRemoved, user)
	}

	// 5. Remove <TULPAR_ROOT>. Retry briefly to allow Windows handles (WAL/exe) to close cleanly after service stop.
	var removeErr error
	for attempt := 0; attempt < 8; attempt++ {
		removeErr = os.RemoveAll(absRoot)
		if removeErr == nil {
			report.RootDirRemoved = true
			return report, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	if runtime.GOOS == "windows" {
		if schedErr := scheduleWindowsSelfCleanup(absRoot); schedErr == nil {
			report.DeferredSelfClean = true
			return report, nil
		}
	}
	return nil, fmt.Errorf("remove root directory %s: %w", absRoot, removeErr)
}

// Update performs an atomic, SHA-256 verified, Rename-Swap binary update with DB backup and automatic rollback.
func (m *Manager) Update(ctx context.Context, opts UpdateOptions) error {
	if opts.RootDir == "" {
		opts.RootDir = m.adapter.DefaultRootDir()
	}
	if opts.CandidateBinary == "" {
		return errors.New("candidate binary path is required")
	}
	if err := VerifySHA256(opts.CandidateBinary, opts.ExpectedSHA256); err != nil {
		return err
	}

	absRoot, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return err
	}

	// 1. WAL-safe snapshot of tulpar.db before upgrading (plan.md §11.1).
	dbFile := filepath.Join(absRoot, "data", "tulpar.db")
	dbBackup := fmt.Sprintf("%s.pre-update-%d.bak", dbFile, time.Now().Unix())
	if _, err := os.Stat(dbFile); err == nil {
		if err := snapshotSQLiteWAL(ctx, dbFile, dbBackup); err != nil {
			return fmt.Errorf("backup tulpar.db: %w", err)
		}
	}

	// 2. Rename-Swap binary (works even on Windows while executable is locked — plan.md §11.5 #2).
	currentBin := filepath.Join(absRoot, "bin", BinaryName())
	oldBin := currentBin + ".old"
	_ = os.Remove(oldBin)

	hadPrevious := false
	if _, err := os.Stat(currentBin); err == nil {
		if err := os.Rename(currentBin, oldBin); err != nil {
			return fmt.Errorf("rename current binary to .old: %w", err)
		}
		hadPrevious = true
	}

	if err := copyFile(opts.CandidateBinary, currentBin, 0o755); err != nil {
		if hadPrevious {
			_ = os.Rename(oldBin, currentBin)
		}
		return fmt.Errorf("place new binary: %w", err)
	}

	// 3. Health probe (default HTTP check if HealthCheckURL provided).
	probe := opts.HealthProbeFn
	if probe == nil && opts.HealthCheckURL != "" {
		probe = func(pctx context.Context) error {
			req, err := http.NewRequestWithContext(pctx, http.MethodGet, opts.HealthCheckURL, nil)
			if err != nil {
				return err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("health probe status %d", resp.StatusCode)
			}
			return nil
		}
	}

	if probe != nil {
		probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := probe(probeCtx); err != nil {
			// Automatic rollback!
			_ = os.Remove(currentBin)
			if hadPrevious {
				_ = os.Rename(oldBin, currentBin)
			}
			if _, statErr := os.Stat(dbBackup); statErr == nil {
				_ = copyFile(dbBackup, dbFile, 0o640)
			}
			return fmt.Errorf("health check failed after update (rolled back automatically): %w", err)
		}
	}

	_ = os.Remove(oldBin)
	return nil
}

// SetupTokenPath returns the path to the one-time first-boot admin setup token file.
func SetupTokenPath(dataDir string) string {
	return filepath.Join(dataDir, "setup.token")
}

// EnsureSetupToken creates a cryptographically random 32-char hex one-time setup token
// at <dataDir>/setup.token (mode 0600) if it does not already exist, preventing first-boot
// race-condition hijacking of newly installed TulparOS servers.
func EnsureSetupToken(dataDir string) (string, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return "", fmt.Errorf("create data dir for setup token: %w", err)
	}
	p := SetupTokenPath(dataDir)
	if raw, err := os.ReadFile(p); err == nil {
		if existing := strings.TrimSpace(string(raw)); existing != "" {
			return existing, nil
		}
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate setup token: %w", err)
	}
	tok := hex.EncodeToString(buf)
	if err := os.WriteFile(p, []byte(tok+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write setup token: %w", err)
	}
	_ = os.Chmod(p, 0o600)
	return tok, nil
}

func sameFile(a, b string) bool {
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ai, bi)
}

// snapshotSQLiteWAL performs a consistent WAL-safe SQLite snapshot via VACUUM INTO.
// For real SQLite databases, refuses to silently fall back to raw copyFile on error (prevents WAL corruption).
func snapshotSQLiteWAL(ctx context.Context, srcDB, dstDB string) error {
	if err := os.MkdirAll(filepath.Dir(dstDB), 0o750); err != nil {
		return err
	}
	_ = os.Remove(dstDB)
	hdr := make([]byte, 16)
	if f, err := os.Open(srcDB); err == nil {
		_, _ = io.ReadFull(f, hdr)
		_ = f.Close()
	}
	// Non-SQLite placeholder files (e.g. unit test fixtures) use plain copyFile.
	if !strings.HasPrefix(string(hdr), "SQLite format 3") {
		return copyFile(srcDB, dstDB, 0o640)
	}
	dsn := "file:" + filepath.ToSlash(srcDB) + "?_pragma=busy_timeout(5000)&mode=ro"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open SQLite for WAL-safe snapshot: %w", err)
	}
	escaped := strings.ReplaceAll(filepath.ToSlash(dstDB), "'", "''")
	_, vErr := conn.ExecContext(ctx, "VACUUM INTO '"+escaped+"'")
	_ = conn.Close()
	if vErr != nil {
		_ = os.Remove(dstDB)
		return fmt.Errorf("WAL-safe VACUUM INTO failed (refusing unsafe raw copy): %w", vErr)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyDirIfExists(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.Walk(src, func(p string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(target, fi.Mode())
		}
		return copyFile(p, target, fi.Mode())
	})
}
