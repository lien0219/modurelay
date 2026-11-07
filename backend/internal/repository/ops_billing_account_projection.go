package repository

import (
	"context"
	"database/sql"
	"time"
)

const (
	billingAccountDiscoveryBatch = 500
	billingAccountScanBatch      = 1000
	billingAccountCadence        = 15 * time.Second
	billingAccountStaleAfter     = time.Hour
)

// Reads source rows without acquiring account locks. All writes target observer
// tables, so a slow/locked observer cannot delay a monetary UPDATE or its commit.
// Discovery and verification are deliberately bounded: settlement catch-up can
// run frequently while account coverage advances on its own cadence.
func reconcileAccountProjections(ctx context.Context, tx *sql.Tx, now time.Time) error {
	metadata, err := billingAccountProjectionMetadataAvailable(ctx, tx)
	if err != nil {
		return err
	}
	if metadata {
		due, state, err := loadBillingAccountProjectionState(ctx, tx, now)
		if err != nil {
			return err
		}
		if !due {
			return nil
		}
		state, err = discoverBillingAccountSources(ctx, tx, state)
		if err != nil {
			return err
		}
		if err = scanBillingAccountHeads(ctx, tx, now); err != nil {
			return err
		}
		return saveBillingAccountProjectionState(ctx, tx, now, state)
	}

	// Migrations before the persistent account cursors remain readable during a
	// rolling upgrade. Their fallback uses missing-head discovery and still keeps
	// each pass bounded; once the cursor columns exist, the persistent path above
	// takes over without changing monetary behavior.
	if err = discoverBillingAccountSourcesFallback(ctx, tx); err != nil {
		return err
	}
	return scanBillingAccountHeads(ctx, tx, now)
}

type billingAccountProjectionState struct {
	checkedAt              sql.NullTime
	userCursor             int64
	subscriptionCursor     int64
	userDiscovered         bool
	subscriptionDiscovered bool
}

func billingAccountProjectionMetadataAvailable(ctx context.Context, tx *sql.Tx) (bool, error) {
	var available bool
	err := tx.QueryRowContext(ctx, `
SELECT EXISTS (
 SELECT 1 FROM information_schema.columns
 WHERE table_schema=current_schema() AND table_name='ops_billing_operational_snapshot'
 GROUP BY table_schema,table_name
 HAVING COUNT(*) FILTER (WHERE column_name IN (
  'account_checked_at','account_user_cursor','account_subscription_cursor',
  'account_user_discovered','account_subscription_discovered'))=5
)`).Scan(&available)
	return available, err
}

