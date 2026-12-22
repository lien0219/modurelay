package service

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	adaptiveWalletRetryWindow  = 120 * time.Millisecond
	adaptiveHotGatherMinWrites = 6
	adaptiveHotGatherWindow    = 8 * time.Millisecond
)

// DurableAdaptiveBalanceBatchMaxItems bounds a single adaptive write or mixed turn. A
// reserved lane or an adaptive instance with only one worker keeps the smaller
// existing bound. This does not add any SQL permits or global queue credit.
const DurableAdaptiveBalanceBatchMaxItems = 128

// The existing primary business pool still limits how many wallet operations
// may run. Wallet writes stay serial. With spare capacity a preflight read
// can run on its own lane; it never authorizes dispatch in place of the hold.
type adaptiveBalanceBatch struct {
	*durableBalanceBatchExecutor
	queue          *tenantBatchQueue[*durableBalanceBatchJob]
	dispatch       *adaptiveDispatchGate
	readHeadroom   int // pending room kept for requests that already passed the balance read
	cancel         context.CancelFunc
	retryMu        sync.Mutex
	retryUsers     map[int64]int
	retryCount     int
	allowHotGather bool
	splitReadLane  bool
}

func newAdaptiveBalanceBatch(svc *BillingCacheService, store DurableBalanceBatchStore) *adaptiveBalanceBatch {
	ctx, cancel := context.WithCancel(context.Background())
	b := &adaptiveBalanceBatch{durableBalanceBatchExecutor: newDurableBalanceBatchExecutor(ctx, svc, store), cancel: cancel}
	workers := cap(svc.durableBalanceAdmission.slots)
	b.allowHotGather = workers > 1
	// One hot reader and writer cannot consume every slot. Small connection
	// pools keep the original single turn per wallet for peer isolation.
	b.splitReadLane = workers >= 3
	batchLimit := DurableBalanceBatchMaxItems
	if b.allowHotGather {
		batchLimit = DurableAdaptiveBalanceBatchMaxItems
	}
	depth := workers * durableBalanceBatchQueueMax
	readPending := adaptiveAdmissionPendingPerUser(depth)
	if svc.cfg.Gateway.Admission.AdaptiveUserSlotBatchEnabled {
		redisDepth := adaptiveUserSlotWorkers(svc.cfg.Redis.PoolSize) * userSlotBatchQueueMax
		b.dispatch = newAdaptiveDispatchGate(redisDepth, depth)
		b.dispatch.configure(svc.cfg, redisDepth, depth)
		if svc.cfg.ElasticDispatchEnabled() {
			readPending = elasticPendingPerUser(depth)
		}
	}
	// Keep capacity for holds without growing the shared process queue or
	// making the per-wallet SQL transaction larger. Reads remain FIFO.
	b.readHeadroom = min(DurableBalanceBatchMaxItems, readPending/4)
	limits := tenantBatchLimits{depth: depth, perUser: readPending + b.readHeadroom, batchSize: batchLimit}
	// One wallet takes one row regardless of pending readers. Drain the
	// already-ready read lane in one snapshot; never join later arrivals to
	// an in-flight result. Writes and mixed lanes retain their own hard cap.
	if b.splitReadLane && b.dispatch != nil {
		limits.readBatchSize = adaptiveAdmissionPendingPerUser(depth)
	}
	if reader, ok := svc.admissionRepo.(durableBalanceReadGroupStore); ok {
		b.queue = newGroupedTenantBatchQueue(workers, limits, DurableBalanceReadMaxUsers,
			readOnlyDurableBalanceTurn, func(turns []tenantBatchTurn[*durableBalanceBatchJob]) {
				if len(turns) == 1 {
					b.run(turns[0].tenant.user.id, turns[0].jobs)
					return
				}
				b.runReadGroup(reader, turns)
			})
	} else {
		b.queue = newTenantBatchQueue(workers, limits, b.run)
	}
	return b
}

func (b *adaptiveBalanceBatch) stop() {
	b.cancel()
	b.queue.close()
	b.queue.wait()
}

