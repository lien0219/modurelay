package service

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"
)

const (
	UserSlotBatchMaxItems         = 64
	userSlotBatchQueueMax         = 128 // each phase, one reserved tenant per process
	userSlotBatchWindow           = time.Millisecond
	userSlotBatchQueueWait        = 50 * time.Millisecond
	userSlotBatchOperationTimeout = 2 * time.Second
	userSlotBatchReleaseWait      = 5 * time.Second
)

var ErrUserSlotBatchBusy = errors.New("user slot batch admission busy")
var errUserSlotBatchStopped = errors.New("user slot batch worker stopped")

type UserSlotBatchRequest struct {
	RequestID string
	Limit     int
}

// Implementations must share the same keys and concurrency decisions as
// individual user slot operations. Batched calls don't grant local credits.
type UserSlotBatchCache interface {
	AcquireUserSlots(context.Context, int64, []UserSlotBatchRequest) ([]bool, error)
	ReleaseUserSlots(context.Context, int64, []string) error
}

type userSlotBatchAcquire struct {
	ctx     context.Context
	request UserSlotBatchRequest
	claimed atomic.Bool
	wait    adaptiveAdmissionWait
	reply   chan userSlotBatchReply // unbuffered ownership handoff
}

type userSlotBatchReply struct {
	acquired bool
	err      error
}

type userSlotBatchRelease struct {
	id   string
	done chan struct{} // completion of the one release attempt, even if unconfirmed
}

// The gateway grant already bounds how many handlers can wait to release.
// Separate queues allow completed work to return slots even during ingress
// saturation. Only one Redis operation is active on this lane per process.
type reservedUserSlotBatch struct {
	*userSlotBatchExecutor
	userID   int64
	acquires chan *userSlotBatchAcquire
	releases chan userSlotBatchRelease
	cancel   context.CancelFunc
	done     chan struct{}
}

func newReservedUserSlotBatch(store UserSlotBatchCache, userID int64, capacity int) *reservedUserSlotBatch {
	ctx, cancel := context.WithCancel(context.Background())
	depth := min(userSlotBatchQueueMax, max(1, capacity))
	return &reservedUserSlotBatch{
		userSlotBatchExecutor: &userSlotBatchExecutor{store: store, ctx: ctx},
		userID:                userID, acquires: make(chan *userSlotBatchAcquire, depth),
		releases: make(chan userSlotBatchRelease, depth), cancel: cancel, done: make(chan struct{}),
	}
}

func (b *reservedUserSlotBatch) stop() {
	b.cancel()
	<-b.done
}

func (b *reservedUserSlotBatch) acquire(ctx context.Context, request UserSlotBatchRequest) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if b.ctx.Err() != nil {
		return false, errUserSlotBatchStopped
	}
	job := &userSlotBatchAcquire{ctx: ctx, request: request, reply: make(chan userSlotBatchReply)}
	select {
	case b.acquires <- job:
	case <-ctx.Done():
		return false, ctx.Err()
	case <-b.ctx.Done():
		return false, errUserSlotBatchStopped
	default:
		return false, rejectUserSlotQueueFull()
	}
	return awaitUserSlotBatchAcquire(b.ctx, job, func() { b.release(request.RequestID) })
}

func awaitUserSlotBatchAcquire(lifecycle context.Context, job *userSlotBatchAcquire, release func()) (bool, error) {
	ctx := job.ctx
	timer := time.NewTimer(job.wait.duration(userSlotBatchQueueWait))
	defer timer.Stop()
	waiting := timer.C
	for {
		select {
		case reply := <-job.reply:
			if reply.acquired && ctx.Err() != nil {
				// The caller won the handoff just as cancellation arrived.
				// Only it may release this exact, positively acknowledged ID.
				release()
				return false, ctx.Err()
			}
			if reply.acquired {
				job.wait.charge()
			}
			return reply.acquired, reply.err
		case <-ctx.Done():
			return false, ctx.Err()
		case <-lifecycle.Done():
			return false, errUserSlotBatchStopped
		case <-waiting:
			if job.claimed.CompareAndSwap(false, true) {
				return false, rejectUserSlotQueueWait()
			}
			waiting = nil // already started; Redis has a separate operation budget
		}
	}
}

