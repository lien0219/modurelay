//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminGroupForceFastBillingPlatformAndCache(t *testing.T) {
	for _, platform := range []string{PlatformOpenAI, PlatformComposite, PlatformAnthropic} {
		t.Run(platform, func(t *testing.T) {
			repo := &groupRepoStubForAdmin{}
			invalidator := &authCacheInvalidatorStub{}
			svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
			created, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
				Name: "force-fast", Platform: platform, RateMultiplier: 1, ForceOpenAIFastBilling: true,
			})
			require.NoError(t, err)
			require.Equal(t, platform != PlatformAnthropic, created.ForceOpenAIFastBilling)
			repo.getByID = created
			disabled := false
			updated, err := svc.UpdateGroup(context.Background(), created.ID, &UpdateGroupInput{ForceOpenAIFastBilling: &disabled})
			require.NoError(t, err)
			require.False(t, updated.ForceOpenAIFastBilling)
			require.Equal(t, []int64{created.ID}, invalidator.groupIDs)
		})
	}
}

func TestAdminGroupForceFastBillingRejectsFreeFastConflict(t *testing.T) {
	repo := &groupRepoStubForAdmin{}
	svc := &adminServiceImpl{groupRepo: repo}
	_, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
		Name: "conflicting-fast", Platform: PlatformOpenAI, RateMultiplier: 1,
		ForceOpenAIFastBilling: true, FreeOpenAIFast: true,
	})
	require.ErrorContains(t, err, "cannot both be enabled")
	require.Nil(t, repo.created)

	repo.getByID = &Group{ID: 42, Name: "free-fast", Platform: PlatformOpenAI, Status: StatusActive, FreeOpenAIFast: true}
	enabled := true
	_, err = svc.UpdateGroup(context.Background(), 42, &UpdateGroupInput{ForceOpenAIFastBilling: &enabled})
	require.ErrorContains(t, err, "cannot both be enabled")
	require.Nil(t, repo.updated)
}
