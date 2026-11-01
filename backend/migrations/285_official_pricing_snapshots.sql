-- Read-only official price monitoring snapshots.
-- Source documents without machine-verifiable per-SKU rates are stored as review_required,
-- never copied into billing configuration.
CREATE TABLE IF NOT EXISTS official_pricing_snapshots (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(40) NOT NULL,
    source_url TEXT NOT NULL,
    source_sha256 CHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL CHECK (status IN ('structured', 'review_required')),
    records JSONB NOT NULL DEFAULT '[]'::jsonb,
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_official_pricing_snapshots_provider_checked
    ON official_pricing_snapshots (provider, id DESC);
