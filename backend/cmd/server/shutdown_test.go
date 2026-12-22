package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/lifecycle"
	"github.com/Wei-Shaw/sub2api/internal/server/drain"
	"github.com/Wei-Shaw/sub2api/internal/server/graceful"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func startShutdownTestServer(t *testing.T, h http.Handler) (*http.Server, *lifecycle.Manager, string) {
	t.Helper()
	m := lifecycle.New()
	srv := &http.Server{Handler: m.Wrap(h), ReadHeaderTimeout: time.Second}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	served := make(chan struct{})
	go func() { defer close(served); _ = srv.Serve(ln) }()
	t.Cleanup(func() { m.ForceClose(); _ = srv.Close(); <-served })
	return srv, m, "http://" + ln.Addr().String()
}

func testShutdownOptions() shutdownOptions {
	return shutdownOptions{requestTimeout: time.Second, forceCloseTimeout: time.Second, cleanupTimeout: time.Second}
}

func TestShutdownDrainsSSEBeforeCleanup(t *testing.T) {
	release := make(chan struct{})
	srv, m, url := startShutdownTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: started\n\n")
		_ = http.NewResponseController(w).Flush()
		<-release
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	resp, err := http.Get(url + "/stream")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	opts := testShutdownOptions()
	opts.drainDelay = 100 * time.Millisecond
	cleaned := make(chan lifecycle.Snapshot, 1)
	done := make(chan error, 1)
	go func() {
		done <- shutdownServer(srv, func(context.Context) error { cleaned <- m.Snapshot(); return nil }, opts)
	}()
	require.Eventually(t, func() bool { return m.Snapshot().Draining }, time.Second, time.Millisecond)
	probe, err := http.Get(url + "/ready")
	require.NoError(t, err)
	require.Equal(t, http.StatusServiceUnavailable, probe.StatusCode)
	_, _ = io.Copy(io.Discard, probe.Body)
	_ = probe.Body.Close()
	live, err := http.Get(url + "/health")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, live.StatusCode)
	_, _ = io.Copy(io.Discard, live.Body)
	_ = live.Body.Close()
	select {
	case <-cleaned:
		t.Fatal("cleanup raced the active stream")
	default:
	}
	close(release)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), "[DONE]")
	require.NoError(t, <-done)
	require.Zero(t, (<-cleaned).ActiveHTTP)
}

func TestShutdownWaitsForWebSocketEvenAfterHTTPShutdownReturns(t *testing.T) {
	release := make(chan struct{})
	srv, m, url := startShutdownTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		_ = conn.Write(r.Context(), websocket.MessageText, []byte("started"))
		<-release
		_ = conn.Write(r.Context(), websocket.MessageText, []byte("[DONE]"))
		_ = conn.Close(websocket.StatusNormalClosure, "complete")
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http"), nil)
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()
	_, _, err = conn.Read(ctx)
	require.NoError(t, err)
	cleaned := make(chan lifecycle.Snapshot, 1)
	done := make(chan error, 1)
	go func() {
		done <- shutdownServer(srv, func(context.Context) error { cleaned <- m.Snapshot(); return nil }, testShutdownOptions())
	}()
	require.Eventually(t, func() bool { return m.Snapshot().Draining }, time.Second, time.Millisecond)
	select {
	case <-cleaned:
		t.Fatal("cleanup ignored live WebSocket")
	default:
	}
	close(release)
	_, body, err := conn.Read(ctx)
	require.NoError(t, err)
	require.Equal(t, "[DONE]", string(body))
	_, _, err = conn.Read(ctx)
	require.Equal(t, websocket.StatusNormalClosure, websocket.CloseStatus(err))
	require.NoError(t, <-done)
	require.Zero(t, (<-cleaned).ActiveWebSockets)
}

