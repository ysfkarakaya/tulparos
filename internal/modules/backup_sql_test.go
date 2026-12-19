package modules

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Only use with disposable instances initialized by the integration harness.
func TestIsolatedDatabaseRestore(t *testing.T) {
	pass := os.Getenv("TULPAR_TEST_EPHEMERAL_PASSWORD")
	if pass == "" || os.Getenv("PGHOST") != "127.0.0.1" || os.Getenv("TULPAR_MYSQL_ADMIN_HOST") != "127.0.0.1" || os.Getenv("PGPORT") != "55432" || os.Getenv("TULPAR_MYSQL_ADMIN_PORT") != "53306" {
		t.Skip("isolated SQL fixture not configured")
	}
	for _, engine := range []string{"mariadb", "postgresql"} {
		t.Run(engine, func(t *testing.T) {
			pass := pass
			ctx := t.Context()
			h, u, d := schedulerFixture(t)
			name := "source_" + engine
			user := "tenant_test"
			if _, err := h.CreateDomainDatabase(ctx, u.ID, d.ID, engine, name, user, pass, false); err != nil {
				t.Fatal(err)
			}
			query := func(db, sql string) string {
				var cmd *exec.Cmd
				if engine == "postgresql" {
					cmd = exec.CommandContext(ctx, "psql", "-XAt", "-U", user, "-d", db, "-c", sql)
					cmd.Env = append(os.Environ(), "PGPASSWORD="+pass)
				} else {
					cmd = exec.CommandContext(ctx, "mariadb", "--no-defaults", "-h127.0.0.1", "-P53306", "-u", user, "-N", db, "-e", sql)
					cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
				}
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				return strings.TrimSpace(string(out))
			}
			query(name, "CREATE TABLE sample (v int); INSERT INTO sample VALUES (42)")
			b, err := h.CreateBackup(ctx, u, d, "local", "database")
			if err != nil {
				t.Fatal(err)
			}
			query(name, "UPDATE sample SET v=99")
			opts := RestoreOptions{Mode: "database"}
			pending, err := h.RestoreSelection(ctx, u, b.ID, d, opts)
			if err != nil || len(pending.PendingSQL) != 1 {
				t.Fatal(pending, err)
			}
			h.SetSandboxMode(false)
			drill, err := h.RehearseBackup(ctx, b.ID)
			if err != nil || drill.Dumps != 1 || drill.Files != 0 {
				t.Fatal(drill, err)
			}
			foreign := *d
			foreign.ID = "other-domain"
			check, err := h.RestoreSelection(ctx, u, b.ID, &foreign, opts)
			if err != nil || len(check.PendingSQL) != 1 || len(check.ImportedSQL) != 0 {
				t.Fatal(check, err)
			}
			res, err := h.RestoreSelection(ctx, u, b.ID, d, opts)
			if err != nil || len(res.ImportedSQL) != 1 || len(res.PendingSQL) != 0 {
				t.Fatal(res, err)
			}
			if query(res.ImportedSQL[0], "SELECT v FROM sample") != "42" || query(name, "SELECT v FROM sample") != "99" {
				t.Fatal("restore mismatch")
			}

			// The imported DB and source share a tenant role. Dropping just
			// the copy must leave the source accessible to the same user.
			t.Setenv("PGUSER", "fixture")
			t.Setenv("PGPASSWORD", pass)
			t.Setenv("TULPAR_MYSQL_ADMIN_USER", "fixture")
			t.Setenv("TULPAR_MYSQL_ADMIN_PASS", pass)
			var copyID string
			if err := h.store.Reader.QueryRow("SELECT id FROM hosted_databases WHERE db_name=?", res.ImportedSQL[0]).Scan(&copyID); err != nil {
				t.Fatal(err)
			}
			if err := h.DeleteDatabase(ctx, copyID); err != nil {
				t.Fatal(err)
			}
			if query(name, "SELECT v FROM sample") != "99" {
				t.Fatal("source inaccessible after copy removal")
			}
			fresh, err := h.CreateDomainDatabase(ctx, u.ID, d.ID, engine, "fresh_db", "fresh_user", pass, false)
			if err != nil || !fresh.Provisioned {
				t.Fatal("live provision failed", err)
			}
			user = "fresh_user"
			if query("fresh_db", "SELECT 1") != "1" {
				t.Fatal("provisioned user cannot connect")
			}
			if err := h.UpdateDatabase(ctx, fresh.ID, false, pass+"x"); err != nil {
				t.Fatal(err)
			}
			pass = pass + "x"
			if query("fresh_db", "SELECT 1") != "1" {
				t.Fatal("password rotation failed")
			}
			if err := h.DeleteDatabase(ctx, fresh.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}
