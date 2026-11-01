-- Independent, append-only reviewed official price evidence.
-- A reviewed quotation is distinct from a provider authenticated rate.
-- No DML in runtime billing tables and no automatic selling-price changes.
CREATE TABLE IF NOT EXISTS official_pricing_quotes (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(40) NOT NULL,
    model VARCHAR(150) NOT NULL,
    metric VARCHAR(40) NOT NULL,
    unit VARCHAR(32) NOT NULL,
    currency VARCHAR(8) NOT NULL,
    amount_decimal VARCHAR(64) NOT NULL,
    region VARCHAR(80) NOT NULL DEFAULT '',
    service_tier VARCHAR(40) NOT NULL DEFAULT 'standard',
    context_min BIGINT NOT NULL DEFAULT 0 CHECK(context_min >= 0),
    context_max BIGINT NOT NULL DEFAULT 0 CHECK(context_max >= 0),
    effective_at TIMESTAMPTZ NOT NULL,
    source_snapshot_id BIGINT NOT NULL REFERENCES official_pricing_snapshots(id) ON DELETE RESTRICT,
    source_sha256 CHAR(64) NOT NULL,
    source_url TEXT NOT NULL,
    attestation VARCHAR(32) NOT NULL DEFAULT 'operator_reviewed'
       CHECK(attestation = 'operator_reviewed'),
    review_note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (context_max = 0 OR context_max > context_min)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_official_pricing_quote_revision
ON official_pricing_quotes (source_snapshot_id, provider, model, metric, unit, currency, region, service_tier, context_min, context_max, effective_at);
CREATE INDEX IF NOT EXISTS idx_official_pricing_quote_lookup
ON official_pricing_quotes (provider, model, metric, unit, currency, region, service_tier, effective_at DESC, id DESC);
