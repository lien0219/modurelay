//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type whitelistFixture struct {
	group, other, user, second int64
	email, secondEmail         string
}

func newWhitelistFixture(t *testing.T) whitelistFixture {
	t.Helper()
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	f := whitelistFixture{email: fmt.Sprintf("whitelist-a-%d@example.com", suffix), secondEmail: fmt.Sprintf("whitelist-b-%d@example.com", suffix)}
	require.NoError(t, integrationDB.QueryRowContext(ctx, "INSERT INTO groups(name) VALUES($1) RETURNING id", fmt.Sprintf("whitelist-a-%d", suffix)).Scan(&f.group))
	require.NoError(t, integrationDB.QueryRowContext(ctx, "INSERT INTO groups(name,is_exclusive) VALUES($1,true) RETURNING id", fmt.Sprintf("whitelist-b-%d", suffix)).Scan(&f.other))
	for _, item := range []struct {
		email string
		id    *int64
	}{{f.email, &f.user}, {f.secondEmail, &f.second}} {
		require.NoError(t, integrationDB.QueryRowContext(ctx, "INSERT INTO users(email,password_hash) VALUES($1,'test-only') RETURNING id", item.email).Scan(item.id))
	}
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(context.Background(), "DELETE FROM groups WHERE id IN ($1,$2)", f.group, f.other)
		_, _ = integrationDB.ExecContext(context.Background(), "DELETE FROM users WHERE id IN ($1,$2)", f.user, f.second)
	})
	return f
}

func TestGroupWhitelistDefaultsAndReplay(t *testing.T) {
	f := newWhitelistFixture(t)
	r := NewGroupWhitelistRepository(integrationDB)
	ctx := context.Background()
	config, err := r.Get(ctx, f.group)
	require.NoError(t, err)
	require.False(t, config.Enabled)
	require.Zero(t, config.Revision)
	require.Empty(t, config.Users)
	for range 2 {
		migration, err := migrations.FS.ReadFile("290_group_user_whitelist.sql")
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(ctx, string(migration))
		require.NoError(t, err)
	}
	s := service.NewGroupWhitelistService(r)
	require.NoError(t, s.Refresh(ctx))
	require.NoError(t, s.Check(ctx, f.group, f.user))
	var exclusive bool
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT is_exclusive FROM groups WHERE id=$1", f.other).Scan(&exclusive))
	require.True(t, exclusive, "the migration must not change group types")
}

func TestGroupWhitelistEmailResolutionAndAtomicReplace(t *testing.T) {
	f := newWhitelistFixture(t)
	s := service.NewGroupWhitelistService(NewGroupWhitelistRepository(integrationDB))
	ctx := context.Background()
	users, err := s.ResolveEmails(ctx, []string{" " + f.email + ",\n" + f.secondEmail + ", " + f.email})
	require.NoError(t, err)
	require.Len(t, users, 2)
	_, err = s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, Emails: []string{f.email, "missing@example.com"}})
	require.Error(t, err)
	unchanged, err := s.Get(ctx, f.group)
	require.NoError(t, err)
	require.Zero(t, unchanged.Revision)
	require.False(t, unchanged.Enabled)
	saved, err := s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, Emails: []string{f.email, f.secondEmail}, UserIDs: []int64{f.user, f.user}})
	require.NoError(t, err)
	require.Len(t, saved.Users, 2)
	require.EqualValues(t, 1, saved.Revision)
	require.NoError(t, s.Check(ctx, f.group, f.user))
	require.NoError(t, s.Check(ctx, f.group, f.second))
	var createdBy int64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT created_by FROM group_user_whitelist_members WHERE group_id=$1 AND user_id=$2", f.group, f.second).Scan(&createdBy))
	require.Equal(t, f.user, createdBy)
	_, err = s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, Revision: 1, UserIDs: []int64{f.user, 999999999}})
	require.Error(t, err)
	stillSaved, err := s.Get(ctx, f.group)
	require.NoError(t, err)
	require.Equal(t, saved, stillSaved, "partial invalid input cannot change enabled state or any member")
	_, err = s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, Revision: 1})
	require.Error(t, err, "an empty enabled list must be rejected")
	disabled, err := s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: false, Revision: 1, UserIDs: []int64{f.user, f.second}})
	require.NoError(t, err)
	require.Len(t, disabled.Users, 2, "disabling retains the saved list")
	require.NoError(t, s.Check(ctx, f.group, 999))
}

