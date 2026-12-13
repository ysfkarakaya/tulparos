package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/netguard"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

const (
	RoleAdmin    = "admin"
	RoleReseller = "reseller"
	RoleCustomer = "customer"
)

// Branding holds White-Label customization for admins and resellers.
type Branding struct {
	BrandName   string `json:"brand_name,omitempty"`
	AccentColor string `json:"accent_color,omitempty"`
	NS1         string `json:"ns1,omitempty"`
	NS2         string `json:"ns2,omitempty"`
}

// User represents an Admin, Reseller, or Customer account.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	ParentID     string    `json:"parent_id,omitempty"`
	Status       string    `json:"status"`
	TOTPEnabled  bool      `json:"totp_enabled"`
	Locale       string    `json:"locale"`
	Branding     Branding  `json:"branding"`
	PackageID    string    `json:"package_id,omitempty"`
	PackageName  string    `json:"package_name,omitempty"`
	Quota        *QuotaUse `json:"quota,omitempty"`
	CreatedAt    string    `json:"created_at"`
}

// Package defines hosting quotas, inode limits, soft/hard enforcement, and runtime limits.
type Package struct {
	ID              string   `json:"id"`
	OwnerID         string   `json:"owner_id"`
	Name            string   `json:"name"`
	DiskMB          int      `json:"disk_mb"`
	BandwidthMB     int      `json:"bandwidth_mb"`
	MaxInodes       int      `json:"max_inodes"`
	QuotaPolicy     string   `json:"quota_policy"` // soft | hard
	MaxDomains      int      `json:"max_domains"`
	MaxSubdomains   int      `json:"max_subdomains"`
	MaxDatabases    int      `json:"max_databases"`
	MaxMailboxes    int      `json:"max_mailboxes"`
	HourlyMailLimit int      `json:"hourly_mail_limit"`
	MaxFTPAccounts  int      `json:"max_ftp_accounts"`
	MaxCronJobs     int      `json:"max_cron_jobs"`
	CPULimitPct     int      `json:"cpu_limit_pct"`
	RAMLimitMB      int      `json:"ram_limit_mb"`
	AllowedRuntimes []string `json:"allowed_runtimes"`
	CreatedAt       string   `json:"created_at"`
}

// QuotaUse summarizes live resource usage against package limits.
type QuotaUse struct {
	UsedDiskMB      int    `json:"used_disk_mb"`
	DiskMB          int    `json:"disk_mb"`
	UsedBandwidthMB int    `json:"used_bandwidth_mb"`
	BandwidthMB     int    `json:"bandwidth_mb"`
	UsedInodes      int    `json:"used_inodes"`
	MaxInodes       int    `json:"max_inodes"`
	UsedDomains     int    `json:"used_domains"`
	MaxDomains      int    `json:"max_domains"`
	UsedDatabases   int    `json:"used_databases"`
	MaxDatabases    int    `json:"max_databases"`
	UsedMailboxes   int    `json:"used_mailboxes"`
	MaxMailboxes    int    `json:"max_mailboxes"`
	QuotaPolicy     string `json:"quota_policy"`
	WarningLevel    string `json:"warning_level"` // ok | warn80 | warn95 | exceeded
}

// APIKey represents a scoped automation key (WHMCS / WISECP / FOSSBilling).
type APIKey struct {
	ID         string   `json:"id"`
	UserID     string   `json:"user_id"`
	Name       string   `json:"name"`
	KeyPrefix  string   `json:"key_prefix"`
	Scopes     []string `json:"scopes"`
	LastUsedAt string   `json:"last_used_at,omitempty"`
	CreatedAt  string   `json:"created_at"`
}

// Webhook represents an outbound HMAC-signed webhook subscription.
type Webhook struct {
	ID         string   `json:"id"`
	UserID     string   `json:"user_id"`
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Events     []string `json:"events"`
	Enabled    bool     `json:"enabled"`
	LastStatus int      `json:"last_status"`
	CreatedAt  string   `json:"created_at"`
}

// NotificationTemplate represents a customizable welcome/SSL/quota notification template.
type NotificationTemplate struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	EventKey  string `json:"event_key"`
	Locale    string `json:"locale"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updated_at"`
}

// AuthContext describes the authenticated user and optional impersonator.
type AuthContext struct {
	User         User     `json:"user"`
	Impersonator *User    `json:"impersonator,omitempty"`
	SessionHash  string
	IsAPIKey     bool     `json:"-"`
	APIKeyScopes []string `json:"-"`
}

// Service implements TulparOS Faz 2 multi-tenant core domain logic.
type Service struct {
	store *db.Store
	vault *secrets.Vault
}

// NewService constructs a core domain Service.
func NewService(store *db.Store, vault *secrets.Vault) *Service {
	return &Service{store: store, vault: vault}
}

