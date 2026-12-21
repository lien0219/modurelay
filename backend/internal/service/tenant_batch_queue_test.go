package service

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTenantBatchQueueCoalescesOnlyReadySameTenantWorkAndRotates(t *testing.T) {
	type batch struct {
		user  int64
		items []int
	}
	seen := make(chan batch, 10)
	proceed := make(chan struct{})
	var unblock sync.Once
	q := newTenantBatchQueue(1, tenantBatchLimits{depth: 8, perUser: 3, batchSize: 3}, func(userID int64, items []int) {
		seen <- batch{userID, append([]int(nil), items...)}
		if items[0] == 1 {
			<-proceed
		}
	})
	t.Cleanup(func() { unblock.Do(func() { close(proceed) }); q.close(); q.wait() })
	require.True(t, q.submit(17, 1))
	receive := func() batch {
		t.Helper()
		select {
		case result := <-seen:
			return result
		case <-time.After(time.Second):
			t.Fatal("a ready operation did not run")
			return batch{}
		}
	}
	require.Equal(t, batch{17, []int{1}}, receive(), "one request starts without waiting for a cohort")
	for i := 2; i <= 4; i++ {
		require.True(t, q.submit(17, i))
	}
	require.False(t, q.submit(17, 5), "a hot tenant cannot fill the shared queue")
	require.True(t, q.submit(29, 6))
	unblock.Do(func() { close(proceed) })
	require.Equal(t, batch{29, []int{6}}, receive(), "a waiting cold user goes before a second hot turn")
	require.Equal(t, batch{17, []int{2, 3, 4}}, receive())
	q.close()
	q.wait()
	require.False(t, q.submit(29, 7))
	require.Empty(t, q.tenants, "idle tenant records must not grow with historical users")
}

func TestGroupedTenantBatchQueueHonorsBoundAndWriteBarrier(t *testing.T) {
	type work struct {
		value int
		write bool
	}
	got := make(chan []int, 8)
	allow := make(chan struct{})
	var once sync.Once
	q := newGroupedTenantBatchQueue(1, tenantBatchLimits{depth: 8, perUser: 2, batchSize: 2}, 2, func(batch []work) bool {
		for _, job := range batch {
			if job.write {
				return false
			}
		}
		return true
	}, func(turns []tenantBatchTurn[work]) {
		var group []int
		for _, turn := range turns {
			for _, job := range turn.jobs {
				group = append(group, job.value)
			}
		}
		got <- group
		if group[0] == 1 {
			<-allow
		}
	})
	t.Cleanup(func() { once.Do(func() { close(allow) }); q.close(); q.wait() })
	next := func() []int {
		t.Helper()
		select {
		case x := <-got:
			return x
		case <-time.After(time.Second):
			t.Fatal("queued group never ran")
			return nil
		}
	}
	require.True(t, q.submit(1, work{value: 1}))
	require.Equal(t, []int{1}, next(), "unchanged singleton latency path")
	for i := 2; i <= 7; i++ {
		require.True(t, q.submit(int64(i), work{value: i, write: i == 5}))
	}
	require.True(t, q.submit(2, work{value: 8}))
	once.Do(func() { close(allow) })
	require.Equal(t, []int{2, 8, 3}, next(), "group bound counts tenant turns")
	require.Equal(t, []int{4}, next(), "do not cross the queued writer to fill a read group")
	require.Equal(t, []int{5}, next())
	require.Equal(t, []int{6, 7}, next())
	q.close()
	q.wait()
	require.Empty(t, q.tenants)
}

func batchPending[T any](q *tenantBatchQueue[T]) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.queued
}

func TestTenantBatchQueueWithdrawReadyAndPending(t *testing.T) {
	first := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	var order []int
	q := newTenantBatchQueue(1, tenantBatchLimits{depth: 8, perUser: 4, batchSize: 2}, func(_ int64, batch []*int) {
		if *batch[0] == 1 {
			close(first)
			<-proceed
		}
		for _, v := range batch {
			order = append(order, *v)
		}
	})
	t.Cleanup(func() { once.Do(func() { close(proceed) }); q.close(); q.wait() })
	var ids [10]int
	for i := range ids {
		ids[i] = i
	}
	require.True(t, q.submit(1, &ids[1]))
	<-first
	require.False(t, withdrawTenantJob(q, 1, tenantBatchMain, &ids[1]), "a running job is no longer queued")
	for i := 2; i < 7; i++ {
		require.True(t, q.submit(int64(i), &ids[i]))
	}
	// Same user, other lane. Removing the last ready job must not erase its peer.
	require.True(t, q.submitWithHeadroom(4, &ids[7], tenantBatchReadOnly, 0, 0))
	require.True(t, q.submit(1, &ids[8]))
	require.True(t, q.submit(1, &ids[9]))
	for _, id := range []int{7, 2, 4, 6, 8} {
		lane, user := tenantBatchMain, int64(id)
		if id == 7 {
			lane, user = tenantBatchReadOnly, 4
		}
		if id == 8 {
			user = 1
		}
		require.True(t, withdrawTenantJob(q, user, lane, &ids[id]))
		require.False(t, withdrawTenantJob(q, user, lane, &ids[id]))
	}
	require.Equal(t, 3, batchPending(q))
	once.Do(func() { close(proceed) })
	q.close()
	q.wait()
	require.Equal(t, []int{1, 3, 5, 9}, order)
	require.Zero(t, q.queued)
	require.Empty(t, q.tenants)
	require.Nil(t, q.head)
	require.Nil(t, q.tail)
}
