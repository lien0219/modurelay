package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

var _ service.DurableUsageSettlementStore = (*usageBillingRepository)(nil)

const maxDurableUsagePayload = 60 << 10 // leave room for PostgreSQL's JSONB text representation

var (
	errDurableUsageHoldMissing        = errors.New("durable settlement reservation missing")
	errDurableUsageProjectionConflict = errors.New("durable settlement usage projection conflicts with accounting")
)

func (r *usageBillingRepository) EnqueueDurableUsage(ctx context.Context, event service.DurableUsageEvent) error {
	outcomes, err := r.EnqueueDurableUsageBatch(ctx, []service.DurableUsageEvent{event})
	if err != nil {
		return err
	}
	return outcomes[0]
}

func sameDurableUsageBinding(a, b service.UsageBillingCommand) bool {
	return a.BalanceReservationID == b.BalanceReservationID && a.UserID == b.UserID && a.APIKeyID == b.APIKeyID &&
		a.RequestID == b.RequestID && a.RequestFingerprint == b.RequestFingerprint
}

// Coalesce completion bursts from multiple users into a single short WAL
// commit. A malformed/duplicate producer cannot replace another event.
func (r *usageBillingRepository) EnqueueDurableUsageBatch(ctx context.Context, events []service.DurableUsageEvent) ([]error, error) {
	outcomes := make([]error, len(events))
	if len(events) == 0 {
		return outcomes, nil
	}
	if len(events) > 128 {
		return nil, service.ErrInvalidDurableUsageEvent
	}
	ids, requestIDs, fingerprints, bodies := make([]string, 0, len(events)), make([]string, 0, len(events)), make([]string, 0, len(events)), make([]string, 0, len(events))
	userIDs, keyIDs := make([]int64, 0, len(events)), make([]int64, 0, len(events))
	seen := make(map[string]service.UsageBillingCommand, len(events))
	for i, e := range events {
		if err := e.Validate(); err != nil {
			outcomes[i] = err
			continue
		}
		c := e.Command
		if prior, ok := seen[c.BalanceReservationID]; ok {
			if !sameDurableUsageBinding(c, prior) {
				outcomes[i] = service.ErrUsageBillingRequestConflict
			}
			continue
		}
		body, err := json.Marshal(e)
		if err != nil || len(body) > maxDurableUsagePayload {
			outcomes[i] = service.ErrInvalidDurableUsageEvent
			continue
		}
		seen[c.BalanceReservationID] = c
		ids = append(ids, c.BalanceReservationID)
		userIDs = append(userIDs, c.UserID)
		keyIDs = append(keyIDs, c.APIKeyID)
		requestIDs = append(requestIDs, c.RequestID)
		fingerprints = append(fingerprints, c.RequestFingerprint)
		bodies = append(bodies, string(body))
	}
	if len(ids) == 0 {
		return outcomes, nil
	}
	tx, err := r.durableUsageDB().BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, durableUsagePreCommitError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL synchronous_commit = on`); err != nil {
		return nil, durableUsagePreCommitError(err)
	}
	// Bind insertion to a live hold through commit. A plain snapshot read can
	// otherwise enqueue against a hold concurrently being reviewed/released.
	// Skip existing bindings before taking the row lock: a settling worker
	// deletes the job first and the hold last. Check replays below as usual.
	// RETURNING confirms the normal insert path in one round trip. Rows that
	// did not insert still need a new READ COMMITTED statement: ON CONFLICT
	// may have seen a concurrent producer not visible to the insert snapshot.
	rows, err := tx.QueryContext(ctx, `
INSERT INTO billing_usage_settlement_jobs(user_id,reservation_id,request_id,api_key_id,fingerprint,payload)
SELECT h.user_id,h.reservation_id,input.request_id,input.api_key_id,input.fingerprint,input.payload::jsonb
FROM unnest($1::uuid[],$2::bigint[],$3::text[],$4::bigint[],$5::text[],$6::text[])
 AS input(reservation_id,user_id,request_id,api_key_id,fingerprint,payload)
JOIN billing_balance_reservations h USING (user_id,reservation_id)
WHERE NOT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=h.reservation_id)
ORDER BY h.reservation_id FOR KEY SHARE OF h
ON CONFLICT (reservation_id) DO NOTHING
RETURNING reservation_id,user_id,api_key_id,request_id,fingerprint`,
		pq.Array(ids), pq.Array(userIDs), pq.Array(requestIDs), pq.Array(keyIDs), pq.Array(fingerprints), pq.Array(bodies))
	if err != nil {
		return nil, durableUsagePreCommitError(err)
	}
	stored := make(map[string]service.UsageBillingCommand, len(ids))
	if err := readDurableUsageBindings(rows, stored); err != nil {
		return nil, durableUsagePreCommitError(err)
	}
	if len(stored) != len(ids) {
		var unresolved []string
		for _, id := range ids {
			if _, ok := stored[id]; !ok {
				unresolved = append(unresolved, id)
			}
		}
		if len(unresolved) > 0 {
			rows, err := tx.QueryContext(ctx, `SELECT reservation_id,user_id,api_key_id,request_id,fingerprint
 FROM billing_usage_settlement_jobs WHERE reservation_id=ANY($1::uuid[])`, pq.Array(unresolved))
			if err != nil {
				return nil, durableUsagePreCommitError(err)
			}
			if err := readDurableUsageBindings(rows, stored); err != nil {
				return nil, durableUsagePreCommitError(err)
			}
		}
	}
	for i, e := range events {
		if outcomes[i] != nil {
			continue
		}
		c, ok := stored[e.Command.BalanceReservationID]
		if !ok {
			outcomes[i] = errDurableUsageHoldMissing
		} else if !sameDurableUsageBinding(c, e.Command) {
			outcomes[i] = service.ErrUsageBillingRequestConflict
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return outcomes, nil
}

// Nothing in an append transaction publishes an independent write before
// Commit. Classify errors at that boundary, not at the call site where an
// identical network error could mean the COMMIT acknowledgement was lost.
func durableUsagePreCommitError(err error) error {
	var op *net.OpError
	var pg *pq.Error
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &op) {
		return errors.Join(service.ErrDurableUsageAppendBeforeCommit, err)
	}
	if errors.As(err, &pg) {
		switch pg.Code {
		case "57P01", "57P02", "57P03", "25006", "53300", "40001":
			return errors.Join(service.ErrDurableUsageAppendBeforeCommit, err)
		}
		if pg.Code.Class() == "08" {
			return errors.Join(service.ErrDurableUsageAppendBeforeCommit, err)
		}
	}
	return err
}

func readDurableUsageBindings(rows *sql.Rows, stored map[string]service.UsageBillingCommand) error {
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c service.UsageBillingCommand
		if err := rows.Scan(&c.BalanceReservationID, &c.UserID, &c.APIKeyID, &c.RequestID, &c.RequestFingerprint); err != nil {
			return err
		}
		stored[c.BalanceReservationID] = c
	}
	return rows.Err()
}

func (r *usageBillingRepository) OldestPendingDurableUsageSeconds(ctx context.Context) (float64, error) {
	var age float64
	err := r.durableUsageDB().QueryRowContext(ctx, `SELECT COALESCE((
 SELECT GREATEST(EXTRACT(EPOCH FROM (now()-created_at)),0) FROM billing_usage_settlement_jobs
 WHERE review_reason IS NULL ORDER BY created_at LIMIT 1
),0)`).Scan(&age)
	return age, err
}

type durableUsageJob struct {
	id           int64
	event        service.DurableUsageEvent
	attempts     int
	key          usageBillingRequestKey
	reviewReason string
}

// Only one process settles one user at a time. The per-process round-robin
// cursor walks user IDs (not individual requests), so a hot user's backlog
// cannot be the first candidate in every batch. No locks survive a connection
// loss or an aborted transaction; no persistent lease needs a TTL reaper.
func (r *usageBillingRepository) SettleDurableUsageBatch(ctx context.Context, limit int) (result service.DurableUsageBatchResult, err error) {
	r.ensureBillingObservationIdentity()
	tx, err := r.durableUsageDB().BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	var userID int64
	var locked bool
	var mode string
	// If the first user is locked by a peer, try at most one more ready
	// user in the same round trip. A busy result still backs off; only the
	// chosen user can be locked. Read its jobs in a fresh snapshot afterward.
	err = tx.QueryRowContext(ctx, `WITH candidate AS MATERIALIZED (SELECT COALESCE((
 SELECT user_id FROM billing_usage_settlement_jobs
 WHERE user_id>$1 AND review_reason IS NULL AND available_at<=now()
 ORDER BY user_id,available_at,id LIMIT 1
),(
 SELECT user_id FROM billing_usage_settlement_jobs
 WHERE user_id<=$1 AND review_reason IS NULL AND available_at<=now()
 ORDER BY user_id,available_at,id LIMIT 1
),0) AS user_id
), first_claim AS MATERIALIZED (
 SELECT user_id, CASE WHEN user_id > 0 THEN
  pg_try_advisory_xact_lock(hashtextextended('billing-usage-settlement:' || user_id::text, 0)) ELSE false END AS locked
 FROM candidate
), peer_candidate AS MATERIALIZED (
 SELECT COALESCE((
  SELECT j.user_id FROM billing_usage_settlement_jobs j
  WHERE j.user_id>f.user_id AND j.review_reason IS NULL AND j.available_at<=now()
  ORDER BY j.user_id,j.available_at,j.id LIMIT 1
 ),(
  SELECT j.user_id FROM billing_usage_settlement_jobs j
  WHERE j.user_id<f.user_id AND j.review_reason IS NULL AND j.available_at<=now()
  ORDER BY j.user_id,j.available_at,j.id LIMIT 1
 ),0) AS user_id
 FROM first_claim f WHERE f.user_id>0 AND NOT f.locked
), peer_claim AS MATERIALIZED (
 SELECT user_id, pg_try_advisory_xact_lock(hashtextextended('billing-usage-settlement:' || user_id::text, 0)) AS locked
 FROM peer_candidate WHERE user_id>0
)
 SELECT COALESCE(p.user_id,f.user_id), COALESCE(p.locked,f.locked),
  set_config('synchronous_commit','on',true) FROM first_claim f LEFT JOIN peer_claim p ON true`,
		r.usageSettlementCursor.Load()).Scan(&userID, &locked, &mode)
	if err != nil || userID == 0 {
		return result, err
	}
	r.usageSettlementCursor.Store(userID)
	if !locked {
		result.Busy = true
		return result, nil
	}
	jobs, err := selectDurableUsageJobs(ctx, tx, userID, min(max(limit, 1), 128))
	if err != nil || len(jobs) == 0 {
		return result, err
	}

	// A transient error backs the batch off. Retried rows are isolated into
	// single jobs, so a malformed/conflicting job cannot block valid peers.
	if _, err := tx.ExecContext(ctx, `SAVEPOINT durable_usage_effects`); err != nil {
		return result, err
	}
	result, err = r.settleDurableUsageJobs(ctx, tx, userID, jobs)
	if err != nil {
		if _, rbErr := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT durable_usage_effects`); rbErr != nil {
			return service.DurableUsageBatchResult{}, errors.Join(err, rbErr)
		}
		ids := make([]int64, 0, len(jobs))
		for _, job := range jobs {
			ids = append(ids, job.id)
		}
		if len(jobs) == 1 && durableUsageNeedsReview(err) {
			if qErr := quarantineDurableUsageJob(ctx, tx, jobs[0].id, "projection_or_data_conflict"); qErr != nil {
				return service.DurableUsageBatchResult{}, errors.Join(err, qErr)
			}
			return service.DurableUsageBatchResult{Processed: 1, Quarantined: 1}, tx.Commit()
		}
		// Backoff belongs to the database, not a process-local retry timer.
		if _, deferErr := tx.ExecContext(ctx, `UPDATE billing_usage_settlement_jobs SET
 attempts=least(attempts,1000000)+1,
 available_at=now()+ (least(60,power(2,least(attempts,6)))+random()/2)*interval '1 second'
 WHERE id=ANY($1::bigint[])`, pq.Array(ids)); deferErr != nil {
			return service.DurableUsageBatchResult{}, errors.Join(err, deferErr)
		}
		return service.DurableUsageBatchResult{}, errors.Join(err, tx.Commit())
	}
	if err := tx.Commit(); err != nil {
		// There is no post-commit ACK window: the queue deletion and the
		// financial effects either both committed or neither did.
		return service.DurableUsageBatchResult{}, err
	}
	return result, nil
}

