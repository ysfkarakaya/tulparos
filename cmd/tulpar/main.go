package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/ysfkarakaya/tulparos/internal/api"
	"github.com/ysfkarakaya/tulparos/internal/config"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/installer"
	"github.com/ysfkarakaya/tulparos/internal/metrics"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/plugin/phpmyadmin"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
	"github.com/ysfkarakaya/tulparos/internal/version"
	"github.com/ysfkarakaya/tulparos/web"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "tulpar",
		Short: "TulparOS — Lightweight, zero-trace, plugin-first hosting control panel for Windows & Linux",
	}

	rootCmd.AddCommand(newServeCmd())
	rootCmd.AddCommand(newSafeModeCmd())
	rootCmd.AddCommand(newInstallCmd())
	rootCmd.AddCommand(newStackCmd())
	rootCmd.AddCommand(newUninstallCmd())
	rootCmd.AddCommand(newStatusCmd())
	rootCmd.AddCommand(newUpdateCmd())
	rootCmd.AddCommand(newDoctorCmd())
	rootCmd.AddCommand(newAuthCmd())
	rootCmd.AddCommand(newUnlockCmd())
	rootCmd.AddCommand(newFirewallCmd())
	rootCmd.AddCommand(newPluginCmd())
	rootCmd.AddCommand(newAgentCmd())
	rootCmd.AddCommand(newServiceProxyCmd())
	rootCmd.AddCommand(newVersionCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print TulparOS version and build info",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Printf("TulparOS %s (%s/%s, commit=%s, built=%s)\n",
				version.Version, runtime.GOOS, runtime.GOARCH, version.Commit, version.BuildDate)
		},
	}
}

func newUnlockCmd() *cobra.Command {
	var dataDir string
	var forceUnlockPorts bool
	cmd := &cobra.Command{
		Use:   "unlock",
		Short: "Emergency recovery: disable Panel Access Shield & re-open Telegram-locked firewall ports",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.DefaultConfig()
			if dataDir != "" {
				cfg.DataDir = dataDir
			} else {
				// Prefer the installed production data dir (e.g. /opt/tulparos/data) BEFORE falling back to .dev-data
				nativeData := filepath.Join(osadapter.NewNative().DefaultRootDir(), "data")
				if _, sErr := os.Stat(filepath.Join(nativeData, "tulpar.db")); sErr == nil {
					cfg.DataDir = nativeData
				} else if _, dErr := os.Stat(cfg.DBPath()); os.IsNotExist(dErr) {
					return fmt.Errorf("tulpar.db bulunamadı (%s veya %s) — --data-dir ile veritabanı dizinini belirtin",
						filepath.Join(nativeData, "tulpar.db"), cfg.DBPath())
				}
			}
			if _, err := os.Stat(cfg.DBPath()); os.IsNotExist(err) {
				return fmt.Errorf("tulpar.db bulunamadı: %s", cfg.DBPath())
			}
			store, err := db.Open(cfg.DBPath())
			if err != nil {
				return fmt.Errorf("open database: %w", err)
			}
			defer func() { _ = store.Close() }()

			var portLockEnabled int
			var savedPortsCSV string
			_ = store.Reader.QueryRowContext(cmd.Context(), `SELECT port_lock_enabled, port_lock_ports_csv FROM panel_access_shield WHERE id = 1`).Scan(&portLockEnabled, &savedPortsCSV)

			// Always unlock DB shield gates (Stealth, IP Whitelist, Country, Tunnel-Only, Port-Lock) first so
			// UFW-less hosts or dev sandboxes can ALWAYS recover panel login even without OS firewall access!
			_, err = store.Writer.ExecContext(cmd.Context(), `
				UPDATE panel_access_shield SET
					stealth_enabled = 0, ip_whitelist_enabled = 0, country_whitelist_csv = '', tunnel_only_mode = 0,
					port_lock_enabled = 0, port_lock_confirmed = 0,
					updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
				WHERE id = 1
			`)
			if err != nil {
				return err
			}

			if portLockEnabled == 1 || forceUnlockPorts {
				if strings.TrimSpace(savedPortsCSV) == "" {
					savedPortsCSV = modules.DetectDefaultLockPorts(8443)
				}
				ports, _ := modules.ParsePortListCSV(savedPortsCSV)
				if fwErr := modules.UnlockPortsViaAdapter(cmd.Context(), osadapter.NewNative(), ports); fwErr != nil {
					return fmt.Errorf("panel shield DB unlocked, but OS firewall port unlock failed: %w", fwErr)
				}
				fmt.Printf("TulparOS Access Shield & Port Lock unlocked cleanly (DB: %s)! Opened TCP ports: %s\n", cfg.DBPath(), modules.FormatPortListCSV(ports))
				return nil
			}
			fmt.Printf("TulparOS Access Shield unlocked cleanly (DB: %s; Port-Lock was inactive so host firewall was untouched).\n", cfg.DBPath())
			return nil
		},
	}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "Path to TulparOS data directory")
	cmd.Flags().BoolVar(&forceUnlockPorts, "unlock-ports", false, "Also force-unlock configured Port-Lock TCP ports in OS firewall")
	return cmd
}

