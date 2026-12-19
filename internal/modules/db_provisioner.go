package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type dbAdminCreds struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *HostingService) resolveDBAdminCreds(ctx context.Context, engine string) (dbAdminCreds, bool) {
	// 1. Check encrypted vault setting first (written automatically by `tulpar install --profile web|full`)
	settingKey := "db.admin." + engine
	var raw string
	var enc int
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT value, encrypted FROM settings WHERE key = ?`, settingKey).Scan(&raw, &enc); err == nil && raw != "" {
		if enc == 1 && h.vault != nil {
			if dec, dErr := h.vault.Decrypt(raw); dErr == nil {
				raw = dec
			}
		}
		var c dbAdminCreds
		if json.Unmarshal([]byte(raw), &c) == nil && c.Username != "" {
			if c.Host == "" {
				c.Host = "127.0.0.1"
			}
			if c.Port == "" {
				if engine == "postgresql" {
					c.Port = "5432"
				} else {
					c.Port = "3306"
				}
			}
			return c, true
		}
	}

	// 2. Fallback to operator environment variables
	switch engine {
	case "mariadb":
		user := strings.TrimSpace(os.Getenv("TULPAR_MYSQL_ADMIN_USER"))
		pass := os.Getenv("TULPAR_MYSQL_ADMIN_PASS")
		if user == "" {
			return dbAdminCreds{}, false
		}
		host, port := databaseAddress("mariadb")
		return dbAdminCreds{Host: host, Port: port, Username: user, Password: pass}, true
	case "postgresql":
		user := strings.TrimSpace(os.Getenv("PGUSER"))
		pass := os.Getenv("PGPASSWORD")
		if user == "" {
			return dbAdminCreds{}, false
		}
		host, port := databaseAddress("postgresql")
		return dbAdminCreds{Host: host, Port: port, Username: user, Password: pass}, true
	default:
		return dbAdminCreds{}, false
	}
}

// provisionDatabaseEngine executes real CREATE DATABASE / CREATE USER / GRANT statements
// when live mode is active and admin credentials for MariaDB or PostgreSQL are configured.
// Returns (provisioned bool, detail string, err error).
func (h *HostingService) provisionDatabaseEngine(ctx context.Context, engine, dbName, dbUser, password string, remoteAccess bool) (bool, string, error) {
	if h.sandbox {
		return false, "sandbox", nil
	}
	if !safeIdentRegex.MatchString(dbName) || !safeIdentRegex.MatchString(dbUser) {
		return false, "", errors.New("invalid database or user identifier")
	}
	creds, ok := h.resolveDBAdminCreds(ctx, engine)
	if !ok {
		return false, "unconfigured", errors.New("database engine not configured")
	}

	if engine == "postgresql" && remoteAccess {
		return false, "", errors.New("configure PostgreSQL remote access on the server")
	}
	pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	switch engine {
	case "mariadb":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?timeout=5s&multiStatements=false", creds.Username, creds.Password, creds.Host, creds.Port)
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			return false, "", fmt.Errorf("mariadb open failed: %w", err)
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return false, "", fmt.Errorf("mariadb unreachable at %s:%s: %w", creds.Host, creds.Port, err)
		}
		hostScope := "127.0.0.1"
		if remoteAccess {
			hostScope = "%"
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", dbName)); err != nil {
			return false, "", fmt.Errorf("mariadb CREATE DATABASE failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%s' IDENTIFIED BY ?", dbUser, hostScope), password); err != nil {
			return false, "", fmt.Errorf("mariadb CREATE USER failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("ALTER USER '%s'@'%s' IDENTIFIED BY ?", dbUser, hostScope), password); err != nil {
			return false, "", fmt.Errorf("mariadb ALTER USER failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%s'", dbName, dbUser, hostScope)); err != nil {
			return false, "", fmt.Errorf("mariadb GRANT failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, "FLUSH PRIVILEGES"); err != nil {
			return false, "", err
		}
		return true, fmt.Sprintf("mariadb %s:%s", creds.Host, creds.Port), nil

	case "postgresql":
		u := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(creds.Username, creds.Password),
			Host:   creds.Host + ":" + creds.Port,
			Path:   "postgres",
		}
		db, err := sql.Open("pgx", u.String())
		if err != nil {
			return false, "", fmt.Errorf("postgresql open failed: %w", err)
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return false, "", fmt.Errorf("postgresql unreachable at %s:%s: %w", creds.Host, creds.Port, err)
		}
		// Safely escape single quotes in password literal (PostgreSQL DDL does not support $1 params for CREATE ROLE)
		pgPass := "'" + strings.ReplaceAll(password, "'", "''") + "'"
		var roleExists int
		_ = db.QueryRowContext(pCtx, `SELECT 1 FROM pg_roles WHERE rolname = $1`, dbUser).Scan(&roleExists)
		if roleExists == 0 {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf(`CREATE ROLE "%s" LOGIN PASSWORD %s`, dbUser, pgPass)); err != nil {
				return false, "", fmt.Errorf("postgresql CREATE ROLE failed: %w", err)
			}
		} else {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf(`ALTER ROLE "%s" WITH LOGIN PASSWORD %s`, dbUser, pgPass)); err != nil {
				return false, "", fmt.Errorf("postgresql ALTER ROLE failed: %w", err)
			}
		}
		var dbExists int
		_ = db.QueryRowContext(pCtx, `SELECT 1 FROM pg_database WHERE datname = $1`, dbName).Scan(&dbExists)
		if dbExists == 0 {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf(`CREATE DATABASE "%s" OWNER "%s"`, dbName, dbUser)); err != nil {
				return false, "", fmt.Errorf("postgresql CREATE DATABASE failed: %w", err)
			}
		}
		return true, fmt.Sprintf("postgresql %s:%s", creds.Host, creds.Port), nil
	default:
		return false, "unsupported", errors.New("unsupported database engine")
	}
}

// dropDatabaseEngine removes the database and user from MariaDB/PostgreSQL when live mode is active.
func (h *HostingService) dropDatabaseEngine(ctx context.Context, engine, dbName, dbUser string) error {
	if h.sandbox {
		return nil
	}
	if !safeIdentRegex.MatchString(dbName) || !safeIdentRegex.MatchString(dbUser) {
		return errors.New("invalid database identifiers")
	}
	creds, ok := h.resolveDBAdminCreds(ctx, engine)
	if !ok {
		return errors.New("database engine not configured")
	}
	pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	switch engine {
	case "mariadb":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?timeout=5s&multiStatements=false", creds.Username, creds.Password, creds.Host, creds.Port)
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return err
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", dbName)); err != nil {
			return fmt.Errorf("mariadb DROP DATABASE failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'127.0.0.1'", dbUser)); err != nil {
			return err
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%%'", dbUser)); err != nil {
			return err
		}
		if _, err := db.ExecContext(pCtx, "FLUSH PRIVILEGES"); err != nil {
			return err
		}
		return nil

	case "postgresql":
		u := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(creds.Username, creds.Password),
			Host:   creds.Host + ":" + creds.Port,
			Path:   "postgres",
		}
		db, err := sql.Open("pgx", u.String())
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return err
		}
		if _, err := db.ExecContext(pCtx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, dbName); err != nil {
			return err
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s"`, dbName)); err != nil {
			return fmt.Errorf("postgresql DROP DATABASE failed: %w", err)
		}
		if _, err := db.ExecContext(pCtx, fmt.Sprintf(`DROP ROLE IF EXISTS "%s"`, dbUser)); err != nil {
			return err
		}
		return nil
	}
	return nil
}

