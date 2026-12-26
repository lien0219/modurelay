-- Include quarantined jobs: both review and recovery must veto them by request.
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_job_request_idx
 ON billing_usage_settlement_jobs (user_id,request_id);
-- A pending proof may be the only place a legacy client's identity survives.
CREATE INDEX CONCURRENTLY IF NOT EXISTS billing_hold_proof_client_idx
 ON billing_balance_release_proofs (user_id,(correlation->>'client_request_id'))
 WHERE completed_at IS NULL AND correlation->>'client_request_id' IS NOT NULL;
