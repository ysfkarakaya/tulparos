package core

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/netguard"
	"golang.org/x/crypto/ssh"
)

var (
	validDomainRegex         = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	validRuntimeVersionRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,24}$`)
)

func hasUnsafeDirectiveChars(v string) bool {
	return strings.ContainsAny(v, "\r\n\t\x00{}\";`")
}

func validateDomainConfigFields(runtimeVersion, proxyTarget, ipAddress string, allowPrivateProxy bool) error {
	if rv := strings.TrimSpace(runtimeVersion); rv != "" && !validRuntimeVersionRegex.MatchString(rv) {
		return fmt.Errorf("invalid runtime version: %q", rv)
	}
	if ip := strings.TrimSpace(ipAddress); ip != "" && ip != "0.0.0.0" {
		if net.ParseIP(ip) == nil || hasUnsafeDirectiveChars(ip) {
			return fmt.Errorf("invalid IP address: %q", ip)
		}
	}
	if pt := strings.TrimSpace(proxyTarget); pt != "" {
		if hasUnsafeDirectiveChars(pt) {
			return errors.New("proxy target contains unsafe characters")
		}
		if _, err := netguard.ValidateOutboundURL(pt, allowPrivateProxy); err != nil {
			return fmt.Errorf("invalid proxy target: %w", err)
		}
	}
	return nil
}

// DomainPHPSettings stores per-domain php.ini overrides (written to .user.ini & passed to PHP engine).
type DomainPHPSettings struct {
	MemoryLimit       string `json:"memory_limit"`
	UploadMaxFilesize string `json:"upload_max_filesize"`
	PostMaxSize       string `json:"post_max_size"`
	MaxExecutionTime  int    `json:"max_execution_time"`
	MaxInputVars      int    `json:"max_input_vars"`
	DisplayErrors     bool   `json:"display_errors"`
	Timezone          string `json:"timezone"`
	CustomDirectives  string `json:"custom_directives,omitempty"`
}

// DefaultDomainPHPSettings returns production-safe per-domain PHP defaults.
func DefaultDomainPHPSettings() DomainPHPSettings {
	return DomainPHPSettings{
		MemoryLimit:       "256M",
		UploadMaxFilesize: "64M",
		PostMaxSize:       "64M",
		MaxExecutionTime:  60,
		MaxInputVars:      3000,
		DisplayErrors:     false,
		Timezone:          "Europe/Istanbul",
	}
}

// DomainRedirect represents a per-domain HTTP 301/302 redirect rule.
type DomainRedirect struct {
	ID         string `json:"id"`
	DomainID   string `json:"domain_id"`
	SourcePath string `json:"source_path"`
	TargetURL  string `json:"target_url"`
	StatusCode int    `json:"status_code"`
	Enabled    bool   `json:"enabled"`
	CreatedAt  string `json:"created_at"`
}

// Domain represents a managed web site / domain inside TulparOS Domain Hub.
type Domain struct {
	ID                 string            `json:"id"`
	UserID             string            `json:"user_id"`
	NodeID             string            `json:"node_id"`
	ParentDomainID     string            `json:"parent_domain_id,omitempty"`
	Name               string            `json:"name"`
	Type               string            `json:"type"` // primary | subdomain | alias
	DocumentRoot       string            `json:"document_root"`
	CustomRootSubpath  string            `json:"custom_root_subpath,omitempty"`
	RuntimeType        string            `json:"runtime_type"`
	RuntimeVersion     string            `json:"runtime_version"`
	ProxyTarget        string            `json:"proxy_target,omitempty"`
	PHPExtensions      []string          `json:"php_extensions"`
	PHPSettings        DomainPHPSettings `json:"php_settings"`
	SSLEnabled         bool              `json:"ssl_enabled"`
	ForceHTTPS         bool              `json:"force_https"`
	MaintenanceMode    bool              `json:"maintenance_mode"`
	MaintenanceTitle   string            `json:"maintenance_title,omitempty"`
	MaintenanceMessage string            `json:"maintenance_message,omitempty"`
	BlockedIPsCSV      string            `json:"blocked_ips_csv,omitempty"`
	SecurityHeaders    bool              `json:"security_headers"`
	DirectoryListing   bool              `json:"directory_listing"`
	IsPreview          bool              `json:"is_preview"`
	PreviewSlug        string            `json:"preview_slug,omitempty"`
	IPAddress          string            `json:"ip_address"`
	Status             string            `json:"status"`
	CreatedAt          string            `json:"created_at"`
}

