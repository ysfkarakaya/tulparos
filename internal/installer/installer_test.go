package installer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

func TestZeroTraceInstallAndUninstall(t *testing.T) {
	ctx := context.Background()
	sb := osadapter.NewSandbox()
	mgr := NewManager(sb)

	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "fake-tulpar.bin")
	if err := os.WriteFile(fakeBin, []byte("tulpar-v1-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	rootDir := filepath.Join(tmp, "TulparRoot")
	manifest, err := mgr.Install(ctx, InstallOptions{
		RootDir:         rootDir,
		PanelPort:       8443,
		SourceBinary:    fakeBin,
		RegisterService: true,
		AddFirewall:     true,
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	if len(manifest.Services) != 1 || manifest.Services[0] != "TulparOS-Core" {
		t.Fatalf("unexpected manifest services: %+v", manifest.Services)
	}
	if len(manifest.FirewallRules) != 1 {
		t.Fatalf("expected 1 firewall rule in manifest, got %+v", manifest.FirewallRules)
	}

	// Put customer data in sites/ to verify --keep-data preservation.
	siteFile := filepath.Join(rootDir, "sites", "demo", "index.html")
	if err := os.MkdirAll(filepath.Dir(siteFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(siteFile, []byte("<h1>hello</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(tmp, "preserved-backup")
	report, err := mgr.Uninstall(ctx, UninstallOptions{
		RootDir:   rootDir,
		KeepData:  true,
		BackupDir: backupDir,
	})
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}

	if !report.RootDirRemoved {
		t.Fatalf("expected RootDirRemoved=true")
	}
	if _, err := os.Stat(rootDir); !os.IsNotExist(err) {
		t.Fatalf("Zero-Trace violation: rootDir still exists at %s", rootDir)
	}
	// Verify kept data exists in backupDir.
	if _, err := os.Stat(filepath.Join(backupDir, "sites", "demo", "index.html")); err != nil {
		t.Fatalf("expected kept site file in backupDir: %v", err)
	}
}

func TestCatalogAndAtomicUpdateRollback(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	if _, ok := cat.Services["caddy"]; !ok {
		t.Fatalf("expected caddy in pinned catalog.lock.json")
	}

	ctx := context.Background()
	sb := osadapter.NewSandbox()
	mgr := NewManager(sb)

	tmp := t.TempDir()
	v1Bin := filepath.Join(tmp, "tulpar-v1")
	v2Bin := filepath.Join(tmp, "tulpar-v2")
	_ = os.WriteFile(v1Bin, []byte("binary-v1"), 0o755)
	_ = os.WriteFile(v2Bin, []byte("binary-v2-bad"), 0o755)

	rootDir := filepath.Join(tmp, "root")
	if _, err := mgr.Install(ctx, InstallOptions{
		RootDir:      rootDir,
		SourceBinary: v1Bin,
	}); err != nil {
		t.Fatal(err)
	}

	// Reject mismatched SHA-256
	if err := mgr.Update(ctx, UpdateOptions{
		RootDir:         rootDir,
		CandidateBinary: v2Bin,
		ExpectedSHA256:  "0000000000000000000000000000000000000000000000000000000000000000",
	}); err == nil {
		t.Fatalf("expected SHA-256 mismatch error")
	}

	// Valid SHA-256 + failing health probe must automatically roll back to v1!
	v2Hash, err := ComputeSHA256(v2Bin)
	if err != nil {
		t.Fatal(err)
	}
	err = mgr.Update(ctx, UpdateOptions{
		RootDir:         rootDir,
		CandidateBinary: v2Bin,
		ExpectedSHA256:  v2Hash,
		HealthProbeFn: func(_ context.Context) error {
			return errors.New("simulated crash on boot")
		},
	})
	if err == nil {
		t.Fatalf("expected rollback error when health probe fails")
	}

	gotBytes, err := os.ReadFile(filepath.Join(rootDir, "bin", BinaryName()))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBytes) != "binary-v1" {
		t.Fatalf("rollback failed: got %q, want binary-v1", string(gotBytes))
	}
}

func TestKeepDataIndependentAndComplete(t *testing.T) {
	root := t.TempDir()
	mgr := NewManager(osadapter.NewSandbox())
	opts := InstallOptions{RootDir: root, RegisterService: true}
	if _, err := mgr.Install(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Install(t.Context(), opts); err == nil {
		t.Fatal("replaced manifest")
	}
	for _, name := range []string{"mariadb", "stalwart"} {
		dir := filepath.Join(root, "data", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	u := UninstallOptions{RootDir: root, KeepData: true, BackupDir: filepath.Join(root, "saved")}
	if _, err := mgr.Uninstall(t.Context(), u); err == nil {
		t.Fatal("accepted internal destination")
	}
	u.BackupDir = filepath.Join(t.TempDir(), "outside")
	if _, err := mgr.Uninstall(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mariadb", "stalwart"} {
		data, err := os.ReadFile(filepath.Join(u.BackupDir, "data", name, "fixture"))
		if err != nil || string(data) != name {
			t.Fatal(name, err)
		}
	}
}

func TestCandidateProbe(t *testing.T) {
	binary := os.Getenv("TULPAR_TEST_CANDIDATE")
	if binary == "" {
		t.Skip("requires freshly built CI binary")
	}
	if err := probeCandidate(t.Context(), binary, ""); err != nil {
		t.Fatal(err)
	}
	if err := probeCandidate(t.Context(), binary, "0.0.0-invalid"); err == nil {
		t.Fatal("wrong version accepted")
	}
}

func TestBootstrapReusesCredentials(t *testing.T) {
	mgr := NewManager(osadapter.NewSandbox())
	root := t.TempDir()
	for _, comp := range []string{"stalwart", "sftpgo"} {
		r, err := mgr.BootstrapStackComponent(t.Context(), nil, root, comp, false, false, false)
		if err != nil {
			t.Fatal(err)
		}
		key := map[string]string{"stalwart": "mail.admin.stalwart", "sftpgo": "sftp.admin.sftpgo"}[comp]
		before, err := componentPassword(t.Context(), root, key, r.ConfigPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = mgr.BootstrapStackComponent(t.Context(), nil, root, comp, false, false, false); err != nil {
			t.Fatal(err)
		}
		after, err := componentPassword(t.Context(), root, key, r.ConfigPath)
		if err != nil || before != after {
			t.Fatal("credential changed", err)
		}
	}
}

func TestInstallExposePanelAndCustomPortsZeroTrace(t *testing.T) {
	ctx := context.Background()
	sb := osadapter.NewSandbox()
	mgr := NewManager(sb)

	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "tulpar.bin")
	if err := os.WriteFile(fakeBin, []byte("tulpar-bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(tmp, "ExposedRoot")
	mf, err := mgr.Install(ctx, InstallOptions{
		RootDir:         root,
		PanelPort:       9443,
		ExposePanel:     true,
		EnableTLS:       true,
		OpenPorts:       []int{80, 443, 9443, 22}, // 9443 duplicate skipped
		SourceBinary:    fakeBin,
		RegisterService: true,
		AddFirewall:     true,
		Profile:         "core",
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	rawCfg, err := os.ReadFile(filepath.Join(root, "config", "tulpar.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCfg), "host: 0.0.0.0") || !strings.Contains(string(rawCfg), "port: 9443") || !strings.Contains(string(rawCfg), "tls: true") {
		t.Fatalf("expected 0.0.0.0:9443 tls:true in tulpar.yaml, got:\n%s", rawCfg)
	}
	for _, rule := range []string{"TulparOS-Panel-9443", "TulparOS-Custom-80", "TulparOS-Custom-443", "TulparOS-Custom-22"} {
		if !slices.Contains(mf.FirewallRules, rule) {
			t.Fatalf("expected %q in manifest firewall rules, got %v", rule, mf.FirewallRules)
		}
	}

	// Uninstall must cleanly remove all custom firewall rules as well as panel rule
	rep, err := mgr.Uninstall(ctx, UninstallOptions{RootDir: root})
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	for _, rule := range []string{"TulparOS-Panel-9443", "TulparOS-Custom-80", "TulparOS-Custom-443", "TulparOS-Custom-22"} {
		if !slices.Contains(rep.FirewallRemoved, rule) {
			t.Fatalf("expected %q removed in Zero-Trace uninstall, got %v", rule, rep.FirewallRemoved)
		}
	}
}
