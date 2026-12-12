-- 002_auth_rbac.sql: Multi-tenant Auth, RBAC (Admin -> Reseller -> Customer), Packages, Quotas, API Keys, Webhooks & Templates

CREATE TABLE IF NOT EXISTS users (
    id              TEXT PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE,
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    role            TEXT NOT NULL CHECK (role IN ('admin', 'reseller', 'customer')),
    parent_id       TEXT REFERENCES users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    totp_secret_enc TEXT,
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    locale          TEXT NOT NULL DEFAULT 'tr',
    branding_json   TEXT NOT NULL DEFAULT '{}',
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_users_parent ON users(parent_id);
CREATE INDEX IF NOT EXISTS idx_users_role ON users(role);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash      TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    impersonator_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    ip_address      TEXT,
    user_agent      TEXT,
    expires_at      TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS packages (
    id                    TEXT PRIMARY KEY,
    owner_id              TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                  TEXT NOT NULL,
    disk_mb               INTEGER NOT NULL DEFAULT 10240,
    bandwidth_mb          INTEGER NOT NULL DEFAULT 102400,
    max_inodes            INTEGER NOT NULL DEFAULT 150000,
    quota_policy          TEXT NOT NULL DEFAULT 'soft' CHECK (quota_policy IN ('soft', 'hard')),
    max_domains           INTEGER NOT NULL DEFAULT 5,
    max_subdomains        INTEGER NOT NULL DEFAULT 20,
    max_databases         INTEGER NOT NULL DEFAULT 5,
    max_mailboxes         INTEGER NOT NULL DEFAULT 10,
    hourly_mail_limit     INTEGER NOT NULL DEFAULT 100,
    max_ftp_accounts      INTEGER NOT NULL DEFAULT 5,
    max_cron_jobs         INTEGER NOT NULL DEFAULT 5,
    cpu_limit_pct         INTEGER NOT NULL DEFAULT 100,
    ram_limit_mb          INTEGER NOT NULL DEFAULT 1024,
    allowed_runtimes_json TEXT NOT NULL DEFAULT '["static","php","node"]',
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS subscriptions (
    user_id           TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    package_id        TEXT NOT NULL REFERENCES packages(id) ON DELETE RESTRICT,
    used_disk_mb      INTEGER NOT NULL DEFAULT 0,
    used_bandwidth_mb INTEGER NOT NULL DEFAULT 0,
    used_inodes       INTEGER NOT NULL DEFAULT 0,
    used_domains      INTEGER NOT NULL DEFAULT 0,
    used_databases    INTEGER NOT NULL DEFAULT 0,
    used_mailboxes    INTEGER NOT NULL DEFAULT 0,
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS api_keys (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    key_prefix   TEXT NOT NULL,
    key_hash     TEXT NOT NULL UNIQUE,
    scopes_json  TEXT NOT NULL DEFAULT '["read","write"]',
    last_used_at TEXT,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS webhooks (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    url         TEXT NOT NULL,
    secret_enc  TEXT NOT NULL,
    events_json TEXT NOT NULL DEFAULT '["*"]',
    enabled     INTEGER NOT NULL DEFAULT 1,
    last_status INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS notification_templates (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_key  TEXT NOT NULL,
    locale     TEXT NOT NULL DEFAULT 'tr',
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(owner_id, event_key, locale)
);
