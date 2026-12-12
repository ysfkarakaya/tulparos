package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMigrateAndWAL(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tulpar.db")

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.Ping(context.Background()); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	var mode string
	if err := store.Reader.QueryRow("PRAGMA journal_mode;").Scan(&mode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("got journal_mode %q, want wal", mode)
	}

	// Verify writer inserts and reader sees it immediately.
	if _, err := store.Writer.Exec("INSERT INTO settings (key, value) VALUES (?, ?)", "theme", "dark"); err != nil {
		t.Fatalf("insert setting failed: %v", err)
	}

	var val string
	if err := store.Reader.QueryRow("SELECT value FROM settings WHERE key = ?", "theme").Scan(&val); err != nil {
		t.Fatalf("select setting failed: %v", err)
	}
	if val != "dark" {
		t.Fatalf("got %q, want dark", val)
	}

	// Verify migrations are idempotent.
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}
}