// DomainProtection represents a per-domain HTTP Basic Auth rule for a directory or the entire site.
type DomainProtection struct {
	ID           string `json:"id"`
	DomainID     string `json:"domain_id"`
	PathPrefix   string `json:"path_prefix"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Realm        string `json:"realm"`
	Enabled      bool   `json:"enabled"`
	CreatedAt    string `json:"created_at"`
}

// EffectiveDocumentRoot returns DocumentRoot joined safely with CustomRootSubpath (e.g. "public" for Laravel).
func (d *Domain) EffectiveDocumentRoot() string {
	sub := SanitizeRootSubpath(d.CustomRootSubpath)
	if sub == "" {
		return d.DocumentRoot
	}
	return filepath.Join(d.DocumentRoot, filepath.FromSlash(sub))
}

// SanitizeRootSubpath strips leading slashes and blocks path traversal segments.
func SanitizeRootSubpath(raw string) string {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	cleaned = strings.Trim(cleaned, "/")
	if cleaned == "" || cleaned == "." {
		return ""
	}
	parts := strings.Split(cleaned, "/")
	safe := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		safe = append(safe, p)
	}
	return strings.Join(safe, "/")
}

// SSHKey represents a user SSH public key or per-domain generated ed25519 Deploy Key.
type SSHKey struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	DomainID    string `json:"domain_id,omitempty"`
	Name        string `json:"name"`
	KeyType     string `json:"key_type"` // user | deploy
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	CreatedAt   string `json:"created_at"`
}

// CreateDomain validates domain syntax, enforces package max_domains quota, creates site directory, and stores DB record.
func (s *Service) CreateDomain(ctx context.Context, owner *User, sitesBaseDir string, req Domain) (*Domain, error) {
	name := strings.TrimSpace(strings.ToLower(req.Name))
	if !validDomainRegex.MatchString(name) {
		return nil, fmt.Errorf("invalid domain name: %q", name)
	}

	// Enforce package max_domains quota for non-admin accounts.
	if owner.Role != RoleAdmin && owner.Quota != nil && owner.Quota.MaxDomains > 0 {
		var currentCount int
		_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM domains WHERE user_id = ?`, owner.ID).Scan(&currentCount)
		if currentCount >= owner.Quota.MaxDomains {
			return nil, fmt.Errorf("domain quota exceeded (%d/%d)", currentCount, owner.Quota.MaxDomains)
		}
	}

	if req.Type == "" {
		req.Type = "primary"
	}
	if req.RuntimeType == "" {
		req.RuntimeType = "php"
	}
	if req.RuntimeVersion == "" {
		switch req.RuntimeType {
		case "php":
			req.RuntimeVersion = "8.3"
		case "node":
			req.RuntimeVersion = "22"
		case "python":
			req.RuntimeVersion = "3.12"
		default:
			req.RuntimeVersion = "static"
		}
	}
	if len(req.PHPExtensions) == 0 {
		req.PHPExtensions = []string{"opcache", "mbstring", "zip", "gd", "pdo_mysql"}
	}
	if req.IPAddress == "" {
		req.IPAddress = "0.0.0.0"
	}
	if err := validateDomainConfigFields(req.RuntimeVersion, req.ProxyTarget, req.IPAddress, owner != nil && owner.Role == RoleAdmin); err != nil {
		return nil, err
	}

	docRoot := filepath.Join(sitesBaseDir, owner.Username, "domains", name, "public_html")
	if err := os.MkdirAll(docRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create site root: %w", err)
	}
	indexPath := filepath.Join(docRoot, "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		brandName := ""
		if owner != nil && strings.TrimSpace(owner.Branding.BrandName) != "" {
			brandName = owner.Branding.BrandName
		}
		welcome := RenderDefaultWelcomePage(name, req.RuntimeType, req.RuntimeVersion, req.SSLEnabled, brandName)
		_ = os.WriteFile(indexPath, []byte(welcome), 0o640)
	}

	extJSON, _ := json.Marshal(req.PHPExtensions)
	phpCfg := normalizePHPSettings(req.PHPSettings)
	phpJSON, _ := json.Marshal(phpCfg)
	subpath := SanitizeRootSubpath(req.CustomRootSubpath)
	if subpath != "" {
		_ = os.MkdirAll(filepath.Join(docRoot, filepath.FromSlash(subpath)), 0o750)
	}
	id := uuid.NewString()
	_, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO domains (
			id, user_id, node_id, parent_domain_id, name, type, document_root, custom_root_subpath,
			runtime_type, runtime_version, proxy_target, php_extensions_json, php_ini_json,
			ssl_enabled, force_https, maintenance_mode, security_headers, directory_listing,
			is_preview, preview_slug, ip_address, status
		) VALUES (?, ?, 'local', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active')
	`, id, owner.ID, strings.TrimSpace(req.ParentDomainID), name, req.Type, docRoot, subpath,
		req.RuntimeType, req.RuntimeVersion, req.ProxyTarget, string(extJSON), string(phpJSON),
		boolToInt(req.SSLEnabled), boolToInt(req.ForceHTTPS), boolToInt(req.MaintenanceMode),
		boolToInt(true), boolToInt(req.DirectoryListing), boolToInt(req.IsPreview), strings.TrimSpace(req.PreviewSlug), req.IPAddress)
	if err != nil {
		return nil, fmt.Errorf("create domain: %w", err)
	}

	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE subscriptions SET used_domains = (SELECT COUNT(1) FROM domains WHERE user_id = ?) WHERE user_id = ?`, owner.ID, owner.ID)
	return s.GetDomain(ctx, id)
}

