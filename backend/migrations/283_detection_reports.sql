-- Durable, redacted provider verification history. The full report stays in
-- JSONB so new evidence fields remain forward compatible with old rows.
CREATE TABLE IF NOT EXISTS detection_reports (
    report_id TEXT PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL,
    base_url TEXT NOT NULL,
    protocol TEXT NOT NULL,
    model TEXT NOT NULL,
    mode TEXT NOT NULL,
    source_level TEXT NOT NULL,
    summary JSONB NOT NULL,
    report_json JSONB NOT NULL,
    rule_version TEXT NOT NULL,
    integrity_sha256 TEXT NOT NULL,
    estimated_cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_detection_reports_completed_at
    ON detection_reports (completed_at DESC, report_id DESC);
CREATE INDEX IF NOT EXISTS idx_detection_reports_protocol_model
    ON detection_reports (protocol, model, completed_at DESC);
CREATE INDEX IF NOT EXISTS idx_detection_reports_source_level
    ON detection_reports (source_level, completed_at DESC);
