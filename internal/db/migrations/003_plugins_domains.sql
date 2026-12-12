-- 003_plugins_domains.sql: Domains, Web/Runtime Config, Plugins & SSH/Deploy Keys

CREATE TABLE IF NOT EXISTS domains (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    node_id             TEXT NOT NULL DEFAULT 'local',
    name                TEXT NOT NULL UNIQUE,
    type                TEXT NOT NULL DEFAULT 'primary' CHECK (type IN ('primary', 'addon', 'subdomain', 'alias', 'redirect')),
    document_root       TEXT NOT NULL,
    runtime_type        TEXT NOT NULL DEFAULT 'php' CHECK (runtime_type IN ('static', 'php', 'node', 'python', 'proxy')),
    runtime_version     TEXT NOT NULL DEFAULT '8.3',
    proxy_target        TEXT NOT NULL DEFAULT '',
    php_extensions_json TEXT NOT NULL DEFAULT '["opcache","mbstring","zip","gd","pdo_mysql"]',
    ssl_enabled         INTEGER NOT NULL DEFAULT 1,
    force_https         INTEGER NOT NULL DEFAULT 1,
    maintenance_mode    INTEGER NOT NULL DEFAULT 0,
    ip_address          TEXT NOT NULL DEFAULT '0.0.0.0',
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_domains_user ON domains(user_id);

CREATE TABLE IF NOT EXISTS plugins (
    id                       TEXT PRIMARY KEY,
    name                     TEXT NOT NULL,
    version                  TEXT NOT NULL,
    author                   TEXT NOT NULL DEFAULT 'Community',
    runtime                  TEXT NOT NULL DEFAULT 'sandbox-js' CHECK (runtime IN ('sandbox-js', 'process-rpc')),
    status                   TEXT NOT NULL DEFAULT 'installed' CHECK (status IN ('installed', 'active', 'disabled', 'error')),
    manifest_json            TEXT NOT NULL,
    granted_permissions_json TEXT NOT NULL DEFAULT '[]',
    config_json              TEXT NOT NULL DEFAULT '{}',
    last_error               TEXT NOT NULL DEFAULT '',
    installed_at             TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at               TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS ssh_keys (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id   TEXT REFERENCES domains(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    key_type    TEXT NOT NULL DEFAULT 'user' CHECK (key_type IN ('user', 'deploy')),
    public_key  TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_ssh_keys_user ON ssh_keys(user_id);