// NeedsSetup returns true when no admin user exists yet.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	var count int
	err := s.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE role = 'admin'`).Scan(&count)
	return count == 0, err
}

// SetupAdmin creates the initial root admin account, default hosting packages, and default templates.
func (s *Service) SetupAdmin(ctx context.Context, username, email, password, locale string, seedDemo bool) (*User, error) {
	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return nil, err
	}
	if !needs {
		return nil, errors.New("initial setup already completed")
	}

	username = strings.TrimSpace(strings.ToLower(username))
	email = strings.TrimSpace(strings.ToLower(email))
	if username == "" || email == "" {
		return nil, errors.New("username and email are required")
	}
	if locale != "en" {
		locale = "tr"
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}

	adminID := uuid.NewString()
	_, err = s.store.Writer.ExecContext(
		ctx,
		`INSERT INTO users (id, username, email, password_hash, role, status, locale) VALUES (?, ?, ?, ?, 'admin', 'active', ?)`,
		adminID, username, email, hash, locale,
	)
	if err != nil {
		return nil, fmt.Errorf("create admin: %w", err)
	}

	// Create default starter packages.
	starterPkg, _ := s.CreatePackage(ctx, Package{
		OwnerID:         adminID,
		Name:            "Starter Web",
		DiskMB:          5120,
		BandwidthMB:     51200,
		MaxInodes:       100000,
		QuotaPolicy:     "soft",
		MaxDomains:      2,
		MaxSubdomains:   10,
		MaxDatabases:    3,
		MaxMailboxes:    5,
		HourlyMailLimit: 50,
		MaxFTPAccounts:  2,
		MaxCronJobs:     5,
		CPULimitPct:     100,
		RAMLimitMB:      512,
		AllowedRuntimes: []string{"static", "php"},
	})
	proPkg, _ := s.CreatePackage(ctx, Package{
		OwnerID:         adminID,
		Name:            "Pro Business",
		DiskMB:          25600,
		BandwidthMB:     256000,
		MaxInodes:       350000,
		QuotaPolicy:     "hard",
		MaxDomains:      15,
		MaxSubdomains:   50,
		MaxDatabases:    20,
		MaxMailboxes:    40,
		HourlyMailLimit: 200,
		MaxFTPAccounts:  15,
		MaxCronJobs:     20,
		CPULimitPct:     200,
		RAMLimitMB:      2048,
		AllowedRuntimes: []string{"static", "php", "node", "python"},
	})

	// Seed default Turkish & English notification templates.
	_ = s.UpsertTemplate(ctx, NotificationTemplate{
		OwnerID:  adminID,
		EventKey: "account.welcome",
		Locale:   "tr",
		Subject:  "TulparOS Hosting Hesabınız Hazır",
		Body:     "Merhaba {{username}}, hosting hesabınız aktif edildi. Panel: {{panel_url}} | NS1: {{ns1}} | NS2: {{ns2}}",
	})
	_ = s.UpsertTemplate(ctx, NotificationTemplate{
		OwnerID:  adminID,
		EventKey: "quota.warning",
		Locale:   "tr",
		Subject:  "Kota Uyarısı: Disk veya Inode %80 Üzerinde",
		Body:     "Merhaba {{username}}, paket kullanımınız %{{percent}} seviyesine ulaştı.",
	})
	_ = s.UpsertTemplate(ctx, NotificationTemplate{
		OwnerID:  adminID,
		EventKey: "account.welcome",
		Locale:   "en",
		Subject:  "Your TulparOS Hosting Account Is Ready",
		Body:     "Hello {{username}}, your hosting account is active. Panel: {{panel_url}} | NS1: {{ns1}} | NS2: {{ns2}}",
	})

	if seedDemo && starterPkg != nil && proPkg != nil {
		s.seedSandboxDemo(ctx, adminID, starterPkg.ID, proPkg.ID)
	}

	s.RecordAudit(ctx, username, "", "setup.completed", "admin", "127.0.0.1", `{"demo":`+fmt.Sprintf("%v", seedDemo)+`}`)
	return s.GetUserByID(ctx, adminID)
}

func (s *Service) seedSandboxDemo(ctx context.Context, adminID, starterPkgID, proPkgID string) {
	reseller, err := s.CreateUser(ctx, adminID, "anadolu_bayi", "bayi@anadolucloud.test", "DemoBayi#2026", RoleReseller, proPkgID, "tr")
	if err == nil && reseller != nil {
		_ = s.UpdateBranding(ctx, reseller.ID, Branding{
			BrandName:   "AnadoluCloud Hosting",
			AccentColor: "#0ea5e9",
			NS1:         "ns1.anadolucloud.test",
			NS2:         "ns2.anadolucloud.test",
		})
		if c1, err := s.CreateUser(ctx, reseller.ID, "ahmet_web", "ahmet@ornek.test", "DemoUser#2026", RoleCustomer, starterPkgID, "tr"); err == nil {
			_, _ = s.store.Writer.ExecContext(ctx,
				`UPDATE subscriptions SET used_disk_mb=4250, used_bandwidth_mb=31200, used_inodes=68400, used_domains=2, used_databases=2, used_mailboxes=4 WHERE user_id=?`, c1.ID)
		}
		if c2, err := s.CreateUser(ctx, reseller.ID, "elif_shop", "elif@butik.test", "DemoUser#2026", RoleCustomer, proPkgID, "tr"); err == nil {
			_, _ = s.store.Writer.ExecContext(ctx,
				`UPDATE subscriptions SET used_disk_mb=8120, used_bandwidth_mb=94100, used_inodes=112000, used_domains=3, used_databases=4, used_mailboxes=8 WHERE user_id=?`, c2.ID)
		}
	}
	if direct, err := s.CreateUser(ctx, adminID, "kurumsal_app", "ops@kurumsal.test", "DemoUser#2026", RoleCustomer, proPkgID, "en"); err == nil {
		_, _ = s.store.Writer.ExecContext(ctx,
			`UPDATE subscriptions SET used_disk_mb=24600, used_bandwidth_mb=210000, used_inodes=334000, used_domains=6, used_databases=5, used_mailboxes=14 WHERE user_id=?`, direct.ID)
	}
}

// Authenticate verifies username/email, password, optional TOTP code, and creates a session token.
func (s *Service) Authenticate(ctx context.Context, login, password, totpCode, ip, ua string) (token string, user *User, totpRequired bool, err error) {
	login = strings.TrimSpace(strings.ToLower(login))
	var id, passHash, status string
	var totpEnc sql.NullString
	var totpEnabled int

	err = s.store.Reader.QueryRowContext(
		ctx,
		`SELECT id, password_hash, status, totp_secret_enc, totp_enabled FROM users WHERE username = ? OR email = ?`,
		login, login,
	).Scan(&id, &passHash, &status, &totpEnc, &totpEnabled)
	if err != nil {
		return "", nil, false, errors.New("invalid credentials")
	}
	if status == "suspended" {
		return "", nil, false, errors.New("account is suspended")
	}
	if !auth.VerifyPassword(password, passHash) {
		return "", nil, false, errors.New("invalid credentials")
	}

	if totpEnabled == 1 && totpEnc.Valid && totpEnc.String != "" {
		if strings.TrimSpace(totpCode) == "" {
			return "", nil, true, nil
		}
		secret, err := s.vault.Decrypt(totpEnc.String)
		if err != nil || !auth.VerifyTOTP(totpCode, secret) {
			return "", nil, false, errors.New("invalid 2FA code")
		}
	}

	plain, hash, err := auth.GenerateToken(32)
	if err != nil {
		return "", nil, false, err
	}
	expires := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	_, err = s.store.Writer.ExecContext(
		ctx,
		`INSERT INTO sessions (token_hash, user_id, ip_address, user_agent, expires_at) VALUES (?, ?, ?, ?, ?)`,
		hash, id, ip, ua, expires,
	)
	if err != nil {
		return "", nil, false, err
	}
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return "", nil, false, err
	}
	s.RecordAudit(ctx, u.Username, "", "auth.login", u.Username, ip, "")
	return plain, u, false, nil
}

// ResolveSession validates a session cookie/token and loads user + optional impersonator.
func (s *Service) ResolveSession(ctx context.Context, rawToken string) (*AuthContext, error) {
	if rawToken == "" {
		return nil, errors.New("empty token")
	}
	tokenHash := auth.HashToken(rawToken)
	var userID, expiresAt string
	var impID sql.NullString

	err := s.store.Reader.QueryRowContext(
		ctx,
		`SELECT user_id, impersonator_id, expires_at FROM sessions WHERE token_hash = ?`,
		tokenHash,
	).Scan(&userID, &impID, &expiresAt)
	if err != nil {
		return nil, errors.New("session not found")
	}
	if exp, err := time.Parse(time.RFC3339, expiresAt); err == nil && time.Now().UTC().After(exp) {
		_, _ = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
		return nil, errors.New("session expired")
	}

	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ac := &AuthContext{User: *user, SessionHash: tokenHash}
	if impID.Valid && impID.String != "" {
		if imp, err := s.GetUserByID(ctx, impID.String); err == nil {
			ac.Impersonator = imp
		}
	}
	return ac, nil
}

// ResolveAPIKey validates an X-API-Key automation key and resolves its owner and granted scopes.
func (s *Service) ResolveAPIKey(ctx context.Context, rawKey string) (*AuthContext, error) {
	if rawKey == "" {
		return nil, errors.New("empty api key")
	}
	hash := auth.HashToken(rawKey)
	var keyID, userID, scopesJSON string
	err := s.store.Reader.QueryRowContext(ctx, `SELECT id, user_id, COALESCE(scopes_json, '[]') FROM api_keys WHERE key_hash = ?`, hash).Scan(&keyID, &userID, &scopesJSON)
	if err != nil {
		return nil, errors.New("invalid api key")
	}
	var scopes []string
	_ = json.Unmarshal([]byte(scopesJSON), &scopes)
	_, _ = s.store.Writer.ExecContext(ctx, `UPDATE api_keys SET last_used_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, keyID)
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.Status == "suspended" {
		return nil, errors.New("account suspended")
	}
	return &AuthContext{User: *u, IsAPIKey: true, APIKeyScopes: scopes}, nil
}

