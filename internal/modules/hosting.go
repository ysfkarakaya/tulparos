package modules

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

var safeIdentRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{2,48}$`)

// DNSRecord represents a single authoritative DNS zone entry.
type DNSRecord struct {
	ID         string `json:"id"`
	DomainID   string `json:"domain_id"`
	RecordType string `json:"record_type"`
	Name       string `json:"name"`
	Value      string `json:"value"`
	TTL        int    `json:"ttl"`
	Priority   int    `json:"priority"`
	Proxied    bool   `json:"proxied"`
	CreatedAt  string `json:"created_at"`
}

// Mailbox represents a Stalwart-compatible domain email account with outbound abuse limits.
type Mailbox struct {
	ID                   string `json:"id"`
	DomainID             string `json:"domain_id"`
	Address              string `json:"address"`
	QuotaMB              int    `json:"quota_mb"`
	UsedMB               int    `json:"used_mb"`
	ForwardTo            string `json:"forward_to"`
	AutoresponderEnabled bool   `json:"autoresponder_enabled"`
	AutoresponderSubject string `json:"autoresponder_subject"`
	AutoresponderBody    string `json:"autoresponder_body"`
	HourlyLimit          int    `json:"hourly_limit"`
	Status               string `json:"status"`
	CreatedAt            string `json:"created_at"`
}

// SMTPRelayConfig stores Smarthost settings (Brevo, Mailgun, AWS SES) for Port-25 blocked hosts.
type SMTPRelayConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	HasPass  bool   `json:"has_password"`
}

// HostedDatabase represents a MariaDB, PostgreSQL, or Valkey (Redis) instance.
type HostedDatabase struct {
	ID           string  `json:"id"`
	UserID       string  `json:"user_id"`
	DomainID     string  `json:"domain_id,omitempty"`
	DomainName   string  `json:"domain_name,omitempty"`
	AppTag       string  `json:"app_tag,omitempty"`
	Engine       string  `json:"engine"` // mariadb | postgresql | valkey
	DBName       string  `json:"db_name"`
	DBUser       string  `json:"db_user"`
	Host         string  `json:"host"`
	Port         string  `json:"port"`
	RemoteAccess bool    `json:"remote_access"`
	Provisioned  bool    `json:"provisioned,omitempty"`
	SizeMB       float64 `json:"size_mb"`
	CreatedAt    string  `json:"created_at"`
}

// SFTPAccount represents a chroot SFTPGo account locked to a domain directory.
type SFTPAccount struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	DomainID  string `json:"domain_id,omitempty"`
	Username  string `json:"username"`
	HomeDir   string `json:"home_dir"`
	QuotaMB   int    `json:"quota_mb"`
	ReadOnly  bool   `json:"read_only"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// BackupRecord represents a Restic-compatible backup or quick site snapshot.
type BackupRecord struct {
	ID          string  `json:"id"`
	UserID      string  `json:"user_id"`
	DomainID    string  `json:"domain_id,omitempty"`
	DomainName  string  `json:"domain_name"`
	Engine      string  `json:"engine"`
	Target      string  `json:"target"`
	Scope       string  `json:"scope"`
	ArchivePath string  `json:"archive_path"`
	SizeMB      float64 `json:"size_mb"`
	SnapshotID  string  `json:"snapshot_id"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"created_at"`
}

// CronJob represents a scheduled task with Run Now and execution history (plan.md §11.1).
type CronJob struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	DomainID       string `json:"domain_id,omitempty"`
	Name           string `json:"name"`
	Schedule       string `json:"schedule"`
	Command        string `json:"command"`
	Enabled        bool   `json:"enabled"`
	LastRunAt      string `json:"last_run_at,omitempty"`
	LastExitCode   int    `json:"last_exit_code"`
	LastDurationMs int64  `json:"last_duration_ms"`
	LastOutput     string `json:"last_output"`
	CreatedAt      string `json:"created_at"`
}

// HostingService provides unified first-party hosting modules (DNS, Mail, DB, SFTP, Backup, Cron).
type HostingService struct {
	store      *db.Store
	vault      *secrets.Vault
	adapter    osadapter.OSAdapter
	backupsDir string
	cfRunner   *CloudflaredManager
	sandbox    bool
}

// NewHostingService constructs the Faz 4 hosting modules service.
func NewHostingService(store *db.Store, vault *secrets.Vault, backupsDir string) *HostingService {
	_ = os.MkdirAll(backupsDir, 0o750)
	binDir := filepath.Join(filepath.Dir(backupsDir), "bin")
	return &HostingService{
		store:      store,
		vault:      vault,
		adapter:    osadapter.NewSandbox(),
		backupsDir: backupsDir,
		cfRunner:   NewCloudflaredManager(binDir, true),
		sandbox:    true,
	}
}

// SetAdapter binds the live or sandbox OSAdapter for firewall & system operations.
func (h *HostingService) SetAdapter(adapter osadapter.OSAdapter) {
	if adapter != nil {
		h.adapter = adapter
	}
}

// SetSandboxMode toggles sandbox simulation vs live process management (e.g. cloudflared connectors).
func (h *HostingService) SetSandboxMode(sandbox bool) {
	h.sandbox = sandbox
	if h.cfRunner != nil {
		h.cfRunner.SetSandbox(sandbox)
	}
}

// --- 1. DNS Module (CoreDNS / Technitium / libdns / BIND Export) ---

