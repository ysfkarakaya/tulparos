-- 015_access_shield.sql: Optional Panel Login Access Shield (Stealth Path, IP/CIDR Whitelist, Country Filter, Ephemeral Tunnel & Telegram Remote Guard)
CREATE TABLE IF NOT EXISTS panel_access_shield (
    id                      INTEGER PRIMARY KEY CHECK (id = 1),
    stealth_enabled         INTEGER NOT NULL DEFAULT 0,
    stealth_path            TEXT NOT NULL DEFAULT '',
    stealth_drop_mode       TEXT NOT NULL DEFAULT '404', -- 404 | drop
    ip_whitelist_enabled    INTEGER NOT NULL DEFAULT 0,
    ip_whitelist_csv        TEXT NOT NULL DEFAULT '',
    country_whitelist_csv   TEXT NOT NULL DEFAULT '',
    tunnel_only_mode        INTEGER NOT NULL DEFAULT 0,
    telegram_enabled        INTEGER NOT NULL DEFAULT 0,
    telegram_bot_token_enc  TEXT NOT NULL DEFAULT '',
    telegram_chat_id        TEXT NOT NULL DEFAULT '',
    telegram_notify_login   INTEGER NOT NULL DEFAULT 1,
    ephemeral_ttl_min       INTEGER NOT NULL DEFAULT 30,
    updated_at              TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

INSERT OR IGNORE INTO panel_access_shield (id) VALUES (1);
