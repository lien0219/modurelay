//go:build unit

package handler

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type openAIImagesSizeRoutingAccountRepo struct {
	openAIImagesFailoverAccountRepo
}

func (r openAIImagesSizeRoutingAccountRepo) ListModelAvailabilityCandidates(_ context.Context, _ *int64, platforms []string, _ bool) ([]service.Account, error) {
	var out []service.Account
	for _, platform := range platforms {
		out = append(out, r.accountsForPlatform(platform)...)
	}
	return out, nil
}

func newOpenAIImagesSizeRoutingTestHandler(t *testing.T, accounts []service.Account, upstream service.HTTPUpstream) *OpenAIGatewayHandler {
	t.Helper()
	cfg := &config.Config{RunMode: config.RunModeSimple}
	gatewayService := service.NewOpenAIGatewayService(
		openAIImagesSizeRoutingAccountRepo{openAIImagesFailoverAccountRepo{accounts: accounts}},
		nil, nil, nil, nil, nil, nil,
		cfg,
		nil, nil, nil, nil, nil,
		upstream,
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
	billingService := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billingService.Stop)
	handler := NewOpenAIGatewayHandler(
		gatewayService,
		service.NewConcurrencyService(nil),
		billingService,
		service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg),
		nil, nil, nil, nil,
		cfg,
	)
	handler.maxAccountSwitches = 10
	return handler
}

func serveOpenAIImagesSizeRoutingRequest(handler *OpenAIGatewayHandler, groupID int64, body string, platformOverride ...string) (*httptest.ResponseRecorder, *gin.Context) {
	platform := service.PlatformOpenAI
	if len(platformOverride) > 0 {
		platform = platformOverride[0]
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
		ID:      99,
		GroupID: &groupID,
		Group:   &service.Group{ID: groupID, Platform: platform, AllowImageGeneration: true},
		User:    &service.User{ID: 100},
	})
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 100, Concurrency: 0})
	handler.Images(c)
	return rec, c
}

func newOpenAIImagesSizeRoutingAccount(id int64, tiers ...any) service.Account {
	return service.Account{
		ID:          id,
		Name:        fmt.Sprintf("image-size-account-%d", id),
		Platform:    service.PlatformOpenAI,
		Type:        service.AccountTypeOAuth,
		Status:      service.StatusActive,
		Schedulable: true,
		Priority:    int(id),
		Credentials: map[string]any{"access_token": fmt.Sprintf("token-%d", id)},
		Extra:       map[string]any{service.AccountExtraOpenAIImageSizeTiers: tiers},
	}
}

func TestOpenAIGatewayHandlerImages_SizeTierMissingFromGroupReturns400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := &openAIImagesFailoverHTTPUpstream{}
	handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{
		newOpenAIImagesSizeRoutingAccount(1, "1K", "2K"),
	}, upstream)

	rec, c := serveOpenAIImagesSizeRoutingRequest(handler, 3140, `{"model":"gpt-image-2","prompt":"draw a cat","size":"3840x2160"}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid_request_error", gjson.GetBytes(rec.Body.Bytes(), "error.type").String())
	require.Contains(t, gjson.GetBytes(rec.Body.Bytes(), "error.message").String(), "4K")
	require.Empty(t, upstream.calls())
	reason, _ := c.Get(service.OpsClientBusinessLimitedReasonKey)
	require.Equal(t, service.OpsClientBusinessLimitedReasonLocalModelConfiguration, reason)
}

func TestOpenAIGatewayHandlerImages_SizeTierRoutesToAllowedAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := &openAIImagesFailoverHTTPUpstream{}
	handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{
		newOpenAIImagesSizeRoutingAccount(1, "1K", "2K"),
		newOpenAIImagesSizeRoutingAccount(2, "4K"),
		newOpenAIImagesSizeRoutingAccount(3, "4K"),
	}, upstream)

	rec, _ := serveOpenAIImagesSizeRoutingRequest(handler, 3141, `{"model":"gpt-image-1","prompt":"draw a cat","size":"2880x2880"}`)

	require.Equal(t, http.StatusBadGateway, rec.Code, "the stub upstream fails every attempt")
	require.Equal(t, []int64{2, 3}, upstream.calls(), "4K requests fail over only across 4K accounts")
}

func TestOpenAIGatewayHandlerImages_SizeTierDoesNotMisclassifyCompatiblePlatformCapacity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{service.PlatformKimi, service.PlatformZhipu, service.PlatformDeepseek, service.PlatformMiniMax, service.PlatformOpenCodeGo} {
		t.Run(platform, func(t *testing.T) {
			upstream := &openAIImagesFailoverHTTPUpstream{}
			handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{
				newOpenAIImagesSizeRoutingAccount(1, "1K", "2K"),
			}, upstream)

			rec, _ := serveOpenAIImagesSizeRoutingRequest(handler, 3144, `{"model":"gpt-image-2","prompt":"draw a cat","size":"3840x2160"}`, platform)

			require.Equal(t, http.StatusServiceUnavailable, rec.Code, "OpenAI size configuration must not change another platform's capacity error")
			require.NotContains(t, gjson.GetBytes(rec.Body.Bytes(), "error.message").String(), "4K")
			require.Empty(t, upstream.calls(), "a compatible request must not fall back to the OpenAI pool")
		})
	}
}

func TestOpenAIGatewayHandlerImages_SizeTierDoesNotFilterCompatiblePlatformAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{service.PlatformKimi, service.PlatformZhipu, service.PlatformDeepseek, service.PlatformMiniMax, service.PlatformOpenCodeGo} {
		t.Run(platform, func(t *testing.T) {
			account := newOpenAIImagesSizeRoutingAccount(2, "1K")
			account.Platform = platform
			account.Type = service.AccountTypeAPIKey
			account.Credentials = map[string]any{
				"api_key":       "test-key",
				"base_url":      "https://images.example.test/v1",
				"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"},
			}
			upstream := &openAIImagesFailoverHTTPUpstream{}
			handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{account}, upstream)

			serveOpenAIImagesSizeRoutingRequest(handler, 3145, `{"model":"gpt-image-2","prompt":"draw a cat","size":"3840x2160"}`, platform)

			require.NotEmpty(t, upstream.calls(), "OpenAI-only extra fields must not remove compatible provider capacity")
			for _, accountID := range upstream.calls() {
				require.Equal(t, account.ID, accountID)
			}
		})
	}
}

func serveOpenAIResponsesSizeRoutingRequest(handler *OpenAIGatewayHandler, groupID int64, body string) (*httptest.ResponseRecorder, *gin.Context) {
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
		ID:      99,
		GroupID: &groupID,
		Group:   &service.Group{ID: groupID, Platform: service.PlatformOpenAI, AllowImageGeneration: true},
		User:    &service.User{ID: 100},
	})
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 100, Concurrency: 0})
	handler.Responses(c)
	return rec, c
}

func TestOpenAIGatewayHandlerResponses_ImageToolSizeTierMissingFromGroupReturns400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := &openAIImagesFailoverHTTPUpstream{}
	handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{
		newOpenAIImagesSizeRoutingAccount(1, "1K", "2K"),
	}, upstream)

	rec, _ := serveOpenAIResponsesSizeRoutingRequest(handler, 3142, `{"model":"gpt-5.4","stream":false,"input":"draw a cat","tools":[{"type":"image_generation","size":"3840x2160"}]}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid_request_error", gjson.GetBytes(rec.Body.Bytes(), "error.type").String())
	require.Contains(t, gjson.GetBytes(rec.Body.Bytes(), "error.message").String(), "4K")
	require.Empty(t, upstream.calls())
}

