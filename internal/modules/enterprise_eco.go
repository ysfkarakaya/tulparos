package modules

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"golang.org/x/crypto/argon2"
)

// =========================================================================
// 1. TOPBAR NOTIFICATIONS CENTER
// =========================================================================

type NotificationItem struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Level     string `json:"level"` // info | ok | warn | danger
	Category  string `json:"category"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Link      string `json:"link,omitempty"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
}

// AddNotification appends a user-facing notification (best-effort, never blocks primary flow).
func (h *HostingService) AddNotification(ctx context.Context, userID, level, category, title, body, link string) {
	if strings.TrimSpace(title) == "" {
		return
	}
	if userID == "" {
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT id FROM users WHERE role='admin' ORDER BY created_at ASC LIMIT 1`).Scan(&userID)
		if userID == "" {
			return
		}
	}
	if level == "" {
		level = "info"
	}
	if category == "" {
		category = "system"
	}
	_, _ = h.store.Writer.ExecContext(ctx, `
		INSERT INTO notifications (id, user_id, level, category, title, body, link)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, newModID("ntf"), userID, level, category, title, body, link)
	// Keep table compact: retain newest 200 per user
	_, _ = h.store.Writer.ExecContext(ctx, `
		DELETE FROM notifications WHERE user_id = ? AND id NOT IN (
			SELECT id FROM notifications WHERE user_id = ? ORDER BY created_at DESC LIMIT 200
		)
	`, userID, userID)
}

func (h *HostingService) ListNotifications(ctx context.Context, userID string, limit int) ([]NotificationItem, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, user_id, level, category, title, body, link, is_read, created_at
		FROM notifications WHERE user_id = ? ORDER BY created_at DESC LIMIT ?
	`, userID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := []NotificationItem{}
	for rows.Next() {
		var n NotificationItem
		var rd int
		if err := rows.Scan(&n.ID, &n.UserID, &n.Level, &n.Category, &n.Title, &n.Body, &n.Link, &rd, &n.CreatedAt); err == nil {
			n.IsRead = rd == 1
			out = append(out, n)
		}
	}
	var unread int
	_ = h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM notifications WHERE user_id = ? AND is_read = 0`, userID).Scan(&unread)
	return out, unread, nil
}

func (h *HostingService) MarkNotificationRead(ctx context.Context, userID, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `UPDATE notifications SET is_read = 1 WHERE id = ? AND user_id = ?`, id, userID)
	return err
}

func (h *HostingService) MarkAllNotificationsRead(ctx context.Context, userID string) error {
	_, err := h.store.Writer.ExecContext(ctx, `UPDATE notifications SET is_read = 1 WHERE user_id = ?`, userID)
	return err
}