func prependManagedBinPaths(dataDir string) {
	if strings.TrimSpace(dataDir) == "" {
		return
	}
	rootDir := filepath.Dir(dataDir)
	candidates := []string{
		filepath.Join(rootDir, "bin"),
		filepath.Join(rootDir, "services", "restic"),
		filepath.Join(rootDir, "services", "caddy"),
		filepath.Join(rootDir, "services", "mariadb", "bin"),
	}
	if matches, err := filepath.Glob(filepath.Join(rootDir, "services", "mariadb", "*", "bin")); err == nil {
		candidates = append(candidates, matches...)
	}
	var prepend []string
	for _, dir := range candidates {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			prepend = append(prepend, dir)
		}
	}
	if len(prepend) == 0 {
		return
	}
	cur := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	joined := strings.Join(prepend, sep)
	if cur != "" {
		joined += sep + cur
	}
	_ = os.Setenv("PATH", joined)
}

func runServer(ctx context.Context, cfg config.Config, safeMode bool) error {
	if !cfg.Sandbox {
		prependManagedBinPaths(cfg.DataDir)
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	store, err := db.Open(cfg.DBPath())
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(cfg.MasterKeyPath())
	if err != nil {
		return fmt.Errorf("init secrets vault: %w", err)
	}

	var adapter osadapter.OSAdapter
	if cfg.Sandbox {
		adapter = osadapter.NewSandbox()
	} else {
		adapter = osadapter.NewNative()
	}

	uiFS, err := web.DistFS()
	if err != nil {
		logger.Warn("embedded UI dist not available", "error", err)
	}

	collector := metrics.NewCollector(adapter, 36, 2*time.Second)
	collector.Start(ctx)

	handler := api.NewServer(cfg, store, vault, adapter, collector, uiFS, logger)
	defer handler.Close()
	httpSrv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if cfg.TLSEnabled {
			hostname, _ := os.Hostname()
			certPath, keyPath, tlsErr := api.EnsureSelfSignedTLS(filepath.Join(cfg.DataDir, "certs"), hostname)
			if tlsErr != nil {
				errCh <- tlsErr
				return
			}
			logger.Info("TulparOS server listening (HTTPS/TLS)",
				"url", fmt.Sprintf("https://%s", cfg.Addr()),
				"cert", certPath,
				"mode", adapter.Mode(),
				"sandbox", cfg.Sandbox,
				"safe_mode", safeMode,
			)
			if err := httpSrv.ListenAndServeTLS(certPath, keyPath); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
			return
		}
		logger.Info("TulparOS server listening",
			"url", fmt.Sprintf("http://%s", cfg.Addr()),
			"mode", adapter.Mode(),
			"dev", cfg.Dev,
			"sandbox", cfg.Sandbox,
			"safe_mode", safeMode,
			"data_dir", cfg.DataDir,
		)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down TulparOS gracefully...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func newServeCmd() *cobra.Command {
	cfg := config.DefaultConfig()

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the TulparOS control panel server",
		RunE: func(_ *cobra.Command, _ []string) error {
			handled, err := runMaybeAsService("TulparOS-Core", func(ctx context.Context) error {
				return runServer(ctx, cfg, false)
			})
			if handled {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runServer(ctx, cfg, false)
		},
	}

	cmd.Flags().StringVar(&cfg.Host, "host", cfg.Host, "Listen host")
	cmd.Flags().IntVar(&cfg.Port, "port", cfg.Port, "Listen port")
	cmd.Flags().BoolVar(&cfg.Dev, "dev", false, "Enable development mode (CORS + Vite proxy)")
	cmd.Flags().BoolVar(&cfg.Sandbox, "sandbox", false, "Run with in-memory SandboxOSAdapter (zero host changes)")
	cmd.Flags().BoolVar(&cfg.TLSEnabled, "tls", false, "Serve panel over HTTPS with automatic ECDSA self-signed certificate")
	cmd.Flags().StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "Directory for tulpar.db and master.key")
	cmd.Flags().StringVar(&cfg.ViteURL, "vite-url", "", "Optional Vite dev server URL (e.g. http://localhost:5173)")
	return cmd
}

func newSafeModeCmd() *cobra.Command {
	cfg := config.DefaultConfig()
	cmd := &cobra.Command{
		Use:   "safe-mode",
		Short: "Emergency boot with all third-party plugins disabled (plan.md §11.1)",
		RunE: func(_ *cobra.Command, _ []string) error {
			fmt.Println("[SAFE MODE] Starting TulparOS with all 3rd-party plugins disabled...")
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runServer(ctx, cfg, true)
		},
	}
	cmd.Flags().StringVar(&cfg.Host, "host", cfg.Host, "Listen host")
	cmd.Flags().IntVar(&cfg.Port, "port", cfg.Port, "Listen port")
	cmd.Flags().BoolVar(&cfg.Sandbox, "sandbox", false, "Run in sandbox mode")
	cmd.Flags().StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "Data directory")
	return cmd
}

