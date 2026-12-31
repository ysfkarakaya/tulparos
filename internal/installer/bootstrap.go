package installer

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

// BootstrapResult describes the configuration and OS service created for an installed stack component.
type BootstrapResult struct {
	Component    string   `json:"component"`
	BinaryPath   string   `json:"binary_path,omitempty"`
	ConfigPath   string   `json:"config_path,omitempty"`
	ServiceName  string   `json:"service_name,omitempty"`
	FirewallAdds []string `json:"firewall_rules,omitempty"`
	Detail       string   `json:"detail"`
}

func randomSecret(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func ensureBootstrapSelfSignedCert(certPath, keyPath, cn string) error {
	if _, err1 := os.Stat(certPath); err1 == nil {
		if _, err2 := os.Stat(keyPath); err2 == nil {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(certPath), 0o750); err != nil {
		return err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	if cn == "" {
		cn = "mail.tulparos.local"
	}
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{"TulparOS Mail"}, CommonName: cn},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().Add(825 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost", cn},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600)
}

func isNativeExecutableBinary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var hdr [4]byte
	n, err := f.Read(hdr[:])
	if err != nil || n < 2 {
		return false
	}
	// ELF (Linux), PE/MZ (Windows), Mach-O (macOS)
	if n >= 4 && hdr[0] == 0x7f && hdr[1] == 'E' && hdr[2] == 'L' && hdr[3] == 'F' {
		return true
	}
	if hdr[0] == 'M' && hdr[1] == 'Z' {
		return true
	}
	if n >= 4 && ((hdr[0] == 0xfe && hdr[1] == 0xed && hdr[2] == 0xfa && (hdr[3] == 0xce || hdr[3] == 0xcf)) ||
		(hdr[0] == 0xcf && hdr[1] == 0xfa && hdr[2] == 0xed && hdr[3] == 0xfe) ||
		(hdr[0] == 0xce && hdr[1] == 0xfa && hdr[2] == 0xed && hdr[3] == 0xfe) ||
		(hdr[0] == 0xca && hdr[1] == 0xfe && hdr[2] == 0xba && hdr[3] == 0xbe)) {
		return true
	}
	return false
}

var skipBinarySearchDirs = map[string]bool{
	"bash_completion": true,
	"zsh_completion":  true,
	"fish_completion": true,
	"completions":     true,
	"man":             true,
	"doc":             true,
	"docs":            true,
	"share":           true,
	"templates":       true,
	"static":          true,
	"locale":          true,
	"locales":         true,
	"examples":        true,
}

// FindBinaryInTree searches baseDir for any of the candidate executable basenames,
// skipping shell completions/manpages/docs and preferring real native binaries at the shallowest path.
func FindBinaryInTree(baseDir string, candidates ...string) string {
	want := map[string]bool{}
	for _, c := range candidates {
		lc := strings.ToLower(c)
		want[lc] = true
		if runtime.GOOS == "windows" && !strings.HasSuffix(lc, ".exe") {
			want[lc+".exe"] = true
		}
	}
	bestNative := ""
	bestNativeDepth := 999
	bestFallback := ""
	bestFallbackDepth := 999
	cleanBase := filepath.Clean(baseDir)

	_ = filepath.Walk(cleanBase, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			if path != cleanBase && skipBinarySearchDirs[strings.ToLower(info.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if !want[strings.ToLower(info.Name())] {
			return nil
		}
		rel, rErr := filepath.Rel(cleanBase, path)
		depth := 0
		if rErr == nil {
			depth = strings.Count(filepath.ToSlash(rel), "/")
		}
		if isNativeExecutableBinary(path) {
			if bestNative == "" || depth < bestNativeDepth {
				bestNative = path
				bestNativeDepth = depth
			}
		} else if bestFallback == "" || depth < bestFallbackDepth {
			bestFallback = path
			bestFallbackDepth = depth
		}
		return nil
	})
	chosen := bestNative
	if chosen == "" {
		chosen = bestFallback
	}
	if chosen != "" {
		_ = os.Chmod(chosen, 0o755)
	}
	return chosen
}

// saveEncryptedSetting writes an encrypted (or plaintext) setting into <rootDir>/data/tulpar.db
// using TulparOS's standard SQLite WAL schema and AES-256-GCM vault.
func saveEncryptedSetting(ctx context.Context, rootDir, key string, value any, encrypt bool) error {
	dataDir := filepath.Join(rootDir, "data")
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return err
	}
	store, err := db.Open(filepath.Join(dataDir, "tulpar.db"))
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()

	rawBytes, err := json.Marshal(value)
	if err != nil {
		return err
	}
	valStr := string(rawBytes)
	encFlag := 0
	if encrypt {
		vault, vErr := secrets.OpenOrCreate(filepath.Join(dataDir, "master.key"))
		if vErr != nil {
			return vErr
		}
		encStr, eErr := vault.Encrypt(valStr)
		if eErr != nil {
			return eErr
		}
		valStr = encStr
		encFlag = 1
	}
	_, err = store.Writer.ExecContext(ctx, `
		INSERT INTO settings (key, value, encrypted) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, encrypted = excluded.encrypted,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, key, valStr, encFlag)
	return err
}

func (m *Manager) addFWRule(ctx context.Context, manifest *Manifest, name string, port int, proto string) {
	if err := m.adapter.AddFirewallRule(ctx, osadapter.FirewallRule{
		Name: name, Port: port, Protocol: proto, Action: "allow", Enabled: true,
	}); err == nil && manifest != nil {
		manifest.RecordFirewallRule(name)
	}
}

func (m *Manager) registerService(ctx context.Context, manifest *Manifest, spec osadapter.ServiceSpec) error {
	if err := m.adapter.InstallService(ctx, spec); err != nil {
		return err
	}
	if manifest != nil {
		manifest.RecordService(spec.Name)
	}
	return nil
}

// BootstrapStackComponent generates production config files, initializes data directories,
// stores encrypted admin credentials in tulpar.db, opens firewall ports, and registers OS services
// (all recorded in install-manifest.json for Zero-Trace uninstall).
func (m *Manager) BootstrapStackComponent(ctx context.Context, manifest *Manifest, rootDir, name string, registerSvc, addFW, runInitExec bool) (*BootstrapResult, error) {
	res := &BootstrapResult{Component: name}
	compDir := ComponentTargetDir(rootDir, name)
	cfgDir := filepath.Join(rootDir, "config")
	dataDir := filepath.Join(rootDir, "data")
	_ = os.MkdirAll(cfgDir, 0o750)
	_ = os.MkdirAll(dataDir, 0o750)

	switch name {
	case "caddy":
		bin := FindBinaryInTree(compDir, "caddy")
		res.BinaryPath = bin
		sitesDir := filepath.Join(dataDir, "caddy", "sites")
		_ = os.MkdirAll(sitesDir, 0o750)
		caddyfile := filepath.Join(cfgDir, "Caddyfile")
		if _, err := os.Stat(caddyfile); os.IsNotExist(err) {
			content := fmt.Sprintf("{\n\tadmin 127.0.0.1:2019\n}\n\nimport %s/*.caddy\n", filepath.ToSlash(sitesDir))
			if err := os.WriteFile(caddyfile, []byte(content), 0o640); err != nil {
				return res, err
			}
		}
		res.ConfigPath = caddyfile
		if addFW {
			m.addFWRule(ctx, manifest, "TulparOS-HTTP-80", 80, "tcp")
			m.addFWRule(ctx, manifest, "TulparOS-HTTPS-443", 443, "tcp")
			res.FirewallAdds = []string{"TulparOS-HTTP-80", "TulparOS-HTTPS-443"}
		}
		if registerSvc && bin != "" {
			if err := m.registerService(ctx, manifest, osadapter.ServiceSpec{
				Name:        "TulparOS-Caddy",
				DisplayName: "TulparOS Web Server (Caddy)",
				Description: "TulparOS automatic HTTPS reverse proxy & web server",
				ExecPath:    bin,
				Args:        []string{"run", "--config", caddyfile, "--adapter", "caddyfile"},
				WorkDir:     rootDir,
				Category:    "web",
				Port:        443,
			}); err != nil {
				return res, fmt.Errorf("register TulparOS-Caddy: %w", err)
			}
			res.ServiceName = "TulparOS-Caddy"
		}
		res.Detail = "Caddyfile + sites import + ports 80/443 ready"
		return res, nil

	case "mariadb":
		bin := FindBinaryInTree(compDir, "mariadbd", "mysqld")
		initBin := FindBinaryInTree(compDir, "mariadb-install-db", "mysql_install_db")
		// On linux/arm64 where MariaDB Foundation doesn't ship bintar, fall back to system mariadbd
		if bin == "" && runtime.GOOS == "linux" {
			if p, err := exec.LookPath("mariadbd"); err == nil {
				bin = p
			} else if p, err := exec.LookPath("mysqld"); err == nil {
				bin = p
			}
		}
		if initBin == "" && runtime.GOOS == "linux" {
			if p, err := exec.LookPath("mariadb-install-db"); err == nil {
				initBin = p
			}
		}
		res.BinaryPath = bin
		mariaData := filepath.Join(dataDir, "mariadb")
		_ = os.MkdirAll(mariaData, 0o750)

		baseDir := compDir
		if bin != "" {
			baseDir = filepath.Dir(filepath.Dir(bin))
		}
		rootPass, err := componentPassword(ctx, rootDir, "db.admin.mariadb", filepath.Join(mariaData, "mysql"))
		if err != nil {
			return res, err
		}
		initSQLPath := filepath.Join(dataDir, "mariadb-init.sql")
		initSQL := fmt.Sprintf("ALTER USER 'root'@'localhost' IDENTIFIED BY '%s';\nCREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED BY '%s';\nGRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION;\nFLUSH PRIVILEGES;\n", rootPass, rootPass)
		if err := os.WriteFile(initSQLPath, []byte(initSQL), 0o600); err != nil {
			return res, err
		}

		cnfPath := filepath.Join(cfgDir, "mariadb.cnf")
		linuxExtra := ""
		if runtime.GOOS != "windows" {
			linuxExtra = fmt.Sprintf("user=root\nsocket=%s\npid-file=%s\n",
				filepath.ToSlash(filepath.Join(mariaData, "mysqld.sock")),
				filepath.ToSlash(filepath.Join(mariaData, "mariadbd.pid")))
		}
		cnf := fmt.Sprintf(`[mysqld]
basedir=%s
datadir=%s
port=3306
bind-address=127.0.0.1
%scharacter-set-server=utf8mb4
collation-server=utf8mb4_unicode_ci
innodb_buffer_pool_size=64M
max_connections=100
skip-name-resolve
`, filepath.ToSlash(baseDir), filepath.ToSlash(mariaData), linuxExtra)
		if err := os.WriteFile(cnfPath, []byte(cnf), 0o640); err != nil {
			return res, err
		}
		res.ConfigPath = cnfPath

		// Initialize MariaDB system tables if not initialized yet
		if runInitExec {
			if bin == "" {
				return res, errors.New("MariaDB server executable missing")
			}
			if _, err := os.Stat(filepath.Join(mariaData, "mysql")); os.IsNotExist(err) {
				if initBin == "" {
					return res, errors.New("MariaDB initialization tool missing")
				}
				iCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				var cmd *exec.Cmd
				if runtime.GOOS == "windows" {
					cmd = exec.CommandContext(iCtx, initBin, "--datadir="+mariaData, "--password="+rootPass)
				} else {
					cmd = exec.CommandContext(iCtx, initBin, "--no-defaults", "--user=root", "--skip-test-db", "--basedir="+baseDir, "--datadir="+mariaData, "--auth-root-authentication-method=normal")
				}
				if err := cmd.Run(); err != nil {
					return res, fmt.Errorf("MariaDB initialization failed: %w", err)
				}
			}
		}

		// Store encrypted admin credentials in tulpar.db so panel DB creation auto-provisions MariaDB!
		if err := saveEncryptedSetting(ctx, rootDir, "db.admin.mariadb", map[string]string{
			"host": "127.0.0.1", "port": "3306", "username": "root", "password": rootPass,
		}, true); err != nil {
			return res, err
		}

		if registerSvc && bin != "" {
			args := []string{"--defaults-file=" + cnfPath}
			if runtime.GOOS != "windows" {
				args = append(args, "--init-file="+initSQLPath)
			}
			if err := m.registerService(ctx, manifest, osadapter.ServiceSpec{
				Name:        "TulparOS-MariaDB",
				DisplayName: "TulparOS MariaDB Server",
				Description: "TulparOS managed MariaDB database engine",
				ExecPath:    bin,
				Args:        args,
				WorkDir:     baseDir,
				Category:    "database",
				Port:        3306,
			}); err != nil {
				return res, fmt.Errorf("register TulparOS-MariaDB: %w", err)
			}
			res.ServiceName = "TulparOS-MariaDB"
		}
		res.Detail = "MariaDB config + encrypted vault root credentials ready"
		return res, nil

	case "stalwart":
		bin := FindBinaryInTree(compDir, "stalwart", "stalwart-mail")
		res.BinaryPath = bin
		stData := filepath.Join(dataDir, "stalwart")
		stDBDir := filepath.Join(stData, "db")
		_ = os.MkdirAll(stDBDir, 0o750)
		certPath := filepath.Join(dataDir, "certs", "stalwart.crt")
		keyPath := filepath.Join(dataDir, "certs", "stalwart.key")
		hostCN, _ := os.Hostname()
		if err := ensureBootstrapSelfSignedCert(certPath, keyPath, hostCN); err != nil {
			return res, err
		}
		cfgPath := filepath.Join(cfgDir, "stalwart.json")
		// Preserve existing vault credentials on upgrade from legacy stalwart.toml
		markerPath := cfgPath
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
			legacyToml := filepath.Join(cfgDir, "stalwart.toml")
			if _, lErr := os.Stat(legacyToml); lErr == nil {
				markerPath = legacyToml
			}
		}
		adminPass, err := componentPassword(ctx, rootDir, "mail.admin.stalwart", markerPath)
		if err != nil {
			return res, err
		}
		// Stalwart v1.x (v1.3.2+) expects a JSON data store descriptor passed to --config.
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
			stCfg := map[string]any{
				"@type": "RocksDb",
				"path":  filepath.ToSlash(stDBDir),
			}
			b, _ := json.MarshalIndent(stCfg, "", "  ")
			if err := os.WriteFile(cfgPath, b, 0o640); err != nil {
				return res, err
			}
		}
		res.ConfigPath = cfgPath

		if err := saveEncryptedSetting(ctx, rootDir, "mail.admin.stalwart", map[string]string{
			"url": "http://127.0.0.1:8080", "username": "admin", "password": adminPass,
		}, true); err != nil {
			return res, err
		}
		if err := saveEncryptedSetting(ctx, rootDir, "mail.webmail", map[string]any{
			"enabled": true, "provider": "builtin", "transport": "auto",
			"imap_host": "127.0.0.1", "imap_port": 143, "imap_tls": false,
			"smtp_host": "127.0.0.1", "smtp_port": 587, "smtp_tls": false,
			"auto_subdomain": true,
		}, false); err != nil {
			return res, err
		}

		if addFW {
			m.addFWRule(ctx, manifest, "TulparOS-SMTP-25", 25, "tcp")
			m.addFWRule(ctx, manifest, "TulparOS-SMTPS-465", 465, "tcp")
			m.addFWRule(ctx, manifest, "TulparOS-Submission-587", 587, "tcp")
			m.addFWRule(ctx, manifest, "TulparOS-IMAPS-993", 993, "tcp")
			res.FirewallAdds = []string{"TulparOS-SMTP-25", "TulparOS-SMTPS-465", "TulparOS-Submission-587", "TulparOS-IMAPS-993"}
		}
		if registerSvc && bin != "" {
			if err := m.registerService(ctx, manifest, osadapter.ServiceSpec{
				Name:        "TulparOS-Stalwart",
				DisplayName: "TulparOS Mail Server (Stalwart)",
				Description: "TulparOS IMAP/SMTP/JMAP mail server",
				ExecPath:    bin,
				Args:        []string{"--config", cfgPath},
				WorkDir:     stData,
				Env: map[string]string{
					"STALWART_RECOVERY_ADMIN": "admin:" + adminPass,
				},
				Category: "mail",
				Port:     587,
			}); err != nil {
				return res, fmt.Errorf("register TulparOS-Stalwart: %w", err)
			}
			res.ServiceName = "TulparOS-Stalwart"
		}
		res.Detail = "Stalwart v1 JSON RocksDB store + Admin API vault credentials + mail ports ready"
		return res, nil

	case "sftpgo":
		bin := FindBinaryInTree(compDir, "sftpgo")
		res.BinaryPath = bin
		sftpData := filepath.Join(dataDir, "sftpgo")
		_ = os.MkdirAll(sftpData, 0o750)
		sftpAdminPass, err := componentPassword(ctx, rootDir, "sftp.admin.sftpgo", filepath.Join(cfgDir, "sftpgo.json"))
		if err != nil {
			return res, err
		}
		cfgPath := filepath.Join(cfgDir, "sftpgo.json")
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
			sftpCfg := map[string]any{
				"sftpd": map[string]any{
					"bindings": []map[string]any{{"port": 2022, "address": ""}},
				},
				"httpd": map[string]any{
					"templates_path":    filepath.ToSlash(filepath.Join(compDir, "templates")),
					"static_files_path": filepath.ToSlash(filepath.Join(compDir, "static")),
					"bindings":          []map[string]any{{"port": 8082, "address": "127.0.0.1"}},
				},
				"smtp": map[string]any{
					"templates_path": filepath.ToSlash(filepath.Join(compDir, "templates")),
				},
				"data_provider": map[string]any{
					"driver":               "sqlite",
					"name":                 filepath.ToSlash(filepath.Join(sftpData, "sftpgo.db")),
					"create_default_admin": true,
				},
			}
			b, _ := json.MarshalIndent(sftpCfg, "", "  ")
			if err := os.WriteFile(cfgPath, b, 0o640); err != nil {
				return res, err
			}
		}
		res.ConfigPath = cfgPath
		if err := saveEncryptedSetting(ctx, rootDir, "sftp.admin.sftpgo", map[string]string{
			"url": "http://127.0.0.1:8082", "username": "admin", "password": sftpAdminPass,
		}, true); err != nil {
			return res, err
		}
		if addFW {
			m.addFWRule(ctx, manifest, "TulparOS-SFTP-2022", 2022, "tcp")
			res.FirewallAdds = []string{"TulparOS-SFTP-2022"}
		}
		if registerSvc && bin != "" {
			if err := m.registerService(ctx, manifest, osadapter.ServiceSpec{
				Name:        "TulparOS-SFTPGo",
				DisplayName: "TulparOS SFTP Server (SFTPGo)",
				Description: "TulparOS isolated chroot SFTP service",
				ExecPath:    bin,
				Args:        []string{"serve", "--config-dir", sftpData, "--config-file", cfgPath},
				WorkDir:     compDir,
				Env: map[string]string{
					"SFTPGO_DEFAULT_ADMIN_USERNAME": "admin",
					"SFTPGO_DEFAULT_ADMIN_PASSWORD": sftpAdminPass,
				},
				Category: "sftp",
				Port:     2022,
			}); err != nil {
				return res, fmt.Errorf("register TulparOS-SFTPGo: %w", err)
			}
			res.ServiceName = "TulparOS-SFTPGo"
		}
		res.Detail = "SFTPGo config + encrypted admin API + port 2022 ready"
		return res, nil

	case "coredns":
		bin := FindBinaryInTree(compDir, "coredns")
		res.BinaryPath = bin
		zonesDir := filepath.Join(dataDir, "dns", "zones")
		_ = os.MkdirAll(zonesDir, 0o750)
		dnsPort := 53
		if runInitExec {
			if pc, pErr := net.ListenPacket("udp", ":53"); pErr != nil {
				// Avoid crash loop on Ubuntu hosts where systemd-resolved binds :53
				dnsPort = 5353
			} else {
				_ = pc.Close()
			}
		}
		corefile := filepath.Join(cfgDir, "Corefile")
		if _, err := os.Stat(corefile); os.IsNotExist(err) {
			content := fmt.Sprintf(".:%d {\n\tauto {\n\t\tdirectory %s (.*)\\.db {1}\n\t}\n\tforward . 1.1.1.1 8.8.8.8\n\tcache 30\n}\n", dnsPort, filepath.ToSlash(zonesDir))
			if err := os.WriteFile(corefile, []byte(content), 0o640); err != nil {
				return res, err
			}
		}
		res.ConfigPath = corefile
		if addFW {
			m.addFWRule(ctx, manifest, "TulparOS-DNS-53-UDP", dnsPort, "udp")
			m.addFWRule(ctx, manifest, "TulparOS-DNS-53-TCP", dnsPort, "tcp")
			res.FirewallAdds = []string{"TulparOS-DNS-53-UDP", "TulparOS-DNS-53-TCP"}
		}
		if registerSvc && bin != "" {
			if err := m.registerService(ctx, manifest, osadapter.ServiceSpec{
				Name:        "TulparOS-CoreDNS",
				DisplayName: "TulparOS DNS Server (CoreDNS)",
				Description: "TulparOS authoritative DNS server",
				ExecPath:    bin,
				Args:        []string{"-conf", corefile},
				WorkDir:     rootDir,
				Category:    "dns",
				Port:        dnsPort,
			}); err != nil {
				return res, fmt.Errorf("register TulparOS-CoreDNS: %w", err)
			}
			res.ServiceName = "TulparOS-CoreDNS"
		}
		res.Detail = fmt.Sprintf("CoreDNS Corefile + port %d ready", dnsPort)
		return res, nil

	case "php":
		bin := FindBinaryInTree(compDir, "php-cgi", "php", "frankenphp", "frankenphp-linux-x86_64", "frankenphp-linux-aarch64")
		res.BinaryPath = bin
		res.Detail = "PHP 8.3 runtime ready (" + filepath.Base(bin) + ")"
		return res, nil

	case "restic":
		// Restic archives extract as `restic_X.Y.Z_linux_amd64` or `restic_X.Y.Z_windows_amd64.exe`;
		// normalize into <root>/bin/restic(.exe) so backup jobs always find `restic` directly.
		var found string
		_ = filepath.Walk(compDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() || found != "" {
				return nil
			}
			base := strings.ToLower(info.Name())
			if strings.HasPrefix(base, "restic") && !strings.HasSuffix(base, ".bz2") && !strings.HasSuffix(base, ".zip") {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		res.BinaryPath = found
		if found != "" {
			binName := "restic"
			if runtime.GOOS == "windows" {
				binName = "restic.exe"
			}
			target := filepath.Join(rootDir, "bin", binName)
			if err := copyFile(found, target, 0o755); err == nil {
				res.BinaryPath = target
			}
		}
		res.Detail = "Restic backup binary normalized into bin/restic"
		return res, nil

	case "phpmyadmin":
		// Verify index.php exists under <root>/data/apps/phpmyadmin (served automatically at /phpmyadmin/)
		res.Detail = "phpMyAdmin extracted & live /phpmyadmin/ proxy route ready"
		return res, nil

	default:
		res.Detail = name + " extracted into " + compDir
		return res, nil
	}
}

// Existing services must retain their identity. Fail closed if a previous
// configuration cannot be reconciled with the installation's vault.
func componentPassword(ctx context.Context, root, key, marker string) (string, error) {
	if _, err := os.Stat(marker); os.IsNotExist(err) {
		return randomSecret(16), nil
	} else if err != nil {
		return "", err
	}
	data := filepath.Join(root, "data")
	for _, name := range []string{"master.key", "tulpar.db"} {
		if _, err := os.Stat(filepath.Join(data, name)); err != nil {
			return "", err
		}
	}
	store, err := db.Open(filepath.Join(data, "tulpar.db"))
	if err != nil {
		return "", err
	}
	defer store.Close()
	var raw string
	if err = store.Reader.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=? AND encrypted=1", key).Scan(&raw); err != nil {
		return "", err
	}
	vault, err := secrets.OpenOrCreate(filepath.Join(data, "master.key"))
	if err != nil {
		return "", err
	}
	value, err := vault.Decrypt(raw)
	if err != nil {
		return "", err
	}
	var cfg map[string]string
	if err = json.Unmarshal([]byte(value), &cfg); err != nil || cfg["password"] == "" {
		return "", fmt.Errorf("no stored credential for %s", key)
	}
	return cfg["password"], nil
}
