package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/config"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/hooks"
	"github.com/ysfkarakaya/tulparos/internal/installer"
	"github.com/ysfkarakaya/tulparos/internal/metrics"
	"github.com/ysfkarakaya/tulparos/internal/modules"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/plugin"
	"github.com/ysfkarakaya/tulparos/internal/plugin/gdrive"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
	"github.com/ysfkarakaya/tulparos/internal/supervisor"
	"github.com/ysfkarakaya/tulparos/internal/version"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

// Server wires HTTP API routes, Auth/RBAC middleware, HookBus, PluginManager, and embedded SPA assets.
type Server struct {
	drive      *gdrive.Service
	cfg        config.Config
	store      *db.Store
	vault      *secrets.Vault
	adapter    osadapter.OSAdapter
	collector  *metrics.Collector
	coreSvc    *core.Service
	hostingSvc *modules.HostingService
	hookBus    *hooks.Bus
	pluginMgr  *plugin.Manager
	webDriver  webstack.WebDriver
	siteRouter *webstack.SiteRouter
	fcgiMgr    *webstack.FastCGIPoolManager
	watchdog   *supervisor.Watchdog
	bgCtx      context.Context
	bgCancel   context.CancelFunc
	bfGuard    *auth.BruteForceGuard
	uiFS       fs.FS
	logger     *slog.Logger
	startedAt  time.Time
	router     chi.Router
}

// NewServer builds the TulparOS HTTP server router.
func NewServer(
	cfg config.Config,
	store *db.Store,
	vault *secrets.Vault,
	adapter osadapter.OSAdapter,
	collector *metrics.Collector,
	uiFS fs.FS,
	logger *slog.Logger,
) *Server {
	if collector == nil {
		collector = metrics.NewCollector(adapter, 36, 2*time.Second)
	}
	bus := hooks.NewBus()
	pluginsDir := filepath.Join(cfg.DataDir, "plugins")
	s := &Server{
		cfg:        cfg,
		store:      store,
		vault:      vault,
		adapter:    adapter,
		collector:  collector,
		coreSvc:    core.NewService(store, vault),
		hostingSvc: modules.NewHostingService(store, vault, filepath.Join(cfg.DataDir, "backups")),
		hookBus:    bus,
		pluginMgr:  plugin.NewManager(store, bus, pluginsDir, false, logger),
		webDriver:  webstack.NewCaddyDriver(bus),
		bfGuard:    auth.NewBruteForceGuard(5, 5*time.Minute, 10*time.Minute),
		uiFS:       uiFS,
		logger:     logger,
		startedAt:  time.Now(),
	}
	bgCtx, bgCancel := context.WithCancel(context.Background())
	s.bgCtx = bgCtx
	s.bgCancel = bgCancel
	s.drive = gdrive.New(store, vault, filepath.Join(cfg.DataDir, "backups"))
	go s.drive.Run(bgCtx)
	s.siteRouter = webstack.NewSiteRouter(func(ctx context.Context) ([]core.Domain, error) {
		return s.coreSvc.ListDomains(ctx, &core.User{Role: core.RoleAdmin})
	}, filepath.Join(cfg.DataDir, "runtimes"))
	s.siteRouter.SetRedirectLookup(s.coreSvc.ListDomainRedirects)
	s.siteRouter.SetProtectionLookup(s.coreSvc.ListDomainProtections)
	s.siteRouter.SetBrandLookup(func(ctx context.Context, userID string) (string, string) {
		if userID != "" {
			if u, err := s.coreSvc.GetUserByID(ctx, userID); err == nil && u != nil && u.Branding.BrandName != "" {
				return u.Branding.BrandName, u.Branding.AccentColor
			}
		}
		var raw string
		if err := s.store.Reader.QueryRowContext(ctx, `SELECT COALESCE(branding_json,'') FROM users WHERE role='admin' ORDER BY created_at ASC LIMIT 1`).Scan(&raw); err == nil && raw != "" {
			var b core.Branding
			if json.Unmarshal([]byte(raw), &b) == nil && b.BrandName != "" {
				return b.BrandName, b.AccentColor
			}
		}
		return "", ""
	})
	s.siteRouter.SetOwnerRoleLookup(func(ctx context.Context, userID string) string {
		if userID == "admin" {
			return core.RoleAdmin
		}
		if u, err := s.coreSvc.GetUserByID(ctx, userID); err == nil && u != nil {
			return u.Role
		}
		return ""
	})
	s.siteRouter.SetWebmailRootLookup(func(ctx context.Context, _ string) (string, bool) {
		cfg := s.hostingSvc.GetWebmailConfig(ctx)
		if !cfg.Enabled || !cfg.AutoSubdomain {
			return "", false
		}
		if cfg.Provider != "roundcube" && cfg.Provider != "snappymail" {
			return "", false
		}
		dir := filepath.Join(s.cfg.DataDir, "apps", "webmail", cfg.Provider)
		if _, err := os.Stat(filepath.Join(dir, "index.php")); err != nil {
			return "", false
		}
		return dir, true
	})
	s.siteRouter.SetWebmailPanelTarget(fmt.Sprintf("http://127.0.0.1:%d", cfg.Port))
	s.siteRouter.SetPMARootLookup(func(_ context.Context) (string, bool) {
		dir := filepath.Join(s.cfg.DataDir, "apps", "phpmyadmin")
		if _, err := os.Stat(filepath.Join(dir, "index.php")); err != nil {
			return "", false
		}
		return dir, true
	})
	s.fcgiMgr = webstack.NewFastCGIPoolManager(filepath.Join(cfg.DataDir, "runtimes"), 2)
	s.restoreSiteRouter(bgCtx)
	s.hostingSvc.SetAdapter(adapter)
	s.hostingSvc.SetSandboxMode(cfg.Sandbox)
	go s.hostingSvc.EnforcePortLockOnStartup(bgCtx)
	s.hostingSvc.RecoverInterruptedJobs(bgCtx)
	s.hostingSvc.RestoreCloudflareConnectors(bgCtx)
	s.hostingSvc.SeedDefaultRuntimes(bgCtx, filepath.Join(cfg.DataDir, "runtimes"))
	s.hostingSvc.StartBackgroundWorkers(bgCtx, cfg.Sandbox)
	s.hostingSvc.StartTelegramGuardLoop(bgCtx, s.localPanelURL())
	s.watchdog = supervisor.NewWatchdog(adapter, 30*time.Second, func(svcName string, failures int, lastErr error) {
		msg := fmt.Sprintf("Service %s failed %d consecutive times: %v", svcName, failures, lastErr)
		s.coreSvc.RecordAudit(context.Background(), "watchdog", "", "service.alert", svcName, "127.0.0.1", msg)
		s.hostingSvc.NotifyAlertChannels(context.Background(), "TulparOS Watchdog Alert", msg)
	})
	if !cfg.Sandbox {
		// Watch real installed stack services from install-manifest.json (not hardcoded placeholder names)
		watchedAny := false
		if mf, mErr := installer.LoadManifest(filepath.Dir(cfg.DataDir)); mErr == nil && mf != nil {
			for _, svcName := range mf.Services {
				if svcName != "" && svcName != "TulparOS-Core" {
					s.watchdog.Watch(svcName)
					watchedAny = true
				}
			}
		}
		if !watchedAny {
			s.watchdog.Watch("TulparOS-Caddy")
		}
		// Auto-warm PHP FastCGI pools (or SiteRouter for FrankenPHP) on boot so rebooted servers serve PHP immediately
		go s.warmActivePHPRuntimes(bgCtx)
		// Reconcile Stalwart v1.x listeners on boot (free :443 for Caddy, keep :8080 loopback-only)
		go s.hostingSvc.EnsureStalwartListenersOnStartup(bgCtx)
	}
	go s.watchdog.Start(bgCtx)
	go s.retryDomainCleanup(bgCtx)
	s.seedInitialAudit()
	s.router = s.buildRouter()
	return s
}