func parsePortList(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	seen := map[int]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("invalid port %q (expected 1-65535)", p)
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}

func isTTYStdin() bool {
	st, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (st.Mode() & os.ModeCharDevice) != 0
}

func parseYesNoInput(raw string, defaultYes bool) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return defaultYes
	}
	switch v {
	case "y", "yes", "e", "evet", "1", "true":
		return true
	case "n", "no", "h", "hayir", "hayır", "0", "false":
		return false
	default:
		return defaultYes
	}
}

func runInteractiveInstallWizard(r *bufio.Reader, rootDir *string, defaultRoot string, profile, host *string, port *int, exposePanel, enableTLS, noFirewall *bool, openPortsRaw *string) {
	ask := func(prompt, fallback string) string {
		fmt.Printf("%s [%s]: ", prompt, fallback)
		line, err := r.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			return fallback
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return fallback
		}
		return line
	}

	fmt.Println("")
	fmt.Println("=== TulparOS Interactive Kurulum Sihirbazi / Setup Wizard ===")
	fmt.Println("  1) Tek Tikla Onerilen Kurulum (Varsayilan profil, 127.0.0.1:8443 + SSH tuneli)")
	fmt.Println("  2) Ozellestirilebilir Kurulum (Dizin, profil, port, dis erisim, HTTPS/TLS, firewall)")
	modeSel := strings.ToLower(ask("Kurulum modu (1 veya 2)", "1"))
	if modeSel == "1" || modeSel == "fast" || modeSel == "hizli" {
		fmt.Println("  -> Tek tikla guvenli varsayilan kurulum secildi.")
		fmt.Println("")
		return
	}

	if rootDir != nil {
		shown := strings.TrimSpace(*rootDir)
		if shown == "" {
			shown = defaultRoot
		}
		chosenRoot := strings.TrimSpace(ask("Kurulum dizini", shown))
		if chosenRoot != "" && chosenRoot != defaultRoot {
			*rootDir = chosenRoot
		}
	}

	fmt.Println("  1) core     — Sadece TulparOS paneli")
	fmt.Println("  2) minimal  — Panel + Caddy Web + PHP")
	fmt.Println("  3) web      — Minimal + MariaDB + phpMyAdmin + Restic")
	fmt.Println("  4) full     — Tam Yigin (+ Roundcube Webmail, Stalwart Mail, SFTPGo, CoreDNS)")
	pChoice := strings.ToLower(ask("Kurulum profili (1-4 veya ad)", *profile))
	switch pChoice {
	case "1", "core":
		*profile = "core"
	case "2", "minimal":
		*profile = "minimal"
	case "3", "web":
		*profile = "web"
	case "4", "full":
		*profile = "full"
	}

	for {
		pStr := ask("Panel portu (1-65535)", strconv.Itoa(*port))
		if pNum, err := strconv.Atoi(pStr); err == nil && pNum >= 1 && pNum <= 65535 {
			*port = pNum
			break
		}
		fmt.Println("  ! Gecersiz port, tekrar deneyin.")
	}

	fmt.Println("")
	fmt.Println("Panel Erisim Modu:")
	fmt.Println("  - Hayir (N): Yalnizca 127.0.0.1 dinler (SSH tuneli veya HTTPS domain ile guvenli erisim — Onerilen)")
	fmt.Println("  - Evet  (Y): 0.0.0.0 dinler ve panel portu Firewall'da acilir (http(s)://SUNUCU_IP:PORT)")
	expDefault := "N"
	if *exposePanel || *host == "0.0.0.0" {
		expDefault = "Y"
	}
	if parseYesNoInput(ask("Panel portu dis erisime ve Firewall'a acilsin mi? (y/N)", expDefault), expDefault == "Y") {
		*exposePanel = true
		*host = "0.0.0.0"
		tlsDef := "Y"
		if enableTLS != nil {
			if parseYesNoInput(ask("Dis erisimde otomatik HTTPS/TLS (--tls) etkinlestirilsin mi? (Y/n)", tlsDef), true) {
				*enableTLS = true
			} else {
				*enableTLS = false
			}
		}
	} else {
		*exposePanel = false
		if *host == "" || *host == "0.0.0.0" {
			*host = "127.0.0.1"
		}
		if enableTLS != nil && *enableTLS {
			*enableTLS = parseYesNoInput(ask("Yerel panel portu HTTPS/TLS (--tls) ile dinlesin mi? (y/N)", "Y"), true)
		}
	}

	fwDefault := "Y"
	if *noFirewall {
		fwDefault = "N"
	}
	if parseYesNoInput(ask("Servis portlari (Web 80/443, Mail, SFTP, DNS) Firewall'da otomatik acilsin mi? (Y/n)", fwDefault), fwDefault == "Y") {
		*noFirewall = false
	} else {
		*noFirewall = true
	}

	if !*noFirewall {
		extra := ask("Ekstra acilacak ozel TCP portlari var mi? (orn: 22,3306 — bos = yok)", *openPortsRaw)
		*openPortsRaw = strings.TrimSpace(extra)
	}
	fmt.Println("")
}