func (b *reservedUserSlotBatch) release(id string) {
	if b.ctx.Err() != nil {
		b.noteReleaseFailure(1, errUserSlotBatchStopped)
		return
	}
	timer := time.NewTimer(userSlotBatchReleaseWait)
	defer timer.Stop()
	job := userSlotBatchRelease{id: id, done: make(chan struct{})}
	select {
	case b.releases <- job:
	case <-timer.C:
		b.noteReleaseFailure(1, context.DeadlineExceeded)
		return
	case <-b.ctx.Done():
		b.noteReleaseFailure(1, errUserSlotBatchStopped)
		return
	}
	// Already queued removals remain safe after the caller's wait ends. The
	// normal worker or shutdown flush will still attempt the exact ZREM.
	select {
	case <-job.done:
	case <-timer.C:
		userSlotBatchCounters.releaseWaitTimeouts.Add(1)
	case <-b.ctx.Done():
	}
}

func (b *reservedUserSlotBatch) run() {
	defer close(b.done)
	defer b.flushReleases()
	for b.ctx.Err() == nil {
		select {
		case job := <-b.acquires:
			b.acquireBatch(b.userID, collectUserSlotBatch(b.ctx, b.acquires, job), nil)
		case job := <-b.releases:
			b.releaseBatch(collectUserSlotBatch(b.ctx, b.releases, job))
		case <-b.ctx.Done():
			return
		}
	}
}

func collectUserSlotBatch[T any](ctx context.Context, q <-chan T, first T) []T {
	batch := make([]T, 1, UserSlotBatchMaxItems)
	batch[0] = first
	var timer *time.Timer
	var window <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for len(batch) < cap(batch) {
		select {
		case job := <-q:
			batch = append(batch, job)
			continue
		default:
		}
		if timer == nil {
			timer = time.NewTimer(userSlotBatchWindow)
			window = timer.C
		}
		select {
		case job := <-q:
			batch = append(batch, job)
		case <-window:
			return batch
		case <-ctx.Done():
			return batch
		}
	}
	return batch
}

type userSlotBatchExecutor struct {
	ctx   context.Context
	store UserSlotBatchCache
}

func (b *userSlotBatchExecutor) acquireBatch(userID int64, jobs []*userSlotBatchAcquire, single ConcurrencyCache) {
	if b.ctx.Err() != nil {
		return
	}
	active := jobs[:0]
	requests := make([]UserSlotBatchRequest, 0, len(jobs))
	for _, job := range jobs {
		if job.ctx.Err() == nil && job.wait.claim(&job.claimed) {
			active = append(active, job)
			requests = append(requests, job.request)
		}
	}
	if len(requests) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(b.ctx, userSlotBatchOperationTimeout)
	userSlotBatchCounters.acquireBatches.Add(1)
	userSlotBatchCounters.acquireItems.Add(uint64(len(requests)))
	started := time.Now()
	var decisions []bool
	var err error
	if len(requests) == 1 && single != nil {
		r := requests[0]
		var acquired bool
		acquired, err = single.AcquireUserSlot(ctx, userID, r.Limit, r.RequestID)
		decisions = []bool{acquired}
	} else {
		decisions, err = b.store.AcquireUserSlots(ctx, userID, requests)
	}
	cancel()
	if err == nil && len(decisions) != len(requests) {
		err = errors.New("incomplete user slot acquire batch")
	}
	if state := adaptiveAdmissionFrom(active[0].ctx); state != nil {
		state.gate.observe(dispatchRedis, started, err)
	}
	if err != nil {
		// No individual fallbacks. A lost reply might have committed all
		// members. They retain the existing Redis expiry, never permit work.
		n := userSlotBatchCounters.acquireErrors.Add(1)
		if n == 1 || n%100 == 0 {
			slog.Warn("Redis user slot batch could not be confirmed", "count", n, "error", err)
		}
	}
	var abandoned []string
	var quotaDenied uint64
	for i, job := range active {
		acquired := err == nil && decisions[i]
		if err == nil && !acquired {
			quotaDenied++
		}
		if !b.deliver(job, userSlotBatchReply{acquired: acquired, err: err}) && acquired {
			abandoned = append(abandoned, job.request.RequestID)
		}
	}
	if quotaDenied > 0 {
		userSlotBatchCounters.quotaDenied.Add(quotaDenied)
	}
	if len(abandoned) > 0 {
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), userSlotBatchOperationTimeout)
		if b.remove(releaseCtx, userID, abandoned) {
			userSlotBatchCounters.abandonedReleased.Add(uint64(len(abandoned)))
		}
		releaseCancel()
	}
}

