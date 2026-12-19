-- Legacy global DDNS remains inactive until an administrator opts in per zone.
CREATE TABLE domain_ddns (
    domain_id TEXT PRIMARY KEY REFERENCES domains(id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL DEFAULT 0,
    interval_sec INTEGER NOT NULL DEFAULT 300 CHECK(interval_sec BETWEEN 60 AND 86400),
    last_checked TEXT NOT NULL DEFAULT '',
    last_ip TEXT NOT NULL DEFAULT '',
    updated_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT ''
);
ALTER TABLE mail_queue ADD COLUMN payload_enc TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_queue ADD COLUMN submitting INTEGER NOT NULL DEFAULT 0;