func newInstallCmd() *cobra.Command {
	var (
		rootDir      string
		host         string
		port         int
		exposePanel  bool
		enableTLS    bool
		openPortsRaw string
		interactive  bool
		sandbox      bool
		noService    bool
		noFirewall   bool
		profile      string
	)

	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install TulparOS into a single encapsulated directory and record install-manifest.json",
		RunE: func(c *cobra.Command, _ []string) error {
			var adapter osadapter.OSAdapter
			if sandbox {
				adapter = osadapter.NewSandbox()
			} else {
				adapter = osadapter.NewNative()
			}

			if !sandbox && !noService && !adapter.IsElevated() {
				return errors.New("administrator/root privileges required for OS service registration (or pass --sandbox / --no-service)")
			}

			shouldWizard := interactive || (isTTYStdin() &&
				!sandbox &&
				os.Getenv("CI") == "" &&
				os.Getenv("TULPAR_NON_INTERACTIVE") == "" &&
				!c.Flags().Changed("root") &&
				!c.Flags().Changed("host") &&
				!c.Flags().Changed("port") &&
				!c.Flags().Changed("expose-panel") &&
				!c.Flags().Changed("tls") &&
				!c.Flags().Changed("open-ports") &&
				!c.Flags().Changed("profile"))
			if shouldWizard {
				runInteractiveInstallWizard(bufio.NewReader(os.Stdin), &rootDir, adapter.DefaultRootDir(), &profile, &host, &port, &exposePanel, &enableTLS, &noFirewall, &openPortsRaw)
			}

			openPorts, err := parsePortList(openPortsRaw)
			if err != nil {
				return err
			}

			mgr := installer.NewManager(adapter)
			manifest, err := mgr.Install(context.Background(), installer.InstallOptions{
				RootDir:         rootDir,
				PanelHost:       host,
				PanelPort:       port,
				ExposePanel:     exposePanel,
				EnableTLS:       enableTLS,
				OpenPorts:       openPorts,
				RegisterService: !noService,
				AddFirewall:     !noFirewall,
				Profile:         profile,
				OnStackComponent: func(name, _ string) {
					baseRoot := rootDir
					if baseRoot == "" {
						baseRoot = adapter.DefaultRootDir()
					}
					dataDir := filepath.Join(baseRoot, "data")
					switch name {
					case "phpmyadmin":
						_ = phpmyadmin.Configure(dataDir, "127.0.0.1", "3306")
					case "roundcube", "snappymail":
						_ = webmail.ConfigureEngine(dataDir, name, webmail.EngineMailSettings{
							IMAPHost: "127.0.0.1", IMAPPort: 143, IMAPTLS: false,
							SMTPHost: "127.0.0.1", SMTPPort: 587, SMTPTLS: false,
						})
					}
					fmt.Printf("  [stack] %s installed & configured (SHA-256 verified)\n", name)
				},
			})
			if err != nil {
				return err
			}

			var setupToken string
			if !sandbox {
				if tok, tErr := installer.EnsureSetupToken(filepath.Join(manifest.RootDir, "data")); tErr == nil {
					setupToken = tok
				}
			}

			displayHost := strings.TrimSpace(host)
			if displayHost == "" {
				if exposePanel {
					displayHost = "0.0.0.0"
				} else {
					displayHost = "127.0.0.1"
				}
			}
			urlHost := displayHost
			if urlHost == "0.0.0.0" {
				urlHost = "<SERVER_IP>"
			}
			scheme := "http"
			if enableTLS {
				scheme = "https"
			}

			fmt.Printf("TulparOS installed successfully!\n")
			fmt.Printf("  Mode        : %s\n", adapter.Mode())
			fmt.Printf("  Root Dir    : %s\n", manifest.RootDir)
			fmt.Printf("  Manifest    : %s\n", installer.ManifestPath(manifest.RootDir))
			fmt.Printf("  Bind Host   : %s\n", displayHost)
			fmt.Printf("  Panel URL   : %s://%s:%d\n", scheme, urlHost, manifest.PanelPort)
			if displayHost == "127.0.0.1" {
				fmt.Printf("  SSH Tunnel  : ssh -N -L %d:127.0.0.1:%d user@server\n", manifest.PanelPort, manifest.PanelPort)
			}
			if setupToken != "" {
				fmt.Printf("  Setup Token : %s  (one-time, required to create the first admin account)\n", setupToken)
			}
			fmt.Printf("  Services    : %v\n", manifest.Services)
			fmt.Printf("  Firewall    : %v\n", manifest.FirewallRules)
			if len(manifest.StackComponents) > 0 {
				fmt.Printf("  Stack (%s): %v\n", manifest.StackProfile, manifest.StackComponents)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&rootDir, "root", "", "Installation root directory (default: C:\\TulparOS or /opt/tulparos)")
	cmd.Flags().StringVar(&host, "host", "127.0.0.1", "Control panel bind address (127.0.0.1 for local/SSH tunnel, 0.0.0.0 for public access)")
	cmd.Flags().IntVar(&port, "port", 8443, "Control panel listen port")
	cmd.Flags().BoolVar(&exposePanel, "expose-panel", false, "Bind panel on 0.0.0.0 and open the panel port in OS firewall")
	cmd.Flags().BoolVar(&enableTLS, "tls", false, "Serve panel over HTTPS with automatic ECDSA P-256 certificate")
	cmd.Flags().StringVar(&openPortsRaw, "open-ports", "", "Comma-separated extra TCP ports to allow in OS firewall (e.g. 22,3306)")
	cmd.Flags().BoolVarP(&interactive, "interactive", "i", false, "Run interactive setup wizard (1-click default or customizable)")
	cmd.Flags().StringVar(&profile, "profile", "core", "Stack profile to install: core | minimal | web | full")
	cmd.Flags().BoolVar(&sandbox, "sandbox", false, "Use SandboxOSAdapter (zero host changes)")
	cmd.Flags().BoolVar(&noService, "no-service", false, "Skip OS service registration")
	cmd.Flags().BoolVar(&noFirewall, "no-firewall", false, "Skip OS firewall rule registration")
	return cmd
}

func newStackCmd() *cobra.Command {
	stackCmd := &cobra.Command{
		Use:   "stack",
		Short: "Inspect and install SHA-256 pinned hosting stack components (caddy, php, mariadb, phpmyadmin, roundcube, ...)",
	}

	stackCmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List all SHA-256 pinned stack components in catalog.lock.json",
		RunE: func(_ *cobra.Command, _ []string) error {
			cat, err := installer.LoadCatalog()
			if err != nil {
				return err
			}
			for name, svc := range cat.Services {
				art, ok := cat.Find(name, runtime.GOOS, runtime.GOARCH)
				status := "unsupported-arch"
				if ok {
					status = "sha256:" + art.SHA256[:12]
				}
				fmt.Printf("%-14s v%-10s %-26s %s\n", name, svc.Version, svc.License, status)
			}
			return nil
		},
	})

	var rootDir string
	instCmd := &cobra.Command{
		Use:   "install <component>",
		Short: "Download, verify SHA-256, and install a pinned stack component into TulparOS root",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]
			if rootDir == "" {
				rootDir = osadapter.NewNative().DefaultRootDir()
			}
			sha, n, err := installer.InstallStackComponent(context.Background(), rootDir, name, nil)
			if err != nil {
				return err
			}
			dataDir := filepath.Join(rootDir, "data")
			switch name {
			case "phpmyadmin":
				_ = phpmyadmin.Configure(dataDir, "127.0.0.1", "3306")
			case "roundcube", "snappymail":
				_ = webmail.ConfigureEngine(dataDir, name, webmail.EngineMailSettings{
					IMAPHost: "127.0.0.1", IMAPPort: 993, IMAPTLS: true,
					SMTPHost: "127.0.0.1", SMTPPort: 587, SMTPTLS: false,
				})
			}
			if m, mErr := installer.LoadManifest(rootDir); mErr == nil {
				m.RecordStackComponent(name)
				mgr := installer.NewManager(osadapter.NewNative())
				if res, bErr := mgr.BootstrapStackComponent(context.Background(), m, rootDir, name, osadapter.NewNative().IsElevated(), osadapter.NewNative().IsElevated(), true); bErr != nil {
					return bErr
				} else if res != nil {
					fmt.Printf("Bootstrapped %s: %s\n", name, res.Detail)
				}
				if err := m.Save(); err != nil {
					return err
				}
			}
			if sha == "system-mariadbd" {
				fmt.Println("Using operator-provided system-mariadbd (no download)")
			} else {
				fmt.Printf("Installed %s (%d files, sha256=%s) into %s\n", name, n, sha[:min(len(sha), 16)], installer.ComponentTargetDir(rootDir, name))
			}
			return nil
		},
	}
	instCmd.Flags().StringVar(&rootDir, "root", "", "TulparOS installation root directory")
	stackCmd.AddCommand(instCmd)

	return stackCmd
}

