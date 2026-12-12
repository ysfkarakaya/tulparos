package modules

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func schedulerFixture(t *testing.T) (*HostingService, *core.User, *core.Domain) {
	t.Helper()
	root := t.TempDir()
	store, err := db.Open(filepath.Join(root, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	vault, err := secrets.OpenOrCreate(filepath.Join(root, "key"))
	if err != nil {
		t.Fatal(err)
	}
	svc := core.NewService(store, vault)
	actor, err := svc.SetupAdmin(t.Context(), "admin", "admin@example.test", "TestPass#01234", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	d, err := svc.CreateDomain(t.Context(), actor, filepath.Join(root, "sites"), core.Domain{Name: "scheduler.test", RuntimeType: "static"})
	if err != nil {
		t.Fatal(err)
	}
	return NewHostingService(store, vault, filepath.Join(root, "backups")), actor, d
}

func TestBackupClock(t *testing.T) {
	for _, expr := range []string{"* * * *", "* * * * 8", "0 24 * * *", "*/0 * * * *", "1,99 * * * *", "0 0 1 0 *", "0 0 * * 4-2", "0 12 * * SUN"} {
		if validBackupSchedule(expr) {
			t.Fatalf("accepted %q", expr)
		}
	}
	now := time.Date(2026, 12, 12, 14, 10, 0, 0, time.FixedZone("TR", 10800))
	p := BackupPolicy{Enabled: true, ScheduleCron: "0 */6 * * *", CreatedAt: now.Add(-36 * time.Hour).Format(time.RFC3339)}
	slot, due := backupSlot(p, now)
	if !due || slot.Hour() != 12 || slot.Day() != 12 {
		t.Fatal(slot)
	}
	p.LastRunAt = slot.UTC().Format(time.RFC3339)
	if _, due = backupSlot(p, now); due {
		t.Fatal("replayed")
	}
	p.LastRunAt = ""
	p.ScheduleCron = "0 1 1 * *"
	if _, due = backupSlot(p, now); due {
		t.Fatal("stale run")
	}
}

func TestScheduledBackupRetentionIsolation(t *testing.T) {
	h, user, d := schedulerFixture(t)
	ctx := context.Background()
	now := time.Now().Add(time.Minute).Truncate(time.Minute)
	manual, err := h.CreateBackup(ctx, user, d, "local", "files")
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.SaveBackupPolicy(ctx, user, d, "* * * * *", "files", "local", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	other, err := h.SaveBackupPolicy(ctx, user, d, "* * * * *", "files", "local", 2, false)
	if err != nil {
		t.Fatal(err)
	}
	count := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() { count <- h.RunDueBackupPolicies(ctx, now, true) }()
	}
	if n := (<-count) + (<-count); n != 1 {
		t.Fatalf("claims=%d", n)
	}
	var old string
	if err = h.store.Reader.QueryRow("SELECT archive_path FROM backups JOIN scheduled_backups ON id=backup_id WHERE policy_id=?", p.ID).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if _, err = h.store.Writer.Exec("UPDATE backup_policies SET enabled=1 WHERE id=?", other.ID); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		if h.RunDueBackupPolicies(ctx, now.Add(time.Duration(i)*time.Minute), true) != 2 {
			t.Fatal("expected two schedules")
		}
	}
	if _, err = os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("expired archive still present")
	}
	list, err := h.ListBackups(ctx, user)
	if err != nil || len(list) != 4 {
		t.Fatalf("want 1+2 scheduled and 1 manual, got %d (%v)", len(list), err)
	}
	if _, err = h.VerifyBackup(ctx, manual.ID); err != nil {
		t.Fatal("lost manual backup", err)
	}
	if err = os.Rename(d.DocumentRoot, d.DocumentRoot+"-offline"); err != nil {
		t.Fatal(err)
	}
	h.RunDueBackupPolicies(ctx, now.Add(3*time.Minute), true)
	policies, err := h.ListBackupPolicies(ctx, user)
	if err != nil || len(policies) != 2 {
		t.Fatal(err)
	}
	for _, pol := range policies {
		if pol.LastStatus != "failed" {
			t.Fatal(pol.LastStatus)
		}
	}
	for _, b := range list {
		if _, err = h.VerifyBackup(ctx, b.ID); err != nil {
			t.Fatal("failure removed a backup", err)
		}
	}
	if _, err = h.store.Writer.Exec("UPDATE users SET status='suspended' WHERE id=?", user.ID); err != nil {
		t.Fatal(err)
	}
	h.RunDueBackupPolicies(ctx, now.Add(4*time.Minute), true)
	policies, _ = h.ListBackupPolicies(ctx, user)
	for _, pol := range policies {
		if pol.LastStatus != "skipped" {
			t.Fatal("suspended user not skipped")
		}
	}
}
