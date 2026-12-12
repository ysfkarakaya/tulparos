-- 007_queue_ddns.sql: Mail Queue & Dynamic DNS (DDNS) Watcher state

CREATE TABLE IF NOT EXISTS mail_queue (
    id          TEXT PRIMARY KEY,
    domain_id   TEXT REFERENCES domains(id) ON DELETE CASCADE,
    sender      TEXT NOT NULL,
    recipient   TEXT NOT NULL,
    subject     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'deferred', 'sent', 'failed')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS ddns_config (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    enabled       INTEGER NOT NULL DEFAULT 0,
    provider      TEXT NOT NULL DEFAULT 'local',
    last_ip       TEXT NOT NULL DEFAULT '',
    interval_sec  INTEGER NOT NULL DEFAULT 300,
    last_checked  TEXT NOT NULL DEFAULT '',
    updated_count INTEGER NOT NULL DEFAULT 0
);
