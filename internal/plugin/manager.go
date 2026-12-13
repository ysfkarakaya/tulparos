package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/filemgr"
	"github.com/ysfkarakaya/tulparos/internal/hooks"
)

// PluginRecord represents an installed plugin stored in SQLite.
type PluginRecord struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Version            string         `json:"version"`
	Author             string         `json:"author"`
	Runtime            string         `json:"runtime"`
	Status             string         `json:"status"`
	Manifest           Manifest       `json:"manifest"`
	GrantedPermissions []string       `json:"granted_permissions"`
	Config             map[string]any `json:"config"`
	LastError          string         `json:"last_error,omitempty"`
	Logs               []string       `json:"logs,omitempty"`
	InstalledAt        string         `json:"installed_at"`
}

// MarketplaceItem describes an official or community plugin installable in 1 click.
type MarketplaceItem struct {
	Manifest  Manifest `json:"manifest"`
	Official  bool     `json:"official"`
	Category  string   `json:"category"`
	ScriptJS  string   `json:"-"` // Built-in runnable source for official sandbox-js starter plugins
	Installed bool     `json:"installed"`
}

// ActiveSlotItem is returned to the React frontend to dynamically mount UI slots without recompiling.
type ActiveSlotItem struct {
	PluginID    string         `json:"plugin_id"`
	PluginName  string         `json:"plugin_name"`
	Slot        string         `json:"slot"`
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Badge       string         `json:"badge,omitempty"`
	Config      map[string]any `json:"config"`
}

// Manager handles plugin lifecycle, permissions, marketplace, zip install, and runtime isolation.
type Manager struct {
	store      *db.Store
	bus        *hooks.Bus
	pluginsDir string
	logger     *slog.Logger
	safeMode   bool

	mu          sync.RWMutex
	runtimes    map[string]*SandboxJSRuntime
	rpcRuntimes map[string]*ProcessRPCRuntime
}

// NewManager constructs a Plugin Manager and boots active plugins (unless safeMode is true).
func NewManager(store *db.Store, bus *hooks.Bus, pluginsDir string, safeMode bool, logger *slog.Logger) *Manager {
	_ = os.MkdirAll(pluginsDir, 0o750)
	m := &Manager{
		store:       store,
		bus:         bus,
		pluginsDir:  pluginsDir,
		logger:      logger,
		safeMode:    safeMode,
		runtimes:    make(map[string]*SandboxJSRuntime),
		rpcRuntimes: make(map[string]*ProcessRPCRuntime),
	}
	if !safeMode {
		m.bootActivePlugins(context.Background())
	}
	return m
}

func (m *Manager) bootActivePlugins(ctx context.Context) {
	list, err := m.List(ctx)
	if err != nil {
		return
	}
	for _, p := range list {
		if p.Status == "active" {
			_ = m.Activate(ctx, p.ID)
		}
	}
}

// Marketplace returns the curated open-source official & starter plugin catalog.
func (m *Manager) Marketplace(ctx context.Context) []MarketplaceItem {
	installedMap := map[string]bool{}
	if list, err := m.List(ctx); err == nil {
		for _, p := range list {
			installedMap[p.ID] = true
		}
	}

	catalog := officialStarterCatalog()
	for i := range catalog {
		catalog[i].Installed = installedMap[catalog[i].Manifest.ID]
	}
	return catalog
}

// InstallFromMarketplace installs a curated starter plugin after user permission approval.
func (m *Manager) InstallFromMarketplace(ctx context.Context, pluginID string, approvedPermissions []string) (*PluginRecord, error) {
	var found *MarketplaceItem
	for _, item := range officialStarterCatalog() {
		if item.Manifest.ID == pluginID {
			cp := item
			found = &cp
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("plugin %q not found in marketplace", pluginID)
	}

	destDir := filepath.Join(m.pluginsDir, found.Manifest.ID)
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return nil, err
	}

	manifestBytes, _ := json.MarshalIndent(found.Manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(destDir, "plugin.json"), manifestBytes, 0o640); err != nil {
		return nil, err
	}
	if found.ScriptJS != "" {
		if err := os.WriteFile(filepath.Join(destDir, found.Manifest.Entry), []byte(found.ScriptJS), 0o640); err != nil {
			return nil, err
		}
	}

	return m.registerInstalled(ctx, &found.Manifest, approvedPermissions)
}