func loadBillingAccountProjectionState(ctx context.Context, tx *sql.Tx, now time.Time) (bool, billingAccountProjectionState, error) {
	state := billingAccountProjectionState{}
	err := tx.QueryRowContext(ctx, `
SELECT account_checked_at,account_user_cursor,account_subscription_cursor,
       account_user_discovered,account_subscription_discovered
FROM ops_billing_operational_snapshot WHERE id=1`).Scan(
		&state.checkedAt, &state.userCursor, &state.subscriptionCursor,
		&state.userDiscovered, &state.subscriptionDiscovered,
	)
	if err == sql.ErrNoRows {
		return true, state, nil
	}
	if err != nil {
		return false, state, err
	}
	if state.checkedAt.Valid && now.Sub(state.checkedAt.Time) < billingAccountCadence && state.userDiscovered && state.subscriptionDiscovered {
		var changed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM ops_account_ledger_heads h
 LEFT JOIN users u ON h.account_type='user' AND h.account_id=u.id
 LEFT JOIN user_subscriptions s ON h.account_type='subscription' AND h.account_id=s.id
 WHERE h.checked_at IS NULL OR h.coverage_incomplete
    OR (h.account_type='user' AND u.id IS NULL)
    OR (h.account_type='subscription' AND s.id IS NULL)
    OR COALESCE(u.ops_ledger_revision,s.ops_ledger_revision,h.source_revision)>h.source_revision
    OR EXISTS (SELECT 1 FROM users WHERE id>$1)
    OR EXISTS (SELECT 1 FROM user_subscriptions WHERE id>$2)

)`, state.userCursor, state.subscriptionCursor).Scan(&changed); err != nil {
			return false, state, err
		}
		if !changed {
			return false, state, nil
		}
	}
	return true, state, nil
}

func discoverBillingAccountSources(ctx context.Context, tx *sql.Tx, state billingAccountProjectionState) (billingAccountProjectionState, error) {
	last, err := discoverBillingAccountKind(ctx, tx, "users", "user", state.userCursor, billingAccountDiscoveryBatch, []string{"balance", "frozen_balance"})
	if err != nil {
		return state, err
	}
	state.userCursor = last.cursor
	state.userDiscovered = last.done
	last, err = discoverBillingAccountKind(ctx, tx, "user_subscriptions", "subscription", state.subscriptionCursor, billingAccountDiscoveryBatch, []string{"daily_usage_usd", "weekly_usage_usd", "monthly_usage_usd"})
	if err != nil {
		return state, err
	}
	state.subscriptionCursor = last.cursor
	state.subscriptionDiscovered = last.done
	return state, nil
}

type billingAccountDiscoveryResult struct {
	cursor int64
	done   bool
}

func discoverBillingAccountKind(ctx context.Context, tx *sql.Tx, table, accountType string, cursor int64, limit int, fields []string) (billingAccountDiscoveryResult, error) {
	fieldValues := ""
	for i, field := range fields {
		if i > 0 {
			fieldValues += ","
		}
		fieldValues += "('" + field + "')"
	}
	query := `WITH batch AS MATERIALIZED (
 SELECT id FROM ` + table + ` WHERE id>$1 ORDER BY id LIMIT $2
), fields(field) AS (VALUES ` + fieldValues + `)
INSERT INTO ops_account_ledger_heads(account_type,account_id,field,opening_amount,expected_amount)
SELECT $3,b.id,f.field,0,0 FROM batch b CROSS JOIN fields f
ON CONFLICT DO NOTHING`
	if _, err := tx.ExecContext(ctx, query, cursor, limit, accountType); err != nil {
		return billingAccountDiscoveryResult{}, err
	}
	var next int64
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),$1),COUNT(*) FROM (SELECT id FROM `+table+` WHERE id>$1 ORDER BY id LIMIT $2) AS batch`, cursor, limit).Scan(&next, &count); err != nil {
		return billingAccountDiscoveryResult{}, err
	}
	if count == 0 {
		return billingAccountDiscoveryResult{cursor: cursor, done: true}, nil
	}
	var more bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id>$1)`, next).Scan(&more); err != nil {
		return billingAccountDiscoveryResult{}, err
	}
	return billingAccountDiscoveryResult{cursor: next, done: !more}, nil
}

func discoverBillingAccountSourcesFallback(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `WITH batch AS MATERIALIZED (
 SELECT u.id FROM users u
 WHERE NOT EXISTS (SELECT 1 FROM ops_account_ledger_heads h WHERE h.account_type='user' AND h.account_id=u.id AND h.field='balance')
 ORDER BY u.id LIMIT $1
), fields(field) AS (VALUES ('balance'),('frozen_balance'))
INSERT INTO ops_account_ledger_heads(account_type,account_id,field,opening_amount,expected_amount)
SELECT 'user',b.id,f.field,0,0 FROM batch b CROSS JOIN fields f ON CONFLICT DO NOTHING`, billingAccountDiscoveryBatch); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `WITH batch AS MATERIALIZED (
 SELECT s.id FROM user_subscriptions s
 WHERE NOT EXISTS (SELECT 1 FROM ops_account_ledger_heads h WHERE h.account_type='subscription' AND h.account_id=s.id AND h.field='daily_usage_usd')
 ORDER BY s.id LIMIT $1
), fields(field) AS (VALUES ('daily_usage_usd'),('weekly_usage_usd'),('monthly_usage_usd'))
INSERT INTO ops_account_ledger_heads(account_type,account_id,field,opening_amount,expected_amount)
SELECT 'subscription',b.id,f.field,0,0 FROM batch b CROSS JOIN fields f ON CONFLICT DO NOTHING`, billingAccountDiscoveryBatch)
	return err
}

func scanBillingAccountHeads(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, `WITH candidates AS MATERIALIZED (
 SELECT h.account_type,h.account_id,h.field,h.expected_amount AS previous_amount,h.source_revision AS previous_revision,
 CASE WHEN h.account_type='user' THEN CASE h.field WHEN 'balance' THEN u.ops_balance_expected ELSE u.ops_frozen_expected END
 ELSE CASE h.field WHEN 'daily_usage_usd' THEN s.ops_daily_expected WHEN 'weekly_usage_usd' THEN s.ops_weekly_expected ELSE s.ops_monthly_expected END END AS projected,
 CASE WHEN h.account_type='user' THEN (to_jsonb(u)->>h.field)::numeric ELSE (to_jsonb(s)->>h.field)::numeric END AS actual,
 CASE WHEN h.account_type='user' THEN u.ops_ledger_revision ELSE s.ops_ledger_revision END AS revision,
 CASE WHEN h.account_type='user' THEN u.id IS NULL OR u.ops_ledger_coverage_gap ELSE s.id IS NULL OR s.ops_ledger_coverage_gap END AS incomplete
 FROM ops_account_ledger_heads h
 LEFT JOIN users u ON h.account_type='user' AND h.account_id=u.id
 LEFT JOIN user_subscriptions s ON h.account_type='subscription' AND h.account_id=s.id
 WHERE h.checked_at IS NULL
    OR h.coverage_incomplete
    OR (h.account_type='user' AND u.id IS NULL)
    OR (h.account_type='subscription' AND s.id IS NULL)
    OR h.checked_at<$1::timestamptz-$2::interval
    OR COALESCE(u.ops_ledger_revision,s.ops_ledger_revision,h.source_revision)>h.source_revision
 ORDER BY (CASE WHEN h.checked_at IS NULL THEN 0 WHEN COALESCE(u.ops_ledger_revision,s.ops_ledger_revision,h.source_revision)>h.source_revision THEN 1 ELSE 2 END),
          h.checked_at NULLS FIRST,h.account_type,h.account_id,h.field LIMIT $3
), evidence AS (
 INSERT INTO ops_account_ledger_entries(account_type,account_id,field,before_amount,after_amount,delta,observation_kind,previous_revision,source_revision)
 SELECT account_type,account_id,field,previous_amount,projected,projected-previous_amount,'aggregate',previous_revision,revision
 FROM candidates WHERE projected IS NOT NULL AND revision>previous_revision
 ON CONFLICT(account_type,account_id,field,source_revision) WHERE source_revision IS NOT NULL DO NOTHING
) UPDATE ops_account_ledger_heads h SET expected_amount=COALESCE(c.projected,h.expected_amount),actual_amount=c.actual,
 mismatch=c.projected IS DISTINCT FROM c.actual OR c.incomplete OR c.projected IS NULL,
 coverage_incomplete=c.incomplete OR c.projected IS NULL,
 source_revision=GREATEST(h.source_revision,COALESCE(c.revision,h.source_revision)),checked_at=$1
 FROM candidates c WHERE h.account_type=c.account_type AND h.account_id=c.account_id AND h.field=c.field
 AND h.source_revision=c.previous_revision AND h.expected_amount=c.previous_amount`, now, billingAccountStaleAfter.String(), billingAccountScanBatch)
	return err
}

func saveBillingAccountProjectionState(ctx context.Context, tx *sql.Tx, now time.Time, state billingAccountProjectionState) error {
	incomplete := !state.userDiscovered || !state.subscriptionDiscovered
	_, err := tx.ExecContext(ctx, `INSERT INTO ops_billing_operational_snapshot
 (id,checked_at,failed_settlements,compensation_backlog,ledger_mismatches,coverage_incomplete,
  account_checked_at,account_user_cursor,account_subscription_cursor,account_user_discovered,account_subscription_discovered)
 VALUES (1,$1,0,0,0,$2,$1,$3,$4,$5,$6)
 ON CONFLICT(id) DO UPDATE SET account_checked_at=EXCLUDED.account_checked_at,
  account_user_cursor=EXCLUDED.account_user_cursor,account_subscription_cursor=EXCLUDED.account_subscription_cursor,
  account_user_discovered=EXCLUDED.account_user_discovered,account_subscription_discovered=EXCLUDED.account_subscription_discovered`,
		now, incomplete, state.userCursor, state.subscriptionCursor, state.userDiscovered, state.subscriptionDiscovered)
	return err
}
