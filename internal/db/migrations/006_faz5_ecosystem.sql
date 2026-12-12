-- Faz 5: Ecosystem Modules (Tunnels, WordPress Toolkit, Git Auto-Deploy, Migrations, Security Advisor, Alerts, Multi-Server Nodes)

CREATE TABLE IF NOT EXISTS tunnels (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id       TEXT DEFAULT '',
    provider        TEXT NOT NULL CHECK (provider IN ('cloudflare', 'tailscale')),
    name            TEXT NOT NULL,
    public_hostname TEXT NOT NULL,
    local_target    TEXT NOT NULL DEFAULT 'http://127.0.0.1:80',
    token_enc       TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'stopped')),
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS wordpress_sites (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id     TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    site_title    TEXT NOT NULL,
    site_url      TEXT NOT NULL,
    install_path  TEXT NOT NULL,
    admin_user    TEXT NOT NULL,
    admin_email   TEXT NOT NULL,
    wp_version    TEXT NOT NULL DEFAULT '6.7.2',
    db_name       TEXT NOT NULL,
    is_staging    INTEGER NOT NULL DEFAULT 0,
    parent_wp_id  TEXT DEFAULT '',
    debug_mode    INTEGER NOT NULL DEFAULT 0,
    auto_update   INTEGER NOT NULL DEFAULT 1,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS git_deploys (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id           TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    repo_url            TEXT NOT NULL,
    branch              TEXT NOT NULL DEFAULT 'main',
    build_cmd           TEXT NOT NULL DEFAULT '',
    webhook_token       TEXT NOT NULL UNIQUE,
    webhook_secret_enc  TEXT NOT NULL DEFAULT '',
    last_commit         TEXT NOT NULL DEFAULT '',
    last_status         TEXT NOT NULL DEFAULT 'idle',
    last_log            TEXT NOT NULL DEFAULT '',
    last_deployed_at    TEXT,
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS migration_jobs (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source_panel  TEXT NOT NULL CHECK (source_panel IN ('cpanel', 'plesk')),
    archive_name  TEXT NOT NULL,
    target_domain TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'completed',
    files_count   INTEGER NOT NULL DEFAULT 0,
    dbs_count     INTEGER NOT NULL DEFAULT 0,
    dns_count     INTEGER NOT NULL DEFAULT 0,
    log_text      TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS security_fixes (
    check_id  TEXT PRIMARY KEY,
    fixed_by  TEXT NOT NULL,
    detail    TEXT NOT NULL DEFAULT '',
    fixed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS alert_channels (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider   TEXT NOT NULL CHECK (provider IN ('telegram', 'discord', 'webhook', 'email')),
    name       TEXT NOT NULL,
    target     TEXT NOT NULL,
    secret_enc TEXT NOT NULL DEFAULT '',
    events     TEXT NOT NULL DEFAULT 'uptime,security,backup',
    enabled    INTEGER NOT NULL DEFAULT 1,
    last_sent  TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS remote_nodes (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    host          TEXT NOT NULL,
    port          INTEGER NOT NULL DEFAULT 8443,
    os_type       TEXT NOT NULL CHECK (os_type IN ('windows', 'linux')),
    arch          TEXT NOT NULL DEFAULT 'amd64',
    token_enc     TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'online' CHECK (status IN ('online', 'offline', 'degraded')),
    cpu_pct       REAL NOT NULL DEFAULT 0,
    mem_pct       REAL NOT NULL DEFAULT 0,
    disk_pct      REAL NOT NULL DEFAULT 0,
    domains_count INTEGER NOT NULL DEFAULT 0,
    is_local      INTEGER NOT NULL DEFAULT 0,
    last_seen_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS resource_limits (
    user_id       TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    engine        TEXT NOT NULL DEFAULT 'sandbox',
    cpu_quota_pct INTEGER NOT NULL DEFAULT 100,
    ram_limit_mb  INTEGER NOT NULL DEFAULT 1024,
    io_weight     INTEGER NOT NULL DEFAULT 100,
    max_procs     INTEGER NOT NULL DEFAULT 64,
    enforced      INTEGER NOT NULL DEFAULT 1,
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
