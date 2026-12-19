package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenAIGatewayRecordUsage_GroupForceFastBilling(t *testing.T) {
	for _, tt := range []struct {
		name         string
		enabled      bool
		requested    string
		observed     string
		wantTier     string
		wantRatio    float64
		oauth        bool
		subscription bool
		mixedTurns   bool
	}{
		{name: "enabled ignores default response", enabled: true, requested: "priority", observed: "default", wantTier: "priority", wantRatio: 3},
		{name: "enabled ignores flex response", enabled: true, requested: "priority", observed: "flex", wantTier: "priority", wantRatio: 3},
		{name: "enabled forces an untiered request", enabled: true, observed: "default", wantTier: "priority", wantRatio: 3},
		{name: "enabled forces a flex request", enabled: true, requested: "flex", observed: "flex", wantTier: "priority", wantRatio: 3},
		{name: "enabled retains priority without response tier", enabled: true, requested: "priority", wantTier: "priority", wantRatio: 3},
		{name: "enabled bills subscription quota at Fast", enabled: true, observed: "default", subscription: true, wantTier: "priority", wantRatio: 3},
		{name: "enabled overrides OAuth flex", enabled: true, oauth: true, requested: "priority", observed: "flex", wantTier: "priority", wantRatio: 3},
		{name: "enabled forces both flex and untiered turns", enabled: true, requested: "priority", observed: "flex", wantTier: "priority", wantRatio: 3, mixedTurns: true},
		{name: "disabled retains default downgrade", requested: "priority", observed: "default", wantTier: "default", wantRatio: 1},
		{name: "disabled retains flex downgrade", requested: "priority", observed: "flex", wantTier: "flex", wantRatio: 0.5},
		{name: "disabled retains honoured priority", requested: "priority", observed: "priority", wantTier: "priority", wantRatio: 3},
		{name: "disabled retains OAuth default exception", oauth: true, requested: "priority", observed: "default", wantTier: "priority", wantRatio: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			billingRepo := &openAIRecordUsageBillingRepoStub{}
			svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			groupID := int64(77)
			inputPrice, outputPrice, cachePrice, fastMultiplier := 0.001, 0.002, 0.0001, 3.0
			apiKey := &APIKey{
				ID: 1017, GroupID: &groupID, Quota: 100, RateLimit5h: 100,
				Group: &Group{
					ID: groupID, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true,
					RateMultiplier: 0.35, ForceOpenAIFastBilling: tt.enabled,
					ModelPricing: []ChannelModelPricing{{
						Models: []string{"gpt-5.4"}, BillingMode: BillingModeToken,
						InputPrice: &inputPrice, OutputPrice: &outputPrice, CacheReadPrice: &cachePrice, FastMultiplier: &fastMultiplier,
					}},
				},
			}
			account := &Account{ID: 3017, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{"quota_limit": 100.0}}
			if tt.oauth {
				account.Type = AccountTypeOAuth
			}
			var subscription *UserSubscription
			if tt.subscription {
				apiKey.Group.SubscriptionType = SubscriptionTypeSubscription
				subscription = &UserSubscription{ID: 4017}
			}
			result := &OpenAIForwardResult{
				RequestID: "resp_group_force_fast", UpstreamResponseServiceTier: tt.observed,
				Usage: OpenAIUsage{InputTokens: 120, OutputTokens: 50, CacheReadInputTokens: 20},
				Model: "gpt-5.4", Duration: time.Second,
			}
			if tt.requested != "" {
				result.ServiceTier = &tt.requested
			}
			if tt.mixedTurns {
				result.TurnUsages = []OpenAIUsage{
					{InputTokens: 60, OutputTokens: 25, CacheReadInputTokens: 10, HasTurnServiceTier: true, RequestedServiceTier: tt.requested, ObservedServiceTier: tt.observed},
					{InputTokens: 60, OutputTokens: 25, CacheReadInputTokens: 10, HasTurnServiceTier: true},
				}
			}
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: result, APIKey: apiKey, User: &User{ID: 2017},
				Account: account, Subscription: subscription, APIKeyService: &openAIRecordUsageAPIKeyQuotaStub{},
			})
			require.NoError(t, err)
			require.NotNil(t, usageRepo.lastLog)
			require.Equal(t, tt.wantTier, optionalStringValue(usageRepo.lastLog.ServiceTier))
			// 100 uncached input + 50 output + 20 cache-read tokens = $0.202 at Standard.
			require.InDelta(t, 0.202*tt.wantRatio, usageRepo.lastLog.TotalCost, 1e-10)
			require.InDelta(t, 0.202*tt.wantRatio*0.35, usageRepo.lastLog.ActualCost, 1e-10)
			require.NotNil(t, billingRepo.lastCmd)
			require.Equal(t, tt.wantTier, billingRepo.lastCmd.ServiceTier)
			wantActual := 0.202 * tt.wantRatio * 0.35
			if tt.subscription {
				require.Zero(t, billingRepo.lastCmd.BalanceCost)
				require.InDelta(t, wantActual, billingRepo.lastCmd.SubscriptionCost, 1e-10)
			} else {
				require.InDelta(t, wantActual, billingRepo.lastCmd.BalanceCost, 1e-10)
				require.Zero(t, billingRepo.lastCmd.SubscriptionCost)
			}
			require.InDelta(t, wantActual, billingRepo.lastCmd.APIKeyQuotaCost, 1e-10)
			require.InDelta(t, wantActual, billingRepo.lastCmd.APIKeyRateLimitCost, 1e-10)
			if !tt.oauth {
				require.InDelta(t, 0.202*tt.wantRatio, billingRepo.lastCmd.AccountQuotaCost, 1e-10)
			}
			require.InDelta(t, usageRepo.lastLog.ActualCost, *billingRepo.lastCmd.ExpectedUsageCost, 1e-10)
			require.Equal(t, tt.observed, result.UpstreamResponseServiceTier, "billing must preserve the observed upstream tier")
			if tt.mixedTurns {
				require.Equal(t, tt.requested, result.TurnUsages[0].RequestedServiceTier)
				require.Equal(t, tt.observed, result.TurnUsages[0].ObservedServiceTier)
				require.Empty(t, result.TurnUsages[1].RequestedServiceTier)
				for _, turn := range result.TurnUsages {
					require.True(t, turn.HasBillingServiceTier)
					require.Equal(t, tt.wantTier, turn.BillingServiceTier)
				}
			}
		})
	}
}