const domainSelectCols = `id, user_id, node_id, COALESCE(parent_domain_id, ''), name, type, document_root,
	COALESCE(custom_root_subpath, ''), runtime_type, runtime_version, proxy_target, php_extensions_json,
	COALESCE(php_ini_json, '{}'), ssl_enabled, force_https, maintenance_mode,
	COALESCE(maintenance_title, ''), COALESCE(maintenance_message, ''), COALESCE(blocked_ips_csv, ''),
	COALESCE(security_headers, 1), COALESCE(directory_listing, 0),
	COALESCE(is_preview, 0), COALESCE(preview_slug, ''), ip_address, status, created_at`

func scanDomainRow(scanner interface{ Scan(dest ...any) error }) (Domain, error) {
	var d Domain
	var extJSON, phpJSON string
	var ssl, fhttps, maint, secHdr, dirList, isPrev int
	err := scanner.Scan(
		&d.ID, &d.UserID, &d.NodeID, &d.ParentDomainID, &d.Name, &d.Type, &d.DocumentRoot,
		&d.CustomRootSubpath, &d.RuntimeType, &d.RuntimeVersion, &d.ProxyTarget, &extJSON,
		&phpJSON, &ssl, &fhttps, &maint, &d.MaintenanceTitle, &d.MaintenanceMessage, &d.BlockedIPsCSV,
		&secHdr, &dirList, &isPrev, &d.PreviewSlug, &d.IPAddress, &d.Status, &d.CreatedAt,
	)
	if err != nil {
		return d, err
	}
	_ = json.Unmarshal([]byte(extJSON), &d.PHPExtensions)
	var phpCfg DomainPHPSettings
	_ = json.Unmarshal([]byte(phpJSON), &phpCfg)
	d.PHPSettings = normalizePHPSettings(phpCfg)
	d.SSLEnabled = ssl == 1
	d.ForceHTTPS = fhttps == 1
	d.MaintenanceMode = maint == 1
	d.SecurityHeaders = secHdr == 1
	d.DirectoryListing = dirList == 1
	d.IsPreview = isPrev == 1
	return d, nil
}

