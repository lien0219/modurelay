-- Additive observation metadata only. Monetary values and dedup uniqueness are
-- unchanged. NULL metadata identifies older writers; it is never fabricated.
SET LOCAL lock_timeout = '2s';
ALTER TABLE usage_billing_dedup
 ADD COLUMN IF NOT EXISTS observation_instance_id TEXT,
 ADD COLUMN IF NOT EXISTS observation_operation TEXT,
 ADD COLUMN IF NOT EXISTS observation_user_id BIGINT;
ALTER TABLE usage_billing_dedup_archive
 ADD COLUMN IF NOT EXISTS settlement_id BIGINT,
 ADD COLUMN IF NOT EXISTS observation_instance_id TEXT,
 ADD COLUMN IF NOT EXISTS observation_operation TEXT,
 ADD COLUMN IF NOT EXISTS observation_user_id BIGINT;
ALTER TABLE ops_billing_reconciliation_findings
 ADD COLUMN IF NOT EXISTS api_key_id BIGINT,
 ADD COLUMN IF NOT EXISTS request_fingerprint TEXT;
ALTER TABLE ops_billing_reconciliation_snapshot
 ADD COLUMN IF NOT EXISTS backlog BOOLEAN NOT NULL DEFAULT FALSE,
 ADD COLUMN IF NOT EXISTS lag_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS scanned_total BIGINT NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS recovered_total BIGINT NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS batch_size INTEGER NOT NULL DEFAULT 1000,
 ADD COLUMN IF NOT EXISTS archive_coverage_incomplete BOOLEAN NOT NULL DEFAULT FALSE;
-- A zero missed_count is a live observer registration, not an invented gap.
-- A stale, unclosed registration proves an uncertain process-exit interval.
ALTER TABLE ops_billing_recording_gaps
 ADD COLUMN IF NOT EXISTS observer_heartbeat_at TIMESTAMPTZ,
 ADD COLUMN IF NOT EXISTS observer_stopped_at TIMESTAMPTZ,
 ADD COLUMN IF NOT EXISTS coverage_reviewed_at TIMESTAMPTZ;
ALTER TABLE ops_billing_operational_snapshot
 ADD COLUMN IF NOT EXISTS account_checked_at TIMESTAMPTZ,
 ADD COLUMN IF NOT EXISTS account_user_cursor BIGINT NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS account_subscription_cursor BIGINT NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS account_user_discovered BOOLEAN NOT NULL DEFAULT FALSE,
 ADD COLUMN IF NOT EXISTS account_subscription_discovered BOOLEAN NOT NULL DEFAULT FALSE;
