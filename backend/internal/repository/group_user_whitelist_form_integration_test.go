//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupFormWhitelistAtomicPersistence(t *testing.T) {
	f := newWhitelistFixture(t)
	ctx := context.Background()
	repo := NewGroupRepository(integrationEntClient, integrationDB)
	writer := repo.(service.GroupUserWhitelistWriter)
	policies := NewGroupWhitelistRepository(integrationDB)
	name := fmt.Sprintf("group-form-%d", time.Now().UnixNano())
	group := &service.Group{Name: name, Platform: service.PlatformAnthropic, RateMultiplier: 0.73,
		Status: service.StatusActive, SubscriptionType: service.SubscriptionTypeStandard, IsExclusive: true}
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM groups WHERE name=$1", name) })
	write := service.GroupWhitelistWrite{ActorID: f.user, Config: service.GroupWhitelistUpdate{Enabled: true, Emails: []string{"missing-form-user@example.com"}}}
	require.Error(t, writer.CreateWithUserWhitelist(ctx, group, write))
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM groups WHERE name=$1", name).Scan(&count))
	require.Zero(t, count, "invalid membership must roll back the group insert")

	write.Config.Emails = []string{f.email}
	invalidAccounts := []int64{999999999999}
	write.AccountIDs = &invalidAccounts
	require.Error(t, writer.CreateWithUserWhitelist(ctx, group, write))
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM groups WHERE name=$1", name).Scan(&count))
	require.Zero(t, count, "failed account binding must roll back both the group and policy")
	write.AccountIDs = nil
	require.NoError(t, writer.CreateWithUserWhitelist(ctx, group, write))
	config, err := policies.Get(ctx, group.ID)
	require.NoError(t, err)
	require.True(t, config.Enabled)
	require.EqualValues(t, 1, config.Revision)
	require.Equal(t, f.user, config.Users[0].ID)
	var accountID int64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "INSERT INTO accounts(name,platform,type) VALUES($1,'anthropic','oauth') RETURNING id", name).Scan(&accountID))
	t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM accounts WHERE id=$1", accountID) })
	require.NoError(t, repo.BindAccountsToGroup(ctx, group.ID, []int64{accountID}))

	before, err := repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	changed := *before
	changed.Description = "must roll back"
	changed.RateMultiplier = 9
	// A stale editor must not modify group fields before reporting conflict.
	err = writer.UpdateWithUserWhitelist(ctx, &changed, write)
	require.ErrorIs(t, err, service.ErrGroupWhitelistConflict)
	after, err := repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)

	write.Config.Revision = 1
	write.Config.UserIDs = []int64{999999999999}
	require.Error(t, writer.UpdateWithUserWhitelist(ctx, &changed, write))
	after, err = repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, before, after, "invalid users must roll back the group update")
	unchanged, err := policies.Get(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, config, unchanged)

	changed.Description = "saved with the group"
	changed.RateMultiplier = before.RateMultiplier
	write.Config = service.GroupWhitelistUpdate{Revision: 1, Enabled: false, UserIDs: []int64{f.user, f.second}}
	write.AccountIDs = &invalidAccounts
	require.Error(t, writer.UpdateWithUserWhitelist(ctx, &changed, write))
	after, err = repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, before, after, "failed binding must roll back group fields")
	unchanged, err = policies.Get(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, config, unchanged, "failed binding must roll back membership and revision")
	var retainedAccount int64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT account_id FROM account_groups WHERE group_id=$1", group.ID).Scan(&retainedAccount))
	require.Equal(t, accountID, retainedAccount, "failed replacement must restore the original account bindings")
	validAccounts := []int64{accountID}
	write.AccountIDs = &validAccounts
	require.NoError(t, writer.UpdateWithUserWhitelist(ctx, &changed, write))
	after, err = repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.Equal(t, "saved with the group", after.Description)
	require.Equal(t, 0.73, after.RateMultiplier)
	require.True(t, after.IsExclusive)
	config, err = policies.Get(ctx, group.ID)
	require.NoError(t, err)
	require.False(t, config.Enabled)
	require.Len(t, config.Users, 2, "disabling must preserve the member list")
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT account_id FROM account_groups WHERE group_id=$1", group.ID).Scan(&retainedAccount))
	require.Equal(t, accountID, retainedAccount, "valid account bindings must commit with the policy")
}

func TestGroupFormWhitelistUserLifecycleLockOrder(t *testing.T) {
	for _, create := range []bool{true, false} {
		t.Run(fmt.Sprintf("create=%t", create), func(t *testing.T) {
			f := newWhitelistFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			repo := NewGroupRepository(integrationEntClient, integrationDB)
			writer := repo.(service.GroupUserWhitelistWriter)
			group, err := repo.GetByID(ctx, f.group)
			require.NoError(t, err)
			if create {
				group.ID = 0
				group.Name = fmt.Sprintf("form-lock-%d", time.Now().UnixNano())
				t.Cleanup(func() {
					_, _ = integrationDB.ExecContext(context.Background(), "DELETE FROM groups WHERE name=$1", group.Name)
				})
			}
			lifecycle, err := integrationDB.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = lifecycle.Rollback() }()
			var pid, lockedID int64
			require.NoError(t, lifecycle.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid))
			require.NoError(t, lifecycle.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", f.user).Scan(&lockedID))
			_, err = lifecycle.ExecContext(ctx, "SET LOCAL lock_timeout='1s'")
			require.NoError(t, err)
			done := make(chan error, 1)
			go func() {
				write := service.GroupWhitelistWrite{ActorID: f.second, Config: service.GroupWhitelistUpdate{Enabled: true, Emails: []string{f.email}}}
				if create {
					done <- writer.CreateWithUserWhitelist(ctx, group, write)
				} else {
					done <- writer.UpdateWithUserWhitelist(ctx, group, write)
				}
			}()
			require.Eventually(t, func() bool {
				var blocked bool
				err := integrationDB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))", pid).Scan(&blocked)
				return err == nil && blocked
			}, 5*time.Second, 10*time.Millisecond)
			_, err = lifecycle.ExecContext(ctx, "UPDATE users SET status='inactive' WHERE id=$1", f.user)
			require.NoError(t, err, "group form must lock users before any trigger takes the global revision lock")
			require.NoError(t, lifecycle.Commit())
			require.NoError(t, <-done)
		})
	}
}
