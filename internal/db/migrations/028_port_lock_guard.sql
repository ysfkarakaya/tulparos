-- 028_port_lock_guard.sql: Telegram Port-Lock (Zero-Exposure) mode, Break-Glass IPs, Safe-Mode confirmation & indefinite tunnel support
ALTER TABLE panel_access_shield ADD COLUMN port_lock_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE panel_access_shield ADD COLUMN port_lock_ports_csv TEXT NOT NULL DEFAULT '8443,21,22,2022,25416';
ALTER TABLE panel_access_shield ADD COLUMN break_glass_ips_csv TEXT NOT NULL DEFAULT '';
ALTER TABLE panel_access_shield ADD COLUMN port_lock_confirmed INTEGER NOT NULL DEFAULT 0;
