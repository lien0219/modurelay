package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUsageHoldReviewSeparatesZeroAndDebit(t *testing.T) {
	id := uuid.NewString()
	ctx := context.WithValue(t.Context(), usageBalanceReservationCtxKey{}, id)
	for _, tc := range []struct {
		cost    float64
		tokens  int
		missing bool
		cause   string
	}{
		{0, 0, false, "zero_usage"}, {0, 1, false, "usage_without_charge"}, {0, 0, true, "pricing_missing"}, {0.000000001, 1, false, "usage_without_charge"}, {0.13, 1, false, ""},
	} {
		repo := &simpleModeUsageBillingRepoStub{}
		p := &postUsageBillingParams{User: &User{ID: 42}, APIKey: &APIKey{ID: 777}, Account: &Account{ID: 55}, Cost: &CostBreakdown{ActualCost: tc.cost, TotalCost: tc.cost, pricingUnavailable: tc.missing}}
		log := &UsageLog{ActualCost: tc.cost, InputTokens: tc.tokens, RateMultiplier: .27}
		_, err := applyUsageBilling(ctx, "client:test", log, p, &billingDeps{deferredService: &DeferredService{}}, repo)
		require.NoError(t, err)
		cmd := repo.cmds[0]
		require.Equal(t, buildUsageBillingCommand("client:test", log, p).RequestFingerprint, cmd.RequestFingerprint)
		if tc.cause == "" {
			require.Nil(t, cmd.ReviewHold)
			require.Equal(t, id, cmd.BalanceReservationID)
			continue
		}
		require.Empty(t, cmd.BalanceReservationID)
		require.NotNil(t, cmd.ReviewHold)
		require.Equal(t, tc.cause, cmd.ReviewHold.Cause)
		require.Equal(t, id, cmd.ReviewHold.ID)
	}
}

func TestPolicyBillingKeepsHoldAndDistinctTurnIdentity(t *testing.T) {
	usage := &openAIRecordUsageLogRepoStub{inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(usage, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	repo := &openAIRecordUsageBillingRepoStub{}
	svc.usageBillingRepo = repo
	parent := context.WithValue(t.Context(), ctxkey.ClientRequestID, "connection")
	for _, ws := range []bool{false, true, true} {
		id := uuid.NewString()
		ctx := context.WithValue(parent, usageBalanceReservationCtxKey{}, id)
		svc.RecordCyberPolicyUsageLog(ctx, CyberPolicyUsageInput{APIKey: &APIKey{ID: 2, User: &User{ID: 1}}, Account: &Account{ID: 3}, Model: "gpt-5.1", RequestID: "gateway", InputTokens: 1200, OutputTokens: 300, WebSocketTurn: ws})
		require.NotNil(t, repo.lastCmd)
		require.Equal(t, id, repo.lastCmd.BalanceReservationID)
		require.Positive(t, repo.lastCmd.BalanceCost)
		if ws {
			require.Equal(t, "ws:policy:"+id, repo.lastCmd.RequestID)
		} else {
			require.Equal(t, "client:connection", repo.lastCmd.RequestID)
		}
	}
	require.Equal(t, 3, repo.calls)
}

type terminalRecorder struct {
	DurableBalanceReservationStore
	writes []HoldHTTPReturn
}

func (s *terminalRecorder) RecordUnsettledHTTP(_ context.Context, _ int64, _ string, v HoldHTTPReturn) error {
	s.writes = append(s.writes, v)
	return nil
}

func TestHoldHandoffConfirmationAfterWorker(t *testing.T) {
	for _, mode := range []string{"paid", "paid_before_return", "zero_review", "no_ack", "wrong_id", "incomplete"} {
		t.Run(mode, func(t *testing.T) {
			store := &terminalRecorder{}
			h := &InflightReservation{durable: store, userID: 42, requestID: uuid.NewString()}
			h.refs.Store(1)
			parent := WithInflightReservation(t.Context(), h)
			MarkInflightBalanceDispatched(parent)
			finish := h.Acquire()
			detached := CopyUsageBalanceReservation(parent, context.Background())
			worker := CopyUsageBalanceReservation(detached, context.Background())
			require.Equal(t, h.requestID, usageBalanceReservationID(worker))
			require.Nil(t, InflightReservationFromContext(worker))
			before := billingInflightCounters.unconfirmedHandoffs.Load()
			if mode == "paid_before_return" {
				confirmHoldPersistence(worker, h.requestID)
				finish()
			}
			var attempts []*OpsUpstreamErrorEvent
			if mode == "incomplete" {
				attempts = []*OpsUpstreamErrorEvent{nil}
			}
			h.ObserveHTTPReturn(200, attempts)
			h.HandlerDone()
			switch mode {
			case "paid", "zero_review", "incomplete":
				amount := .13
				if mode == "zero_review" {
					amount = 0
				}
				p := &postUsageBillingParams{User: &User{ID: 42}, APIKey: &APIKey{ID: 777}, Account: &Account{ID: 55}, Cost: &CostBreakdown{ActualCost: amount, TotalCost: amount}}
				_, err := applyUsageBilling(worker, "client:test", &UsageLog{ActualCost: amount, RateMultiplier: 1}, p, &billingDeps{deferredService: &DeferredService{}}, &simpleModeUsageBillingRepoStub{})
				require.NoError(t, err)
			case "wrong_id":
				confirmHoldPersistence(worker, uuid.NewString())
			}
			finish()
			unconfirmed := mode == "no_ack" || mode == "wrong_id"
			if unconfirmed {
				before++
			}
			require.Equal(t, before, billingInflightCounters.unconfirmedHandoffs.Load())
			if unconfirmed || mode == "incomplete" {
				require.Len(t, store.writes, 1)
				require.True(t, store.writes[0].HandedOff)
			} else {
				require.Empty(t, store.writes, "successful persistence must not add SQL to the normal path")
			}
		})
	}
}