func (b *userSlotBatchExecutor) deliver(job *userSlotBatchAcquire, reply userSlotBatchReply) bool {
	if job.ctx.Err() != nil || b.ctx.Err() != nil {
		return false
	}
	select {
	case job.reply <- reply:
		return true
	case <-job.ctx.Done():
		return false
	case <-b.ctx.Done():
		return false
	}
}

func (b *reservedUserSlotBatch) releaseBatch(jobs []userSlotBatchRelease) {
	ctx, cancel := context.WithTimeout(context.Background(), userSlotBatchOperationTimeout)
	defer cancel()
	b.releaseWithin(ctx, b.userID, jobs, nil)
}

func (b *userSlotBatchExecutor) releaseWithin(ctx context.Context, userID int64, jobs []userSlotBatchRelease, single ConcurrencyCache) {
	ids := make([]string, len(jobs))
	for i, job := range jobs {
		ids[i] = job.id
	}
	if len(ids) == 1 && single != nil {
		b.removeSingle(ctx, single, userID, ids[0])
	} else {
		b.remove(ctx, userID, ids)
	}
	for _, job := range jobs {
		close(job.done)
	}
}

func (b *userSlotBatchExecutor) removeSingle(ctx context.Context, single ConcurrencyCache, userID int64, id string) {
	userSlotBatchCounters.releaseBatches.Add(1)
	userSlotBatchCounters.releaseItems.Add(1)
	if err := single.ReleaseUserSlot(ctx, userID, id); err != nil {
		b.noteReleaseFailure(1, err)
	}
}

func (b *userSlotBatchExecutor) remove(ctx context.Context, userID int64, ids []string) bool {
	userSlotBatchCounters.releaseBatches.Add(1)
	userSlotBatchCounters.releaseItems.Add(uint64(len(ids)))
	if err := b.store.ReleaseUserSlots(ctx, userID, ids); err != nil {
		b.noteReleaseFailure(len(ids), err)
		return false
	}
	return true
}

func (b *userSlotBatchExecutor) noteReleaseFailure(count int, err error) {
	n := userSlotBatchCounters.releaseUnconfirmed.Add(uint64(count))
	if n == uint64(count) || n%1000 < uint64(count) {
		slog.Warn("Redis user slot release unconfirmed; existing TTL retained", "count", n, "error", err)
	}
}

// Called only after handlers drain. Already-queued, trustworthy releases
// get one last bounded attempt before the application may close Redis.
func (b *reservedUserSlotBatch) flushReleases() {
	ctx, cancel := context.WithTimeout(context.Background(), userSlotBatchOperationTimeout)
	defer cancel()
	jobs := make([]userSlotBatchRelease, 0, UserSlotBatchMaxItems)
	for {
		select {
		case job := <-b.releases:
			jobs = append(jobs, job)
			if len(jobs) == cap(jobs) {
				b.releaseWithin(ctx, b.userID, jobs, nil)
				jobs = jobs[:0]
			}
		default:
			if len(jobs) > 0 {
				b.releaseWithin(ctx, b.userID, jobs, nil)
			}
			return
		}
	}
}