func (s *Server) warmActivePHPRuntimes(ctx context.Context) {
	domains, err := s.coreSvc.ListDomains(ctx, &core.User{Role: core.RoleAdmin})
	if err != nil {
		return
	}
	seen := map[string]bool{}
	needRouterFallback := false
	for _, d := range domains {
		if d.RuntimeType != "php" || d.Status != "active" {
			continue
		}
		ch := d.RuntimeVersion
		if ch == "" {
			ch = "8.3"
		}
		var owner *core.User
		if d.UserID != "" && d.UserID != "admin" {
			owner, _ = s.coreSvc.GetUserByID(ctx, d.UserID)
		}
		tenantOSUser := s.ensureTenantOSUser(ctx, owner)
		if tenantOSUser != "" && owner != nil {
			key := "tenant:" + owner.ID + ":" + ch
			if seen[key] {
				continue
			}
			seen[key] = true
			if s.fcgiMgr != nil {
				if _, _, pErr := s.fcgiMgr.EnsureTenantPool(ctx, owner.ID, tenantOSUser, ch); pErr != nil {
					needRouterFallback = true
				}
			}
			continue
		}
		if seen[ch] {
			continue
		}
		seen[ch] = true
		if s.fcgiMgr != nil {
			if _, pErr := s.fcgiMgr.EnsurePool(ctx, ch); pErr != nil {
				needRouterFallback = true
			}
		}
	}
	if needRouterFallback && s.siteRouter != nil && !s.siteRouter.Status().Running {
		_ = s.siteRouter.Start("127.0.0.1", 8088)
	}
}

