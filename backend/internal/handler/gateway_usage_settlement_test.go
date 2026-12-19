package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type handlerJournalStore struct {
	service.UsageBillingBatchRepository
	events chan service.DurableUsageEvent
	reject bool
}

func (r handlerJournalStore) EnqueueDurableUsageBatch(_ context.Context, events []service.DurableUsageEvent) ([]error, error) {
	out := make([]error, len(events))
	for i, e := range events {
		out[i] = e.Validate()
		if out[i] == nil {
			r.events <- e
			if r.reject {
				out[i] = service.ErrInvalidDurableUsageEvent
			}
		}
	}
	return out, nil
}
func (handlerJournalStore) SettleDurableUsageBatch(context.Context, int) (service.DurableUsageBatchResult, error) {
	return service.DurableUsageBatchResult{}, nil
}
func (handlerJournalStore) OldestPendingDurableUsageSeconds(context.Context) (float64, error) {
	return 0, nil
}

func TestDurableUsageSettlementHandlerCapturesBeforeReturning(t *testing.T) {
	cfg := &config.Config{}
	cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, FailClosedOnUnpriced: true}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, Workers: 1, BatchSize: 64, MaxInFlight: 16, MaxInFlightPerUser: 4, MaxPendingAgeSeconds: 60}
	primary := &protectedWSTestBilling{}
	billing := service.NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	workers, err := service.ProvideUsageBillingLaneCombiner(handlerJournalStore{}, cfg, billing, primary, nil, nil)
	require.NoError(t, err)
	t.Cleanup(workers.Stop)
	key := &service.APIKey{ID: 15, User: &service.User{ID: 42}}
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	var enrolled context.Context
	var done func()
	require.Eventually(t, func() bool {
		var err error
		enrolled, done, err = billing.AdmitDurableUsage(parent, key)
		return err == nil
	}, 2*time.Second, 5*time.Millisecond)
	defer done()
	hold, err := billing.ReserveInflight(enrolled, key.User, nil, nil, .1)
	require.NoError(t, err)
	defer hold.HandlerDone()
	enrolled = service.WithInflightReservation(enrolled, hold)
	cancel()
	// A pool configured to drop should still not own the ready journal job.
	cfg.Gateway.UsageRecord.OverflowPolicy = config.UsageRecordOverflowPolicyDrop
	pool := service.NewUsageRecordWorkerPool(cfg)
	t.Cleanup(pool.Stop)
	h := &OpenAIGatewayHandler{usageRecordWorkerPool: pool}
	observed := false
	h.submitUsageRecordTask(enrolled, func(ctx context.Context) {
		observed = service.DurableUsageCaptureRequested(ctx) && ctx.Err() == nil
	})
	require.True(t, observed, "durability handoff must run before handler returns despite caller cancellation")
	require.Zero(t, pool.Stats().SubmittedTasks, "capture must not enter the volatile pool")
}

type journalTextFixtureUpstream struct{}

func (journalTextFixtureUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	body := `{"id":"rsp_fixture","object":"response","model":"gpt-5.4","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":2,"output_tokens":1}}`
	if strings.HasSuffix(req.URL.Path, "chat/completions") {
		body = `{"id":"chat_fixture","object":"chat.completion","model":"gpt-5.4","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`
	}
	contentType := "application/json"
	if req.Body != nil {
		payload, _ := io.ReadAll(req.Body)
		if gjson.GetBytes(payload, "stream").Bool() && strings.HasSuffix(req.URL.Path, "/responses") {
			// The Chat compatibility path requests upstream SSE even for a
			// buffered downstream completion.
			body = "data: {\"type\":\"response.created\",\"response\":" + body + "}\n\n" +
				`data: {"type":"response.output_text.delta","delta":"ok","output_index":0,"content_index":0,"item_id":"msg_fixture"}` + "\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":" + body + "}\n\n"
			contentType = "text/event-stream"
		}
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}
func (u journalTextFixtureUpstream) DoWithTLS(req *http.Request, proxy string, accountID int64, maxConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, accountID, maxConcurrency)
}

