package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"
)

const (
	DurableBalanceBatchMaxItems  = 64
	durableBalanceBatchQueueMax  = 128 // per phase, per process, for one reserved tenant
	durableBalanceBatchWindow    = time.Millisecond
	durableBalanceBatchQueueWait = 100 * time.Millisecond
	// Up to six 20 ms SQL lock attempts; the five sleeps total about
	// 93–140 ms outside SQL. All attempts share the caller's original limit.
	durableBalanceBatchMaxWalletRetries = 5
)

// Each item is still an individual 310 hold, with its own accounting identity.
// MaxPendingAgeSeconds applies only to requests enrolled in the usage journal.
type DurableBalanceBatchItem struct {
	ReservationID        string
	GatewayRequestID     string
	Amount               decimal.Decimal
	MaxPendingAgeSeconds int
}

type DurableBalanceBatchDecision uint8

const (
	DurableBalanceBatchInsufficient DurableBalanceBatchDecision = iota + 1
	DurableBalanceBatchAdmitted
	DurableBalanceBatchBusy
)

type DurableBalanceBatchStore interface {
	// Return (nil, ErrDurableBalanceWalletLockBusy) only for a known
	// pre-write miss, with no live transaction or connection held by the call.
	ReserveDurableBalanceBatch(context.Context, int64, decimal.Decimal, []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error)
	ReleaseDurableBalanceBatch(context.Context, int64, []string) error
}

type reservedBalanceBatchJob struct {
	ctx     context.Context
	hold    DurableBalanceBatchItem // zero value for read-only eligibility
	done    chan reservedBalanceBatchResult
	retried bool
	// The worker or the queue timeout may claim this item, never both.
	claimed atomic.Bool
}

type reservedBalanceBatchResult struct {
	allowed bool
	err     error
}

