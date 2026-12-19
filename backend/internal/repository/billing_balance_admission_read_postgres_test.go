package repository

import (
	"fmt"
	"math"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAdaptiveEligibilityReadsCurrentWriterBalancesPostgres(t *testing.T) {
	db := durableReservationTestDB(t)
	r := &userRepository{sql: db}
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `UPDATE users SET balance='NaN'::numeric WHERE id=42;
INSERT INTO users(id,balance,deleted_at) VALUES (601,1,now()),(602,0,NULL),(603,.12345678,NULL);`)
	require.NoError(t, err)
	ids := []int64{43, 42, 601, 602, 603, 604}
	balances, err := r.GetBalancesForAdmission(ctx, ids)
	require.NoError(t, err)
	require.Len(t, balances, 4)
	require.Equal(t, 1.0, balances[43])
	require.True(t, math.IsNaN(balances[42]), "one invalid wallet remains distinct from a query failure")
	require.Contains(t, balances, int64(602), "a zero balance and a missing balance are distinct")
	require.Zero(t, balances[602])
	require.Equal(t, .12345678, balances[603])
	require.NotContains(t, balances, int64(601))
	require.NotContains(t, balances, int64(604))
	_, err = db.ExecContext(ctx, `UPDATE users SET balance=.50000000 WHERE id=43`)
	require.NoError(t, err)
	balances, err = r.GetBalancesForAdmission(ctx, ids)
	require.NoError(t, err)
	require.Equal(t, .5, balances[43], "no shared snapshot or value reused between queries")
	_, err = r.GetBalancesForAdmission(ctx, make([]int64, service.DurableBalanceReadMaxUsers+1))
	require.Error(t, err)
}

// A fixed group of ready reads on one worker, not end-to-end concurrency.
func BenchmarkAdaptiveEligibilityPrimaryReadsPostgres(b *testing.B) {
	for _, batched := range []bool{false, true} {
		b.Run(fmt.Sprintf("batched_%t", batched), func(b *testing.B) {
			db := durableReservationTestDB(b)
			ctx := b.Context()
			const width = service.DurableBalanceReadMaxUsers
			ids := make([]int64, width)
			for i := range ids {
				ids[i] = int64(1000 + i)
			}
			_, err := db.ExecContext(ctx, `INSERT INTO users(id,balance) SELECT n,1 FROM generate_series(1000,$1::int) n`, ids[len(ids)-1])
			require.NoError(b, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			r := &userRepository{client: client, sql: db}
			var checked int
			for b.Loop() {
				if batched {
					balances, err := r.GetBalancesForAdmission(ctx, ids)
					if err != nil || len(balances) != width {
						b.Fatalf("batch incomplete: got %d balances, error %v", len(balances), err)
					}
					for _, id := range ids {
						if balances[id] != 1 {
							b.Fatalf("unexpected balance for %d", id)
						}
					}
				} else {
					for _, id := range ids {
						v, err := r.GetBalance(ctx, id)
						if err != nil || v != 1 {
							b.Fatalf("single read failed for %d: %v", id, err)
						}
					}
				}
				checked += width
			}
			q := width
			if batched {
				q = 1
			}
			b.ReportMetric(float64(q), "queries/op")
			b.ReportMetric(float64(checked)/b.Elapsed().Seconds(), "checked_wallets/s")
		})
	}
}
