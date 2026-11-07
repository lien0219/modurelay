package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type whitelistRepositoryStub struct {
	GroupWhitelistRepository
	mu       sync.Mutex
	snapshot *GroupWhitelistSnapshot
	err      error
	loads    atomic.Int64
}

func (r *whitelistRepositoryStub) LoadSnapshot(_ context.Context, known int64, knownIdentity string) (*GroupWhitelistSnapshot, error) {
	r.loads.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if r.snapshot != nil && r.snapshot.Revision == known && r.snapshot.Identity == knownIdentity {
		return &GroupWhitelistSnapshot{Revision: known, Identity: knownIdentity}, nil
	}
	return r.snapshot, nil
}

func newWhitelistTestService(t testing.TB) (*GroupWhitelistService, *whitelistRepositoryStub) {
	t.Helper()
	r := &whitelistRepositoryStub{snapshot: &GroupWhitelistSnapshot{
		Revision: 1,
		Groups: map[int64]GroupWhitelistPolicy{
			10: {Enabled: false, Members: map[int64]struct{}{99: {}}},
			20: {Enabled: true, Members: map[int64]struct{}{42: {}, 43: {}}},
			30: {Enabled: true, Members: map[int64]struct{}{}},
			40: {Enabled: true, Unavailable: true, Members: map[int64]struct{}{42: {}}},
		},
	}}
	s := NewGroupWhitelistService(r)
	require.NoError(t, s.Refresh(context.Background()))
	return s, r
}

func TestGroupWhitelistAdmission(t *testing.T) {
	s, r := newWhitelistTestService(t)
	for _, tc := range []struct {
		name  string
		group int64
		user  int64
		err   error
	}{
		{"disabled ignores saved members", 10, 42, nil},
		{"disabled allows nonmember", 10, 999, nil},
		{"enabled first member", 20, 42, nil},
		{"enabled second member", 20, 43, nil},
		{"enabled nonmember", 20, 99, ErrGroupWhitelistForbidden},
		{"another group's member", 30, 42, ErrGroupWhitelistForbidden},
		{"unknown group", 999, 42, ErrGroupWhitelistForbidden},
		{"forged zero user", 20, 0, ErrGroupWhitelistForbidden},
		{"incomplete enabled policy cannot authorize", 40, 42, ErrGroupWhitelistUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) { require.ErrorIs(t, s.Check(context.Background(), tc.group, tc.user), tc.err) })
	}
	require.EqualValues(t, 1, r.loads.Load(), "admission must never query SQL or Redis")
}

func TestGroupWhitelistUnknownOrStaleStateFailsClosed(t *testing.T) {
	s, r := newWhitelistTestService(t)
	current := s.state.Load()
	s.state.Store(&groupWhitelistState{snapshot: current.snapshot, verifiedAt: time.Now().Add(-3 * time.Second)})
	require.ErrorIs(t, s.Check(context.Background(), 10, 42), ErrGroupWhitelistUnavailable, "a stale disabled flag cannot bypass a newly enabled policy")
	require.ErrorIs(t, s.Check(context.Background(), 20, 42), ErrGroupWhitelistUnavailable)
	r.err = errors.New("database unavailable")
	require.Error(t, s.Refresh(context.Background()))
	require.ErrorIs(t, s.Check(context.Background(), 20, 42), ErrGroupWhitelistUnavailable)
	require.ErrorIs(t, NewGroupWhitelistService(r).Check(context.Background(), 10, 42), ErrGroupWhitelistUnavailable)
}