// One worker and two bounded queues for one explicitly reserved user. At most
// one SQL operation is outstanding on this lane per process. New eligibility
// traffic cannot use up the queue slots of requests already writing a hold.
type reservedBalanceBatchLane struct {
	service     *BillingCacheService
	store       DurableBalanceBatchStore
	userID      int64
	minimum     decimal.Decimal
	reads       chan *reservedBalanceBatchJob
	holds       chan *reservedBalanceBatchJob
	holdTickets atomic.Int64 // outstanding hold callers, including wallet backoff
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func newReservedBalanceBatchLane(svc *BillingCacheService, store DurableBalanceBatchStore, userID int64, queueDepth int) *reservedBalanceBatchLane {
	ctx, cancel := context.WithCancel(context.Background())
	depth := min(durableBalanceBatchQueueMax, max(1, queueDepth))
	return &reservedBalanceBatchLane{
		service: svc, store: store, userID: userID,
		minimum: decimal.NewFromFloat(svc.minimumBalanceReserve()).RoundCeil(UsageBillingMonetaryScale),
		reads:   make(chan *reservedBalanceBatchJob, depth), holds: make(chan *reservedBalanceBatchJob, depth),
		ctx: ctx, cancel: cancel,
	}
}

func (l *reservedBalanceBatchLane) start() { l.wg.Go(l.run) }

func (l *reservedBalanceBatchLane) stop() {
	l.cancel()
	l.wg.Wait()
}

func (l *reservedBalanceBatchLane) submit(ctx context.Context, hold DurableBalanceBatchItem) (bool, error) {
	if l == nil || l.ctx.Err() != nil {
		return false, ErrBillingServiceUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if hold.ReservationID == "" {
		return l.submitAttempt(ctx, l.reads, hold, false)
	}
	// Backoff does not create another unbounded queue: callers in it still
	// count against the original queued + executing hold population. The
	// lane itself can serve eligibility or coalesce fresh holds meanwhile.
	if !takeGatewayAdmissionSlot(&l.holdTickets, cap(l.holds)+DurableBalanceBatchMaxItems) {
		billingInflightCounters.batchQueueBusy.Add(1)
		return false, errDurableBalanceReservedQueue
	}
	defer l.holdTickets.Add(-1)
	allowed, err := l.submitAttempt(ctx, l.holds, hold, false)
	for retry, delay := 0, 3*time.Millisecond; err == ErrDurableBalanceWalletLockBusy && retry < durableBalanceBatchMaxWalletRetries; retry, delay = retry+1, delay*2 {
		// Only a known pre-write miss reaches here. No SQL connection or
		// worker is occupied while this request waits to rejoin the queue.
		if err := waitForDurableWalletHandoff(ctx, delay, delay/2); err != nil {
			return false, err
		}
		allowed, err = l.submitAttempt(ctx, l.holds, hold, true)
	}
	if err == ErrDurableBalanceWalletLockBusy {
		billingInflightCounters.batchHoldLockBusy.Add(1)
	}
	return allowed, err
}

func (l *reservedBalanceBatchLane) submitAttempt(ctx context.Context, q chan<- *reservedBalanceBatchJob, hold DurableBalanceBatchItem, retried bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if l.ctx.Err() != nil {
		return false, ErrBillingServiceUnavailable
	}
	job := &reservedBalanceBatchJob{ctx: ctx, hold: hold, done: make(chan reservedBalanceBatchResult), retried: retried}
	select {
	case q <- job:
	case <-ctx.Done():
		return false, ctx.Err()
	case <-l.ctx.Done():
		return false, ErrBillingServiceUnavailable
	default:
		billingInflightCounters.batchQueueBusy.Add(1)
		return false, errDurableBalanceReservedQueue
	}
	timer := time.NewTimer(durableBalanceBatchQueueWait)
	defer timer.Stop()
	waiting := timer.C
	for {
		select {
		case result := <-job.done:
			return result.allowed, result.err
		case <-ctx.Done():
			return false, ctx.Err()
		case <-l.ctx.Done():
			return false, ErrBillingServiceUnavailable
		case <-waiting:
			if job.claimed.CompareAndSwap(false, true) {
				billingInflightCounters.batchQueueBusy.Add(1)
				return false, errDurableBalanceReservedQueue
			}
			waiting = nil // already executing; retain the dependency deadline
		}
	}
}

func (l *reservedBalanceBatchLane) run() {
	var work [DurableBalanceBatchMaxItems]*reservedBalanceBatchJob
	for l.ctx.Err() == nil {
		var first *reservedBalanceBatchJob
		var q <-chan *reservedBalanceBatchJob
		select {
		case first = <-l.reads:
			q = l.reads
		case first = <-l.holds:
			q = l.holds
		case <-l.ctx.Done():
			return
		}
		collected := work[:1]
		collected[0] = first
		l.coalesce(&collected, q)
		if l.ctx.Err() != nil {
			return
		}
		live := collected[:0]
		for _, job := range collected {
			if job.ctx.Err() == nil && job.claimed.CompareAndSwap(false, true) {
				live = append(live, job)
			}
		}
		if len(live) > 0 {
			if q == l.reads {
				l.checkEligibility(live)
			} else {
				l.writeHolds(live)
			}
		}
		clear(collected)
	}
}

func (l *reservedBalanceBatchLane) coalesce(jobs *[]*reservedBalanceBatchJob, q <-chan *reservedBalanceBatchJob) {
	// Drain work already queued. Start a short timer only after catching up;
	// under sustained load a full batch incurs no coalescing timer delay.
	var timer *time.Timer
	var timeout <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for len(*jobs) < cap(*jobs) {
		select {
		case job := <-q:
			*jobs = append(*jobs, job)
			continue
		default:
		}
		if timer == nil {
			timer = time.NewTimer(durableBalanceBatchWindow)
			timeout = timer.C
		}
		select {
		case job := <-q:
			*jobs = append(*jobs, job)
		case <-timeout:
			return
		case <-l.ctx.Done():
			return
		}
	}
}

func (l *reservedBalanceBatchLane) checkEligibility(jobs []*reservedBalanceBatchJob) {
	billingInflightCounters.batchEligibilityGroups.Add(1)
	billingInflightCounters.batchEligibilityItems.Add(uint64(len(jobs)))
	// No per-request breaker permits. One failed dependency operation remains
	// one failure, and an entirely canceled cohort does not open the breaker.
	err := l.service.checkPrimaryBalanceEligibility(l.ctx, l.userID, func() error {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		for _, job := range jobs {
			if job.ctx.Err() == nil {
				return nil
			}
		}
		return context.Canceled
	})
	for _, job := range jobs {
		l.deliver(job, reservedBalanceBatchResult{allowed: err == nil, err: err})
	}
}

func (l *reservedBalanceBatchLane) writeHolds(jobs []*reservedBalanceBatchJob) {
	items := make([]DurableBalanceBatchItem, len(jobs))
	cutoff := time.Now().Add(inflightReservationReserveTimeout)
	var latest time.Time
	var retried bool
	for i, job := range jobs {
		items[i] = job.hold
		retried = retried || job.retried
		if deadline, ok := job.ctx.Deadline(); !ok || deadline.After(cutoff) {
			latest = cutoff
		} else if deadline.After(latest) {
			latest = deadline
		}
	}
	// A cohort can keep working for its remaining live members. No attempt
	// extends the latest original request deadline; deliver still checks
	// every member's deadline separately before handing off a grant.
	writeCtx, cancel := context.WithDeadline(l.ctx, latest)
	billingInflightCounters.batchHoldGroups.Add(1)
	billingInflightCounters.batchHoldItems.Add(uint64(len(jobs)))
	if retried {
		billingInflightCounters.batchWalletRetryAttempts.Add(1)
	}
	results, batchErr := l.store.ReserveDurableBalanceBatch(writeCtx, l.userID, l.minimum, items)
	cancel()
	if batchErr == nil && len(results) != len(jobs) {
		batchErr = errors.New("durable balance batch returned incomplete decisions")
	}
	if batchErr == ErrDurableBalanceWalletLockBusy && len(results) != 0 {
		batchErr = errors.New("wallet lock miss cannot return durable balance decisions")
	}
	if batchErr != nil && !errors.Is(batchErr, ErrBillingAdmissionBusy) {
		billingInflightCounters.batchHoldErrors.Add(1)
	}
	var abandoned []string
	var retryAdmitted uint64
	for i, job := range jobs {
		result := reservedBalanceBatchResult{err: batchErr}
		if batchErr == nil {
			switch results[i] {
			case DurableBalanceBatchAdmitted:
				result.allowed = true
				if job.retried {
					retryAdmitted++
				}
			case DurableBalanceBatchInsufficient:
			case DurableBalanceBatchBusy:
				billingInflightCounters.batchHoldBacklogBusy.Add(1)
				result.err = ErrDurableBalanceSettlementBacklog
			default:
				result.err = errors.New("invalid durable balance batch decision")
			}
		}
		if !l.deliver(job, result) && result.allowed {
			abandoned = append(abandoned, job.hold.ReservationID)
		}
	}
	if retryAdmitted != 0 {
		billingInflightCounters.batchWalletRetryAdmitted.Add(retryAdmitted)
	}
	l.releaseAbandoned(abandoned)
}

// The unbuffered delivery transfers ownership. A waiter that chose cancellation
// cannot also receive a grant, and the worker knows the request never dispatched.
func (l *reservedBalanceBatchLane) deliver(job *reservedBalanceBatchJob, result reservedBalanceBatchResult) bool {
	if job.ctx.Err() != nil || l.ctx.Err() != nil {
		return false
	}
	select {
	case job.done <- result:
		return true
	case <-job.ctx.Done():
		return false
	case <-l.ctx.Done():
		return false
	}
}

func (l *reservedBalanceBatchLane) releaseAbandoned(ids []string) {
	if len(ids) == 0 {
		return
	}
	releaseCtx, cancel := context.WithTimeout(context.Background(), inflightReservationReleaseTimeout)
	err := l.store.ReleaseDurableBalanceBatch(releaseCtx, l.userID, ids)
	cancel()
	if err != nil {
		n := billingInflightCounters.releaseErrors.Add(uint64(len(ids)))
		if n == uint64(len(ids)) || n%1000 < uint64(len(ids)) {
			slog.Warn("undelivered durable balance holds retained", "user_id", l.userID, "reservation_ids", ids, "error", err)
		}
		return
	}
	billingInflightCounters.batchAbandonedReleased.Add(uint64(len(ids)))
}
