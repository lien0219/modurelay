CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_billing_reconcile_cursor
 ON usage_billing_dedup(created_at,id) WHERE expected_usage_cost IS NOT NULL OR observation_instance_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_billing_archive_reconcile_cursor
 ON usage_billing_dedup_archive(created_at,settlement_id)
 WHERE (expected_usage_cost IS NOT NULL OR observation_instance_id IS NOT NULL) AND settlement_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_billing_archive_settlement
 ON usage_billing_dedup_archive(settlement_id) WHERE settlement_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_billing_archive_unproven
 ON usage_billing_dedup_archive(created_at) WHERE settlement_id IS NULL AND expected_usage_cost IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_billing_recheck_due
 ON ops_billing_compensation_outbox(next_check_at,id) WHERE state<>'resolved';
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_billing_gaps_unreviewed
 ON ops_billing_recording_gaps(last_missed_at DESC) WHERE missed_count>acknowledged_count;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_billing_observers_live
 ON ops_billing_recording_gaps(observer_heartbeat_at)
 WHERE observer_heartbeat_at IS NOT NULL AND observer_stopped_at IS NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_account_ledger_coverage_incomplete
 ON ops_account_ledger_heads(account_type,account_id,field) WHERE coverage_incomplete;
