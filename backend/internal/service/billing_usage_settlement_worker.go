package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const (
	usageSettlementHealthInterval  = time.Second
	usageSettlementHealthMaxAge    = 4 * time.Second
	usageSettlementSQLTimeout      = 2 * time.Second
	usageSettlementProjectionDepth = 64
)

type durableUsageContextKey struct{}

type durableUsageTicket struct {
	owner          *durableUsageRuntime
	lane           *durableUsagePublishLane
	userID         int64
	putBack        func()
	refs           atomic.Int32
	captureStarted atomic.Bool
}

func durableUsageTicketFrom(ctx context.Context) *durableUsageTicket {
	if ctx == nil {
		return nil
	}
	t, _ := ctx.Value(durableUsageContextKey{}).(*durableUsageTicket)
	return t
}

func (t *durableUsageTicket) release() {
	if t.refs.Add(-1) == 0 {
		t.putBack()
	}
}

func (t *durableUsageTicket) beginCapture() bool {
	if !t.captureStarted.CompareAndSwap(false, true) {
		return false
	}
	for refs := t.refs.Load(); refs > 0; refs = t.refs.Load() {
		if t.refs.CompareAndSwap(refs, refs+1) {
			return true
		}
	}
	return false
}

type durableUsageHealth struct {
	checkedAt            time.Time
	oldestPendingSeconds float64
}

type durableUsageAdmissionShard struct {
	mu    sync.Mutex
	users map[int64]int
}

// Each lane has one SQL writer. A ticket keeps one place in its lane even
// after a caller disconnects. Queue pointers avoid allocating full usage
// envelopes for thousands of idle streaming requests at startup.
type durableUsagePublishLane struct {
	queue      chan *durableUsageCapture
	active     atomic.Int64
	retryAfter atomic.Int64
	stats      *durableUsagePublishMetrics
}

func newDurableUsagePublishLane(limit int, stats *durableUsagePublishMetrics) *durableUsagePublishLane {
	if limit <= 0 {
		return nil
	}
	return &durableUsagePublishLane{queue: make(chan *durableUsageCapture, limit), stats: stats}
}

type durableUsageRuntime struct {
	store             DurableUsageSettlementStore
	cfg               config.DurableUsageSettlementConfig
	cache             *BillingCacheService
	users             UserRepository
	deferred          *DeferredService
	notify            *BalanceNotifyService
	shards            [64]durableUsageAdmissionShard
	health            atomic.Pointer[durableUsageHealth]
	publishMu         sync.RWMutex
	publishClosed     bool
	regularPublisher  *durableUsagePublishLane
	reservedPublisher *durableUsagePublishLane
	reservedUserID    int64
	projections       chan []DurableUsageReceipt
	stopped           <-chan struct{}
	cancel            context.CancelFunc
	wg                sync.WaitGroup
}

// DurableUsageCaptureRequested is an internal gateway opt-in, not a request
// header. The handler copies it only into the inline capture context.
func DurableUsageCaptureRequested(ctx context.Context) bool {
	return DurableUsagePendingAgeLimit(ctx) > 0
}

func DurableUsagePendingAgeLimit(ctx context.Context) int {
	if ticket := durableUsageTicketFrom(ctx); ticket != nil {
		return ticket.owner.cfg.MaxPendingAgeSeconds
	}
	return 0
}

func CopyDurableUsageCapture(parent, dst context.Context) context.Context {
	if ticket := durableUsageTicketFrom(parent); ticket != nil {
		return context.WithValue(dst, durableUsageContextKey{}, ticket)
	}
	return dst
}

