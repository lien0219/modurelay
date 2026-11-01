package admin

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNormalizeOfficialQuoteInputRejectsUnverifiableRates(t *testing.T) {
	base := officialQuoteInput{Provider: "openai", Model: "gpt-5", Metric: "input", Unit: "1m_tokens", Currency: "USD",
		AmountDecimal: "0.000000000000000001", ServiceTier: "standard", EffectiveAt: "2026-11-01T00:00:00Z", SourceSnapshotID: 1}
	_, err := normalizeQuoteInput(base)
	require.NoError(t, err)
	for _, invalid := range []officialQuoteInput{
		func() officialQuoteInput { v := base; v.AmountDecimal = "-1"; return v }(),
		func() officialQuoteInput { v := base; v.AmountDecimal = "nan"; return v }(),
		func() officialQuoteInput { v := base; v.AmountDecimal = "1e99"; return v }(),
		func() officialQuoteInput { v := base; v.AmountDecimal = "0.0000000000000000001"; return v }(),
		func() officialQuoteInput { v := base; v.Model = "model-*"; return v }(),
		func() officialQuoteInput { v := base; v.Provider = "untrusted"; return v }(),
		func() officialQuoteInput { v := base; v.Metric = "image"; return v }(),
		func() officialQuoteInput { v := base; v.Currency = "EUR"; return v }(),
		func() officialQuoteInput { v := base; v.ContextMin = 200000; v.ContextMax = 200000; return v }(),
		func() officialQuoteInput { v := base; v.ServiceTier = "unknown"; return v }(),
		func() officialQuoteInput { v := base; v.SourceSnapshotID = 0; return v }(),
	} {
		_, err = normalizeQuoteInput(invalid)
		require.Error(t, err, "%+v", invalid)
	}
}
func TestOfficialQuoteDomainValidation(t *testing.T) {
	require.True(t, validateOfficialSourceDomain("openai", "https://developers.openai.com/api/docs/pricing"))
	require.False(t, validateOfficialSourceDomain("openai", "https://developers.openai.com.evil.invalid/api"))
	require.False(t, validateOfficialSourceDomain("openai", "http://developers.openai.com/api/docs/pricing"))
	require.False(t, validateOfficialSourceDomain("openai", "https://anonymous@developers.openai.com/api/docs/pricing"))
	require.False(t, validateOfficialSourceDomain("openai", "https://developers.openai.com:443/api/docs/pricing"))
	require.False(t, validateOfficialSourceDomain("anthropic", "https://developers.openai.com/api/docs/pricing"))
}
func TestQuoteChangesCompareSameDimensionAndExcludeFuture(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	q := officialQuote{ID: 3, officialQuoteInput: officialQuoteInput{Provider: "openai", Model: "gpt-5",
		Metric: "input", Unit: "1m_tokens", Currency: "USD", AmountDecimal: "0.123456789012345678",
		ServiceTier: "standard", EffectiveAt: "2026-11-01T00:00:00Z"}}
	old := q
	old.ID = 2
	old.AmountDecimal = "0.223456789012345678"
	other := q
	other.ID = 1
	other.Region = "eu"
	other.AmountDecimal = "0.999999"
	future := q
	future.ID = 4
	future.AmountDecimal = "0.999999"
	future.EffectiveAt = "2026-11-02T00:00:00Z"
	changes := latestReviewedQuoteChanges([]officialQuote{future, q, old, other}, now)
	require.Len(t, changes, 1)
	require.Equal(t, "price_decrease", changes[0].Kind)
	require.Equal(t, old.AmountDecimal, changes[0].Before)
	require.Equal(t, q.AmountDecimal, changes[0].After)
}
