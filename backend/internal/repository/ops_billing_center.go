package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Detail is resolved by the settlement primary key and (request_id,api_key_id).
// Request ID alone is intentionally never a join key.
const centerFindingColumns = `
f.id, f.settlement_id, f.request_id, f.kind,
f.expected_cost::text, f.actual_cost::text,
f.first_seen_at, f.last_seen_at, f.resolved_at,
CASE WHEN f.kind='missing_usage_log' THEN 'missing_usage_log'
 WHEN f.actual_cost IS NULL THEN 'unknown'
 WHEN ABS(f.expected_cost-f.actual_cost)<=0.00000001 THEN 'micro_variance'
 ELSE 'unverified_amount_mismatch' END,
CASE WHEN f.actual_cost IS NULL THEN NULL ELSE (f.expected_cost-f.actual_cost)::text END
`

func scanBillingCenterFinding(rows *sql.Rows) (service.OpsBillingFindingRow, error) {
	var x service.OpsBillingFindingRow
	err := rows.Scan(&x.ID, &x.SettlementID, &x.RequestID, &x.Kind, &x.ExpectedCost, &x.ActualCost,
		&x.FirstSeenAt, &x.LastSeenAt, &x.ResolvedAt, &x.Classification, &x.Difference)
	return x, err
}
func (r *opsRepository) ListBillingCenterFindings(ctx context.Context, f service.OpsBillingFindingFilter) (*service.OpsBillingFindingPage, error) {
	filters := []string{"TRUE"}
	args := []any{}
	add := func(clause string, val any) {
		args = append(args, val)
		filters = append(filters, fmt.Sprintf(clause, len(args)))
	}
	if f.State == "open" {
		filters = append(filters, "f.resolved_at IS NULL")
	}
	if f.State == "resolved" {
		filters = append(filters, "f.resolved_at IS NOT NULL")
	}
	if f.Kind != "" && f.Kind != "all" {
		add("f.kind=$%d", f.Kind)
	}
	if f.RequestID != "" {
		add("f.request_id=$%d", f.RequestID)
	}
	where := strings.Join(filters, " AND ")
	result := &service.OpsBillingFindingPage{Items: []service.OpsBillingFindingRow{}, Page: f.Page, PageSize: f.PageSize}
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM ops_billing_reconciliation_findings f WHERE "+where, args...).Scan(&result.Total); err != nil {
		return nil, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	q := fmt.Sprintf("SELECT %s FROM ops_billing_reconciliation_findings f WHERE %s ORDER BY (f.resolved_at IS NULL) DESC,f.last_seen_at DESC,f.id DESC LIMIT $%d OFFSET $%d", centerFindingColumns, where, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		x, e := scanBillingCenterFinding(rows)
		if e != nil {
			return nil, e
		}
		result.Items = append(result.Items, x)
	}
	return result, rows.Err()
}
func (r *opsRepository) GetBillingCenterFinding(ctx context.Context, id int64) (*service.OpsBillingFindingDetail, error) {
	q := `SELECT ` + centerFindingColumns + `,
        d.created_at,d.api_key_id,u.id,u.user_id,u.account_id,u.model,u.requested_model,
        u.upstream_model,u.input_tokens,u.output_tokens,u.cache_creation_tokens,
        u.cache_read_tokens,u.rate_multiplier,u.billing_type,
        d.balance_cost::text,d.subscription_cost::text,u.account_stats_cost::text
        FROM ops_billing_reconciliation_findings f
        LEFT JOIN LATERAL (
          SELECT d0.created_at,d0.api_key_id,d0.balance_cost,d0.subscription_cost,1 AS evidence_rank
          FROM usage_billing_dedup d0
          WHERE d0.id=f.settlement_id AND d0.request_id=f.request_id
          UNION ALL
          SELECT a.created_at,a.api_key_id,a.balance_cost,a.subscription_cost,2 AS evidence_rank
          FROM usage_billing_dedup_archive a
          WHERE a.settlement_id=f.settlement_id AND a.request_id=f.request_id
          UNION ALL
          SELECT a.created_at,a.api_key_id,a.balance_cost,a.subscription_cost,3 AS evidence_rank
          FROM usage_billing_dedup_archive a
          WHERE a.settlement_id IS NULL AND a.request_id=f.request_id
            AND a.api_key_id=f.api_key_id AND a.request_fingerprint=f.request_fingerprint
          ORDER BY evidence_rank
          LIMIT 1
        ) d ON TRUE
        LEFT JOIN usage_logs u ON u.request_id=f.request_id AND u.api_key_id=d.api_key_id
        WHERE f.id=$1`
	rows, err := r.db.QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	x := &service.OpsBillingFindingDetail{}
	var requestCreatedAt sql.NullTime
	var apiKeyID, logID, userID, accountID sql.NullInt64
	var model, requested, upstream, rate, balance, subscription, stats sql.NullString
	var in, out, cc, cr sql.NullInt64
	var billType sql.NullInt16
	err = rows.Scan(&x.ID, &x.SettlementID, &x.RequestID, &x.Kind, &x.ExpectedCost, &x.ActualCost,
		&x.FirstSeenAt, &x.LastSeenAt, &x.ResolvedAt, &x.Classification, &x.Difference,
		&requestCreatedAt, &apiKeyID, &logID, &userID, &accountID, &model, &requested, &upstream,
		&in, &out, &cc, &cr, &rate, &billType, &balance, &subscription, &stats)
	if err != nil {
		return nil, err
	}
	ptrLong := func(n sql.NullInt64) *int64 {
		if n.Valid {
			return &n.Int64
		}
		return nil
	}
	ptrString := func(s sql.NullString) *string {
		if s.Valid {
			return &s.String
		}
		return nil
	}
	if requestCreatedAt.Valid {
		x.RequestCreatedAt = &requestCreatedAt.Time
	}
	x.APIKeyID = ptrLong(apiKeyID)
	x.UsageLogID = ptrLong(logID)
	x.UserID = ptrLong(userID)
	x.AccountID = ptrLong(accountID)
	x.Model = ptrString(model)
	x.RequestedModel = ptrString(requested)
	x.UpstreamModel = ptrString(upstream)
	x.InputTokens = ptrLong(in)
	x.OutputTokens = ptrLong(out)
	x.CacheCreationTokens = ptrLong(cc)
	x.CacheReadTokens = ptrLong(cr)
	x.RateMultiplier = ptrString(rate)
	x.BalanceCost = ptrString(balance)
	x.SubscriptionCost = ptrString(subscription)
	x.AccountStatsCost = ptrString(stats)
	if billType.Valid {
		x.BillingType = &billType.Int16
	}
	switch {
	case !apiKeyID.Valid:
		x.EvidenceStatus = "settlement_archived_or_missing"
	case !logID.Valid:
		x.EvidenceStatus = "usage_log_missing"
	default:
		x.EvidenceStatus = "usage_log_available"
	}
	return x, rows.Err()
}
func (r *opsRepository) ListBillingCenterOperations(ctx context.Context, f service.OpsBillingOperationFilter) (*service.OpsBillingOperationPage, error) {
	where := []string{"TRUE"}
	args := []any{}
	if f.State != "" && f.State != "all" {
		args = append(args, f.State)
		where = append(where, fmt.Sprintf("o.state=$%d", len(args)))
	}
	if f.RequestID != "" {
		args = append(args, f.RequestID)
		where = append(where, fmt.Sprintf("i.request_id=$%d", len(args)))
	}
	condition := strings.Join(where, " AND ")
	from := " FROM ops_billing_compensation_outbox o JOIN ops_billing_intents i ON i.id=o.intent_id WHERE " + condition
	result := &service.OpsBillingOperationPage{Items: []service.OpsBillingOperationRow{}, Page: f.Page, PageSize: f.PageSize}
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&result.Total); err != nil {
		return nil, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	q := fmt.Sprintf(`SELECT o.id,i.id,i.request_id,i.user_id,i.api_key_id,i.operation,o.state,i.error_code,o.attempts,i.created_at,o.checked_at
        %s ORDER BY (o.state='resolved'),i.updated_at DESC,o.id DESC LIMIT $%d OFFSET $%d`, from, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var x service.OpsBillingOperationRow
		err = rows.Scan(&x.ID, &x.IntentID, &x.RequestID, &x.UserID, &x.APIKeyID, &x.Operation, &x.State, &x.ErrorCode, &x.Attempts, &x.CreatedAt, &x.CheckedAt)
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, x)
	}
	return result, rows.Err()
}
func (r *opsRepository) GetBillingCenterSummary(ctx context.Context) (*service.OpsBillingCenterSummary, error) {
	result := &service.OpsBillingCenterSummary{State: "Unknown", ManuallyConfirmedLossUSD: "0.00000000", ManuallyRecordedRecoveryUSD: "0.00000000", ManuallyUnrecoveredLossUSD: "0.00000000"}
	err := r.db.QueryRowContext(ctx, `SELECT checked_at,amount_mismatches,missing_usage_logs FROM ops_billing_reconciliation_snapshot WHERE id=1`).Scan(&result.CheckedAt, &result.AmountMismatches, &result.MissingUsageLogs)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Counts of observed micro-differences are not financial losses.
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ops_billing_reconciliation_findings
      WHERE resolved_at IS NULL AND kind='amount_mismatch' AND actual_cost IS NOT NULL
      AND ABS(expected_cost-actual_cost)<=0.00000001`).Scan(&result.MicroVariances); err != nil {
		return nil, err
	}
	if err = r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(GREATEST(missed_count-acknowledged_count,0)),0) FROM ops_billing_recording_gaps`).Scan(&result.UnacknowledgedGaps); err != nil {
		return nil, err
	}
	err = r.db.QueryRowContext(ctx, `WITH latest AS (
        SELECT DISTINCT ON (finding_id) finding_id,state,confirmed_loss_usd,recovered_usd
        FROM ops_billing_financial_reviews ORDER BY finding_id,id DESC
    ) SELECT COALESCE(SUM(CASE WHEN state='confirmed_loss' THEN confirmed_loss_usd ELSE 0 END),0)::text,
        COALESCE(SUM(CASE WHEN state='confirmed_loss' THEN recovered_usd ELSE 0 END),0)::text,
        COALESCE(SUM(CASE WHEN state='confirmed_loss' THEN confirmed_loss_usd-recovered_usd ELSE 0 END),0)::text,
        COUNT(*) FILTER (WHERE state='confirmed_loss') FROM latest`).Scan(
		&result.ManuallyConfirmedLossUSD, &result.ManuallyRecordedRecoveryUSD, &result.ManuallyUnrecoveredLossUSD, &result.ConfirmedReviewCount)
	return result, err
}
func (r *opsRepository) ListBillingCenterReviews(ctx context.Context, id int64) ([]service.OpsBillingFinancialReview, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,finding_id,state,note,evidence_ref,confirmed_loss_usd::text,recovered_usd::text,reviewer_id,created_at
      FROM ops_billing_financial_reviews WHERE finding_id=$1 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.OpsBillingFinancialReview{}
	for rows.Next() {
		var x service.OpsBillingFinancialReview
		err = rows.Scan(&x.ID, &x.FindingID, &x.State, &x.Note, &x.EvidenceRef, &x.ConfirmedLossUSD, &x.RecoveredUSD, &x.ReviewerID, &x.CreatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (r *opsRepository) InsertBillingCenterReview(ctx context.Context, id, reviewer int64, in service.OpsBillingReviewInput) error {
	// Inserts are append-only, and never mutate any ledger/balance or settlement.
	q := `INSERT INTO ops_billing_financial_reviews
      (finding_id,request_id,settlement_id,state,note,evidence_ref,confirmed_loss_usd,recovered_usd,reviewer_id)
      SELECT f.id,f.request_id,f.settlement_id,$2,$3,$4,$5::numeric,$6::numeric,$7
      FROM ops_billing_reconciliation_findings f WHERE f.id=$1 RETURNING id`
	var recorded int64
	err := r.db.QueryRowContext(ctx, q, id, in.State, in.Note, in.EvidenceRef, in.ConfirmedLossUSD, in.RecoveredUSD, reviewer).Scan(&recorded)
	if err != nil {
		return err
	}
	return nil
}

func (r *opsRepository) ListBillingCenterReviewHistory(ctx context.Context, page, size int) (*service.OpsBillingReviewHistoryPage, error) {
	result := &service.OpsBillingReviewHistoryPage{Items: []service.OpsBillingReviewHistoryItem{}, Page: page, PageSize: size}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ops_billing_financial_reviews`).Scan(&result.Total); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
       SELECT r.id,r.finding_id,r.state,r.note,r.evidence_ref,r.confirmed_loss_usd::text,
         r.recovered_usd::text,r.reviewer_id,r.created_at,r.request_id,r.settlement_id,
         EXISTS(SELECT 1 FROM ops_billing_reconciliation_findings f WHERE f.id=r.finding_id)
       FROM ops_billing_financial_reviews r
       ORDER BY r.id DESC LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var x service.OpsBillingReviewHistoryItem
		err = rows.Scan(&x.ID, &x.FindingID, &x.State, &x.Note, &x.EvidenceRef, &x.ConfirmedLossUSD,
			&x.RecoveredUSD, &x.ReviewerID, &x.CreatedAt, &x.RequestID, &x.SettlementID, &x.SourceAvailable)
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, x)
	}
	return result, rows.Err()
}

// BillingCenterSchemaReady is a constant-cost, read-only probe. The migration
// runner applies embedded SQL at startup; on mismatched/degraded deployments
// the handler returns a single actionable 503 instead of repeated 404s.
func (r *opsRepository) BillingCenterSchemaReady(ctx context.Context) (bool, error) {
	var ready bool
	err := r.db.QueryRowContext(ctx, `
		SELECT to_regclass('ops_billing_financial_reviews') IS NOT NULL
		AND to_regclass('ops_billing_reconciliation_findings') IS NOT NULL
		AND to_regclass('ops_billing_reconciliation_snapshot') IS NOT NULL
		AND to_regclass('ops_billing_recording_gaps') IS NOT NULL
		AND to_regclass('ops_billing_compensation_outbox') IS NOT NULL
		AND to_regclass('ops_billing_intents') IS NOT NULL
		AND to_regclass('usage_billing_dedup') IS NOT NULL
		AND to_regclass('usage_logs') IS NOT NULL
	`).Scan(&ready)
	return ready, err
}
