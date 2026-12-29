package installer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

func TestV040LiveBootstrapFixes(t *testing.T) {
	root := t.TempDir()

	// 1. PHP runtime target directory must match <root>/data/runtimes/php/8.3
	phpDir := ComponentTargetDir(root, "php")
	wantPHP := filepath.Join(root, "data", "runtimes", "php", "8.3")
	if phpDir != wantPHP {
		t.Fatalf("expected PHP dir %s, got %s", wantPHP, phpDir)
	}

	// 2. Stalwart v1.3.2+ bootstrap must generate TLS cert/key and JSON RocksDb store descriptor
	mgr := NewManager(osadapter.NewSandbox())
	res, err := mgr.BootstrapStackComponent(context.Background(), nil, root, "stalwart", false, false, false)
	if err != nil {
		t.Fatalf("stalwart bootstrap failed: %v", err)
	}
	certPath := filepath.Join(root, "data", "certs", "stalwart.crt")
	keyPath := filepath.Join(root, "data", "certs", "stalwart.key")
	if _, err := os.Stat(certPath); err != nil {
		t.Fatalf("expected stalwart.crt: %v", err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("expected stalwart.key: %v", err)
	}
	cfgBytes, err := os.ReadFile(res.ConfigPath)
	if err != nil {
		t.Fatalf("read stalwart.json: %v", err)
	}
	if !strings.HasSuffix(res.ConfigPath, "stalwart.json") || !strings.Contains(string(cfgBytes), `"RocksDb"`) {
		t.Fatalf("expected RocksDb JSON in stalwart.json (%s):\n%s", res.ConfigPath, string(cfgBytes))
	}

	// 2b. FindBinaryInTree must skip bash_completion/sftpgo and pick real binary
	sftpDir := filepath.Join(root, "services", "sftpgo")
	_ = os.MkdirAll(filepath.Join(sftpDir, "bash_completion"), 0o755)
	_ = os.WriteFile(filepath.Join(sftpDir, "bash_completion", "sftpgo"), []byte("# bash completion script\n"), 0o644)
	realBin := filepath.Join(sftpDir, "sftpgo")
	_ = os.WriteFile(realBin, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}, 0o755)
	gotBin := FindBinaryInTree(sftpDir, "sftpgo")
	if gotBin != realBin {
		t.Fatalf("expected FindBinaryInTree to pick %s, got %s", realBin, gotBin)
	}

	// 2c. SFTPGo bootstrap writes templates_path and static_files_path into sftpgo.json
	sftpRes, err := mgr.BootstrapStackComponent(context.Background(), nil, root, "sftpgo", false, false, false)
	if err != nil {
		t.Fatalf("sftpgo bootstrap failed: %v", err)
	}
	sftpCfgBytes, err := os.ReadFile(sftpRes.ConfigPath)
	if err != nil {
		t.Fatalf("read sftpgo.json: %v", err)
	}
	if !strings.Contains(string(sftpCfgBytes), "templates_path") || !strings.Contains(string(sftpCfgBytes), "static_files_path") {
		t.Fatalf("expected templates_path & static_files_path in sftpgo.json:\n%s", string(sftpCfgBytes))
	}

	// 3. Windows SCM ProxyServiceSpec round-trip preserves Env & WorkDir
	specPath := filepath.Join(root, "config", "services", "TulparOS-SFTPGo.json")
	in := osadapter.ProxyServiceSpec{
		Name:     "TulparOS-SFTPGo",
		ExecPath: filepath.Join(root, "services", "sftpgo", "sftpgo.exe"),
		Args:     []string{"serve", "--config-file", filepath.Join(root, "config", "sftpgo.json")},
		WorkDir:  filepath.Join(root, "data", "sftpgo"),
		Env:      map[string]string{"SFTPGO_DEFAULT_ADMIN_PASSWORD": "secret-password"},
		LogPath:  filepath.Join(root, "logs", "TulparOS-SFTPGo.log"),
	}
	if err := osadapter.SaveProxyServiceSpec(specPath, in); err != nil {
		t.Fatalf("save proxy spec: %v", err)
	}
	out, err := osadapter.LoadProxyServiceSpec(specPath)
	if err != nil {
		t.Fatalf("load proxy spec: %v", err)
	}
	if out.Env["SFTPGO_DEFAULT_ADMIN_PASSWORD"] != "secret-password" || out.WorkDir != in.WorkDir {
		t.Fatalf("unexpected proxy spec round-trip: %+v", out)
	}
}