// Logout deletes the active session row.
func (s *Service) Logout(ctx context.Context, sessionHash string) error {
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, sessionHash)
	return err
}

// SessionInfo describes an active login session (never exposes raw token or full hash).
type SessionInfo struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	IPAddress string `json:"ip_address"`
	UserAgent string `json:"user_agent"`
	Current   bool   `json:"current"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

// CreatePrimaryAdminSession creates a 24h interactive session for the primary active admin (used by single-use Magic Login).
func (s *Service) CreatePrimaryAdminSession(ctx context.Context, ip, ua string) (string, *User, error) {
	var id string
	err := s.store.Reader.QueryRowContext(ctx, `
		SELECT id FROM users WHERE role = 'admin' AND status = 'active' ORDER BY created_at ASC LIMIT 1
	`).Scan(&id)
	if err != nil {
		return "", nil, errors.New("no active admin account found")
	}
	plain, hash, err := auth.GenerateToken(32)
	if err != nil {
		return "", nil, err
	}
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, ip_address, user_agent, expires_at) VALUES (?, ?, ?, ?, ?)
	`, hash, id, ip, ua, expiresAt); err != nil {
		return "", nil, err
	}
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	s.RecordAudit(ctx, u.Username, "", "auth.magic_login", u.Username, ip, "")
	return plain, u, nil
}

