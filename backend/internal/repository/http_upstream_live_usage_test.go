package repository

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPUpstreamLiveUsageIncludesUnlimitedAndRetries(t *testing.T) {
	var counter liveusage.Counter
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.EqualValues(t, 1, counter.Count(), "count must start before upstream receives work")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: hello\n\n"))
	}))
	defer server.Close()
	ctx, finish := liveusage.WithRequest(t.Context(), &counter)
	defer finish()
	upstream := NewHTTPUpstream(nil)
	for _, accountID := range []int64{1, 2, 2} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, nil)
		require.NoError(t, err)
		resp, err := upstream.Do(req, "", accountID, 0)
		require.NoError(t, err)
		require.EqualValues(t, 1, counter.Count(), "stream stays active through its body")
		require.NoError(t, resp.Body.Close())
		require.EqualValues(t, 1, counter.Count(), "retry shares the request scope")
	}
	finish()
	require.Zero(t, counter.Count())
}

func TestHTTPUpstreamLiveUsageRetainsDetachedStreamAfterIngressCancel(t *testing.T) {
	var counter liveusage.Counter
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: hello\n\n"))
		assert.NoError(t, http.NewResponseController(w).Flush())
		<-release
	}))
	defer server.Close()
	defer close(release)
	ingress, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx, finish := liveusage.WithRequest(ingress, &counter)
	defer finish()
	req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, server.URL, nil)
	require.NoError(t, err)
	resp, err := NewHTTPUpstream(nil).Do(req, "", 1, 0)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	cancel()
	time.Sleep(20 * time.Millisecond)
	require.EqualValues(t, 1, counter.Count(), "detached upstream stream remains active after ingress cancellation")
	finish()
	require.Zero(t, counter.Count())
	liveusage.MarkActive(req.Context())
	require.Zero(t, counter.Count(), "late work cannot reactivate a completed handler scope")
}

func TestHTTPUpstreamLiveUsageDoesNotCountRejectedDestination(t *testing.T) {
	var counter liveusage.Counter
	ctx, finish := liveusage.WithRequest(t.Context(), &counter)
	defer finish()
	req, err := http.NewRequestWithContext(service.WithHTTPUpstreamPublicHostsOnly(ctx), http.MethodPost, "http://127.0.0.1:1", nil)
	require.NoError(t, err)
	resp, err := NewHTTPUpstream(nil).Do(req, "", 1, 0)
	require.Error(t, err)
	require.Nil(t, resp)
	require.Zero(t, counter.Count(), "security validation must precede activation")
}