func (h *HostingService) ListDNSRecords(ctx context.Context, domainID string) ([]DNSRecord, error) {
	rows, err := h.store.Reader.QueryContext(ctx,
		`SELECT id, domain_id, record_type, name, value, ttl, priority, proxied, created_at FROM dns_records WHERE domain_id = ? ORDER BY record_type, name`, domainID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []DNSRecord{}
	for rows.Next() {
		var r DNSRecord
		var prox int
		if err := rows.Scan(&r.ID, &r.DomainID, &r.RecordType, &r.Name, &r.Value, &r.TTL, &r.Priority, &prox, &r.CreatedAt); err == nil {
			r.Proxied = prox == 1
			out = append(out, r)
		}
	}
	return out, nil
}

func (h *HostingService) AddDNSRecord(ctx context.Context, r DNSRecord) (*DNSRecord, error) {
	r.RecordType = strings.ToUpper(strings.TrimSpace(r.RecordType))
	r.Name = strings.TrimSpace(r.Name)
	r.Value = strings.TrimSpace(r.Value)
	if r.Name == "" || r.Value == "" {
		return nil, errors.New("record name and value are required")
	}
	if r.TTL <= 0 {
		r.TTL = 3600
	}
	r.ID = uuid.NewString()
	prox := 0
	if r.Proxied {
		prox = 1
	}
	_, err := h.store.Writer.ExecContext(ctx,
		`INSERT INTO dns_records (id, domain_id, record_type, name, value, ttl, priority, proxied) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.DomainID, r.RecordType, r.Name, r.Value, r.TTL, r.Priority, prox,
	)
	if err != nil {
		return nil, err
	}
	r.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	return &r, nil
}

func (h *HostingService) DeleteDNSRecord(ctx context.Context, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM dns_records WHERE id = ?`, id)
	return err
}

// ApplyDefaultDNSTemplate populates Web + Mail + SPF/DKIM/DMARC records in 1 click.
func (h *HostingService) ApplyDefaultDNSTemplate(ctx context.Context, d *core.Domain, serverIP string) ([]DNSRecord, error) {
	if serverIP == "" || serverIP == "0.0.0.0" {
		serverIP = "127.0.0.1"
	}
	template := []DNSRecord{
		{DomainID: d.ID, RecordType: "A", Name: "@", Value: serverIP, TTL: 3600},
		{DomainID: d.ID, RecordType: "A", Name: "www", Value: serverIP, TTL: 3600},
		{DomainID: d.ID, RecordType: "A", Name: "mail", Value: serverIP, TTL: 3600},
		{DomainID: d.ID, RecordType: "MX", Name: "@", Value: "mail." + d.Name + ".", TTL: 3600, Priority: 10},
		{DomainID: d.ID, RecordType: "TXT", Name: "@", Value: "v=spf1 a mx ip4:" + serverIP + " ~all", TTL: 3600},
		{DomainID: d.ID, RecordType: "TXT", Name: "_dmarc", Value: "v=DMARC1; p=quarantine; rua=mailto:postmaster@" + d.Name, TTL: 3600},
		{DomainID: d.ID, RecordType: "NS", Name: "@", Value: "ns1." + d.Name + ".", TTL: 86400},
		{DomainID: d.ID, RecordType: "NS", Name: "@", Value: "ns2." + d.Name + ".", TTL: 86400},
	}
	if err := h.applyZone(ctx, d, template); err != nil {
		return nil, err
	}
	return h.ListDNSRecords(ctx, d.ID)
}

// ExportBINDZone renders an RFC 1035 standard BIND zone file.
func (h *HostingService) ExportBINDZone(ctx context.Context, d *core.Domain) (string, error) {
	records, err := h.ListDNSRecords(ctx, d.ID)
	if err != nil {
		return "", err
	}
	serial := time.Now().UTC().Format("2006010201")
	var b strings.Builder
	fmt.Fprintf(&b, "; TulparOS Authoritative Zone File for %s\n", d.Name)
	fmt.Fprintf(&b, "$ORIGIN %s.\n$TTL 3600\n", d.Name)
	fmt.Fprintf(&b, "@\tIN\tSOA\tns1.%s. hostmaster.%s. (\n\t\t%s ; Serial\n\t\t3600       ; Refresh\n\t\t900        ; Retry\n\t\t604800     ; Expire\n\t\t300 )      ; Minimum TTL\n\n",
		d.Name, d.Name, serial)
	for _, r := range records {
		val := r.Value
		if r.RecordType == "TXT" && !strings.HasPrefix(val, `"`) {
			if strings.HasSuffix(strings.ToLower(r.Name), "._domainkey") && len(val) > 255 {
				var parts []string
				for len(val) > 255 {
					parts = append(parts, val[:255])
					val = val[255:]
				}
				val = strings.Join(append(parts, val), `" "`)
			}
			val = `"` + val + `"`
		}
		if r.RecordType == "MX" || r.RecordType == "SRV" {
			fmt.Fprintf(&b, "%-20s %d\tIN\t%-6s\t%d %s\n", r.Name, r.TTL, r.RecordType, r.Priority, val)
		} else {
			fmt.Fprintf(&b, "%-20s %d\tIN\t%-6s\t%s\n", r.Name, r.TTL, r.RecordType, val)
		}
	}
	return b.String(), nil
}

// SyncDomainZoneFile atomically writes an RFC 1035 BIND zone file to <dataDir>/dns/zones/<domain>.db
// so CoreDNS `auto` reloads live authoritative DNS records automatically.
func (h *HostingService) SyncDomainZoneFile(ctx context.Context, dataDir string, d *core.Domain) error {
	if d == nil || strings.TrimSpace(d.Name) == "" || strings.TrimSpace(dataDir) == "" {
		return nil
	}
	zoneContent, err := h.ExportBINDZone(ctx, d)
	if err != nil {
		return err
	}
	zonesDir := filepath.Join(dataDir, "dns", "zones")
	if err := os.MkdirAll(zonesDir, 0o750); err != nil {
		return err
	}
	safeName := filepath.Base(strings.ToLower(strings.TrimSpace(d.Name)))
	if safeName == "" || safeName == "." || safeName == ".." {
		return nil
	}
	target := filepath.Join(zonesDir, safeName+".db")
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, []byte(zoneContent), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(target, []byte(zoneContent), 0o644)
	}
	return nil
}

