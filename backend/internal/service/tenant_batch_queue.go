package service

import (
	"context"
	"slices"
	"sync"
	"time"
)

// tenantBatchQueue schedules one turn per ready lane, FIFO among ready lanes.
// Normally one lane represents one user; a non-authorizing read may use an
// independent lane while sharing the user's pending limits. Turns contain
// already-waiting work unless an owning turn can briefly gather more while
// no peers are ready. There is no worker or timer per configured user.
type tenantBatchQueue[T any] struct {
	mu         sync.Mutex
	wake       *sync.Cond
	head, tail *tenantBatch[T]
	tenants    map[int64]*tenantBatchUser[T]
	closed     bool
	queued     int
	limits     tenantBatchLimits
	workers    sync.WaitGroup
	gatherWake chan struct{} // one optional hot write gather per queue
}

// Waiting work and the maximum size of one executing turn are independent.
// Neither budget includes the work a worker has already taken.
type tenantBatchLimits struct {
	depth, perUser, batchSize int
	readBatchSize             int // Optional larger fan-out for a single read-only statement, never a write.
}

// Keep at least half of the existing process budget available to peers. A small
// deployment never inflates its queue just to match a larger instance's burst.
func adaptiveAdmissionPendingPerUser(depth int) int { return min(256, depth/2) }

// The front gate still paces work. Permit more than 256 pending only with
// headroom at both downstreams; Redis commands and SQL turns do not grow.
func elasticPendingPerUser(depth int) int { return min(512, depth/2) }

type tenantBatchLane uint8

const (
	tenantBatchMain tenantBatchLane = iota
	tenantBatchReadOnly
	tenantBatchLaneCount
)

type tenantBatchUser[T any] struct {
	id     int64
	queued int
	lanes  [tenantBatchLaneCount]tenantBatch[T]
}

type tenantBatch[T any] struct {
	user       *tenantBatchUser[T]
	pending    []T
	running    bool
	prev, next *tenantBatch[T] // intrusive ready FIFO, also supports cancellation
}

type tenantBatchTurn[T any] struct {
	tenant *tenantBatch[T]
	jobs   []T
}

func newTenantBatchQueue[T any](workers int, limits tenantBatchLimits, handle func(int64, []T)) *tenantBatchQueue[T] {
	return newGroupedTenantBatchQueue(workers, limits, 1, nil, func(turns []tenantBatchTurn[T]) {
		handle(turns[0].tenant.user.id, turns[0].jobs)
	})
}

// Optionally combine a consecutive prefix of compatible ready turns. Never
// skip a waiting tenant, wait to fill a group, or change the owning turn of a
// running tenant. The bounded scratch per worker is reused between groups.
func newGroupedTenantBatchQueue[T any](workers int, limits tenantBatchLimits, maxTurns int, canShare func([]T) bool, handle func([]tenantBatchTurn[T])) *tenantBatchQueue[T] {
	q := &tenantBatchQueue[T]{tenants: make(map[int64]*tenantBatchUser[T]), limits: limits}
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
	return q.submitWithHeadroom(userID, job, tenantBatchMain, 0, 0)
}

// Seed work may not use all the queue capacity required by later work. Both
// still share a bounded ready FIFO and the same workers.
func (q *tenantBatchQueue[T]) submitWithHeadroom(userID int64, job T, lane tenantBatchLane, instanceHeadroom, userHeadroom int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	userLimit := q.limits.perUser - userHeadroom
	if q.closed || userID <= 0 || userLimit <= 0 || q.queued >= q.limits.depth-instanceHeadroom {
		return false
	}
	user := q.tenants[userID]
	if user == nil {
		user = &tenantBatchUser[T]{id: userID}
		for i := range user.lanes {
			user.lanes[i].user = user
		}
		q.tenants[userID] = user
	} else if user.queued >= userLimit {
		return false
	}
	tenant := &user.lanes[lane]
	if !tenant.running && len(tenant.pending) == 0 {
		q.ready(tenant)
	}
	tenant.pending = append(tenant.pending, job)
	user.queued++
	q.queued++
	return true
}

