-- 011_site_router.sql: Built-in toggleable TulparOS Live Site Router (zero-trace multi-domain HTTP server)

CREATE TABLE IF NOT EXISTS site_router_config (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    enabled     INTEGER NOT NULL DEFAULT 0,
    listen_host TEXT NOT NULL DEFAULT '127.0.0.1',
    listen_port INTEGER NOT NULL DEFAULT 8088,
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

INSERT OR IGNORE INTO site_router_config (id, enabled, listen_host, listen_port)
VALUES (1, 0, '127.0.0.1', 8088);
