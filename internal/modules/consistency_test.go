package modules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseFailureKeepsPanelState(t *testing.T) {
	h, u, d := schedulerFixture(t)
	ctx := t.Context()
	db, err := h.CreateDomainDatabase(ctx, u.ID, d.ID, "mariadb", "exampledb", "exampleuser", "original-pass", false)
	if err != nil {
		t.Fatal(err)
	}
	h.SetSandboxMode(false)
	t.Setenv("TULPAR_MYSQL_ADMIN_USER", "")
	if err = h.UpdateDatabase(ctx, db.ID, true, "replacement-pass"); err == nil {
		t.Fatal("unconfigured engine accepted")
	}
	var enc string
	var remote bool
	if err = h.store.Reader.QueryRow("SELECT password_enc,remote_access FROM hosted_databases WHERE id=?", db.ID).Scan(&enc, &remote); err != nil {
		t.Fatal(err)
	}
	if decoded, err := h.vault.Decrypt(enc); err != nil || decoded != "original-pass" || remote {
		t.Fatal("committed unsuccessful change")
	}
	if _, err = h.CreateDomainDatabase(ctx, u.ID, d.ID, "valkey", "otherdb", "exampleuser", "other-pass", false); err == nil {
		t.Fatal("unsupported live engine accepted")
	}
}

func TestFailedBackupDeletionKeepsIndex(t *testing.T) {
	h, u, d := schedulerFixture(t)
	ctx := t.Context()
	b, err := h.CreateBackup(ctx, u, d, "local", "files")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(b.ArchivePath); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(b.ArchivePath, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(b.ArchivePath, "keep"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = h.DeleteBackup(ctx, b.ID); err == nil {
		t.Fatal("silently discarded backup")
	}
	items, err := h.ListBackups(ctx, u)
	if err != nil || len(items) != 1 {
		t.Fatal("missing index entry", err)
	}
}
