package admin

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func pricingPtr(v float64) *float64 { return &v }
func TestCompareChannelReferenceFailClosedWithoutCatalog(t *testing.T) {
	channel := service.Channel{ID: 1, ModelPricing: []service.ChannelModelPricing{{Platform: "openai", Models: []string{"any"}, BillingMode: service.BillingModeToken, InputPrice: pricingPtr(0.000001)}}}
	require.Empty(t, compareChannelReference(channel, nil))
}
func TestCompareChannelReferenceSkipsNonTokenAndWildcards(t *testing.T) {
	channel := service.Channel{ID: 1, ModelPricing: []service.ChannelModelPricing{
		{Platform: "openai", Models: []string{"gpt-*"}, BillingMode: service.BillingModeToken, InputPrice: pricingPtr(0.00001)},
		{Platform: "openai", Models: []string{"gpt-5.4"}, BillingMode: service.BillingModePerRequest, InputPrice: pricingPtr(0.00001)},
	}}
	catalog := service.NewPricingService(nil, nil)
	require.Empty(t, compareChannelReference(channel, catalog))
}
