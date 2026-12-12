-- 017_enterprise_platform.sql: Backup policies, domain uptime/SSL monitor, app process manager (PM2), and notifications center.

CREATE TABLE IF NOT EXISTS backup_policies (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id TEXT REFERENCES domains(id) ON DELETE CASCADE,
    domain_name TEXT NOT NULL DEFAULT 'panel-all',
    schedule_cron TEXT NOT NULL DEFAULT '0 3 * * *',
    scope TEXT NOT NULL DEFAULT 'full',
    target TEXT NOT NULL DEFAULT 'local',
    retention_count INTEGER NOT NULL DEFAULT 7,
    enabled INTEGER NOT NULL DEFAULT 1,
    last_run_at TEXT,
    last_status TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_backup_policies_user ON backup_policies(user_id);

CREATE TABLE IF NOT EXISTS domain_monitors (
    domain_id TEXT PRIMARY KEY REFERENCES domains(id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL DEFAULT 1,
    check_url TEXT NOT NULL DEFAULT '',
    last_status_code INTEGER NOT NULL DEFAULT 0,
    last_latency_ms INTEGER NOT NULL DEFAULT 0,
    ssl_days_left INTEGER NOT NULL DEFAULT -1,
    ssl_issuer TEXT NOT NULL DEFAULT '',
    uptime_checks INTEGER NOT NULL DEFAULT 0,
    uptime_ok INTEGER NOT NULL DEFAULT 0,
    consecutive_fails INTEGER NOT NULL DEFAULT 0,
    last_checked_at TEXT,
    last_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS app_processes (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    runtime TEXT NOT NULL DEFAULT 'node',
    command TEXT NOT NULL,
    working_dir TEXT NOT NULL DEFAULT '',
    port INTEGER NOT NULL DEFAULT 0,
    env_enc TEXT NOT NULL DEFAULT '',
    auto_restart INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'stopped',
    pid INTEGER NOT NULL DEFAULT 0,
    restarts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_app_processes_domain ON app_processes(domain_id);

CREATE TABLE IF NOT EXISTS notifications (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    level TEXT NOT NULL DEFAULT 'info',
    category TEXT NOT NULL DEFAULT 'system',
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    link TEXT NOT NULL DEFAULT '',
    is_read INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_notifications_user_read ON notifications(user_id, is_read, created_at);
