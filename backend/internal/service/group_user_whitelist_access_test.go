package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGroupWhitelistUserAccess(t *testing.T) {
	s, repo := newWhitelistTestService(t)
	ids := []int64{10, 20, 30, 40, 999}
	for _, userID := range []int64{42, 43, 99, 0} {
		got := s.UserAccess(context.Background(), userID, ids)
		require.Len(t, got, len(ids), "denied groups must remain in the result")
		for _, id := range ids {
			require.Equal(t, s.Check(context.Background(), id, userID) == nil, got[id])
		}
	}
	require.EqualValues(t, 1, repo.loads.Load(), "list authorization must not query the repository")
	require.Empty(t, s.UserAccess(context.Background(), 42, nil))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Equal(t, map[int64]bool{10: false, 20: false}, s.UserAccess(ctx, 42, ids[:2]))
	current := s.state.Load()
	s.state.Store(&groupWhitelistState{snapshot: current.snapshot, verifiedAt: time.Now().Add(-3 * time.Second)})
	require.Equal(t, map[int64]bool{10: false, 20: false}, s.UserAccess(context.Background(), 42, ids[:2]))
	require.Equal(t, map[int64]bool{10: false}, NewGroupWhitelistService(repo).UserAccess(context.Background(), 42, ids[:1]))
}

func TestGroupWhitelistUserAccessListHasNoNPlusOne(t *testing.T) {
	for _, count := range []int{1, 100, 10000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ids := make([]int64, count)
			policies := make(map[int64]GroupWhitelistPolicy, count)
			for i := range ids {
				ids[i] = int64(i + 1)
				policies[ids[i]] = GroupWhitelistPolicy{Enabled: i%2 == 0, Members: map[int64]struct{}{42: {}}}
			}
			repo := &whitelistRepositoryStub{snapshot: &GroupWhitelistSnapshot{Revision: 1, Groups: policies}}
			s := NewGroupWhitelistService(repo)
			require.NoError(t, s.Refresh(context.Background()))
			for range 5 {
				got := s.UserAccess(context.Background(), 42, ids)
				require.Len(t, got, count)
				for _, id := range ids {
					require.True(t, got[id])
				}
			}
			require.EqualValues(t, 1, repo.loads.Load(), "only the initial snapshot may perform I/O")
		})
	}
}

func TestGroupWhitelistUserAccessUsesOneSnapshot(t *testing.T) {
	s, _ := newWhitelistTestService(t)
	ids := make([]int64, 1000)
	states := make([]*groupWhitelistState, 2)
	for n := range states {
		policies := make(map[int64]GroupWhitelistPolicy, len(ids))
		for i := range ids {
			ids[i] = int64(i + 1)
			policies[ids[i]] = GroupWhitelistPolicy{Enabled: true, Members: map[int64]struct{}{int64(42 + n): {}}}
		}
		states[n] = &groupWhitelistState{snapshot: &GroupWhitelistSnapshot{Groups: policies}, verifiedAt: time.Now()}
	}
	s.state.Store(states[0])
	var workers sync.WaitGroup
	workers.Go(func() {
		for i := range 2000 {
			s.state.Store(states[i%2])
		}
	})
	for range 100 {
		got := s.UserAccess(context.Background(), 42, ids)
		for _, id := range ids {
			require.Equal(t, got[ids[0]], got[id], "a single response cannot mix policy revisions")
		}
	}
	workers.Wait()
}

func BenchmarkGroupWhitelistUserAccess(b *testing.B) {
	for _, count := range []int{10, 1000, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			ids := make([]int64, count)
			policies := make(map[int64]GroupWhitelistPolicy, count)
			for i := range ids {
				ids[i] = int64(i + 1)
				policies[ids[i]] = GroupWhitelistPolicy{Enabled: true, Members: map[int64]struct{}{42: {}}}
			}
			s := NewGroupWhitelistService(nil)
			// A future lease keeps the benchmark independent of its run duration.
			s.state.Store(&groupWhitelistState{snapshot: &GroupWhitelistSnapshot{Groups: policies}, verifiedAt: time.Now().Add(time.Hour)})
			b.ReportAllocs()
			for b.Loop() {
				if !s.UserAccess(context.Background(), 42, ids)[ids[count-1]] {
					b.Fatal("authorized group lost")
				}
			}
		})
	}
}