func TestOpenAIGatewayHandlerResponses_TextRequestIgnoresImageSizeTiers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := &openAIImagesFailoverHTTPUpstream{}
	handler := newOpenAIImagesSizeRoutingTestHandler(t, []service.Account{
		newOpenAIImagesSizeRoutingAccount(1, "4K"),
	}, upstream)

	_, _ = serveOpenAIResponsesSizeRoutingRequest(handler, 3143, `{"model":"gpt-5.4","stream":false,"input":"hello","size":"1024x1024"}`)

	require.NotEmpty(t, upstream.calls())
	require.Equal(t, int64(1), upstream.calls()[0])
}

func TestOpenAIResponsesWebSocket_ImageSizeRouting(t *testing.T) {
	const textRequest = `{"type":"response.create","model":"gpt-5.4","stream":false,"input":"hello"}`
	const largeImageRequest = `{"type":"response.create","model":"gpt-5.4","stream":false,"input":"draw a cat","tools":[{"type":"image_generation","size":"3840x2160"}]}`
	const automaticImageRequest = `{"type":"response.create","model":"gpt-5.4","stream":false,"input":"draw a cat","tools":[{"type":"image_generation","size":"auto"}]}`
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeDedicated} {
		t.Run(mode, func(t *testing.T) {
			t.Run("first_turn_rejects_incompatible_tier", func(t *testing.T) {
				runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
					ingressMode: mode, accountImageSizeTiers: []string{"1K"},
					firstPayload: largeImageRequest, firstFrameCloseExpected: true,
					closeStatus: coderws.StatusTryAgainLater, closeReason: "no available account",
				})
			})
			t.Run("later_turn_rejects_incompatible_tier", func(t *testing.T) {
				runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
					ingressMode: mode, accountImageSizeTiers: []string{"1K"},
					firstPayload: textRequest, secondPayload: largeImageRequest, secondTurnCloseExpected: true,
					closeReason: "image size is not supported by this account",
				})
			})
			t.Run("compatible_tier_proceeds", func(t *testing.T) {
				got := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
					ingressMode: mode, accountImageSizeTiers: []string{"4K"},
					firstPayload: largeImageRequest, secondPayload: largeImageRequest,
				})
				require.Len(t, got.upstreamPayloads, 2)
			})
			t.Run("automatic_size_keeps_bound_account", func(t *testing.T) {
				got := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
					ingressMode: mode, accountImageSizeTiers: []string{"1K"},
					firstPayload: automaticImageRequest, secondPayload: automaticImageRequest,
				})
				require.Len(t, got.upstreamPayloads, 2)
			})
		})
	}
}
