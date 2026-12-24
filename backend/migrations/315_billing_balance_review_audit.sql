-- Only the offline, explicitly attested single-hold repair command writes here.
-- No expiry or backfill. A receipt is committed atomically with its release.
CREATE TABLE billing_balance_review_audit (
    user_id BIGINT NOT NULL,
    reservation_id UUID NOT NULL,
    gateway_request_id TEXT NOT NULL,
    amount_usd NUMERIC(28,8) NOT NULL CHECK (amount_usd > 0),
    reserved_before NUMERIC(28,8) NOT NULL,
    error_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    evidence_kind TEXT NOT NULL CHECK (evidence_kind IN ('confirmed_not_sent','provider_confirmed_unbilled')),
    evidence_ref TEXT NOT NULL UNIQUE,
    reviewer TEXT NOT NULL,
    db_actor TEXT NOT NULL DEFAULT session_user,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, reservation_id)
);
