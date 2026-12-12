-- 012_jobs.sql: Persistent background job manager surviving panel restarts
-- Standard statuses: pending | running | verifying | completed | failed | rolling_back | rolled_back | simulated
CREATE TABLE IF NOT EXISTS background_jobs (
    id          TEXT PRIMARY KEY,
    kind        TEXT NOT NULL, -- backup | migration | runtime_install | wordpress_install | git_deploy | system_update
    target      TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'pending',
    message     TEXT NOT NULL DEFAULT '',
    meta_json   TEXT NOT NULL DEFAULT '{}',
    started_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    finished_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_background_jobs_started ON background_jobs(started_at DESC);