// SwapDomainName promotes a temporary preview domain (or renames an existing domain) to a real production domain name,
// keeping the DocumentRoot intact and updating linked WordPress / Backup / Git / Cron metadata references.
func (s *Service) SwapDomainName(ctx context.Context, d *Domain, newDomainName string) (*Domain, error) {
	if d == nil {
		return nil, errors.New("domain is required")
	}
	nextName := strings.TrimSpace(strings.ToLower(newDomainName))
	if !validDomainRegex.MatchString(nextName) {
		return nil, fmt.Errorf("invalid target domain name: %q", nextName)
	}
	if strings.EqualFold(d.Name, nextName) && !d.IsPreview {
		return d, nil
	}
	var conflict int
	_ = s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM domains WHERE LOWER(name) = ? AND id != ?`, nextName, d.ID).Scan(&conflict)
	if conflict > 0 {
		return nil, fmt.Errorf("domain %q already exists on this panel", nextName)
	}

	_, err := s.store.Writer.ExecContext(ctx, `
		UPDATE domains
		SET name = ?, type = 'primary', is_preview = 0, preview_slug = '', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, nextName, d.ID)
	if err != nil {
		return nil, fmt.Errorf("swap domain name: %w", err)
	}

	scheme := "https://"
	if !d.SSLEnabled {
		scheme = "http://"
	}
	newURL := scheme + nextName
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE wordpress_sites SET site_url = ? WHERE domain_id = ?`, newURL, d.ID)
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE backup_policies SET domain_name = ? WHERE domain_id = ?`, nextName, d.ID)
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE git_deploys SET domain_name = ? WHERE domain_id = ?`, nextName, d.ID)
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE backups SET domain_name = ? WHERE domain_id = ?`, nextName, d.ID)
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE domain_monitors SET check_url = ? WHERE domain_id = ? AND (check_url = '' OR check_url LIKE ?)`, newURL, d.ID, "%"+d.Name+"%")

	// Update wp-config.php WP_HOME / WP_SITEURL constants safely if present (regular file only, never follow symlink)
	wpCfg := filepath.Join(d.EffectiveDocumentRoot(), "wp-config.php")
	if st, sErr := os.Lstat(wpCfg); sErr == nil && st.Mode()&os.ModeSymlink == 0 && st.Mode().IsRegular() {
		if raw, rErr := os.ReadFile(wpCfg); rErr == nil {
			oldSchemeHTTP := "http://" + d.Name
			oldSchemeHTTPS := "https://" + d.Name
			updated := strings.ReplaceAll(string(raw), oldSchemeHTTPS, newURL)
			updated = strings.ReplaceAll(updated, oldSchemeHTTP, newURL)
			if updated != string(raw) {
				_ = os.WriteFile(wpCfg, []byte(updated), 0o640)
			}
		}
	}

	return s.GetDomain(ctx, d.ID)
}

func normalizePHPSettings(in DomainPHPSettings) DomainPHPSettings {
	def := DefaultDomainPHPSettings()
	if strings.TrimSpace(in.MemoryLimit) == "" {
		in.MemoryLimit = def.MemoryLimit
	}
	if strings.TrimSpace(in.UploadMaxFilesize) == "" {
		in.UploadMaxFilesize = def.UploadMaxFilesize
	}
	if strings.TrimSpace(in.PostMaxSize) == "" {
		in.PostMaxSize = def.PostMaxSize
	}
	if in.MaxExecutionTime <= 0 {
		in.MaxExecutionTime = def.MaxExecutionTime
	}
	if in.MaxInputVars <= 0 {
		in.MaxInputVars = def.MaxInputVars
	}
	if strings.TrimSpace(in.Timezone) == "" {
		in.Timezone = def.Timezone
	}
	return in
}

// GetDomain fetches a single domain by ID.
func (s *Service) GetDomain(ctx context.Context, id string) (*Domain, error) {
	d, err := scanDomainRow(s.store.Reader.QueryRowContext(ctx, `SELECT `+domainSelectCols+` FROM domains WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ListDomains returns domains visible to actor (Admin sees all; Reseller sees own + customers; Customer sees own).