// ListActiveSessions lists active sessions (Admin sees all; Reseller/Customer see their own).
func (s *Service) ListActiveSessions(ctx context.Context, ac *AuthContext) ([]SessionInfo, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now)

	var rows *sql.Rows
	var err error
	if ac.User.Role == RoleAdmin {
		rows, err = s.store.Reader.QueryContext(ctx, `
			SELECT s.token_hash, s.user_id, u.username, u.role, COALESCE(s.ip_address,''), COALESCE(s.user_agent,''), s.created_at, s.expires_at
			FROM sessions s JOIN users u ON u.id = s.user_id
			ORDER BY s.created_at DESC LIMIT 100
		`)
	} else {
		rows, err = s.store.Reader.QueryContext(ctx, `
			SELECT s.token_hash, s.user_id, u.username, u.role, COALESCE(s.ip_address,''), COALESCE(s.user_agent,''), s.created_at, s.expires_at
			FROM sessions s JOIN users u ON u.id = s.user_id
			WHERE s.user_id = ?
			ORDER BY s.created_at DESC LIMIT 50
		`, ac.User.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []SessionInfo{}
	for rows.Next() {
		var th string
		var si SessionInfo
		if rows.Scan(&th, &si.UserID, &si.Username, &si.Role, &si.IPAddress, &si.UserAgent, &si.CreatedAt, &si.ExpiresAt) == nil {
			if len(th) > 16 {
				si.ID = th[:16]
			} else {
				si.ID = th
			}
			si.Current = ac.SessionHash != "" && th == ac.SessionHash
			out = append(out, si)
		}
	}
	return out, nil
}

// RevokeSessionByID deletes a session by its ID prefix (enforcing tenant ownership unless Admin).
func (s *Service) RevokeSessionByID(ctx context.Context, ac *AuthContext, idPrefix string) error {
	if len(idPrefix) < 8 {
		return errors.New("invalid session id")
	}
	if ac.User.Role == RoleAdmin {
		_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash LIKE ?`, idPrefix+"%")
		return err
	}
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash LIKE ? AND user_id = ?`, idPrefix+"%", ac.User.ID)
	return err
}

// RevokeAllSessions revokes all active sessions (for Admin: system-wide; for others: own sessions), optionally keeping current.
func (s *Service) RevokeAllSessions(ctx context.Context, actor *User, keepSessionHash string) (int64, error) {
	var res sql.Result
	var err error
	if actor == nil || actor.Role == RoleAdmin {
		if keepSessionHash != "" {
			res, err = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash != ?`, keepSessionHash)
		} else {
			res, err = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions`)
		}
	} else {
		if keepSessionHash != "" {
			res, err = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, actor.ID, keepSessionHash)
		} else {
			res, err = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, actor.ID)
		}
	}
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// Impersonate switches the active session to a managed target user (Admin->any, Reseller->own customer).
func (s *Service) Impersonate(ctx context.Context, ac *AuthContext, targetUserID, ip string) (*User, error) {
	if ac.SessionHash == "" {
		return nil, errors.New("impersonation requires an interactive session")
	}
	actor := ac.User
	if ac.Impersonator != nil {
		actor = *ac.Impersonator
	}
	target, err := s.GetUserByID(ctx, targetUserID)
	if err != nil {
		return nil, errors.New("target user not found")
	}
	if !CanManageUser(&actor, target) {
		return nil, errors.New("forbidden: cannot impersonate this account")
	}

	_, err = s.store.Writer.ExecContext(
		ctx,
		`UPDATE sessions SET user_id = ?, impersonator_id = ? WHERE token_hash = ?`,
		target.ID, actor.ID, ac.SessionHash,
	)
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, target.Username, actor.Username, "auth.impersonate_start", target.Username, ip, "")
	return target, nil
}

