package modules

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreSelection(t *testing.T) {
	h, u, src := schedulerFixture(t)
	ctx := t.Context()
	put := func(name, data string) {
		p := filepath.Join(src.DocumentRoot, name)
		if err := os.MkdirAll(filepath.Dir(p), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0640); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"img/a.txt", "img/b.txt", "img2/c.txt"} {
		put(name, "old")
	}
	backup, err := h.CreateBackup(ctx, u, src, "local", "files")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"img/a.txt", "img/b.txt", "img2/c.txt"} {
		put(name, "changed")
	}
	check := func(name, want string) {
		got, err := os.ReadFile(filepath.Join(src.DocumentRoot, name))
		if err != nil || string(got) != want {
			t.Fatalf("unexpected %s %q %v", name, got, err)
		}
	}
	entries, err := h.InspectBackup(ctx, backup.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range entries {
		if item.Path == "files/img/a.txt" && item.Exists && item.Size == 3 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing conflict")
	}
	for _, opts := range []RestoreOptions{{Mode: "selected"}, {Mode: "selected", Paths: []string{"files/img/a.txt", "files/missing"}}, {Mode: "invalid"}, {Mode: "database"}} {
		if _, err = h.RestoreSelection(ctx, u, backup.ID, src, opts); err == nil {
			t.Fatal("empty or invalid selection accepted")
		}
		check("img/a.txt", "changed")
	}
	res, err := h.RestoreSelection(ctx, u, backup.ID, src, RestoreOptions{Mode: "selected", Paths: []string{"files/img/a.txt"}})
	if err != nil || res.RestoredFiles != 1 {
		t.Fatal(res, err)
	}
	check("img/a.txt", "old")
	check("img/b.txt", "changed")
	res, err = h.RestoreSelection(ctx, u, backup.ID, src, RestoreOptions{Mode: "selected", Paths: []string{"files/img/"}})
	if err != nil || res.RestoredFiles != 2 {
		t.Fatal(res, err)
	}
	check("img/b.txt", "old")
	check("img2/c.txt", "changed")
}

func TestDatabaseOnlyPending(t *testing.T) {
	t.Setenv("TULPAR_MYSQL_ADMIN_HOST", "")
	h, u, src := schedulerFixture(t)
	ctx := t.Context()
	b, err := h.CreateBackup(ctx, u, src, "local", "files")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(b.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"files/unselected.txt", "databases/demo.sql"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("SELECT 1;")); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadDir(src.DocumentRoot)
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.RestoreSelection(ctx, u, b.ID, src, RestoreOptions{Mode: "database"})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadDir(src.DocumentRoot)
	if err != nil || len(before) != len(after) || res.Status != "pending_sql_import" || len(res.PendingSQL) != 1 || res.RestoredFiles != 0 || res.SafetySnapshot != "" {
		t.Fatalf("unexpected restore %#v %v", res, err)
	}
	if _, err = h.InspectBackup(ctx, b.ID, src); err != nil {
		t.Fatal(err)
	}
}
