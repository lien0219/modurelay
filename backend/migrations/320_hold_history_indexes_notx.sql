CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_completed_history_idx
    ON billing_balance_release_proofs(completed_at,user_id,reservation_id) WHERE completed_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_review_history_idx
    ON billing_balance_review_audit(created_at,user_id,reservation_id);