func TestOpenAIGroupForceFastBillingScope(t *testing.T) {
	for _, tt := range []struct {
		name     string
		platform string
		account  string
		result   OpenAIForwardResult
		wantTier string
	}{
		{name: "OpenAI in composite group", platform: PlatformComposite, account: PlatformOpenAI, wantTier: "priority"},
		{name: "non-OpenAI account in composite", platform: PlatformComposite, account: PlatformGrok, wantTier: "default"},
		{name: "unsupported group", platform: PlatformAnthropic, account: PlatformOpenAI, wantTier: "default"},
		{name: "dedicated image endpoint", platform: PlatformOpenAI, account: PlatformOpenAI, result: OpenAIForwardResult{ImageEndpoint: true}, wantTier: "default"},
		{name: "video", platform: PlatformOpenAI, account: PlatformOpenAI, result: OpenAIForwardResult{VideoCount: 1}, wantTier: "default"},
		{name: "voice", platform: PlatformOpenAI, account: PlatformOpenAI, result: OpenAIForwardResult{AudioUsage: &AudioUsage{}}, wantTier: "default"},
		{name: "dedicated web search", platform: PlatformOpenAI, account: PlatformOpenAI, result: OpenAIForwardResult{WebSearchCalls: 1}, wantTier: "default"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requested := "priority"
			tt.result.ServiceTier = &requested
			tt.result.UpstreamResponseServiceTier = "default"
			applyOpenAIGroupServiceTierBilling(&Account{Platform: tt.account, Type: AccountTypeAPIKey},
				&Group{Platform: tt.platform, ForceOpenAIFastBilling: true}, &tt.result)
			require.Equal(t, tt.wantTier, optionalStringValue(tt.result.ServiceTier))
		})
	}
}
