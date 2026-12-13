package modules

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/filemgr"
)

// =========================================================================
// 1. BUILT-IN SQL DATABASE EXPLORER (MariaDB / PostgreSQL via database/sql)
// =========================================================================

type DBQueryResult struct {
	Connected  bool       `json:"connected"`
	Engine     string     `json:"engine"`
	DBName     string     `json:"db_name"`
	Columns    []string   `json:"columns"`
	Rows       [][]string `json:"rows"`
	RowCount   int        `json:"row_count"`
	DurationMs int64      `json:"duration_ms"`
	Message    string     `json:"message,omitempty"`
}

func (h *HostingService) loadDBCreds(ctx context.Context, dbID string) (engine, dbName, dbUser, pass string, err error) {
	var enc string
	err = h.store.Reader.QueryRowContext(ctx, `SELECT engine, db_name, db_user, password_enc FROM hosted_databases WHERE id = ?`, dbID).Scan(&engine, &dbName, &dbUser, &enc)
	if err != nil {
		return "", "", "", "", errors.New("database not found")
	}
	if h.vault != nil {
		if dec, dErr := h.vault.Decrypt(enc); dErr == nil {
			pass = dec
		}
	}
	return engine, dbName, dbUser, pass, nil
}

func openHostedSQLDB(engine, dbName, dbUser, pass string, multiStatements bool, timeout time.Duration) (*sql.DB, error) {
	switch engine {
	case "mariadb":
		host, port := databaseAddress(engine)
		cfg := mysql.NewConfig()
		cfg.User = dbUser
		cfg.Passwd = pass
		cfg.Net = "tcp"
		cfg.Addr = net.JoinHostPort(host, port)
		cfg.DBName = dbName
		cfg.Timeout = timeout
		cfg.ReadTimeout = timeout
		cfg.WriteTimeout = timeout
		cfg.MultiStatements = multiStatements
		cfg.ParseTime = false
		return sql.Open("mysql", cfg.FormatDSN())
	case "postgresql":
		host, portStr := databaseAddress(engine)
		portNum, pErr := strconv.Atoi(portStr)
		if pErr != nil || portNum <= 0 || portNum > 65535 {
			portNum = 5432
		}
		connCfg, err := pgx.ParseConfig("")
		if err != nil {
			return nil, err
		}
		connCfg.Host = host
		connCfg.Port = uint16(portNum)
		connCfg.User = dbUser
		connCfg.Password = pass
		connCfg.Database = dbName
		connCfg.ConnectTimeout = timeout
		// Simple protocol allows arbitrary SQL scripts without invoking psql or shell meta-commands.
		connCfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		return stdlib.OpenDB(*connCfg), nil
	default:
		return nil, fmt.Errorf("SQL gezgini %s motoru için desteklenmiyor", engine)
	}
}

func formatSQLValue(v any) string {
	switch val := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(val)
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(val)
	}
}

