package installer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestBootstrapAllStackServicesAndZeroTraceUninstall(t *testing.T) {
	ctx := context.Background()
	adapter := osadapter.NewSandbox()
	mgr := NewManager(adapter)

	rootDir := filepath.Join(t.TempDir(), "tulpar-root")
	fakeBin := filepath.Join(t.TempDir(), BinaryName())
	_ = os.WriteFile(fakeBin, []byte("tulpar-bin"), 0o755)

	manifest, err := mgr.Install(ctx, InstallOptions{
		RootDir:         rootDir,
		PanelPort:       18443,
		SourceBinary:    fakeBin,
		RegisterService: true,
		AddFirewall:     true,
		Profile:         "core",
	})
	if err != nil {
		t.Fatalf("core install failed: %v", err)
	}

	// Place synthetic binaries for each stack service so BootstrapStackComponent registers real OS services + configs
	synth := map[string]string{
		"caddy":    "caddy",
		"mariadb":  "mariadbd",
		"stalwart": "stalwart",
		"sftpgo":   "sftpgo",
		"coredns":  "coredns",
	}
	for comp, binName := range synth {
		dir := ComponentTargetDir(rootDir, comp)
		_ = os.MkdirAll(filepath.Join(dir, "bin"), 0o750)
		if os.PathSeparator == '\\' {
			binName += ".exe"
		}
		_ = os.WriteFile(filepath.Join(dir, "bin", binName), []byte("synth"), 0o755)

		res, bErr := mgr.BootstrapStackComponent(ctx, manifest, rootDir, comp, true, true, false)
		if bErr != nil {
			t.Fatalf("BootstrapStackComponent(%s) failed: %v", comp, bErr)
		}
		if res.ServiceName == "" || res.ConfigPath == "" {
			t.Fatalf("expected service & config for %s, got: %+v", comp, res)
		}
		if _, err := os.Stat(res.ConfigPath); err != nil {
			t.Fatalf("config missing for %s at %s: %v", comp, res.ConfigPath, err)
		}
		manifest.RecordStackComponent(comp)
	}
	if err := manifest.Save(); err != nil {
		t.Fatalf("save manifest failed: %v", err)
	}

	// Verify encrypted db.admin.mariadb & mail.admin.stalwart were saved into tulpar.db and decrypt cleanly
	store, err := db.Open(filepath.Join(rootDir, "data", "tulpar.db"))
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	vault, err := secrets.OpenOrCreate(filepath.Join(rootDir, "data", "master.key"))
	if err != nil {
		t.Fatalf("open vault failed: %v", err)
	}
	for _, key := range []string{"db.admin.mariadb", "mail.admin.stalwart"} {
		var encVal string
		var encFlag int
		if err := store.Reader.QueryRow(`SELECT value, encrypted FROM settings WHERE key = ?`, key).Scan(&encVal, &encFlag); err != nil || encFlag != 1 {
			t.Fatalf("expected encrypted setting %s in tulpar.db: err=%v flag=%d", key, err, encFlag)
		}
		plain, err := vault.Decrypt(encVal)
		if err != nil || !strings.Contains(plain, `"password"`) {
			t.Fatalf("failed to decrypt %s: %v %s", key, err, plain)
		}
	}
	_ = store.Close()

	// Verify Zero-Trace Uninstall reverses ALL 6 services (Core + 5 stack) and ALL firewall rules!
	report, err := mgr.Uninstall(ctx, UninstallOptions{RootDir: rootDir})
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if len(report.ServicesRemoved) != 6 {
		t.Fatalf("expected 6 services removed in reverse order, got %d: %v", len(report.ServicesRemoved), report.ServicesRemoved)
	}
	if len(report.FirewallRemoved) < 9 {
		t.Fatalf("expected >= 9 firewall rules removed, got %d: %v", len(report.FirewallRemoved), report.FirewallRemoved)
	}
	if !report.RootDirRemoved {
		t.Fatal("expected RootDirRemoved=true")
	}
	if _, err := os.Stat(rootDir); !os.IsNotExist(err) {
		t.Fatalf("ZERO-TRACE VIOLATION: %s still exists after uninstall", rootDir)
	}
}
