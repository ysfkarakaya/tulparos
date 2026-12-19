package modules

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ysfkarakaya/tulparos/internal/core"
)

// Only newly tagged dumps may be imported automatically. Old .sql archives
// do not distinguish PostgreSQL from MariaDB. Never guess from SQL text.
func (h *HostingService) restoreDatabaseCopy(ctx context.Context, d *core.Domain, f *zip.File) (string, error) {
	if h.sandbox {
		return "", errors.New("database restore disabled in sandbox")
	}
	engine := strings.TrimPrefix(f.Comment, "tulparos:")
	suffix := ".sql"
	if engine == "postgresql" {
		suffix = ".pgdump"
	}
	name := strings.TrimSuffix(strings.TrimPrefix(f.Name, "databases/"), suffix)
	if (engine != "postgresql" && engine != "mariadb") || f.Comment != "tulparos:"+engine || !safeIdentRegex.MatchString(name) || f.Name != "databases/"+name+suffix || f.UncompressedSize64 == 0 {
		return "", errors.New("unrecognized database dump")
	}
	var id string
	if err := h.store.Reader.QueryRowContext(ctx, "SELECT id FROM hosted_databases WHERE domain_id=? AND user_id=? AND engine=? AND db_name=?", d.ID, d.UserID, engine, name).Scan(&id); err != nil {
		return "", err
	}
	dbEngine, dbName, user, pass, err := h.loadDBCreds(ctx, id)
	if err != nil || dbEngine != engine || dbName != name || pass == "" || !safeIdentRegex.MatchString(user) || user == "root" || user == "postgres" {
		return "", errors.New("missing tenant database credentials")
	}
	src, err := f.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// The tenant role must be allowed to create a new database. No admin fallback.
	copyName := "restore_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	var create, load *exec.Cmd
	if engine == "postgresql" {
		args := []string{"-w", "-h", dumpSetting("PGHOST", "127.0.0.1"), "-p", dumpSetting("PGPORT", "5432"), "-U", user}
		create = exec.CommandContext(ctx, "createdb", append(args, "--maintenance-db="+name, "--template=template0", copyName)...)
		load = exec.CommandContext(ctx, "pg_restore", append(args, "--no-owner", "--no-privileges", "--single-transaction", "--exit-on-error", "-d", copyName)...)
		create.Env = append(os.Environ(), "PGPASSWORD="+pass)
	} else {
		bin, ok := findExecutable("mariadb")
		if !ok {
			bin = "mysql"
		}
		args := []string{"--no-defaults", "--binary-mode", "--local-infile=0", "-h", dumpSetting("TULPAR_MYSQL_ADMIN_HOST", "127.0.0.1"), "-P" + dumpSetting("TULPAR_MYSQL_ADMIN_PORT", "3306"), "-u", user}
		create = exec.CommandContext(ctx, bin, append(args, "-e", "CREATE DATABASE `"+copyName+"`")...)
		load = exec.CommandContext(ctx, bin, append(args, copyName)...)
		create.Env = append(os.Environ(), "MYSQL_PWD="+pass)
	}
	if load.Err != nil {
		return "", load.Err
	}
	load.Env = create.Env
	load.Stdin = src
	if err = create.Run(); err != nil {
		return "", err
	}
	if err = load.Run(); err != nil {
		return copyName, err
	}
	if _, err = h.recordCreatedDatabase(ctx, d.UserID, d.ID, engine, copyName, user, pass, false, true); err != nil {
		return copyName, err
	}
	return copyName, nil
}
