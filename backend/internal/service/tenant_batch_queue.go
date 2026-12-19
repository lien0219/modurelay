package service

import (
	"context"
	"sync"
	"time"
)

// tenantBatchQueue schedules one turn per ready user, FIFO among users. A turn
// normally contains only already waiting work. An owning turn may explicitly
// gather for a bounded period when no other tenant is ready. Busy
// users have one runnable/running turn, not a worker or timer per user. Both the
// total queued population and a user's contribution are hard bounds.
type tenantBatchQueue[T any] struct {
	mu                     sync.Mutex
	wake                   *sync.Cond
	head, tail             *tenantBatch[T]
	tenants                map[int64]*tenantBatch[T]
	closed                 bool
	queued, depth, perUser int
	workers                sync.WaitGroup
	gatherWake             chan struct{} // one optional hot write gather per queue
}

type tenantBatch[T any] struct {
	userID  int64
	pending []T
	running bool
	next    *tenantBatch[T] // intrusive ready FIFO, no additional allocation per turn
}

type tenantBatchTurn[T any] struct {
	tenant *tenantBatch[T]
	jobs   []T
}

func newTenantBatchQueue[T any](workers, depth, perUser int, handle func(int64, []T)) *tenantBatchQueue[T] {
	return newGroupedTenantBatchQueue(workers, depth, perUser, 1, nil, func(turns []tenantBatchTurn[T]) {
		handle(turns[0].tenant.userID, turns[0].jobs)
	})
}

// Optionally combine a consecutive prefix of compatible ready turns. Never
// skip a waiting tenant, wait to fill a group, or change the owning turn of a
// running tenant. The bounded scratch per worker is reused between groups.
func newGroupedTenantBatchQueue[T any](workers, depth, perUser, maxTurns int, canShare func([]T) bool, handle func([]tenantBatchTurn[T])) *tenantBatchQueue[T] {
	q := &tenantBatchQueue[T]{tenants: make(map[int64]*tenantBatch[T]), depth: depth, perUser: perUser}
	q.wake = sync.NewCond(&q.mu)
	for range workers {
		q.workers.Go(func() {
			scratch := make([]tenantBatchTurn[T], maxTurns)
			for {
				turns := q.take(scratch, canShare)
				if len(turns) == 0 {
					return
				}
				handle(turns)
				q.complete(turns)
				clear(turns)
			}
		})
	}
	return q
}

func (q *tenantBatchQueue[T]) submit(userID int64, job T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || userID <= 0 || q.queued >= q.depth {
		return false
	}
	tenant := q.tenants[userID]
	if tenant == nil {
		tenant = &tenantBatch[T]{userID: userID}
		q.tenants[userID] = tenant
	} else if len(tenant.pending) >= q.perUser {
		return false
	}
	if !tenant.running && len(tenant.pending) == 0 {
		q.ready(tenant)
	}
	tenant.pending = append(tenant.pending, job)
	q.queued++
	return true
}

// ready is called under mu, only after a previously unscheduled tenant has work.
func (q *tenantBatchQueue[T]) ready(tenant *tenantBatch[T]) {
	q.interruptGatherLocked()
	if q.tail == nil {
		q.head = tenant
	} else {
		q.tail.next = tenant
	}
	q.tail = tenant
	q.wake.Signal()
}

func (q *tenantBatchQueue[T]) take(buf []tenantBatchTurn[T], canShare func([]T) bool) []tenantBatchTurn[T] {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.head == nil {
		if q.closed {
			return nil
		}
		q.wake.Wait()
	}
	buf[0] = q.pop()
	count := 1
	if canShare != nil && q.head != nil && canShare(buf[0].jobs) {
		for count < len(buf) && q.head != nil && canShare(q.head.pending) {
			buf[count] = q.pop()
			count++
		}
	}
	return buf[:count]
}

// pop is called under mu with a nonempty queue.
func (q *tenantBatchQueue[T]) pop() tenantBatchTurn[T] {
	tenant := q.head
	q.head = tenant.next
	tenant.next = nil
	if q.head == nil {
		q.tail = nil
	}
	batch := tenant.pending
	tenant.pending = nil
	tenant.running = true
	q.queued -= len(batch)
	return tenantBatchTurn[T]{tenant: tenant, jobs: batch}
}

func (q *tenantBatchQueue[T]) complete(turns []tenantBatchTurn[T]) {
	for _, turn := range turns {
		clear(turn.jobs)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, turn := range turns {
		tenant := turn.tenant
		tenant.running = false
		if len(tenant.pending) != 0 {
			// Requeue after other ready users, even if this user keeps submitting.
			q.ready(tenant)
		} else {
			delete(q.tenants, tenant.userID)
		}
	}
}

// Closing rejects new work but consumes already accepted work. The owning
// runtime controls cancellation and the I/O budget while the workers drain.
func (q *tenantBatchQueue[T]) close() {
	q.mu.Lock()
	q.closed = true
	q.interruptGatherLocked()
	q.wake.Broadcast()
	q.mu.Unlock()
}

func (q *tenantBatchQueue[T]) wait() { q.workers.Wait() }

func (q *tenantBatchQueue[T]) interruptGatherLocked() {
	if q.gatherWake != nil {
		close(q.gatherWake)
		q.gatherWake = nil
	}
}

// Only an owning turn can gather. Pending credit was already charged by
// submit; keep the same combined batch bound, never wait with SQL resources,
// and stop waiting as soon as another tenant has a ready turn.
func (q *tenantBatchQueue[T]) gatherHotTurn(ctx context.Context, userID int64, batch []T, budget time.Duration) []T {
	q.mu.Lock()
	tenant := q.tenants[userID]
	if q.closed || q.head != nil || q.gatherWake != nil || tenant == nil || !tenant.running || len(batch) >= q.perUser {
		q.mu.Unlock()
		return batch
	}
	room := q.perUser - len(batch)
	if len(tenant.pending) >= room || ctx.Err() != nil {
		if ctx.Err() == nil {
			batch = q.takeGatheredLocked(tenant, batch, room)
		}
		q.mu.Unlock()
		return batch
	}
	wake := make(chan struct{})
	q.gatherWake = wake
	q.mu.Unlock()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-wake:
	case <-ctx.Done():
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.gatherWake != wake {
		return batch
	}
	q.gatherWake = nil
	if q.closed || q.head != nil || ctx.Err() != nil {
		return batch
	}
	return q.takeGatheredLocked(tenant, batch, room)
}

func (q *tenantBatchQueue[T]) takeGatheredLocked(tenant *tenantBatch[T], batch []T, room int) []T {
	n := min(room, len(tenant.pending))
	batch = append(batch, tenant.pending[:n]...)
	remaining := copy(tenant.pending, tenant.pending[n:])
	clear(tenant.pending[remaining:])
	tenant.pending = tenant.pending[:remaining]
	q.queued -= n
	return batch
}
