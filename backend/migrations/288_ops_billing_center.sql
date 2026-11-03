-- Read-side billing incident review and indexed lookups.
-- No triggers, no writes to balances, subscriptions, dedup or usage logs.
CREATE INDEX IF NOT EXISTS idx_ops_billing_findings_request
  ON ops_billing_reconciliation_findings (request_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_ops_billing_findings_kind_open
  ON ops_billing_reconciliation_findings (kind, last_seen_at DESC, id DESC)
  WHERE resolved_at IS NULL;

-- Append-only financial assessments. An attestation is NOT an automatic debit,
-- refund, upstream invoice verification, or adjustment to a customer's balance.
CREATE TABLE IF NOT EXISTS ops_billing_financial_reviews (
  id BIGSERIAL PRIMARY KEY,
  finding_id BIGINT NOT NULL REFERENCES ops_billing_reconciliation_findings(id) ON DELETE RESTRICT,
  state TEXT NOT NULL CHECK (state IN ('needs_review','precision_variance','no_financial_loss','confirmed_loss')),
  note TEXT NOT NULL,
  evidence_ref TEXT NOT NULL DEFAULT '',
  confirmed_loss_usd NUMERIC(20,8) NOT NULL DEFAULT 0,
  recovered_usd NUMERIC(20,8) NOT NULL DEFAULT 0,
  reviewer_id BIGINT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ops_billing_review_amount_valid CHECK (
    confirmed_loss_usd >= 0 AND recovered_usd >= 0 AND recovered_usd <= confirmed_loss_usd
    AND ((state = 'confirmed_loss' AND confirmed_loss_usd > 0 AND length(evidence_ref) >= 3)
      OR (state <> 'confirmed_loss' AND confirmed_loss_usd = 0 AND recovered_usd = 0))
  )
);
CREATE INDEX IF NOT EXISTS idx_ops_billing_financial_reviews_latest
  ON ops_billing_financial_reviews (finding_id, id DESC);
