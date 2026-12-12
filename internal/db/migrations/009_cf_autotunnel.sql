-- 009_cf_autotunnel.sql: Automatic Cloudflare Tunnel provisioning & cloudflared connector tracking

ALTER TABLE cloudflare_config ADD COLUMN auto_tunnel INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tunnels ADD COLUMN cf_tunnel_id TEXT NOT NULL DEFAULT '';
ALTER TABLE tunnels ADD COLUMN connector_status TEXT NOT NULL DEFAULT 'idle';
