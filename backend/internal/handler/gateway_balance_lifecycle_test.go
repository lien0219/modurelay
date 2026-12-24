//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	mw "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Exercise real handler, account retry, conversion and task handoff. Never infer
// a safe release from the client-facing HTTP status or the last attempt alone.
func TestAnthropicBalanceLifecycle(t *testing.T) {
	const (
		messages  = `{"model":"claude-opus-5-5","stream":false,"max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`
		invalid   = `{"model":"claude-haiku-5-5","max_tokens":1024,"messages":[{"role":"user","content":"hi"}],"thinking":{"type":"enabled"}}`
		responses = `{"model":"claude-opus-5-5","input":"hello"}`
		overload  = `{"type":"error","error":{"type":"overloaded_error","message":"Upstream service temporarily unavailable"}}`
		generic   = `{"type":"error","error":{"type":"api_error","message":"Upstream service temporarily unavailable"}}`
		success   = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`
	)
	for _, tc := range []struct {
		name, path, body                      string
		attempts                              []string
		status                                int
		release, trusted, cancel, passthrough bool
		switchAccounts                        bool
	}{
		{name: "local_messages", path: EndpointMessages, body: invalid, status: 400, release: true},
		{name: "local_responses", path: EndpointResponses, body: `{"model":"claude-haiku-5.5","input":"hello","thinking":{"type":"enabled"}}`, status: 400, release: true},
		{name: "local_chat", path: EndpointChatCompletions, body: invalid, status: 400, release: true},
		{name: "messages_overload", path: EndpointMessages, body: messages, attempts: []string{overload, overload}, status: 502, trusted: true, release: true},
		{name: "passthrough_overload", path: EndpointMessages, body: messages, attempts: []string{overload, overload}, status: 502, trusted: true, release: true, passthrough: true},
		{name: "responses_exhausted", path: EndpointResponses, body: responses, attempts: []string{overload, overload}, status: 503, trusted: true, release: true},
		{name: "unknown_then_rejected", path: EndpointMessages, body: messages, attempts: []string{generic, overload}, status: 502, trusted: true},
		{name: "untrusted_relay", path: EndpointResponses, body: responses, attempts: []string{overload, overload}, status: 503},
		{name: "client_disconnected", path: EndpointMessages, body: strings.Replace(messages, `"stream":false`, `"stream":true`, 1), attempts: []string{generic}, status: 499, trusted: true, cancel: true},
		{name: "two_accounts_confirmed", path: EndpointMessages, body: messages, attempts: []string{overload, overload}, status: 502, trusted: true, release: true, switchAccounts: true},
		{name: "two_accounts_mixed", path: EndpointMessages, body: messages, attempts: []string{generic, overload}, status: 502, trusted: true, switchAccounts: true},
		{name: "two_accounts_settled", path: EndpointMessages, body: messages, attempts: []string{overload, success}, status: 200, trusted: true, switchAccounts: true},
		{name: "retry_settled", path: EndpointMessages, body: messages, attempts: []string{overload, success}, status: 200, trusted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = 16
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, DefaultMaxTokens: 8192}
			if tc.trusted {
				cfg.Billing.InflightReservation.TrustedAnthropicOverloadAccountIDs = []int64{9301}
			}
			gid := int64(9300)
			group := &service.Group{ID: gid, Hydrated: true, Platform: service.PlatformAnthropic, Status: service.StatusActive, RateMultiplier: 1}
			account := &service.Account{
				ID: 9301, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 1,
				Credentials:   map[string]any{"api_key": "test-fixture"},
				Extra:         map[string]any{"anthropic_passthrough": tc.passthrough},
				AccountGroups: []service.AccountGroup{{AccountID: 9301, GroupID: gid}},
			}
			accounts := []*service.Account{account}
			if tc.switchAccounts {
				// Actual classic Messages transport adds ?beta=true to this endpoint.
				cfg.Billing.InflightReservation.TrustedAnthropicOverloadAccountIDs = nil
				cfg.Billing.InflightReservation.TrustedAnthropicOverloadEndpoints = []string{"https://api.anthropic.com/v1/messages"}
				accounts = append(accounts, &service.Account{ID: 9304, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 1, Priority: 2, Credentials: map[string]any{"api_key": "second-fixture"}, AccountGroups: []service.AccountGroup{{AccountID: 9304, GroupID: gid}}})
			}
			snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: accounts}, nil, nil, nil, nil)
			repo := &protectedWSTestBilling{}
			usageRepo := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 2)}
			bc := service.NewBillingCacheService(newHandlerInflightCache(5), repo, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(bc.Stop)
			clientCtx, cancel := context.WithCancel(t.Context())
			defer cancel()
			i := 0
			upstream := &stickyWritebackUpstream{responses: map[int64]func() *http.Response{account.ID: func() *http.Response {
				require.Less(t, i, len(tc.attempts))
				body := tc.attempts[i]
				i++
				status := 503
				if body == success {
					status = 200
				}
				if tc.cancel {
					cancel()
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"fake-req"}}}
			}}}
			if tc.switchAccounts {
				upstream.responses[9304] = upstream.responses[account.ID]
			}
			billing := service.NewBillingService(cfg, nil)
			gw := service.NewGatewayService(
				nil, &fakeGroupRepo{group: group}, usageRepo, repo, nil, nil, nil, nil, cfg,
				snapshot, nil, billing, service.NewRateLimitService(nil, nil, cfg, nil, nil), nil, nil, upstream,
				&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, service.NewModelPricingResolver(nil, billing), nil, nil, nil,
			)
			h := &GatewayHandler{
				gatewayService: gw, billingCacheService: bc, cfg: cfg, maxAccountSwitches: 1,
				concurrencyHelper: NewConcurrencyHelper(service.NewConcurrencyService(&fakeConcurrencyCache{}), SSEPingFormatClaude, 0),
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)).WithContext(clientCtx)
			c.Request.Header.Set("Content-Type", "application/json")
			key := &service.APIKey{ID: 9302, UserID: 9303, GroupID: &gid, Group: group, User: &service.User{ID: 9303, Balance: 5}}
			c.Set(string(mw.ContextKeyAPIKey), key)
			c.Set(string(mw.ContextKeyUser), mw.AuthSubject{UserID: 9303})
			switch tc.path {
			case EndpointMessages:
				h.Messages(c)
			case EndpointResponses:
				h.Responses(c)
			case EndpointChatCompletions:
				h.ChatCompletions(c)
			}
			c.Writer.WriteHeaderNow()
			repo.mu.Lock()
			defer repo.mu.Unlock()
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Equal(t, len(tc.attempts), i)
			if tc.switchAccounts {
				require.ElementsMatch(t, []int64{9301, 9304}, upstream.seen)
			}
			require.Len(t, repo.holdIDs, 1)
			if tc.release {
				require.Equal(t, repo.holdIDs, repo.unprovenReleases)
			} else {
				require.Empty(t, repo.unprovenReleases)
			}
			if tc.status == 200 {
				require.Equal(t, repo.holdIDs, repo.chargedIDs)
			} else {
				require.Empty(t, repo.chargedIDs)
			}
		})
	}
}
