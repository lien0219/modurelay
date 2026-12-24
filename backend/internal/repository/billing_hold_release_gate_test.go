package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestHoldReleaseGateCancellationAndBounds(t *testing.T) {
	var g holdReleaseGate
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	first := make(chan struct{})
	resume := make(chan struct{})
	done := make(chan error, 1)
	apply := func(_ context.Context, uid int64, ids []string) releaseResult {
		if uid == 42 {
			close(first)
			select {
			case <-resume:
			case <-ctx.Done():
			}
		}
		return releaseResult{}
	}
	go func() { done <- g.submit(ctx, 42, []string{"first"}, apply) }()
	<-first
	require.NoError(t, g.submit(ctx, 43, []string{"other"}, apply))
	wait, abort := context.WithCancel(ctx)
	defer abort()
	result := make(chan error, 1)
	go func() {
		result <- g.submit(wait, 42, make([]string, service.DurableAdaptiveBalanceBatchMaxItems), apply)
	}()
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.wallets[42] != nil && g.wallets[42].next != nil
	}, time.Second, time.Millisecond)
	require.ErrorIs(t, g.submit(ctx, 42, []string{"excess"}, apply), service.ErrDurableBalanceWalletLockBusy)
	abort()
	require.ErrorIs(t, <-result, context.Canceled)
	close(resume)
	require.NoError(t, <-done)
	require.Empty(t, g.wallets)
}

func TestHoldReleaseGateSharedWalletPostgres(t *testing.T) {
	r, db := batchFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	_, err := db.Exec(`INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id)
        SELECT 42,gen_random_uuid(),0.00000001,'active-'||i FROM generate_series(1,60000) i;
        UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd+0.0006 WHERE user_id=42;
        INSERT INTO billing_hold_provider_evidence(account_id,upstream_request_id,verdict,evidence_ref) VALUES('55','try-1','billed','bill-1')`)
	require.NoError(t, err)
	ids := []string{conflictHoldID, peerHoldID, peerHoldID}
	require.NoError(t, r.saveReleaseProof(ctx, 42, ids[:1], "all_rejected"))
	require.NoError(t, r.saveReleaseProof(ctx, 42, ids[1:2], "never_sent"))
	for range 15 {
		id := uuid.NewString()
		ok, err := r.ReserveDurableBalance(ctx, 42, id, id, decimal.RequireFromString("0.01"), decimal.Zero, false)
		require.NoError(t, err)
		require.True(t, ok)
		require.NoError(t, r.saveReleaseProof(ctx, 42, []string{id}, "never_sent"))
		ids = append(ids, id)
	}
	first := make(chan struct{})
	resume := make(chan struct{})
	var rounds atomic.Int32
	apply := func(ctx context.Context, uid int64, group []string) releaseResult {
		if rounds.Add(1) == 1 {
			close(first)
			select {
			case <-resume:
			case <-ctx.Done():
			}
		}
		return r.applyProofGroup(ctx, uid, group)
	}
	var wg sync.WaitGroup
	results := make([]error, len(ids))
	submit := func(i int) { wg.Go(func() { results[i] = r.proofReleases.submit(ctx, 42, ids[i:i+1], apply) }) }
	submit(len(ids) - 1)
	<-first
	for i := 0; i < len(ids)-1; i++ {
		submit(i)
	}
	require.Eventually(t, func() bool {
		g := &r.proofReleases
		g.mu.Lock()
		defer g.mu.Unlock()
		a := g.wallets[42]
		return a != nil && a.next != nil && len(a.next.ids) == len(ids)-1
	}, time.Second, time.Millisecond)
	close(resume)
	wg.Wait()
	for i, err := range results {
		if i == 0 {
			require.ErrorIs(t, err, errHoldQuarantined)
		} else {
			require.NoError(t, err)
		}
	}
	require.EqualValues(t, 2, rounds.Load())
	require.Empty(t, r.proofReleases.wallets)
	assertProtectedBalanceState(t, db, "1", "0.30060001", 60001, 0)
	var released, isolated int
	require.NoError(t, db.QueryRow(`SELECT count(*) FILTER (WHERE outcome='released'),count(*) FILTER(WHERE conflict_at IS NOT NULL) FROM billing_balance_release_proofs WHERE user_id=42`).Scan(&released, &isolated))
	require.Equal(t, 16, released)
	require.Equal(t, 1, isolated)
}

// Compare the same committed proofs and the same exact checks. Only the
// number of wallet-wide validations changes, not the evidence or amount.
func BenchmarkHoldHotWalletReleasePostgres(b *testing.B) {
	for _, batch := range []int{1, 32} {
		b.Run(fmt.Sprintf("batch_%d", batch), func(b *testing.B) {
			db := recoveryFixture(b)
			ctx := b.Context()
			r := &userRepository{sql: db}
			_, err := db.Exec(`INSERT INTO billing_balance_reservation_totals VALUES(42,0.0006);
        INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id)
        SELECT 42,gen_random_uuid(),0.00000001,'active-'||i FROM generate_series(1,60000) i;
        ANALYZE billing_balance_reservations`)
			require.NoError(b, err)
			for b.Loop() {
				b.StopTimer()
				ids := make([]string, 32)
				for i := range ids {
					ids[i] = uuid.NewString()
				}
				_, err := db.Exec(`INSERT INTO billing_balance_reservations(user_id,reservation_id,amount_usd,gateway_request_id) SELECT 42,id,0.01,id::text FROM unnest($1::uuid[]) AS x(id)`, pq.Array(ids))
				require.NoError(b, err)
				_, err = db.Exec(`UPDATE billing_balance_reservation_totals SET reserved_usd=reserved_usd+0.32`)
				require.NoError(b, err)
				require.NoError(b, r.saveReleaseProof(ctx, 42, ids, "never_sent"))
				b.StartTimer()
				for i := 0; i < len(ids); i += batch {
					require.NoError(b, r.applyProofGroup(ctx, 42, ids[i:i+batch]).err)
				}
			}
			var ok bool
			require.NoError(b, db.QueryRow(`SELECT reserved_usd=0.0006 AND (SELECT sum(amount_usd) FROM billing_balance_reservations)=reserved_usd AND (SELECT count(*) FROM billing_balance_release_proofs WHERE outcome='released')=$1 FROM billing_balance_reservation_totals WHERE user_id=42`, b.N*32).Scan(&ok))
			require.True(b, ok)
		})
	}
}
