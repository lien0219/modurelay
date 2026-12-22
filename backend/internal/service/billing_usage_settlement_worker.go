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
	usageSettlementAppendBudget    = 3 * time.Second
	usageSettlementCaptureWait     = 4 * time.Second
	usageSettlementProjectionDepth = 64
)

type durableUsageContextKey struct{}

type durableUsageTicket struct {
	owner               *durableUsageRuntime
	lane                *durableUsagePublishLane
	userID              int64
	putBack             func()
	refs                atomic.Int32
	captureStarted      atomic.Bool
	completionConfirmed atomic.Bool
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
	publishBatchSize  int
	settleBatchSize   int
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
	admission         config.GatewayAdmissionConfig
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

// DurableUsageCompletionConfirmed is a request-local receipt. A queued job
// or a zero-price placeholder is not a receipt.
func DurableUsageCompletionConfirmed(ctx context.Context) bool {
	t := durableUsageTicketFrom(ctx)
	return t != nil && t.completionConfirmed.Load()
}

func confirmDurableUsageCompletion(ctx context.Context) {
	if t := durableUsageTicketFrom(ctx); t != nil {
		t.completionConfirmed.Store(true)
	}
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
	ticket, err := s.durableUsage.admit(key.User.ID, key.User.Concurrency, time.Now())
	if err != nil {
		return ctx, noopRelease, err
	}
	return context.WithValue(ctx, durableUsageContextKey{}, ticket), sync.OnceFunc(ticket.release), nil
}

func (r *durableUsageRuntime) admit(userID int64, userConcurrency int, now time.Time) (*durableUsageTicket, error) {
	select {
	case <-r.stopped:
		return nil, ErrBillingServiceUnavailable
	default:
	}
	lane := r.regularPublisher
	userLimit := r.cfg.MaxInFlightPerUser
	if r.reservedPublisher != nil && userID == r.admission.ReservedUserID {
		lane = r.reservedPublisher
	} else if r.admission.InstanceBurstLimit > 0 {
		if r.admission.UsesBurstLane(userConcurrency) {
			lane = r.reservedPublisher
			userLimit = min(userLimit, r.admission.BurstUserInstanceLimit)
		} else {
			userLimit = min(userLimit, r.admission.RegularUserInstanceLimit)
		}
	}
	h := r.health.Load()
	if userID <= 0 || lane == nil || h == nil || now.Sub(h.checkedAt) > usageSettlementHealthMaxAge || now.UnixNano() < lane.retryAfter.Load() {
		durableUsageMetrics.unavailable.Add(1)
		return nil, ErrBillingServiceUnavailable
	}
	shard := &r.shards[uint64(userID)%uint64(len(r.shards))]
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if shard.users[userID] >= userLimit || !takeGatewayAdmissionSlot(&lane.active, cap(lane.queue)) {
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
	publish, settle := cfg.DurableUsageBatchSizes()
	return &durableUsageRuntime{
		store: store, cfg: cfg.Billing.DurableUsageSettlement, cache: cache, users: users, deferred: deferred, notify: notify,
		regularPublisher:  newDurableUsagePublishLane(ordinary, &durableUsageMetrics.regularPublisher),
		reservedPublisher: newDurableUsagePublishLane(reserved, &durableUsageMetrics.reservedPublisher),
		admission:         cfg.Gateway.Admission,
		publishBatchSize:  publish,
		settleBatchSize:   settle,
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
	batch := make([]*durableUsageCapture, 0, r.publishBatchSize)
	events := make([]DurableUsageEvent, 0, r.publishBatchSize)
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
		started := time.Now()
		outcomes, err := r.appendUsageWithHandoff(ctx, lane, events)
		if err == nil && len(outcomes) != len(batch) {
			err = ErrBillingServiceUnavailable
		}
		r.cache.observeDispatchSQL(dispatchPublish, started, err)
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

// A lane retains the SAME immutable, already-priced cohort while reconnecting.
// Its tickets stay charged; no extra worker, queue or debit is started. Only
// the repository can certify that an attempt never issued COMMIT.
func (r *durableUsageRuntime) appendUsageWithHandoff(ctx context.Context, lane *durableUsagePublishLane, events []DurableUsageEvent) ([]error, error) {
	budget, cancelBudget := context.WithTimeout(ctx, usageSettlementAppendBudget)
	defer cancelBudget()
	var retried bool
	for delay := 50 * time.Millisecond; ; delay = min(delay*2, 400*time.Millisecond) {
		write, cancel := context.WithTimeout(budget, usageSettlementSQLTimeout)
		outcomes, err := r.store.EnqueueDurableUsageBatch(write, events)
		cancel()
		if !errors.Is(err, ErrDurableUsageAppendBeforeCommit) {
			if retried && err == nil && len(outcomes) == len(events) {
				for _, outcome := range outcomes {
					if outcome == nil {
						durableUsageMetrics.appendRetryRecovered.Add(1)
					}
				}
			}
			return outcomes, err
		}
		lane.retryAfter.Store(time.Now().Add(usageSettlementHealthInterval).UnixNano())
		timer := time.NewTimer(delay)
		select {
		case <-budget.Done():
			timer.Stop()
			return nil, err
		case <-timer.C:
			if budget.Err() != nil {
				return nil, err
			}
		}
		retried = true
		durableUsageMetrics.appendRetryAttempts.Add(1)
	}
}

func (r *durableUsageRuntime) consume(ctx context.Context) {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, usageSettlementSQLTimeout)
		started := time.Now()
		batch, err := r.store.SettleDurableUsageBatch(batchCtx, r.settleBatchSize)
		cancel()
		// Do not use idle polls to declare a busy writer healthy. Admission
		// may slow, but already accepted financial work must always drain.
		if err != nil || batch.Processed > 0 {
			r.cache.observeDispatchSQL(dispatchSettle, started, err)
		}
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
	appendRetryAttempts, appendRetryRecovered                                                                    atomic.Uint64
	regularPublisher, reservedPublisher                                                                          durableUsagePublishMetrics
	projectionDropped                                                                                            atomic.Uint64
	busy, unavailable, healthErrors, workerErrors, projectionErrors, queued, captureErrors, settled, quarantined atomic.Uint64
	inFlight                                                                                                     atomic.Int64
	health                                                                                                       atomic.Pointer[durableUsageHealth]
}

var durableUsageMetrics durableUsageInstanceMetrics

func durableUsageInstanceMetricSnapshot() map[string]float64 {
	v := map[string]float64{
		"modurelay_billing_usage_journal_in_flight":                          float64(durableUsageMetrics.inFlight.Load()),
		"modurelay_billing_usage_journal_accepted_total":                     float64(durableUsageMetrics.queued.Load()),
		"modurelay_billing_usage_journal_append_retry_total":                 float64(durableUsageMetrics.appendRetryAttempts.Load()),
		"modurelay_billing_usage_journal_append_retry_recovered_items_total": float64(durableUsageMetrics.appendRetryRecovered.Load()),
		"modurelay_billing_usage_journal_capture_errors_total":               float64(durableUsageMetrics.captureErrors.Load()),
		"modurelay_billing_usage_journal_admission_busy_total":               float64(durableUsageMetrics.busy.Load()),
		"modurelay_billing_usage_journal_unavailable_total":                  float64(durableUsageMetrics.unavailable.Load()),
		"modurelay_billing_usage_journal_health_errors_total":                float64(durableUsageMetrics.healthErrors.Load()),
		"modurelay_billing_usage_journal_worker_errors_total":                float64(durableUsageMetrics.workerErrors.Load()),
		"modurelay_billing_usage_journal_projection_errors_total":            float64(durableUsageMetrics.projectionErrors.Load()),
		"modurelay_billing_usage_journal_projection_dropped_batches_total":   float64(durableUsageMetrics.projectionDropped.Load()),
		"modurelay_billing_usage_journal_settled_total":                      float64(durableUsageMetrics.settled.Load()),
		"modurelay_billing_usage_journal_quarantined_total":                  float64(durableUsageMetrics.quarantined.Load()),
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
