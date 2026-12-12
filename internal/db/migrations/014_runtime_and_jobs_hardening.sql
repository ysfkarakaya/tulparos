-- 014_runtime_and_jobs_hardening.sql:
-- 1) Expand runtimes.status CHECK constraint to support 'simulated' and 'failed' + track binary source (managed vs system).
-- 2) Add progress_pct & cancellable tracking to background_jobs.

CREATE TABLE runtimes_new (
    id                  TEXT PRIMARY KEY,
    engine              TEXT NOT NULL CHECK (engine IN ('php', 'node', 'python')),
    channel             TEXT NOT NULL,
    installed_version   TEXT NOT NULL DEFAULT '',
    latest_version      TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'available' CHECK (status IN ('installed', 'available', 'update_available', 'simulated', 'failed')),
    source              TEXT NOT NULL DEFAULT 'managed' CHECK (source IN ('managed', 'system', 'none')),
    is_default          INTEGER NOT NULL DEFAULT 0,
    auto_update         INTEGER NOT NULL DEFAULT 0,
    eol_date            TEXT NOT NULL DEFAULT '',
    install_path        TEXT NOT NULL DEFAULT '',
    memory_limit        TEXT NOT NULL DEFAULT '256M',
    upload_max_filesize TEXT NOT NULL DEFAULT '64M',
    max_execution_time  INTEGER NOT NULL DEFAULT 60,
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

INSERT INTO runtimes_new (
    id, engine, channel, installed_version, latest_version, status, source,
    is_default, auto_update, eol_date, install_path,
    memory_limit, upload_max_filesize, max_execution_time, updated_at
)
SELECT
    id, engine, channel, installed_version, latest_version, status, 'managed',
    is_default, auto_update, eol_date, install_path,
    memory_limit, upload_max_filesize, max_execution_time, updated_at
FROM runtimes;

DROP TABLE runtimes;
ALTER TABLE runtimes_new RENAME TO runtimes;
CREATE INDEX IF NOT EXISTS idx_runtimes_engine ON runtimes(engine);

ALTER TABLE background_jobs ADD COLUMN progress_pct INTEGER NOT NULL DEFAULT 0;
ALTER TABLE background_jobs ADD COLUMN cancellable INTEGER NOT NULL DEFAULT 0;