func newUninstallCmd() *cobra.Command {
	var (
		rootDir   string
		yes       bool
		keepData  bool
		backupDir string
		sandbox   bool
	)

	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Zero-Trace uninstall using install-manifest.json in strict reverse order",
		RunE: func(_ *cobra.Command, _ []string) error {
			if !yes {
				return errors.New("confirmation required: pass --yes to execute Zero-Trace uninstall")
			}

			var adapter osadapter.OSAdapter
			if sandbox {
				adapter = osadapter.NewSandbox()
			} else {
				adapter = osadapter.NewNative()
			}

			mgr := installer.NewManager(adapter)
			report, err := mgr.Uninstall(context.Background(), installer.UninstallOptions{
				RootDir:   rootDir,
				KeepData:  keepData,
				BackupDir: backupDir,
			})
			if err != nil {
				return err
			}

			fmt.Println("TulparOS Zero-Trace Uninstall Report:")
			fmt.Printf("  Root Dir         : %s\n", report.RootDir)
			fmt.Printf("  Services Removed : %v\n", report.ServicesRemoved)
			fmt.Printf("  Firewall Removed : %v\n", report.FirewallRemoved)
			fmt.Printf("  Users Removed    : %v\n", report.UsersRemoved)
			if report.BackupSavedTo != "" {
				fmt.Printf("  Data Preserved   : %s\n", report.BackupSavedTo)
			}
			fmt.Printf("  Root Removed     : %v (deferred=%v)\n", report.RootDirRemoved, report.DeferredSelfClean)
			return nil
		},
	}

	cmd.Flags().StringVar(&rootDir, "root", "", "Installation root directory")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm removal without interactive prompt")
	cmd.Flags().BoolVar(&keepData, "keep-data", false, "Stop managed services and verify an external copy of data, sites and configuration before removal")
	cmd.Flags().StringVar(&backupDir, "backup-dir", "", "Custom directory for --keep-data backup")
	cmd.Flags().BoolVar(&sandbox, "sandbox", false, "Use SandboxOSAdapter")
	return cmd
}