// ready is called under mu, only after a previously unscheduled tenant has work.
func (q *tenantBatchQueue[T]) ready(tenant *tenantBatch[T]) {
	q.interruptGatherLocked()
	tenant.prev = q.tail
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
	// Evaluate the full pending turn before popping a prefix. A queued
	// wallet write must still prevent the read-group fast path.
	share := canShare != nil && q.head.next != nil && canShare(q.head.pending)
	buf[0] = q.pop()
	count := 1
	if share {
		for count < len(buf) && q.head != nil && canShare(q.head.pending) {
			buf[count] = q.pop()
			count++
		}
	}
	return buf[:count]
}

// Withdraw only the caller's exact job while still pending. pop and hot
// gathering transfer ownership under the same mutex. Never adjust a running
// turn, its storage or its handoff (it may already have committed). Scanning
// one bounded lane on abandonment keeps the success path allocation-free.
func withdrawTenantJob[T any](q *tenantBatchQueue[*T], userID int64, lane tenantBatchLane, job *T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	user := q.tenants[userID]
	if user == nil {
		return false
	}
	tenant := &user.lanes[lane]
	idx := slices.Index(tenant.pending, job)
	if idx < 0 {
		return false
	}
	tenant.pending = slices.Delete(tenant.pending, idx, idx+1)
	user.queued--
	q.queued--
	if len(tenant.pending) == 0 {
		tenant.pending = nil
		if !tenant.running {
			q.unlinkReady(tenant)
		}
		q.forgetIdle(user)
	}
	return true
}

func (q *tenantBatchQueue[T]) forgetIdle(user *tenantBatchUser[T]) {
	if user.queued == 0 && !user.lanes[tenantBatchMain].running && !user.lanes[tenantBatchReadOnly].running {
		delete(q.tenants, user.id)
	}
}

// Caller holds mu and owns a ready (not running) lane.
func (q *tenantBatchQueue[T]) unlinkReady(tenant *tenantBatch[T]) {
	if tenant.prev == nil {
		q.head = tenant.next
	} else {
		tenant.prev.next = tenant.next
	}
	if tenant.next == nil {
		q.tail = tenant.prev
	} else {
		tenant.next.prev = tenant.prev
	}
	tenant.prev, tenant.next = nil, nil
}

// pop is called under mu with a nonempty queue.
func (q *tenantBatchQueue[T]) pop() tenantBatchTurn[T] {
	tenant := q.head
	q.unlinkReady(tenant)
	limit := q.limits.batchSize
	if q.limits.readBatchSize > 0 && tenant == &tenant.user.lanes[tenantBatchReadOnly] {
		limit = q.limits.readBatchSize
	}
	n := min(limit, len(tenant.pending))
	// A worker may append to its turn when gathering writes. Clip the
	// capacity so it cannot overwrite the still-queued suffix.
	batch := tenant.pending[:n:n]
	if n == len(tenant.pending) {
		tenant.pending = nil
	} else {
		tenant.pending = tenant.pending[n:]
	}
	tenant.running = true
	tenant.user.queued -= n
	q.queued -= n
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
			q.forgetIdle(tenant.user)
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
	user := q.tenants[userID]
	if q.closed || q.head != nil || q.gatherWake != nil || user == nil || !user.lanes[tenantBatchMain].running || len(batch) >= q.limits.batchSize {
		q.mu.Unlock()
		return batch
	}
	tenant := &user.lanes[tenantBatchMain]
	room := q.limits.batchSize - len(batch)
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
	clear(tenant.pending[:n])
	if n == len(tenant.pending) {
		tenant.pending = nil
	} else {
		tenant.pending = tenant.pending[n:]
	}
	tenant.user.queued -= n
	q.queued -= n
	return batch
}