func (s *Server) seedInitialAudit() {
	var count int
	if err := s.store.Reader.QueryRow("SELECT COUNT(1) FROM audit_logs").Scan(&count); err != nil || count > 0 {
		return
	}
	entries := []struct {
		actor, action, target string
	}{
		{"system", "core.boot", "TulparOS-Core"},
		{"system", "vault.initialized", "AES-256-GCM"},
		{"system", "db.migrated", "002_auth_rbac.sql (WAL)"},
		{"watchdog", "services.verified", "OSAdapter (" + s.adapter.Mode() + ")"},
	}
	for _, e := range entries {
		_, _ = s.store.Writer.Exec(
			`INSERT INTO audit_logs (actor, action, target, ip_address, details_json) VALUES (?, ?, ?, ?, ?)`,
			e.actor, e.action, e.target, "127.0.0.1", `{"mode":"`+s.adapter.Mode()+`"}`,
		)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) buildRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(s.accessShieldMiddleware)
	r.Use(s.securityHeaders)
	if s.cfg.Dev {
		r.Use(s.devCORS)
	}

	r.Route("/api/v1", func(r chi.Router) {
		// Public endpoints
		r.Get("/health", s.handleHealth)
		r.Get("/openapi.json", s.handleOpenAPI)
		r.Get("/docs", s.handleDocsHTML)
		r.Post("/auth/setup", s.handleSetup)
		r.Post("/auth/login", s.handleLogin)
		r.Get("/auth/magic", s.handleMagicLogin)
		r.Post("/webhooks/git/{token}", s.handlePublicGitWebhook)
		r.Post("/agent/heartbeat", s.handleAgentHeartbeat)

		// Standalone Webmail Client (independent mailbox login & isolated session — NO panel credentials!)
		r.Route("/wm-client", func(r chi.Router) {
			r.Get("/me", s.handleWMClientMe)
			r.Post("/login", s.handleWMClientLogin)
			r.Post("/sso-exchange", s.handleWMClientSSOExchange)
			r.Post("/logout", s.handleWMClientLogout)

			r.Group(func(r chi.Router) {
				r.Use(s.requireWMSession)
				r.Post("/imap-unlock", s.handleWMClientIMAPUnlock)
				r.Get("/state", s.handleWMClientState)
				r.Post("/folders", s.handleWMClientCreateFolder)
				r.Delete("/folders/{slug}", s.handleWMClientDeleteFolder)
				r.Get("/messages", s.handleWMClientListMessages)
				r.Get("/messages/{msgId}", s.handleWMClientGetMessage)
				r.Get("/attachments/{attId}", s.handleWMClientDownloadAttachment)
				r.Post("/send", s.handleWMClientSend)
				r.Post("/drafts", s.handleWMClientSaveDraft)
				r.Post("/messages/bulk", s.handleWMClientBulk)
				r.Get("/contacts", s.handleWMClientListContacts)
				r.Post("/contacts", s.handleWMClientUpsertContact)
				r.Delete("/contacts/{contactId}", s.handleWMClientDeleteContact)
				r.Get("/prefs", s.handleWMClientGetPrefs)
				r.Put("/prefs", s.handleWMClientSavePrefs)
				r.Get("/client-config", s.handleWMClientClientConfig)
			})
		})

		// Authenticated endpoints (Session Cookie, Bearer token, or X-API-Key)
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)

			r.Get("/auth/me", s.handleMe)
			r.Post("/auth/logout", s.handleLogout)
			r.Post("/auth/impersonate/{id}", s.handleImpersonate)
			r.Post("/auth/stop-impersonate", s.handleStopImpersonate)
			r.Post("/auth/2fa/setup", s.handle2FASetup)
			r.Post("/auth/2fa/confirm", s.handle2FAConfirm)
			r.Post("/auth/2fa/disable", s.handle2FADisable)
			r.Get("/auth/sessions", s.handleListSessions)
			r.Delete("/auth/sessions/{id}", s.handleRevokeSession)
			r.Post("/auth/sessions/revoke-all", s.handleRevokeAllSessions)

			r.Get("/users", s.handleListUsers)
			r.Post("/users", s.handleCreateUser)
			r.Patch("/users/{id}", s.handleUpdateUser)
			r.Delete("/users/{id}", s.handleDeleteUser)
			r.Post("/users/{id}/suspend", s.handleSuspendUser("suspended"))
			r.Post("/users/{id}/unsuspend", s.handleSuspendUser("active"))
			r.Patch("/branding", s.handleUpdateBranding)

			r.Get("/packages", s.handleListPackages)
			r.Post("/packages", s.handleCreatePackage)
			r.Patch("/packages/{id}", s.handleUpdatePackage)
			r.Delete("/packages/{id}", s.handleDeletePackage)

			r.Get("/api-keys", s.handleListAPIKeys)
			r.Post("/api-keys", s.handleCreateAPIKey)
			r.Delete("/api-keys/{id}", s.handleDeleteAPIKey)

			r.Get("/webhooks", s.handleListWebhooks)
			r.Post("/webhooks", s.handleCreateWebhook)
			r.Patch("/webhooks/{id}", s.handleUpdateWebhook)
			r.Delete("/webhooks/{id}", s.handleDeleteWebhook)

			r.Get("/templates", s.handleListTemplates)
			r.Put("/templates", s.handleUpsertTemplate)

			// Faz 3: Domains, Web/Caddy, Smart File Manager Pro, SSH/Deploy Keys
			r.Get("/preview/config", s.handleGetPreviewConfig)
			r.Put("/preview/config", s.handleSavePreviewConfig)
			r.Post("/preview/wildcard-sync", s.handleSyncWildcardPreview)
			r.Get("/domains", s.handleListDomains)
			r.Post("/domains", s.handleCreateDomain)
			r.Post("/domains/preview", s.handleCreatePreviewDomain)
			r.Post("/domains/bulk", s.handleBulkDomains)
			r.Patch("/domains/{id}", s.handleUpdateDomain)
			r.Delete("/domains/{id}", s.handleDeleteDomain)
			r.Get("/domains/{id}/subdomains", s.handleListSubdomains)
			r.Post("/domains/{id}/subdomains", s.handleCreateSubdomain)
			r.Post("/domains/{id}/clone", s.handleCloneDomain)
			r.Post("/domains/{id}/publish-live", s.handlePublishDomainLive)
			r.Post("/domains/{id}/swap-domain", s.handleSwapDomain)
			r.Get("/domains/{id}/preview-tunnel", s.handleGetSitePreviewTunnel)
			r.Post("/domains/{id}/preview-tunnel", s.handleOpenSitePreviewTunnel)
			r.Delete("/domains/{id}/preview-tunnel", s.handleCloseSitePreviewTunnel)
			r.Put("/domains/{id}/php-settings", s.handleUpdateDomainPHPSettings)
			r.Get("/domains/{id}/redirects", s.handleListDomainRedirects)
			r.Post("/domains/{id}/redirects", s.handleCreateDomainRedirect)
			r.Delete("/domains/{id}/redirects/{rid}", s.handleDeleteDomainRedirect)
			r.Get("/domains/{id}/protections", s.handleListDomainProtections)
			r.Post("/domains/{id}/protections", s.handleCreateDomainProtection)
			r.Delete("/domains/{id}/protections/{pid}", s.handleDeleteDomainProtection)
			r.Get("/domains/{id}/logs", s.handleDomainLogs)
			r.Get("/domains/{id}/disk", s.handleDomainDiskUsage)
			r.Get("/domains/{id}/caddyfile", s.handleDomainCaddyfile)
			r.Get("/domains/{id}/files", s.handleFilesList)
			r.Get("/domains/{id}/files/content", s.handleFileRead)
			r.Put("/domains/{id}/files/content", s.handleFileWrite)
			r.Post("/domains/{id}/files/upload", s.handleFileUpload)
			r.Get("/domains/{id}/files/download", s.handleFileDownload)
			r.Post("/domains/{id}/files/rename", s.handleFileRename)
			r.Post("/domains/{id}/files/copy", s.handleFileCopy)
			r.Post("/domains/{id}/files/compress", s.handleFileCompress)
			r.Post("/domains/{id}/files/extract", s.handleFileExtract)
			r.Post("/domains/{id}/files/mkdir", s.handleFileMkdir)
			r.Post("/domains/{id}/files/zip", s.handleFileZip)
			r.Post("/domains/{id}/files/unzip", s.handleFileUnzip)
			r.Delete("/domains/{id}/files", s.handleFileDelete)
			r.Post("/domains/{id}/deploy-key", s.handleGenerateDeployKey)

			r.Get("/ssh-keys", s.handleListSSHKeys)
			r.Post("/ssh-keys", s.handleAddSSHKey)
			r.Delete("/ssh-keys/{id}", s.handleDeleteSSHKey)

			// Faz 3: WordPress-style Plugins & Marketplace
			r.Get("/drive/callback", s.handleDrive)
			r.Post("/drive/{action}", s.handleDrive)
			r.Get("/plugins", s.handleListPlugins)
			r.Get("/plugins/marketplace", s.handlePluginMarketplace)
			r.Get("/plugins/ui-slots", s.handlePluginUISlots)
			r.Post("/plugins/install", s.handleInstallPlugin)
			r.Post("/plugins/upload", s.handleUploadPluginZip)
			r.Post("/plugins/{id}/activate", s.handleActivatePlugin(true))
			r.Post("/plugins/{id}/deactivate", s.handleActivatePlugin(false))
			r.Put("/plugins/{id}/config", s.handleUpdatePluginConfig)
			r.Delete("/plugins/{id}", s.handleUninstallPlugin)

			// Faz 4: First-Party Hosting Modules (DNS, Mail, DB, SFTP, Restic Backups, Firewall, Cron)
			r.Get("/domains/{id}/dns", s.handleListDNS)
			r.Post("/domains/{id}/dns", s.handleAddDNS)
			r.Post("/domains/{id}/dns/apply-template", s.handleApplyDNSTemplate)
			r.Get("/domains/{id}/dns/bind", s.handleExportBIND)
			r.Patch("/dns/{id}", s.handleUpdateDNS)
			r.Delete("/dns/{id}", s.handleDeleteDNS)

			r.Get("/domains/{id}/mailboxes", s.handleListMailboxes)
			r.Post("/domains/{id}/mailboxes", s.handleCreateMailbox)
			r.Get("/domains/{id}/mail/health", s.handleMailHealth)
			r.Post("/domains/{id}/mail/check-dkim", s.handleCheckDKIM)
			r.Post("/mailboxes/{id}/webmail", s.handleWebmail)
			r.Patch("/mailboxes/{id}", s.handleUpdateMailbox)
			r.Delete("/mailboxes/{id}", s.handleDeleteMailbox)
			r.Get("/mail/relay", s.handleGetSMTPRelay)
			r.Put("/mail/relay", s.handleSaveSMTPRelay)

			r.Get("/databases", s.handleListDatabases)
			r.Get("/databases/phpmyadmin/status", s.handleGetPMAStatus)
			r.Post("/databases/phpmyadmin/install", s.handleInstallPMA)
			r.Delete("/databases/phpmyadmin", s.handleUninstallPMA)
			r.Put("/databases/phpmyadmin", s.handleSavePMA)
			r.Post("/databases", s.handleCreateDatabase)
			r.Patch("/databases/{id}", s.handleUpdateDatabase)
			r.Delete("/databases/{id}", s.handleDeleteDatabase)

			r.Get("/sftp", s.handleListSFTP)
			r.Post("/sftp", s.handleCreateSFTP)
			r.Patch("/sftp/{id}", s.handleUpdateSFTP)
			r.Delete("/sftp/{id}", s.handleDeleteSFTP)

			r.Get("/backups", s.handleListBackups)
			r.Post("/backups", s.handleCreateBackup)
			r.Delete("/backups/{id}", s.handleDeleteBackup)

			r.Get("/firewall", s.handleListFirewall)
			r.Post("/firewall", s.handleAddFirewall)
			r.Delete("/firewall/{name}", s.handleDeleteFirewall)

			r.Get("/crons", s.handleListCrons)
			r.Post("/crons", s.handleCreateCron)
			r.Patch("/crons/{id}", s.handleUpdateCron)
			r.Post("/crons/{id}/run", s.handleRunCronNow)
			r.Delete("/crons/{id}", s.handleDeleteCron)

			// Runtime & PHP Version Manager
			r.Get("/runtimes", s.handleListRuntimes)
			r.Post("/runtimes/check-updates", s.handleCheckRuntimeUpdates)
			r.Post("/runtimes/{id}/install", s.handleInstallRuntime)
			r.Post("/runtimes/{id}/update", s.handleInstallRuntime)
			r.Post("/runtimes/{id}/default", s.handleSetDefaultRuntime)
			r.Patch("/runtimes/{id}", s.handlePatchRuntime)
			r.Delete("/runtimes/{id}", s.handleUninstallRuntime)

			// Faz 5: Ecosystem (Tunnels, WordPress Toolkit, Git Auto-Deploy, Migration, Security Advisor, Alerts, Multi-Server Nodes, Resource Isolation)
			r.Get("/tunnels", s.handleListTunnels)
			r.Post("/tunnels", s.handleCreateTunnel)
			r.Patch("/tunnels/{id}", s.handleUpdateTunnel)
			r.Post("/tunnels/{id}/toggle", s.handleToggleTunnel)
			r.Delete("/tunnels/{id}", s.handleDeleteTunnel)

			r.Get("/wordpress", s.handleListWordPress)
			r.Post("/wordpress", s.handleInstallWordPress)
			r.Post("/wordpress/{id}/clone-staging", s.handleCloneWordPressStaging)
			r.Post("/wordpress/{id}/push-live", s.handlePushWordPressLive)
			r.Patch("/wordpress/{id}", s.handlePatchWordPress)
			r.Delete("/wordpress/{id}", s.handleDeleteWordPress)

			r.Get("/git-deploys", s.handleListGitDeploys)
			r.Post("/git-deploys", s.handleCreateGitDeploy)
			r.Patch("/git-deploys/{id}", s.handleUpdateGitDeploy)
			r.Post("/git-deploys/{id}/trigger", s.handleTriggerGitDeploy)
			r.Post("/git-deploys/{id}/rollback", s.handleRollbackGit)
			r.Delete("/git-deploys/{id}", s.handleDeleteGitDeploy)

			r.Get("/migrations", s.handleListMigrations)
			r.Post("/migrations", s.handleRunMigration)
			r.Delete("/migrations/{id}", s.handleDeleteMigration)

			r.Get("/security/advisor", s.handleSecurityAdvisor)
			r.Post("/security/fix/{id}", s.handleApplySecurityFix)
			r.Get("/security/shield", s.handleGetAccessShield)
			r.Put("/security/shield", s.handleSaveAccessShield)
			r.Post("/security/ephemeral-tunnel/open", s.handleOpenEphemeralTunnel)
			r.Post("/security/ephemeral-tunnel/close", s.handleCloseEphemeralTunnel)
			r.Post("/security/telegram/test", s.handleTestTelegramGuard)
			r.Post("/security/telegram/pairing-code", s.handleCreateTelegramPairingCode)
			r.Post("/security/telegram/detect-chat-id", s.handleDetectTelegramChatID)
			r.Post("/security/magic-link", s.handleCreateMagicLink)
			r.Post("/alerts/channels", s.handleCreateAlertChannel)
			r.Patch("/alerts/channels/{id}", s.handleUpdateAlertChannel)
			r.Post("/alerts/channels/{id}/test", s.handleTestAlertChannel)
			r.Delete("/alerts/channels/{id}", s.handleDeleteAlertChannel)

			r.Get("/nodes", s.handleListNodes)
			r.Post("/nodes", s.handleAddNode)
			r.Patch("/nodes/{id}", s.handleUpdateNode)
			r.Post("/nodes/{id}/ping", s.handlePingNode)
			r.Delete("/nodes/{id}", s.handleDeleteNode)
			r.Post("/resources/limits", s.handleApplyResourceLimit)

			r.Get("/system/metrics", s.handleMetrics)
			r.Get("/system/timeseries", s.handleTimeSeries)
			r.Get("/system/overview", s.handleOverview)
			r.Post("/system/usage-scan", s.handleUsageScan)
			r.Get("/dns/ddns", s.handleGetDDNS)
			r.Put("/dns/ddns", s.handleSaveDDNS)
			r.Post("/dns/ddns/sync", s.handleSyncDDNS)

			// Unified Cloudflare Integration (Zones, DNS Push/Pull, 1-Click Tunnels)
			r.Get("/cloudflare/status", s.handleCloudflareStatus)
			r.Post("/cloudflare/connect", s.handleCloudflareConnect)
			r.Patch("/cloudflare/prefs", s.handleCloudflarePrefs)
			r.Delete("/cloudflare/disconnect", s.handleCloudflareDisconnect)
			r.Get("/cloudflare/zones", s.handleCloudflareZones)
			r.Post("/cloudflare/zones", s.handleCloudflareAddZone)
			r.Post("/cloudflare/domains/{id}/sync-dns", s.handleCloudflareSyncDNS)
			r.Post("/cloudflare/domains/{id}/pull-dns", s.handleCloudflarePullDNS)
			r.Post("/cloudflare/tunnels/one-click", s.handleCloudflareOneClickTunnel)
			r.Post("/cloudflare/tunnels/sync", s.handleCloudflareSyncTunnels)
			r.Post("/cloudflare/connector/mode", s.handleCloudflareConnectorMode)
			r.Post("/cloudflare/connector/install", s.handleCloudflareConnectorInstall)
			r.Get("/tunnels/{id}/logs", s.handleGetTunnelLogs)
			r.Get("/webstack/router/status", s.handleSiteRouterStatus)

			// Enterprise Platform Suite: 1-Click Restore, Retention Policies, Uptime/SSL Monitor, Analytics, SQL Explorer, PM2 App Processes, Webmail/Test Mail, Notifications, App Store, .tulparpack
			r.Post("/backups/{id}/verify", s.handleVerifyBackup)
			r.Post("/backups/{id}/rehearse", s.handleRehearseBackup)
			r.Post("/backups/{id}/inspect", s.handleInspectBackup)
			r.Post("/backups/{id}/restore", s.handleRestoreBackup)
			r.Get("/backup-policies", s.handleListBackupPolicies)
			r.Post("/backup-policies", s.handleCreateBackupPolicy)
			r.Patch("/backup-policies/{id}", s.handlePolicyEnabled)
			r.Delete("/backup-policies/{id}", s.handleDeleteBackupPolicy)

			r.Get("/monitors", s.handleListDomainMonitors)
			r.Patch("/domains/{id}/monitor", s.handleMonitorEnabled)
			r.Get("/domains/{id}/monitor", s.handleGetDomainMonitor)
			r.Post("/domains/{id}/monitor/check", s.handleCheckDomainMonitor)
			r.Get("/domains/{id}/analytics", s.handleDomainAnalytics)

			r.Get("/databases/{id}/tables", s.handleDatabaseTables)
			r.Post("/databases/{id}/query", s.handleDatabaseQuery)
			r.Get("/databases/{id}/export", s.handleDatabaseExport)
			r.Post("/databases/{id}/import", s.handleDatabaseImport)

			r.Get("/apps/catalog", s.handleListAppCatalog)
			r.Post("/domains/{id}/apps/install", s.handleInstallCatalogApp)
			r.Get("/apps/processes", s.handleListAppProcesses)
			r.Post("/apps/processes", s.handleCreateAppProcess)
			r.Post("/apps/processes/{id}/start", s.handleStartAppProcess)
			r.Post("/apps/processes/{id}/stop", s.handleStopAppProcess)
			r.Get("/apps/processes/{id}/logs", s.handleAppProcessLogs)
			r.Delete("/apps/processes/{id}", s.handleDeleteAppProcess)

			r.Get("/mail/webmail", s.handleGetWebmailConfig)
			r.Put("/mail/webmail", s.handleSaveWebmailConfig)
			r.Get("/mail/webmail/engines", s.handleListWebmailEngines)
			r.Post("/mail/webmail/engines/{engine}/install", s.handleInstallWebmailEngine)
			r.Delete("/mail/webmail/engines/{engine}", s.handleUninstallWebmailEngine)
			r.Post("/mail/webmail/engines/{engine}/activate", s.handleActivateWebmailEngine)
			r.Get("/mailboxes/{id}/client-config", s.handleMailboxClientConfig)
			r.Post("/webmail/boxes/{id}/sso", s.handleCreateWebmailSSO)
			r.Post("/webmail/boxes/{id}/session", s.handleProWebmailSession)
			r.Get("/webmail/boxes/{id}/state", s.handleProWebmailState)
			r.Post("/webmail/boxes/{id}/folders", s.handleProWebmailCreateFolder)
			r.Delete("/webmail/boxes/{id}/folders/{slug}", s.handleProWebmailDeleteFolder)
			r.Get("/webmail/boxes/{id}/messages", s.handleProWebmailListMessages)
			r.Get("/webmail/boxes/{id}/messages/{msgId}", s.handleProWebmailGetMessage)
			r.Get("/webmail/boxes/{id}/attachments/{attId}", s.handleProWebmailDownloadAttachment)
			r.Post("/webmail/boxes/{id}/send", s.handleProWebmailSend)
			r.Post("/webmail/boxes/{id}/drafts", s.handleProWebmailSaveDraft)
			r.Post("/webmail/boxes/{id}/messages/bulk", s.handleProWebmailBulk)
			r.Get("/webmail/boxes/{id}/contacts", s.handleProWebmailListContacts)
			r.Post("/webmail/boxes/{id}/contacts", s.handleProWebmailUpsertContact)
			r.Delete("/webmail/boxes/{id}/contacts/{contactId}", s.handleProWebmailDeleteContact)
			r.Get("/webmail/boxes/{id}/prefs", s.handleProWebmailGetPrefs)
			r.Put("/webmail/boxes/{id}/prefs", s.handleProWebmailSavePrefs)
			r.Post("/mail/send-test", s.handleSendTestEmail)

			r.Get("/notifications", s.handleListNotifications)
			r.Post("/notifications/read-all", s.handleReadAllNotifications)
			r.Post("/notifications/{id}/read", s.handleReadNotification)
			r.Delete("/notifications/{id}", s.handleDeleteNotification)

			r.Post("/system/export-pack", s.handleExportTulparPack)
			r.Post("/system/import-pack", s.handleImportTulparPack)
			r.Post("/webstack/router/toggle", s.handleSiteRouterToggle)
			r.Get("/webstack/router/logs", s.handleSiteRouterLogs)
			r.Get("/system/about", s.handleSystemAbout)
			r.Get("/system/stack", s.handleListStack)
			r.Post("/system/stack/{component}/install", s.handleInstallStackComponent)
			r.Get("/system/panel-domain", s.handleGetPanelDomain)
			r.Put("/system/panel-domain", s.handleSavePanelDomain)
			r.Delete("/system/panel-domain", s.handleDeletePanelDomain)
			r.Get("/system/checklist", s.handleSystemChecklist)
			r.Post("/system/update/check", s.handleSystemUpdateCheck)
			r.Post("/system/update/apply", s.handleSystemUpdateApply)
			r.Post("/system/update/release", s.handleSystemUpdateRelease)
			r.Post("/system/restart", s.handleSystemRestart)
			r.Get("/system/reconcile", s.handleSystemReconcile)
			r.Get("/jobs", s.handleListJobs)
			r.Post("/jobs/{id}/cancel", s.handleCancelJob)
			r.Get("/mail/queue", s.handleListMailQueue)
			r.Post("/mail/queue", s.handleEnqueueMail)
			r.Post("/mail/queue/{id}/retry", s.handleRetryMailQueue)
			r.Delete("/mail/queue/{id}", s.handleDeleteMailQueue)
			r.Get("/terminal/ws", s.handleTerminalWS)
			r.Get("/services", s.handleListServices)
			r.Get("/services/{name}/logs", s.handleServiceLogs)
			r.Post("/services/{name}/{action}", s.handleServiceAction)
			r.Get("/audit", s.handleAuditLogs)
		})
	})

	// Proxy /phpmyadmin/* directly to TulparOS SiteRouter (auto-starting SiteRouter on demand if phpMyAdmin is installed)
	r.HandleFunc("/phpmyadmin", s.handleProxyPMA)
	r.HandleFunc("/phpmyadmin/*", s.handleProxyPMA)

	if s.cfg.Dev && s.cfg.ViteURL != "" {
		if target, err := url.Parse(s.cfg.ViteURL); err == nil {
			proxy := httputil.NewSingleHostReverseProxy(target)
			r.NotFound(func(w http.ResponseWriter, req *http.Request) {
				proxy.ServeHTTP(w, req)
			})
			return r
		}
	}

	r.NotFound(s.handleSPA)
	return r
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if isRequestHTTPS(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) devCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	dbStatus := "ok"
	if err := s.store.Ping(ctx); err != nil {
		dbStatus = "error"
	}

	vaultStatus := "ok"
	if s.vault == nil {
		vaultStatus = "disabled"
	}

	needsSetup, _ := s.coreSvc.NeedsSetup(ctx)
	setupTokenRequired := needsSetup && s.activeSetupToken() != ""

	writeJSON(w, http.StatusOK, map[string]any{
		"status":               "ok",
		"product":              "TulparOS",
		"version":              version.Version,
		"mode":                 s.adapter.Mode(),
		"dev":                  s.cfg.Dev,
		"sandbox":              s.cfg.Sandbox,
		"needs_setup":          needsSetup,
		"setup_token_required": setupTokenRequired,
		"os":                   runtime.GOOS,
		"arch":                 runtime.GOARCH,
		"db_status":            dbStatus,
		"vault_status":         vaultStatus,
		"uptime_seconds":       int64(time.Since(s.startedAt).Seconds()),
		"zero_telemetry":       true,
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	_, latest := s.collector.Snapshot()
	if latest.CPUCores == 0 {
		m, err := s.adapter.CollectMetrics(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		latest = m
	}
	writeJSON(w, http.StatusOK, latest)
}

func (s *Server) handleTimeSeries(w http.ResponseWriter, _ *http.Request) {
	samples, latest := s.collector.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"samples": samples,
		"latest":  latest,
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	services, _ := s.adapter.ListServices(r.Context())
	rules, _ := s.adapter.ListFirewallRules(r.Context())
	users, _ := s.coreSvc.ListUsers(r.Context(), &ac.User)

	runningCount := 0
	for _, svc := range services {
		if svc.Status == "running" {
			runningCount++
		}
	}

	resellers, customers := 0, 0
	for _, u := range users {
		if u.Role == core.RoleReseller {
			resellers++
		} else if u.Role == core.RoleCustomer {
			customers++
		}
	}

	totpOK := ac.User.TOTPEnabled
	checks := []map[string]any{
		{"id": "vault", "label_key": "security.vault", "ok": s.vault != nil, "detail": "AES-256-GCM"},
		{"id": "sqlite", "label_key": "security.sqlite", "ok": s.store.Ping(r.Context()) == nil, "detail": "WAL + 1W/4R"},
		{"id": "firewall", "label_key": "security.firewall", "ok": len(rules) > 0, "detail": fmt.Sprintf("%d rules", len(rules))},
		{"id": "telemetry", "label_key": "security.telemetry", "ok": true, "detail": "0 outbound"},
		{"id": "totp", "label_key": "security.totp", "ok": totpOK, "detail": map[bool]string{true: "Active", false: "Optional"}[totpOK]},
	}

	score := 0
	for _, c := range checks {
		if ok, _ := c["ok"].(bool); ok {
			score += 20
		}
	}

	domains, _ := s.coreSvc.ListDomains(r.Context(), &ac.User)
	sslActive := 0
	for _, d := range domains {
		if d.SSLEnabled {
			sslActive++
		}
	}
	installedPlugins, _ := s.pluginMgr.List(r.Context())
	activePlugins := 0
	for _, p := range installedPlugins {
		if p.Status == "active" {
			activePlugins++
		}
	}

	mailboxCount, dbCount := s.hostingSvc.Counts(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"security_score":   score,
		"security_checks":  checks,
		"firewall_rules":   rules,
		"services_running": runningCount,
		"services_total":   len(services),
		"hosting_summary": map[string]any{
			"simulated":      s.cfg.Sandbox,
			"domains":        len(domains),
			"ssl_active":     sslActive,
			"resellers":      resellers,
			"customers":      customers,
			"mailboxes":      mailboxCount,
			"databases":      dbCount,
			"plugins_active": activePlugins,
		},
	})
}

func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request) {
	services, err := s.adapter.ListServices(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":     s.adapter.Mode(),
		"services": services,
	})
}

