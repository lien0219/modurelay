package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type accountHealthCacheStub struct {
	snapshots  map[int64]*AccountHealthSnapshot
	records    []AccountHealthEvent
	getErr     error
	acquireErr error
	acquired   bool
	probeTTL   time.Duration
}

func (s *accountHealthCacheStub) Record(_ context.Context, event AccountHealthEvent, _ AccountHealthPolicy) (*AccountHealthSnapshot, error) {
	s.records = append(s.records, event)
	return s.snapshots[event.AccountID], nil
}

func (s *accountHealthCacheStub) GetBatch(_ context.Context, accountIDs []int64) (map[int64]*AccountHealthSnapshot, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	result := make(map[int64]*AccountHealthSnapshot, len(accountIDs))
	for _, accountID := range accountIDs {
		if snapshot := s.snapshots[accountID]; snapshot != nil {
			result[accountID] = snapshot
		}
	}
	return result, nil
}

func (s *accountHealthCacheStub) AcquireProbe(_ context.Context, _ int64, _ int, ttl time.Duration) (string, bool, error) {
	s.probeTTL = ttl
	if s.acquireErr != nil {
		return "", false, s.acquireErr
	}
	return "probe", s.acquired, nil
}

func (s *accountHealthCacheStub) ReleaseProbe(context.Context, int64, string) error { return nil }

func (s *accountHealthCacheStub) ResetHealth(_ context.Context, id int64, _ time.Duration) (*AccountHealthSnapshot, error) {
	if s.snapshots == nil {
		s.snapshots = make(map[int64]*AccountHealthSnapshot)
	}
	snapshot := &AccountHealthSnapshot{Score: 100, State: AccountHealthStateWarming}
	s.snapshots[id] = snapshot
	return snapshot, nil
}

func TestAccountHealthScoreEnabledDefaultsToTrue(t *testing.T) {
	require.True(t, (&Account{}).HealthScoreEnabled())
	require.True(t, (&Account{Extra: map[string]any{}}).HealthScoreEnabled())
	require.True(t, (&Account{Extra: map[string]any{AccountHealthScoreEnabledExtraKey: true}}).HealthScoreEnabled())
	require.False(t, (&Account{Extra: map[string]any{AccountHealthScoreEnabledExtraKey: false}}).HealthScoreEnabled())
	// Invalid historical values do not silently disable the strategy.
	require.True(t, (&Account{Extra: map[string]any{AccountHealthScoreEnabledExtraKey: "false"}}).HealthScoreEnabled())
}

func TestAccountHealthOptOutKeepsEligibilityAndNeutralRanking(t *testing.T) {
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		1: {Score: 11, State: AccountHealthStateOpen},
		2: {Score: 80, State: AccountHealthStateDegraded},
	}}
	svc := newAccountHealthRateLimitService(cache, true)
	accounts := svc.annotateAccountsWithHealth(context.Background(), []Account{
		{ID: 1, Status: StatusActive, Schedulable: true, Extra: map[string]any{AccountHealthScoreEnabledExtraKey: false}},
		{ID: 2, Status: StatusActive, Schedulable: true},
	})
	require.Len(t, accounts, 2)
	require.True(t, accounts[0].IsSchedulable())
	require.False(t, accounts[0].schedulingHealthEnforced)
	require.Equal(t, 100.0, accountSchedulingHealthScore(&accounts[0]))
	require.Equal(t, 80.0, accountSchedulingHealthScore(&accounts[1]))
	// Disabled accounts must not be limited by stale circuit state.
	_, allowed := svc.acquireAccountHealthProbe(context.Background(), &accounts[0])
	require.True(t, allowed)
}

type accountHealthSwitchAccountRepoStub struct {
	AccountRepository
	account *Account
}

func (s *accountHealthSwitchAccountRepoStub) GetByID(_ context.Context, _ int64) (*Account, error) {
	return s.account, nil
}