func TestDurableUsageSettlementOpenAIHTTPTextPaths(t *testing.T) {
	for _, test := range []struct {
		endpoint, name string
		stream, reject bool
	}{
		{EndpointResponses, "buffered_responses", false, false},
		{EndpointChatCompletions, "buffered_chat", false, false},
		{EndpointResponses, "stream_responses", true, false},
		{EndpointResponses, "rejected_stream_responses", true, true},
		{EndpointChatCompletions, "stream_chat", true, false},
		{EndpointChatCompletions, "rejected_stream_chat", true, true},
	} {
		endpoint := test.endpoint
		t.Run(test.name, func(t *testing.T) {
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cfg.Default.RateMultiplier = 1
			cfg.Database.MaxOpenConns = 16
			cfg.Billing.InflightReservation = config.InflightReservationConfig{Enabled: true, EnforceBalanceLimitOnFirstReservation: true, FailClosedOnUnpriced: true}
			cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, Workers: 1, BatchSize: 32, MaxInFlight: 16, MaxInFlightPerUser: 4, MaxPendingAgeSeconds: 60}
			primary := &protectedWSTestBilling{}
			billing := service.NewBillingCacheService(nil, primary, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			journal := handlerJournalStore{events: make(chan service.DurableUsageEvent, 2), reject: test.reject}
			billingRepo, err := service.ProvideUsageBillingLaneCombiner(journal, cfg, billing, primary, nil, nil)
			require.NoError(t, err)
			t.Cleanup(billingRepo.Stop)
			groupID := int64(1)
			accountRepo := &openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{{ID: 60, Name: "fixture", Platform: service.PlatformOpenAI,
				Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Priority: 1,
				Credentials: map[string]any{"api_key": "fixture-local-only", "base_url": "https://api.example.test"}, Extra: map[string]any{"openai_passthrough": true}}}}
			gateway := service.NewOpenAIGatewayService(accountRepo, nil, primary, primary, nil, nil, nil, cfg, nil, nil,
				service.NewBillingService(cfg, nil), nil, billing, journalTextFixtureUpstream{}, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billing,
				service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
			user := &service.User{ID: 42, Status: service.StatusActive}
			key := &service.APIKey{ID: 15, User: user, GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: 1}}
			require.Eventually(t, func() bool {
				_, done, err := billing.AdmitDurableUsage(context.Background(), key)
				if err == nil {
					done()
					return true
				}
				return false
			}, 2*time.Second, 5*time.Millisecond)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := `{"model":"gpt-5.4","input":"fixture","stream":false}`
			if endpoint == EndpointChatCompletions {
				body = `{"model":"gpt-5.4","messages":[{"role":"user","content":"fixture"}],"stream":false}`
			}
			if test.stream {
				body = strings.Replace(body, `"stream":false`, `"stream":true`, 1)
			}
			c.Request = httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
			c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.RequestID, "fixture-request"))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), key)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: user.ID})
			if endpoint == EndpointChatCompletions {
				h.ChatCompletions(c)
			} else {
				h.Responses(c)
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			if test.stream {
				text := rec.Body.String()
				terminal, failure := `"type":"response.completed"`, "event: response.failed"
				if endpoint == EndpointChatCompletions {
					terminal, failure = `data: [DONE]`, "event: error"
				}
				if test.reject {
					require.NotContains(t, text, terminal, "an unconfirmed append must not report stream success")
					require.NotContains(t, text, `"finish_reason":"stop"`)
					require.Contains(t, text, failure)
					require.Contains(t, text, "billing_settlement_unconfirmed")
				} else {
					require.Contains(t, text, terminal)
					require.NotContains(t, text, failure)
				}
			}
			select {
			case event := <-journal.events:
				require.EqualValues(t, 42, event.Command.UserID)
				require.Equal(t, 2, event.Usage.InputTokens)
				require.Equal(t, 1, event.Usage.OutputTokens)
				require.Positive(t, event.Command.BalanceCost)
			default:
				t.Fatal("handler returned before priced usage entered the durable path")
			}
			primary.mu.Lock()
			defer primary.mu.Unlock()
			require.Empty(t, primary.chargedIDs, "the inline capture did not also debit via the legacy path")
		})
	}
}
