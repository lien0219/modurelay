//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const overloadEnvelope = `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`

func TestOverloadEvidenceMustBeComplete(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate": `{"type":"error","type":"message","error":{"type":"overloaded_error","message":"busy"}}`,
		"other_id":  strings.Replace(overloadEnvelope, `"error":`, `"request_id":"other","error":`, 1),
		"truncated": overloadEnvelope[:len(overloadEnvelope)-1],
		"extra":     overloadEnvelope + `{}`,
		"usage":     strings.Replace(overloadEnvelope, `"error":`, `"usage":{},"error":`, 1),
		"nested":    strings.Replace(overloadEnvelope, `"message":`, `"output_tokens":0,"message":`, 1),
		"text":      `Upstream service temporarily unavailable`,
		"generic":   strings.Replace(overloadEnvelope, "overloaded_error", "api_error", 1),
		"too_large": overloadEnvelope + strings.Repeat(" ", maxRejectionBytes),
	} {
		t.Run(name, func(t *testing.T) {
			h := &InflightReservation{}
			h.unknownAttempts.Store(1)
			reader := &overloadEvidenceBody{ReadCloser: io.NopCloser(strings.NewReader(body)), hold: h}
			output, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.Equal(t, body, string(output))
			require.EqualValues(t, 1, h.unknownAttempts.Load())
		})
	}
	for _, length := range []int64{-1, int64(len(overloadEnvelope)), int64(len(overloadEnvelope) + 1)} {
		h := &InflightReservation{}
		h.unknownAttempts.Store(2)
		reader := &overloadEvidenceBody{ReadCloser: io.NopCloser(strings.NewReader(overloadEnvelope)), hold: h, length: length}
		_, err := io.ReadAll(reader)
		require.NoError(t, err)
		_, err = io.ReadAll(reader)
		require.NoError(t, err)
		require.EqualValues(t, 2, h.unknownAttempts.Load()+h.confirmedRejections.Load())
		require.Equal(t, length <= int64(len(overloadEnvelope)), h.unknownAttempts.Load() == 1)
	}
}

func TestOverloadEvidenceCannotOverrideTransportOrOtherDispatch(t *testing.T) {
	cfg := &config.Config{}
	cfg.Billing.InflightReservation.TrustedAnthropicOverloadAccountIDs = []int64{8}
	for _, tc := range []struct {
		name                      string
		status                    int
		media, requestID          string
		prior, readFail, redirect bool
	}{
		{name: "gateway_error", status: 502, media: "application/json", requestID: "r"},
		{name: "timeout", status: 524, media: "application/json", requestID: "r"},
		{name: "stream", status: 503, media: "text/event-stream", requestID: "r"},
		{name: "missing_id", status: 503, media: "application/json"},
		{name: "redirect", status: 503, media: "application/json", requestID: "r", redirect: true},
		{name: "read_failure", status: 503, media: "application/json", requestID: "r", readFail: true},
		{name: "prior_transport_error", status: 503, media: "application/json", requestID: "r", prior: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hold := &InflightReservation{durable: struct{ DurableBalanceReservationStore }{}}
			hold.refs.Store(1)
			ctx := WithInflightReservation(t.Context(), hold)
			req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			acc := &Account{ID: 8, Platform: PlatformAnthropic}
			stub := &httpUpstreamStub{}
			gw := &GatewayService{cfg: cfg, httpUpstream: stub}
			if tc.prior {
				stub.err = context.DeadlineExceeded
				_, err := gw.doAnthropicInference(ctx, req, "", acc, nil)
				require.ErrorIs(t, err, context.DeadlineExceeded)
				stub.err = nil
			}
			body := io.Reader(strings.NewReader(overloadEnvelope))
			if tc.readFail {
				body = io.MultiReader(body, iotest.ErrReader(io.ErrUnexpectedEOF))
			}
			stub.resp = &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {tc.media}, "X-Request-Id": {tc.requestID}}, Body: io.NopCloser(body)}
			if tc.redirect {
				stub.resp.Request = &http.Request{Response: &http.Response{StatusCode: 307}}
			}
			resp, err := gw.doAnthropicInference(ctx, req, "", acc, nil)
			require.NoError(t, err)
			_, err = io.ReadAll(resp.Body)
			if tc.readFail {
				require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, resp.Body.Close())
			require.EqualValues(t, 1, hold.unknownAttempts.Load())
			hold.HandlerDone()
		})
	}
}

func TestBalanceDispatchAtProviderIO(t *testing.T) {
	for _, provider := range []string{"embeddings", "gemini_cache", "grok_search"} {
		t.Run(provider, func(t *testing.T) {
			hold := &InflightReservation{durable: struct{ DurableBalanceReservationStore }{}}
			ctx := WithInflightReservation(t.Context(), hold)
			stub := &httpUpstreamStub{err: errors.New("transport disconnected")}
			cfg := &config.Config{}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx)
			a := &Account{ID: 8, Type: AccountTypeAPIKey, Credentials: map[string]any{}}
			invoke := func() error {
				switch provider {
				case "embeddings":
					a.Platform = PlatformOpenAI
					_, err := (&OpenAIGatewayService{cfg: cfg, httpUpstream: stub}).ForwardEmbeddings(ctx, c, a, []byte(`{"model":"text-embedding-3-small","input":"hello"}`), "")
					return err
				case "gemini_cache":
					a.Platform = PlatformGemini
					_, err := (&GeminiCachedContentService{compat: &GeminiMessagesCompatService{cfg: cfg, httpUpstream: stub}}).doUpstream(ctx, a, http.MethodPost, "https://example.invalid", nil, time.Second)
					return err
				default:
					a.Platform = PlatformGrok
					_, err := (&GatewayService{cfg: cfg, httpUpstream: stub}).DoGrokNativeResponsesJSON(ctx, a, []byte(`{}`))
					return err
				}
			}
			require.Error(t, invoke())
			require.False(t, hold.dispatched.Load())
			a.Credentials["api_key"] = "test-fixture"
			err := invoke()
			require.Error(t, err)
			require.True(t, hold.dispatched.Load(), err.Error())
		})
	}
}