func rejectUserSlotQueueFull() error {
	userSlotBatchCounters.queueFull.Add(1)
	return ErrUserSlotBatchBusy
}

func rejectUserSlotQueueWait() error {
	userSlotBatchCounters.queueTimeout.Add(1)
	return ErrUserSlotBatchBusy
}

var userSlotBatchCounters struct {
	queueWithdrawn                                                                           atomic.Uint64
	acquireBatches, acquireItems, acquireErrors, quotaDenied, queueFull, queueTimeout        atomic.Uint64
	releaseBatches, releaseItems, releaseUnconfirmed, releaseWaitTimeouts, abandonedReleased atomic.Uint64
	dispatchQueueFull, dispatchQueueTimeout                                                  atomic.Uint64
	dispatchActive, dispatchWaiting                                                          atomic.Int64
}

func reservedUserSlotBatchMetrics() map[string]float64 {
	p := &userSlotBatchCounters
	queueFull, queueTimeout := p.queueFull.Load(), p.queueTimeout.Load()
	return map[string]float64{
		"modurelay_gateway_billing_handoff_window":                      float64(dispatchMetrics.window.Load()),
		"modurelay_gateway_billing_handoff_ceiling":                     float64(dispatchMetrics.ceiling.Load()),
		"modurelay_gateway_billing_handoff_capacity":                    float64(dispatchMetrics.capacity.Load()),
		"modurelay_gateway_billing_handoff_decreases_total":             float64(dispatchMetrics.cuts.Load()),
		"modurelay_gateway_billing_handoff_increases_total":             float64(dispatchMetrics.increases.Load()),
		"modurelay_gateway_billing_handoff_active":                      float64(p.dispatchActive.Load()),
		"modurelay_gateway_billing_handoff_waiting":                     float64(p.dispatchWaiting.Load()),
		"modurelay_gateway_billing_handoff_queue_full_total":            float64(p.dispatchQueueFull.Load()),
		"modurelay_gateway_billing_handoff_queue_timeout_total":         float64(p.dispatchQueueTimeout.Load()),
		"modurelay_gateway_user_slot_batch_acquire_total":               float64(p.acquireBatches.Load()),
		"modurelay_gateway_user_slot_batch_acquire_items_total":         float64(p.acquireItems.Load()),
		"modurelay_gateway_user_slot_batch_acquire_errors_total":        float64(p.acquireErrors.Load()),
		"modurelay_gateway_user_slot_batch_busy_total":                  float64(queueFull + queueTimeout),
		"modurelay_gateway_user_slot_batch_queue_withdrawn_total":       float64(p.queueWithdrawn.Load()),
		"modurelay_gateway_user_slot_batch_queue_full_total":            float64(queueFull),
		"modurelay_gateway_user_slot_batch_queue_timeout_total":         float64(queueTimeout),
		"modurelay_gateway_user_slot_batch_quota_denied_items_total":    float64(p.quotaDenied.Load()),
		"modurelay_gateway_user_slot_batch_release_total":               float64(p.releaseBatches.Load()),
		"modurelay_gateway_user_slot_batch_release_items_total":         float64(p.releaseItems.Load()),
		"modurelay_gateway_user_slot_batch_release_unconfirmed_total":   float64(p.releaseUnconfirmed.Load()),
		"modurelay_gateway_user_slot_batch_release_wait_timeouts_total": float64(p.releaseWaitTimeouts.Load()),
		"modurelay_gateway_user_slot_batch_abandoned_released_total":    float64(p.abandonedReleased.Load()),
	}
}
