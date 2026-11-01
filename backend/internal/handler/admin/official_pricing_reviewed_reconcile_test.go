package admin

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestReviewedReconciliationExactMatchingAndFailClosed(t *testing.T) {
	price := 0.000001
	channel := service.Channel{ID: 8, Name: "test", ModelPricing: []service.ChannelModelPricing{{Platform: "openai", Models: []string{"gpt-5"}, BillingMode: service.BillingModeToken, InputPrice: &price}}}
	base := officialQuote{ID: 5, Attestation: "operator_reviewed", officialQuoteInput: officialQuoteInput{
		Provider: "openai", Model: "gpt-5", Metric: "input", Unit: "1m_tokens", Currency: "USD",
		AmountDecimal: "2.000000000000000000", ServiceTier: "standard"}}
	rows := compareReviewedQuoteChannel(channel, base)
	require.Len(t, rows, 1)
	require.Equal(t, "below_reviewed", rows[0].Comparison)
	require.Equal(t, "2.000000000000000000", rows[0].ReviewedUSDPerMTok)
	cases := []func(*officialQuote){
		func(q *officialQuote) { q.Region = "eastus" },
		func(q *officialQuote) { q.ServiceTier = "batch" },
		func(q *officialQuote) { q.ContextMin = 200000 },
		func(q *officialQuote) { q.Unit = "request" },
		func(q *officialQuote) { q.Currency = "CNY" },
		func(q *officialQuote) { q.Attestation = "unknown" },
		func(q *officialQuote) { q.Model = "gpt-5-mini" },
		func(q *officialQuote) { q.Provider = "anthropic" },
	}
	for _, change := range cases {
		q := base
		change(&q)
		require.Empty(t, compareReviewedQuoteChannel(channel, q))
	}
	tiered := channel
	tiered.ModelPricing = append([]service.ChannelModelPricing(nil), channel.ModelPricing...)
	tiered.ModelPricing[0].Intervals = []service.PricingInterval{{MinTokens: 0}}
	require.Empty(t, compareReviewedQuoteChannel(tiered, base))
}
