package service

import (
	"context"
	"sync"
	"time"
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

func newAdaptiveUserSlotBatch(cache ConcurrencyCache, store UserSlotBatchCache, poolSize int) *adaptiveUserSlotBatch {
	ctx, cancel := context.WithCancel(context.Background())
	releaseCtx, cancelReleases := context.WithCancel(context.Background())
	b := &adaptiveUserSlotBatch{userSlotBatchExecutor: &userSlotBatchExecutor{ctx: ctx, store: store}, cache: cache, cancel: cancel, cancelReleases: cancelReleases}
	workers := min(8, max(1, poolSize/8))
	depth := workers * userSlotBatchQueueMax
	b.acquires = newTenantBatchQueue(workers, tenantBatchLimits{
		depth: depth, perUser: adaptiveAdmissionPendingPerUser(depth), batchSize: UserSlotBatchMaxItems,
	}, func(userID int64, jobs []*userSlotBatchAcquire) {
		b.acquireBatch(userID, jobs, cache)
	})
	b.releases = newTenantBatchQueue(workers, tenantBatchLimits{
		depth: depth, perUser: UserSlotBatchMaxItems, batchSize: UserSlotBatchMaxItems,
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
	if adaptiveAdmissionQueueBudget(ctx) != nil {
		queueWait = adaptiveUserSlotQueueWait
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
	return awaitUserSlotBatchAcquire(b.ctx, job, func() { b.release(userID, item.RequestID) })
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
