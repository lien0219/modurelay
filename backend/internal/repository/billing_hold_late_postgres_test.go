package repository

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHoldLateStatementAfterReleasePostgres(t *testing.T) {
	for _, source := range []string{"automatic", "archived", "single", "batch"} {
		t.Run(source, func(t *testing.T) {
			r, db := batchFixture(t)
			ctx := t.Context()
			switch source {
			case "single":
				view, err := r.BalanceHoldDetails(ctx, 42, 0)
				require.NoError(t, err)
				v := view.Items[0]
				require.NoError(t, r.ApproveBalanceHold(ctx, 42, uuid.MustParse(v.ReservationID), 7, service.BalanceHoldApproval{Snapshot: v.ReviewSnapshot, GatewayRequestID: v.GatewayRequestID, ErrorID: v.ErrorID, AmountUSD: v.AmountUSD, Kind: "provider_confirmed_unbilled", Reference: "manual-approval", ConfirmDrained: true}))
			case "batch":
				b, err := r.PrepareHoldBatch(ctx, 7, batchSelection(t, r))
				require.NoError(t, err)
				_, err = r.ApplyHoldBatch(ctx, 8, b.ID, service.HoldBatchConfirmation{Verified: true, ConfirmDrained: true, Digest: b.Digest})
				require.NoError(t, err)
			default:
				keys := service.HoldProofKeys{APIKeyID: 777, ClientID: "c1", Attempts: []service.HoldProofAttempt{{AccountID: 55, RequestID: "try-1"}, {AccountID: 56, RequestID: "try-2"}}}
				require.NoError(t, r.ReleaseProvenHolds(ctx, 42, []string{conflictHoldID}, "all_rejected", keys))
			}
			_, err := db.Exec(`DELETE FROM ops_error_logs`)
			require.NoError(t, err)
			if source == "archived" {
				_, err = db.Exec(`UPDATE billing_balance_release_proofs SET completed_at=now()-interval '180 days'`)
				require.NoError(t, err)
				a, err := ArchiveHoldHistory(ctx, db, time.Now().Add(-100*24*time.Hour), true)
				require.NoError(t, err)
				require.Equal(t, 1, a.Proofs)
			}
			read := func() string {
				var buf bytes.Buffer
				require.NoError(t, ReconcileHoldStatements(ctx, db, &buf))
				return buf.String()
			}
			add := func(uid int64, body string, want int64) {
				n, err := ImportHoldStatement(ctx, db, uid, strings.NewReader("upstream_request_id,verdict,evidence_ref\n"+body), true)
				require.NoError(t, err)
				require.Equal(t, want, n)
			}
			add(56, "try-1,billed,unrelated\n", 1)
			add(55, "try-1,unbilled,negative\n", 1)
			require.NotContains(t, read(), conflictHoldID)
			before, err := r.GetBalanceReservationSummary(ctx, 42)
			require.NoError(t, err)
			add(55, "try-1,billed,late-55\n", 1)
			add(55, "try-1,billed,late-55\n", 0)
			add(56, "try-2,billed,late-56\n", 1)
			report := read()
			require.Contains(t, report, conflictHoldID)
			require.Contains(t, report, "late-55")
			require.Contains(t, report, "late-56")
			require.Equal(t, 1, strings.Count(report, `"type":"late_charge"`))
			require.Contains(t, report, `"late_charges":1`)
			require.NotContains(t, report, "unrelated")
			require.NotContains(t, report, "snapshot")
			var late bytes.Buffer
			require.NoError(t, ReconcileReleasedHolds(ctx, db, &late))
			require.Contains(t, late.String(), conflictHoldID)
			require.NotContains(t, late.String(), `"type":"hold"`)
			htmlRows, err := r.ListLateHoldCharges(ctx, 0)
			require.NoError(t, err)
			require.Len(t, htmlRows, 1)
			require.Equal(t, "0.30000001", htmlRows[0].ReleasedUSD)
			require.Contains(t, string(htmlRows[0].Attempts), "late-56")
			sample, _, err := r.SampleHoldPatrol(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 1, sample.LateCharges)
			require.Zero(t, sample.Conflicts)
			require.NoError(t, r.RecoverBalanceHolds(ctx))
			after, err := r.GetBalanceReservationSummary(ctx, 42)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

func TestHoldLateStatementUpgradePostgres(t *testing.T) {
	db := recoveryBeforeLateFixture(t)
	ctx := t.Context()
	r := &userRepository{sql: db}
	_, err := db.Exec(`INSERT INTO billing_balance_release_proofs(user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind,completed_at,outcome,correlation)
    VALUES(42,'10000000-0000-4000-8000-000000000001',0.2,'prior',now()-interval '200 days','all_rejected',now()-interval '100 days','released','{"attempts":[{"account_id":55,"upstream_request_id":"try-1"}]}'),
    (42,'10000000-0000-4000-8000-000000000002',0.1,'prior',now()-interval '200 days','never_sent',now(),'released',NULL),
    (42,'10000000-0000-4000-8000-000000000003',0.5,'prior',now()-interval '200 days','all_rejected',now(),'absent','{"attempts":[{"account_id":55,"upstream_request_id":"try-1"}]}')`)
	require.NoError(t, err)
	a, err := ArchiveHoldHistory(ctx, db, time.Now().Add(-91*24*time.Hour), true)
	require.NoError(t, err)
	require.Equal(t, 1, a.Proofs)
	line := "upstream_request_id,verdict,evidence_ref\ntry-1,billed,prior-charge\n"
	n, err := ImportHoldStatement(ctx, db, 55, strings.NewReader(line), true)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	applyLateMigration(t, db)
	items, err := r.ListLateHoldCharges(ctx, 0)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, conflictHoldID, items[0].ReservationID.String())
	require.Equal(t, "automatic", items[0].Source)
	n, err = ImportHoldStatement(ctx, db, 55, strings.NewReader(line), true)
	require.NoError(t, err)
	require.Zero(t, n)
	replay, err := r.ListLateHoldCharges(ctx, 0)
	require.NoError(t, err)
	require.Equal(t, items, replay)
}
