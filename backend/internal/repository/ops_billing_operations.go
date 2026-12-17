package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/billingobserve"
	"github.com/Wei-Shaw/sub2api/internal/pkg/billingpool"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func billingObservationRetryDelay(failures int64) time.Duration {
	base := 500 * time.Millisecond * time.Duration(1<<min(max(failures-1, 0), 6))
	base = min(base, 30*time.Second)
	return base/2 + time.Duration(rand.Int64N(int64(base/2)+1))
}

func (r *usageBillingRepository) observationFailed() {
	r.missedBillingObservation()
	r.observationRetryAfter.Store(time.Now().Add(billingObservationRetryDelay(r.observationFailures.Add(1))).UnixNano())
}

func billingObservationTimeout() time.Duration {
	n, err := strconv.Atoi(os.Getenv("OPS_BILLING_OBSERVATION_TIMEOUT_MS"))
	if err != nil || n <= 0 {
		n = 50
	}
	if n > 200 {
		n = 200
	}
	return time.Duration(n) * time.Millisecond
}
func (r *usageBillingRepository) missedBillingObservation() {
	billingobserve.Failed(r.observationInstance)
}

type billingObservationInput struct {
	RequestID   string `json:"request_id"`
	APIKeyID    int64  `json:"api_key_id"`
	Fingerprint string `json:"request_fingerprint"`
	Operation   string `json:"operation"`
	UserID      int64  `json:"user_id"`
	Payload     any    `json:"payload"`
}

func (r *usageBillingRepository) beginBillingObservation(requestID string, apiKeyID int64, fingerprint, operation string, userID int64, payload any) int64 {
	ids := r.beginBillingObservations([]billingObservationInput{{
		RequestID: requestID, APIKeyID: apiKeyID, Fingerprint: fingerprint,
		Operation: operation, UserID: userID, Payload: payload,
	}})
	if len(ids) == 0 {
		return 0
	}
	return ids[0]
}

func (r *usageBillingRepository) ensureBillingObservationIdentity() {
	if r.observeBilling {
		r.observationIdentity.Do(func() {
			r.observationInstance = uuid.NewString()
			billingobserve.Register(r.observationInstance, r.db)
		})
	}
}