func newStatusCmd() *cobra.Command {
	var rootDir string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show TulparOS installation manifest and service status",
		RunE: func(_ *cobra.Command, _ []string) error {
			adapter := osadapter.NewNative()
			if rootDir == "" {
				rootDir = adapter.DefaultRootDir()
			}
			manifest, err := installer.LoadManifest(rootDir)
			if err != nil {
				fmt.Printf("TulparOS is not installed at %s (%v)\n", rootDir, err)
				return nil
			}
			fmt.Printf("TulparOS Installation Status\n")
			fmt.Printf("  Version   : %s\n", manifest.TulparVersion)
			fmt.Printf("  Installed : %s\n", manifest.InstalledAt)
			fmt.Printf("  Root Dir  : %s\n", manifest.RootDir)
			fmt.Printf("  Port      : %d\n", manifest.PanelPort)
			fmt.Printf("  Services  : %v\n", manifest.Services)
			fmt.Printf("  Firewall  : %v\n", manifest.FirewallRules)
			return nil
		},
	}
	cmd.Flags().StringVar(&rootDir, "root", "", "Installation root directory")
	return cmd
}

func newUpdateCmd() *cobra.Command {
	var (
		rootDir     string
		binary      string
		sha256Hex   string
		healthURL   string
		latest      bool
		restartCore bool
	)
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Atomic SHA-256 verified update with automatic DB backup, rollback, and optional service restart",
		RunE: func(_ *cobra.Command, _ []string) error {
			adapter := osadapter.NewNative()
			mgr := installer.NewManager(adapter)
			if latest {
				res, err := mgr.UpdateFromLatestRelease(context.Background(), installer.LatestReleaseUpdateOptions{
					RootDir:        rootDir,
					HealthCheckURL: healthURL,
				})
				if err != nil {
					return err
				}
				fmt.Printf("TulparOS updated to %s (%s)\n", res.TagName, res.AssetName)
				fmt.Printf("  Binary  : %s\n", res.BinaryPath)
				fmt.Printf("  SHA-256 : %s\n", res.AssetSHA256)
				if restartCore {
					fmt.Println("  Restarting TulparOS-Core service...")
					if rErr := adapter.RestartService(context.Background(), "TulparOS-Core"); rErr != nil {
						return fmt.Errorf("binary updated, but service restart failed: %w", rErr)
					}
					fmt.Println("  Service restarted cleanly — new version is now active!")
				} else {
					fmt.Println("  Note    : Run with --restart (or restart TulparOS-Core) to activate the new version.")
				}
				return nil
			}
			if err := mgr.Update(context.Background(), installer.UpdateOptions{
				RootDir:         rootDir,
				CandidateBinary: binary,
				ExpectedSHA256:  sha256Hex,
				HealthCheckURL:  healthURL,
			}); err != nil {
				return err
			}
			if restartCore {
				return adapter.RestartService(context.Background(), "TulparOS-Core")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&rootDir, "root", "", "Installation root directory")
	cmd.Flags().StringVar(&binary, "binary", "", "Path to verified candidate binary")
	cmd.Flags().StringVar(&sha256Hex, "sha256", "", "Expected 64-char SHA-256 hex digest")
	cmd.Flags().StringVar(&healthURL, "health-url", "", "Optional health URL to verify before committing update")
	cmd.Flags().BoolVar(&latest, "latest", false, "Download, SHA-256 verify, and apply the latest GitHub Release automatically")
	cmd.Flags().BoolVar(&restartCore, "restart", false, "Automatically restart TulparOS-Core service after updating binary")
	return cmd
}

func newAuthCmd() *cobra.Command {
	var dataDir string
	authCmd := &cobra.Command{
		Use:   "auth",
		Short: "Offline emergency authentication recovery commands",
	}
	resetCmd := &cobra.Command{
		Use:   "reset-admin",
		Short: "Mark admin credentials & 2FA for emergency reset on next panel boot (plan.md §11.1)",
		RunE: func(_ *cobra.Command, _ []string) error {
			store, err := db.Open(filepath.Join(dataDir, "tulpar.db"))
			if err != nil {
				return err
			}
			defer func() { _ = store.Close() }()

			_, err = store.Writer.Exec(
				`INSERT INTO settings (key, value, encrypted) VALUES ('auth.emergency_reset', 'pending', 0)
				 ON CONFLICT(key) DO UPDATE SET value = 'pending', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`,
			)
			if err != nil {
				return err
			}
			_, _ = store.Writer.Exec(
				`INSERT INTO audit_logs (actor, action, target, ip_address) VALUES ('local-cli', 'auth.reset_admin', 'admin', '127.0.0.1')`,
			)
			fmt.Println("Emergency admin password & 2FA reset armed in tulpar.db.")
			return nil
		},
	}
	resetCmd.Flags().StringVar(&dataDir, "data-dir", ".dev-data", "TulparOS data directory")
	authCmd.AddCommand(resetCmd)
	return authCmd
}

func newFirewallCmd() *cobra.Command {
	fwCmd := &cobra.Command{
		Use:   "firewall",
		Short: "Emergency firewall recovery commands",
	}
	unbanCmd := &cobra.Command{
		Use:   "unban <ip>",
		Short: "Immediately remove a TulparOS ban rule for the given IP (plan.md §11.1)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ip := args[0]
			if net.ParseIP(ip) == nil {
				return fmt.Errorf("invalid IP address: %s", ip)
			}
			adapter := osadapter.NewNative()
			if err := adapter.UnbanIP(context.Background(), ip); err != nil {
				return err
			}
			fmt.Printf("Unbanned IP %s via %s adapter.\n", ip, adapter.Mode())
			return nil
		},
	}
	fwCmd.AddCommand(unbanCmd)
	return fwCmd
}

func newDoctorCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Inspect host environment, privileges, resources, and port conflicts (read-only)",
		Run: func(_ *cobra.Command, _ []string) {
			ctx := context.Background()
			adapter := osadapter.NewNative()
			m, _ := adapter.CollectMetrics(ctx)

			portList := []struct {
				Port int
				Role string
			}{
				{80, "HTTP (Web)"},
				{443, "HTTPS (Web/SSL)"},
				{53, "DNS"},
				{25, "SMTP (Mail)"},
				{3306, "MariaDB/MySQL"},
				{8443, "TulparOS Panel (Prod)"},
				{9090, "TulparOS Sandbox (Dev)"},
			}

			checks := make([]osadapter.DoctorPortCheck, 0, len(portList))
			for _, p := range portList {
				ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p.Port))
				if err != nil {
					hint := adapter.DiagnosePortConflict(ctx, p.Port)
					if hint == "" {
						hint = err.Error()
					}
					checks = append(checks, osadapter.DoctorPortCheck{
						Port: p.Port, Role: p.Role, Available: false, Hint: hint,
					})
				} else {
					_ = ln.Close()
					hint := ""
					if p.Port == 53 {
						hint = adapter.DiagnosePortConflict(ctx, p.Port)
					}
					checks = append(checks, osadapter.DoctorPortCheck{
						Port: p.Port, Role: p.Role, Available: true, Hint: hint,
					})
				}
			}

			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]any{
					"version":  version.Version,
					"elevated": adapter.IsElevated(),
					"metrics":  m,
					"ports":    checks,
				})
				return
			}

			fmt.Printf("TulparOS Doctor — Pre-Flight Check (%s/%s)\n", m.OS, m.Arch)
			fmt.Printf("  Host     : %s (%s)\n", m.Hostname, m.Platform)
			fmt.Printf("  Local IP : %s | Elevated: %v\n", m.LocalIP, adapter.IsElevated())
			fmt.Printf("  CPU      : %d cores (%.1f%% used)\n", m.CPUCores, m.CPUPercent)
			fmt.Printf("  Memory   : %.2f GB / %.2f GB (%.1f%% used)\n",
				float64(m.MemUsedBytes)/(1<<30), float64(m.MemTotalBytes)/(1<<30), m.MemPercent)
			fmt.Printf("  Disk     : %.2f GB / %.2f GB (%.1f%% used)\n",
				float64(m.DiskUsedBytes)/(1<<30), float64(m.DiskTotalBytes)/(1<<30), m.DiskPercent)

			fmt.Println("\nPort Availability:")
			for _, c := range checks {
				if c.Available {
					if c.Hint != "" {
						fmt.Printf("  [FREE]   :%-5d  %-24s (note: %s)\n", c.Port, c.Role, c.Hint)
					} else {
						fmt.Printf("  [FREE]   :%-5d  %s\n", c.Port, c.Role)
					}
				} else {
					fmt.Printf("  [IN USE] :%-5d  %-24s (%s)\n", c.Port, c.Role, c.Hint)
				}
			}
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output report as JSON")
	return cmd
}

