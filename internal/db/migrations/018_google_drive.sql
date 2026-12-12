-- OAuth credentials are sealed by the panel vault, never stored in plugin config_json.
CREATE TABLE IF NOT EXISTS drive_connection (
  plugin_id TEXT PRIMARY KEY REFERENCES plugins(id) ON DELETE CASCADE,
  sealed TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS drive_copies (
  file_id TEXT PRIMARY KEY,
  account TEXT NOT NULL,
  backup_id TEXT NOT NULL,
  domain_id TEXT NOT NULL,
  domain_name TEXT NOT NULL,
  scope TEXT NOT NULL,
  filename TEXT NOT NULL,
  folder TEXT NOT NULL,
  bytes INTEGER NOT NULL,
  digest TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  UNIQUE(account,backup_id,folder)
);