// StopImpersonate restores the session back to the original Admin/Reseller account.
func (s *Service) StopImpersonate(ctx context.Context, ac *AuthContext, ip string) (*User, error) {
	if ac.Impersonator == nil || ac.SessionHash == "" {
		return nil, errors.New("not currently impersonating")
	}
	_, err := s.store.Writer.ExecContext(
		ctx,
		`UPDATE sessions SET user_id = ?, impersonator_id = NULL WHERE token_hash = ?`,
		ac.Impersonator.ID, ac.SessionHash,
	)
	if err != nil {
		return nil, err
	}
	s.RecordAudit(ctx, ac.User.Username, ac.Impersonator.Username, "auth.impersonate_stop", ac.User.Username, ip, "")
	return s.GetUserByID(ctx, ac.Impersonator.ID)
}

// CanManageUser enforces strict 3-tier RBAC hierarchy (Admin -> Reseller -> Customer).
func CanManageUser(actor, target *User) bool {
	if actor == nil || target == nil || actor.ID == target.ID {
		return false
	}
	if actor.Role == RoleAdmin {
		return target.Role != RoleAdmin
	}
	if actor.Role == RoleReseller {
		return target.Role == RoleCustomer && target.ParentID == actor.ID
	}
	return false
}

// CreateUser provisions a Reseller or Customer under parentID and optionally assigns a Package.
func (s *Service) CreateUser(ctx context.Context, parentID, username, email, password, role, packageID, locale string) (*User, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	email = strings.TrimSpace(strings.ToLower(email))
	if username == "" || email == "" {
		return nil, errors.New("username and email are required")
	}
	if role != RoleReseller && role != RoleCustomer {
		return nil, errors.New("role must be reseller or customer")
	}
	if locale != "en" {
		locale = "tr"
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}

	id := uuid.NewString()
	_, err = s.store.Writer.ExecContext(
		ctx,
		`INSERT INTO users (id, username, email, password_hash, role, parent_id, status, locale) VALUES (?, ?, ?, ?, ?, ?, 'active', ?)`,
		id, username, email, hash, role, parentID, locale,
	)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	if packageID != "" {
		_, err = s.store.Writer.ExecContext(
			ctx,
			`INSERT INTO subscriptions (user_id, package_id) VALUES (?, ?)`,
			id, packageID,
		)
		if err != nil {
			return nil, fmt.Errorf("assign package: %w", err)
		}
	}

	return s.GetUserByID(ctx, id)
}

// GetUserByID fetches a user together with subscription package and evaluated quota warning level.
func (s *Service) GetUserByID(ctx context.Context, id string) (*User, error) {
	var u User
	var parentID sql.NullString
	var totpEnabled int
	var brandJSON string
	var pkgID, pkgName, policy sql.NullString
	var diskMB, bwMB, maxInodes, maxDom, maxDB, maxMail sql.NullInt64
	var usedDisk, usedBW, usedInodes, usedDom, usedDB, usedMail sql.NullInt64

	err := s.store.Reader.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.email, u.role, u.parent_id, u.status, u.totp_enabled, u.locale, u.branding_json, u.created_at,
		       p.id, p.name, p.disk_mb, p.bandwidth_mb, p.max_inodes, p.quota_policy, p.max_domains, p.max_databases, p.max_mailboxes,
		       sub.used_disk_mb, sub.used_bandwidth_mb, sub.used_inodes, sub.used_domains, sub.used_databases, sub.used_mailboxes
		FROM users u
		LEFT JOIN subscriptions sub ON sub.user_id = u.id
		LEFT JOIN packages p ON p.id = sub.package_id
		WHERE u.id = ?
	`, id).Scan(
		&u.ID, &u.Username, &u.Email, &u.Role, &parentID, &u.Status, &totpEnabled, &u.Locale, &brandJSON, &u.CreatedAt,
		&pkgID, &pkgName, &diskMB, &bwMB, &maxInodes, &policy, &maxDom, &maxDB, &maxMail,
		&usedDisk, &usedBW, &usedInodes, &usedDom, &usedDB, &usedMail,
	)
	if err != nil {
		return nil, err
	}
	if parentID.Valid {
		u.ParentID = parentID.String
	}
	u.TOTPEnabled = totpEnabled == 1
	_ = json.Unmarshal([]byte(brandJSON), &u.Branding)

	if pkgID.Valid {
		u.PackageID = pkgID.String
		u.PackageName = pkgName.String
		q := &QuotaUse{
			UsedDiskMB:      int(usedDisk.Int64),
			DiskMB:          int(diskMB.Int64),
			UsedBandwidthMB: int(usedBW.Int64),
			BandwidthMB:     int(bwMB.Int64),
			UsedInodes:      int(usedInodes.Int64),
			MaxInodes:       int(maxInodes.Int64),
			UsedDomains:     int(usedDom.Int64),
			MaxDomains:      int(maxDom.Int64),
			UsedDatabases:   int(usedDB.Int64),
			MaxDatabases:    int(maxDB.Int64),
			UsedMailboxes:   int(usedMail.Int64),
			MaxMailboxes:    int(maxMail.Int64),
			QuotaPolicy:     policy.String,
		}
		q.WarningLevel = EvaluateQuotaWarning(q)
		u.Quota = q
	}
	return &u, nil
}

// EvaluateQuotaWarning computes ok / warn80 / warn95 / exceeded across disk, bandwidth, and inodes (plan.md §11.1).
func EvaluateQuotaWarning(q *QuotaUse) string {
	maxPct := 0.0
	check := func(used, limit int) {
		if limit > 0 {
			pct := (float64(used) / float64(limit)) * 100.0
			if pct > maxPct {
				maxPct = pct
			}
		}
	}
	check(q.UsedDiskMB, q.DiskMB)
	check(q.UsedBandwidthMB, q.BandwidthMB)
	check(q.UsedInodes, q.MaxInodes)

	switch {
	case maxPct >= 100:
		return "exceeded"
	case maxPct >= 95:
		return "warn95"
	case maxPct >= 80:
		return "warn80"
	default:
		return "ok"
	}
}

// ListUsers returns accounts visible to actor (Admin sees all; Reseller sees self + own customers).
func (s *Service) ListUsers(ctx context.Context, actor *User) ([]User, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == RoleAdmin {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT id FROM users ORDER BY CASE role WHEN 'admin' THEN 0 WHEN 'reseller' THEN 1 ELSE 2 END, created_at DESC`)
	} else if actor.Role == RoleReseller {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT id FROM users WHERE id = ? OR parent_id = ? ORDER BY created_at DESC`, actor.ID, actor.ID)
	} else {
		rows, err = s.store.Reader.QueryContext(ctx, `SELECT id FROM users WHERE id = ?`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}

	users := make([]User, 0, len(ids))
	for _, id := range ids {
		if u, err := s.GetUserByID(ctx, id); err == nil {
			users = append(users, *u)
		}
	}
	return users, nil
}

// SetUserStatus suspends or unsuspends an account (with RBAC check and impersonation audit).
func (s *Service) SetUserStatus(ctx context.Context, actor *User, impersonatedBy, targetID, status, ip string) (*User, error) {
	if status != "active" && status != "suspended" {
		return nil, errors.New("status must be active or suspended")
	}
	target, err := s.GetUserByID(ctx, targetID)
	if err != nil {
		return nil, errors.New("user not found")
	}
	if !CanManageUser(actor, target) {
		return nil, errors.New("forbidden")
	}
	_, err = s.store.Writer.ExecContext(ctx, `UPDATE users SET status = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, status, targetID)
	if err != nil {
		return nil, err
	}
	if status == "suspended" {
		// Invalidate active sessions of suspended user immediately.
		_, _ = s.store.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND impersonator_id IS NULL`, targetID)
	}
	s.RecordAudit(ctx, actor.Username, impersonatedBy, "user."+status, target.Username, ip, "")
	return s.GetUserByID(ctx, targetID)
}

// UpdateBranding saves White-Label branding for an Admin or Reseller.
func (s *Service) UpdateBranding(ctx context.Context, userID string, b Branding) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = s.store.Writer.ExecContext(ctx, `UPDATE users SET branding_json = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, string(raw), userID)
	return err
}

