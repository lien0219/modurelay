package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestProtectedBalanceReleaseSeesHoldsCommittedWhileWaitingForSameLock(t *testing.T) {
	db := durableReservationTestDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	r := &userRepository{sql: db}
	released, deferred, kept := holdBatchItem("0.2"), holdBatchItem("0.3"), holdBatchItem("0.1")
	for _, wallet := range []int64{42, 43} {
		granted, err := r.ReserveDurableBalanceBatch(ctx, wallet, decimal.Zero, []service.DurableBalanceBatchItem{released, kept})
		require.NoError(t, err)
		require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted, service.DurableBalanceBatchAdmitted}, granted)
	}
	require.NoError(t, r.BindDeferredVideoReservation(ctx, 42, kept.ReservationID, 16, "same-video-id"))
	require.NoError(t, r.BindDeferredVideoReservation(ctx, 43, kept.ReservationID, 15, "same-video-id"))

	blocker, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	// This is the key used by an existing reservation writer, not a new lock
	// namespace. Add a deferred hold that isn't visible when release starts.
	_, err = blocker.ExecContext(ctx, `SELECT pg_advisory_xact_lock(`+billingBalanceHoldLock+`)`, 42)
	require.NoError(t, err)
	_, err = blocker.ExecContext(ctx, `UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd+0.3 WHERE user_id=42`)
	require.NoError(t, err)
	_, err = blocker.ExecContext(ctx, `INSERT INTO billing_balance_reservations
        (user_id,reservation_id,amount_usd,deferred_api_key_id,deferred_request_id) VALUES (42,$1,0.3,15,'same-video-id')`, deferred.ReservationID)
	require.NoError(t, err)

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	defer func() { cancel(); _ = tx.Rollback() }()
	var pid int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid))
	_, err = tx.ExecContext(ctx, `SET LOCAL synchronous_commit = off`)
	require.NoError(t, err)
	ids, jobs := []string{released.ReservationID}, []usageBillingRequestKey{{requestID: "same-video-id", apiKeyID: 15}}
	done := make(chan error, 1)
	go func() { done <- releaseDurableBalanceInTx(ctx, tx, 42, ids, jobs) }()
	require.Eventually(t, func() bool {
		var waiting bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND NOT granted)`, pid).Scan(&waiting)
		return err == nil && waiting
	}, 3*time.Second, 10*time.Millisecond, "release must wait for the existing wallet writer")
	require.NoError(t, blocker.Commit())
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var commitMode string
	require.NoError(t, tx.QueryRowContext(ctx, `SHOW synchronous_commit`).Scan(&commitMode))
	require.Equal(t, "on", commitMode)
	require.NoError(t, tx.Commit())
	assertProtectedBalanceState(t, db, "1", "0.1", 1, 0)

	// The same explicit ID and job binding in another wallet are not touched.
	var peerCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM billing_balance_reservations WHERE user_id=43`).Scan(&peerCount))
	require.Equal(t, 2, peerCount)

	again, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = again.Rollback() }()
	require.NoError(t, releaseDurableBalanceInTx(ctx, again, 42, ids, jobs))
	require.NoError(t, again.Commit())
	assertProtectedBalanceState(t, db, "1", "0.1", 1, 0)
}

func TestProtectedBalanceReleaseRefusesInconsistentTotalAtomically(t *testing.T) {
	db := durableReservationTestDB(t)
	ctx := t.Context()
	hold := holdBatchItem("0.2")
	r := &userRepository{sql: db}
	granted, err := r.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, []service.DurableBalanceBatchItem{hold})
	require.NoError(t, err)
	require.Equal(t, []service.DurableBalanceBatchDecision{service.DurableBalanceBatchAdmitted}, granted)
	// The repository must retain the original hold, not hide the mismatch.
	_, err = db.ExecContext(ctx, `UPDATE billing_balance_reservation_totals SET reserved_usd=0.1 WHERE user_id=42`)
	require.NoError(t, err)
	require.ErrorContains(t, r.ReleaseDurableBalance(ctx, 42, hold.ReservationID), "durable balance reservation total is inconsistent")
	var amount, total decimal.Decimal
	require.NoError(t, db.QueryRowContext(ctx, `SELECT amount_usd FROM billing_balance_reservations WHERE user_id=42 AND reservation_id=$1`, hold.ReservationID).Scan(&amount))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT reserved_usd FROM billing_balance_reservation_totals WHERE user_id=42`).Scan(&total))
	require.Equal(t, "0.2", amount.String())
	require.Equal(t, "0.1", total.String())
}