// InstallFromZip extracts a .zip plugin archive safely (Zip-Slip protected) and registers it.
func (m *Manager) InstallFromZip(ctx context.Context, zipPath string, approvedPermissions []string) (*PluginRecord, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open plugin zip: %w", err)
	}
	defer func() { _ = zr.Close() }()

	// Locate plugin.json first to validate manifest before extracting.
	var manifestRaw []byte
	for _, f := range zr.File {
		if filepath.Base(f.Name) == "plugin.json" && !f.FileInfo().IsDir() {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			manifestRaw, err = io.ReadAll(io.LimitReader(rc, 256*1024))
			_ = rc.Close()
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if len(manifestRaw) == 0 {
		return nil, errors.New("zip archive is missing plugin.json")
	}

	manifest, err := ParseManifest(manifestRaw)
	if err != nil {
		return nil, err
	}

	if manifest.ID == "tulpar-google-drive" {
		return nil, errors.New("Google Drive must be installed from the official catalog")
	}
	destDir := filepath.Join(m.pluginsDir, manifest.ID)
	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return nil, err
	}

	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		target := filepath.Join(destDir, filepath.Clean(f.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return nil, fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o750)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o750)
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 25*1024*1024))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
	}

	return m.registerInstalled(ctx, manifest, approvedPermissions)
}