func selectDurableUsageJobs(ctx context.Context, tx *sql.Tx, userID int64, limit int) ([]durableUsageJob, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT j.id,j.reservation_id,j.request_id,j.api_key_id,j.fingerprint,j.payload,j.attempts,
 EXISTS(SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=j.user_id AND h.reservation_id=j.reservation_id)
FROM billing_usage_settlement_jobs j
WHERE j.user_id=$1 AND j.review_reason IS NULL AND j.available_at<=now()
ORDER BY j.available_at,j.id LIMIT $2 FOR UPDATE OF j SKIP LOCKED`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	jobs := make([]durableUsageJob, 0, limit)
	seen := make(map[usageBillingRequestKey]bool, limit)
	for rows.Next() {
		var job durableUsageJob
		var reservation, fp string
		var payload []byte
		var hasHold bool
		if err := rows.Scan(&job.id, &reservation, &job.key.requestID, &job.key.apiKeyID, &fp, &payload, &job.attempts, &hasHold); err != nil {
			return nil, err
		}
		if job.attempts > 0 && len(jobs) > 0 || seen[job.key] {
			continue
		}
		if err := json.Unmarshal(payload, &job.event); err != nil || job.event.Validate() != nil ||
			job.event.Command.UserID != userID || job.event.Command.BalanceReservationID != reservation ||
			job.event.Command.RequestID != job.key.requestID || job.event.Command.APIKeyID != job.key.apiKeyID || job.event.Command.RequestFingerprint != fp {
			job.reviewReason = "invalid_payload"
		} else if !hasHold {
			job.reviewReason = "reservation_missing"
		}
		seen[job.key] = true
		jobs = append(jobs, job)
		if job.attempts > 0 {
			break
		}
	}
	return jobs, rows.Err()
}

type durableUsageQuarantine struct {
	id     int64
	reason string
}

func quarantineDurableUsageJob(ctx context.Context, tx *sql.Tx, id int64, reason string) error {
	return quarantineDurableUsageJobs(ctx, tx, []durableUsageQuarantine{{id: id, reason: reason}})
}

// Keep failed jobs and their holds available for reconciliation. Sending
// one UPDATE for the batch prevents invalid rows from extending the user's
// lock window one network round trip at a time.
func quarantineDurableUsageJobs(ctx context.Context, tx *sql.Tx, jobs []durableUsageQuarantine) error {
	if len(jobs) == 0 {
		return nil
	}
	ids, reasons := make([]int64, len(jobs)), make([]string, len(jobs))
	for i, j := range jobs {
		ids[i], reasons[i] = j.id, j.reason
	}
	result, err := tx.ExecContext(ctx, `UPDATE billing_usage_settlement_jobs AS j
 SET review_reason = item.reason, reviewed_at = now()
 FROM unnest($1::bigint[], $2::text[]) AS item(id, reason)
 WHERE j.id=item.id AND j.review_reason IS NULL`, pq.Array(ids), pq.Array(reasons))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(len(jobs)) {
		return errors.New("durable settlement quarantine affected unexpected rows")
	}
	return nil
}

func durableUsageNeedsReview(err error) bool {
	if errors.Is(err, errDurableUsageProjectionConflict) {
		return true
	}
	var pgErr *pq.Error
	// Data exceptions and constraint failures are isolated for operator review.
	// Connection, schema deployment, lock and timeout errors are retried.
	return errors.As(err, &pgErr) && (pgErr.Code.Class() == "22" || pgErr.Code.Class() == "23")
}

func (r *usageBillingRepository) settleDurableUsageJobs(ctx context.Context, tx *sql.Tx, userID int64, jobs []durableUsageJob) (service.DurableUsageBatchResult, error) {
	var result service.DurableUsageBatchResult
	var cmds []*service.UsageBillingCommand
	var valid []*durableUsageJob
	var quarantined []durableUsageQuarantine
	for i := range jobs {
		job := &jobs[i]
		if job.reviewReason != "" {
			quarantined = append(quarantined, durableUsageQuarantine{id: job.id, reason: job.reviewReason})
			continue
		}
		cmds = append(cmds, &job.event.Command)
		valid = append(valid, job)
	}
	result.Processed = len(jobs)
	if len(cmds) == 0 {
		result.Quarantined = len(quarantined)
		return result, quarantineDurableUsageJobs(ctx, tx, quarantined)
	}
	outcomes, err := r.applyUsageBillingBatchEffectsInTx(ctx, tx, userID, cmds)
	if err != nil {
		return result, err
	}
	var ids []int64
	var logs []usageLogInsertPrepared
	var requestIDs []string
	var apiKeyIDs, accountIDs []int64
	var costs []string
	for i, bill := range outcomes {
		job := valid[i]
		if bill.Err != nil || bill.Result == nil {
			quarantined = append(quarantined, durableUsageQuarantine{id: job.id, reason: "dedup_conflict"})
			continue
		}
		ids = append(ids, job.id)
		log := &job.event.Usage
		logs = append(logs, prepareUsageLogInsert(log))
		requestIDs = append(requestIDs, log.RequestID)
		apiKeyIDs = append(apiKeyIDs, log.APIKeyID)
		accountIDs = append(accountIDs, log.AccountID)
		costs = append(costs, fmt.Sprintf("%.8f", job.event.Command.BalanceCost))
		if bill.Result.Applied {
			result.Applied = append(result.Applied, service.DurableUsageReceipt{Command: job.event.Command, Result: *bill.Result, NotifyBalance: job.event.NotifyBalance})
		}
	}
	result.Quarantined = len(quarantined)
	if err := quarantineDurableUsageJobs(ctx, tx, quarantined); err != nil {
		return result, err
	}
	if len(ids) == 0 {
		return result, nil
	}
	if err := insertDurableUsageProjections(ctx, tx, logs); err != nil {
		return result, err
	}
	// Use a new statement, so ON CONFLICT can be checked against a record
	// another writer committed while the usage insert was waiting. Only
	// dequeue if ALL of the matching immutable projections are present.
	var verified, removed int
	err = tx.QueryRowContext(ctx, `WITH projection AS (
 SELECT count(*) AS n FROM usage_logs l
 JOIN unnest($2::text[],$3::bigint[],$4::bigint[],$5::numeric[]) AS e(request_id,api_key_id,account_id,cost)
 ON l.request_id=e.request_id AND l.api_key_id=e.api_key_id
 WHERE l.user_id=$1 AND l.account_id=e.account_id AND round(l.actual_cost::numeric,8)=e.cost
), dequeued AS (
 DELETE FROM billing_usage_settlement_jobs j USING projection p
 WHERE j.user_id=$1 AND j.id=ANY($6::bigint[]) AND j.review_reason IS NULL AND p.n=cardinality($6::bigint[])
 RETURNING j.id
)
SELECT projection.n, (SELECT count(*) FROM dequeued) FROM projection`, userID,
		pq.Array(requestIDs), pq.Array(apiKeyIDs), pq.Array(accountIDs), pq.Array(costs), pq.Array(ids)).Scan(&verified, &removed)
	if err != nil {
		return result, err
	}
	if verified != len(ids) {
		return result, errDurableUsageProjectionConflict
	}
	if removed != len(ids) {
		// Roll back using the same savepoint. Even a correct usage row is
		// not enough to acknowledge a job which unexpectedly stayed queued.
		return result, errors.New("durable settlement dequeue affected unexpected rows")
	}
	// A new reservation can continue against the last committed balance and
	// holds while log writes are slow. Take the same wallet advisory lock
	// only for the final release immediately before COMMIT. A release error
	// rolls back the dequeue, log, dedup and debit via the outer savepoint.
	return result, releaseUsageBillingBatchHoldsInTx(ctx, tx, userID, cmds, outcomes)
}