func TestVerifiedOverloadEndpointAcrossAccounts(t *testing.T) {
	cfg := &config.Config{}
	gw := &GatewayService{cfg: cfg}
	const endpoint = "https://provider.invalid/relay/v1/messages"
	req := httptest.NewRequest("POST", endpoint, nil)
	require.False(t, gw.trustsAnthropicRejection(req, 12))
	cfg.Billing.InflightReservation.TrustedAnthropicOverloadEndpoints = []string{endpoint}
	for _, id := range []int64{12, 13} {
		require.True(t, gw.trustsAnthropicRejection(req, id))
	}
	for _, other := range []string{"http://provider.invalid/relay/v1/messages", endpoint + "?other=1", "https://provider.invalid/v1/messages", "https://other.invalid/relay/v1/messages"} {
		require.False(t, gw.trustsAnthropicRejection(httptest.NewRequest("POST", other, nil), 12))
	}
	require.True(t, gw.trustsAnthropicRejection(httptest.NewRequest("POST", endpoint+"?beta=true", nil), 12))
	req.Host = "other.invalid"
	require.False(t, gw.trustsAnthropicRejection(req, 12))
}

func TestHoldProofCorrelatesAllRejections(t *testing.T) {
	hold := &InflightReservation{}
	hold.unknownAttempts.Store(2)
	for _, attempt := range []HoldProofAttempt{{55, "try-one"}, {56, "try-two"}} {
		body := &overloadEvidenceBody{ReadCloser: io.NopCloser(strings.NewReader(overloadEnvelope)), hold: hold, accountID: attempt.AccountID, requestID: attempt.RequestID}
		_, err := io.ReadAll(body)
		require.NoError(t, err)
	}
	require.Zero(t, hold.unknownAttempts.Load())
	require.Equal(t, []HoldProofAttempt{{55, "try-one"}, {56, "try-two"}}, hold.proofKeys.Attempts)
}

// Upstream 4xx/524 and an unsent local routing miss have different financial
// meanings. A diagnostic ID improves attribution, never proves non-consumption.
func TestAnthropicHoldFailedAttemptIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		upstream, wire int
		header, id     string
	}{
		{400, 400, "Request-Id", "same-400"}, {404, 502, "Request-Id", "same-404"},
		{524, 502, "X-Request-Id", "same-524"}, {400, 400, "", ""},
	} {
		t.Run(http.StatusText(tc.upstream)+tc.header, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			h := &InflightReservation{durable: struct{ DurableBalanceReservationStore }{}}
			h.refs.Store(1)
			ctx := WithInflightReservation(t.Context(), h)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil).WithContext(ctx)
			headers := http.Header{"Content-Type": {"application/json"}}
			if tc.header != "" {
				headers.Set(tc.header, tc.id)
			}
			stub := &httpUpstreamStub{resp: &http.Response{StatusCode: tc.upstream, Header: headers, Body: io.NopCloser(strings.NewReader(`{"type":"error","error":{"type":"invalid_request_error","message":"rejected"}}`))}}
			s := &GatewayService{cfg: &config.Config{}, httpUpstream: stub}
			acc := &Account{ID: 885, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
			resp, err := s.doAnthropicInference(ctx, c.Request, "", acc, nil)
			require.NoError(t, err)
			_, err = s.handleErrorResponse(ctx, resp, c, acc)
			require.Error(t, err)
			require.Equal(t, tc.wire, rec.Code)
			raw, ok := c.Get(OpsUpstreamErrorsKey)
			require.True(t, ok)
			attempts := raw.([]*OpsUpstreamErrorEvent)
			require.Len(t, attempts, 1)
			require.Equal(t, tc.id, attempts[0].UpstreamRequestID)
			h.ObserveHTTPReturn(rec.Code, attempts)
			require.EqualValues(t, 1, h.unknownAttempts.Load())
			require.Zero(t, h.confirmedRejections.Load())
			require.Equal(t, tc.id, h.terminal.Attempts[0].UpstreamID)
			require.Equal(t, tc.upstream, h.terminal.Attempts[0].Status)
			h.HandlerDone()
		})
	}
	a := &Account{Platform: PlatformAnthropic}
	require.Equal(t, "existing", gatewayAttemptRequestID(a, http.Header{"X-Request-Id": {"existing"}, "Request-Id": {"other"}}))
	require.Empty(t, gatewayAttemptRequestID(a, http.Header{"Request-Id": {"one", "two"}}))
	require.Empty(t, gatewayAttemptRequestID(a, http.Header{"Request-Id": {strings.Repeat("x", 129)}}))
	require.Empty(t, gatewayAttemptRequestID(&Account{Platform: PlatformOpenAI}, http.Header{"Request-Id": {"other"}}))
}
