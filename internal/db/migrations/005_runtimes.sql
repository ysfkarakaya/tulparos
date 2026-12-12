-- 005_runtimes.sql: Advanced PHP / Node.js / Python Runtime Version Manager with Auto-Update & php.ini settings

CREATE TABLE IF NOT EXISTS runtimes (
    id                  TEXT PRIMARY KEY,
    engine              TEXT NOT NULL CHECK (engine IN ('php', 'node', 'python')),
    channel             TEXT NOT NULL,
    installed_version   TEXT NOT NULL DEFAULT '',
    latest_version      TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'available' CHECK (status IN ('installed', 'available', 'update_available')),
    is_default          INTEGER NOT NULL DEFAULT 0,
    auto_update         INTEGER NOT NULL DEFAULT 0,
    eol_date            TEXT NOT NULL DEFAULT '',
    install_path        TEXT NOT NULL DEFAULT '',
    memory_limit        TEXT NOT NULL DEFAULT '256M',
    upload_max_filesize TEXT NOT NULL DEFAULT '64M',
    max_execution_time  INTEGER NOT NULL DEFAULT 60,
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_runtimes_engine ON runtimes(engine);
