-- A manual backup or restore safety copy never belongs to a retention policy.
CREATE TABLE IF NOT EXISTS scheduled_backups (
    backup_id TEXT PRIMARY KEY REFERENCES backups(id) ON DELETE CASCADE,
    policy_id TEXT NOT NULL REFERENCES backup_policies(id) ON DELETE CASCADE,
    slot INTEGER NOT NULL,
    UNIQUE(policy_id, slot)
);

-- Previously a single manual check set enabled=1. Require opt-in for recurring traffic.
UPDATE domain_monitors SET enabled=0;
ALTER TABLE backup_policies ADD COLUMN resumed_at TEXT;