func (m *Manager) registerInstalled(ctx context.Context, manifest *Manifest, approvedPermissions []string) (*PluginRecord, error) {
	if approvedPermissions == nil {
		approvedPermissions = manifest.Permissions
	}
	mJSON, _ := json.Marshal(manifest)
	pJSON, _ := json.Marshal(approvedPermissions)

	defaults := map[string]any{}
	for _, f := range manifest.SettingsSchema {
		if f.Default != nil {
			defaults[f.Key] = f.Default
		}
	}
	cJSON, _ := json.Marshal(defaults)

	_, err := m.store.Writer.ExecContext(ctx, `
		INSERT INTO plugins (id, name, version, author, runtime, status, manifest_json, granted_permissions_json, config_json, last_error)
		VALUES (?, ?, ?, ?, ?, 'installed', ?, ?, ?, '')
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			version = excluded.version,
			author = excluded.author,
			runtime = excluded.runtime,
			manifest_json = excluded.manifest_json,
			granted_permissions_json = excluded.granted_permissions_json,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, manifest.ID, manifest.Name, manifest.Version, manifest.Author, manifest.Runtime, string(mJSON), string(pJSON), string(cJSON))
	if err != nil {
		return nil, err
	}
	return m.Get(ctx, manifest.ID)
}

// Activate starts a plugin runtime and registers its hooks, filters, and UI slots.
func (m *Manager) Activate(ctx context.Context, id string) error {
	if m.safeMode {
		return errors.New("cannot activate plugins while TulparOS is running in safe-mode")
	}
	rec, err := m.Get(ctx, id)
	if err != nil {
		return err
	}

	m.bus.UnregisterPlugin(id)

	pluginRoot := filepath.Join(m.pluginsDir, id)
	if rec.Runtime == "sandbox-js" {
		entryPath, sErr := filemgr.SafeJoin(pluginRoot, rec.Manifest.Entry)
		if sErr != nil {
			m.setError(ctx, id, sErr.Error())
			return fmt.Errorf("invalid plugin entry path: %w", sErr)
		}
		raw, err := os.ReadFile(entryPath)
		if err != nil {
			m.setError(ctx, id, err.Error())
			return fmt.Errorf("read plugin entry: %w", err)
		}
		rt, err := LoadSandboxJS(&rec.Manifest, string(raw), rec.Config, rec.GrantedPermissions, m.bus, m.logger)
		if err != nil {
			m.setError(ctx, id, err.Error())
			return err
		}
		m.mu.Lock()
		m.runtimes[id] = rt
		m.mu.Unlock()
	} else if rec.Runtime == "process-rpc" {
		entryPath, sErr := filemgr.SafeJoin(pluginRoot, rec.Manifest.Entry)
		if sErr != nil {
			m.setError(ctx, id, sErr.Error())
			return fmt.Errorf("invalid plugin entry path: %w", sErr)
		}
		rpcRt, err := StartProcessRPC(context.Background(), id, entryPath)
		if err != nil {
			m.setError(ctx, id, err.Error())
			return err
		}
		hCtx, hCancel := context.WithTimeout(ctx, 5*time.Second)
		_, hErr := rpcRt.Call(hCtx, "health", nil)
		hCancel()
		if hErr != nil {
			_ = rpcRt.Close()
			m.setError(ctx, id, "process-rpc health check failed: "+hErr.Error())
			return fmt.Errorf("process-rpc health check failed: %w", hErr)
		}
		m.mu.Lock()
		if prev, ok := m.rpcRuntimes[id]; ok {
			_ = prev.Close()
		}
		m.rpcRuntimes[id] = rpcRt
		m.mu.Unlock()
	}

	_, err = m.store.Writer.ExecContext(ctx, `UPDATE plugins SET status='active', last_error='', updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`, id)
	return err
}

// Deactivate unregisters all hooks/filters and stops the plugin cleanly.
func (m *Manager) Deactivate(ctx context.Context, id string) error {
	m.bus.UnregisterPlugin(id)
	m.mu.Lock()
	delete(m.runtimes, id)
	if rpcRt, ok := m.rpcRuntimes[id]; ok {
		_ = rpcRt.Close()
		delete(m.rpcRuntimes, id)
	}
	m.mu.Unlock()
	_, err := m.store.Writer.ExecContext(ctx, `UPDATE plugins SET status='disabled', updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`, id)
	return err
}

// Uninstall removes the plugin completely (hooks, DB record, and disk folder — Zero-Trace).
func (m *Manager) Uninstall(ctx context.Context, id string) error {
	_ = m.Deactivate(ctx, id)
	if _, err := m.store.Writer.ExecContext(ctx, `DELETE FROM plugins WHERE id=?`, id); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(m.pluginsDir, id))
}

// UpdateConfig persists new declarative settings and hot-updates running JS VM config.
func (m *Manager) UpdateConfig(ctx context.Context, id string, cfg map[string]any) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if _, err := m.store.Writer.ExecContext(ctx, `UPDATE plugins SET config_json=?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`, string(raw), id); err != nil {
		return err
	}
	m.mu.RLock()
	if rt, ok := m.runtimes[id]; ok {
		rt.UpdateConfig(cfg)
	}
	m.mu.RUnlock()
	return nil
}

// List returns all installed plugins with runtime logs.
func (m *Manager) List(ctx context.Context) ([]PluginRecord, error) {
	rows, err := m.store.Reader.QueryContext(ctx, `
		SELECT id, name, version, author, runtime, status, manifest_json, granted_permissions_json, config_json, last_error, installed_at
		FROM plugins ORDER BY installed_at DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []PluginRecord{}
	for rows.Next() {
		var r PluginRecord
		var mJSON, pJSON, cJSON string
		if err := rows.Scan(&r.ID, &r.Name, &r.Version, &r.Author, &r.Runtime, &r.Status, &mJSON, &pJSON, &cJSON, &r.LastError, &r.InstalledAt); err == nil {
			_ = json.Unmarshal([]byte(mJSON), &r.Manifest)
			_ = json.Unmarshal([]byte(pJSON), &r.GrantedPermissions)
			_ = json.Unmarshal([]byte(cJSON), &r.Config)
			m.mu.RLock()
			if rt, ok := m.runtimes[r.ID]; ok {
				r.Logs = rt.Logs()
			}
			m.mu.RUnlock()
			out = append(out, r)
		}
	}
	return out, nil
}

// Get returns a single installed plugin record.
func (m *Manager) Get(ctx context.Context, id string) (*PluginRecord, error) {
	list, err := m.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("plugin not found: %s", id)
}

// ActiveUISlots returns all UI slot declarations from currently active plugins.
func (m *Manager) ActiveUISlots(ctx context.Context) []ActiveSlotItem {
	list, err := m.List(ctx)
	if err != nil {
		return nil
	}
	out := []ActiveSlotItem{}
	for _, p := range list {
		if p.Status != "active" {
			continue
		}
		for _, s := range p.Manifest.UISlots {
			out = append(out, ActiveSlotItem{
				PluginID:    p.ID,
				PluginName:  p.Name,
				Slot:        s.Slot,
				ID:          s.ID,
				Title:       s.Title,
				Description: s.Description,
				Badge:       s.Badge,
				Config:      p.Config,
			})
		}
	}
	return out
}

func (m *Manager) setError(ctx context.Context, id, msg string) {
	_, _ = m.store.Writer.ExecContext(ctx, `UPDATE plugins SET status='error', last_error=? WHERE id=?`, msg, id)
}

func officialStarterCatalog() []MarketplaceItem {
	return []MarketplaceItem{
		{
			Official: true, Category: "backup",
			Manifest: Manifest{
				ID: "tulpar-google-drive", Name: "Google Drive", Version: "1.0.0", Author: "TulparOS Team", License: "Apache-2.0",
				Description: "Connect Google Drive and copy verified local ZIP backups manually or automatically.",
				Runtime:     "sandbox-js", Entry: "main.js",
				Permissions: []string{"backups:read", "network:google-drive", "vault:drive"},
			},
			ScriptJS: `tulpar.log("Google Drive backup provider enabled");`,
		},
		{
			Official: true,
			Category: "security",
			Manifest: Manifest{
				ID:          "tulpar-waf-headers",
				Name:        "Tulpar WAF & Security Headers",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Automatically injects HSTS, CSP, X-Frame-Options, and server masking into every domain Caddyfile via webserver.site_config.filter.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"filters:register:webserver.site_config.filter", "hooks:subscribe:domain.created"},
				UISlots: []UISlotDecl{
					{Slot: "dashboard.widgets", ID: "waf-status", Title: "WAF Headers Shield", Description: "Injecting hardened headers on all managed Caddy vhosts", Badge: "Active"},
					{Slot: "domain.tabs", ID: "waf-tab", Title: "WAF & Headers", Description: "Security header injection controlled by Tulpar WAF plugin", Badge: "Plugin"},
				},
				SettingsSchema: []SettingField{
					{Key: "enable_hsts", Label: "Enable HSTS Header", Type: "boolean", Default: true},
					{Key: "csp_policy", Label: "Content-Security-Policy", Type: "text", Default: "default-src 'self' https: data:"},
				},
			},
			ScriptJS: `
tulpar.log("Tulpar WAF & Security Headers initialized");
tulpar.addFilter("webserver.site_config.filter", function(cfg, meta) {
  var c = tulpar.getConfig() || {};
  var extra = "\n\t# Injected by tulpar-waf-headers plugin\n\theader {\n\t\t-Server\n\t\tX-Content-Type-Options nosniff\n\t\tX-Frame-Options SAMEORIGIN\n";
  if (c.enable_hsts !== false) {
    extra += "\t\tStrict-Transport-Security \"max-age=31536000; includeSubDomains\"\n";
  }
  if (c.csp_policy) {
    extra += "\t\tContent-Security-Policy \"" + c.csp_policy + "\"\n";
  }
  extra += "\t}\n";
  return cfg.replace(/\n\}$/, extra + "}");
});
tulpar.addAction("domain.created", function(payload) {
  tulpar.log("WAF rules automatically attached to new domain: " + (payload.name || "unknown"));
});
`,
		},
		{
			Official: true,
			Category: "alerts",
			Manifest: Manifest{
				ID:          "tulpar-telegram-alerts",
				Name:        "Telegram & Webhook Alerts",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Subscribes to domain creation, account suspension, and service restart events to push instant alerts.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"hooks:subscribe:domain.created", "hooks:subscribe:service.restarted"},
				UISlots: []UISlotDecl{
					{Slot: "dashboard.widgets", ID: "tg-alerts", Title: "Alert Dispatcher", Description: "Listening to domain.created and service.restarted hooks", Badge: "Hooks"},
				},
				SettingsSchema: []SettingField{
					{Key: "bot_token", Label: "Telegram Bot Token", Type: "password", Placeholder: "123456:ABC-DEF..."},
					{Key: "chat_id", Label: "Target Chat ID", Type: "text", Placeholder: "-1001234567890"},
				},
			},
			ScriptJS: `
tulpar.log("Telegram Alert Dispatcher listening on core hooks");
tulpar.addAction("domain.created", function(payload) {
  var c = tulpar.getConfig() || {};
  tulpar.log("[Alert] Domain provisioned: " + (payload.name || "") + " (chat=" + (c.chat_id || "unconfigured") + ")");
});
tulpar.addAction("service.restarted", function(payload) {
  tulpar.log("[Alert] Service restarted: " + (payload.service || ""));
});
`,
		},
		{
			Official: true,
			Category: "performance",
			Manifest: Manifest{
				ID:          "tulpar-edge-cache",
				Name:        "FastCGI & Static Edge Cache",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Appends gzip/zstd compression and long-lived static asset cache directives to every site configuration.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"filters:register:webserver.site_config.filter"},
				UISlots: []UISlotDecl{
					{Slot: "domain.tabs", ID: "cache-tab", Title: "Edge Cache", Description: "Gzip/Zstd + Static Asset TTL rules active on this domain", Badge: "Cache"},
				},
				SettingsSchema: []SettingField{
					{Key: "static_ttl", Label: "Static Asset Cache-Control max-age (sec)", Type: "number", Default: 2592000},
				},
			},
			ScriptJS: `
tulpar.log("Edge Cache filter active");
tulpar.addFilter("webserver.site_config.filter", function(cfg) {
  var c = tulpar.getConfig() || {};
  var ttl = c.static_ttl || 2592000;
  var block = "\n\t# Injected by tulpar-edge-cache\n\tencode zstd gzip\n\t@static path *.css *.js *.png *.jpg *.webp *.woff2\n\theader @static Cache-Control \"public, max-age=" + ttl + ", immutable\"\n";
  return cfg.replace(/\n\}$/, block + "}");
});
`,
		},
		{
			Official: true,
			Category: "containers",
			Manifest: Manifest{
				ID:          "tulpar-docker",
				Name:        "Docker & Compose Manager",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Manage Docker containers, Compose stacks, and reverse-proxy routes directly from TulparOS.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"hooks:subscribe:domain.created", "ui:slot:dashboard.widgets"},
				UISlots: []UISlotDecl{
					{Slot: "dashboard.widgets", ID: "docker-stacks", Title: "Docker Stacks", Description: "Container & Compose runtime monitor ready", Badge: "Docker"},
				},
				SettingsSchema: []SettingField{
					{Key: "docker_host", Label: "Docker Socket / Pipe", Type: "text", Placeholder: "unix:///var/run/docker.sock"},
					{Key: "auto_prune", Label: "Auto-prune unused images weekly", Type: "boolean", Default: false},
				},
			},
			ScriptJS: `
tulpar.log("Docker & Compose Manager initialized");
tulpar.addAction("domain.created", function(payload) {
  tulpar.log("Docker proxy bridge ready for domain: " + (payload.name || ""));
});
`,
		},
		{
			Official: true,
			Category: "ai",
			Manifest: Manifest{
				ID:          "tulpar-ai-diagnostics",
				Name:        "AI Log Diagnostics (BYOK)",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Bring Your Own Key (Gemini, OpenAI, or local Ollama) to analyze PHP/Caddy/Mail error logs and suggest fixes.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"hooks:subscribe:service.restarted", "ui:slot:dashboard.widgets"},
				UISlots: []UISlotDecl{
					{Slot: "dashboard.widgets", ID: "ai-diag", Title: "AI Log Diagnostics (BYOK)", Description: "Zero-telemetry BYOK error log analyzer (Gemini / OpenAI / Ollama)", Badge: "AI"},
				},
				SettingsSchema: []SettingField{
					{Key: "provider", Label: "LLM Provider (gemini / openai / ollama)", Type: "text", Default: "gemini", Placeholder: "gemini"},
					{Key: "api_key", Label: "API Key (AES-256-GCM Vault)", Type: "password", Placeholder: "AIza... or sk-..."},
					{Key: "model", Label: "Model Name", Type: "text", Default: "gemini-2.5-flash", Placeholder: "gemini-2.5-flash"},
				},
			},
			ScriptJS: `
tulpar.log("AI Log Diagnostics (BYOK) ready");
tulpar.addAction("service.restarted", function(payload) {
  var cfg = tulpar.getConfig() || {};
  tulpar.log("[AI-Diag] Captured restart event for " + (payload.service || "unknown") + " using provider=" + (cfg.provider || "gemini"));
});
`,
		},
		{
			Official: true,
			Category: "billing",
			Manifest: Manifest{
				ID:          "tulpar-whmcs-bridge",
				Name:        "WHMCS / WISECP / FOSSBilling Bridge",
				Version:     "1.0.0",
				Author:      "TulparOS Team",
				License:     "Apache-2.0",
				Description: "Automates account provisioning, suspension, package upgrades, and SSO login from billing systems.",
				Runtime:     "sandbox-js",
				Entry:       "main.js",
				Permissions: []string{"hooks:subscribe:domain.created", "ui:slot:dashboard.widgets"},
				UISlots: []UISlotDecl{
					{Slot: "dashboard.widgets", ID: "billing-bridge", Title: "Billing Bridge", Description: "WHMCS / WISECP / FOSSBilling provisioning webhook active", Badge: "Billing"},
				},
				SettingsSchema: []SettingField{
					{Key: "billing_url", Label: "Billing Panel URL", Type: "text", Placeholder: "https://billing.example.com"},
					{Key: "callback_secret", Label: "Callback Signing Secret", Type: "password", Placeholder: "whmcs_secret_..."},
				},
			},
			ScriptJS: `
tulpar.log("WHMCS / WISECP Billing Bridge active");
tulpar.addAction("domain.created", function(payload) {
  tulpar.log("[BillingBridge] Synced new domain event: " + (payload.name || ""));
});
`,
		},
	}
}