func TestShutdownDeadlineCancelsBeforeCleanup(t *testing.T) {
	entered := make(chan struct{})
	canceled := make(chan error, 1)
	srv, m, url := startShutdownTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		canceled <- context.Cause(r.Context())
	}))
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered
	opts := testShutdownOptions()
	opts.requestTimeout = 20 * time.Millisecond
	var remaining int
	err := shutdownServer(srv, func(context.Context) error { remaining = m.Snapshot().ActiveHTTP; return nil }, opts)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorIs(t, <-canceled, lifecycle.ErrForcedShutdown)
	require.Zero(t, remaining)
	<-clientDone
}

func TestShutdownDoesNotCloseDependenciesOfUncooperativeHandler(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	srv, _, url := startShutdownTestServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { close(entered); <-release }))
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered
	opts := testShutdownOptions()
	opts.requestTimeout = 20 * time.Millisecond
	opts.forceCloseTimeout = 20 * time.Millisecond
	called := false
	err := shutdownServer(srv, func(context.Context) error { called = true; return nil }, opts)
	close(release)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, called)
	<-clientDone
}

func TestShutdownDoesNotCloseDependenciesOfCanceledMetricsHandler(t *testing.T) {
	entered, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	srv, m, url := startShutdownTestServer(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(canceled)
		<-release // Simulate a DB/Redis operation still unwinding after cancel.
	}))
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, err := http.Get(url + "/metrics")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered
	require.Zero(t, m.Snapshot().ActiveHTTP, "metrics must remain outside business traffic counts")
	require.Equal(t, 1, m.Snapshot().ActiveObservability)
	opts := testShutdownOptions()
	opts.requestTimeout = 20 * time.Millisecond
	opts.forceCloseTimeout = 20 * time.Millisecond
	cleaned := false
	err := shutdownServer(srv, func(context.Context) error { cleaned = true; return nil }, opts)
	close(release)
	<-canceled
	<-clientDone
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, cleaned, "cleanup closed dependencies before the metrics handler returned")
}

func TestShutdownBoundsLegacyCleanup(t *testing.T) {
	srv, _, _ := startShutdownTestServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	release := make(chan struct{})
	defer close(release)
	opts := testShutdownOptions()
	opts.cleanupTimeout = 20 * time.Millisecond
	started := time.Now()
	err := shutdownServer(srv, func(context.Context) error { <-release; return nil }, opts)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(started), time.Second)
}

func TestShutdownReportsCleanupFailure(t *testing.T) {
	srv, _, _ := startShutdownTestServer(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	failure := errors.New("usage flush failed")
	require.ErrorIs(t, shutdownServer(srv, func(context.Context) error { return failure }, testShutdownOptions()), failure)
}

func TestShutdownOptionsUseConfiguredBudgets(t *testing.T) {
	opts := shutdownOptionsFromConfig(config.ServerConfig{DrainDelaySeconds: 7, ShutdownTimeoutSeconds: 600, ForceCloseTimeoutSeconds: 11, CleanupTimeoutSeconds: 35})
	require.Equal(t, 7*time.Second, opts.drainDelay)
	require.Equal(t, 600*time.Second, opts.requestTimeout)
	require.Equal(t, 11*time.Second, opts.forceCloseTimeout)
	require.Equal(t, 35*time.Second, opts.cleanupTimeout)
}

// A real loopback SSE connection verifies the production cleanup composition:
// the pool budget is not returned while the handler is still delivering bytes.
func TestGatewayAdmissionGrantReturnedOnlyAfterSSEDrains(t *testing.T) {
	store := &shutdownAdmissionStore{returned: make(chan struct{})}
	gate, err := service.NewGatewayAdmission(context.Background(), config.GatewayAdmissionConfig{Enabled: true,
		SiteRegularLimit: 2, InstanceRegularLimit: 2, RegularUserInstanceLimit: 1}, store, "shutdown-fixture")
	require.NoError(t, err)
	release := make(chan struct{})
	var finish sync.Once
	endStream := func() { finish.Do(func() { close(release) }) }
	defer endStream()
	srv, manager, url := startShutdownTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done, err := gate.Acquire(1, 0)
		if err != nil {
			http.Error(w, "admission failed", http.StatusServiceUnavailable)
			return
		}
		defer done()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: started\n\n")
		_ = http.NewResponseController(w).Flush()
		<-release
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(url + "/stream")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	cleaned := make(chan bool, 1)
	cleanup := cleanupWithGatewayAdmission(gate, func(context.Context) error {
		select {
		case <-store.returned:
			cleaned <- true
		default:
			cleaned <- false
		}
		return nil
	})
	finished := make(chan error, 1)
	go func() { finished <- shutdownServer(srv, cleanup, testShutdownOptions()) }()
	require.Eventually(t, func() bool { return manager.Snapshot().Draining }, time.Second, time.Millisecond)
	select {
	case <-store.returned:
		t.Fatal("grant returned while an SSE stream was live")
	default:
	}
	endStream()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), "[DONE]")
	require.NoError(t, <-finished)
	require.True(t, <-cleaned, "DB-dependent grant release runs before service dependency teardown")
}