// The separate transaction survives a later settlement rollback. One bounded
// statement records the entire batch without holding any settlement locks.
func (r *usageBillingRepository) beginBillingObservations(inputs []billingObservationInput) []int64 {
	if !r.observeBilling || len(inputs) == 0 {
		return nil
	}
	r.ensureBillingObservationIdentity()
	if retryAt := r.observationRetryAfter.Load(); retryAt > 0 {
		if time.Now().UnixNano() < retryAt || !r.observationProbe.CompareAndSwap(false, true) {
			for range inputs {
				r.missedBillingObservation()
			}
			return nil
		}
		defer r.observationProbe.Store(false)
	}
	var payload any = inputs
	if len(inputs) == 1 {
		payload = inputs[0].Payload
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		for range inputs {
			r.missedBillingObservation()
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), billingObservationTimeout())
	defer cancel()
	var ids []int64
	gap := billingobserve.Snapshot(r.observationInstance)
	register := !r.observationRegistered.Load()
	db := billingpool.PoolFor(r.db)
	if len(inputs) == 1 {
		input := inputs[0]
		var id int64
		err = db.QueryRowContext(ctx, `WITH gap AS (
 INSERT INTO ops_billing_recording_gaps(instance_id,missed_count,first_missed_at,last_missed_at,observer_heartbeat_at)
 SELECT $8,$9,$10,$11,NOW() WHERE $7::boolean
 ON CONFLICT(instance_id) DO UPDATE SET missed_count=GREATEST(ops_billing_recording_gaps.missed_count,EXCLUDED.missed_count),last_missed_at=GREATEST(ops_billing_recording_gaps.last_missed_at,EXCLUDED.last_missed_at),observer_heartbeat_at=NOW(),observer_stopped_at=NULL
), intent AS (
 INSERT INTO ops_billing_intents(request_id,api_key_id,request_fingerprint,operation,user_id,payload)
 VALUES($1,$2,$3,$4,$5,$6::jsonb)
 ON CONFLICT(request_id,api_key_id,operation,request_fingerprint) DO UPDATE SET updated_at=NOW()
 RETURNING id
), task AS (
 INSERT INTO ops_billing_compensation_outbox(intent_id) SELECT id FROM intent
 ON CONFLICT(intent_id) DO UPDATE SET state='queued',next_check_at=NOW(),resolved_at=NULL
 WHERE ops_billing_compensation_outbox.state='manual_required'
) SELECT id FROM intent`, input.RequestID, input.APIKeyID, input.Fingerprint, input.Operation, input.UserID, string(raw), register, r.observationInstance, gap.MissedCount, gap.FirstMissedAt, gap.LastMissedAt).Scan(&id)
		ids = []int64{id}
	} else {
		err = db.QueryRowContext(ctx, `WITH gap AS (
 INSERT INTO ops_billing_recording_gaps(instance_id,missed_count,first_missed_at,last_missed_at,observer_heartbeat_at)
 SELECT $3,$4,$5,$6,NOW() WHERE $2::boolean
 ON CONFLICT(instance_id) DO UPDATE SET missed_count=GREATEST(ops_billing_recording_gaps.missed_count,EXCLUDED.missed_count),last_missed_at=GREATEST(ops_billing_recording_gaps.last_missed_at,EXCLUDED.last_missed_at),observer_heartbeat_at=NOW(),observer_stopped_at=NULL
), intent AS (
 INSERT INTO ops_billing_intents(request_id,api_key_id,request_fingerprint,operation,user_id,payload)
 SELECT request_id,api_key_id,request_fingerprint,operation,user_id,payload
 FROM jsonb_to_recordset($1::jsonb) AS i(request_id text,api_key_id bigint,request_fingerprint text,operation text,user_id bigint,payload jsonb)
 ORDER BY api_key_id,request_id,operation,request_fingerprint
 ON CONFLICT(request_id,api_key_id,operation,request_fingerprint) DO UPDATE SET updated_at=NOW()
 RETURNING id
), task AS (
 INSERT INTO ops_billing_compensation_outbox(intent_id) SELECT id FROM intent
 ON CONFLICT(intent_id) DO UPDATE SET state='queued',next_check_at=NOW(),resolved_at=NULL
 WHERE ops_billing_compensation_outbox.state='manual_required'
) SELECT array_agg(id) FROM intent`, string(raw), register, r.observationInstance, gap.MissedCount, gap.FirstMissedAt, gap.LastMissedAt).Scan(pq.Array(&ids))
	}
	if err != nil {
		r.observationFailed()
		for range len(inputs) - 1 {
			r.missedBillingObservation()
		}
		slog.Warn("billing observation unavailable", "operation", inputs[0].Operation, "instance_id", r.observationInstance, "missed_count", billingobserve.Snapshot(r.observationInstance).MissedCount)
		return nil
	}
	r.observationRetryAfter.Store(0)
	r.observationFailures.Store(0)
	if register {
		r.observationRegistered.Store(true)
		billingobserve.Persisted(r.observationInstance, gap.MissedCount)
	}
	return ids
}

func (r *usageBillingRepository) finishBillingObservation(id int64, billingErr error) {
	if id == 0 {
		return
	}
	r.finishBillingObservations([]int64{id}, billingErr)
}

func (r *usageBillingRepository) finishBillingObservations(ids []int64, billingErr error) {
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), billingObservationTimeout())
	defer cancel()
	state, code := "committed", ""
	if billingErr != nil {
		state, code = "failed", "settlement_failed"
	}
	// A successful replay wins over an earlier concurrent failure. Actual commit
	// proof is still rechecked against the immutable dedup table by the worker.
	_, err := billingpool.PoolFor(r.db).ExecContext(ctx, `WITH changed AS (
 UPDATE ops_billing_intents SET state=$2,error_code=$3,updated_at=NOW()
 WHERE id=ANY($1::bigint[]) AND (state<>'committed' OR $2='committed') RETURNING id,state
), task AS (
 UPDATE ops_billing_compensation_outbox o SET
 state=CASE WHEN c.state='committed' THEN 'resolved' ELSE 'manual_required' END,
 resolved_at=CASE WHEN c.state='committed' THEN NOW() ELSE NULL END,
 checked_at=NOW()
 FROM changed c WHERE o.intent_id=c.id RETURNING o.id,o.state
) INSERT INTO ops_billing_operation_audit(outbox_id,action) SELECT id,'settlement_'||state FROM task`, pq.Array(ids), state, code)
	if err != nil {
		r.observationFailed()
		for range len(ids) - 1 {
			r.missedBillingObservation()
		}
		slog.Warn("billing observation outcome unavailable", "instance_id", r.observationInstance, "missed_count", billingobserve.Snapshot(r.observationInstance).MissedCount)
	}
}