// BeginTOTPSetup generates a new TOTP secret, encrypts it in Secrets Vault, and stores it pending verification.
func (s *Service) BeginTOTPSetup(ctx context.Context, userID, username string) (secret, otpURL string, err error) {
	secret, otpURL, err = auth.GenerateTOTP(username)
	if err != nil {
		return "", "", err
	}
	enc, err := s.vault.Encrypt(secret)
	if err != nil {
		return "", "", err
	}
	_, err = s.store.Writer.ExecContext(ctx, `UPDATE users SET totp_secret_enc = ?, totp_enabled = 0 WHERE id = ?`, enc, userID)
	return secret, otpURL, err
}

// ConfirmTOTP verifies a 6-digit code and activates 2FA on the user account.
func (s *Service) ConfirmTOTP(ctx context.Context, userID, code string) error {
	var enc sql.NullString
	if err := s.store.Reader.QueryRowContext(ctx, `SELECT totp_secret_enc FROM users WHERE id = ?`, userID).Scan(&enc); err != nil || !enc.Valid {
		return errors.New("2FA setup not initiated")
	}
	secret, err := s.vault.Decrypt(enc.String)
	if err != nil || !auth.VerifyTOTP(code, secret) {
		return errors.New("invalid 2FA verification code")
	}
	_, err = s.store.Writer.ExecContext(ctx, `UPDATE users SET totp_enabled = 1 WHERE id = ?`, userID)
	return err
}

// VerifyUserPasswordOrTOTP verifies either the user's current password or a valid 6-digit TOTP code.
func (s *Service) VerifyUserPasswordOrTOTP(ctx context.Context, userID, password, totpCode string) error {
	password = strings.TrimSpace(password)
	totpCode = strings.TrimSpace(totpCode)
	if password == "" && totpCode == "" {
		return errors.New("current password or 2FA verification code is required")
	}
	var passHash string
	var encSecret sql.NullString
	if err := s.store.Reader.QueryRowContext(ctx, `SELECT password_hash, totp_secret_enc FROM users WHERE id = ?`, userID).Scan(&passHash, &encSecret); err != nil {
		return errors.New("user not found")
	}
	if password != "" && auth.VerifyPassword(password, passHash) {
		return nil
	}
	if totpCode != "" && encSecret.Valid && encSecret.String != "" {
		if secret, err := s.vault.Decrypt(encSecret.String); err == nil && auth.VerifyTOTP(totpCode, secret) {
			return nil
		}
	}
	return errors.New("invalid password or 2FA verification code")
}