// RemoveDomainZoneFile removes the CoreDNS BIND zone file when a domain is deleted.
func (h *HostingService) RemoveDomainZoneFile(dataDir, domainName string) {
	safeName := filepath.Base(strings.ToLower(strings.TrimSpace(domainName)))
	if safeName == "" || safeName == "." || safeName == ".." || strings.TrimSpace(dataDir) == "" {
		return
	}
	_ = os.Remove(filepath.Join(dataDir, "dns", "zones", safeName+".db"))
}

// DomainIDForDNSRecord looks up the owning domain_id for a DNS record ID.
func (h *HostingService) DomainIDForDNSRecord(ctx context.Context, recordID string) string {
	var domID string
	_ = h.store.Reader.QueryRowContext(ctx, `SELECT domain_id FROM dns_records WHERE id = ?`, recordID).Scan(&domID)
	return domID
}

// --- 2. Mail Module (Stalwart Mail + DKIM/SPF/DMARC + SMTP Relay + Outbound Rate Limit) ---

func (h *HostingService) ListMailboxes(ctx context.Context, domainID string) ([]Mailbox, error) {
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, domain_id, address, quota_mb, used_mb, forward_to, autoresponder_enabled,
		       autoresponder_subject, autoresponder_body, hourly_limit, status, created_at
		FROM mailboxes WHERE domain_id = ? ORDER BY created_at DESC`, domainID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []Mailbox{}
	for rows.Next() {
		var m Mailbox
		var ar int
		if err := rows.Scan(&m.ID, &m.DomainID, &m.Address, &m.QuotaMB, &m.UsedMB, &m.ForwardTo, &ar, &m.AutoresponderSubject, &m.AutoresponderBody, &m.HourlyLimit, &m.Status, &m.CreatedAt); err == nil {
			m.AutoresponderEnabled = ar == 1
			out = append(out, m)
		}
	}
	return out, nil
}

func (h *HostingService) CreateMailbox(ctx context.Context, domain *core.Domain, localPart, password string, quotaMB, hourlyLimit int, forwardTo string) (*Mailbox, error) {
	localPart = strings.TrimSpace(strings.ToLower(localPart))
	if localPart == "" || strings.Contains(localPart, "@") {
		return nil, errors.New("enter mailbox prefix only (e.g. info)")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	if quotaMB <= 0 {
		quotaMB = 1024
	}
	if hourlyLimit <= 0 {
		hourlyLimit = 100
	}
	addr := localPart + "@" + domain.Name
	if _, sErr := h.syncStalwartCreateMailbox(ctx, domain.Name, addr, password, quotaMB); sErr != nil {
		return nil, fmt.Errorf("stalwart mailbox sync failed: %w", sErr)
	}
	id := uuid.NewString()
	_, err = h.store.Writer.ExecContext(ctx, `
		INSERT INTO mailboxes (id, domain_id, address, password_hash, quota_mb, forward_to, hourly_limit, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'active')
	`, id, domain.ID, addr, hash, quotaMB, strings.TrimSpace(forwardTo), hourlyLimit)
	if err != nil {
		return nil, err
	}
	return &Mailbox{
		ID: id, DomainID: domain.ID, Address: addr, QuotaMB: quotaMB,
		ForwardTo: strings.TrimSpace(forwardTo), HourlyLimit: hourlyLimit, Status: "active",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (h *HostingService) DeleteMailbox(ctx context.Context, id string) error {
	var addr string
	if err := h.store.Reader.QueryRowContext(ctx, "SELECT address FROM mailboxes WHERE id=?", id).Scan(&addr); err != nil {
		return err
	}
	if _, err := h.syncStalwartDeleteMailbox(ctx, addr); err != nil {
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM mailboxes WHERE id = ?`, id)
	return err
}

func (h *HostingService) MailHealthCheck(ctx context.Context, d *core.Domain) map[string]any {
	records, _ := h.ListDNSRecords(ctx, d.ID)
	selector, key := localDKIM(records, d.Name)
	hasMX, hasSPF, hasDMARC := false, false, false
	for _, r := range records {
		switch {
		case r.RecordType == "MX":
			hasMX = true
		case r.RecordType == "TXT" && strings.Contains(strings.ToLower(r.Value), "v=spf1"):
			hasSPF = true

		case r.RecordType == "TXT" && strings.Contains(strings.ToLower(r.Name), "_dmarc"):
			hasDMARC = true
		}
	}
	relay, _ := h.GetSMTPRelay(ctx)
	port25Reachable := false
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:25", 150*time.Millisecond); err == nil {
		port25Reachable = true
		_ = conn.Close()
	}

	return map[string]any{
		"domain":            d.Name,
		"mx_ok":             hasMX,
		"spf_ok":            hasSPF,
		"dkim_ok":           key != "",
		"dkim_selector":     selector,
		"dmarc_ok":          hasDMARC,
		"port25_listening":  port25Reachable,
		"smtp_relay_active": relay.Enabled,
		"queue_pending":     nil,
		"rbl_status":        "unchecked",
	}
}