func executeExplorerQuery(ctx context.Context, db *sql.DB, engine, dbName, query string) (*DBQueryResult, error) {
	res := &DBQueryResult{Engine: engine, DBName: dbName, Columns: []string{}, Rows: [][]string{}}
	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		res.DurationMs = time.Since(start).Milliseconds()
		res.Message = err.Error()
		return res, nil
	}
	res.Connected = true

	rows, err := db.QueryContext(ctx, query)
	res.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Message = err.Error()
		return res, nil
	}
	defer func() { _ = rows.Close() }()

	cols, colErr := rows.Columns()
	if colErr != nil {
		res.Message = colErr.Error()
		return res, nil
	}
	if len(cols) == 0 {
		res.Message = "OK"
		return res, nil
	}
	res.Columns = cols
	rawVals := make([]any, len(cols))
	scanDest := make([]any, len(cols))
	for i := range rawVals {
		scanDest[i] = &rawVals[i]
	}
	for rows.Next() {
		if len(res.Rows) >= 500 {
			break
		}
		if err := rows.Scan(scanDest...); err != nil {
			res.Message = err.Error()
			return res, nil
		}
		row := make([]string, len(cols))
		for i, v := range rawVals {
			row[i] = formatSQLValue(v)
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		res.Message = err.Error()
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

// ListDatabaseTables returns tables inside a hosted MariaDB or PostgreSQL database.
func (h *HostingService) ListDatabaseTables(ctx context.Context, dbID string) (*DBQueryResult, error) {
	engine, dbName, _, _, err := h.loadDBCreds(ctx, dbID)
	if err != nil {
		return nil, err
	}
	if engine == "valkey" {
		return &DBQueryResult{
			Connected: false, Engine: engine, DBName: dbName,
			Columns: []string{"info"}, Rows: [][]string{},
			Message: "Valkey anahtar/değer önbellek motorudur; SQL tablosu içermez.",
		}, nil
	}
	q := "SHOW TABLES;"
	if engine == "postgresql" {
		q = "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename;"
	}
	return h.RunDatabaseQuery(ctx, dbID, q)
}

// RunDatabaseQuery executes an SQL query against a hosted MariaDB/PostgreSQL database via database/sql with a 10s timeout.
func (h *HostingService) RunDatabaseQuery(ctx context.Context, dbID, query string) (*DBQueryResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("SQL query is required")
	}
	engine, dbName, dbUser, pass, err := h.loadDBCreds(ctx, dbID)
	if err != nil {
		return nil, err
	}
	res := &DBQueryResult{Engine: engine, DBName: dbName, Columns: []string{}, Rows: [][]string{}}
	if engine != "mariadb" && engine != "postgresql" {
		res.Message = fmt.Sprintf("SQL gezgini %s motoru için desteklenmiyor.", engine)
		return res, nil
	}

	qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	sqlDB, err := openHostedSQLDB(engine, dbName, dbUser, pass, false, 10*time.Second)
	if err != nil {
		res.Message = err.Error()
		return res, nil
	}
	defer func() { _ = sqlDB.Close() }()
	sqlDB.SetMaxOpenConns(1)

	return executeExplorerQuery(qCtx, sqlDB, engine, dbName, query)
}

// ExportDatabaseSQL dumps a single hosted database as raw SQL text.
func (h *HostingService) ExportDatabaseSQL(ctx context.Context, dbID string) (string, string, error) {
	engine, dbName, dbUser, pass, err := h.loadDBCreds(ctx, dbID)
	if err != nil {
		return "", "", err
	}
	eCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch engine {
	case "mariadb":
		bin, ok := findExecutable("mysqldump")
		if !ok {
			bin, ok = findExecutable("mariadb-dump")
		}
		if !ok {
			return "", dbName, errors.New("mysqldump/mariadb-dump CLI not installed")
		}
		cmd = exec.CommandContext(eCtx, bin, "-h", dumpSetting("TULPAR_MYSQL_ADMIN_HOST", "127.0.0.1"), "-P"+dumpSetting("TULPAR_MYSQL_ADMIN_PORT", "3306"), "-u", dbUser, "--single-transaction", dbName)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
	case "postgresql":
		bin, ok := findExecutable("pg_dump")
		if !ok {
			return "", dbName, errors.New("pg_dump CLI not installed")
		}
		cmd = exec.CommandContext(eCtx, bin, "-w", "-h", dumpSetting("PGHOST", "127.0.0.1"), "-p", dumpSetting("PGPORT", "5432"), "-U", dbUser, dbName)
		cmd.Env = append(os.Environ(), "PGPASSWORD="+pass)
	default:
		return "", dbName, errors.New("export only supported for MariaDB and PostgreSQL")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", dbName, fmt.Errorf("export failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return string(out), dbName, nil
}

// ImportDatabaseSQL imports SQL text directly into the hosted database via database/sql (never invoking CLI clients).
func (h *HostingService) ImportDatabaseSQL(ctx context.Context, dbID, sqlText string) error {
	if strings.TrimSpace(sqlText) == "" {
		return errors.New("empty SQL input")
	}
	engine, dbName, dbUser, pass, err := h.loadDBCreds(ctx, dbID)
	if err != nil {
		return err
	}
	if engine != "mariadb" && engine != "postgresql" {
		return errors.New("import only supported for MariaDB and PostgreSQL")
	}
	iCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	sqlDB, err := openHostedSQLDB(engine, dbName, dbUser, pass, true, 60*time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	sqlDB.SetMaxOpenConns(1)

	if err := sqlDB.PingContext(iCtx); err != nil {
		return fmt.Errorf("SQL import connection failed: %w", err)
	}
	if _, err := sqlDB.ExecContext(iCtx, sqlText); err != nil {
		return fmt.Errorf("SQL import failed: %w", err)
	}
	return nil
}

// =========================================================================
// 2. BUILT-IN NODE.JS / PYTHON / CUSTOM APP PROCESS MANAGER (PM2-STYLE)
// =========================================================================

type AppProcess struct {
	ID          string            `json:"id"`
	UserID      string            `json:"user_id"`
	DomainID    string            `json:"domain_id"`
	Name        string            `json:"name"`
	Runtime     string            `json:"runtime"` // node | python | go | custom
	Command     string            `json:"command"`
	WorkingDir  string            `json:"working_dir"`
	Port        int               `json:"port"`
	EnvVars     map[string]string `json:"env_vars,omitempty"`
	AutoRestart bool              `json:"auto_restart"`
	Status      string            `json:"status"` // running | stopped | crashed
	PID         int               `json:"pid"`
	Restarts    int               `json:"restarts"`
	LastError   string            `json:"last_error,omitempty"`
	CreatedAt   string            `json:"created_at"`
}

type runningAppProc struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	logs   []string
	mu     sync.Mutex
}

func (p *runningAppProc) appendLog(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.logs = append(p.logs, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line))
	if len(p.logs) > 200 {
		p.logs = p.logs[len(p.logs)-200:]
	}
}

func (p *runningAppProc) snapshotLogs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, len(p.logs))
	copy(out, p.logs)
	return out
}