type shutdownAdmissionStore struct{ returned chan struct{} }

func (*shutdownAdmissionStore) ClaimGatewayAdmission(context.Context, string, string, config.GatewayAdmissionConfig) error {
	return nil
}
func (s *shutdownAdmissionStore) ReleaseGatewayAdmission(context.Context, string) error {
	close(s.returned)
	return nil
}

type shutdownHarness struct {
	server      *http.Server
	url         string
	releaseSlow chan struct{}
	releaseWS   chan struct{}
	entered     chan string
}

func newShutdownHarness(t *testing.T) *shutdownHarness {
	t.Helper()
	gin.SetMode(gin.TestMode)

	h := &shutdownHarness{
		releaseSlow: make(chan struct{}),
		releaseWS:   make(chan struct{}),
		entered:     make(chan string, 4),
	}
	r := gin.New()
	r.Use(drain.TrackWebSocketSessions())
	r.GET("/fast", func(c *gin.Context) { c.String(http.StatusOK, "fast") })
	r.GET("/slow", func(c *gin.Context) {
		h.entered <- "slow"
		<-h.releaseSlow
		c.String(http.StatusOK, "slow")
	})
	r.GET("/ws", func(c *gin.Context) {
		conn, _, err := c.Writer.Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		h.entered <- "ws"
		<-h.releaseWS
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	h.server = &http.Server{Handler: r, ReadHeaderTimeout: 5 * time.Second}
	h.url = "http://" + ln.Addr().String()
	go func() { _ = h.server.Serve(ln) }()
	return h
}

func (h *shutdownHarness) get(path string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, h.url+path, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	return client.Do(req)
}

func (h *shutdownHarness) startWebSocket(t *testing.T) {
	t.Helper()
	conn, err := net.Dial("tcp", h.url[len("http://"):])
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	require.NoError(t, err)
	require.Equal(t, "ws", <-h.entered)
}

func TestShutdownServer_BlueGreenDrainWaitsForHTTPAndWebSocketAndStopsBackground(t *testing.T) {
	h := newShutdownHarness(t)
	slow := make(chan *http.Response, 1)
	go func() {
		resp, err := h.get("/slow")
		if err == nil {
			slow <- resp
		}
		close(slow)
	}()
	require.Equal(t, "slow", <-h.entered)
	h.startWebSocket(t)

	var bgStopped atomic.Bool
	preemptCh := make(chan struct{})
	forceCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = shutdownWorker(
			h.server,
			config.ServerConfig{ShutdownTimeoutSeconds: 5, GracefulReloadTimeoutSeconds: 30},
			graceful.ShutdownSignal{
				Mode:         graceful.ModeBlueGreenDrain,
				PreemptCh:    preemptCh,
				ForceAbortCh: forceCh,
			},
			func() { bgStopped.Store(true) },
			nil, // no application cleanup in this HTTP harness
		)
	}()

	require.Eventually(t, bgStopped.Load, time.Second, 10*time.Millisecond)
	require.True(t, drain.Draining())

	// Listener closes immediately on ModeBlueGreenDrain (green worker already serves).
	require.Eventually(t, func() bool {
		_, err := h.get("/fast")
		return err != nil
	}, time.Second, 10*time.Millisecond)

	// In-flight HTTP stream finishes.
	close(h.releaseSlow)
	got := <-slow
	require.NotNil(t, got)
	_ = got.Body.Close()
	require.Equal(t, http.StatusOK, got.StatusCode)

	// Still waiting for hijacked WebSocket session.
	select {
	case <-done:
		t.Fatal("blue-green drain returned while WebSocket session was still open")
	case <-time.After(200 * time.Millisecond):
	}

	close(h.releaseWS)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("blue-green drain did not finish after WebSocket session closed")
	}
}

