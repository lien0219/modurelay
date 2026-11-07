//go:build unit

package handler

import (
	"context"
	"fmt"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestGroupWhitelistResponsesWebSocketRevocation(t *testing.T) {
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			keyRepo := newWSGroupPricingAPIKeyRepoStub(1)
			keys := newWSGroupPricingAPIKeyService(keyRepo)
			policies := &whitelistListPolicies{snapshot: &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
				wsGroupPricingGroupID: {Enabled: true, Members: map[int64]struct{}{keyRepo.apiKey.UserID: {}}},
			}}}
			whitelist := service.NewGroupWhitelistService(policies)
			require.NoError(t, whitelist.Refresh(context.Background()))
			keys.SetGroupWhitelistService(whitelist)
			runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
				firstPayload: wsGroupPricingFirst, secondPayload: wsGroupPricingSecond,
				ingressMode: mode, apiKeyService: keys, apiKeyCredential: wsGroupPricingKey,
				groupWhitelist: whitelist,
				afterFirstUpstreamRequest: func(*service.ChannelService) error {
					policies.snapshot = &service.GroupWhitelistSnapshot{Revision: 2, Groups: map[int64]service.GroupWhitelistPolicy{
						wsGroupPricingGroupID: {Enabled: true, Members: map[int64]struct{}{}},
					}}
					return whitelist.Refresh(context.Background())
				},
				secondTurnCloseExpected: true,
				closeStatus:             coderws.StatusPolicyViolation,
				closeReason:             service.ErrGroupWhitelistForbidden.Message,
			})
			require.Equal(t, 2, policies.loads, "turn admission must not reload whitelist members")
		})
	}
}

func TestGroupWhitelistResponsesWebSocketFirstFrameDenied(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		t.Run(fmt.Sprintf("unavailable=%t", unavailable), func(t *testing.T) {
			keyRepo := newWSGroupPricingAPIKeyRepoStub(1)
			keys := newWSGroupPricingAPIKeyService(keyRepo)
			policies := &whitelistListPolicies{snapshot: &service.GroupWhitelistSnapshot{Revision: 1, Groups: map[int64]service.GroupWhitelistPolicy{
				wsGroupPricingGroupID: {Enabled: true, Members: map[int64]struct{}{}},
			}}}
			whitelist := service.NewGroupWhitelistService(policies)
			status := coderws.StatusTryAgainLater
			reason := service.ErrGroupWhitelistUnavailable.Message
			if !unavailable {
				require.NoError(t, whitelist.Refresh(context.Background()))
				status = coderws.StatusPolicyViolation
				reason = service.ErrGroupWhitelistForbidden.Message
			}
			keys.SetGroupWhitelistService(whitelist)
			runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
				firstPayload:  wsGroupPricingFirst,
				apiKeyService: keys, apiKeyCredential: wsGroupPricingKey,
				groupWhitelist: whitelist, firstFrameCloseExpected: true,
				closeStatus: status, closeReason: reason,
			})
		})
	}
}

func TestGroupWhitelistWebSocketDenialsDoNotPenalizeAccount(t *testing.T) {
	for _, cause := range []error{service.ErrGroupWhitelistForbidden, service.ErrGroupWhitelistUnavailable} {
		t.Run(cause.Error(), func(t *testing.T) {
			require.False(t, shouldReportOpenAIWSProxyAccountFailure(cause))
			wrapped := fmt.Errorf("ingress: %w", service.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "authorization rejected", cause))
			require.False(t, shouldReportOpenAIWSProxyAccountFailure(wrapped))
		})
	}
}
