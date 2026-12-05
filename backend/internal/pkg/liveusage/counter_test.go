package liveusage

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestRequestCountsOnlyActiveWorkOnceAcrossRetries(t *testing.T) {
	var counter Counter
	ctx, closeRequest := WithRequest(context.Background(), &counter)
	defer closeRequest()
	if got := counter.Count(); got != 0 {
		t.Fatalf("waiting count = %d", got)
	}
	for range 3 {
		MarkActive(ctx)
	}
	if got := counter.Count(); got != 1 {
		t.Fatalf("retry count = %d", got)
	}
	closeRequest()
	closeRequest()
	MarkActive(ctx)
	if got := counter.Count(); got != 0 {
		t.Fatalf("closed count = %d", got)
	}
}

func TestCancellationDoesNotReleaseDetachedUpstreamWork(t *testing.T) {
	var counter Counter
	parent, cancel := context.WithCancel(context.Background())
	ctx, closeRequest := WithRequest(parent, &counter)
	defer closeRequest()
	detached := context.WithoutCancel(ctx)
	MarkActive(ctx)
	cancel()
	// Give any asynchronous cancellation cleanup time to run: it must not
	// release the still-active upstream billing drain.
	time.Sleep(20 * time.Millisecond)
	if got := counter.Count(); got != 1 {
		t.Fatalf("detached upstream count after ingress cancellation = %d", got)
	}
	MarkActive(detached)
	closeRequest()
	MarkActive(detached)
	if got := counter.Count(); got != 0 {
		t.Fatalf("reactivated closed count = %d", got)
	}
}

func TestConcurrentActivationCloseAndCancelDoesNotLeak(t *testing.T) {
	var counter Counter
	for range 100 {
		parent, cancel := context.WithCancel(context.Background())
		ctx, closeRequest := WithRequest(parent, &counter)
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() { MarkActive(ctx); closeRequest(); cancel() })
		}
		wg.Wait()
		cancel()
	}
	if got := counter.Count(); got != 0 {
		t.Fatalf("racing count = %d", got)
	}
}

func TestSessionCountsTurnsAndExcludesIdle(t *testing.T) {
	var counter Counter
	ctx, closeSession := WithSession(context.Background(), &counter)
	defer closeSession()
	for range 3 {
		if got := counter.Count(); got != 0 {
			t.Fatalf("idle count = %d", got)
		}
		MarkActive(ctx)
		MarkActive(ctx)
		if got := counter.Count(); got != 1 {
			t.Fatalf("active turn count = %d", got)
		}
		FinishTurn(ctx)
		FinishTurn(ctx)
	}
	MarkActive(ctx)
	closeSession()
	MarkActive(ctx)
	if got := counter.Count(); got != 0 {
		t.Fatalf("closed session count = %d", got)
	}
}

func TestIndependentRequestsAndMissingCounter(t *testing.T) {
	var counter Counter
	a, closeA := WithRequest(context.Background(), &counter)
	b, closeB := WithRequest(context.Background(), &counter)
	defer closeA()
	defer closeB()
	MarkActive(a)
	MarkActive(b)
	if got := counter.Count(); got != 2 {
		t.Fatalf("independent count = %d", got)
	}
	ctx, closeNil := WithRequest(context.Background(), nil)
	MarkActive(ctx)
	FinishTurn(ctx)
	closeNil()
	var absent *Counter
	if absent.Count() != 0 {
		t.Fatal("nil counter should be zero")
	}
}

func TestCancelledBeforeUpstreamNeverActivates(t *testing.T) {
	var counter Counter
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	ctx, finish := WithRequest(parent, &counter)
	defer finish()
	MarkActive(ctx)
	if got := counter.Count(); got != 0 {
		t.Fatalf("already canceled count = %d", got)
	}
}

func TestTurnCallbackCannotReleaseHTTPStreamingRequest(t *testing.T) {
	var counter Counter
	ctx, finish := WithRequest(context.Background(), &counter)
	defer finish()
	MarkActive(ctx)
	FinishTurn(ctx)
	if got := counter.Count(); got != 1 {
		t.Fatalf("HTTP stream count = %d", got)
	}
}