func (h *HostingService) getSMTPRelayWithSecret(ctx context.Context) (SMTPRelayConfig, error) {
	var raw string
	var cfg SMTPRelayConfig
	err := h.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'mail.smtp_relay'`).Scan(&raw)
	if err != nil {
		return SMTPRelayConfig{Port: 587}, nil
	}
	dec, err := h.vault.Decrypt(raw)
	if err != nil {
		return SMTPRelayConfig{Port: 587}, nil
	}
	_ = json.Unmarshal([]byte(dec), &cfg)
	cfg.HasPass = cfg.Password != ""
	return cfg, nil
}

func (h *HostingService) GetSMTPRelay(ctx context.Context) (SMTPRelayConfig, error) {
	cfg, err := h.getSMTPRelayWithSecret(ctx)
	cfg.Password = ""
	return cfg, err
}

func (h *HostingService) SaveSMTPRelay(ctx context.Context, cfg SMTPRelayConfig) error {
	if cfg.Password == "" {
		// Preserve existing password if omitted on update
		var raw string
		if err := h.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'mail.smtp_relay'`).Scan(&raw); err == nil {
			if dec, err := h.vault.Decrypt(raw); err == nil {
				var prev SMTPRelayConfig
				if json.Unmarshal([]byte(dec), &prev) == nil {
					cfg.Password = prev.Password
				}
			}
		}
	}
	b, _ := json.Marshal(cfg)
	enc, err := h.vault.Encrypt(string(b))
	if err != nil {
		return err
	}
	_, err = h.store.Writer.ExecContext(ctx, `
		INSERT INTO settings (key, value, encrypted) VALUES ('mail.smtp_relay', ?, 1)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, enc)
	return err
}

// --- 3. Database Module (MariaDB / PostgreSQL / Valkey) ---

func databaseAddress(engine string) (string, string) {
	switch engine {
	case "mariadb":
		return dumpSetting("TULPAR_MYSQL_ADMIN_HOST", "127.0.0.1"), dumpSetting("TULPAR_MYSQL_ADMIN_PORT", "3306")
	case "postgresql":
		return dumpSetting("PGHOST", "127.0.0.1"), dumpSetting("PGPORT", "5432")
	default:
		return "127.0.0.1", "6379"
	}
}

func (h *HostingService) ListDatabases(ctx context.Context, actor *core.User) ([]HostedDatabase, error) {
	baseQuery := `
		SELECT hd.id, hd.user_id, COALESCE(hd.domain_id,''), COALESCE(d.name,''),
		       CASE WHEN EXISTS(SELECT 1 FROM wordpress_sites wp WHERE wp.db_name = hd.db_name AND (hd.domain_id IS NULL OR wp.domain_id = hd.domain_id)) THEN 'WordPress' ELSE '' END,
		       hd.engine, hd.db_name, hd.db_user, hd.remote_access, hd.size_mb, hd.created_at
		FROM hosted_databases hd
		LEFT JOIN domains d ON d.id = hd.domain_id
	`
	var rows *sql.Rows
	var err error
	if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, baseQuery+` ORDER BY hd.created_at DESC`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, baseQuery+` WHERE hd.user_id = ? ORDER BY hd.created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []HostedDatabase{}
	for rows.Next() {
		var d HostedDatabase
		var rem int
		if err := rows.Scan(&d.ID, &d.UserID, &d.DomainID, &d.DomainName, &d.AppTag, &d.Engine, &d.DBName, &d.DBUser, &rem, &d.SizeMB, &d.CreatedAt); err == nil {
			d.Host, d.Port = databaseAddress(d.Engine)
			d.RemoteAccess = rem == 1
			out = append(out, d)
		}
	}
	return out, nil
}

func (h *HostingService) CreateDatabase(ctx context.Context, actor *core.User, engine, dbName, dbUser, password string, remoteAccess bool) (*HostedDatabase, error) {
	return h.CreateDomainDatabase(ctx, actor.ID, "", engine, dbName, dbUser, password, remoteAccess)
}

func (h *HostingService) CreateDomainDatabase(ctx context.Context, ownerID, domainID, engine, dbName, dbUser, password string, remoteAccess bool) (*HostedDatabase, error) {
	dbName = strings.ToLower(strings.TrimSpace(dbName))
	dbUser = strings.ToLower(strings.TrimSpace(dbUser))
	if !safeIdentRegex.MatchString(dbName) || !safeIdentRegex.MatchString(dbUser) {
		return nil, errors.New("database name and user must match ^[a-z][a-z0-9_]{2,48}$")
	}
	if len(password) < 8 {
		return nil, errors.New("database password must be at least 8 characters")
	}
	if engine != "mariadb" && engine != "postgresql" && engine != "valkey" {
		return nil, errors.New("invalid database engine")
	}
	provisioned, _, provErr := h.provisionDatabaseEngine(ctx, engine, dbName, dbUser, password, remoteAccess)
	if provErr != nil {
		return nil, provErr
	}
	if !h.sandbox && !provisioned {
		return nil, errors.New("database engine not configured or unsupported")
	}
	return h.recordCreatedDatabase(ctx, ownerID, domainID, engine, dbName, dbUser, password, remoteAccess, provisioned)
}

