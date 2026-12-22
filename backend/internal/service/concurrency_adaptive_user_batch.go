package service

import (
	"context"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// Each tenant has at most one acquire and one release turn at a time. Release
// capacity is independent of ingress pressure: completed handlers must be able
// to give slots back while a busy user is still submitting new work.
type adaptiveUserSlotBatch struct {
	*userSlotBatchExecutor
	cache          ConcurrencyCache
	acquires       *tenantBatchQueue[*userSlotBatchAcquire]
	releases       *tenantBatchQueue[userSlotBatchRelease]
	cancel         context.CancelFunc
	cancelReleases context.CancelFunc
	stopOnce       sync.Once
}

func adaptiveUserSlotWorkers(poolSize int) int { return min(8, max(1, poolSize/8)) }

func newPacedUserSlotBatch(cache ConcurrencyCache, store UserSlotBatchCache, poolSize int, cfg *config.Config) *adaptiveUserSlotBatch {
	ctx, cancel := context.WithCancel(context.Background())
	releaseCtx, cancelReleases := context.WithCancel(context.Background())
	b := &adaptiveUserSlotBatch{userSlotBatchExecutor: &userSlotBatchExecutor{ctx: ctx, store: store}, cache: cache, cancel: cancel, cancelReleases: cancelReleases}
	workers := adaptiveUserSlotWorkers(poolSize)
	depth := workers * userSlotBatchQueueMax
	pending := adaptiveAdmissionPendingPerUser(depth)
	releaseDepth, releasePerUser := depth, UserSlotBatchMaxItems
	if cfg != nil && cfg.ElasticDispatchEnabled() {
		pending = elasticPendingPerUser(depth)
		// Each confirmed Redis member needs exactly one release. A mass SSE
		// disconnect should take ceil(n/64) commands rather than spilling all
		// but 64 IDs into individual ZREM calls. Never grow the acquire queue
		// to this size, and never drop a confirmed release on overflow.
		a := cfg.Gateway.Admission
		releaseDepth = max(depth, cfg.DispatchCapacity())
		releasePerUser = max(UserSlotBatchMaxItems, min(releaseDepth, max(a.RegularUserInstanceLimit, a.BurstUserInstanceLimit)))
	}
	b.acquires = newTenantBatchQueue(workers, tenantBatchLimits{
		depth: depth, perUser: pending, batchSize: UserSlotBatchMaxItems,
	}, func(userID int64, jobs []*userSlotBatchAcquire) {
		b.acquireBatch(userID, jobs, cache)
	})
	b.releases = newTenantBatchQueue(workers, tenantBatchLimits{
		depth: releaseDepth, perUser: releasePerUser, batchSize: UserSlotBatchMaxItems,
	}, func(userID int64, jobs []userSlotBatchRelease) {
		callCtx, done := context.WithTimeout(releaseCtx, userSlotBatchOperationTimeout)
		defer done()
		b.releaseWithin(callCtx, userID, jobs, cache)
	})
	return b
}

func (b *adaptiveUserSlotBatch) acquire(ctx context.Context, userID int64, item UserSlotBatchRequest) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if b.ctx.Err() != nil || userID <= 0 {
		return false, errUserSlotBatchStopped
	}
	queueWait := userSlotBatchQueueWait
	if state := adaptiveAdmissionFrom(ctx); state != nil {
		queueWait = state.gate.queueWaits().UserSlot
	}
	wait := startAdaptiveAdmissionWait(ctx, queueWait)
	if wait.duration(queueWait) == 0 {
		return false, rejectUserSlotQueueWait()
	}
	job := &userSlotBatchAcquire{ctx: ctx, request: item, reply: make(chan userSlotBatchReply), wait: wait}
	if !b.acquires.submit(userID, job) {
		if b.ctx.Err() != nil {
			return false, errUserSlotBatchStopped
		}
		return false, rejectUserSlotQueueFull()
	}
	granted, err := awaitUserSlotBatchAcquire(b.ctx, job, func() { b.release(userID, item.RequestID) })
	if err != nil && withdrawTenantJob(b.acquires, userID, tenantBatchMain, job) {
		userSlotBatchCounters.queueWithdrawn.Add(1)
	}
	return granted, err
}

func (b *adaptiveUserSlotBatch) release(userID int64, id string) {
	job := userSlotBatchRelease{id: id, done: make(chan struct{})}
	if !b.releases.submit(userID, job) {
		// The queue has NOT taken ownership. An exact removal uses the
		// existing bounded Redis pool; do not create a second release queue.
		ctx, cancel := context.WithTimeout(context.Background(), userSlotBatchOperationTimeout)
		defer cancel()
		b.removeSingle(ctx, b.cache, userID, id)
		return
	}
	timer := time.NewTimer(userSlotBatchReleaseWait)
	defer timer.Stop()
	select {
	case <-job.done:
	case <-timer.C:
		// The accepted release still belongs to its worker.
		userSlotBatchCounters.releaseWaitTimeouts.Add(1)
	}
}

func (b *adaptiveUserSlotBatch) stop() {
	b.stopOnce.Do(func() {
		b.cancel()
		b.acquires.close()
		b.releases.close()
		timer := time.AfterFunc(userSlotBatchOperationTimeout, b.cancelReleases)
		defer timer.Stop()
		defer b.cancelReleases()
		b.acquires.wait()
		b.releases.wait()
	})
}

// The credit lasts only to the first hold attempt, not the SSE lifetime. If
// Redis explicitly declines the slot, release before the existing quota wait
// retries. Unknown Redis results never fall back to a separate acquire.
func (b *adaptiveUserSlotBatch) acquireWithDispatch(ctx context.Context, userID int64, item UserSlotBatchRequest) (*AcquireResult, error) {
	scope := adaptiveAdmissionFrom(ctx)
	var hold *adaptiveDispatchCredit
	transferred := false
	if scope != nil && scope.gate != nil && scope.userID == userID {
		if scope.credit.Load() != nil {
			// A request already carrying a slot must not take a second
			// credit before it completes this first admission sequence.
			return nil, ErrUserSlotBatchBusy
		}
		var err error
		hold, err = scope.gate.take(ctx, b.ctx, userID, item.Limit)
		if err != nil {
			return nil, err
		}
		defer func() {
			if !transferred {
				hold.release()
			}
		}()
	}
	acquired, err := b.acquire(ctx, userID, item)
	if err != nil {
		return nil, err
	}
	result := &AcquireResult{Acquired: acquired}
	if acquired {
		if hold != nil && !scope.credit.CompareAndSwap(nil, hold) {
			b.release(userID, item.RequestID) // only this confirmed slot
			return nil, ErrUserSlotBatchBusy
		}
		transferred = true
		result.ReleaseFunc = sync.OnceFunc(func() {
			if hold != nil && scope.credit.CompareAndSwap(hold, nil) {
				hold.release()
			}
			b.release(userID, item.RequestID)
		})
	}
	return result, nil
}
