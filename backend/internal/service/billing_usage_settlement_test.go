package service

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func durableUsageCaptureFixture(t *testing.T) (*BillingCacheService, *durableUsageRuntime) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, MaxInFlight: 4, MaxInFlightPerUser: 1, MaxPendingAgeSeconds: 5}
	s := NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(s.Stop)
	r := newDurableUsageRuntime(nil, cfg, s, nil, nil, nil)
	r.health.Store(&durableUsageHealth{checkedAt: time.Now()})
	s.durableUsage = r
	return s, r
}

func TestDurableUsageSettlementAdmissionIsolatesHotUserAndUnknownHealth(t *testing.T) {
	s, r := durableUsageCaptureFixture(t)
	hot := &APIKey{ID: 5, User: &User{ID: 42}}
	cold := &APIKey{ID: 6, User: &User{ID: 43}}
	ctx, release, err := s.AdmitDurableUsage(context.Background(), hot)
	require.NoError(t, err)
	require.True(t, DurableUsageCaptureRequested(ctx))
	_, _, err = s.AdmitDurableUsage(context.Background(), &APIKey{ID: 7, User: hot.User})
	require.ErrorIs(t, err, ErrBillingAdmissionBusy, "a second key must not bypass the user's local bound")
	_, done, err := s.AdmitDurableUsage(context.Background(), cold)
	require.NoError(t, err)
	done()
	release()
	release()
	require.Zero(t, r.regularPublisher.active.Load())
	r.health.Store(nil)
	_, _, err = s.AdmitDurableUsage(context.Background(), hot)
	require.ErrorIs(t, err, ErrBillingServiceUnavailable, "unobserved journal health is not an empty queue")
	hot.Quota = 10
	ctx, _, err = s.AdmitDurableUsage(context.Background(), hot)
	require.NoError(t, err)
	require.False(t, DurableUsageCaptureRequested(ctx), "existing key quota accounting is outside the canary")
}

func TestDurableUsageSettlementPublisherOwnsSlotAfterCallerStopsWaiting(t *testing.T) {
	s, r := durableUsageCaptureFixture(t)
	key := &APIKey{ID: 5, User: &User{ID: 42}}
	ctx, release, err := s.AdmitDurableUsage(context.Background(), key)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- r.capture(ctx, DurableUsageEvent{Command: UsageBillingCommand{UserID: 42}}) }()
	var published *durableUsageCapture
	select {
	case published = <-r.regularPublisher.queue:
	case <-time.After(time.Second):
		t.Fatal("publisher did not receive the event")
	}
	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
	release()
	_, _, err = s.AdmitDurableUsage(context.Background(), key)
	require.ErrorIs(t, err, ErrBillingAdmissionBusy, "undrained capture still owns its admission capacity")
	published.ticket.release()
	_, done, err := s.AdmitDurableUsage(context.Background(), key)
	require.NoError(t, err)
	done()
}

func TestDurableUsageSettlementCaptureKeepsSnapshotAndDoesNotFallBack(t *testing.T) {
	s, r := durableUsageCaptureFixture(t)
	user := &User{ID: 42, Email: "must-not-serialize@example.test"}
	key := &APIKey{ID: 5, Key: "must-not-serialize", User: user}
	ctx, release, err := s.AdmitDurableUsage(context.Background(), key)
	require.NoError(t, err)
	defer release()
	hold := uuid.NewString()
	ctx = context.WithValue(ctx, usageBalanceReservationCtxKey{}, hold)
	ctx, cancel := context.WithCancel(ctx)
	cancel() // a measured response is still payable after disconnect
	p := &postUsageBillingParams{User: user, APIKey: key, Account: &Account{ID: 7}, Cost: &CostBreakdown{ActualCost: .200000003, TotalCost: .2}}
	u := &UsageLog{User: user, APIKey: key, Account: p.Account, UserID: 42, APIKeyID: 5, AccountID: 7, RequestID: "stable",
		CreatedAt: time.Now(), ActualCost: p.Cost.ActualCost, TotalCost: .2, Model: "test-model", InputTokens: 1, OutputTokens: 1}
	uncertain := errors.New("lost journal commit ACK")
	observed := make(chan DurableUsageEvent, 1)
	go func() {
		job := <-r.regularPublisher.queue
		observed <- job.event
		job.ticket.release()
		job.ack <- uncertain
	}()
	// Use a separate test check for the envelope without retrying the charge.
	handled, err := tryCaptureDurableUsage(ctx, u, p, &billingDeps{billingCacheService: s})
	require.True(t, handled, "an unconfirmed journal write must not invoke the legacy debit or write a zero log")
	require.ErrorIs(t, err, uncertain)
	select {
	case event := <-observed:
		require.NoError(t, event.Validate())
		require.Equal(t, hold, event.Command.BalanceReservationID)
		require.Equal(t, .2, event.Usage.ActualCost)
		require.Nil(t, event.Usage.User)
		require.Nil(t, event.Usage.APIKey)
		require.Nil(t, event.Usage.Account)
	default:
		t.Fatal("known usage did not enter the journal publisher")
	}
	require.Equal(t, .200000003, u.ActualCost, "legacy snapshot not mutated by queue serialization")
}

