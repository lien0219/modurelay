//go:build unit

package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

type groupWhitelistWriteStub struct {
	groupRepoStubForAdmin
	write       GroupWhitelistWrite
	atomicCalls int
}

func (r *groupWhitelistWriteStub) CreateWithUserWhitelist(_ context.Context, group *Group, write GroupWhitelistWrite) error {
	r.write = write
	r.atomicCalls++
	group.ID = 88
	return nil
}
func (r *groupWhitelistWriteStub) UpdateWithUserWhitelist(_ context.Context, _ *Group, write GroupWhitelistWrite) error {
	r.write = write
	r.atomicCalls++
	return nil
}

func TestAdminGroupFormUsesAtomicWhitelistWriter(t *testing.T) {
	repo := &groupWhitelistWriteStub{groupRepoStubForAdmin: groupRepoStubForAdmin{getByID: &Group{
		ID: 88, Name: "old", Platform: PlatformAnthropic, Status: StatusActive, RateMultiplier: 0.7,
		SubscriptionType: SubscriptionTypeStandard,
	}}}
	s := &adminServiceImpl{groupRepo: repo}
	write := &GroupWhitelistWrite{ActorID: 7, Config: GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{10, 10}, Emails: []string{" ALICE@example.com "}}}
	_, err := s.CreateGroup(context.Background(), &CreateGroupInput{Name: "new", Platform: PlatformAnthropic, RateMultiplier: 0.7, UserWhitelist: write})
	require.NoError(t, err)
	require.Equal(t, []int64{10}, repo.write.Config.UserIDs)
	require.Equal(t, []string{"alice@example.com"}, repo.write.Config.Emails)
	require.Nil(t, repo.created, "a separate unprotected group insert must never run")
	_, err = s.UpdateGroup(context.Background(), 88, &UpdateGroupInput{Name: "updated", UserWhitelist: write})
	require.NoError(t, err)
	require.Equal(t, 2, repo.atomicCalls)
	require.Nil(t, repo.updated, "group fields and policy share one persistence operation")
}

func TestAdminGroupFormRejectsInvalidWhitelistBeforePersistence(t *testing.T) {
	for _, config := range []GroupWhitelistUpdate{
		{Enabled: true},
		{UserIDs: []int64{-1}},
		{Emails: []string{"invalid"}},
		{Revision: 2},
	} {
		repo := &groupWhitelistWriteStub{}
		s := &adminServiceImpl{groupRepo: repo}
		_, err := s.CreateGroup(context.Background(), &CreateGroupInput{
			Name: "new", RateMultiplier: 1, UserWhitelist: &GroupWhitelistWrite{ActorID: 7, Config: config},
		})
		require.Error(t, err)
		require.Zero(t, repo.atomicCalls)
		require.Nil(t, repo.created)
	}
}

func TestGroupFormWhitelistAuditOmitsMemberDetails(t *testing.T) {
	out := RedactAuditBody([]byte(`{"name":"enterprise","user_whitelist":{"user_ids":[424242],"emails":["private@example.com"]}}`), "application/json")
	require.Contains(t, out, "enterprise")
	require.NotContains(t, out, "424242")
	require.NotContains(t, out, "private@example.com")
}

func TestAdminGroupFormValidatesAccountCopyBeforeWhitelistPersistence(t *testing.T) {
	for _, source := range []int64{88, 99} {
		t.Run(fmt.Sprint(source), func(t *testing.T) {
			repo := &groupWhitelistWriteStub{groupRepoStubForAdmin: groupRepoStubForAdmin{getByIDByID: map[int64]*Group{
				88: {ID: 88, Name: "existing", Platform: PlatformAnthropic, Status: StatusActive, SubscriptionType: SubscriptionTypeStandard},
			}}}
			s := &adminServiceImpl{groupRepo: repo}
			_, err := s.UpdateGroup(context.Background(), 88, &UpdateGroupInput{
				Name: "changed", CopyAccountsFromGroupIDs: []int64{source},
				UserWhitelist: &GroupWhitelistWrite{ActorID: 7, Config: GroupWhitelistUpdate{Enabled: true, UserIDs: []int64{10}}},
			})
			require.Error(t, err)
			require.Zero(t, repo.atomicCalls, "invalid source must not commit the whitelist revision")
		})
	}
}