func TestHealthSamplingOptOutAndReenable(t *testing.T) {
	ctx := context.Background()
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{}}
	svc := newAccountHealthRateLimitService(cache, true)
	account := &Account{ID: 42, Extra: map[string]any{AccountHealthScoreEnabledExtraKey: false}}
	svc.accountRepo = &accountHealthSwitchAccountRepoStub{account: account}
	svc.ObserveAccountHealthSuccess(ctx, account, 12*time.Millisecond)
	svc.ObserveAccountHealthFailure(ctx, account.ID, errors.New("upstream timeout"))
	require.Empty(t, cache.records, "disabled health strategy must not record samples")

	account.Extra[AccountHealthScoreEnabledExtraKey] = true
	svc.InvalidateAccountHealthEnabled(account.ID)
	svc.ObserveAccountHealthSuccess(ctx, account, 12*time.Millisecond)
	require.Len(t, cache.records, 1, "re-enabling must resume sampling")

	account.Extra[AccountHealthScoreEnabledExtraKey] = false
	svc.InvalidateAccountHealthEnabled(account.ID)
	svc.ObserveAccountHealthFailure(ctx, account.ID, errors.New("upstream timeout"))
	require.Len(t, cache.records, 1, "disabling again must stop sampling")
}

func TestManualResetAccountHealthRestartsAutomaticSampling(t *testing.T) {
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		9: {Score: 17, State: AccountHealthStateOpen, SampleCount: 20, ConsecutiveFailures: 3},
	}}
	svc := newAccountHealthRateLimitService(cache, true)
	old := svc.GetAccountHealthSnapshots(context.Background(), []int64{9})[9]
	require.Equal(t, AccountHealthStateOpen, old.State)
	snapshot, err := svc.ResetAccountHealth(context.Background(), 9)
	require.NoError(t, err)
	require.Equal(t, float64(100), snapshot.Score)
	require.Equal(t, AccountHealthStateWarming, snapshot.State)
	require.Zero(t, snapshot.SampleCount)
	require.Zero(t, snapshot.ConsecutiveFailures)
	fresh := svc.GetAccountHealthSnapshots(context.Background(), []int64{9})[9]
	require.Equal(t, AccountHealthStateWarming, fresh.State, "local cached circuit must be invalidated")
	_, err = svc.ResetAccountHealth(context.Background(), 0)
	require.Error(t, err)
}

func newAccountHealthRateLimitService(cache AccountHealthCache, enforce bool) *RateLimitService {
	cfg := &config.Config{Gateway: config.GatewayConfig{AccountHealth: config.GatewayAccountHealthConfig{
		Enabled:             true,
		EnforcementEnabled:  enforce,
		MinimumSamples:      10,
		DegradedScore:       80,
		OpenScore:           45,
		ConsecutiveFailures: 3,
		BaseCooldownSeconds: 30,
		MaxCooldownSeconds:  600,
		HalfOpenMaxProbes:   1,
		StateTTLSeconds:     86400,
		LocalCacheTTLMS:     500,
	}}}
	svc := NewRateLimitService(nil, nil, cfg, nil, nil)
	svc.SetAccountHealthCache(cache)
	return svc
}

func TestAccountHealthFailureAttribution(t *testing.T) {
	requestScoped := &UpstreamFailoverError{StatusCode: http.StatusBadGateway, Scope: GatewayFailureScopeRequest}
	providerScoped := &UpstreamFailoverError{StatusCode: http.StatusServiceUnavailable, Scope: GatewayFailureScopeProvider}
	rateLimited := &UpstreamFailoverError{StatusCode: http.StatusTooManyRequests}
	clientError := &UpstreamFailoverError{StatusCode: http.StatusBadRequest}
	accountFailure := &UpstreamFailoverError{StatusCode: http.StatusBadGateway, Scope: GatewayFailureScopeAccount}

	require.False(t, shouldPenalizeAccountHealth(context.Background(), requestScoped))
	require.False(t, shouldPenalizeAccountHealth(context.Background(), providerScoped))
	require.False(t, shouldPenalizeAccountHealth(context.Background(), rateLimited))
	require.False(t, shouldPenalizeAccountHealth(context.Background(), clientError))
	require.False(t, shouldPenalizeAccountHealth(context.Background(), context.Canceled))
	require.True(t, shouldPenalizeAccountHealth(context.Background(), accountFailure))
	require.True(t, shouldPenalizeAccountHealth(context.Background(), errors.New("proxy transport failed")))
}