func newClusterJournalFixture(t *testing.T, store DurableUsageSettlementStore) (*BillingCacheService, *durableUsageRuntime) {
	t.Helper()
	cfg := &config.Config{}
	cfg.Deployment.Profile = config.DeploymentProfileCluster
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, ReservedUserID: 42, InstanceRegularLimit: 3, InstanceReservedLimit: 1}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{
		Enabled: true, Workers: 1, BatchSize: 8, MaxInFlight: 4, MaxInFlightPerUser: 2, MaxPendingAgeSeconds: 5,
	}
	s := NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(s.Stop)
	r := newDurableUsageRuntime(store, cfg, s, nil, nil, nil)
	s.durableUsage = r
	r.start()
	t.Cleanup(r.stop)
	require.Eventually(t, func() bool { return r.health.Load() != nil }, time.Second, time.Millisecond)
	return s, r
}

func admitJournalTestUser(s *BillingCacheService, userID int64) (context.Context, func(), error) {
	return s.AdmitDurableUsage(context.Background(), &APIKey{ID: userID, User: &User{ID: userID}})
}

func TestClusterDurableUsageReservedAdmissionCannotBorrowOrdinaryCapacity(t *testing.T) {
	s, _ := newClusterJournalFixture(t, &journalLaneTestStore{})
	_, releaseHot, err := admitJournalTestUser(s, 42)
	require.NoError(t, err)
	defer releaseHot()
	_, unexpectedRelease, err := admitJournalTestUser(s, 42)
	defer unexpectedRelease()
	require.ErrorIs(t, err, ErrBillingAdmissionBusy, "reserved tickets must not use the ordinary pool")
	for _, id := range []int64{43, 44, 45} {
		_, release, err := admitJournalTestUser(s, id)
		require.NoError(t, err)
		defer release()
	}
	releaseHot()
	_, unexpectedRelease, err = admitJournalTestUser(s, 46)
	defer unexpectedRelease()
	require.ErrorIs(t, err, ErrBillingAdmissionBusy, "ordinary tickets must not borrow unused reserved space")
	_, release, err := admitJournalTestUser(s, 42)
	require.NoError(t, err)
	release()
}

func TestClusterDurableUsagePublisherAndBackoffIsolateReservedCohort(t *testing.T) {
	store := &journalLaneTestStore{hotEntered: make(chan struct{}), hotUnblock: make(chan struct{})}
	s, r := newClusterJournalFixture(t, store)
	hot, doneHot, err := admitJournalTestUser(s, 42)
	require.NoError(t, err)
	defer doneHot()
	cold, doneCold, err := admitJournalTestUser(s, 43)
	require.NoError(t, err)
	defer doneCold()
	capture := func(ctx context.Context, userID int64) error {
		return r.capture(ctx, DurableUsageEvent{Command: UsageBillingCommand{UserID: userID}})
	}
	hotResult := make(chan error, 1)
	go func() { hotResult <- capture(hot, 42) }()
	select {
	case <-store.hotEntered:
	case <-time.After(time.Second):
		t.Fatal("reserved job did not reach its writer")
	}
	ctx, cancel := context.WithTimeout(cold, 750*time.Millisecond)
	defer cancel()
	require.NoError(t, capture(ctx, 43), "ordinary capture must publish while the reserved SQL operation is still pending")
	close(store.hotUnblock)
	require.ErrorIs(t, <-hotResult, errJournalHotTest)
	doneHot()
	doneCold()
	_, unexpectedRelease, err := admitJournalTestUser(s, 42)
	defer unexpectedRelease()
	require.ErrorIs(t, err, ErrBillingServiceUnavailable, "a failed append temporarily rejects new reserved work")
	_, release, err := admitJournalTestUser(s, 43)
	require.NoError(t, err, "the reserved append failure must not open ordinary admission backoff")
	release()
}

func TestDurableUsageCaptureCannotPublishForAnotherUser(t *testing.T) {
	s, r := durableUsageCaptureFixture(t)
	ctx, done, err := admitJournalTestUser(s, 43)
	require.NoError(t, err)
	defer done()
	err = r.capture(ctx, DurableUsageEvent{Command: UsageBillingCommand{UserID: 42}})
	require.ErrorIs(t, err, ErrInvalidDurableUsageEvent)
	require.Empty(t, r.regularPublisher.queue)
}