func TestGroupWhitelistTwoInstancesUserLifecycleAndGroupIsolation(t *testing.T) {
	f := newWhitelistFixture(t)
	r := NewGroupWhitelistRepository(integrationDB)
	first, second := service.NewGroupWhitelistService(r), service.NewGroupWhitelistService(r)
	ctx := context.Background()
	first.Start(ctx)
	second.Start(ctx)
	t.Cleanup(first.Stop)
	t.Cleanup(second.Stop)
	_, err := first.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{f.user, f.second}})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return second.Check(ctx, f.group, 999) != nil }, 2*time.Second, 10*time.Millisecond, "a preexisting disabled snapshot must converge after enablement")
	require.NoError(t, second.Check(ctx, f.group, f.user))
	_, err = first.Replace(ctx, f.other, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{f.second}})
	require.NoError(t, err)
	require.ErrorIs(t, first.Check(ctx, f.other, f.user), service.ErrGroupWhitelistForbidden)
	require.NoError(t, first.Check(ctx, f.group, f.user))
	_, err = integrationDB.ExecContext(ctx, "UPDATE users SET email=$2 WHERE id=$1", f.user, "changed-"+f.email)
	require.NoError(t, err)
	require.NoError(t, first.Check(ctx, f.group, f.user), "email changes do not change ID-based authorization")
	_, err = first.ResolveEmails(ctx, []string{f.email})
	require.Error(t, err, "the old address must no longer identify an account")
	_, err = integrationDB.ExecContext(ctx, "UPDATE users SET status='disabled' WHERE id=$1", f.user)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return second.Check(ctx, f.group, f.user) != nil }, 2*time.Second, 10*time.Millisecond)
	_, err = integrationDB.ExecContext(ctx, "UPDATE users SET deleted_at=NOW() WHERE id=$1", f.second)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return second.Check(ctx, f.group, f.second) != nil }, 2*time.Second, 10*time.Millisecond)
	_, err = integrationDB.ExecContext(ctx, "UPDATE groups SET deleted_at=NOW() WHERE id=$1", f.group)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return second.Check(ctx, f.group, f.user) != nil }, 2*time.Second, 10*time.Millisecond)
}

func TestGroupWhitelistConcurrentAdminsConflict(t *testing.T) {
	f := newWhitelistFixture(t)
	r := NewGroupWhitelistRepository(integrationDB)
	ctx := context.Background()
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for _, userID := range []int64{f.user, f.second} {
		wg.Go(func() {
			_, err := r.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{userID}})
			errors <- err
		})
	}
	wg.Wait()
	close(errors)
	succeeded, conflicted := 0, 0
	for err := range errors {
		if err == nil {
			succeeded++
		} else {
			require.ErrorIs(t, err, service.ErrGroupWhitelistConflict)
			conflicted++
		}
	}
	require.Equal(t, 1, succeeded)
	require.Equal(t, 1, conflicted)
	config, err := r.Get(ctx, f.group)
	require.NoError(t, err)
	require.Len(t, config.Users, 1)
}

func TestGroupWhitelistCapacityRejectsAtomicallyAndIsolatesIncompletePolicies(t *testing.T) {
	f := newWhitelistFixture(t)
	r := &groupWhitelistRepository{db: integrationDB, maxSnapshotMembers: 2}
	ctx := context.Background()
	_, err := r.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{f.user, f.second}})
	require.NoError(t, err)
	_, err = r.Replace(ctx, f.other, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{f.user}})
	require.ErrorIs(t, err, service.ErrGroupWhitelistInvalid, "a save cannot acknowledge a policy that exceeds snapshot capacity")
	unchanged, err := r.Get(ctx, f.other)
	require.NoError(t, err)
	require.Zero(t, unchanged.Revision)
	require.False(t, unchanged.Enabled)
	require.Empty(t, unchanged.Users)

	// Existing user/group lifecycle and out-of-band SQL remain possible. A
	// bounded scan must fence only incomplete enabled groups, not every group.
	_, err = integrationDB.ExecContext(ctx, "INSERT INTO group_user_whitelist_settings(group_id,whitelist_enabled) VALUES($1,true)", f.other)
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, "INSERT INTO group_user_whitelist_members(group_id,user_id) VALUES($1,$2)", f.other, f.user)
	require.NoError(t, err)
	snapshot, err := r.LoadSnapshot(ctx, -1, "")
	require.NoError(t, err)
	require.False(t, snapshot.Groups[f.group].Unavailable)
	require.Len(t, snapshot.Groups[f.group].Members, 2)
	require.True(t, snapshot.Groups[f.other].Unavailable)
	require.Empty(t, snapshot.Groups[f.other].Members)
	state := service.NewGroupWhitelistService(r)
	require.NoError(t, state.Refresh(ctx))
	require.NoError(t, state.Check(ctx, f.group, f.user))
	require.ErrorIs(t, state.Check(ctx, f.other, f.user), service.ErrGroupWhitelistUnavailable)
	// A partial first group must lose its whole map, including already read
	// members. Disabled policies remain usable, and reducing fixes overflow.
	r.maxSnapshotMembers = 1
	require.NoError(t, state.Refresh(ctx))
	// Same revision intentionally reuses the prior snapshot; force a new
	// database identity/version as a real lifecycle change would do.
	_, err = integrationDB.ExecContext(ctx, "UPDATE group_user_whitelist_revision SET revision=revision+1 WHERE id=1")
	require.NoError(t, err)
	require.NoError(t, state.Refresh(ctx))
	require.ErrorIs(t, state.Check(ctx, f.group, f.user), service.ErrGroupWhitelistUnavailable)
	reduced, err := r.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, Revision: 1, UserIDs: []int64{f.user}})
	require.NoError(t, err, "reducing remains possible while total capacity is exceeded")
	_, err = r.Replace(ctx, f.other, f.user, service.GroupWhitelistUpdate{Enabled: false, Revision: 1, UserIDs: []int64{f.user}})
	require.NoError(t, err)
	require.NoError(t, state.Refresh(ctx))
	require.NoError(t, state.Check(ctx, f.group, reduced.Users[0].ID))
	require.NoError(t, state.Check(ctx, f.other, f.second), "disabled groups remain usable without loading retained members")
}