func (r *opsRepository) AcknowledgeBillingRecordingGap(ctx context.Context, instanceID string, actorID int64, note string) error {
	if len(instanceID) > 100 || instanceID == "" || actorID <= 0 || strings.TrimSpace(note) == "" || utf8.RuneCountInString(note) > 1000 {
		return errors.New("an administrator and review note are required")
	}
	result, err := r.db.ExecContext(ctx, `WITH reviewed AS (
 UPDATE ops_billing_recording_gaps SET acknowledged_count=missed_count,coverage_reviewed_at=NOW()
 WHERE instance_id=$1 AND (acknowledged_count<missed_count OR
 (observer_heartbeat_at<NOW()-INTERVAL '3 minutes' AND observer_stopped_at IS NULL
 AND (coverage_reviewed_at IS NULL OR coverage_reviewed_at<observer_heartbeat_at+INTERVAL '3 minutes')))
 RETURNING instance_id,acknowledged_count
) INSERT INTO ops_billing_recording_gap_audit(instance_id,actor_id,acknowledged_count,note)
 SELECT instance_id,$2,acknowledged_count,$3 FROM reviewed`, instanceID, actorID, note)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Reconciliation retries only inspect existing durable evidence. They never
// execute the stored billing command or automatically debit an account.
func (r *opsRepository) RetryBillingOperation(ctx context.Context, id, actorID int64, note string) error {
	if id <= 0 || actorID <= 0 || utf8.RuneCountInString(note) > 1000 {
		return errors.New("invalid billing reconciliation retry")
	}
	result, err := r.db.ExecContext(ctx, `WITH task AS (
 UPDATE ops_billing_compensation_outbox SET state='queued',next_check_at=NOW(),resolved_at=NULL
 WHERE id=$1 AND state='manual_required' RETURNING id
) INSERT INTO ops_billing_operation_audit(outbox_id,actor_id,action,note)
 SELECT id,$2,'recheck_requested',$3 FROM task`, id, actorID, note)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *opsRepository) reconcileBillingOperations(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var available bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('ops_billing_intents') IS NOT NULL AND to_regclass('ops_account_ledger_heads') IS NOT NULL`).Scan(&available); err != nil {
		return err
	}
	if !available {
		return nil
	}
	_, err := tx.ExecContext(ctx, `WITH candidates AS MATERIALIZED (
 SELECT o.id,o.intent_id,o.state,o.next_check_at,
 EXISTS(SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=i.request_id AND d.api_key_id=i.api_key_id AND d.request_fingerprint=i.request_fingerprint
 UNION ALL SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=i.request_id AND d.api_key_id=i.api_key_id AND d.request_fingerprint=i.request_fingerprint) AS committed
 FROM ops_billing_compensation_outbox o JOIN ops_billing_intents i ON i.id=o.intent_id
 WHERE o.state<>'resolved' AND (o.next_check_at<=$1 OR (o.state='queued' AND i.state='pending'))
 ORDER BY o.next_check_at,o.id LIMIT 1000
), intents AS (
 UPDATE ops_billing_intents i SET state=CASE WHEN c.committed THEN 'committed' ELSE 'failed' END,
 error_code=CASE WHEN c.committed THEN '' ELSE 'settlement_not_committed' END,updated_at=$1
 FROM candidates c WHERE i.id=c.intent_id AND (c.committed OR c.next_check_at<=$1) RETURNING i.id,i.state
), tasks AS (
 UPDATE ops_billing_compensation_outbox o SET state=CASE WHEN i.state='committed' THEN 'resolved' ELSE 'manual_required' END,
 attempts=o.attempts+1,checked_at=$1,next_check_at=$1+INTERVAL '5 minutes',
 resolved_at=CASE WHEN i.state='committed' THEN $1 ELSE NULL END
 FROM candidates c JOIN intents i ON i.id=c.intent_id WHERE o.id=c.id RETURNING o.id,o.state
) INSERT INTO ops_billing_operation_audit(outbox_id,action)
 SELECT t.id,'evidence_'||t.state FROM tasks t JOIN candidates c ON c.id=t.id WHERE c.state<>t.state`, now)
	if err != nil {
		return err
	}
	// A fixed source-row projection is independent of observer-table writes.
	if err = reconcileAccountProjections(ctx, tx, now); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ops_billing_operational_snapshot(id,checked_at,failed_settlements,compensation_backlog,ledger_mismatches,coverage_incomplete)
 SELECT 1,$1,(SELECT COUNT(*) FROM ops_billing_intents WHERE state='failed'),
 (SELECT COUNT(*) FROM ops_billing_compensation_outbox WHERE state<>'resolved'),
 (SELECT COUNT(*) FROM ops_account_ledger_heads WHERE mismatch),
 EXISTS(SELECT 1 FROM ops_account_ledger_heads WHERE coverage_incomplete OR checked_at IS NULL OR checked_at<$1::timestamptz-INTERVAL '1 hour')
 OR EXISTS(SELECT 1 FROM ops_billing_compensation_outbox WHERE state='queued' AND next_check_at<=$1)
 OR EXISTS(SELECT 1 FROM ops_billing_recording_gaps WHERE missed_count>acknowledged_count OR
 (observer_heartbeat_at<NOW()-INTERVAL '3 minutes' AND observer_stopped_at IS NULL
 AND (coverage_reviewed_at IS NULL OR coverage_reviewed_at<observer_heartbeat_at+INTERVAL '3 minutes')))
 OR EXISTS(SELECT 1 FROM ops_account_ledger_heads h LEFT JOIN users u ON h.account_type='user' AND h.account_id=u.id LEFT JOIN user_subscriptions s ON h.account_type='subscription' AND h.account_id=s.id
 WHERE COALESCE(u.ops_ledger_revision,s.ops_ledger_revision,h.source_revision)>h.source_revision)
 OR EXISTS(SELECT 1 FROM users u WHERE (SELECT COUNT(*) FROM ops_account_ledger_heads h WHERE h.account_type='user' AND h.account_id=u.id)<2)
 OR EXISTS(SELECT 1 FROM user_subscriptions s WHERE (SELECT COUNT(*) FROM ops_account_ledger_heads h WHERE h.account_type='subscription' AND h.account_id=s.id)<3)
 ON CONFLICT(id) DO UPDATE SET checked_at=EXCLUDED.checked_at,failed_settlements=EXCLUDED.failed_settlements,
 compensation_backlog=EXCLUDED.compensation_backlog,ledger_mismatches=EXCLUDED.ledger_mismatches,coverage_incomplete=EXCLUDED.coverage_incomplete`, now)
	return err
}