// AdmitDurableUsage bounds the first rollout cohort before reading a large
// body or acquiring upstream capacity. This is not a cluster-wide quota.
// DB/Redis/user/key/account hard limits still apply after this gate.
func (s *BillingCacheService) AdmitDurableUsage(ctx context.Context, key *APIKey) (context.Context, func(), error) {
	if s == nil || s.cfg == nil || !s.cfg.Billing.DurableUsageSettlement.Enabled || key == nil || key.User == nil ||
		(key.Group != nil && key.Group.IsSubscriptionType()) || key.Quota > 0 || key.HasRateLimits() {
		return ctx, noopRelease, nil
	}
	if err := ctx.Err(); err != nil {
		return ctx, noopRelease, err
	}
	if s.durableUsage == nil {
		return ctx, noopRelease, ErrBillingServiceUnavailable
	}
	ticket, err := s.durableUsage.admit(key.User.ID, time.Now())
	if err != nil {
		return ctx, noopRelease, err
	}
	return context.WithValue(ctx, durableUsageContextKey{}, ticket), sync.OnceFunc(ticket.release), nil
}

func (r *durableUsageRuntime) admit(userID int64, now time.Time) (*durableUsageTicket, error) {
	select {
	case <-r.stopped:
		return nil, ErrBillingServiceUnavailable
	default:
	}
	lane := r.regularPublisher
	if r.reservedPublisher != nil && userID == r.reservedUserID {
		lane = r.reservedPublisher
	}
	h := r.health.Load()
	if userID <= 0 || lane == nil || h == nil || now.Sub(h.checkedAt) > usageSettlementHealthMaxAge || now.UnixNano() < lane.retryAfter.Load() {
		durableUsageMetrics.unavailable.Add(1)
		return nil, ErrBillingServiceUnavailable
	}
	shard := &r.shards[uint64(userID)%uint64(len(r.shards))]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if shard.users[userID] >= r.cfg.MaxInFlightPerUser || !takeGatewayAdmissionSlot(&lane.active, cap(lane.queue)) {
		durableUsageMetrics.busy.Add(1)
		return nil, ErrBillingAdmissionBusy
	}
	if shard.users == nil {
		shard.users = make(map[int64]int)
	}
	shard.users[userID]++
	durableUsageMetrics.inFlight.Add(1)
	ticket := &durableUsageTicket{owner: r, lane: lane, userID: userID, putBack: func() {
		shard.mu.Lock()
		if shard.users[userID] == 1 {
			delete(shard.users, userID)
		} else {
			shard.users[userID]--
		}
		lane.active.Add(-1)
		shard.mu.Unlock()
		durableUsageMetrics.inFlight.Add(-1)
	}}
	ticket.refs.Store(1)
	return ticket, nil
}

// The worker keeps no authoritative in-memory jobs. Disabling capture can
// still leave drain workers active; stopping a pod leaves its rows readable.
func newDurableUsageRuntime(store DurableUsageSettlementStore, cfg *config.Config, cache *BillingCacheService,
	users UserRepository, deferred *DeferredService, notify *BalanceNotifyService) *durableUsageRuntime {
	ordinary, reserved := cfg.DurableUsagePublisherLimits()
	return &durableUsageRuntime{
		store: store, cfg: cfg.Billing.DurableUsageSettlement, cache: cache, users: users, deferred: deferred, notify: notify,
		regularPublisher:  newDurableUsagePublishLane(ordinary, &durableUsageMetrics.regularPublisher),
		reservedPublisher: newDurableUsagePublishLane(reserved, &durableUsageMetrics.reservedPublisher),
		reservedUserID:    cfg.Gateway.Admission.ReservedUserID,
	}
}

