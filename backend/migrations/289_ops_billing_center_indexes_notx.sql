-- Avoid blocking high-volume reconciliation writes during index creation.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_billing_findings_request
  ON ops_billing_reconciliation_findings (request_id, id DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_billing_findings_kind_open
  ON ops_billing_reconciliation_findings (kind, last_seen_at DESC, id DESC)
  WHERE resolved_at IS NULL;