// Called only after provisioning or a completed tenant-side restore. Registering
// a restore must not issue another CREATE or change the original user's password.
func (h *HostingService) recordCreatedDatabase(ctx context.Context, ownerID, domainID, engine, dbName, dbUser, password string, remoteAccess, provisioned bool) (*HostedDatabase, error) {
	encPass, err := h.vault.Encrypt(password)
	if err != nil {
		return nil, err
	}
	rem := 0
	if remoteAccess {
		rem = 1
	}
	id := uuid.NewString()
	_, err = h.store.Writer.ExecContext(ctx,
		`INSERT INTO hosted_databases (id, user_id, domain_id, engine, db_name, db_user, password_enc, remote_access) VALUES (?, ?, NULLIF(?,''), ?, ?, ?, ?, ?)`,
		id, ownerID, domainID, engine, dbName, dbUser, encPass, rem,
	)
	if err != nil {
		return nil, err
	}
	host, port := databaseAddress(engine)
	return &HostedDatabase{
		Host: host, Port: port,
		ID: id, UserID: ownerID, DomainID: domainID, Engine: engine, DBName: dbName, DBUser: dbUser,
		RemoteAccess: remoteAccess, Provisioned: provisioned, SizeMB: 0.2, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (h *HostingService) ToggleDatabaseRemote(ctx context.Context, id string, remote bool) error {
	return h.UpdateDatabaseRecord(ctx, id, nil, &remote, "")
}

func (h *HostingService) DeleteDatabase(ctx context.Context, id string) error {
	tx, err := h.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var engine, dbName, dbUser string
	var shared bool
	if err := tx.QueryRowContext(ctx, `SELECT engine, db_name, db_user, EXISTS(
		SELECT 1 FROM hosted_databases other WHERE other.id<>hd.id AND other.engine=hd.engine AND other.db_user=hd.db_user
	) FROM hosted_databases hd WHERE id=?`, id).Scan(&engine, &dbName, &dbUser, &shared); err != nil {
		return err
	}
	if err := h.dropDatabaseEngine(ctx, engine, dbName, dbUser, shared); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM hosted_databases WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// --- 4. SFTP Module (SFTPGo Chroot) ---

func (h *HostingService) ListSFTP(ctx context.Context, actor *core.User) ([]SFTPAccount, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), username, home_dir, quota_mb, read_only, status, created_at FROM sftp_accounts ORDER BY created_at DESC`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), username, home_dir, quota_mb, read_only, status, created_at FROM sftp_accounts WHERE user_id = ? ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []SFTPAccount{}
	for rows.Next() {
		var a SFTPAccount
		var ro int
		if err := rows.Scan(&a.ID, &a.UserID, &a.DomainID, &a.Username, &a.HomeDir, &a.QuotaMB, &ro, &a.Status, &a.CreatedAt); err == nil {
			a.ReadOnly = ro == 1
			out = append(out, a)
		}
	}
	return out, nil
}

func (h *HostingService) CreateSFTP(ctx context.Context, actor *core.User, domain *core.Domain, username, password string, quotaMB int, readOnly bool) (*SFTPAccount, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if !safeIdentRegex.MatchString(username) {
		return nil, errors.New("SFTP username must match ^[a-z][a-z0-9_]{2,48}$")
	}
	if len(password) < 8 {
		return nil, errors.New("SFTP password must be at least 8 characters")
	}
	encPass, err := h.vault.Encrypt(password)
	if err != nil {
		return nil, err
	}
	homeDir := "/sites/" + actor.Username
	domID := ""
	if domain != nil {
		homeDir = domain.DocumentRoot
		domID = domain.ID
	}
	if quotaMB <= 0 {
		quotaMB = 5120
	}
	ro := 0
	if readOnly {
		ro = 1
	}
	if _, sErr := h.syncSFTPGoCreateUser(ctx, username, password, homeDir, quotaMB, readOnly); sErr != nil {
		return nil, fmt.Errorf("sftpgo user sync failed: %w", sErr)
	}
	id := uuid.NewString()
	_, err = h.store.Writer.ExecContext(ctx,
		`INSERT INTO sftp_accounts (id, user_id, domain_id, username, password_enc, home_dir, quota_mb, read_only) VALUES (?, ?, NULLIF(?,''), ?, ?, ?, ?, ?)`,
		id, actor.ID, domID, username, encPass, homeDir, quotaMB, ro,
	)
	if err != nil {
		return nil, err
	}
	return &SFTPAccount{
		ID: id, UserID: actor.ID, DomainID: domID, Username: username, HomeDir: homeDir,
		QuotaMB: quotaMB, ReadOnly: readOnly, Status: "active", CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (h *HostingService) DeleteSFTP(ctx context.Context, id string) error {
	var uname string
	if err := h.store.Reader.QueryRowContext(ctx, "SELECT username FROM sftp_accounts WHERE id=?", id).Scan(&uname); err != nil {
		return err
	}
	if _, err := h.syncSFTPGoDeleteUser(ctx, uname); err != nil {
		return err
	}
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM sftp_accounts WHERE id = ?`, id)
	return err
}

// --- 5. Backup & Quick Snapshot Module (Restic-compatible) ---

func (h *HostingService) ListBackups(ctx context.Context, actor *core.User) ([]BackupRecord, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), domain_name, engine, target, scope, archive_path, size_mb, snapshot_id, status, created_at FROM backups ORDER BY created_at DESC`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), domain_name, engine, target, scope, archive_path, size_mb, snapshot_id, status, created_at FROM backups WHERE user_id = ? ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []BackupRecord{}
	for rows.Next() {
		var b BackupRecord
		if err := rows.Scan(&b.ID, &b.UserID, &b.DomainID, &b.DomainName, &b.Engine, &b.Target, &b.Scope, &b.ArchivePath, &b.SizeMB, &b.SnapshotID, &b.Status, &b.CreatedAt); err == nil {
			out = append(out, b)
		}
	}
	return out, nil
}

func (h *HostingService) CreateBackup(ctx context.Context, actor *core.User, domain *core.Domain, target, scope string) (*BackupRecord, error) {
	if target != "local" && target != "s3" && target != "r2" && target != "sftp" {
		target = "local"
	}
	if scope != "full" && scope != "files" && scope != "database" && scope != "snapshot" {
		scope = "full"
	}

	repo := backupRepository(target)
	useRestic := target != "local" || (scope == "snapshot" && repo != "")
	if useRestic && repo == "" {
		return nil, fmt.Errorf("missing restic repository for %s", target)
	}
	if err := os.MkdirAll(h.backupsDir, 0o750); err != nil {
		return nil, fmt.Errorf("prepare backups dir: %w", err)
	}

	snapID := uuid.NewString()[:8]
	domID := ""
	domName := "panel-all"
	if domain != nil {
		domID = domain.ID
		domName = domain.Name
	}
	jobID := h.StartJob(ctx, "backup", domName, fmt.Sprintf("Creating %s backup (%s)", scope, target))
	failJob := func(err error) (*BackupRecord, error) {
		h.FinishJob(ctx, jobID, JobStatusFailed, err.Error(), map[string]any{"target": target, "scope": scope})
		return nil, err
	}

	if domain == nil && actor.Role != core.RoleAdmin {
		return failJob(errors.New("panel-wide backups require admin role"))
	}

	// Determine source directory and verify it actually exists on disk before claiming success.
	srcDir := ""
	if domain != nil {
		srcDir = domain.DocumentRoot
		if scope != "database" {
			st, err := os.Stat(srcDir)
			if err != nil || !st.IsDir() {
				return failJob(fmt.Errorf("backup source directory does not exist: %s", srcDir))
			}
		}
	}

	// Stage the same verified payload for both local and remote storage.
	archiveFile := fmt.Sprintf("%s-%s-%s.zip", sanitizeIdent(domName), scope, snapID)
	archivePath := filepath.Join(h.backupsDir, archiveFile)
	tmpZip := archivePath + ".tmp"

	zf, err := os.OpenFile(tmpZip, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return failJob(fmt.Errorf("create backup archive: %w", err))
	}
	zw := zip.NewWriter(zf)
	filesArchived := 0

	addFileToZip := func(diskPath, zipName string) error {
		info, sErr := os.Stat(diskPath)
		if sErr != nil || info.IsDir() {
			return sErr
		}
		hdr, hErr := zip.FileInfoHeader(info)
		if hErr != nil {
			return hErr
		}
		hdr.Name = filepath.ToSlash(zipName)
		hdr.Method = zip.Deflate
		w, wErr := zw.CreateHeader(hdr)
		if wErr != nil {
			return wErr
		}
		in, oErr := os.Open(diskPath)
		if oErr != nil {
			return oErr
		}
		defer func() { _ = in.Close() }()
		if _, cErr := io.Copy(w, in); cErr != nil {
			return cErr
		}
		filesArchived++
		return nil
	}

	addDirToZip := func(dirPath, prefix string) error {
		return filepath.Walk(dirPath, func(p string, info os.FileInfo, wErr error) error {
			if wErr != nil || info == nil || info.IsDir() {
				return wErr
			}
			rel, rErr := filepath.Rel(dirPath, p)
			if rErr != nil {
				return rErr
			}
			return addFileToZip(p, filepath.Join(prefix, rel))
		})
	}

	var buildErr error
	// 1. Include site files for files/full/snapshot scopes
	if scope != "database" {
		h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 30, "Archiving site files")
		if domain != nil {
			buildErr = addDirToZip(srcDir, "files")
		} else {
			sitesDir := filepath.Join(filepath.Dir(h.backupsDir), "sites")
			if st, sErr := os.Stat(sitesDir); sErr == nil && st.IsDir() {
				buildErr = addDirToZip(sitesDir, "sites")
			} else if sErr != nil && !os.IsNotExist(sErr) {
				buildErr = sErr
			}
		}
	}

	// 2. Strict Tenant vs Panel Database Isolation (NEVER leak tulparos-panel.sqlite into a customer domain backup!)
	if buildErr == nil && domain == nil && (scope == "database" || scope == "full" || scope == "snapshot") {
		h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 60, "Taking WAL-safe panel SQLite snapshot")
		snapDB := filepath.Join(h.backupsDir, ".snap-"+snapID+".sqlite")
		_ = os.Remove(snapDB)
		escaped := strings.ReplaceAll(snapDB, "'", "''")
		if _, vErr := h.store.Writer.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped)); vErr == nil {
			buildErr = addFileToZip(snapDB, "panel/tulparos-panel.sqlite")
			if buildErr == nil && scope != "database" {
				_, buildErr = h.dumpTenantDatabasesToZip(ctx, "", "", zw, &filesArchived)
			}
			_ = os.Remove(snapDB)
		} else {
			buildErr = fmt.Errorf("panel SQLite WAL snapshot failed: %w", vErr)
		}
	} else if buildErr == nil && domain != nil && (scope == "database" || scope == "full" || scope == "snapshot") {
		// Dump ONLY the tenant's own databases (MariaDB/PostgreSQL via mysqldump/pg_dump).
		h.UpdateJobProgress(ctx, jobID, JobStatusRunning, 60, "Dumping tenant databases")
		dumpedCount, dumpErr := h.dumpTenantDatabasesToZip(ctx, domain.UserID, domain.ID, zw, &filesArchived)
		if dumpErr != nil {
			buildErr = dumpErr
		} else if scope == "database" && dumpedCount == 0 {
			buildErr = ErrNoDomainDatabase
		}
	}

	closeZipErr := zw.Close()
	closeFileErr := zf.Close()
	if buildErr != nil || closeZipErr != nil || closeFileErr != nil || filesArchived == 0 {
		_ = os.Remove(tmpZip)
		if buildErr != nil {
			return failJob(fmt.Errorf("backup archive failed: %w", buildErr))
		}
		if closeZipErr != nil {
			return failJob(fmt.Errorf("finalize backup zip: %w", closeZipErr))
		}
		if closeFileErr != nil {
			return failJob(fmt.Errorf("close backup file: %w", closeFileErr))
		}
		return failJob(errors.New("backup archive contained zero files; refusing to mark completed"))
	}

	if err := os.Rename(tmpZip, archivePath); err != nil {
		_ = os.Remove(tmpZip)
		return failJob(fmt.Errorf("commit backup archive: %w", err))
	}

	// Mandatory Verification Gate: stream every entry to EOF and verify deflate + CRC32 + uncompressed size!
	h.UpdateJobProgress(ctx, jobID, JobStatusVerifying, 85, "Verifying ZIP CRC32 & entry integrity")
	sizeBytes, err := verifyZipArchive(archivePath)
	if err != nil {
		_ = os.Remove(archivePath)
		return failJob(fmt.Errorf("backup verification failed: %w", err))
	}
	sizeMB := float64(sizeBytes) / (1024 * 1024)
	engine := "zip-local"
	if useRestic {
		localPath := archivePath
		defer os.Remove(localPath)
		snapID, err = uploadArchive(ctx, repo, domName, localPath)
		if err != nil {
			return failJob(err)
		}
		engine = "restic"
		archivePath = "restic:" + target
	}

	id := uuid.NewString()
	_, err = h.store.Writer.ExecContext(ctx, `
		INSERT INTO backups (id, user_id, domain_id, domain_name, engine, target, scope, archive_path, size_mb, snapshot_id, status)
		VALUES (?, ?, NULLIF(?,''), ?, ?, ?, ?, ?, ?, ?, 'completed')
	`, id, actor.ID, domID, domName, engine, target, scope, archivePath, sizeMB, snapID)
	if err != nil {
		return failJob(err)
	}
	h.FinishJob(ctx, jobID, JobStatusCompleted, fmt.Sprintf("Verified ZIP backup (%d files, %d B)", filesArchived, sizeBytes), map[string]any{
		"backup_id": id, "archive_path": archivePath, "size_bytes": sizeBytes,
	})
	return &BackupRecord{
		ID: id, UserID: actor.ID, DomainID: domID, DomainName: domName, Engine: engine,
		Target: target, Scope: scope, ArchivePath: archivePath, SizeMB: sizeMB, SnapshotID: snapID,
		Status: "completed", CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// VerifyBackup checks that a backup archive exists on disk and can be opened cleanly for restore.
func (h *HostingService) VerifyBackup(ctx context.Context, id string) (int64, error) {
	var archivePath, engine, target, snapshot string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT archive_path, engine,target,snapshot_id FROM backups WHERE id = ?`, id).Scan(&archivePath, &engine, &target, &snapshot); err != nil {
		return 0, errors.New("backup record not found")
	}
	if archivePath == "" {
		return 0, errors.New("backup has no archive path")
	}
	if engine == "restic" {
		return verifyRemote(ctx, backupRepository(target), snapshot, "")
	}
	return verifyZipArchive(archivePath)
}

