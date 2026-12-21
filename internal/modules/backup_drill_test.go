package modules

import (
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupDrill(t *testing.T) {
	h, u, d := schedulerFixture(t)
	ctx := t.Context()
	b, err := h.CreateBackup(ctx, u, d, "local", "files")
	if err != nil {
		t.Fatal(err)
	}
	r, err := h.RehearseBackup(ctx, b.ID)
	if err != nil || r.Files < 1 {
		t.Fatal(r, err)
	}
	if err = os.WriteFile(b.ArchivePath, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = h.RehearseBackup(ctx, b.ID); err == nil {
		t.Fatal("broken ZIP accepted")
	}
}

func TestResticDrillRetention(t *testing.T) {
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic unavailable")
	}
	root := t.TempDir()
	t.Setenv("RESTIC_REPOSITORY", filepath.Join(root, "repo"))
	t.Setenv("RESTIC_PASSWORD", rand.Text())
	t.Setenv("RESTIC_CACHE_DIR", filepath.Join(root, "cache"))
	for _, k := range []string{"RESTIC_PASSWORD_FILE", "RESTIC_PASSWORD_COMMAND", "RESTIC_REPOSITORY_FILE"} {
		t.Setenv(k, "")
	}
	t.Setenv("TULPAR_BACKUP_DRILL", "1")
	ctx := t.Context()
	if out, err := exec.CommandContext(ctx, "restic", "init").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	h, u, d := schedulerFixture(t)
	p, err := h.SaveBackupPolicy(ctx, u, d, "* * * * *", "snapshot", "local", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	var previous string
	for i := 0; i < 2; i++ {
		if err = os.WriteFile(filepath.Join(d.DocumentRoot, "version.txt"), []byte{byte(i)}, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = h.runScheduledBackup(ctx, *p, time.Now().Add(time.Duration(i)*time.Minute), false); err != nil {
			t.Fatal(err)
		}
		items, err := h.ListBackups(ctx, u)
		if err != nil || len(items) != 1 || len(items[0].SnapshotID) != 64 || items[0].SnapshotID == previous {
			t.Fatal(items, err)
		}
		if previous != "" {
			if _, err = verifyRemote(ctx, backupRepository("local"), previous, ""); err == nil {
				t.Fatal("expired snapshot still available")
			}
		}
		previous = items[0].SnapshotID
		if _, err = h.VerifyBackup(ctx, items[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	items, err := h.ListBackups(ctx, u)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	repo := backupRepository("local")
	t.Setenv("RESTIC_REPOSITORY", filepath.Join(root, "missing"))
	if err = h.DeleteBackup(ctx, items[0].ID); err == nil {
		t.Fatal("offline repository reported success")
	}
	t.Setenv("RESTIC_REPOSITORY", repo)
	if err = h.DeleteBackup(ctx, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err = verifyRemote(ctx, repo, previous, ""); err == nil {
		t.Fatal("manual delete retained snapshot")
	}
}
