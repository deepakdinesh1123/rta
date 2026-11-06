CREATE TABLE IF NOT EXISTS services (
    name TEXT PRIMARY KEY,
    has_traces INTEGER NOT NULL DEFAULT 0,
    has_metrics INTEGER NOT NULL DEFAULT 0,
    has_logs INTEGER NOT NULL DEFAULT 0,
    first_seen_at INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_services_name ON services(name);

