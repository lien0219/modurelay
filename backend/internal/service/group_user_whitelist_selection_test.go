package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGroupWhitelistUserSelection(t *testing.T) {
	s, repo := newWhitelistTestService(t)
	for _, userID := range []int64{42, 43, 99} {
		got := s.UserSelection(context.Background(), userID, []int64{10, 20, 30, 40, 999})
		require.Len(t, got, 5)
		for _, id := range []int64{10, 20, 30, 40} {
			require.True(t, got[id].Known)
			require.Equal(t, id != 10, got[id].Enabled)
			require.Equal(t, s.Check(context.Background(), id, userID) == nil, got[id].Allowed)
		}
		require.False(t, got[999].Known)
		require.False(t, got[999].Allowed)
	}
	require.EqualValues(t, 1, repo.loads.Load())
	require.Empty(t, s.UserSelection(context.Background(), 0, []int64{10, 20}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Equal(t, map[int64]GroupWhitelistSelection{10: {}, 20: {}}, s.UserSelection(ctx, 42, []int64{10, 20}))
}

func TestGroupWhitelistUserSelectionStaleMetadataCannotAuthorize(t *testing.T) {
	s, repo := newWhitelistTestService(t)
	current := s.state.Load()
	s.state.Store(&groupWhitelistState{snapshot: current.snapshot, verifiedAt: time.Now().Add(-3 * time.Second)})
	got := s.UserSelection(context.Background(), 42, []int64{10, 20})
	require.Equal(t, GroupWhitelistSelection{Known: true, Enabled: false, Allowed: false}, got[10])
	require.Equal(t, GroupWhitelistSelection{Known: true, Enabled: true, Allowed: false}, got[20])
	got = NewGroupWhitelistService(repo).UserSelection(context.Background(), 42, []int64{20})
	require.Equal(t, GroupWhitelistSelection{}, got[20])
}

func TestGroupWhitelistUserSelectionHasNoNPlusOne(t *testing.T) {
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
				got := s.UserSelection(context.Background(), 42, ids)
				require.Len(t, got, count)
				for i, id := range ids {
					require.Equal(t, GroupWhitelistSelection{Known: true, Enabled: i%2 == 0, Allowed: true}, got[id])
				}
			}
			require.EqualValues(t, 1, repo.loads.Load(), "only the existing snapshot refresh may perform I/O")
		})
	}
}

func TestGroupWhitelistUserSelectionUsesOneSnapshot(t *testing.T) {
	s := NewGroupWhitelistService(nil)
	ids := make([]int64, 1000)
	states := make([]*groupWhitelistState, 2)
	for n := range states {
		policies := make(map[int64]GroupWhitelistPolicy, len(ids))
		for i := range ids {
			ids[i] = int64(i + 1)
			policies[ids[i]] = GroupWhitelistPolicy{Enabled: n == 1}
		}
		states[n] = &groupWhitelistState{snapshot: &GroupWhitelistSnapshot{Groups: policies}, verifiedAt: time.Now().Add(time.Hour)}
	}
	s.state.Store(states[0])
	var worker sync.WaitGroup
	worker.Go(func() {
		for i := range 2000 {
			s.state.Store(states[i%2])
		}
	})
	for range 50 {
		got := s.UserSelection(context.Background(), 42, ids)
		for _, id := range ids {
			require.Equal(t, got[ids[0]], got[id])
			require.NotEqual(t, got[id].Enabled, got[id].Allowed)
		}
	}
	worker.Wait()
}

func BenchmarkGroupWhitelistUserSelection(b *testing.B) {
	for _, count := range []int{10, 1000, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			ids := make([]int64, count)
			policies := make(map[int64]GroupWhitelistPolicy, count)
			for i := range ids {
				ids[i] = int64(i + 1)
				policies[ids[i]] = GroupWhitelistPolicy{Enabled: true, Members: map[int64]struct{}{42: {}}}
			}
			s := NewGroupWhitelistService(nil)
			s.state.Store(&groupWhitelistState{snapshot: &GroupWhitelistSnapshot{Groups: policies}, verifiedAt: time.Now().Add(time.Hour)})
			b.ReportAllocs()
			for b.Loop() {
				if !s.UserSelection(context.Background(), 42, ids)[ids[count-1]].Allowed {
					b.Fatal("authorized group lost")
				}
			}
		})
	}
}