func TestShutdownServer_BlueGreenDrainPreemptedByFullServiceStop(t *testing.T) {
	h := newShutdownHarness(t)
	h.startWebSocket(t)
	t.Cleanup(func() { close(h.releaseWS) })

	preemptCh := make(chan struct{})
	forceCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = shutdownWorker(
			h.server,
			config.ServerConfig{ShutdownTimeoutSeconds: 1, GracefulReloadTimeoutSeconds: 600},
			graceful.ShutdownSignal{
				Mode:         graceful.ModeBlueGreenDrain,
				PreemptCh:    preemptCh,
				ForceAbortCh: forceCh,
			},
			nil,
			nil, // no application cleanup in this HTTP harness
		)
	}()

	// Preempt the 10-minute drain with a 1-second full service stop.
	close(preemptCh)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("preempted blue-green drain must tighten timeout to ShutdownTimeoutSeconds")
	}
}

func TestShutdownServer_ServiceStopDrainsAndSecondSignalSkipsDrain(t *testing.T) {
	h := newShutdownHarness(t)
	forceCh := make(chan struct{})
	done := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(done)
		_ = shutdownWorker(
			h.server,
			config.ServerConfig{DrainDelaySeconds: 60, ShutdownTimeoutSeconds: 5},
			graceful.ShutdownSignal{
				Mode:         graceful.ModeServiceStop,
				PreemptCh:    forceCh,
				ForceAbortCh: forceCh,
			},
			nil,
			nil, // no application cleanup in this HTTP harness
		)
	}()

	// During the drain window, requests are still served.
	require.Eventually(t, drain.Draining, time.Second, 10*time.Millisecond)
	resp, err := h.get("/fast")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Second signal skips the 60s drain wait.
	close(forceCh)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("second signal must skip the drain wait")
	}
	require.Less(t, time.Since(start), 3*time.Second)
}

func TestShutdownServer_SlowBackgroundStopDoesNotBlockHTTPShutdown(t *testing.T) {
	h := newShutdownHarness(t)
	bgStarted := make(chan struct{})
	releaseBG := make(chan struct{})
	t.Cleanup(func() { close(releaseBG) })

	preemptCh := make(chan struct{})
	forceCh := make(chan struct{})
	done := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(done)
		_ = shutdownWorker(
			h.server,
			config.ServerConfig{ShutdownTimeoutSeconds: 5, GracefulReloadTimeoutSeconds: 30},
			graceful.ShutdownSignal{
				Mode:         graceful.ModeServiceStop,
				PreemptCh:    preemptCh,
				ForceAbortCh: forceCh,
			},
			func() {
				close(bgStarted)
				<-releaseBG
			},
			nil, // no application cleanup in this HTTP harness
		)
	}()

	select {
	case <-bgStarted:
	case <-time.After(time.Second):
		t.Fatal("onDrainStart was not invoked")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdownServer blocked on slow onDrainStart instead of shutting down HTTP server immediately")
	}
	require.Less(t, time.Since(start), time.Second)
}
