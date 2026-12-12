-- 004_hosting_modules.sql: First-Party Hosting Modules (DNS, Mail/Stalwart, MariaDB/PostgreSQL/Valkey, SFTPGo, Restic Backups, Cron Jobs)

CREATE TABLE IF NOT EXISTS dns_records (
    id          TEXT PRIMARY KEY,
    domain_id   TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    record_type TEXT NOT NULL CHECK (record_type IN ('A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA', 'NS')),
    name        TEXT NOT NULL,
    value       TEXT NOT NULL,
    ttl         INTEGER NOT NULL DEFAULT 3600,
    priority    INTEGER NOT NULL DEFAULT 0,
    proxied     INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_dns_domain ON dns_records(domain_id);

CREATE TABLE IF NOT EXISTS mailboxes (
    id                    TEXT PRIMARY KEY,
    domain_id             TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    address               TEXT NOT NULL UNIQUE,
    password_hash         TEXT NOT NULL,
    quota_mb              INTEGER NOT NULL DEFAULT 1024,
    used_mb               INTEGER NOT NULL DEFAULT 0,
    forward_to            TEXT NOT NULL DEFAULT '',
    autoresponder_enabled INTEGER NOT NULL DEFAULT 0,
    autoresponder_subject TEXT NOT NULL DEFAULT '',
    autoresponder_body    TEXT NOT NULL DEFAULT '',
    hourly_limit          INTEGER NOT NULL DEFAULT 100,
    status                TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_mailboxes_domain ON mailboxes(domain_id);

CREATE TABLE IF NOT EXISTS hosted_databases (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id     TEXT REFERENCES domains(id) ON DELETE SET NULL,
    engine        TEXT NOT NULL CHECK (engine IN ('mariadb', 'postgresql', 'valkey')),
    db_name       TEXT NOT NULL UNIQUE,
    db_user       TEXT NOT NULL,
    password_enc  TEXT NOT NULL,
    remote_access INTEGER NOT NULL DEFAULT 0,
    size_mb       REAL NOT NULL DEFAULT 0.2,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_hosted_db_user ON hosted_databases(user_id);

CREATE TABLE IF NOT EXISTS sftp_accounts (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id    TEXT REFERENCES domains(id) ON DELETE CASCADE,
    username     TEXT NOT NULL UNIQUE,
    password_enc TEXT NOT NULL,
    home_dir     TEXT NOT NULL,
    quota_mb     INTEGER NOT NULL DEFAULT 5120,
    read_only    INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'active',
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS backups (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id   TEXT REFERENCES domains(id) ON DELETE SET NULL,
    domain_name TEXT NOT NULL DEFAULT '',
    engine      TEXT NOT NULL DEFAULT 'restic',
    target      TEXT NOT NULL DEFAULT 'local' CHECK (target IN ('local', 's3', 'r2', 'sftp')),
    scope       TEXT NOT NULL DEFAULT 'full' CHECK (scope IN ('full', 'files', 'database', 'snapshot')),
    archive_path TEXT NOT NULL DEFAULT '',
    size_mb     REAL NOT NULL DEFAULT 0,
    snapshot_id TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'completed',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS cron_jobs (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id        TEXT REFERENCES domains(id) ON DELETE SET NULL,
    name             TEXT NOT NULL,
    schedule         TEXT NOT NULL,
    command          TEXT NOT NULL,
    enabled          INTEGER NOT NULL DEFAULT 1,
    last_run_at      TEXT,
    last_exit_code   INTEGER NOT NULL DEFAULT 0,
    last_duration_ms INTEGER NOT NULL DEFAULT 0,
    last_output      TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