func (s *Service) ListDomains(ctx context.Context, actor *User) ([]Domain, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == RoleAdmin {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+domainSelectCols+` FROM domains ORDER BY created_at DESC`)
	} else if actor.Role == RoleReseller {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+domainSelectCols+` FROM domains WHERE user_id = ? OR user_id IN (SELECT id FROM users WHERE parent_id = ?) ORDER BY created_at DESC`, actor.ID, actor.ID)
	} else {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+domainSelectCols+` FROM domains WHERE user_id = ? ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Domain{}
	for rows.Next() {
		if d, err := scanDomainRow(rows); err == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

// ListSubdomains returns all subdomains and aliases attached to parentDomainID (or matching *.parentName).
func (s *Service) ListSubdomains(ctx context.Context, parent *Domain) ([]Domain, error) {
	suffix := "%." + strings.ToLower(strings.TrimSpace(parent.Name))
	rows, err := s.store.Reader.QueryContext(ctx, `
		SELECT `+domainSelectCols+` FROM domains
		WHERE id != ? AND (parent_domain_id = ? OR LOWER(name) LIKE ?)
		ORDER BY created_at DESC
	`, parent.ID, parent.ID, suffix)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Domain{}
	for rows.Next() {
		if d, err := scanDomainRow(rows); err == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

// CreateSubdomain creates a managed subdomain (e.g. blog.example.com) under a parent domain.
func (s *Service) CreateSubdomain(ctx context.Context, owner *User, parent *Domain, sitesBaseDir, prefix, domType, runtimeType, runtimeVersion, proxyTarget string) (*Domain, error) {
	prefix = strings.ToLower(strings.TrimSpace(strings.Trim(prefix, ".")))
	if prefix == "" {
		return nil, errors.New("subdomain prefix is required (e.g. blog, api, panel)")
	}
	if domType != "alias" {
		domType = "subdomain"
	}
	fullName := prefix
	if domType == "subdomain" && !strings.HasSuffix(prefix, "."+strings.ToLower(parent.Name)) {
		fullName = prefix + "." + strings.ToLower(parent.Name)
	}
	if runtimeType == "" {
		runtimeType = parent.RuntimeType
	}
	if runtimeVersion == "" && runtimeType == parent.RuntimeType {
		runtimeVersion = parent.RuntimeVersion
	}
	return s.CreateDomain(ctx, owner, sitesBaseDir, Domain{
		ParentDomainID: parent.ID,
		Name:           fullName,
		Type:           domType,
		RuntimeType:    runtimeType,
		RuntimeVersion: runtimeVersion,
		ProxyTarget:    proxyTarget,
		PHPExtensions:  parent.PHPExtensions,
		PHPSettings:    parent.PHPSettings,
		SSLEnabled:     parent.SSLEnabled,
		ForceHTTPS:     parent.ForceHTTPS,
		IPAddress:      parent.IPAddress,
	})
}

// CanAccessDomain enforces tenant isolation on domain operations.
func (s *Service) CanAccessDomain(ctx context.Context, actor *User, d *Domain) bool {
	if actor.Role == RoleAdmin || d.UserID == actor.ID {
		return true
	}
	if actor.Role == RoleReseller {
		owner, err := s.GetUserByID(ctx, d.UserID)
		return err == nil && owner.ParentID == actor.ID
	}
	return false
}

// UpdateDomain updates runtime, PHP extensions, custom docroot, security headers, SSL, force HTTPS, maintenance mode, or IP.
func (s *Service) UpdateDomain(ctx context.Context, id string, upd Domain) (*Domain, error) {
	existing, err := s.GetDomain(ctx, id)
	if err != nil {
		return nil, err
	}
	allowPrivate := false
	if owner, uErr := s.GetUserByID(ctx, existing.UserID); uErr == nil && owner != nil && owner.Role == RoleAdmin {
		allowPrivate = true
	}
	if err := validateDomainConfigFields(upd.RuntimeVersion, upd.ProxyTarget, upd.IPAddress, allowPrivate); err != nil {
		return nil, err
	}
	extJSON, _ := json.Marshal(upd.PHPExtensions)
	phpCfg := normalizePHPSettings(upd.PHPSettings)
	phpJSON, _ := json.Marshal(phpCfg)
	subpath := SanitizeRootSubpath(upd.CustomRootSubpath)
	_, err = s.store.Writer.ExecContext(ctx, `
		UPDATE domains SET
			runtime_type = ?, runtime_version = ?, proxy_target = ?, php_extensions_json = ?,
			php_ini_json = ?, custom_root_subpath = ?,
			ssl_enabled = ?, force_https = ?, maintenance_mode = ?,
			maintenance_title = ?, maintenance_message = ?, blocked_ips_csv = ?,
			security_headers = ?, directory_listing = ?, ip_address = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, upd.RuntimeType, upd.RuntimeVersion, upd.ProxyTarget, string(extJSON),
		string(phpJSON), subpath,
		boolToInt(upd.SSLEnabled), boolToInt(upd.ForceHTTPS), boolToInt(upd.MaintenanceMode),
		strings.TrimSpace(upd.MaintenanceTitle), strings.TrimSpace(upd.MaintenanceMessage), strings.TrimSpace(upd.BlockedIPsCSV),
		boolToInt(upd.SecurityHeaders), boolToInt(upd.DirectoryListing), upd.IPAddress, id)
	if err != nil {
		return nil, err
	}
	d, err := s.GetDomain(ctx, id)
	if err != nil {
		return nil, err
	}
	if subpath != "" {
		_ = os.MkdirAll(d.EffectiveDocumentRoot(), 0o750)
	}
	return d, nil
}

