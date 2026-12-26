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
	Model                string
	Route                string
	APIKeyID             int64
	ClientID             string
	ReservationID        string
	GatewayRequestID     string
	Amount               decimal.Decimal
	MaxPendingAgeSeconds int
}

func (i DurableBalanceBatchItem) proofKeys() HoldProofKeys {
	return HoldProofKeys{APIKeyID: i.APIKeyID, ClientID: i.ClientID}
}

type DurableBalanceBatchDecision uint8

const (
	DurableBalanceBatchInsufficient DurableBalanceBatchDecision = iota + 1
	DurableBalanceBatchAdmitted
	DurableBalanceBatchBusy
	DurableBalanceBatchReserved
)

type DurableBalanceBatchStore interface {
	// Return (nil, ErrDurableBalanceWalletLockBusy) only for a known
	// pre-write miss, with no live transaction or connection held by the call.
	ReserveDurableBalanceBatch(context.Context, int64, decimal.Decimal, []DurableBalanceBatchItem) ([]DurableBalanceBatchDecision, error)
	ReleaseDurableBalanceBatch(context.Context, int64, []string) error
}

type durableBalanceBatchJob struct {
	ctx     context.Context
	hold    DurableBalanceBatchItem // zero value for read-only eligibility
	done    chan durableBalanceBatchResult
	retried bool
	// The worker or the queue timeout may claim this item, never both.
	claimed atomic.Bool
	wait    adaptiveAdmissionWait
}

// Claim a live adaptive item before its queue budget elapses. Timing counts
// queued items that start work; timeout counters include refused items instead.
func (j *durableBalanceBatchJob) claimAdaptive() bool {
	if j.ctx.Err() != nil || !j.wait.claim(&j.claimed) {
		return false
	}
	phase := durableBalanceEligibilityQueue
	if j.hold.ReservationID != "" {
		phase = durableBalanceHoldQueue
	}
	ObserveDurableBalanceAdmission(phase, j.wait.waited)
	return true
}

type durableBalanceBatchResult struct {
	allowed bool
	err     error
}