// DisableTOTP turns off 2FA for a user.
func (s *Service) DisableTOTP(ctx context.Context, userID string) error {
	_, err := s.store.Writer.ExecContext(ctx, `UPDATE users SET totp_enabled = 0, totp_secret_enc = NULL WHERE id = ?`, userID)
	return err
}

// CreatePackage adds a new hosting package with disk, bandwidth, inode, mail, and CPU/RAM quotas.
func (s *Service) CreatePackage(ctx context.Context, p Package) (*Package, error) {
	if strings.TrimSpace(p.Name) == "" {
		return nil, errors.New("package name is required")
	}
	if p.QuotaPolicy != "hard" {
		p.QuotaPolicy = "soft"
	}
	if len(p.AllowedRuntimes) == 0 {
		p.AllowedRuntimes = []string{"static", "php"}
	}
	rtJSON, _ := json.Marshal(p.AllowedRuntimes)
	p.ID = uuid.NewString()
	_, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO packages (
			id, owner_id, name, disk_mb, bandwidth_mb, max_inodes, quota_policy,
			max_domains, max_subdomains, max_databases, max_mailboxes, hourly_mail_limit,
			max_ftp_accounts, max_cron_jobs, cpu_limit_pct, ram_limit_mb, allowed_runtimes_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, p.ID, p.OwnerID, p.Name, p.DiskMB, p.BandwidthMB, p.MaxInodes, p.QuotaPolicy,
		p.MaxDomains, p.MaxSubdomains, p.MaxDatabases, p.MaxMailboxes, p.HourlyMailLimit,
		p.MaxFTPAccounts, p.MaxCronJobs, p.CPULimitPct, p.RAMLimitMB, string(rtJSON))
	if err != nil {
		return nil, err
	}
	p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	return &p, nil
}

// ListPackages lists all packages visible to actor.
func (s *Service) ListPackages(ctx context.Context, actor *User) ([]Package, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == RoleAdmin {
		rows, err = s.store.Reader.QueryContext(ctx, `
			SELECT id, owner_id, name, disk_mb, bandwidth_mb, max_inodes, quota_policy,
			       max_domains, max_subdomains, max_databases, max_mailboxes, hourly_mail_limit,
			       max_ftp_accounts, max_cron_jobs, cpu_limit_pct, ram_limit_mb, allowed_runtimes_json, created_at
			FROM packages ORDER BY created_at DESC`)
	} else {
		rows, err = s.store.Reader.QueryContext(ctx, `
			SELECT id, owner_id, name, disk_mb, bandwidth_mb, max_inodes, quota_policy,
			       max_domains, max_subdomains, max_databases, max_mailboxes, hourly_mail_limit,
			       max_ftp_accounts, max_cron_jobs, cpu_limit_pct, ram_limit_mb, allowed_runtimes_json, created_at
			FROM packages WHERE owner_id = ? OR owner_id IN (SELECT id FROM users WHERE role='admin') ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Package{}
	for rows.Next() {
		var p Package
		var rtJSON string
		if err := rows.Scan(
			&p.ID, &p.OwnerID, &p.Name, &p.DiskMB, &p.BandwidthMB, &p.MaxInodes, &p.QuotaPolicy,
			&p.MaxDomains, &p.MaxSubdomains, &p.MaxDatabases, &p.MaxMailboxes, &p.HourlyMailLimit,
			&p.MaxFTPAccounts, &p.MaxCronJobs, &p.CPULimitPct, &p.RAMLimitMB, &rtJSON, &p.CreatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(rtJSON), &p.AllowedRuntimes)
			out = append(out, p)
		}
	}
	return out, nil
}

// CreateAPIKey generates a new WHMCS/WISECP-compatible automation API key (plaintext returned once).
func (s *Service) CreateAPIKey(ctx context.Context, userID, name string, scopes []string) (plainKey string, rec *APIKey, err error) {
	if strings.TrimSpace(name) == "" {
		return "", nil, errors.New("API key name is required")
	}
	if len(scopes) == 0 {
		scopes = []string{"read", "write"}
	}
	raw, _, err := auth.GenerateToken(24)
	if err != nil {
		return "", nil, err
	}
	plainKey = "tlp_" + raw
	prefix := plainKey[:12]
	hash := auth.HashToken(plainKey)
	scopesJSON, _ := json.Marshal(scopes)
	id := uuid.NewString()

	_, err = s.store.Writer.ExecContext(ctx,
		`INSERT INTO api_keys (id, user_id, name, key_prefix, key_hash, scopes_json) VALUES (?, ?, ?, ?, ?, ?)`,
		id, userID, name, prefix, hash, string(scopesJSON),
	)
	if err != nil {
		return "", nil, err
	}
	return plainKey, &APIKey{
		ID: id, UserID: userID, Name: name, KeyPrefix: prefix, Scopes: scopes,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// ListAPIKeys lists keys owned by userID (never exposes raw secret).
func (s *Service) ListAPIKeys(ctx context.Context, userID string) ([]APIKey, error) {
	rows, err := s.store.Reader.QueryContext(ctx, `SELECT id, user_id, name, key_prefix, scopes_json, COALESCE(last_used_at, ''), created_at FROM api_keys WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		var scJSON string
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.KeyPrefix, &scJSON, &k.LastUsedAt, &k.CreatedAt); err == nil {
			_ = json.Unmarshal([]byte(scJSON), &k.Scopes)
			out = append(out, k)
		}
	}
	return out, nil
}