// UpdateDomainPHPSettings persists per-domain php.ini settings and writes a real .user.ini inside DocumentRoot.
func (s *Service) UpdateDomainPHPSettings(ctx context.Context, d *Domain, settings DomainPHPSettings) (*Domain, error) {
	norm := normalizePHPSettings(settings)
	rawJSON, _ := json.Marshal(norm)
	tx, err := s.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE domains SET php_ini_json=?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`, string(rawJSON), d.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, errors.New("domain not found")
	}

	// Write real .user.ini in effective document root for PHP-FPM / CGI engines
	effRoot := d.EffectiveDocumentRoot()
	if err := os.MkdirAll(effRoot, 0o750); err != nil {
		return nil, err
	}
	{
		disp := "Off"
		if norm.DisplayErrors {
			disp = "On"
		}
		var b strings.Builder
		b.WriteString("; Managed by TulparOS Domain Hub\n")
		fmt.Fprintf(&b, "memory_limit = %s\n", norm.MemoryLimit)
		fmt.Fprintf(&b, "upload_max_filesize = %s\n", norm.UploadMaxFilesize)
		fmt.Fprintf(&b, "post_max_size = %s\n", norm.PostMaxSize)
		fmt.Fprintf(&b, "max_execution_time = %d\n", norm.MaxExecutionTime)
		fmt.Fprintf(&b, "max_input_vars = %d\n", norm.MaxInputVars)
		fmt.Fprintf(&b, "display_errors = %s\n", disp)
		fmt.Fprintf(&b, "date.timezone = %s\n", norm.Timezone)
		if strings.TrimSpace(norm.CustomDirectives) != "" {
			b.WriteString("\n; Custom directives\n")
			b.WriteString(strings.TrimSpace(norm.CustomDirectives))
			b.WriteByte('\n')
		}
		target := filepath.Join(effRoot, ".user.ini")
		prev, readErr := os.ReadFile(target)
		if readErr != nil && !os.IsNotExist(readErr) {
			return nil, readErr
		}
		f, err := os.CreateTemp(effRoot, ".ini-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		_, err = f.WriteString(b.String())
		err = errors.Join(err, f.Chmod(0640), f.Close())
		if err != nil {
			return nil, err
		}
		if err = os.Rename(f.Name(), target); err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			if readErr == nil {
				return nil, errors.Join(err, os.WriteFile(target, prev, 0640))
			}
			return nil, errors.Join(err, os.Remove(target))
		}
	}
	return s.GetDomain(ctx, d.ID)
}

// ListDomainRedirects returns all HTTP redirect rules configured for domainID.
func (s *Service) ListDomainRedirects(ctx context.Context, domainID string) ([]DomainRedirect, error) {
	rows, err := s.store.Reader.QueryContext(ctx, `
		SELECT id, domain_id, source_path, target_url, status_code, enabled, created_at
		FROM domain_redirects WHERE domain_id = ? ORDER BY created_at DESC
	`, domainID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []DomainRedirect{}
	for rows.Next() {
		var r DomainRedirect
		var en int
		if rows.Scan(&r.ID, &r.DomainID, &r.SourcePath, &r.TargetURL, &r.StatusCode, &en, &r.CreatedAt) == nil {
			r.Enabled = en == 1
			out = append(out, r)
		}
	}
	return out, nil
}

// CreateDomainRedirect adds a 301/302/307/308 redirect rule for a domain.
func (s *Service) CreateDomainRedirect(ctx context.Context, domainID, sourcePath, targetURL string, statusCode int) (*DomainRedirect, error) {
	sourcePath = strings.TrimSpace(sourcePath)
	targetURL = strings.TrimSpace(targetURL)
	if sourcePath == "" {
		sourcePath = "/"
	}
	if !strings.HasPrefix(sourcePath, "/") {
		sourcePath = "/" + sourcePath
	}
	if hasUnsafeDirectiveChars(sourcePath) || strings.Contains(sourcePath, " ") {
		return nil, errors.New("invalid source_path: contains unsafe characters or whitespace")
	}
	if targetURL == "" {
		return nil, errors.New("target URL is required")
	}
	if hasUnsafeDirectiveChars(targetURL) || strings.Contains(targetURL, " ") {
		return nil, errors.New("invalid target_url: contains unsafe characters or whitespace")
	}
	if !strings.HasPrefix(targetURL, "/") {
		u, uErr := url.Parse(targetURL)
		if uErr != nil || (strings.ToLower(u.Scheme) != "http" && strings.ToLower(u.Scheme) != "https") || u.Host == "" {
			return nil, errors.New("target_url must be a relative path (/...) or an http/https URL")
		}
	}
	if statusCode != 301 && statusCode != 302 && statusCode != 307 && statusCode != 308 {
		statusCode = 301
	}
	id := uuid.NewString()
	_, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO domain_redirects (id, domain_id, source_path, target_url, status_code, enabled)
		VALUES (?, ?, ?, ?, ?, 1)
	`, id, domainID, sourcePath, targetURL, statusCode)
	if err != nil {
		return nil, err
	}
	return &DomainRedirect{
		ID: id, DomainID: domainID, SourcePath: sourcePath, TargetURL: targetURL,
		StatusCode: statusCode, Enabled: true,
	}, nil
}

// DeleteDomainRedirect deletes a redirect rule strictly scoped to domainID.
func (s *Service) DeleteDomainRedirect(ctx context.Context, domainID, redirectID string) error {
	res, err := s.store.Writer.ExecContext(ctx, `DELETE FROM domain_redirects WHERE id = ? AND domain_id = ?`, redirectID, domainID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("redirect rule not found")
	}
	return nil
}