var ErrNoDomainDatabase = errors.New("no database linked to this domain")

func (h *HostingService) dumpTenantDatabasesToZip(ctx context.Context, userID, domainID string, zw *zip.Writer, filesArchived *int) (int, error) {
	query := `SELECT engine,db_name,db_user,password_enc FROM hosted_databases WHERE user_id=? AND domain_id=? ORDER BY db_name`
	args := []any{userID, domainID}
	if userID == "" && domainID == "" {
		query = `SELECT engine,db_name,db_user,password_enc FROM hosted_databases ORDER BY engine,db_name`
		args = nil
	}
	rows, err := h.store.Reader.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	dumped := 0
	for rows.Next() {
		var engine, name, user, enc string
		if err := rows.Scan(&engine, &name, &user, &enc); err != nil {
			return dumped, err
		}
		if h.vault == nil {
			return dumped, errors.New("database vault unavailable")
		}
		pass, err := h.vault.Decrypt(enc)
		if err != nil {
			return dumped, fmt.Errorf("decrypt credentials for %s: %w", name, err)
		}
		var cmd *exec.Cmd
		switch engine {
		case "mariadb":
			bin, ok := findExecutable("mysqldump")
			if !ok {
				bin, ok = findExecutable("mariadb-dump")
			}
			if !ok {
				return dumped, fmt.Errorf("missing MariaDB dump client for %s", name)
			}
			cmd = exec.CommandContext(ctx, bin, "-h", dumpSetting("TULPAR_MYSQL_ADMIN_HOST", "127.0.0.1"), "-P"+dumpSetting("TULPAR_MYSQL_ADMIN_PORT", "3306"), "-u", user, "--single-transaction", name)
			cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
		case "postgresql":
			cmd = exec.CommandContext(ctx, "pg_dump", "-Fc", "-w", "-h", dumpSetting("PGHOST", "127.0.0.1"), "-p", dumpSetting("PGPORT", "5432"), "-U", user, name)
			cmd.Env = append(os.Environ(), "PGPASSWORD="+pass)
		case "valkey":
			// Ephemeral cache store — not an SQL database dump target.
			continue
		default:
			return dumped, fmt.Errorf("unsupported dump engine %s for %s", engine, name)
		}
		suffix := ".sql"
		if engine == "postgresql" {
			suffix = ".pgdump"
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: "databases/" + name + suffix, Comment: "tulparos:" + engine, Method: zip.Deflate})
		if err != nil {
			return dumped, err
		}
		counter := &dumpWriter{Writer: w}
		cmd.Stdout = counter
		if err := cmd.Run(); err != nil {
			return dumped, fmt.Errorf("dump %s: %w", name, err)
		}
		if counter.size == 0 {
			return dumped, fmt.Errorf("empty dump for %s", name)
		}
		*filesArchived++
		dumped++
	}
	return dumped, rows.Err()
}

