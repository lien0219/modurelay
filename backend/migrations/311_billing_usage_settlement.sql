-- The durable queue contains only already-priced request usage. Do not expire
-- pending/quarantined rows and do not infer a debit from their existence.
CREATE TABLE billing_usage_settlement_jobs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    reservation_id UUID NOT NULL UNIQUE,
    request_id VARCHAR(255) NOT NULL,
    api_key_id BIGINT NOT NULL,
    fingerprint VARCHAR(64) NOT NULL,
    payload JSONB NOT NULL CHECK (octet_length(payload::text) <= 65536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    available_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    review_reason TEXT,
    reviewed_at TIMESTAMPTZ,
    CHECK ((review_reason IS NULL) = (reviewed_at IS NULL))
);

CREATE INDEX billing_usage_settlement_ready_idx
    ON billing_usage_settlement_jobs (user_id, available_at, id) WHERE review_reason IS NULL;
CREATE INDEX billing_usage_settlement_age_idx
    ON billing_usage_settlement_jobs (created_at) WHERE review_reason IS NULL;
CREATE INDEX billing_usage_settlement_user_age_idx
    ON billing_usage_settlement_jobs (user_id, created_at) WHERE review_reason IS NULL;