var errJournalHotTest = errors.New("reserved write blocked")

type journalLaneTestStore struct {
	hotEntered chan struct{}
	hotUnblock chan struct{}
}

func (*journalLaneTestStore) OldestPendingDurableUsageSeconds(context.Context) (float64, error) {
	return 0, nil
}
func (*journalLaneTestStore) SettleDurableUsageBatch(context.Context, int) (DurableUsageBatchResult, error) {
	return DurableUsageBatchResult{}, nil
}
func (s *journalLaneTestStore) EnqueueDurableUsageBatch(ctx context.Context, events []DurableUsageEvent) ([]error, error) {
	for _, event := range events {
		if event.Command.UserID == 42 && s.hotEntered != nil {
			close(s.hotEntered)
			select {
			case <-s.hotUnblock:
				return nil, errJournalHotTest
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return make([]error, len(events)), nil
}

// Settlement must continue when Redis display repair (or the ordinary pool
// used to load recipient settings) is slow. No notification is a debit ACK.
func TestDurableUsageSettlementContinuesPastBlockedProjection(t *testing.T) {
	projectionStarted := make(chan struct{})
	unblockProjection := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(unblockProjection) }) }
	defer unblock()
	cache := &journalBlockedProjectionCache{enter: projectionStarted, unblock: unblockProjection}
	cfg := &config.Config{}
	billing := NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	consumed := make(chan struct{})
	store := &journalProjectionTestStore{projectionStarted: projectionStarted, consumed: consumed}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Workers: 1, BatchSize: 8}
	r := newDurableUsageRuntime(store, cfg, billing, nil, nil, nil)
	r.start()
	t.Cleanup(r.stop)
	select {
	case <-consumed:
	case <-time.After(time.Second):
		t.Fatal("settlement worker waited for the display projection")
	}
	unblock()
}

type journalBlockedProjectionCache struct {
	BillingCache
	enter   chan struct{}
	unblock <-chan struct{}
}

func (c *journalBlockedProjectionCache) InvalidateUserBalance(context.Context, int64) error {
	close(c.enter)
	<-c.unblock
	return nil
}

type journalProjectionTestStore struct {
	DurableUsageSettlementStore
	calls             atomic.Int32
	projectionStarted <-chan struct{}
	consumed          chan struct{}
}

func (s *journalProjectionTestStore) OldestPendingDurableUsageSeconds(context.Context) (float64, error) {
	return 0, nil
}
func (s *journalProjectionTestStore) SettleDurableUsageBatch(ctx context.Context, _ int) (DurableUsageBatchResult, error) {
	switch s.calls.Add(1) {
	case 1:
		return DurableUsageBatchResult{Processed: 1, Applied: []DurableUsageReceipt{{Command: UsageBillingCommand{UserID: 1, AccountID: 1}}}}, nil
	case 2:
		select {
		case <-s.projectionStarted:
			close(s.consumed)
		case <-ctx.Done():
			return DurableUsageBatchResult{}, ctx.Err()
		}
	}
	return DurableUsageBatchResult{}, nil
}

func TestDurableUsageSettlementSharedBurstProtectsOrdinaryPublisher(t *testing.T) {
	cfg := &config.Config{Deployment: config.DeploymentConfig{Profile: config.DeploymentProfileCluster}}
	cfg.Gateway.Admission = config.GatewayAdmissionConfig{Enabled: true, InstanceRegularLimit: 6, InstanceBurstLimit: 4, RegularUserInstanceLimit: 1, BurstUserInstanceLimit: 3}
	cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, MaxInFlight: 6, MaxInFlightPerUser: 4}
	s := NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(s.Stop)
	r := newDurableUsageRuntime(nil, cfg, s, nil, nil, nil)
	s.durableUsage = r
	r.health.Store(&durableUsageHealth{checkedAt: time.Now()})
	for _, id := range []int64{8, 8, 8, 9} {
		_, done, err := s.AdmitDurableUsage(t.Context(), &APIKey{User: &User{ID: id, Concurrency: 20}})
		require.NoError(t, err)
		defer done()
	}
	_, _, err := s.AdmitDurableUsage(t.Context(), &APIKey{User: &User{ID: 10, Concurrency: 20}})
	require.ErrorIs(t, err, ErrBillingAdmissionBusy)
	for _, id := range []int64{4, 5} {
		_, done, err := s.AdmitDurableUsage(t.Context(), &APIKey{User: &User{ID: id, Concurrency: 1}})
		require.NoError(t, err)
		defer done()
	}
	require.EqualValues(t, 4, r.reservedPublisher.active.Load())
	require.EqualValues(t, 2, r.regularPublisher.active.Load())
}