func TestAccountHealthFailureReasonDoesNotPersistRawErrorDetails(t *testing.T) {
	require.Equal(t, "upstream_failure", accountHealthFailureReason(errors.New("request failed for https://secret.example/?token=sensitive")))
	require.Equal(t, "upstream_timeout", accountHealthFailureReason(context.DeadlineExceeded))
	require.Equal(t, "upstream_http_502", accountHealthFailureReason(&UpstreamFailoverError{StatusCode: http.StatusBadGateway}))
}

func TestAnnotateAccountsWithHealthNeverRemovesOpenCircuit(t *testing.T) {
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		1: {Score: 92, State: AccountHealthStateHealthy},
		2: {Score: 30, State: AccountHealthStateOpen, LastFailureReason: "upstream_http_503"},
		3: {Score: 55, State: AccountHealthStateDegraded},
	}}
	svc := newAccountHealthRateLimitService(cache, true)
	accounts := svc.annotateAccountsWithHealth(context.Background(), []Account{{ID: 1}, {ID: 2}, {ID: 3}})

	require.Len(t, accounts, 3, "health scoring must not eliminate usable accounts")
	require.Equal(t, []int64{1, 2, 3}, []int64{accounts[0].ID, accounts[1].ID, accounts[2].ID})
	require.Equal(t, 30.0, accountSchedulingHealthScore(&accounts[1]))
	require.Equal(t, AccountHealthStateOpen, accounts[1].schedulingHealthState)
	require.True(t, svc.accountHealthAllowsWait(&accounts[1]))
	_, allowed := svc.acquireAccountHealthProbe(context.Background(), &accounts[1])
	require.True(t, allowed, "health must not block account slot acquisition")
}

func TestHealthDiagnosticNeverOverridesManualScheduling(t *testing.T) {
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		1: {Score: 17, State: AccountHealthStateOpen},
		2: {Score: 100, State: AccountHealthStateHealthy},
	}}
	svc := newAccountHealthRateLimitService(cache, true)
	accounts := svc.annotateAccountsWithHealth(context.Background(), []Account{
		{ID: 1, Status: StatusActive, Schedulable: true},
		{ID: 2, Status: StatusActive, Schedulable: false},
	})
	require.Len(t, accounts, 2)
	require.True(t, accounts[0].IsSchedulable(), "open diagnostic circuit alone must not block sole eligible account")
	require.False(t, accounts[1].IsSchedulable(), "manual pause must still block a healthy account")
}

func TestHealthSlotAcquisitionNeverUsesProbeLimit(t *testing.T) {
	svc := newAccountHealthRateLimitService(&accountHealthCacheStub{acquired: false}, true)
	acc := &Account{ID: 5}
	acc.setSchedulingHealth(&AccountHealthSnapshot{Score: 10, State: AccountHealthStateOpen}, true)
	_, allowed := svc.acquireAccountHealthProbe(context.Background(), acc)
	require.True(t, allowed, "score must never introduce a hard probe limit")
	acc.setSchedulingHealth(&AccountHealthSnapshot{Score: 20, State: AccountHealthStateHalfOpen}, true)
	_, allowed = svc.acquireAccountHealthProbe(context.Background(), acc)
	require.True(t, allowed, "legacy half-open snapshots must not gate traffic")
}