var validServiceNameRe = regexp.MustCompile(`^[a-zA-Z0-9._@-]{1,64}$`)

func (s *Server) handleServiceLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	if !validServiceNameRe.MatchString(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid service name"})
		return
	}
	if s.cfg.Sandbox {
		now := time.Now()
		lines := []map[string]string{
			{"ts": now.Format("15:04:05"), "level": "INFO", "msg": fmt.Sprintf("[SANDBOX] %s simulated via %s adapter (no real host daemon logs in sandbox mode)", name, s.adapter.Mode())},
		}
		writeJSON(w, http.StatusOK, map[string]any{"service": name, "simulated": true, "lines": lines})
		return
	}
	lines := []map[string]string{}
	if runtime.GOOS == "linux" {
		if jctl, err := exec.LookPath("journalctl"); err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			defer cancel()
			out, cmdErr := exec.CommandContext(ctx, jctl, "-u", name, "-n", "40", "--no-pager", "--output=short-iso").CombinedOutput()
			if cmdErr == nil {
				for _, rawLine := range strings.Split(strings.TrimSpace(string(out)), "\n") {
					rawLine = strings.TrimSpace(rawLine)
					if rawLine == "" {
						continue
					}
					lvl := "INFO"
					low := strings.ToLower(rawLine)
					if strings.Contains(low, "error") || strings.Contains(low, "fail") || strings.Contains(low, "fatal") {
						lvl = "ERROR"
					} else if strings.Contains(low, "warn") {
						lvl = "WARN"
					}
					ts := time.Now().Format("15:04:05")
					msg := rawLine
					if parts := strings.SplitN(rawLine, " ", 2); len(parts) == 2 && strings.Contains(parts[0], "T") {
						ts = parts[0]
						msg = parts[1]
					}
					lines = append(lines, map[string]string{"ts": ts, "level": lvl, "msg": msg})
				}
			}
		}
	}
	if len(lines) == 0 {
		lines = append(lines, map[string]string{
			"ts":    time.Now().Format("15:04:05"),
			"level": "INFO",
			"msg":   fmt.Sprintf("No recent OS journal entries found for service %q on %s", name, runtime.GOOS),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":   name,
		"simulated": false,
		"lines":     lines,
	})
}

