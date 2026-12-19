package repository

import (
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Benchmark real writer commits, not preloaded rows or completed HTTP/SSE.
// This uses an isolated component fixture, not production hardware or schema
// index density. Keep the result separate from target capacity evidence.
func BenchmarkDurableHotTenantPostgres(b *testing.B) {
	for _, size := range []int{1, 64, 128} {
		b.Run(fmt.Sprintf("batch_%d", size), func(b *testing.B) {
			db := durableUsageTestDB(b)
			ctx := b.Context()
			const wallet = 1_000_000
			_, err := db.ExecContext(ctx, `UPDATE users SET balance=$1 WHERE id=42`, wallet)
			require.NoError(b, err)
			r := &usageBillingRepository{db: db}
			users := &userRepository{sql: db}
			const cost = .001
			estimate := decimal.RequireFromString("0.0025")
			var committed int
			for b.Loop() {
				holds := make([]service.DurableBalanceBatchItem, size)
				events := make([]service.DurableUsageEvent, size)
				now := time.Now().UTC()
				for i := range size {
					requestID := fmt.Sprintf("component-bench-%d", committed+i)
					hold := service.DurableBalanceBatchItem{ReservationID: uuid.NewString(), GatewayRequestID: requestID, Amount: estimate, MaxPendingAgeSeconds: 60}
					holds[i] = hold
					cmd := service.UsageBillingCommand{UserID: 42, APIKeyID: 15, AccountID: 60, RequestID: requestID, Model: "fixture-model", InputTokens: 12, OutputTokens: 6, BalanceCost: cost, BalanceReservationID: hold.ReservationID}
					cmd.ExpectedUsageCost = &cmd.BalanceCost
					cmd.Normalize()
					events[i] = service.DurableUsageEvent{Version: service.DurableUsageEventVersion, Command: cmd, Usage: service.UsageLog{UserID: 42, APIKeyID: 15, AccountID: 60, RequestID: requestID, Model: cmd.Model, InputTokens: 12, OutputTokens: 6, ActualCost: cost, TotalCost: cost, CreatedAt: now}}
				}
				// Production balance admission caps each writer batch at 64;
				// do not hide the cost of obtaining holds for a larger settlement.
				for i := 0; i < len(holds); i += service.DurableBalanceBatchMaxItems {
					end := min(i+service.DurableBalanceBatchMaxItems, len(holds))
					decisions, err := users.ReserveDurableBalanceBatch(ctx, 42, decimal.Zero, holds[i:end])
					require.NoError(b, err)
					require.Len(b, decisions, end-i)
					for _, d := range decisions {
						require.Equal(b, service.DurableBalanceBatchAdmitted, d)
					}
				}
				outcomes, err := r.EnqueueDurableUsageBatch(ctx, events)
				require.NoError(b, err)
				require.Len(b, outcomes, size)
				for _, outcome := range outcomes {
					require.NoError(b, outcome)
				}
				batch, err := r.SettleDurableUsageBatch(ctx, size)
				require.NoError(b, err)
				require.Len(b, batch.Applied, size)
				require.Equal(b, size, batch.Processed)
				committed += size
			}
			// Audit after timing: each command must be backed by one log
			// and one dedup record; journal and holds must drain to zero.
			var ledgerAligned bool
			var logs, claims, holds, queued int
			require.NoError(b, db.QueryRowContext(ctx, `SELECT
            (SELECT balance=$1::numeric - ($2::numeric * $3::numeric) FROM users WHERE id=42),
            (SELECT count(*) FROM usage_logs), (SELECT count(*) FROM usage_billing_dedup),
            (SELECT count(*) FROM billing_balance_reservations), (SELECT count(*) FROM billing_usage_settlement_jobs)`,
				wallet, committed, decimal.NewFromFloat(cost)).Scan(&ledgerAligned, &logs, &claims, &holds, &queued))
			require.True(b, ledgerAligned)
			require.Equal(b, committed, logs)
			require.Equal(b, committed, claims)
			require.Zero(b, holds)
			require.Zero(b, queued)
			b.ReportMetric(float64(committed)/b.Elapsed().Seconds(), "audited_items/s")
			b.ReportMetric(float64(size), "items/batch")
		})
	}
}
