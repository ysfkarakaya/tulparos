-- 016_domain_pro_features.sql: Per-domain IP blocker, custom maintenance page, and HTTP Basic Auth directory/site protection.

ALTER TABLE domains ADD COLUMN blocked_ips_csv TEXT NOT NULL DEFAULT '';
ALTER TABLE domains ADD COLUMN maintenance_title TEXT NOT NULL DEFAULT '';
ALTER TABLE domains ADD COLUMN maintenance_message TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS domain_protections (
    id TEXT PRIMARY KEY,
    domain_id TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    path_prefix TEXT NOT NULL DEFAULT '/',
    username TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    realm TEXT NOT NULL DEFAULT 'Protected Area',
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_domain_protections_domain ON domain_protections(domain_id);