func TestGroupWhitelistRefreshRevokesAndRestores(t *testing.T) {
	s, r := newWhitelistTestService(t)
	r.snapshot = &GroupWhitelistSnapshot{Revision: 2, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: true, Members: map[int64]struct{}{43: {}}}}}
	require.NoError(t, s.Refresh(context.Background()))
	require.ErrorIs(t, s.Check(context.Background(), 20, 42), ErrGroupWhitelistForbidden)
	require.NoError(t, s.Check(context.Background(), 20, 43))
	// A matching database revision renews the lease without reloading members.
	require.NoError(t, s.Refresh(context.Background()))
	require.NoError(t, s.Check(context.Background(), 20, 43))
	r.snapshot = &GroupWhitelistSnapshot{Revision: 3, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: false}}}
	require.NoError(t, s.Refresh(context.Background()))
	require.NoError(t, s.Check(context.Background(), 20, 42))
	r.snapshot = &GroupWhitelistSnapshot{Revision: 2, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: false}}}
	require.Error(t, s.Refresh(context.Background()), "a regressed revision cannot overwrite newer authorization")
	r.snapshot = &GroupWhitelistSnapshot{Revision: 4}
	require.Error(t, s.Refresh(context.Background()), "missing policy data must not be interpreted as disabled")
}

func TestGroupWhitelistDatabaseRestoreReloadsEvenWhenRevisionIsReused(t *testing.T) {
	s, r := newWhitelistTestService(t)
	for _, revision := range []int64{1, 0} {
		r.snapshot = &GroupWhitelistSnapshot{Revision: revision, Identity: fmt.Sprintf("restored-%d", revision), Groups: map[int64]GroupWhitelistPolicy{
			20: {Enabled: true, Members: map[int64]struct{}{43: {}}},
		}}
		require.NoError(t, s.Refresh(context.Background()))
		require.ErrorIs(t, s.Check(context.Background(), 20, 42), ErrGroupWhitelistForbidden, "a restored row with a reused numeric revision cannot reuse the old policy")
		require.NoError(t, s.Check(context.Background(), 20, 43))
	}
}

func TestGroupWhitelistConcurrentReadAndReplacement(t *testing.T) {
	s, r := newWhitelistTestService(t)
	var readers sync.WaitGroup
	for range 16 {
		readers.Go(func() {
			for range 2000 {
				err := s.Check(context.Background(), 20, 42)
				if err != nil && !errors.Is(err, ErrGroupWhitelistForbidden) {
					t.Errorf("unexpected admission error: %v", err)
					return
				}
			}
		})
	}
	for revision := int64(2); revision < 42; revision++ {
		members := map[int64]struct{}{}
		if revision%2 != 0 {
			members[42] = struct{}{}
		}
		r.mu.Lock()
		r.snapshot = &GroupWhitelistSnapshot{Revision: revision, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: true, Members: members}}}
		r.mu.Unlock()
		require.NoError(t, s.Refresh(context.Background()))
	}
	readers.Wait()
	r.snapshot = &GroupWhitelistSnapshot{Revision: 42, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: true}}}
	require.NoError(t, s.Refresh(context.Background()))
	for range 1000 {
		require.ErrorIs(t, s.Check(context.Background(), 20, 42), ErrGroupWhitelistForbidden, "new reads after snapshot publication must use the new policy")
	}
}

func TestGroupWhitelistDoesNotGrantExistingGroupAccess(t *testing.T) {
	s, _ := newWhitelistTestService(t)
	u := &User{ID: 42, Status: StatusActive}
	require.NoError(t, s.Check(context.Background(), 20, u.ID))
	require.False(t, u.CanBindGroup(20, true), "whitelist membership does not grant exclusive access")
	require.True(t, u.CanBindGroup(20, false), "whitelist does not hide public groups")
	u.RestrictPublicGroups = true
	require.False(t, u.CanBindGroup(20, false), "original restricted public access remains authoritative")
}