func (b *adaptiveBalanceBatch) submit(ctx context.Context, userID int64, item DurableBalanceBatchItem) (bool, error) {
	allowed, err := b.submitAttempt(ctx, userID, item, false)
	if item.ReservationID == "" || err != ErrDurableBalanceWalletLockBusy || allowed {
		return allowed, err
	}
	if !b.takeRetryTicket(userID) {
		billingInflightCounters.batchWalletRetryBudgetDenied.Add(1)
		return false, err
	}
	defer b.releaseRetryTicket(userID)

	// No SQL connection, admission permit or worker is held by the waiter.
	// It rejoins the same per-tenant ready queue and can coalesce with new
	// work. Only a proven miss before writing can reach another attempt.
	until := time.Now().Add(adaptiveWalletRetryWindow)
	for delay := 4 * time.Millisecond; delay <= 32*time.Millisecond && !allowed && err == ErrDurableBalanceWalletLockBusy; delay *= 2 {
		if time.Until(until) < delay || b.ctx.Err() != nil {
			break
		}
		if waitErr := waitForDurableWalletHandoff(ctx, delay, delay/2); waitErr != nil {
			return false, waitErr
		}
		if time.Now().After(until) {
			break
		}
		allowed, err = b.submitAttempt(ctx, userID, item, true)
	}
	return allowed, err
}

// Budget backoff callers independently from queued jobs, so retry never
// turns freed queue slots into unbounded sleeping requests for a hot wallet.
// Fixed pacing can cover two turns. Elastic pacing can submit three before
// the first retry wakes; cover the active window but keep peer headroom.
// Never change the process cap, retry count, deadline or pre-write proof.
func (b *adaptiveBalanceBatch) takeRetryTicket(userID int64) bool {
	process := cap(b.service.durableBalanceAdmission.slots) * DurableBalanceBatchMaxItems
	batch := b.queue.limits.batchSize
	target := 2 * batch
	if b.dispatch != nil && b.dispatch.control.target > 0 {
		target = max(target, int(b.dispatch.walletActive))
	}
	wallet := min(target, max(batch, process-DurableBalanceBatchMaxItems))
	b.retryMu.Lock()
	defer b.retryMu.Unlock()
	if b.retryCount >= process || b.retryUsers[userID] >= wallet {
		return false
	}
	if b.retryUsers == nil {
		b.retryUsers = make(map[int64]int)
	}
	b.retryCount++
	b.retryUsers[userID]++
	return true
}

func (b *adaptiveBalanceBatch) releaseRetryTicket(userID int64) {
	b.retryMu.Lock()
	defer b.retryMu.Unlock()
	b.retryCount--
	if b.retryUsers[userID] == 1 {
		delete(b.retryUsers, userID)
	} else {
		b.retryUsers[userID]--
	}
}

func (b *adaptiveBalanceBatch) submitAttempt(ctx context.Context, userID int64, item DurableBalanceBatchItem, retried bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if b.ctx.Err() != nil || userID <= 0 {
		return false, ErrBillingServiceUnavailable
	}
	queueWait := durableBalanceBatchQueueWait
	if state := adaptiveAdmissionFrom(ctx); state != nil {
		waits := state.gate.queueWaits()
		queueWait = waits.Eligibility
		if item.ReservationID != "" {
			queueWait = waits.Hold
		}
	}
	wait := startAdaptiveAdmissionWait(ctx, queueWait)
	if wait.duration(queueWait) == 0 {
		return false, rejectBalanceBatchQueueWait(errDurableBalanceAdaptiveQueue, item)
	}
	job := &durableBalanceBatchJob{ctx: ctx, hold: item, done: make(chan durableBalanceBatchResult), retried: retried, wait: wait}
	headroom, lane := 0, tenantBatchMain
	if item.ReservationID == "" {
		headroom = b.readHeadroom
		if b.splitReadLane {
			lane = tenantBatchReadOnly
		}
	}
	if !b.queue.submitWithHeadroom(userID, job, lane, headroom, headroom) {
		if b.ctx.Err() != nil {
			return false, ErrBillingServiceUnavailable
		}
		return false, rejectBalanceBatchQueueFull(errDurableBalanceAdaptiveQueue, item)
	}
	allowed, err := awaitDurableBalanceBatch(b.ctx, job, errDurableBalanceAdaptiveQueue)
	if err != nil && withdrawTenantJob(b.queue, userID, lane, job) {
		balanceBatchQueueCountersFor(item).withdrawn.Add(1)
	}
	return allowed, err
}

