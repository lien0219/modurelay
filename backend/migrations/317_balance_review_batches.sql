-- Previews are attestations, not release authority. No backfill or expiry of funds.
CREATE TABLE billing_balance_review_batches (
    id UUID PRIMARY KEY,
    prepared_by BIGINT NOT NULL CHECK (prepared_by > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 minutes',
    item_count INT NOT NULL CHECK (item_count BETWEEN 1 AND 100),
    user_count INT NOT NULL CHECK (user_count BETWEEN 1 AND 20),
    amount_usd NUMERIC(32,8) NOT NULL CHECK (amount_usd > 0),
    items JSONB NOT NULL CHECK (jsonb_typeof(items)='array' AND jsonb_array_length(items)=item_count),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    applied_by BIGINT CHECK (applied_by > 0 AND applied_by <> prepared_by),
    applied_at TIMESTAMPTZ,
    CHECK ((applied_by IS NULL) = (applied_at IS NULL)),
    CHECK (applied_at IS NULL OR applied_at < expires_at)
);
CREATE INDEX billing_balance_review_batches_recent ON billing_balance_review_batches(created_at DESC,id);
ALTER TABLE billing_balance_review_audit ADD COLUMN batch_id UUID REFERENCES billing_balance_review_batches(id);
CREATE INDEX billing_balance_review_audit_batch ON billing_balance_review_audit(batch_id) WHERE batch_id IS NOT NULL;