func (r *durableUsageRuntime) start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.projections = make(chan []DurableUsageReceipt, usageSettlementProjectionDepth)
	for range min(2, r.cfg.Workers) {
		r.wg.Go(func() { r.project(ctx) })
	}
	r.wg.Go(func() {
		ticker := time.NewTicker(usageSettlementHealthInterval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			watch, cancel := context.WithTimeout(ctx, usageSettlementSQLTimeout)
			age, err := r.store.OldestPendingDurableUsageSeconds(watch)
			cancel()
			if err == nil {
				r.health.Store(&durableUsageHealth{checkedAt: time.Now(), oldestPendingSeconds: age})
				durableUsageMetrics.health.Store(r.health.Load())
			} else if ctx.Err() == nil {
				r.health.Store(nil)
				durableUsageMetrics.health.Store(nil)
				if n := durableUsageMetrics.healthErrors.Add(1); n == 1 || n%60 == 0 {
					slog.Warn("durable usage journal health sample failed", "error", err, "count", n)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	r.stopped = ctx.Done()
	for _, lane := range []*durableUsagePublishLane{r.regularPublisher, r.reservedPublisher} {
		if lane != nil {
			r.wg.Go(func() { r.publish(ctx, lane) })
		}
	}

	for range r.cfg.Workers {
		r.wg.Go(func() { r.consume(ctx) })
	}
}

func (r *durableUsageRuntime) stop() {
	if r != nil && r.cancel != nil {
		r.publishMu.Lock()
		r.publishClosed = true
		r.cancel()
		r.publishMu.Unlock()
		r.wg.Wait()
		// Side effects still queued after shutdown are only presentation and
		// reminders. Nothing in this channel may be settled or replayed.
	projectDrain:
		for {
			select {
			case <-r.projections:
				durableUsageMetrics.projectionDropped.Add(1)
			default:
				break projectDrain
			}
		}
		for _, lane := range []*durableUsagePublishLane{r.regularPublisher, r.reservedPublisher} {
			if lane != nil {
				lane.discardAfterStop()
			}
		}
	}
}

// Called only once all publishers and submission are closed. Financial state
// is left untouched when a capture did not have a confirmed write.
func (l *durableUsagePublishLane) discardAfterStop() {
	for {
		select {
		case abandoned := <-l.queue:
			abandoned.ticket.release()
		default:
			return
		}
	}
}

type durableUsageCapture struct {
	event  DurableUsageEvent
	ack    chan error
	ticket *durableUsageTicket
}

func (r *durableUsageRuntime) capture(ctx context.Context, event DurableUsageEvent) error {
	ticket := durableUsageTicketFrom(ctx)
	if ticket == nil || ticket.owner != r {
		return ErrBillingServiceUnavailable
	}
	if event.Command.UserID != ticket.userID {
		return ErrInvalidDurableUsageEvent
	}
	if !ticket.beginCapture() {
		return ErrBillingServiceUnavailable
	}
	job := &durableUsageCapture{event: event, ack: make(chan error, 1), ticket: ticket}
	if err := r.submitCapture(ctx, job); err != nil {
		ticket.release()
		return err
	}
	select {
	case err := <-job.ack:
		return err
	case <-r.stopped:
		return ErrBillingServiceUnavailable
	case <-ctx.Done():
		return ctx.Err() // commit might still happen; never fall back
	}
}

func (r *durableUsageRuntime) submitCapture(ctx context.Context, job *durableUsageCapture) error {
	r.publishMu.RLock()
	defer r.publishMu.RUnlock()
	if r.publishClosed {
		return ErrBillingServiceUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case job.ticket.lane.queue <- job:
		// The publisher now owns the reference, even if the handler stops
		// waiting. Admission capacity cannot be reused during that window.
		return nil
	default:
		return ErrBillingAdmissionBusy
	}
}

func (r *durableUsageRuntime) publish(ctx context.Context, lane *durableUsagePublishLane) {
	batch := make([]*durableUsageCapture, 0, r.cfg.BatchSize)
	events := make([]DurableUsageEvent, 0, r.cfg.BatchSize)
	for ctx.Err() == nil {
		select {
		case first := <-lane.queue:
			batch = append(batch[:0], first)
		case <-ctx.Done():
			return
		}
		// Use a small fixed coalescing window; don't delay low traffic until
		// a full batch or let a burst launch competing SQL transactions.
		if len(batch) < cap(batch) {
			timer := time.NewTimer(2 * time.Millisecond)
		gather:
			for len(batch) < cap(batch) {
				select {
				case job := <-lane.queue:
					batch = append(batch, job)
				case <-timer.C:
					break gather
				case <-ctx.Done():
					timer.Stop()
					for _, job := range batch {
						job.ticket.release()
					}
					return
				}
			}
			timer.Stop()
		}
		events = events[:0]
		for _, job := range batch {
			events = append(events, job.event)
		}
		lane.stats.batches.Add(1)
		lane.stats.items.Add(uint64(len(events)))
		writeCtx, cancel := context.WithTimeout(ctx, usageSettlementSQLTimeout)
		outcomes, err := r.store.EnqueueDurableUsageBatch(writeCtx, events)
		cancel()
		if err == nil && len(outcomes) != len(batch) {
			err = ErrBillingServiceUnavailable
		}
		if err != nil {
			lane.stats.batchErrors.Add(1)
			lane.retryAfter.Store(time.Now().Add(usageSettlementHealthInterval).UnixNano())
		} else {
			lane.retryAfter.Store(0)
		}
		for i, job := range batch {
			ack := err
			if ack == nil {
				ack = outcomes[i]
			}
			job.ticket.release()
			job.ack <- ack
		}
		clear(batch)
		clear(events)
	}
}

func (r *durableUsageRuntime) consume(ctx context.Context) {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, usageSettlementSQLTimeout)
		batch, err := r.store.SettleDurableUsageBatch(batchCtx, r.cfg.BatchSize)
		cancel()
		if err == nil {
			durableUsageMetrics.settled.Add(uint64(batch.Processed - batch.Quarantined))
			if batch.Quarantined > 0 {
				added := uint64(batch.Quarantined)
				if n := durableUsageMetrics.quarantined.Add(added); n == added || n/100 != (n-added)/100 {
					slog.Error("durable usage settlement requires review", "job_count", batch.Quarantined, "total", n)
				}
			}
			r.scheduleProjection(batch.Applied)
		} else if ctx.Err() == nil {
			if n := durableUsageMetrics.workerErrors.Add(1); n == 1 || n%100 == 0 {
				slog.Error("durable usage settlement batch failed", "error", err, "count", n)
			}
		}
		if batch.Processed > 0 && err == nil {
			continue
		}
		wait := 150 * time.Millisecond
		if err != nil {
			wait = 500 * time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// This channel carries only already-committed side effects, not the billing
// queue. Redis and profile lookups must never throttle the monetary writer.
func (r *durableUsageRuntime) scheduleProjection(receipts []DurableUsageReceipt) {
	if len(receipts) == 0 || (r.cache == nil && r.deferred == nil && r.notify == nil) {
		return
	}
	select {
	case r.projections <- receipts:
	default:
		if n := durableUsageMetrics.projectionDropped.Add(1); n == 1 || n%100 == 0 {
			slog.Warn("durable usage presentation queue full; debit already committed", "dropped_batches", n)
		}
	}
}

func (r *durableUsageRuntime) project(ctx context.Context) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case receipts := <-r.projections:
			r.finishCommitted(ctx, receipts)
		}
	}
}

// Only external projections run after commit, never the debit. Load personal
// notification settings only for requests whose authenticated user opted in;
// there is no email address or API credential in the durable event.
func (r *durableUsageRuntime) finishCommitted(ctx context.Context, receipts []DurableUsageReceipt) {
	if len(receipts) == 0 {
		return
	}
	userID := receipts[0].Command.UserID // batch contract: one user
	projectCtx, cancel := context.WithTimeout(ctx, usageSettlementSQLTimeout)
	defer cancel()
	if r.cache != nil {
		invalidateCtx, invalidateCancel := context.WithTimeout(projectCtx, 150*time.Millisecond)
		err := r.cache.invalidateJournalBalanceOnce(invalidateCtx, userID)
		invalidateCancel()
		if err != nil {
			if n := durableUsageMetrics.projectionErrors.Add(1); n == 1 || n%100 == 0 {
				slog.Warn("durable settlement balance cache invalidation unconfirmed", "error", err, "count", n)
			}
		}
	}
	var user *User
	loaded := false
	for i := range receipts {
		receipt := &receipts[i]
		if r.deferred != nil {
			r.deferred.ScheduleLastUsedUpdate(receipt.Command.AccountID)
		}
		if !receipt.NotifyBalance || r.notify == nil || r.users == nil {
			continue
		}
		if !loaded {
			loaded = true
			var err error
			user, err = r.users.GetByID(projectCtx, userID)
			if err != nil && !errors.Is(err, ErrUserNotFound) {
				durableUsageMetrics.projectionErrors.Add(1)
			}
		}
		if user != nil {
			r.notify.submitUsageNotifications(&postUsageBillingParams{User: user,
				Cost:         &CostBreakdown{ActualCost: receipt.Command.BalanceCost},
				DeductionKey: balanceNotifyDeductionKey(receipt.Command.APIKeyID, receipt.Command.RequestID)},
				&billingDeps{balanceNotifyService: r.notify}, &receipt.Result)
		}
	}
}

type durableUsagePublishMetrics struct {
	batches, items, batchErrors atomic.Uint64
}

type durableUsageInstanceMetrics struct {
	regularPublisher, reservedPublisher                                                                          durableUsagePublishMetrics
	projectionDropped                                                                                            atomic.Uint64
	busy, unavailable, healthErrors, workerErrors, projectionErrors, queued, captureErrors, settled, quarantined atomic.Uint64
	inFlight                                                                                                     atomic.Int64
	health                                                                                                       atomic.Pointer[durableUsageHealth]
}

var durableUsageMetrics durableUsageInstanceMetrics

func durableUsageInstanceMetricSnapshot() map[string]float64 {
	v := map[string]float64{
		"modurelay_billing_usage_journal_in_flight":                        float64(durableUsageMetrics.inFlight.Load()),
		"modurelay_billing_usage_journal_accepted_total":                   float64(durableUsageMetrics.queued.Load()),
		"modurelay_billing_usage_journal_capture_errors_total":             float64(durableUsageMetrics.captureErrors.Load()),
		"modurelay_billing_usage_journal_admission_busy_total":             float64(durableUsageMetrics.busy.Load()),
		"modurelay_billing_usage_journal_unavailable_total":                float64(durableUsageMetrics.unavailable.Load()),
		"modurelay_billing_usage_journal_health_errors_total":              float64(durableUsageMetrics.healthErrors.Load()),
		"modurelay_billing_usage_journal_worker_errors_total":              float64(durableUsageMetrics.workerErrors.Load()),
		"modurelay_billing_usage_journal_projection_errors_total":          float64(durableUsageMetrics.projectionErrors.Load()),
		"modurelay_billing_usage_journal_projection_dropped_batches_total": float64(durableUsageMetrics.projectionDropped.Load()),
		"modurelay_billing_usage_journal_settled_total":                    float64(durableUsageMetrics.settled.Load()),
		"modurelay_billing_usage_journal_quarantined_total":                float64(durableUsageMetrics.quarantined.Load()),
	}
	for _, cohort := range []struct {
		name  string
		stats *durableUsagePublishMetrics
	}{
		{"ordinary", &durableUsageMetrics.regularPublisher},
		{"reserved", &durableUsageMetrics.reservedPublisher},
	} {
		prefix := "modurelay_billing_usage_journal_" + cohort.name + "_publish_"
		v[prefix+"batches_total"] = float64(cohort.stats.batches.Load())
		v[prefix+"items_total"] = float64(cohort.stats.items.Load())
		v[prefix+"batch_errors_total"] = float64(cohort.stats.batchErrors.Load())
	}
	if h := durableUsageMetrics.health.Load(); h != nil && time.Since(h.checkedAt) <= usageSettlementHealthMaxAge {
		v["modurelay_billing_usage_journal_oldest_pending_seconds"] = h.oldestPendingSeconds
	}
	return v
}