func (b *adaptiveBalanceBatch) run(userID int64, jobs []*durableBalanceBatchJob) {
	if b.ctx.Err() != nil {
		return
	}
	// A hot batch amortizes its wallet lock and synchronous commit over a
	// few more arrivals. The ordinary/read-only path never arms a timer.
	if b.allowHotGather && len(jobs) >= adaptiveHotGatherMinWrites && len(jobs) < b.queue.limits.batchSize {
		liveWrites := 0
		for _, job := range jobs {
			if job.hold.ReservationID != "" && job.ctx.Err() == nil && !job.claimed.Load() {
				liveWrites++
			}
		}
		if liveWrites >= adaptiveHotGatherMinWrites {
			jobs = b.queue.gatherHotTurn(b.ctx, userID, jobs, adaptiveHotGatherWindow)
			defer clear(jobs)
		}
	}
	var writers [DurableAdaptiveBalanceBatchMaxItems]*durableBalanceBatchJob
	reads, writes := jobs[:0], writers[:0]
	for _, job := range jobs {
		if !job.claimAdaptive() {
			continue
		}
		if job.hold.ReservationID == "" {
			reads = append(reads, job)
		} else {
			writes = append(writes, job)
		}
	}
	if len(reads)+len(writes) == 0 {
		return
	}

	var permit durableBalanceAdmissionPermit
	var err error
	if b.splitReadLane && len(writes) == 0 {
		// A primary eligibility read is only a precheck. The later hold
		// rechecks money and backlog under the same PG advisory lock as before.
		permit, err = b.service.durableBalanceAdmission.acquireReadGroup(b.ctx)
	} else {
		permit, err = b.service.acquireDurableBalanceAdmission(b.ctx, userID)
	}
	if err != nil {
		for _, job := range reads {
			b.deliver(job, durableBalanceBatchResult{err: err})
		}
		for _, job := range writes {
			b.deliver(job, durableBalanceBatchResult{err: err})
		}
		return
	}
	defer permit.release()
	writes = liveDurableBalanceBatch(writes)
	switch {
	case len(writes) == 0:
	case len(writes) == 1 && !writes[0].retried:
		b.writeSingle(userID, writes[0])
	default:
		// After a proven pre-write lock miss, let even a singleton join
		// the existing 20 ms database lock wait instead of repeatedly
		// polling the try-lock. Keep the same ID, deadline and retry cap.
		b.writeHolds(userID, writes)
	}
	if reads = liveDurableBalanceBatch(reads); len(reads) != 0 {
		b.checkEligibility(userID, reads)
	}
}

func liveDurableBalanceBatch(jobs []*durableBalanceBatchJob) []*durableBalanceBatchJob {
	live := jobs[:0]
	for _, job := range jobs {
		if job.ctx.Err() == nil {
			live = append(live, job)
		}
	}
	clear(jobs[len(live):])
	return live
}

func (b *adaptiveBalanceBatch) writeSingle(userID int64, job *durableBalanceBatchJob) {
	if b.ctx.Err() != nil || job.ctx.Err() != nil {
		return
	}
	// An isolated request keeps the existing single-item writer (including
	// resize-independent backlog checks); there is no coalescing timer.
	store, ok := b.service.admissionRepo.(DurableBalanceReservationStore)
	if !ok {
		b.deliver(job, durableBalanceBatchResult{err: ErrBillingServiceUnavailable})
		return
	}
	ctx, cancel := context.WithCancel(job.ctx)
	stop := context.AfterFunc(b.ctx, cancel)
	defer stop()
	defer cancel()
	item := job.hold
	started := time.Now()
	allowed, err := store.ReserveDurableBalance(ctx, userID, item.ReservationID, item.GatewayRequestID, item.Amount, b.minimum, false)
	b.dispatch.observe(dispatchWrite, started, err)
	if allowed && err != nil {
		// An inconsistent writer response is never a pre-write sentinel.
		err = errors.New("inconsistent adaptive wallet reservation result")
	}
	confirmed := allowed && err == nil
	if !b.deliver(job, durableBalanceBatchResult{allowed: confirmed, err: err}) && confirmed {
		b.releaseAbandoned(userID, []string{item.ReservationID})
	}
}
