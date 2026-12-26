package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func holdAdmissionError(err error) error {
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Constraint == "billing_hold_maintenance_active" && pg.Code == "23514" {
		return service.ErrBillingAdmissionBusy
	}
	return err
}

// A status snapshot, not proof that streams or external jobs have stopped.
type HoldMaintenanceStatus struct {
	UserID        int64      `json:"user_id"`
	Lease         string     `json:"lease,omitempty"`
	Expires       *time.Time `json:"expires_at,omitempty"`
	Holds         int64      `json:"holds"`
	Recent        int64      `json:"recent"`
	Deferred      int64      `json:"deferred"`
	Jobs          int64      `json:"jobs"`
	PendingProofs int64      `json:"pending_proofs"`
}

// HoldMaintenance is for an explicitly authorized DB operator only. Never
// steals, renews or ends another operation's lease, even on a delayed retry.
func HoldMaintenance(ctx context.Context, db *sql.DB, uid int64, op string, id uuid.UUID) (HoldMaintenanceStatus, error) {
	status := HoldMaintenanceStatus{UserID: uid}
	read := op == "status"
	if uid <= 0 || (op != "pause" && op != "resume" && !read) || read != (id == uuid.Nil) {
		return status, errors.New("invalid hold maintenance operation")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: read})
	if err != nil {
		return status, err
	}
	defer func() { _ = tx.Rollback() }()
	if !read {
		var locked bool
		if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(`+billingBalanceHoldLock+`)`, uid).Scan(&locked); err != nil {
			return status, err
		}
		if !locked {
			return status, service.ErrBillingAdmissionBusy
		}
		var result sql.Result
		if op == "pause" {
			result, err = tx.ExecContext(ctx, `INSERT INTO billing_hold_maintenance(operation_id,user_id,expires_at)
             SELECT $2,u.id,clock_timestamp()+interval '15 minutes' FROM users u WHERE u.id=$1 AND u.deleted_at IS NULL
             AND NOT EXISTS(SELECT 1 FROM billing_hold_maintenance WHERE user_id=u.id AND resumed_at IS NULL AND expires_at>clock_timestamp())`, uid, id)
		} else {
			result, err = tx.ExecContext(ctx, `UPDATE billing_hold_maintenance SET resumed_at=clock_timestamp(),resumed_by=session_user
             WHERE user_id=$1 AND operation_id=$2 AND resumed_at IS NULL AND expires_at>clock_timestamp()`, uid, id)
		}
		if err != nil {
			return status, err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return status, errors.New("wallet not found or lease changed; inspect status")
		}
	}
	err = tx.QueryRowContext(ctx, `SELECT coalesce(m.operation_id::text,''),m.expires_at,
      (SELECT count(*) FROM billing_balance_reservations WHERE user_id=u.id),
      (SELECT count(*) FROM billing_balance_reservations WHERE user_id=u.id AND created_at>=now()-interval '2 hours'),
      (SELECT count(*) FROM billing_balance_reservations WHERE user_id=u.id AND deferred_request_id IS NOT NULL),
      (SELECT count(*) FROM billing_usage_settlement_jobs WHERE user_id=u.id),
      (SELECT count(*) FROM billing_balance_release_proofs WHERE user_id=u.id AND completed_at IS NULL)
      FROM users u LEFT JOIN billing_hold_maintenance m ON m.user_id=u.id AND m.resumed_at IS NULL AND m.expires_at>statement_timestamp()
      WHERE u.id=$1`, uid).Scan(&status.Lease, &status.Expires, &status.Holds, &status.Recent, &status.Deferred, &status.Jobs, &status.PendingProofs)
	if err != nil {
		return status, err
	}
	return status, tx.Commit()
}

// RecoveryControlStatus covers all workers sharing this primary. It is not a
// wallet lease and does not imply that any requests or jobs have drained.
type RecoveryControlStatus struct {
	PatrolOnly bool       `json:"patrol_only"`
	Operation  string     `json:"operation_id,omitempty"`
	PausedAt   *time.Time `json:"paused_at,omitempty"`
	Pending    int64      `json:"pending_proofs"`
	Conflicts  int64      `json:"conflicts"`
}

// HoldRecoveryControl is intentionally only exposed by the operator CLI.
// Resume requires the exact outstanding operation ID; a stale retry cannot
// clear a later pause. A control change waits for committed proof decisions.
func HoldRecoveryControl(ctx context.Context, db *sql.DB, op string, id uuid.UUID) (RecoveryControlStatus, error) {
	var status RecoveryControlStatus
	read := op == "recovery-status"
	if db == nil || (!read && op != "recovery-pause" && op != "recovery-resume") || read != (id == uuid.Nil) {
		return status, errors.New("invalid recovery control operation")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: read})
	if err != nil {
		return status, err
	}
	defer func() { _ = tx.Rollback() }()
	if !read {
		if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout='3s'; SET LOCAL synchronous_commit=on;
            SELECT pg_advisory_xact_lock(hashtextextended('hold-recovery-control',0))`); err != nil {
			return status, err
		}
		query := `INSERT INTO billing_hold_recovery_pauses(operation_id) VALUES($1) ON CONFLICT DO NOTHING`
		if op == "recovery-resume" {
			query = `UPDATE billing_hold_recovery_pauses SET resumed_at=clock_timestamp(),resumed_by=session_user
                WHERE operation_id=$1 AND resumed_at IS NULL`
		}
		result, err := tx.ExecContext(ctx, query, id)
		if err != nil {
			return status, err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return status, errors.New("recovery mode changed; inspect recovery-status")
		}
	}
	err = tx.QueryRowContext(ctx, `SELECT m.operation_id IS NOT NULL,coalesce(m.operation_id::text,''),m.paused_at,
        b.pending,b.conflicts FROM (
            SELECT count(*) FILTER (WHERE conflict_at IS NULL) AS pending,
                   count(*) FILTER (WHERE conflict_at IS NOT NULL) AS conflicts
            FROM billing_balance_release_proofs WHERE completed_at IS NULL
        ) b LEFT JOIN billing_hold_recovery_pauses m ON m.resumed_at IS NULL`).Scan(&status.PatrolOnly, &status.Operation, &status.PausedAt, &status.Pending, &status.Conflicts)
	if err != nil {
		return status, err
	}
	return status, tx.Commit()
}