func dumpSetting(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

type dumpWriter struct {
	io.Writer
	size int64
}

func (w *dumpWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.size += int64(n)
	return n, err
}

func verifyZipArchive(path string) (int64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("archive missing on disk: %w", err)
	}
	if st.Size() <= 0 {
		return 0, errors.New("archive is empty (0 bytes)")
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0, fmt.Errorf("corrupt zip archive: %w", err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) == 0 {
		return 0, errors.New("zip archive has zero entries")
	}
	// Stream every single entry to EOF and verify deflate decompression, CRC32 checksum, and uncompressed byte count!
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, oErr := f.Open()
		if oErr != nil {
			return 0, fmt.Errorf("corrupt zip entry %s (open): %w", f.Name, oErr)
		}
		h := crc32.NewIEEE()
		n, cErr := io.Copy(h, rc)
		clErr := rc.Close()
		if cErr != nil {
			return 0, fmt.Errorf("corrupt zip entry %s (read): %w", f.Name, cErr)
		}
		if clErr != nil {
			return 0, fmt.Errorf("corrupt zip entry %s (close): %w", f.Name, clErr)
		}
		if f.CRC32 != 0 && h.Sum32() != f.CRC32 {
			return 0, fmt.Errorf("CRC32 mismatch on zip entry %s: got 0x%08x, want 0x%08x", f.Name, h.Sum32(), f.CRC32)
		}
		if uint64(n) != f.UncompressedSize64 {
			return 0, fmt.Errorf("size mismatch on zip entry %s: read %d bytes, expected %d", f.Name, n, f.UncompressedSize64)
		}
	}
	return st.Size(), nil
}

