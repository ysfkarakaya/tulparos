-- 008_cloudflare.sql: Unified Cloudflare API integration (Zones, DNS Sync, 1-Click Tunnels)

CREATE TABLE IF NOT EXISTS cloudflare_config (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    api_token_enc   TEXT NOT NULL DEFAULT '',
    account_id      TEXT NOT NULL DEFAULT '',
    account_name    TEXT NOT NULL DEFAULT '',
    auto_dns_sync   INTEGER NOT NULL DEFAULT 1,
    default_proxied INTEGER NOT NULL DEFAULT 1,
    verified_at     TEXT NOT NULL DEFAULT '',
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