// One worker and two bounded queues for one explicitly reserved user. At most
// one SQL operation is outstanding on this lane per process. New eligibility
// traffic cannot use up the queue slots of requests already writing a hold.
type reservedBalanceBatchLane struct {
	*durableBalanceBatchExecutor
	userID      int64
	reads       chan *durableBalanceBatchJob
	holds       chan *durableBalanceBatchJob
	holdTickets atomic.Int64 // outstanding hold callers, including wallet backoff
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func newReservedBalanceBatchLane(svc *BillingCacheService, store DurableBalanceBatchStore, userID int64, queueDepth int) *reservedBalanceBatchLane {
	ctx, cancel := context.WithCancel(context.Background())
	depth := min(durableBalanceBatchQueueMax, max(1, queueDepth))
	return &reservedBalanceBatchLane{
		durableBalanceBatchExecutor: newDurableBalanceBatchExecutor(ctx, svc, store), userID: userID,
		reads: make(chan *durableBalanceBatchJob, depth), holds: make(chan *durableBalanceBatchJob, depth),
		cancel: cancel,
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
		return false, rejectBalanceBatchQueueFull(errDurableBalanceReservedQueue, hold)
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

func (l *reservedBalanceBatchLane) submitAttempt(ctx context.Context, q chan<- *durableBalanceBatchJob, hold DurableBalanceBatchItem, retried bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if l.ctx.Err() != nil {
		return false, ErrBillingServiceUnavailable
	}
	job := &durableBalanceBatchJob{ctx: ctx, hold: hold, done: make(chan durableBalanceBatchResult), retried: retried}
	select {
	case q <- job:
	case <-ctx.Done():
		return false, ctx.Err()
	case <-l.ctx.Done():
		return false, ErrBillingServiceUnavailable
	default:
		return false, rejectBalanceBatchQueueFull(errDurableBalanceReservedQueue, hold)
	}
	return awaitDurableBalanceBatch(l.ctx, job, errDurableBalanceReservedQueue)
}

func awaitDurableBalanceBatch(lifecycle context.Context, job *durableBalanceBatchJob, busy durableBalanceBusyCause) (bool, error) {
	timer := time.NewTimer(job.wait.duration(durableBalanceBatchQueueWait))
	defer timer.Stop()
	waiting := timer.C
	for {
		select {
		case result := <-job.done:
			job.wait.charge()
			return result.allowed, result.err
		case <-job.ctx.Done():
			return false, job.ctx.Err()
		case <-lifecycle.Done():
			return false, ErrBillingServiceUnavailable
		case <-waiting:
			if job.claimed.CompareAndSwap(false, true) {
				return false, rejectBalanceBatchQueueWait(busy, job.hold)
			}
			waiting = nil // already executing; retain the dependency deadline
		}
	}
}

func (l *reservedBalanceBatchLane) run() {
	var work [DurableBalanceBatchMaxItems]*durableBalanceBatchJob
	for l.ctx.Err() == nil {
		var first *durableBalanceBatchJob
		var q <-chan *durableBalanceBatchJob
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
				l.checkEligibility(l.userID, live)
			} else {
				l.writeHolds(l.userID, live)
			}
		}
		clear(collected)
	}
}

func (l *reservedBalanceBatchLane) coalesce(jobs *[]*durableBalanceBatchJob, q <-chan *durableBalanceBatchJob) {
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

// Both schedulers use the same store calls and exact ownership transfer.
type durableBalanceBatchExecutor struct {
	ctx     context.Context
	service *BillingCacheService
	store   DurableBalanceBatchStore
	minimum decimal.Decimal
}

func newDurableBalanceBatchExecutor(ctx context.Context, svc *BillingCacheService, store DurableBalanceBatchStore) *durableBalanceBatchExecutor {
	return &durableBalanceBatchExecutor{ctx: ctx, service: svc, store: store,
		minimum: decimal.NewFromFloat(svc.minimumBalanceReserve()).RoundCeil(UsageBillingMonetaryScale)}
}

func (l *durableBalanceBatchExecutor) checkEligibility(userID int64, jobs []*durableBalanceBatchJob) {
	billingInflightCounters.batchEligibilityGroups.Add(1)
	billingInflightCounters.batchEligibilityItems.Add(uint64(len(jobs)))
	// No per-request breaker permits. One failed dependency operation remains
	// one failure, and an entirely canceled cohort does not open the breaker.
	started := time.Now()
	err := l.service.checkPrimaryBalanceEligibility(l.ctx, userID, func() error {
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
	l.service.observeDispatchSQL(dispatchRead, started, err)
	for _, job := range jobs {
		l.deliver(job, durableBalanceBatchResult{allowed: err == nil, err: err})
	}
}

func (l *durableBalanceBatchExecutor) writeHolds(userID int64, jobs []*durableBalanceBatchJob) {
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
	started := time.Now()
	results, batchErr := l.store.ReserveDurableBalanceBatch(writeCtx, userID, l.minimum, items)
	l.service.observeDispatchSQL(dispatchWrite, started, batchErr)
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
	var abandoned []DurableBalanceBatchItem
	var retryAdmitted uint64
	for i, job := range jobs {
		result := durableBalanceBatchResult{err: batchErr}
		if batchErr == nil {
			switch results[i] {
			case DurableBalanceBatchAdmitted:
				result.allowed = true
				if job.retried {
					retryAdmitted++
				}
			case DurableBalanceBatchInsufficient:
			case DurableBalanceBatchReserved:
				result.err = ErrBalanceReserved
			case DurableBalanceBatchBusy:
				billingInflightCounters.batchHoldBacklogBusy.Add(1)
				result.err = ErrDurableBalanceSettlementBacklog
			default:
				result.err = errors.New("invalid durable balance batch decision")
			}
		}
		if !l.deliver(job, result) && result.allowed {
			abandoned = append(abandoned, job.hold)
		}
	}
	if retryAdmitted != 0 {
		billingInflightCounters.batchWalletRetryAdmitted.Add(retryAdmitted)
	}
	l.releaseAbandoned(userID, abandoned)
}

// The unbuffered delivery transfers ownership. A waiter that chose cancellation
// cannot also receive a grant, and the worker knows the request never dispatched.
func (l *durableBalanceBatchExecutor) deliver(job *durableBalanceBatchJob, result durableBalanceBatchResult) bool {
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

func (l *durableBalanceBatchExecutor) releaseAbandoned(userID int64, items []DurableBalanceBatchItem) {
	if len(items) == 0 {
		return
	}
	ids := make([]string, len(items))
	keys := make([]HoldProofKeys, len(items))
	for i, item := range items {
		ids[i] = item.ReservationID
		keys[i] = item.proofKeys()
	}
	releaseCtx, cancel := context.WithTimeout(context.Background(), inflightReservationReleaseTimeout)
	var err error
	if l.service.recovery != nil {
		err = l.service.recovery.ReleaseProvenHolds(releaseCtx, userID, ids, "never_sent", keys...)
	} else {
		err = l.store.ReleaseDurableBalanceBatch(releaseCtx, userID, ids)
	}
	cancel()
	if errors.Is(err, ErrHoldRecoveryPaused) {
		return // persisted, not released; counted by the shared pending-proof gauge
	}
	if err != nil {
		n := billingInflightCounters.releaseErrors.Add(uint64(len(ids)))
		if n == uint64(len(ids)) || n%1000 < uint64(len(ids)) {
			slog.Warn("undelivered durable balance holds retained", "user_id", userID, "reservation_ids", ids, "error", err)
		}
		return
	}
	billingInflightCounters.batchAbandonedReleased.Add(uint64(len(ids)))
}
