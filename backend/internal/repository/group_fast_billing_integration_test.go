//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupForceFastBillingPersistence(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newGroupRepositoryWithSQL(tx.Client(), tx)
	group := &service.Group{
		Name: "force-fast-billing", Platform: service.PlatformOpenAI,
		RateMultiplier: 1, Status: service.StatusActive,
		SubscriptionType:       service.SubscriptionTypeStandard,
		ForceOpenAIFastBilling: true,
	}
	require.NoError(t, repo.Create(ctx, group))
	got, err := repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.True(t, got.ForceOpenAIFastBilling)
	require.False(t, got.ForceOpenAIFast, "local billing must not enable the outbound request policy")

	got.ForceOpenAIFastBilling = false
	require.NoError(t, repo.Update(ctx, got))
	got, err = repo.GetByID(ctx, group.ID)
	require.NoError(t, err)
	require.False(t, got.ForceOpenAIFastBilling)

	// Inserts that omit the new column retain the existing response-aware policy.
	var defaultEnabled bool
	err = scanSingleRow(ctx, tx,
		"INSERT INTO groups (name, platform) VALUES ($1, $2) RETURNING force_openai_fast_billing",
		[]any{"default-fast-billing", service.PlatformOpenAI}, &defaultEnabled)
	require.NoError(t, err)
	require.False(t, defaultEnabled)
}
