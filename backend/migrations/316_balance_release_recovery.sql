-- Only terminal, non-billable gateway decisions are recoverable. Historical
-- reservations without this positive evidence are never backfilled or expired.
CREATE TABLE billing_balance_release_proofs (
    user_id BIGINT NOT NULL,
    reservation_id UUID NOT NULL,
    amount_usd NUMERIC(28,8) NOT NULL CHECK (amount_usd>0),
    gateway_request_id TEXT NOT NULL,
    held_at TIMESTAMPTZ NOT NULL,
    proof_kind TEXT NOT NULL CHECK (proof_kind IN ('never_sent','all_rejected')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    next_check_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    outcome TEXT CHECK (outcome IN ('released','absent')),
    CHECK ((completed_at IS NULL) = (outcome IS NULL)),
    PRIMARY KEY (user_id,reservation_id)
);
CREATE INDEX billing_balance_release_due ON billing_balance_release_proofs (next_check_at,user_id) WHERE completed_at IS NULL;