// syncDatabaseAccessEngine synchronizes remote_access grants and/or password updates to MariaDB/PostgreSQL.
func (h *HostingService) syncDatabaseAccessEngine(ctx context.Context, engine, dbName, dbUser, password string, remoteAccess bool) error {
	if h.sandbox {
		return nil
	}
	if !safeIdentRegex.MatchString(dbName) || !safeIdentRegex.MatchString(dbUser) {
		return errors.New("invalid database identifiers")
	}
	creds, ok := h.resolveDBAdminCreds(ctx, engine)
	if !ok {
		return errors.New("database engine not configured")
	}
	pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	switch engine {
	case "mariadb":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?timeout=5s&multiStatements=false", creds.Username, creds.Password, creds.Host, creds.Port)
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return err
		}
		if password != "" {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'127.0.0.1' IDENTIFIED BY ?", dbUser), password); err != nil {
				return err
			}
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("ALTER USER '%s'@'127.0.0.1' IDENTIFIED BY ?", dbUser), password); err != nil {
				return err
			}
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'127.0.0.1'", dbName, dbUser)); err != nil {
				return err
			}
		}
		if remoteAccess && password != "" {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY ?", dbUser), password); err != nil {
				return fmt.Errorf("mariadb create remote user: %w", err)
			}
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("ALTER USER '%s'@'%%' IDENTIFIED BY ?", dbUser), password); err != nil {
				return err
			}
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%%'", dbName, dbUser)); err != nil {
				return fmt.Errorf("mariadb grant remote user: %w", err)
			}
		} else if !remoteAccess {
			if _, err := db.ExecContext(pCtx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%%'", dbUser)); err != nil {
				return err
			}
		}
		if _, err := db.ExecContext(pCtx, "FLUSH PRIVILEGES"); err != nil {
			return err
		}
		return nil

	case "postgresql":
		if password == "" {
			return nil
		}
		u := &url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(creds.Username, creds.Password),
			Host:   creds.Host + ":" + creds.Port,
			Path:   "postgres",
		}
		db, err := sql.Open("pgx", u.String())
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := db.PingContext(pCtx); err != nil {
			return err
		}
		pgPass := "'" + strings.ReplaceAll(password, "'", "''") + "'"
		_, err = db.ExecContext(pCtx, fmt.Sprintf(`ALTER ROLE "%s" WITH LOGIN PASSWORD %s`, dbUser, pgPass))
		return err
	}
	return nil
}