func findExecutable(name string) (string, bool) {
	p, err := exec.LookPath(name)
	return p, err == nil
}

func (h *HostingService) DeleteBackup(ctx context.Context, id string) error {
	var path, engine, snapshot, target string
	err := h.store.Reader.QueryRowContext(ctx, `SELECT archive_path,engine,snapshot_id,target FROM backups WHERE id=?`, id).Scan(&path, &engine, &snapshot, &target)
	if err != nil {
		return err
	}
	switch engine {
	case "restic":
		repo := backupRepository(target)
		if _, err = hex.DecodeString(snapshot); err != nil || len(snapshot) != 64 || repo == "" {
			return errors.New("missing repository or invalid snapshot ID")
		}
		if err = resticCommand(ctx, repo, "forget", snapshot).Run(); err != nil {
			return fmt.Errorf("restic forget: %w", err)
		}
	case "zip-local":
		if filepath.Clean(filepath.Dir(path)) != filepath.Clean(h.backupsDir) || filepath.Ext(path) != ".zip" {
			return errors.New("unexpected local backup path")
		}
		if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	default:
		return errors.New("unsupported backup engine")
	}
	_, err = h.store.Writer.ExecContext(ctx, `DELETE FROM backups WHERE id=?`, id)
	return err
}

// --- 6. Cron / Task Scheduler with Execution History & Run Now ---

func (h *HostingService) ListCrons(ctx context.Context, actor *core.User) ([]CronJob, error) {
	var rows *sql.Rows
	var err error
	if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), name, schedule, command, enabled, COALESCE(last_run_at,''), last_exit_code, last_duration_ms, last_output, created_at FROM cron_jobs ORDER BY created_at DESC`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, `SELECT id, user_id, COALESCE(domain_id,''), name, schedule, command, enabled, COALESCE(last_run_at,''), last_exit_code, last_duration_ms, last_output, created_at FROM cron_jobs WHERE user_id = ? ORDER BY created_at DESC`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []CronJob{}
	for rows.Next() {
		var c CronJob
		var en int
		if err := rows.Scan(&c.ID, &c.UserID, &c.DomainID, &c.Name, &c.Schedule, &c.Command, &en, &c.LastRunAt, &c.LastExitCode, &c.LastDurationMs, &c.LastOutput, &c.CreatedAt); err == nil {
			c.Enabled = en == 1
			out = append(out, c)
		}
	}
	return out, nil
}

func (h *HostingService) CreateCron(ctx context.Context, actor *core.User, name, schedule, command string) (*CronJob, error) {
	if !validBackupSchedule(schedule) {
		return nil, errors.New("invalid cron schedule")
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(schedule) == "" || strings.TrimSpace(command) == "" {
		return nil, errors.New("name, schedule, and command are required")
	}
	id := uuid.NewString()
	_, err := h.store.Writer.ExecContext(ctx,
		`INSERT INTO cron_jobs (id, user_id, name, schedule, command, enabled) VALUES (?, ?, ?, ?, ?, 1)`,
		id, actor.ID, strings.TrimSpace(name), strings.TrimSpace(schedule), strings.TrimSpace(command),
	)
	if err != nil {
		return nil, err
	}
	return &CronJob{
		ID: id, UserID: actor.ID, Name: name, Schedule: schedule, Command: command, Enabled: true,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// RunCronNow executes a scheduled job via ExecuteCronCommand (sandbox-safe when sandbox=true) and records real exit code, duration, and output.
func (h *HostingService) RunCronNow(ctx context.Context, id string, sandbox bool) (*CronJob, error) {
	var c CronJob
	var en int
	err := h.store.Reader.QueryRowContext(ctx,
		`SELECT id, user_id, COALESCE(domain_id,''), name, schedule, command, enabled, created_at FROM cron_jobs WHERE id = ?`, id,
	).Scan(&c.ID, &c.UserID, &c.DomainID, &c.Name, &c.Schedule, &c.Command, &en, &c.CreatedAt)
	if err != nil {
		return nil, errors.New("cron job not found")
	}
	c.Enabled = en == 1

	exitCode, durMs, output := ExecuteCronCommand(ctx, c.Command, sandbox)
	nowStr := time.Now().UTC().Format(time.RFC3339)

	_, err = h.store.Writer.ExecContext(ctx,
		`UPDATE cron_jobs SET last_run_at = ?, last_exit_code = ?, last_duration_ms = ?, last_output = ? WHERE id = ?`,
		nowStr, exitCode, durMs, output, id,
	)
	if err != nil {
		return nil, err
	}
	c.LastRunAt = nowStr
	c.LastExitCode = exitCode
	c.LastDurationMs = durMs
	c.LastOutput = output
	return &c, nil
}

func (h *HostingService) DeleteCron(ctx context.Context, id string) error {
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM cron_jobs WHERE id = ?`, id)
	return err
}

// Counts returns live total mailbox and database counts for the Control Center overview.
func (h *HostingService) Counts(ctx context.Context) (mailboxes int, databases int) {
	_ = h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM mailboxes`).Scan(&mailboxes)
	_ = h.store.Reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM hosted_databases`).Scan(&databases)
	return mailboxes, databases
}
