package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type liveUsageStagedWSConn struct{ *stagedPassthroughConn }

func (c *liveUsageStagedWSConn) WriteJSON(ctx context.Context, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.WriteFrame(ctx, coderws.MessageText, payload)
}

func TestResponsesWSLiveUsageCountsActiveTurnsOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{OpenAIWSIngressModePassthrough, OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			var counter liveusage.Counter
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx, finish := liveusage.WithSession(parent, &counter)
			defer finish()
			upstream := newStagedPassthroughConn()
			cfg := passthroughLifecycleConfig()
			cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds = 10
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 10
			svc := newPassthroughLifecycleService(cfg, upstream)
			account := passthroughLifecycleAccount()
			account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
			if mode == OpenAIWSIngressModeCtxPool {
				svc.openaiWSPool = newOpenAIWSConnPool(cfg)
				svc.openaiWSPool.setClientDialerForTest(&stagedPassthroughDialer{conn: &liveUsageStagedWSConn{upstream}})
			}
			server, _ := startPassthroughHookRecordingServer(t, ctx, svc, account, nil)
			defer server.Close()
			require.Zero(t, counter.Count())
			client := dialPassthroughLifecycleClient(t, server)
			defer func() { _ = client.CloseNow() }()
			requirePassthroughUpstreamWrite(t, upstream, time.Second)
			require.EqualValues(t, 1, counter.Count(), "first upstream turn active")
			upstream.Send(`{"type":"response.completed","response":{"id":"resp_live_1","model":"gpt-5.1","usage":{"input_tokens":1,"output_tokens":1}}}`)
			_, err := readPassthroughLifecycleFrame(t, client, time.Second)
			require.NoError(t, err)
			require.Eventually(t, func() bool { return counter.Count() == 0 }, time.Second, time.Millisecond, "idle connection is not active")
			require.NoError(t, client.Write(ctx, coderws.MessageBinary, []byte(`{"type":"response.create","model":"gpt-5.1","input":"second"}`)))
			requirePassthroughUpstreamWrite(t, upstream, time.Second)
			require.EqualValues(t, 1, counter.Count(), "second turn reactivates scope")
			cancel()
			// Production middleware finishes when the handler returns. Client
			// cancellation alone may leave a detached billing drain running.
			finish()
			require.Zero(t, counter.Count(), "handler cleanup releases canceled stream")
		})
	}
}

func TestResponsesWSPassthroughLiveUsageReleasesTerminalFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, event := range []string{"response.failed", "response.cancelled", "response.incomplete"} {
		t.Run(event, func(t *testing.T) {
			var counter liveusage.Counter
			ctx, finish := liveusage.WithSession(t.Context(), &counter)
			defer finish()
			upstream := newStagedPassthroughConn()
			server, _ := startPassthroughHookRecordingServer(t, ctx, newPassthroughLifecycleService(passthroughLifecycleConfig(), upstream), passthroughLifecycleAccount(), nil)
			defer server.Close()
			client := dialPassthroughLifecycleClient(t, server)
			defer func() { _ = client.CloseNow() }()
			requirePassthroughUpstreamWrite(t, upstream, time.Second)
			require.EqualValues(t, 1, counter.Count())
			upstream.Send(`{"type":"` + event + `","response":{"id":"resp_terminal","model":"gpt-5.1"}}`)
			_, err := readPassthroughLifecycleFrame(t, client, time.Second)
			require.NoError(t, err)
			require.Eventually(t, func() bool { return counter.Count() == 0 }, time.Second, time.Millisecond)
		})
	}
}