func TestGroupWhitelistRestoredRevisionAndRowIdentity(t *testing.T) {
	f := newWhitelistFixture(t)
	r := NewGroupWhitelistRepository(integrationDB)
	ctx := context.Background()
	_, err := r.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{f.user}})
	require.NoError(t, err)
	before, err := r.LoadSnapshot(ctx, -1, "")
	require.NoError(t, err)
	s := service.NewGroupWhitelistService(r)
	require.NoError(t, s.Refresh(ctx))
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "UPDATE group_user_whitelist_members SET user_id=$2 WHERE group_id=$1", f.group, f.second)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "UPDATE group_user_whitelist_revision SET revision=$1 WHERE id=1", before.Revision)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	restored, err := r.LoadSnapshot(ctx, before.Revision, before.Identity)
	require.NoError(t, err)
	require.NotEqual(t, before.Identity, restored.Identity)
	require.Contains(t, restored.Groups[f.group].Members, f.second)
	require.NotContains(t, restored.Groups[f.group].Members, f.user)
	require.NoError(t, s.Refresh(ctx))
	require.ErrorIs(t, s.Check(ctx, f.group, f.user), service.ErrGroupWhitelistForbidden)
	_, err = integrationDB.ExecContext(ctx, "UPDATE group_user_whitelist_revision SET revision=0 WHERE id=1")
	require.NoError(t, err)
	require.NoError(t, s.Refresh(ctx), "restoring an older counter must not require a process restart")
	require.NoError(t, s.Check(ctx, f.group, f.second))
	current, err := r.LoadSnapshot(ctx, -1, "")
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, "VACUUM FREEZE group_user_whitelist_revision")
	require.NoError(t, err)
	unchanged, err := r.LoadSnapshot(ctx, 0, current.Identity)
	require.NoError(t, err)
	require.Nil(t, unchanged.Groups, "unchanged row identity avoids membership reloads")
}

func TestGroupWhitelistLargeRegisteredMembership(t *testing.T) {
	f := newWhitelistFixture(t)
	ctx := context.Background()
	rows, err := integrationDB.QueryContext(ctx, `INSERT INTO users(email,password_hash)
		SELECT 'whitelist-large-' || $1::text || '-' || n || '@example.com','test-only'
		FROM generate_series(1,$2) n RETURNING id`, time.Now().UnixNano(), service.MaxGroupWhitelistMembers)
	require.NoError(t, err)
	ids := make([]int64, 0, service.MaxGroupWhitelistMembers)
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(context.Background(), "DELETE FROM users WHERE id=ANY($1::bigint[])", pq.Array(ids))
	})
	s := service.NewGroupWhitelistService(NewGroupWhitelistRepository(integrationDB))
	saved, err := s.Replace(ctx, f.group, f.user, service.GroupWhitelistUpdate{Enabled: true, UserIDs: ids})
	require.NoError(t, err)
	require.Len(t, saved.Users, service.MaxGroupWhitelistMembers)
	for _, id := range ids {
		require.NoError(t, s.Check(ctx, f.group, id))
	}
	require.ErrorIs(t, s.Check(ctx, f.group, f.user), service.ErrGroupWhitelistForbidden)
}

func TestGroupWhitelistDatabaseTimeoutFencesAndRecovers(t *testing.T) {
	f := newWhitelistFixture(t)
	ctx := context.Background()
	s := service.NewGroupWhitelistService(NewGroupWhitelistRepository(integrationDB))
	s.Start(ctx)
	t.Cleanup(s.Stop)
	require.NoError(t, s.Check(ctx, f.group, f.user))
	blocker, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	_, err = blocker.ExecContext(ctx, "LOCK TABLE group_user_whitelist_revision IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return s.Check(ctx, f.group, f.user) == service.ErrGroupWhitelistUnavailable
	}, 3*time.Second, 10*time.Millisecond, "a blocked database cannot keep an old disabled policy authorizing indefinitely")
	start := time.Now()
	for range 1000 {
		require.ErrorIs(t, s.Check(ctx, f.group, f.user), service.ErrGroupWhitelistUnavailable)
	}
	require.Less(t, time.Since(start), 100*time.Millisecond, "admission must not wait for the blocked database")
	require.NoError(t, blocker.Rollback())
	require.Eventually(t, func() bool { return s.Check(ctx, f.group, f.user) == nil }, 2*time.Second, 10*time.Millisecond)
}