// DeleteDomain removes a domain record (and updates used_domains count).
func (s *Service) DeleteDomain(ctx context.Context, d *Domain) error {
	if _, err := s.store.Writer.ExecContext(ctx, `DELETE FROM domains WHERE id = ?`, d.ID); err != nil {
		return err
	}
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE subscriptions SET used_domains = (SELECT COUNT(1) FROM domains WHERE user_id = ?) WHERE user_id = ?`, d.UserID, d.UserID)
	return nil
}

// AddSSHPublicKey validates and stores a user SSH public key.
func (s *Service) AddSSHPublicKey(ctx context.Context, userID, name, publicKey string) (*SSHKey, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("key name is required")
	}
	parsed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(publicKey)))
	if err != nil {
		return nil, fmt.Errorf("invalid SSH public key: %w", err)
	}
	fp := ssh.FingerprintSHA256(parsed)
	id := uuid.NewString()
	_, err = s.store.Writer.ExecContext(ctx,
		`INSERT INTO ssh_keys (id, user_id, name, key_type, public_key, fingerprint) VALUES (?, ?, ?, 'user', ?, ?)`,
		id, userID, name, strings.TrimSpace(publicKey), fp,
	)
	if err != nil {
		return nil, err
	}
	return &SSHKey{ID: id, UserID: userID, Name: name, KeyType: "user", PublicKey: strings.TrimSpace(publicKey), Fingerprint: fp}, nil
}

// GenerateDeployKey generates an ed25519 SSH Deploy Key pair for a domain (returns private key once for Git/CI).
func (s *Service) GenerateDeployKey(ctx context.Context, userID, domainID, domainName string) (privatePEM string, key *SSHKey, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", nil, err
	}
	pubStr := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " tulpar-deploy@" + domainName
	fp := ssh.FingerprintSHA256(sshPub)

	privBlock, err := ssh.MarshalPrivateKey(priv, "tulpar-deploy@"+domainName)
	if err != nil {
		return "", nil, err
	}
	privatePEM = string(pem.EncodeToMemory(privBlock))

	id := uuid.NewString()
	name := "Deploy Key (" + domainName + ")"
	_, err = s.store.Writer.ExecContext(ctx,
		`INSERT INTO ssh_keys (id, user_id, domain_id, name, key_type, public_key, fingerprint) VALUES (?, ?, ?, ?, 'deploy', ?, ?)`,
		id, userID, domainID, name, pubStr, fp,
	)
	if err != nil {
		return "", nil, err
	}
	return privatePEM, &SSHKey{
		ID: id, UserID: userID, DomainID: domainID, Name: name, KeyType: "deploy", PublicKey: pubStr, Fingerprint: fp,
	}, nil
}

// ListSSHKeys returns all user SSH keys and deploy keys for userID.
func (s *Service) ListSSHKeys(ctx context.Context, userID string) ([]SSHKey, error) {
	rows, err := s.store.Reader.QueryContext(ctx,
		`SELECT id, user_id, COALESCE(domain_id, ''), name, key_type, public_key, fingerprint, created_at FROM ssh_keys WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []SSHKey{}
	for rows.Next() {
		var k SSHKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.DomainID, &k.Name, &k.KeyType, &k.PublicKey, &k.Fingerprint, &k.CreatedAt); err == nil {
			out = append(out, k)
		}
	}
	return out, nil
}

// DeleteSSHKey removes an SSH or Deploy key owned by userID.
func (s *Service) DeleteSSHKey(ctx context.Context, userID, keyID string) error {
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM ssh_keys WHERE id = ? AND user_id = ?`, keyID, userID)
	return err
}

// ListDomainProtections returns active & disabled HTTP Basic Auth protections for a domain.
func (s *Service) ListDomainProtections(ctx context.Context, domainID string) ([]DomainProtection, error) {
	rows, err := s.store.Reader.QueryContext(ctx, `
		SELECT id, domain_id, path_prefix, username, password_hash, realm, enabled, created_at
		FROM domain_protections WHERE domain_id = ? ORDER BY created_at DESC
	`, domainID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []DomainProtection{}
	for rows.Next() {
		var p DomainProtection
		var en int
		if err := rows.Scan(&p.ID, &p.DomainID, &p.PathPrefix, &p.Username, &p.PasswordHash, &p.Realm, &en, &p.CreatedAt); err == nil {
			p.Enabled = en == 1
			out = append(out, p)
		}
	}
	return out, nil
}

// CreateDomainProtection adds an HTTP Basic Auth rule for a directory or the entire domain.
func (s *Service) CreateDomainProtection(ctx context.Context, domainID, pathPrefix, username, password, realm string) (*DomainProtection, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("username is required")
	}
	if len(password) < 4 {
		return nil, errors.New("password must be at least 4 characters")
	}
	pathPrefix = strings.TrimSpace(pathPrefix)
	if pathPrefix == "" {
		pathPrefix = "/"
	}
	if !strings.HasPrefix(pathPrefix, "/") {
		pathPrefix = "/" + pathPrefix
	}
	realm = strings.TrimSpace(realm)
	if realm == "" {
		realm = "TulparOS Protected Area"
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	id := uuid.NewString()
	_, err = s.store.Writer.ExecContext(ctx, `
		INSERT INTO domain_protections (id, domain_id, path_prefix, username, password_hash, realm, enabled)
		VALUES (?, ?, ?, ?, ?, ?, 1)
	`, id, domainID, pathPrefix, username, hash, realm)
	if err != nil {
		return nil, err
	}
	return &DomainProtection{
		ID: id, DomainID: domainID, PathPrefix: pathPrefix, Username: username, Realm: realm, Enabled: true,
	}, nil
}

// DeleteDomainProtection deletes a Basic Auth rule scoped strictly to domainID.
func (s *Service) DeleteDomainProtection(ctx context.Context, domainID, protID string) error {
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM domain_protections WHERE id = ? AND domain_id = ?`, protID, domainID)
	return err
}

