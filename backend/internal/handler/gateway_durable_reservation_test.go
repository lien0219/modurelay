package handler

import (
	"context"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type protectedWSTestBilling struct {
	service.UserRepository
	service.UsageBillingRepository
	mu               sync.Mutex
	rejectSecond     bool
	attempts         int
	holdIDs          []string
	chargedIDs       []string
	unprovenReleases []string
}

func (*protectedWSTestBilling) GetBalance(context.Context, int64) (float64, error) { return 5, nil }

func (b *protectedWSTestBilling) ReserveDurableBalance(_ context.Context, _ int64, id, _ string, _, _ decimal.Decimal, _ bool) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.attempts++
	if b.rejectSecond && b.attempts == 2 {
		return false, nil
	}
	b.holdIDs = append(b.holdIDs, id)
	return true, nil
}

func (b *protectedWSTestBilling) ReleaseDurableBalance(_ context.Context, _ int64, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.unprovenReleases = append(b.unprovenReleases, id)
	return nil
}

func (b *protectedWSTestBilling) Apply(_ context.Context, cmd *service.UsageBillingCommand) (*service.UsageBillingApplyResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.chargedIDs = append(b.chargedIDs, cmd.BalanceReservationID)
	return &service.UsageBillingApplyResult{Applied: true}, nil
}

func TestOpenAIResponsesWebSocketProtectedBalanceUsesSeparateHolds(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeDedicated} {
		t.Run(mode, func(t *testing.T) {
			billing := &protectedWSTestBilling{}
			result := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
				firstPayload:  `{"type":"response.create","model":"gpt-5.4","input":"first"}`,
				secondPayload: `{"type":"response.create","model":"gpt-5.4","input":"second"}`,
				ingressMode:   mode, protectedBalance: billing, protectedUsage: billing,
			})
			require.Len(t, result.clientEvents, 2)
			billing.mu.Lock()
			defer billing.mu.Unlock()
			require.Len(t, billing.holdIDs, 2)
			require.NotEqual(t, billing.holdIDs[0], billing.holdIDs[1])
			require.ElementsMatch(t, billing.holdIDs, billing.chargedIDs)
			require.Empty(t, billing.unprovenReleases)
		})
	}
}

func TestOpenAIResponsesWebSocketProtectedBalanceRejectsUncoveredSecondTurn(t *testing.T) {
	billing := &protectedWSTestBilling{rejectSecond: true}
	runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
		firstPayload:     `{"type":"response.create","model":"gpt-5.4","input":"first"}`,
		secondPayload:    `{"type":"response.create","model":"gpt-5.4","input":"second"}`,
		protectedBalance: billing, protectedUsage: billing,
		secondTurnCloseExpected: true, closeReason: "billing check failed",
	})
	billing.mu.Lock()
	defer billing.mu.Unlock()
	require.Equal(t, 2, billing.attempts)
	require.Len(t, billing.holdIDs, 1)
	require.ElementsMatch(t, billing.holdIDs, billing.chargedIDs)
}