func newServiceProxyCmd() *cobra.Command {
	var (
		svcName  string
		specPath string
	)
	cmd := &cobra.Command{
		Use:    "service-proxy",
		Short:  "Internal Windows SCM wrapper for TulparOS managed stack services",
		Hidden: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			if specPath == "" {
				return errors.New("--spec path is required")
			}
			spec, err := osadapter.LoadProxyServiceSpec(specPath)
			if err != nil {
				return fmt.Errorf("load service proxy spec: %w", err)
			}
			if svcName == "" {
				svcName = spec.Name
			}
			runChild := func(ctx context.Context) error {
				backoff := 500 * time.Millisecond
				for {
					select {
					case <-ctx.Done():
						return nil
					default:
					}
					c := exec.CommandContext(ctx, spec.ExecPath, spec.Args...)
					if spec.WorkDir != "" {
						c.Dir = spec.WorkDir
					}
					env := os.Environ()
					for k, v := range spec.Env {
						env = append(env, k+"="+v)
					}
					c.Env = env
					var logFile *os.File
					if spec.LogPath != "" {
						_ = os.MkdirAll(filepath.Dir(spec.LogPath), 0o750)
						if f, fErr := os.OpenFile(spec.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640); fErr == nil {
							logFile = f
							c.Stdout = f
							c.Stderr = f
						}
					}
					started := time.Now()
					_ = c.Run()
					if logFile != nil {
						_ = logFile.Close()
					}
					if ctx.Err() != nil {
						return nil
					}
					if time.Since(started) > 30*time.Second {
						backoff = 500 * time.Millisecond
					}
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(backoff):
						if backoff < 5*time.Second {
							backoff *= 2
						}
					}
				}
			}
			handled, err := runMaybeAsService(svcName, runChild)
			if handled {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runChild(ctx)
		},
	}
	cmd.Flags().StringVar(&svcName, "name", "", "Windows service name")
	cmd.Flags().StringVar(&specPath, "spec", "", "Path to JSON service proxy spec file")
	return cmd
}
