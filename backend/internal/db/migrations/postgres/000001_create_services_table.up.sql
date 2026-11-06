CREATE TABLE IF NOT EXISTS services (
    name VARCHAR(255) PRIMARY KEY,
    has_traces BOOLEAN NOT NULL DEFAULT FALSE,
    has_metrics BOOLEAN NOT NULL DEFAULT FALSE,
    has_logs BOOLEAN NOT NULL DEFAULT FALSE,
    first_seen_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_services_name ON services(name);