type reconnectJournalFixture struct {
	journalLaneTestStore
	attempts     atomic.Int32
	first        *DurableUsageEvent
	beforeCommit bool
}

func (s *reconnectJournalFixture) EnqueueDurableUsageBatch(_ context.Context, events []DurableUsageEvent) ([]error, error) {
	if len(events) != 1 {
		return nil, errors.New("unexpected cohort size")
	}
	if s.attempts.Add(1) == 1 {
		first := events[0]
		s.first = &first
		if s.beforeCommit {
			return nil, ErrDurableUsageAppendBeforeCommit
		}
		return nil, errors.New("commit outcome unknown")
	}
	if !reflect.DeepEqual(*s.first, events[0]) {
		return nil, errors.New("append retry changed the priced event")
	}
	return []error{nil}, nil
}

func TestDurableUsagePublisherRecoversOnlyBeforeCommit(t *testing.T) {
	for _, before := range []bool{true, false} {
		name := "known_no_commit"
		if !before {
			name = "unconfirmed_commit"
		}
		t.Run(name, func(t *testing.T) {
			store := &reconnectJournalFixture{beforeCommit: before}
			s, r := newClusterJournalFixture(t, store)
			ctx, done, err := admitJournalTestUser(s, 43)
			require.NoError(t, err)
			defer done()
			err = r.capture(ctx, DurableUsageEvent{Command: UsageBillingCommand{UserID: 43, RequestID: "same", BalanceReservationID: uuid.NewString(), BalanceCost: .2}})
			if before {
				require.NoError(t, err)
				require.EqualValues(t, 2, store.attempts.Load())
			} else {
				require.ErrorContains(t, err, "commit outcome unknown")
				require.EqualValues(t, 1, store.attempts.Load())
			}
		})
	}
}

// The producer's durability window and maximum cohort are independent from
// how many already-persisted jobs a consumer can debit in one transaction.
func TestDurableUsageAutomaticBatchSizesKeepPublicationBounded(t *testing.T) {
	for _, tc := range []struct {
		name              string
		cluster, adaptive bool
		configured        int
		publish, settle   int
	}{
		{name: "standalone", publish: 64, settle: 64},
		{name: "legacy_cluster", cluster: true, publish: 64, settle: 64},
		{name: "adaptive_cluster", cluster: true, adaptive: true, publish: 64, settle: 128},
		{name: "explicit_override", cluster: true, adaptive: true, configured: 8, publish: 8, settle: 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			if tc.cluster {
				cfg.Deployment.Profile = config.DeploymentProfileCluster
			}
			cfg.Billing.InflightReservation.AdaptiveBatchEnabled = tc.adaptive
			cfg.Billing.DurableUsageSettlement = config.DurableUsageSettlementConfig{Enabled: true, Workers: 1, BatchSize: tc.configured, MaxInFlight: 129}
			store := &journalBatchSizeProbe{published: make(chan int, 1), settled: make(chan int, 1)}
			r := newDurableUsageRuntime(store, cfg, nil, nil, nil, nil)
			// Preload without competing with the coalescing timer.
			for i := 0; i < tc.publish+1; i++ {
				ticket := &durableUsageTicket{putBack: func() {}}
				ticket.refs.Store(1)
				r.regularPublisher.queue <- &durableUsageCapture{ticket: ticket, ack: make(chan error, 1)}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			var workers sync.WaitGroup
			workers.Go(func() { r.publish(ctx, r.regularPublisher) })
			workers.Go(func() { r.consume(ctx) })
			defer func() { cancel(); workers.Wait() }()
			select {
			case got := <-store.published:
				require.Equal(t, tc.publish, got)
			case <-ctx.Done():
				t.Fatal("publisher did not submit a batch")
			}
			select {
			case got := <-store.settled:
				require.Equal(t, tc.settle, got)
			case <-ctx.Done():
				t.Fatal("consumer did not request a batch")
			}
		})
	}
}

type journalBatchSizeProbe struct {
	DurableUsageSettlementStore
	published, settled chan int
}

func (s *journalBatchSizeProbe) EnqueueDurableUsageBatch(ctx context.Context, events []DurableUsageEvent) ([]error, error) {
	select {
	case s.published <- len(events):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return make([]error, len(events)), nil
}

func (s *journalBatchSizeProbe) SettleDurableUsageBatch(ctx context.Context, limit int) (DurableUsageBatchResult, error) {
	select {
	case s.settled <- limit:
	case <-ctx.Done():
		return DurableUsageBatchResult{}, ctx.Err()
	}
	return DurableUsageBatchResult{}, nil
}
