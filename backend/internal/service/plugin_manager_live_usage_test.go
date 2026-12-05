package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	pluginv1 "github.com/Wei-Shaw/sub2api/pkg/pluginapi/v1"
	hcplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type liveUsagePluginClient struct {
	pluginv1.TransportPluginClient
	counter  *liveusage.Counter
	observed []int64
}

func (c *liveUsagePluginClient) Forward(context.Context, ...grpc.CallOption) (pluginv1.TransportPlugin_ForwardClient, error) {
	c.observed = append(c.observed, c.counter.Count())
	return nil, errors.New("test plugin transport unavailable")
}

func TestPluginManagerLiveUsageCountsSelectedRuntimeDispatchOnce(t *testing.T) {
	var counter liveusage.Counter
	ctx, finish := liveusage.WithRequest(t.Context(), &counter)
	defer finish()
	client := &liveUsagePluginClient{counter: &counter}
	runtime := &pluginRuntime{client: &hcplugin.Client{}, api: client}
	manager := &PluginManager{}
	manager.route.Store(&pluginRoute{pluginID: 1, rolloutPercent: 100, runtime: runtime})
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com/v1/responses", nil)
	require.NoError(t, err)
	for range 2 {
		_, handled, err := manager.RoundTripOpenAIOAuth(ctx, request, "", account)
		require.True(t, handled)
		require.Error(t, err)
	}
	require.Equal(t, []int64{1, 1}, client.observed, "plugin dispatch must share the same active request across attempts")
	require.EqualValues(t, 1, counter.Count())
	finish()
	require.Zero(t, counter.Count())
	require.Zero(t, runtime.inFlight.Load(), "plugin's own cleanup remains unchanged")
}

func TestPluginManagerLiveUsageSkipsUnavailableUnboundAndDrainingRoutes(t *testing.T) {
	for _, state := range []string{"unbound", "unavailable", "draining"} {
		t.Run(state, func(t *testing.T) {
			var counter liveusage.Counter
			ctx, finish := liveusage.WithRequest(t.Context(), &counter)
			defer finish()
			manager := &PluginManager{}
			if state != "unbound" {
				route := &pluginRoute{pluginID: 1, rolloutPercent: 100, unavailable: "test unavailable"}
				if state == "draining" {
					route.runtime = &pluginRuntime{client: &hcplugin.Client{}}
					route.runtime.draining.Store(true)
				}
				manager.route.Store(route)
			}
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com/v1/responses", nil)
			require.NoError(t, err)
			_, handled, err := manager.RoundTripOpenAIOAuth(ctx, request, "", &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth})
			if state == "unbound" {
				require.False(t, handled)
				require.NoError(t, err)
			} else {
				require.True(t, handled)
				require.Error(t, err)
			}
			require.Zero(t, counter.Count())
		})
	}
}
