package admin

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestXAITokenPriceUnitConversion(t *testing.T) {
	got, e := xAITokenPrice("20000")
	require.NoError(t, e)
	require.Equal(t, "2.000000000000000000", got)
	got, e = xAITokenPrice("5000")
	require.NoError(t, e)
	require.Equal(t, "0.500000000000000000", got)
	_, e = xAITokenPrice("-1")
	require.Error(t, e)
	_, e = xAITokenPrice("2.5")
	require.Error(t, e)
}
func TestParseXAILanguageRatesAndFallback(t *testing.T) {
	body := []byte(`{"models":[{"id":"grok-example","prompt_text_token_price":20000,
 "completion_text_token_price":60000,"cached_prompt_text_token_price":5000,
 "prompt_text_token_price_long_context":40000,
 "completion_text_token_price_long_context":120000,
 "cached_prompt_text_token_price_long_context":0,
 "long_context_threshold":200000}]}`)
	rows, e := parseXAILanguageRates(body)
	require.NoError(t, e)
	require.Len(t, rows, 6)
	require.Equal(t, "2.000000000000000000", rows[0].Price)
	require.Equal(t, int64(200000), rows[0].MaxContext)
	require.Equal(t, "4.000000000000000000", rows[1].Price)
	require.Equal(t, int64(200000), rows[1].MinContext)
	require.Equal(t, "0.500000000000000000", rows[5].Price) // long-context cache zero means base.
}
func TestParseXAIRejectsInvalidFeed(t *testing.T) {
	for _, body := range []string{
		`{"models":[]}`,
		`{"models":[{"id":"a","prompt_text_token_price":1}]}`,
		`{"models":[{"id":"a","prompt_text_token_price":-1,"completion_text_token_price":2}]}`,
		`{"models":[{"id":"a","prompt_text_token_price":1,"completion_text_token_price":2,"long_context_threshold":-1}]}`,
	} {
		_, e := parseXAILanguageRates([]byte(body))
		require.Error(t, e, body)
	}
}

func TestParseXAIZeroLongPlaceholderWithoutThreshold(t *testing.T) {
	payload := []byte(`{"models":[{"id":"grok-basic","prompt_text_token_price":10000,
 "completion_text_token_price":20000,"cached_prompt_text_token_price":0,
 "prompt_text_token_price_long_context":0,"completion_text_token_price_long_context":0,
 "cached_prompt_text_token_price_long_context":0,"long_context_threshold":0}]}`)
	rows, err := parseXAILanguageRates(payload)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, "1.000000000000000000", rows[0].Price)
}