// ApplyDomainBlueprint initializes starter files/subpaths for a newly provisioned domain.
func ApplyDomainBlueprint(docRoot, domainName, blueprint string) {
	switch strings.ToLower(strings.TrimSpace(blueprint)) {
	case "laravel":
		pubDir := filepath.Join(docRoot, "public")
		_ = os.MkdirAll(pubDir, 0o750)
		_ = os.WriteFile(filepath.Join(pubDir, "index.php"), []byte(fmt.Sprintf("<?php\n// Laravel Public Entrypoint — %s (TulparOS)\necho '<h1>%s — Laravel Hazır (public/)</h1>';\n", domainName, domainName)), 0o640)
	case "coming_soon":
		html := fmt.Sprintf(`<!doctype html>
<html lang="tr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s — Yakında Yayında</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,sans-serif;background:#0b0d11;color:#e2e8f0}main{max-width:460px;padding:34px;border:1px solid #242b38;border-radius:14px;background:#12161f;text-align:center}h1{margin:0 0 10px;font-size:22px}p{margin:0;color:#94a3b8;line-height:1.6}</style>
</head><body><main><h1>%s</h1><p>Çok yakında yayındayız. Sitemiz TulparOS üzerinde hazırlanıyor.</p></main></body></html>`, domainName, domainName)
		_ = os.WriteFile(filepath.Join(docRoot, "index.html"), []byte(html), 0o640)
	case "static_spa":
		html := fmt.Sprintf(`<!doctype html>
<html lang="tr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,sans-serif;background:#0b0d11;color:#e2e8f0}</style>
</head><body><div id="root"><h1>%s — Static / SPA Hazır</h1></div></body></html>`, domainName, domainName)
		_ = os.WriteFile(filepath.Join(docRoot, "index.html"), []byte(html), 0o640)
	}
}

// CloneDomainToSubdomain provisions a new subdomain under source (or source's parent) and copies site files & web settings.
func (s *Service) CloneDomainToSubdomain(ctx context.Context, owner *User, source *Domain, sitesBaseDir, prefix string, copyFiles bool) (*Domain, int, error) {
	parent := source
	if source.ParentDomainID != "" {
		if p, err := s.GetDomain(ctx, source.ParentDomainID); err == nil {
			parent = p
		}
	}
	cloned, err := s.CreateSubdomain(ctx, owner, parent, sitesBaseDir, prefix, "subdomain", source.RuntimeType, source.RuntimeVersion, source.ProxyTarget)
	if err != nil {
		return nil, 0, err
	}
	// Copy custom subpath, security headers, directory listing, and PHP settings
	cloned.CustomRootSubpath = source.CustomRootSubpath
	cloned.SecurityHeaders = source.SecurityHeaders
	cloned.DirectoryListing = source.DirectoryListing
	cloned.PHPExtensions = source.PHPExtensions
	cloned.PHPSettings = source.PHPSettings
	if upd, uErr := s.UpdateDomain(ctx, cloned.ID, *cloned); uErr == nil {
		cloned = upd
	}
	_, _ = s.UpdateDomainPHPSettings(ctx, cloned, source.PHPSettings)

	copiedCount := 0
	if copyFiles {
		_ = os.Remove(filepath.Join(cloned.DocumentRoot, "index.html"))
		_ = filepath.Walk(source.DocumentRoot, func(p string, st os.FileInfo, wErr error) error {
			if wErr != nil || st == nil || st.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			rel, rErr := filepath.Rel(source.DocumentRoot, p)
			if rErr != nil || rel == "." {
				return nil
			}
			target := filepath.Join(cloned.DocumentRoot, rel)
			if st.IsDir() {
				return os.MkdirAll(target, 0o750)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return nil
			}
			in, err := os.Open(p)
			if err != nil {
				return nil
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
			if err != nil {
				_ = in.Close()
				return nil
			}
			if _, err := io.Copy(out, in); err == nil {
				copiedCount++
			}
			_ = out.Close()
			_ = in.Close()
			return nil
		})
	}
	return cloned, copiedCount, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