var (
	appProcMu    sync.Mutex
	appProcState = map[string]*runningAppProc{}
)

func allocateFreeLocalPort(preferred int) int {
	if preferred >= 3000 && preferred <= 65000 {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferred)); err == nil {
			_ = ln.Close()
			return preferred
		}
	}
	for p := 3100; p < 3999; p++ {
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			_ = ln.Close()
			return p
		}
	}
	return 3100
}

func (h *HostingService) ListAppProcesses(ctx context.Context, actor *core.User, domainID string) ([]AppProcess, error) {
	var rows *sql.Rows
	var err error
	if domainID != "" {
		rows, err = h.store.Reader.QueryContext(ctx, `
			SELECT id, user_id, domain_id, name, runtime, command, working_dir, port, env_enc, auto_restart, status, pid, restarts, last_error, created_at
			FROM app_processes WHERE domain_id = ? ORDER BY created_at DESC
		`, domainID)
	} else if actor.Role == core.RoleAdmin {
		rows, err = h.store.Reader.QueryContext(ctx, `
			SELECT id, user_id, domain_id, name, runtime, command, working_dir, port, env_enc, auto_restart, status, pid, restarts, last_error, created_at
			FROM app_processes ORDER BY created_at DESC
		`)
	} else {
		rows, err = h.store.Reader.QueryContext(ctx, `
			SELECT id, user_id, domain_id, name, runtime, command, working_dir, port, env_enc, auto_restart, status, pid, restarts, last_error, created_at
			FROM app_processes WHERE user_id = ? ORDER BY created_at DESC
		`, actor.ID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	appProcMu.Lock()
	defer appProcMu.Unlock()

	out := []AppProcess{}
	for rows.Next() {
		var p AppProcess
		var envEnc string
		var ar int
		if err := rows.Scan(&p.ID, &p.UserID, &p.DomainID, &p.Name, &p.Runtime, &p.Command, &p.WorkingDir, &p.Port, &envEnc, &ar, &p.Status, &p.PID, &p.Restarts, &p.LastError, &p.CreatedAt); err == nil {
			p.AutoRestart = ar == 1
			if envEnc != "" && h.vault != nil {
				if dec, dErr := h.vault.Decrypt(envEnc); dErr == nil {
					_ = json.Unmarshal([]byte(dec), &p.EnvVars)
				}
			}
			if _, live := appProcState[p.ID]; live {
				p.Status = "running"
			} else if p.Status == "running" {
				p.Status = "stopped"
				p.PID = 0
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func (h *HostingService) CreateAppProcess(ctx context.Context, actor *core.User, domain *core.Domain, req AppProcess) (*AppProcess, error) {
	if domain == nil {
		return nil, errors.New("domain is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = domain.Name + "-app"
	}
	cmdStr := strings.TrimSpace(req.Command)
	if cmdStr == "" {
		return nil, errors.New("start command is required (e.g. 'node server.js' or 'python -m http.server $PORT')")
	}
	rt := strings.TrimSpace(strings.ToLower(req.Runtime))
	if rt == "" {
		rt = "node"
	}
	workDir := strings.TrimSpace(req.WorkingDir)
	if workDir == "" {
		workDir = domain.DocumentRoot
	} else if domain.DocumentRoot != "" {
		rel := workDir
		if filepath.IsAbs(workDir) {
			absRoot, rErr := filepath.Abs(domain.DocumentRoot)
			absWork, wErr := filepath.Abs(workDir)
			if rErr != nil || wErr != nil {
				return nil, errors.New("invalid working_dir")
			}
			relPath, relErr := filepath.Rel(absRoot, absWork)
			if relErr != nil || relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) {
				return nil, errors.New("working_dir must be inside the domain document root")
			}
			rel = relPath
		}
		safeDir, sErr := filemgr.SafeJoin(domain.DocumentRoot, rel)
		if sErr != nil {
			return nil, fmt.Errorf("invalid working_dir: %w", sErr)
		}
		workDir = safeDir
	}
	port := allocateFreeLocalPort(req.Port)
	envEnc := ""
	if len(req.EnvVars) > 0 && h.vault != nil {
		b, _ := json.Marshal(req.EnvVars)
		envEnc, _ = h.vault.Encrypt(string(b))
	}
	id := newModID("app")
	ar := 0
	if req.AutoRestart {
		ar = 1
	}
	_, err := h.store.Writer.ExecContext(ctx, `
		INSERT INTO app_processes (id, user_id, domain_id, name, runtime, command, working_dir, port, env_enc, auto_restart, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'stopped')
	`, id, domain.UserID, domain.ID, name, rt, cmdStr, workDir, port, envEnc, ar)
	if err != nil {
		return nil, err
	}
	return &AppProcess{
		ID: id, UserID: domain.UserID, DomainID: domain.ID, Name: name, Runtime: rt,
		Command: cmdStr, WorkingDir: workDir, Port: port, EnvVars: req.EnvVars,
		AutoRestart: req.AutoRestart, Status: "stopped", CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (h *HostingService) StartAppProcess(ctx context.Context, procID string) (*AppProcess, error) {
	var p AppProcess
	var envEnc string
	var ar int
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT id, user_id, domain_id, name, runtime, command, working_dir, port, env_enc, auto_restart, restarts, created_at
		FROM app_processes WHERE id = ?
	`, procID).Scan(&p.ID, &p.UserID, &p.DomainID, &p.Name, &p.Runtime, &p.Command, &p.WorkingDir, &p.Port, &envEnc, &ar, &p.Restarts, &p.CreatedAt)
	if err != nil {
		return nil, errors.New("app process not found")
	}
	p.AutoRestart = ar == 1
	envMap := map[string]string{}
	if envEnc != "" && h.vault != nil {
		if dec, dErr := h.vault.Decrypt(envEnc); dErr == nil {
			_ = json.Unmarshal([]byte(dec), &envMap)
		}
	}
	p.EnvVars = envMap

	h.StopAppProcess(ctx, procID)

	runCtx, cancel := context.WithCancel(context.Background())
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "cmd", "/C", p.Command)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", p.Command)
	}
	if p.WorkingDir != "" {
		_ = os.MkdirAll(p.WorkingDir, 0o750)
		cmd.Dir = p.WorkingDir
	}
	env := append([]string{}, os.Environ()...)
	env = append(env, "PORT="+strconv.Itoa(p.Port), "HOST=127.0.0.1")
	for k, v := range envMap {
		if strings.TrimSpace(k) != "" {
			env = append(env, strings.TrimSpace(k)+"="+v)
		}
	}
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		_, _ = h.store.Writer.ExecContext(ctx, `UPDATE app_processes SET status='crashed', last_error=? WHERE id=?`, err.Error(), procID)
		return nil, fmt.Errorf("failed to start app process: %w", err)
	}

	rp := &runningAppProc{cancel: cancel, cmd: cmd}
	rp.appendLog(fmt.Sprintf("Started PID=%d on 127.0.0.1:%d (%s)", cmd.Process.Pid, p.Port, p.Command))

	appProcMu.Lock()
	appProcState[procID] = rp
	appProcMu.Unlock()

	pipeReader := func(r io.Reader, prefix string) {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			rp.appendLog(prefix + sc.Text())
		}
	}
	go pipeReader(stdout, "")
	go pipeReader(stderr, "[ERR] ")

	go func() {
		waitErr := cmd.Wait()
		appProcMu.Lock()
		cur := appProcState[procID]
		if cur == rp {
			delete(appProcState, procID)
		}
		appProcMu.Unlock()

		if runCtx.Err() != nil {
			rp.appendLog("Stopped cleanly.")
			_, _ = h.store.Writer.ExecContext(context.Background(), `UPDATE app_processes SET status='stopped', pid=0 WHERE id=?`, procID)
			return
		}
		errMsg := "exited"
		if waitErr != nil {
			errMsg = waitErr.Error()
		}
		rp.appendLog("Process exited: " + errMsg)
		_, _ = h.store.Writer.ExecContext(context.Background(), `UPDATE app_processes SET status='crashed', pid=0, last_error=?, restarts=restarts+1 WHERE id=?`, errMsg, procID)
	}()

	p.Status = "running"
	p.PID = cmd.Process.Pid
	_, _ = h.store.Writer.ExecContext(ctx, `UPDATE app_processes SET status='running', pid=?, last_error='' WHERE id=?`, p.PID, procID)
	return &p, nil
}

func (h *HostingService) StopAppProcess(ctx context.Context, procID string) {
	appProcMu.Lock()
	rp := appProcState[procID]
	delete(appProcState, procID)
	appProcMu.Unlock()
	if rp != nil {
		rp.cancel()
		if rp.cmd != nil && rp.cmd.Process != nil {
			_ = rp.cmd.Process.Kill()
		}
	}
	_, _ = h.store.Writer.ExecContext(ctx, `UPDATE app_processes SET status='stopped', pid=0 WHERE id=?`, procID)
}

func (h *HostingService) StopAllAppProcesses() {
	appProcMu.Lock()
	procs := make([]*runningAppProc, 0, len(appProcState))
	for id, rp := range appProcState {
		procs = append(procs, rp)
		delete(appProcState, id)
	}
	appProcMu.Unlock()
	for _, rp := range procs {
		rp.cancel()
		if rp.cmd != nil && rp.cmd.Process != nil {
			_ = rp.cmd.Process.Kill()
		}
	}
}

func (h *HostingService) GetAppProcessLogs(procID string) []string {
	appProcMu.Lock()
	rp := appProcState[procID]
	appProcMu.Unlock()
	if rp == nil {
		return []string{"Uygulama şu an çalışmıyor (canlı log akışı başlatıldığında görünür)."}
	}
	return rp.snapshotLogs()
}

func (h *HostingService) DeleteAppProcess(ctx context.Context, procID string) error {
	h.StopAppProcess(ctx, procID)
	_, err := h.store.Writer.ExecContext(ctx, `DELETE FROM app_processes WHERE id = ?`, procID)
	return err
}

// =========================================================================
// 3. WEBMAIL CONFIG & REAL SMTP TEST SENDER
// =========================================================================

type WebmailConfig struct {
	Enabled       bool   `json:"enabled"`
	Provider      string `json:"provider"`                 // builtin | roundcube | snappymail | custom
	URL           string `json:"url"`                      // optional external webmail URL
	Transport     string `json:"transport,omitempty"`      // auto | local | imap | jmap
	IMAPHost      string `json:"imap_host,omitempty"`      // e.g. mail.example.com or 127.0.0.1
	IMAPPort      int    `json:"imap_port,omitempty"`      // 993 (SSL) or 143 (STARTTLS)
	IMAPTLS       bool   `json:"imap_tls"`                 // true => implicit SSL/TLS
	SMTPHost      string `json:"smtp_host,omitempty"`      // e.g. mail.example.com
	SMTPPort      int    `json:"smtp_port,omitempty"`      // 465 (SSL) or 587 (STARTTLS)
	SMTPTLS       bool   `json:"smtp_tls"`                 // true => implicit SSL/TLS
	JMAPOrigin    string `json:"jmap_origin,omitempty"`    // optional https://jmap.example.com
	AutoSubdomain bool   `json:"auto_subdomain"`           // serve installed Roundcube/SnappyMail on webmail.<domain>
}

func (h *HostingService) GetWebmailConfig(ctx context.Context) WebmailConfig {
	cfg := WebmailConfig{
		Enabled:   true,
		Provider:  "builtin",
		Transport: "auto",
		IMAPPort:  993,
		IMAPTLS:   true,
		SMTPPort:  465,
		SMTPTLS:   true,
	}
	var raw string
	if err := h.store.Reader.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'mail.webmail'`).Scan(&raw); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.Provider == "" {
		cfg.Provider = "builtin"
	}
	if cfg.Transport == "" {
		cfg.Transport = "auto"
	}
	if cfg.IMAPPort <= 0 {
		cfg.IMAPPort = 993
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 465
	}
	return cfg
}

// GetSMTPRelayCredentials returns the active SMTP relay config (including decrypted password) for webmail outbound dispatch.
func (h *HostingService) GetSMTPRelayCredentials(ctx context.Context) (enabled bool, host string, port int, username, password string) {
	relay, err := h.getSMTPRelayWithSecret(ctx)
	if err != nil {
		return false, "", 0, "", ""
	}
	return relay.Enabled, relay.Host, relay.Port, relay.Username, relay.Password
}

func (h *HostingService) SaveWebmailConfig(ctx context.Context, cfg WebmailConfig) error {
	b, _ := json.Marshal(cfg)
	_, err := h.store.Writer.ExecContext(ctx, `
		INSERT INTO settings (key, value, encrypted) VALUES ('mail.webmail', ?, 0)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
	`, string(b))
	return err
}

// SendTestEmail attempts real SMTP Relay delivery if configured, otherwise queues the message transparently.
func (h *HostingService) SendTestEmail(ctx context.Context, fromAddr, toAddr string) (string, string, error) {
	fromAddr = strings.TrimSpace(fromAddr)
	toAddr = strings.TrimSpace(toAddr)
	if !strings.Contains(toAddr, "@") {
		return "", "", errors.New("valid recipient email address is required")
	}
	if fromAddr == "" {
		fromAddr = "noreply@tulparos.local"
	}

	relay, _ := h.getSMTPRelayWithSecret(ctx)
	if relay.Enabled && strings.TrimSpace(relay.Host) != "" && relay.Port > 0 {
		addr := fmt.Sprintf("%s:%d", relay.Host, relay.Port)
		var auth smtp.Auth
		if relay.Username != "" {
			auth = smtp.PlainAuth("", relay.Username, relay.Password, relay.Host)
		}
		msg := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: TulparOS SMTP Test\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nMerhaba!\r\nBu e-posta TulparOS E-Posta Teslimat Testi ile gönderildi (%s).\r\n", fromAddr, toAddr, time.Now().Format(time.RFC3339)))
		if err := smtp.SendMail(addr, auth, fromAddr, []string{toAddr}, msg); err != nil {
			_, _ = h.EnqueueMail(ctx, "", fromAddr, toAddr, "TulparOS SMTP Test (Retry)")
			return "failed", err.Error(), err
		}
		return "sent", "SMTP Relay üzerinden gerçek teslimat başarılı (" + addr + ")", nil
	}

	_, _ = h.EnqueueMail(ctx, "", fromAddr, toAddr, "TulparOS SMTP Test")
	return "queued", "SMTP Relay henüz yapılandırılmadığı için mesaj Mail Kuyruğu'na eklendi (gerçek gönderim için SMTP Relay tanımlayın).", nil
}