// DeleteAPIKey revokes an API key.
func (s *Service) DeleteAPIKey(ctx context.Context, userID, keyID string) error {
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM api_keys WHERE id = ? AND user_id = ?`, keyID, userID)
	return err
}

// CreateWebhook stores an encrypted-secret HMAC outbound webhook subscription.
func (s *Service) CreateWebhook(ctx context.Context, userID, name, targetURL string, events []string) (secret string, wh *Webhook, err error) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(targetURL) == "" {
		return "", nil, errors.New("webhook name and url are required")
	}
	allowPrivate := false
	if u, uErr := s.GetUserByID(ctx, userID); uErr == nil && u != nil && u.Role == RoleAdmin {
		allowPrivate = true
	}
	if _, err := netguard.ValidateOutboundURL(targetURL, allowPrivate); err != nil {
		return "", nil, fmt.Errorf("invalid webhook URL: %w", err)
	}
	if len(events) == 0 {
		events = []string{"*"}
	}
	raw, _, err := auth.GenerateToken(24)
	if err != nil {
		return "", nil, err
	}
	secret = "whsec_" + raw
	enc, err := s.vault.Encrypt(secret)
	if err != nil {
		return "", nil, err
	}
	evJSON, _ := json.Marshal(events)
	id := uuid.NewString()
	_, err = s.store.Writer.ExecContext(ctx,
		`INSERT INTO webhooks (id, user_id, name, url, secret_enc, events_json, enabled) VALUES (?, ?, ?, ?, ?, ?, 1)`,
		id, userID, name, targetURL, enc, string(evJSON),
	)
	if err != nil {
		return "", nil, err
	}
	return secret, &Webhook{
		ID: id, UserID: userID, Name: name, URL: targetURL, Events: events, Enabled: true,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// ListWebhooks lists outbound webhooks for userID.
func (s *Service) ListWebhooks(ctx context.Context, userID string) ([]Webhook, error) {
	rows, err := s.store.Reader.QueryContext(ctx, `SELECT id, user_id, name, url, events_json, enabled, last_status, created_at FROM webhooks WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Webhook{}
	for rows.Next() {
		var w Webhook
		var evJSON string
		var enabled int
		if err := rows.Scan(&w.ID, &w.UserID, &w.Name, &w.URL, &evJSON, &enabled, &w.LastStatus, &w.CreatedAt); err == nil {
			_ = json.Unmarshal([]byte(evJSON), &w.Events)
			w.Enabled = enabled == 1
			out = append(out, w)
		}
	}
	return out, nil
}

// DeleteWebhook deletes a webhook subscription.
func (s *Service) DeleteWebhook(ctx context.Context, userID, id string) error {
	_, err := s.store.Writer.ExecContext(ctx, `DELETE FROM webhooks WHERE id = ? AND user_id = ?`, id, userID)
	return err
}

// UpsertTemplate creates or updates a notification template.
func (s *Service) UpsertTemplate(ctx context.Context, tpl NotificationTemplate) error {
	if tpl.ID == "" {
		tpl.ID = uuid.NewString()
	}
	_, err := s.store.Writer.ExecContext(ctx, `
		INSERT INTO notification_templates (id, owner_id, event_key, locale, subject, body)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(owner_id, event_key, locale) DO UPDATE SET
			subject = excluded.subject,
			body = excluded.body,
			updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, tpl.ID, tpl.OwnerID, tpl.EventKey, tpl.Locale, tpl.Subject, tpl.Body)
	return err
}

// ListTemplates returns notification templates owned by userID.
func (s *Service) ListTemplates(ctx context.Context, ownerID string) ([]NotificationTemplate, error) {
	rows, err := s.store.Reader.QueryContext(ctx, `SELECT id, owner_id, event_key, locale, subject, body, updated_at FROM notification_templates WHERE owner_id = ? ORDER BY event_key, locale`, ownerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []NotificationTemplate{}
	for rows.Next() {
		var t NotificationTemplate
		if err := rows.Scan(&t.ID, &t.OwnerID, &t.EventKey, &t.Locale, &t.Subject, &t.Body, &t.UpdatedAt); err == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

// RecordAudit writes a structured entry into SQLite audit_logs.
func (s *Service) RecordAudit(ctx context.Context, actor, impersonatedBy, action, target, ip, details string) {
	_, _ = s.store.Writer.ExecContext(
		ctx,
		`INSERT INTO audit_logs (actor, impersonated_by, action, target, ip_address, details_json) VALUES (?, NULLIF(?, ''), ?, ?, ?, ?)`,
		actor, impersonatedBy, action, target, ip, details,
	)
}