func TestAnnotateAccountsWithHealthFailsOpenOnCacheError(t *testing.T) {
	cache := &accountHealthCacheStub{getErr: errors.New("redis unavailable")}
	svc := newAccountHealthRateLimitService(cache, true)
	accounts := svc.annotateAccountsWithHealth(context.Background(), []Account{{ID: 1}, {ID: 2}})
	require.Len(t, accounts, 2)
	require.Equal(t, 100.0, accountSchedulingHealthScore(&accounts[0]))
}

func TestFilterByMaxHealthStaysInsidePriorityTier(t *testing.T) {
	highPriorityLowHealth := &Account{ID: 1, Priority: 1}
	highPriorityLowHealth.setSchedulingHealth(&AccountHealthSnapshot{Score: 60, State: AccountHealthStateDegraded}, true)
	highPriorityHighHealth := &Account{ID: 2, Priority: 1}
	highPriorityHighHealth.setSchedulingHealth(&AccountHealthSnapshot{Score: 95, State: AccountHealthStateHealthy}, true)
	lowerPriorityPerfectHealth := &Account{ID: 3, Priority: 2}
	lowerPriorityPerfectHealth.setSchedulingHealth(&AccountHealthSnapshot{Score: 100, State: AccountHealthStateHealthy}, true)

	priorityTier := filterByMinPriority([]accountWithLoad{
		{account: highPriorityLowHealth, loadInfo: &AccountLoadInfo{}},
		{account: lowerPriorityPerfectHealth, loadInfo: &AccountLoadInfo{}},
		{account: highPriorityHighHealth, loadInfo: &AccountLoadInfo{}},
	})
	healthTier := filterByMaxHealth(priorityTier)
	require.Len(t, healthTier, 1)
	require.Equal(t, int64(2), healthTier[0].account.ID)
}

func TestAccountHealthPolicyKeepsMaxCooldownAtLeastBase(t *testing.T) {
	cfg := &config.Config{Gateway: config.GatewayConfig{AccountHealth: config.GatewayAccountHealthConfig{
		Enabled: true, BaseCooldownSeconds: 3600, MaxCooldownSeconds: 1,
	}}}
	policy, enabled, _ := accountHealthPolicyFromConfig(cfg)
	require.True(t, enabled)
	require.GreaterOrEqual(t, policy.MaxCooldown, policy.BaseCooldown)
}

func TestGatewayAccountSlotReleaseWithoutHealthService(t *testing.T) {
	result, err := (&GatewayService{}).tryAcquireAccountSlot(context.Background(), &Account{ID: 1})
	require.NoError(t, err)
	require.True(t, result.Acquired)
	require.NotNil(t, result.ReleaseFunc)
	require.NotPanics(t, result.ReleaseFunc)
}

func TestOpenAIAccountSlotReleaseWithoutHealthService(t *testing.T) {
	result, err := (&OpenAIGatewayService{}).tryAcquireAccountSlot(context.Background(), &Account{ID: 1})
	require.NoError(t, err)
	require.True(t, result.Acquired)
	require.NotNil(t, result.ReleaseFunc)
	require.NotPanics(t, result.ReleaseFunc)
}

func TestObserveOpenAIAccountHealthFailureRecordsUnifiedHealth(t *testing.T) {
	cache := &accountHealthCacheStub{snapshots: map[int64]*AccountHealthSnapshot{
		12: {Score: 80, State: AccountHealthStateDegraded},
	}}
	rateLimitService := newAccountHealthRateLimitService(cache, true)
	gateway := &OpenAIGatewayService{rateLimitService: rateLimitService}
	observedErr := &UpstreamFailoverError{StatusCode: http.StatusBadGateway, Scope: GatewayFailureScopeAccount}

	require.False(t, gateway.ObserveOpenAIAccountHealthFailure(context.Background(), &Account{ID: 12}, observedErr))
	require.Equal(t, []AccountHealthEvent{{
		AccountID:     12,
		FailureReason: "upstream_http_502",
	}}, cache.records)
}
