-- 010_cf_live_connector.sql: Per-module live cloudflared toggle (overrides global sandbox simulation on demand)

ALTER TABLE cloudflare_config ADD COLUMN live_connector INTEGER NOT NULL DEFAULT 0;