func TestGroupWhitelistBillingAdmissionBeforeSimpleModeAndQuota(t *testing.T) {
	s, _ := newWhitelistTestService(t)
	billing := &BillingCacheService{groupWhitelist: s, cfg: &config.Config{RunMode: config.RunModeSimple}}
	u := &User{ID: 42, Status: StatusActive}
	key := &APIKey{UserID: u.ID, User: u, Group: &Group{ID: 20}}
	require.NoError(t, billing.CheckBillingEligibility(context.Background(), u, key, key.Group, nil, PlatformOpenAI))
	require.ErrorIs(t, billing.CheckBillingEligibility(context.Background(), u, key, &Group{ID: 30}, nil, PlatformAnthropic), ErrGroupWhitelistForbidden, "a changed billing group must be reauthorized before any quota or balance work")
	u.Role = RoleAdmin
	require.ErrorIs(t, billing.CheckBillingEligibility(context.Background(), u, key, &Group{ID: 30}, nil, PlatformAnthropic), ErrGroupWhitelistForbidden, "administrators have no invocation bypass")
}

func TestGroupWhitelistNonInvocationPreservesExistingBillingChecks(t *testing.T) {
	s, _ := newWhitelistTestService(t)
	billing := &BillingCacheService{groupWhitelist: s, cfg: &config.Config{RunMode: config.RunModeSimple}}
	u := &User{ID: 99, Status: StatusActive}
	key := &APIKey{UserID: u.ID, User: u, Group: &Group{ID: 20}}
	ctx := WithGroupWhitelistNonInvocation(context.Background())
	require.NoError(t, billing.CheckBillingEligibility(ctx, u, key, key.Group, nil, PlatformGrok))
	require.ErrorIs(t, billing.CheckBillingEligibility(context.Background(), u, key, key.Group, nil, PlatformGrok), ErrGroupWhitelistForbidden)
}

func TestGroupWhitelistNormalizeEmails(t *testing.T) {
	got, err := NormalizeGroupWhitelistEmails([]string{" A@Example.com, b@example.com\nA@example.com ", "c@example.com"})
	require.NoError(t, err)
	require.Equal(t, []string{"a@example.com", "b@example.com", "c@example.com"}, got)
	for _, input := range []string{"bad", "a@@example.com", "Name <a@example.com>", "a@example.com trailing", "a@example.com\x00"} {
		_, err := NormalizeGroupWhitelistEmails([]string{input})
		require.Error(t, err, input)
	}
	tooMany := make([]string, MaxGroupWhitelistEmailBatch+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("u%d@example.com", i)
	}
	_, err = NormalizeGroupWhitelistEmails(tooMany)
	require.Error(t, err)
}

func BenchmarkGroupWhitelist(b *testing.B) {
	for _, tc := range []struct {
		name        string
		group, user int64
	}{
		{"disabled", 10, 999}, {"enabled_hit", 20, 42}, {"enabled_denied", 20, 999},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s, _ := newWhitelistTestService(b)
			s.Start(context.Background())
			b.Cleanup(s.Stop)
			b.ReportAllocs()
			for b.Loop() {
				_ = s.Check(context.Background(), tc.group, tc.user)
			}
		})
	}
	b.Run("enabled_10000_members_p95", func(b *testing.B) {
		s, repo := newWhitelistTestService(b)
		members := make(map[int64]struct{}, MaxGroupWhitelistMembers)
		for id := int64(1); id <= MaxGroupWhitelistMembers; id++ {
			members[id] = struct{}{}
		}
		repo.snapshot = &GroupWhitelistSnapshot{Revision: 2, Groups: map[int64]GroupWhitelistPolicy{20: {Enabled: true, Members: members}}}
		s.Start(context.Background())
		b.Cleanup(s.Stop)
		samples := make([]int64, 10000)
		for i := range samples {
			start := time.Now()
			_ = s.Check(context.Background(), 20, int64(i+1))
			samples[i] = time.Since(start).Nanoseconds()
		}
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		b.ReportAllocs()
		for b.Loop() {
			_ = s.Check(context.Background(), 20, 42)
		}
		// The first Loop call resets custom metrics along with the timer.
		b.ReportMetric(float64(samples[9500]), "p95-ns")
	})
}
