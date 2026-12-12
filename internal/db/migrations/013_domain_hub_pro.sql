-- 013_domain_hub_pro.sql: Subdomains, per-domain php.ini settings, custom docroot, security headers & 301/302 redirects
ALTER TABLE domains ADD COLUMN parent_domain_id TEXT NOT NULL DEFAULT '';
ALTER TABLE domains ADD COLUMN php_ini_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE domains ADD COLUMN security_headers INTEGER NOT NULL DEFAULT 1;
ALTER TABLE domains ADD COLUMN directory_listing INTEGER NOT NULL DEFAULT 0;
ALTER TABLE domains ADD COLUMN custom_root_subpath TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_domains_parent ON domains(parent_domain_id);

CREATE TABLE IF NOT EXISTS domain_redirects (
    id          TEXT PRIMARY KEY,
    domain_id   TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    source_path TEXT NOT NULL, -- e.g. /old-page or /*
    target_url  TEXT NOT NULL, -- e.g. /new-page or https://example.com
    status_code INTEGER NOT NULL DEFAULT 301, -- 301 | 302 | 307 | 308
    enabled     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_domain_redirects_domain ON domain_redirects(domain_id);
