// Package liveusage observes actual gateway work independently of admission
// limits. A request is counted only once it reaches an upstream operation.
package liveusage

import (
	"context"
	"sync"
	"sync/atomic"
)

// Counter is process-local and belongs to one site concurrency runtime.
// Its zero value is ready for use. Do not copy a Counter after first use.
type Counter struct{ active atomic.Int64 }

func (c *Counter) Count() int64 {
	if c == nil {
		return 0
	}
	return c.active.Load()
}

type contextKey struct{}
type scope struct {
	mu                      sync.Mutex
	counter                 *Counter
	active, closed, session bool
}

// WithRequest starts an inactive scope shared by all attempts of one request.
// Call the returned cleanup when downstream handling ends, including streaming.
// Cleanup is idempotent and authoritative: ingress cancellation can leave
// detached upstream work running to finish billing, so it must not release
// the count before the owning handler/work scope returns.
func WithRequest(ctx context.Context, counter *Counter) (context.Context, func()) {
	return withScope(ctx, counter, false)
}

// WithSession observes sequential WebSocket turns without counting idle sockets.
// Each turn starts at MarkActive and ends at FinishTurn; retries share the turn.
func WithSession(ctx context.Context, counter *Counter) (context.Context, func()) {
	return withScope(ctx, counter, true)
}

func withScope(ctx context.Context, counter *Counter, session bool) (context.Context, func()) {
	if counter == nil {
		return ctx, func() {}
	}
	s := &scope{counter: counter, session: session}
	ctx = context.WithValue(ctx, contextKey{}, s)
	return ctx, s.close
}

// MarkActive is called immediately before upstream dispatch, after gateway
// admission. Repeated calls (retries/fallback) do not add counts.
func MarkActive(ctx context.Context) {
	s, _ := ctx.Value(contextKey{}).(*scope)
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && !s.active && ctx.Err() == nil {
		s.active = true
		s.counter.active.Add(1)
	}
}

// FinishTurn releases a WebSocket turn only after its terminal response has
// reached the client. HTTP request scopes intentionally ignore this callback.
func FinishTurn(ctx context.Context) {
	s, _ := ctx.Value(contextKey{}).(*scope)
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session && s.active {
		s.active = false
		s.counter.active.Add(-1)
	}
}

func (s *scope) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.active {
		s.active = false
		s.counter.active.Add(-1)
	}
}