func (r *opsRepository) readBillingOperations(ctx context.Context, result *service.OpsBillingReconciliation) error {
	result.OperationalState = "Unknown"
	result.Operations = []service.OpsBillingOperation{}
	result.LedgerFindings = []service.OpsAccountLedgerFinding{}
	result.RecordingGaps = []service.OpsBillingRecordingGap{}
	result.ObservationUnpersisted = billingobserve.Pending()
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT to_regclass('ops_billing_operational_snapshot') IS NOT NULL`).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	var incomplete bool
	err := r.db.QueryRowContext(ctx, `SELECT checked_at,failed_settlements,compensation_backlog,ledger_mismatches,coverage_incomplete FROM ops_billing_operational_snapshot WHERE id=1`).Scan(&result.OperationalCheckedAt, &result.FailedSettlements, &result.CompensationBacklog, &result.LedgerMismatches, &incomplete)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !incomplete && result.ObservationUnpersisted == 0 {
		result.OperationalState = "Available"
	}
	rows, err := r.db.QueryContext(ctx, `SELECT o.id,i.id,i.request_id,i.operation,o.state,i.error_code,o.attempts,i.created_at,o.checked_at
 FROM ops_billing_compensation_outbox o JOIN ops_billing_intents i ON i.id=o.intent_id
 ORDER BY (o.state='resolved'),i.updated_at DESC,o.id DESC LIMIT 100`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item service.OpsBillingOperation
		if err = rows.Scan(&item.ID, &item.IntentID, &item.RequestID, &item.Operation, &item.State, &item.ErrorCode, &item.Attempts, &item.CreatedAt, &item.CheckedAt); err != nil {
			return errors.Join(err, rows.Close())
		}
		result.Operations = append(result.Operations, item)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	rows, err = r.db.QueryContext(ctx, `SELECT account_type,account_id,field,opening_amount::text,expected_amount::text,actual_amount::text FROM ops_account_ledger_heads WHERE mismatch ORDER BY account_type,account_id,field LIMIT 100`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item service.OpsAccountLedgerFinding
		if err = rows.Scan(&item.AccountType, &item.AccountID, &item.Field, &item.OpeningAmount, &item.ExpectedAmount, &item.ActualAmount); err != nil {
			return errors.Join(err, rows.Close())
		}
		result.LedgerFindings = append(result.LedgerFindings, item)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	rows, err = r.db.QueryContext(ctx, `SELECT instance_id,missed_count,acknowledged_count,first_missed_at,last_missed_at,
 `+billingCoverageUnknownSQL+` AS coverage_unknown
 FROM ops_billing_recording_gaps
 WHERE `+billingGapHistoryWhereSQL+`
 ORDER BY (missed_count>acknowledged_count OR (`+billingCoverageUnknownSQL+`)) DESC,last_missed_at DESC LIMIT 100`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var gap service.OpsBillingRecordingGap
		if err = rows.Scan(&gap.InstanceID, &gap.MissedCount, &gap.AcknowledgedCount, &gap.FirstMissedAt, &gap.LastMissedAt, &gap.CoverageUnknown); err != nil {
			return err
		}
		result.RecordingGaps = append(result.RecordingGaps, gap)
		if gap.MissedCount > gap.AcknowledgedCount || gap.CoverageUnknown {
			result.OperationalState = "Unknown"
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

// Flush from the periodic reconciler as well as from a recovered billing path;
// an idle process must not wait for another charge to persist its outage.
func (r *opsRepository) FlushBillingRecordingGaps(ctx context.Context) {
	r.flushBillingObservers(ctx, false)
}

func (r *opsRepository) CloseBillingObservations(ctx context.Context) {
	r.flushBillingObservers(ctx, true)
}

func (r *opsRepository) flushBillingObservers(ctx context.Context, closed bool) {
	gaps := billingobserve.Observers(r.db)
	if len(gaps) == 0 {
		return
	}
	raw, err := json.Marshal(gaps)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, err = billingpool.PoolFor(r.db).ExecContext(ctx, `INSERT INTO ops_billing_recording_gaps(instance_id,missed_count,first_missed_at,last_missed_at,observer_heartbeat_at,observer_stopped_at)
 SELECT instance_id,missed_count,first_missed_at,last_missed_at,NOW(),CASE WHEN $2 THEN NOW() ELSE NULL END
 FROM jsonb_to_recordset($1::jsonb) AS x(instance_id text,missed_count bigint,first_missed_at timestamptz,last_missed_at timestamptz)
 ON CONFLICT(instance_id) DO UPDATE SET missed_count=GREATEST(ops_billing_recording_gaps.missed_count,EXCLUDED.missed_count),
 first_missed_at=CASE WHEN ops_billing_recording_gaps.missed_count=0 AND EXCLUDED.missed_count>0
 THEN EXCLUDED.first_missed_at ELSE ops_billing_recording_gaps.first_missed_at END,
 last_missed_at=GREATEST(ops_billing_recording_gaps.last_missed_at,EXCLUDED.last_missed_at),
 observer_heartbeat_at=EXCLUDED.observer_heartbeat_at,observer_stopped_at=EXCLUDED.observer_stopped_at`, string(raw), closed)
	if err == nil {
		for _, gap := range gaps {
			billingobserve.Persisted(gap.InstanceID, gap.MissedCount)
		}
	}
}