func (h *HostingService) DeleteNotification(ctx context.Context, userID, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM notifications WHERE id = ? AND user_id = ?`, id, userID)
	return err
}

// =========================================================================
// 2. 1-CLICK APP CATALOG (SOFTACULOUS-STYLE: LARAVEL, NEXT.JS, FASTAPI, N8N, GHOST, UPTIME KUMA)
// =========================================================================

type AppCatalogItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // cms | framework | automation | monitoring | static
	Runtime     string `json:"runtime"`  // php | node | python | docker | static
	Description string `json:"description"`
	DefaultCmd  string `json:"default_cmd,omitempty"`
	DefaultPort int    `json:"default_port,omitempty"`
	Subpath     string `json:"subpath,omitempty"`
}

func ListAppCatalog() []AppCatalogItem {
	return []AppCatalogItem{
		{
			ID: "laravel", Name: "Laravel (Modern PHP)", Category: "framework", Runtime: "php", Subpath: "public",
			Description: "public/ kök dizini, .user.ini optimizasyonu ve starter giriş dosyasıyla modern Laravel ortamı hazırlar.",
		},
		{
			ID: "nextjs", Name: "Next.js / Node.js App", Category: "framework", Runtime: "node", DefaultCmd: "node server.js", DefaultPort: 3100,
			Description: "Dahili Node.js süreç yöneticisi (PM2 benzeri) ve hazır HTTP sunucu iskeletiyle sıfır konfigürasyon Node uygulaması.",
		},
		{
			ID: "fastapi", Name: "FastAPI / Python Web", Category: "framework", Runtime: "python", DefaultCmd: "python -m http.server $PORT", DefaultPort: 3200,
			Description: "Python uygulama iskeleti + dahili süreç yöneticisi ve otomatik ters proxy yönlendirmesi kurar.",
		},
		{
			ID: "static-portfolio", Name: "Kurumsal Tanıtım / Landing", Category: "static", Runtime: "static",
			Description: "Ultra hızlı, karanlık/modern tek sayfa kurumsal tanıtım şablonu kurar.",
		},
		{
			ID: "n8n", Name: "n8n İş Akışı Otomasyonu", Category: "automation", Runtime: "docker", DefaultPort: 5678,
			Description: "Domain için üretime hazır n8n docker-compose.yml + ters proxy (127.0.0.1:5678) yapılandırmasını oluşturur.",
		},
		{
			ID: "ghost", Name: "Ghost CMS & Blog", Category: "cms", Runtime: "docker", DefaultPort: 2368,
			Description: "Hızlı ve modern Ghost yayın platformu için docker-compose.yml ve ters proxy bağlantısını hazırlar.",
		},
		{
			ID: "uptime-kuma", Name: "Uptime Kuma Durum Sayfası", Category: "monitoring", Runtime: "docker", DefaultPort: 3001,
			Description: "Kendi sunucu durum sayfanız için Uptime Kuma docker-compose.yml + proxy yapılandırmasını kurar.",
		},
	}
}

type AppInstallResult struct {
	AppID       string      `json:"app_id"`
	AppName     string      `json:"app_name"`
	DomainName  string      `json:"domain_name"`
	FilesAdded  []string    `json:"files_added"`
	Process     *AppProcess `json:"process,omitempty"`
	ProxyTarget string      `json:"proxy_target,omitempty"`
	Subpath     string      `json:"subpath,omitempty"`
	Notes       string      `json:"notes"`
}

func (h *HostingService) InstallCatalogApp(ctx context.Context, actor *core.User, domain *core.Domain, appID string) (*AppInstallResult, error) {
	var item *AppCatalogItem
	for _, c := range ListAppCatalog() {
		if c.ID == appID {
			cp := c
			item = &cp
			break
		}
	}
	if item == nil {
		return nil, fmt.Errorf("unknown app catalog id: %s", appID)
	}
	if err := os.MkdirAll(domain.DocumentRoot, 0o750); err != nil {
		return nil, err
	}

	res := &AppInstallResult{AppID: item.ID, AppName: item.Name, DomainName: domain.Name, FilesAdded: []string{}}
	switch item.ID {
	case "laravel":
		pub := filepath.Join(domain.DocumentRoot, "public")
		_ = os.MkdirAll(pub, 0o750)
		idx := filepath.Join(pub, "index.php")
		_ = os.WriteFile(idx, []byte(fmt.Sprintf("<?php\n// Laravel Ready — %s (TulparOS)\nheader('Content-Type: text/html; charset=utf-8');\necho '<h1>%s — Laravel Altyapısı Hazır</h1><p>Composer / Artisan projenizi bu dizine yükleyebilirsiniz.</p>';\n", domain.Name, domain.Name)), 0o640)
		res.FilesAdded = append(res.FilesAdded, "public/index.php")
		res.Subpath = "public"
		res.Notes = "Domain kök dizini 'public' olarak ayarlandı."

	case "nextjs":
		port := allocateFreeLocalPort(item.DefaultPort)
		srvJS := fmt.Sprintf("const http = require('http');\nconst port = process.env.PORT || %d;\nhttp.createServer((req, res) => {\n  res.writeHead(200, {'Content-Type': 'text/html; charset=utf-8'});\n  res.end('<h1>%s — Node.js / Next.js Hazır (Port ' + port + ')</h1>');\n}).listen(port, '127.0.0.1', () => console.log('Listening on', port));\n", port, domain.Name)
		_ = os.WriteFile(filepath.Join(domain.DocumentRoot, "server.js"), []byte(srvJS), 0o640)
		_ = os.WriteFile(filepath.Join(domain.DocumentRoot, "package.json"), []byte(fmt.Sprintf("{\n  \"name\": \"%s\",\n  \"private\": true,\n  \"scripts\": { \"start\": \"node server.js\" }\n}\n", sanitizeIdent(domain.Name))), 0o640)
		proc, _ := h.CreateAppProcess(ctx, actor, domain, AppProcess{
			Name: domain.Name + "-node", Runtime: "node", Command: "node server.js",
			WorkingDir: domain.DocumentRoot, Port: port, AutoRestart: true,
		})
		res.FilesAdded = append(res.FilesAdded, "server.js", "package.json")
		res.Process = proc
		res.ProxyTarget = fmt.Sprintf("http://127.0.0.1:%d", port)
		res.Notes = fmt.Sprintf("Node.js uygulaması oluşturuldu ve %s portuna bağlandı.", res.ProxyTarget)

	case "fastapi":
		port := allocateFreeLocalPort(item.DefaultPort)
		appPy := fmt.Sprintf("# FastAPI / Python starter for %s (TulparOS)\nprint('TulparOS Python app ready on port %d')\n", domain.Name, port)
		_ = os.WriteFile(filepath.Join(domain.DocumentRoot, "app.py"), []byte(appPy), 0o640)
		proc, _ := h.CreateAppProcess(ctx, actor, domain, AppProcess{
			Name: domain.Name + "-python", Runtime: "python", Command: fmt.Sprintf("python -m http.server %d --bind 127.0.0.1", port),
			WorkingDir: domain.DocumentRoot, Port: port, AutoRestart: true,
		})
		res.FilesAdded = append(res.FilesAdded, "app.py")
		res.Process = proc
		res.ProxyTarget = fmt.Sprintf("http://127.0.0.1:%d", port)
		res.Notes = fmt.Sprintf("Python uygulaması %s portuna hazırlandı.", res.ProxyTarget)

	case "static-portfolio":
		html := core.RenderDefaultWelcomePage(domain.Name, "static", "HTML5", domain.SSLEnabled)
		_ = os.WriteFile(filepath.Join(domain.DocumentRoot, "index.html"), []byte(html), 0o640)
		res.FilesAdded = append(res.FilesAdded, "index.html")
		res.Notes = "Modern statik landing sayfası kuruldu."

	case "n8n", "ghost", "uptime-kuma":
		port := allocateFreeLocalPort(item.DefaultPort)
		var compose string
		switch item.ID {
		case "n8n":
			compose = fmt.Sprintf("services:\n  n8n:\n    image: n8nio/n8n:latest\n    restart: unless-stopped\n    ports:\n      - \"127.0.0.1:%d:5678\"\n    environment:\n      - N8N_HOST=%s\n      - N8N_PROTOCOL=https\n    volumes:\n      - ./n8n_data:/home/node/.n8n\n", port, domain.Name)
		case "ghost":
			compose = fmt.Sprintf("services:\n  ghost:\n    image: ghost:5-alpine\n    restart: unless-stopped\n    ports:\n      - \"127.0.0.1:%d:2368\"\n    environment:\n      - url=https://%s\n      - database__client=sqlite3\n    volumes:\n      - ./ghost_content:/var/lib/ghost/content\n", port, domain.Name)
		case "uptime-kuma":
			compose = fmt.Sprintf("services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:1\n    restart: unless-stopped\n    ports:\n      - \"127.0.0.1:%d:3001\"\n    volumes:\n      - ./kuma_data:/app/data\n", port)
		}
		_ = os.WriteFile(filepath.Join(domain.DocumentRoot, "docker-compose.yml"), []byte(compose), 0o640)
		res.FilesAdded = append(res.FilesAdded, "docker-compose.yml")
		res.ProxyTarget = fmt.Sprintf("http://127.0.0.1:%d", port)
		res.Notes = fmt.Sprintf("docker-compose.yml oluşturuldu ve domain %s hedefine reverse-proxy bağlandı (`docker compose up -d` ile başlatabilirsiniz).", res.ProxyTarget)
	}

	h.AddNotification(ctx, actor.ID, "ok", "apps",
		item.Name+" Kuruldu: "+domain.Name,
		res.Notes, "/domains/"+domain.Name+"/apps")
	return res, nil
}

// =========================================================================
// 3. SERVER MIGRATION PACK (.tulparpack — ENCRYPTED EXPORT & IMPORT)
// =========================================================================

type TulparPackEnvelope struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	KDF         string `json:"kdf,omitempty"`
	SaltB64     string `json:"salt,omitempty"`
	ExportedAt  string `json:"exported_at"`
	NonceB64    string `json:"nonce"`
	CipherB64   string `json:"ciphertext"`
	ChecksumHex string `json:"sha256"`
}

type TulparPackPayload struct {
	Packages []map[string]any `json:"packages"`
	Domains  []map[string]any `json:"domains"`
	DNS      []map[string]any `json:"dns_records"`
	Policies []map[string]any `json:"backup_policies"`
	Settings []map[string]any `json:"settings"`
}

type TulparPackImportSummary struct {
	DryRun          bool `json:"dry_run"`
	PackagesFound   int  `json:"packages_found"`
	DomainsFound    int  `json:"domains_found"`
	DNSFound        int  `json:"dns_found"`
	PoliciesFound   int  `json:"policies_found"`
	PackagesApplied int  `json:"packages_applied"`
	DomainsApplied  int  `json:"domains_applied"`
	DNSApplied      int  `json:"dns_applied"`
}

func derivePackKeyLegacyV1(passphrase string) []byte {
	h := sha256.Sum256([]byte("tulparpack-v1:" + passphrase))
	return h[:]
}

func derivePackKeyArgon2id(passphrase string, salt []byte) []byte {
	return argon2.IDKey([]byte(passphrase), salt, 2, 64*1024, 4, 32)
}

// ExportTulparPack exports a portable AES-256-GCM encrypted .tulparpack configuration bundle (salted Argon2id v2).
func (h *HostingService) ExportTulparPack(ctx context.Context, passphrase string) ([]byte, *TulparPackImportSummary, error) {
	if len(strings.TrimSpace(passphrase)) < 8 {
		return nil, nil, errors.New("passphrase must be at least 8 characters")
	}
	payload := TulparPackPayload{}

	queryMaps := func(q string) []map[string]any {
		rows, err := h.store.Reader.QueryContext(ctx, q)
		if err != nil {
			return []map[string]any{}
		}
		defer func() { _ = rows.Close() }()
		cols, _ := rows.Columns()
		out := []map[string]any{}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if rows.Scan(ptrs...) == nil {
				m := make(map[string]any, len(cols))
				for i, c := range cols {
					if b, ok := vals[i].([]byte); ok {
						m[c] = string(b)
					} else {
						m[c] = vals[i]
					}
				}
				out = append(out, m)
			}
		}
		return out
	}

	payload.Packages = queryMaps(`SELECT id, owner_id, name, disk_mb, bandwidth_mb, max_inodes, quota_policy, max_domains, max_subdomains, max_databases, max_mailboxes, hourly_mail_limit, max_ftp_accounts, max_cron_jobs, cpu_limit_pct, ram_limit_mb, allowed_runtimes_json FROM packages`)
	payload.Domains = queryMaps(`SELECT id, name, type, COALESCE(parent_domain_id,'') AS parent_domain_id, COALESCE(custom_root_subpath,'') AS custom_root_subpath, runtime_type, runtime_version, proxy_target, php_extensions_json, COALESCE(php_ini_json,'{}') AS php_ini_json, ssl_enabled, force_https, maintenance_mode, COALESCE(blocked_ips_csv,'') AS blocked_ips_csv FROM domains`)
	payload.DNS = queryMaps(`SELECT d.name AS domain_name, r.record_type, r.name, r.value, r.ttl, r.priority, r.proxied FROM dns_records r JOIN domains d ON d.id = r.domain_id`)
	payload.Policies = queryMaps(`SELECT domain_name, schedule_cron, scope, target, retention_count, enabled FROM backup_policies`)
	payload.Settings = queryMaps(`SELECT key, value FROM settings WHERE encrypted = 0`)

	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256(plain)
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, err
	}
	block, err := aes.NewCipher(derivePackKeyArgon2id(passphrase, salt))
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, nil)

	env := TulparPackEnvelope{
		Format:      "tulparpack",
		Version:     2,
		KDF:         "argon2id",
		SaltB64:     base64.StdEncoding.EncodeToString(salt),
		ExportedAt:  time.Now().UTC().Format(time.RFC3339),
		NonceB64:    base64.StdEncoding.EncodeToString(nonce),
		CipherB64:   base64.StdEncoding.EncodeToString(ct),
		ChecksumHex: fmt.Sprintf("%x", sum),
	}
	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	summary := &TulparPackImportSummary{
		PackagesFound: len(payload.Packages),
		DomainsFound:  len(payload.Domains),
		DNSFound:      len(payload.DNS),
		PoliciesFound: len(payload.Policies),
	}
	return raw, summary, nil
}

// ImportTulparPack decrypts, verifies, and previews/applies a .tulparpack bundle onto this panel.
func (h *HostingService) ImportTulparPack(ctx context.Context, actor *core.User, sitesBaseDir string, raw []byte, passphrase string, dryRun bool) (*TulparPackImportSummary, error) {
	var env TulparPackEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Format != "tulparpack" {
		return nil, errors.New("invalid .tulparpack archive format")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
	if err != nil {
		return nil, errors.New("corrupt pack nonce")
	}
	ct, err := base64.StdEncoding.DecodeString(env.CipherB64)
	if err != nil {
		return nil, errors.New("corrupt pack payload")
	}
	var key []byte
	if env.Version >= 2 || env.KDF == "argon2id" || env.SaltB64 != "" {
		salt, sErr := base64.StdEncoding.DecodeString(env.SaltB64)
		if sErr != nil || len(salt) < 8 {
			return nil, errors.New("corrupt pack KDF salt")
		}
		key = derivePackKeyArgon2id(passphrase, salt)
	} else {
		key = derivePackKeyLegacyV1(passphrase)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, errors.New("decryption failed: incorrect passphrase or tampered .tulparpack")
	}
	if fmt.Sprintf("%x", sha256.Sum256(plain)) != env.ChecksumHex {
		return nil, errors.New("pack SHA-256 checksum mismatch")
	}
	var payload TulparPackPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, err
	}

	res := &TulparPackImportSummary{
		DryRun:        dryRun,
		PackagesFound: len(payload.Packages),
		DomainsFound:  len(payload.Domains),
		DNSFound:      len(payload.DNS),
		PoliciesFound: len(payload.Policies),
	}
	if dryRun {
		return res, nil
	}

	// Apply packages safely (skip existing names) using real schema columns
	for _, p := range payload.Packages {
		name, _ := p["name"].(string)
		if name == "" {
			continue
		}
		var exists int
		_ = h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM packages WHERE name = ?`, name).Scan(&exists)
		if exists > 0 {
			continue
		}
		diskMB := intFromAny(p["disk_mb"], intFromAny(p["disk_quota_mb"], 10240))
		bwMB := intFromAny(p["bandwidth_mb"], intFromAny(p["bandwidth_gb"], 100)*1024)
		inodes := intFromAny(p["max_inodes"], intFromAny(p["inode_limit"], 150000))
		quotaPol := strFromAny(p["quota_policy"], strFromAny(p["overselling_policy"], "soft"))
		if quotaPol != "hard" {
			quotaPol = "soft"
		}
		hourlyMail := intFromAny(p["hourly_mail_limit"], intFromAny(p["mail_hourly_limit"], 100))
		allowedRT := strFromAny(p["allowed_runtimes_json"], `["static","php","node"]`)
		_, err := h.store.Writer.ExecContext(ctx, `
			INSERT INTO packages (id, owner_id, name, disk_mb, bandwidth_mb, max_inodes, quota_policy, max_domains, max_subdomains, max_databases, max_mailboxes, hourly_mail_limit, max_ftp_accounts, max_cron_jobs, cpu_limit_pct, ram_limit_mb, allowed_runtimes_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, uuid.NewString(), actor.ID, name, diskMB, bwMB, inodes, quotaPol,
			intFromAny(p["max_domains"], 10), intFromAny(p["max_subdomains"], 20), intFromAny(p["max_databases"], 10), intFromAny(p["max_mailboxes"], 25),
			hourlyMail, intFromAny(p["max_ftp_accounts"], 5), intFromAny(p["max_cron_jobs"], 5),
			intFromAny(p["cpu_limit_pct"], 100), intFromAny(p["ram_limit_mb"], 1024), allowedRT)
		if err == nil {
			res.PackagesApplied++
		}
	}

	// Apply domains safely (skip existing names)
	domIDByName := map[string]string{}
	for _, d := range payload.Domains {
		name := strings.ToLower(strings.TrimSpace(strFromAny(d["name"], "")))
		if name == "" {
			continue
		}
		var existID string
		if err := h.store.Reader.QueryRowContext(ctx, `SELECT id FROM domains WHERE LOWER(name) = ?`, name).Scan(&existID); err == nil && existID != "" {
			domIDByName[name] = existID
			continue
		}
		docRoot := filepath.Join(sitesBaseDir, actor.Username, "domains", name, "public_html")
		_ = os.MkdirAll(docRoot, 0o750)
		newID := uuid.NewString()
		_, err := h.store.Writer.ExecContext(ctx, `
			INSERT INTO domains (id, user_id, node_id, name, type, document_root, custom_root_subpath, runtime_type, runtime_version, proxy_target, php_extensions_json, php_ini_json, ssl_enabled, force_https, maintenance_mode, blocked_ips_csv, status)
			VALUES (?, ?, 'local', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active')
		`, newID, actor.ID, name, strFromAny(d["type"], "primary"), docRoot, strFromAny(d["custom_root_subpath"], ""),
			strFromAny(d["runtime_type"], "php"), strFromAny(d["runtime_version"], "8.3"), strFromAny(d["proxy_target"], ""),
			strFromAny(d["php_extensions_json"], `["opcache","mbstring","zip"]`), strFromAny(d["php_ini_json"], `{}`),
			intFromAny(d["ssl_enabled"], 1), intFromAny(d["force_https"], 1), intFromAny(d["maintenance_mode"], 0), strFromAny(d["blocked_ips_csv"], ""))
		if err == nil {
			domIDByName[name] = newID
			res.DomainsApplied++
		}
	}

	// Apply DNS records
	for _, rec := range payload.DNS {
		dn := strings.ToLower(strings.TrimSpace(strFromAny(rec["domain_name"], "")))
		did := domIDByName[dn]
		if did == "" {
			continue
		}
		_, err := h.store.Writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO dns_records (id, domain_id, record_type, name, value, ttl, priority, proxied)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, uuid.NewString(), did, strFromAny(rec["record_type"], "A"), strFromAny(rec["name"], "@"),
			strFromAny(rec["value"], "127.0.0.1"), intFromAny(rec["ttl"], 300), intFromAny(rec["priority"], 0), intFromAny(rec["proxied"], 0))
		if err == nil {
			res.DNSApplied++
		}
	}

	h.AddNotification(ctx, actor.ID, "ok", "system",
		"Sunucu Taşıma Paketi İçe Aktarıldı",
		fmt.Sprintf("%d paket, %d domain, %d DNS kaydı uygulandı.", res.PackagesApplied, res.DomainsApplied, res.DNSApplied),
		"/tulparos")
	return res, nil
}

func strFromAny(v any, def string) string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return def
}

func intFromAny(v any, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case sql.NullInt64:
		if n.Valid {
			return int(n.Int64)
		}
	}
	return def
}
