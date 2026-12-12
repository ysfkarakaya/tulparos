package modules

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)

func TestFaz4HostingModulesEndToEnd(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatal(err)
	}

	coreSvc := core.NewService(store, vault)
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@tulpar.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}

	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{Name: "tulpar-host.test", SSLEnabled: true})
	if err != nil {
		t.Fatal(err)
	}

	h := NewHostingService(store, vault, filepath.Join(tmp, "backups"))

	// 1. DNS Template + BIND Export
	recs, err := h.ApplyDefaultDNSTemplate(ctx, dom, "192.0.2.10")
	if err != nil || len(recs) < 7 {
		t.Fatalf("ApplyDefaultDNSTemplate failed: len=%d err=%v", len(recs), err)
	}
	zone, err := h.ExportBINDZone(ctx, dom)
	if err != nil || !strings.Contains(zone, "v=spf1") || !strings.Contains(zone, "$ORIGIN tulpar-host.test.") {
		t.Fatalf("BIND zone export invalid:\n%s", zone)
	}

	// 2. Mailbox + Mail Health + Encrypted SMTP Relay
	mb, err := h.CreateMailbox(ctx, dom, "info", "MailPass#2026", 2048, 120, "backup@tulpar.test")
	if err != nil || mb.Address != "info@tulpar-host.test" {
		t.Fatalf("CreateMailbox failed: %v", err)
	}
	if err := h.SaveSMTPRelay(ctx, SMTPRelayConfig{Enabled: true, Host: "smtp-relay.brevo.com", Port: 587, Username: "relay", Password: "secret-key"}); err != nil {
		t.Fatalf("SaveSMTPRelay failed: %v", err)
	}
	health := h.MailHealthCheck(ctx, dom)
	if health["spf_ok"] != true || health["dkim_ok"] != true || health["dmarc_ok"] != true || health["smtp_relay_active"] != true {
		t.Fatalf("unexpected mail health: %+v", health)
	}

	// 3. MariaDB / PostgreSQL / Valkey
	hdb, err := h.CreateDatabase(ctx, admin, "mariadb", "wp_main", "wp_user", "DbPass#2026", false)
	if err != nil || hdb.DBName != "wp_main" {
		t.Fatalf("CreateDatabase failed: %v", err)
	}

	// 4. SFTP Chroot
	sftpAcc, err := h.CreateSFTP(ctx, admin, dom, "sftp_main", "SftpPass#2026", 4096, false)
	if err != nil || sftpAcc.HomeDir != dom.DocumentRoot {
		t.Fatalf("CreateSFTP failed: %v", err)
	}

	// 5. Real Snapshot Backup Archive
	bk, err := h.CreateBackup(ctx, admin, dom, "local", "snapshot")
	if err != nil || bk.SnapshotID == "" || bk.ArchivePath == "" {
		t.Fatalf("CreateBackup failed: %v", err)
	}

	// 6. Cron + Run Now History
	cron, err := h.CreateCron(ctx, admin, "WP Cron", "*/5 * * * *", "wp cron event run --due-now")
	if err != nil {
		t.Fatal(err)
	}
	ran, err := h.RunCronNow(ctx, cron.ID, true)
	if err != nil || ran.LastRunAt == "" || ran.LastExitCode != 0 {
		t.Fatalf("RunCronNow failed: %+v err=%v", ran, err)
	}
}
