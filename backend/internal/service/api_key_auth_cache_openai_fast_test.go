package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotGroupForceOpenAIFastRoundtrip(t *testing.T) {
	for _, policy := range []struct {
		name         string
		forceBilling bool
		free         bool
	}{
		{name: "default"},
		{name: "forced billing", forceBilling: true},
		{name: "free Fast", free: true},
	} {
		t.Run(policy.name, func(t *testing.T) {
			groupID := int64(50)
			apiKey := &APIKey{
				ID: 82, UserID: 40, GroupID: &groupID, Key: "sk-fast-roundtrip", Status: StatusActive,
				User: &User{ID: 40, Status: StatusActive},
				Group: &Group{
					ID: groupID, Name: "fast-roundtrip", Platform: PlatformOpenAI, Status: StatusActive,
					Hydrated: true, ForceOpenAIFast: true,
					ForceOpenAIFastBilling: policy.forceBilling, FreeOpenAIFast: policy.free,
				},
			}
			svc := &APIKeyService{}

			payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), apiKey)})
			require.NoError(t, err)
			var cached APIKeyAuthCacheEntry
			require.NoError(t, json.Unmarshal(payload, &cached))

			materialized, used, err := svc.applyAuthCacheEntry(apiKey.Key, &cached)
			require.NoError(t, err)
			require.True(t, used)
			require.NotNil(t, materialized.Group)
			require.True(t, materialized.Group.Hydrated)
			require.True(t, materialized.Group.ForceOpenAIFast)
			require.Equal(t, policy.forceBilling, materialized.Group.ForceOpenAIFastBilling)
			require.Equal(t, policy.free, materialized.Group.FreeOpenAIFast)
			require.Equal(t, apiKeyAuthSnapshotVersion, cached.Snapshot.Version)
		})
	}
}

func TestAPIKeyAuthSnapshotGroupForceOpenAIUltrafastRoundtrip(t *testing.T) {
	groupID := int64(51)
	apiKey := &APIKey{
		ID: 83, UserID: 40, GroupID: &groupID, Key: "sk-ultrafast-roundtrip", Status: StatusActive,
		User: &User{ID: 40, Status: StatusActive},
		Group: &Group{
			ID: groupID, Name: "ultrafast-roundtrip", Platform: PlatformOpenAI, Status: StatusActive,
			Hydrated: true, ForceOpenAIUltrafast: true,
		},
	}
	svc := &APIKeyService{}

	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), apiKey)})
	require.NoError(t, err)
	require.Contains(t, string(payload), `"force_openai_ultrafast":true`)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))

	materialized, used, err := svc.applyAuthCacheEntry(apiKey.Key, &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.NotNil(t, materialized.Group)
	require.True(t, materialized.Group.ForceOpenAIUltrafast)
	require.False(t, materialized.Group.ForceOpenAIFast)
}
