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

	// 2. Stalwart bootstrap must generate TLS cert/key and embed [certificate.default]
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
	tomlBytes, err := os.ReadFile(res.ConfigPath)
	if err != nil {
		t.Fatalf("read stalwart.toml: %v", err)
	}
	if !strings.Contains(string(tomlBytes), "[certificate.default]") || !strings.Contains(string(tomlBytes), "stalwart.crt") {
		t.Fatalf("expected [certificate.default] in stalwart.toml:\n%s", string(tomlBytes))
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
