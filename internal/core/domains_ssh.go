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
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

var validDomainRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// Domain represents a managed web site / domain inside TulparOS Domain Hub.
type Domain struct {
	ID              string   `json:"id"`
	UserID          string   `json:"user_id"`
	NodeID          string   `json:"node_id"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	DocumentRoot    string   `json:"document_root"`
	RuntimeType     string   `json:"runtime_type"`
	RuntimeVersion  string   `json:"runtime_version"`
	ProxyTarget     string   `json:"proxy_target,omitempty"`
	PHPExtensions   []string `json:"php_extensions"`
	SSLEnabled      bool     `json:"ssl_enabled"`
	ForceHTTPS      bool     `json:"force_https"`
	MaintenanceMode bool     `json:"maintenance_mode"`
	IPAddress       string   `json:"ip_address"`
	Status          string   `json:"status"`
	CreatedAt       string   `json:"created_at"`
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

	docRoot := filepath.Join(sitesBaseDir, owner.Username, "domains", name, "public_html")
	if err := os.MkdirAll(docRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create site root: %w", err)
	}
	indexPath := filepath.Join(docRoot, "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		welcome := fmt.Sprintf("<!doctype html>\n<html><head><meta charset=\"utf-8\"><title>%s — TulparOS</title></head><body><h1>%s is live on TulparOS</h1></body></html>\n", name, name)
		_ = os.WriteFile(indexPath, []byte(welcome), 0o640)
	}

	extJSON, _ := json.Marshal(req.PHPExtensions)
	id := uuid.NewString()
	_, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO domains (
			id, user_id, node_id, name, type, document_root, runtime_type, runtime_version,
			proxy_target, php_extensions_json, ssl_enabled, force_https, maintenance_mode, ip_address, status
		) VALUES (?, ?, 'local', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active')
	`, id, owner.ID, name, req.Type, docRoot, req.RuntimeType, req.RuntimeVersion,
		req.ProxyTarget, string(extJSON), boolToInt(req.SSLEnabled), boolToInt(req.ForceHTTPS), boolToInt(req.MaintenanceMode), req.IPAddress)
	if err != nil {
		return nil, fmt.Errorf("create domain: %w", err)
	}

	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE subscriptions SET used_domains = (SELECT COUNT(1) FROM domains WHERE user_id = ?) WHERE user_id = ?`, owner.ID, owner.ID)
	return s.GetDomain(ctx, id)
}

// GetDomain fetches a single domain by ID.
func (s *Service) GetDomain(ctx context.Context, id string) (*Domain, error) {
	var d Domain
	var extJSON string
	var ssl, fhttps, maint int
	err := s.store.Reader.QueryRowContext(ctx, `
		SELECT id, user_id, node_id, name, type, document_root, runtime_type, runtime_version,
		       proxy_target, php_extensions_json, ssl_enabled, force_https, maintenance_mode, ip_address, status, created_at
		FROM domains WHERE id = ?
	`, id).Scan(
		&d.ID, &d.UserID, &d.NodeID, &d.Name, &d.Type, &d.DocumentRoot, &d.RuntimeType, &d.RuntimeVersion,
		&d.ProxyTarget, &extJSON, &ssl, &fhttps, &maint, &d.IPAddress, &d.Status, &d.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(extJSON), &d.PHPExtensions)
	d.SSLEnabled = ssl == 1
	d.ForceHTTPS = fhttps == 1
	d.MaintenanceMode = maint == 1
	return &d, nil
}

// ListDomains returns domains visible to actor (Admin sees all; Reseller sees own + customers; Customer sees own).
func (s *Service) ListDomains(ctx context.Context, actor *User) ([]Domain, error) {
	var rows *sql.Rows
	var err error
	const cols = `id, user_id, node_id, name, type, document_root, runtime_type, runtime_version,
	              proxy_target, php_extensions_json, ssl_enabled, force_https, maintenance_mode, ip_address, status, created_at`
	if actor.Role == RoleAdmin {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+cols+` FROM domains ORDER BY created_at DESC`)
	} else if actor.Role == RoleReseller {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+cols+` FROM domains WHERE user_id = ? OR user_id IN (SELECT id FROM users WHERE parent_id = ?) ORDER BY created_at DESC`, actor.ID, actor.ID)
	} else {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT `+cols+` FROM domains WHERE user_id = ? ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Domain{}
	for rows.Next() {
		var d Domain
		var extJSON string
		var ssl, fhttps, maint int
		if err := rows.Scan(
			&d.ID, &d.UserID, &d.NodeID, &d.Name, &d.Type, &d.DocumentRoot, &d.RuntimeType, &d.RuntimeVersion,
			&d.ProxyTarget, &extJSON, &ssl, &fhttps, &maint, &d.IPAddress, &d.Status, &d.CreatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(extJSON), &d.PHPExtensions)
			d.SSLEnabled = ssl == 1
			d.ForceHTTPS = fhttps == 1
			d.MaintenanceMode = maint == 1
			out = append(out, d)
		}
	}
	return out, nil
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

// UpdateDomain updates runtime, PHP extensions, SSL, force HTTPS, maintenance mode, or IP.
func (s *Service) UpdateDomain(ctx context.Context, id string, upd Domain) (*Domain, error) {
	extJSON, _ := json.Marshal(upd.PHPExtensions)
	_, err := s.store.Writer.ExecContext(ctx, `
		UPDATE domains SET
			runtime_type = ?, runtime_version = ?, proxy_target = ?, php_extensions_json = ?,
			ssl_enabled = ?, force_https = ?, maintenance_mode = ?, ip_address = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?
	`, upd.RuntimeType, upd.RuntimeVersion, upd.ProxyTarget, string(extJSON),
		boolToInt(upd.SSLEnabled), boolToInt(upd.ForceHTTPS), boolToInt(upd.MaintenanceMode), upd.IPAddress, id)
	if err != nil {
		return nil, err
	}
	return s.GetDomain(ctx, id)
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

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