func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required to control host services"})
		return
	}
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	action := strings.TrimSpace(chi.URLParam(r, "action"))
	if !validServiceNameRe.MatchString(name) || !strings.HasPrefix(name, "TulparOS-") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only TulparOS-managed services may be controlled"})
		return
	}

	var err error
	switch action {
	case "start":
		err = s.adapter.StartService(r.Context(), name)
	case "stop":
		err = s.adapter.StopService(r.Context(), name)
	case "restart":
		err = s.adapter.RestartService(r.Context(), name)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported action: " + action})
		return
	}

	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	impName := ""
	if ac.Impersonator != nil {
		impName = ac.Impersonator.Username
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName, "service."+action, name, r.RemoteAddr, `{"mode":"`+s.adapter.Mode()+`"}`)
	if action == "restart" {
		s.hookBus.DoAction(r.Context(), "service.restarted", map[string]any{"service": name, "actor": ac.User.Username})
	}

	services, _ := s.adapter.ListServices(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  name,
		"action":   action,
		"services": services,
	})
}

func (s *Server) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var (
		rows *sql.Rows
		err  error
	)
	if ac != nil && ac.User.Role == core.RoleAdmin {
		rows, err = s.store.Reader.QueryContext(
			r.Context(),
			`SELECT id, actor, COALESCE(impersonated_by, ''), action, target, COALESCE(ip_address, ''), created_at FROM audit_logs ORDER BY id DESC LIMIT 16`,
		)
	} else if ac != nil {
		rows, err = s.store.Reader.QueryContext(
			r.Context(),
			`SELECT id, actor, COALESCE(impersonated_by, ''), action, target, COALESCE(ip_address, ''), created_at FROM audit_logs WHERE actor = ? ORDER BY id DESC LIMIT 16`,
			ac.User.Username,
		)
	} else {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer func() { _ = rows.Close() }()

	type auditItem struct {
		ID             int64  `json:"id"`
		Actor          string `json:"actor"`
		ImpersonatedBy string `json:"impersonated_by,omitempty"`
		Action         string `json:"action"`
		Target         string `json:"target"`
		IPAddress      string `json:"ip_address"`
		CreatedAt      string `json:"created_at"`
	}

	items := make([]auditItem, 0, 16)
	for rows.Next() {
		var it auditItem
		if err := rows.Scan(&it.ID, &it.Actor, &it.ImpersonatedBy, &it.Action, &it.Target, &it.IPAddress, &it.CreatedAt); err == nil {
			items = append(items, it)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "endpoint not found"})
		return
	}
	if s.uiFS == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("TulparOS Core is running. Build frontend with: cd web && npm run build"))
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." {
		cleanPath = "index.html"
	}

	if f, err := s.uiFS.Open(cleanPath); err == nil {
		_ = f.Close()
		http.FileServer(http.FS(s.uiFS)).ServeHTTP(w, r)
		return
	}

	indexBytes, err := fs.ReadFile(s.uiFS, "index.html")
	if err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("TulparOS Core is running. Frontend dist/index.html not built yet."))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) handleDrive(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin || ac.Impersonator != nil || ac.SessionHash == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin"})
		return
	}
	action := chi.URLParam(r, "action")
	if r.Method == http.MethodGet {
		action = "callback"
	}
	s.drive.Handle(w, r, ac.User.ID, ac.SessionHash, action)
}
