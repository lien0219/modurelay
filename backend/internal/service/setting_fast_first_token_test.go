package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type fastFirstTokenSettingRepo struct {
	*gatewayTTLSettingRepo
	getMultipleCalls int
	getMultipleErr   error
	setMultipleErr   error
	readContextErr   error
	mu               sync.Mutex
}

func (r *fastFirstTokenSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getMultipleCalls++
	r.readContextErr = ctx.Err()
	if r.getMultipleErr != nil {
		return nil, r.getMultipleErr
	}
	return r.gatewayTTLSettingRepo.GetMultiple(ctx, keys)
}

func (r *fastFirstTokenSettingRepo) SetMultiple(ctx context.Context, values map[string]string) error {
	if r.setMultipleErr != nil {
		return r.setMultipleErr
	}
	return r.gatewayTTLSettingRepo.SetMultiple(ctx, values)
}

func TestSettingFastFirstTokenDisplayDefaultsAndPersistence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		stored  string
		enabled bool
	}{
		{name: "missing"},
		{name: "disabled", stored: "false"},
		{name: "enabled", stored: "true", enabled: true},
		{name: "malformed fails closed", stored: "enabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetGatewayForwardingSettingsCacheForTest(t)
			repo := &gatewayTTLSettingRepo{data: map[string]string{
				SettingKeyOpenAITTFTMode: OpenAITTFTModeVisible,
			}}
			if tc.stored != "" {
				repo.data[SettingKeyFastFirstTokenDisplayEnabled] = tc.stored
			}
			svc := NewSettingService(repo, &config.Config{})
			settings, err := svc.GetAllSettings(t.Context())
			require.NoError(t, err)
			require.Equal(t, tc.enabled, settings.FastFirstTokenDisplayEnabled)
			require.Equal(t, tc.enabled, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
			require.Equal(t, OpenAITTFTModeVisible, svc.GetOpenAITTFTMode(t.Context()))

			settings.FastFirstTokenDisplayEnabled = !tc.enabled
			require.NoError(t, svc.UpdateSettings(t.Context(), settings))
			require.Equal(t, !tc.enabled, repo.data[SettingKeyFastFirstTokenDisplayEnabled] == "true")
			require.Equal(t, !tc.enabled, svc.GetFastFirstTokenDisplayEnabled(t.Context()), "local save must immediately refresh the forwarding cache")
			require.Equal(t, OpenAITTFTModeVisible, svc.GetOpenAITTFTMode(t.Context()))
			persisted, err := NewSettingService(repo, &config.Config{}).GetAllSettings(t.Context())
			require.NoError(t, err)
			require.Equal(t, !tc.enabled, persisted.FastFirstTokenDisplayEnabled)
		})
	}
}

func TestSettingFastFirstTokenDisplayCacheReloadsRemoteWriteAfterExpiry(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	sharedValues := map[string]string{SettingKeyFastFirstTokenDisplayEnabled: "false"}
	localRepo := &fastFirstTokenSettingRepo{gatewayTTLSettingRepo: &gatewayTTLSettingRepo{data: sharedValues}}
	remoteRepo := &gatewayTTLSettingRepo{data: sharedValues}
	svc := NewSettingService(localRepo, &config.Config{})
	require.False(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	initial, ok := gatewayForwardingCache.Load().(*cachedGatewayForwardingSettings)
	require.True(t, ok)
	require.LessOrEqual(t, time.Until(time.Unix(0, initial.expiresAt)), 60*time.Second)

	// A remote process writes the shared DB without replacing this process's cache.
	require.NoError(t, remoteRepo.Set(t.Context(), SettingKeyFastFirstTokenDisplayEnabled, "true"))
	require.False(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.Equal(t, 1, localRepo.getMultipleCalls)
	expired := *initial
	expired.expiresAt = time.Now().Add(-time.Second).UnixNano()
	gatewayForwardingCache.Store(&expired)
	require.True(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.Equal(t, 2, localRepo.getMultipleCalls)
	for range 3 {
		require.True(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	}
	require.Equal(t, 2, localRepo.getMultipleCalls)
}

func TestSettingFastFirstTokenDisplayFailsClosedOnReadOrWriteError(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	repo := &fastFirstTokenSettingRepo{gatewayTTLSettingRepo: &gatewayTTLSettingRepo{data: map[string]string{}}, getMultipleErr: errors.New("database unavailable")}
	svc := NewSettingService(repo, &config.Config{})
	require.False(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.False(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.Equal(t, 1, repo.getMultipleCalls)
	repo.setMultipleErr = errors.New("write failed")
	settings := svc.parseSettings(map[string]string{SettingKeyFastFirstTokenDisplayEnabled: "true"})
	require.ErrorContains(t, svc.UpdateSettings(t.Context(), settings), "write failed")
	require.False(t, svc.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.Empty(t, repo.data[SettingKeyFastFirstTokenDisplayEnabled])

	var nilService *SettingService
	require.False(t, nilService.GetFastFirstTokenDisplayEnabled(t.Context()))
	require.False(t, (&SettingService{}).GetFastFirstTokenDisplayEnabled(t.Context()))
}

func TestSettingFastFirstTokenDisplayConcurrentReadIgnoresCanceledRequest(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	repo := &fastFirstTokenSettingRepo{gatewayTTLSettingRepo: &gatewayTTLSettingRepo{data: map[string]string{SettingKeyFastFirstTokenDisplayEnabled: "true"}}}
	svc := NewSettingService(repo, &config.Config{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var wg sync.WaitGroup
	results := make(chan bool, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- svc.GetFastFirstTokenDisplayEnabled(ctx)
		}()
	}
	wg.Wait()
	close(results)
	for enabled := range results {
		require.True(t, enabled)
	}
	require.Equal(t, 1, repo.getMultipleCalls)
	require.NoError(t, repo.readContextErr)
}

func TestSettingFastFirstTokenDisplayIsNotPublic(t *testing.T) {
	svc := NewSettingService(&gatewayTTLSettingRepo{data: map[string]string{SettingKeyFastFirstTokenDisplayEnabled: "true"}}, &config.Config{})
	public, err := svc.GetPublicSettings(t.Context())
	require.NoError(t, err)
	encoded, err := json.Marshal(public)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "FastFirstTokenDisplay")
	require.NotContains(t, string(encoded), SettingKeyFastFirstTokenDisplayEnabled)
	injected, err := svc.GetPublicSettingsForInjection(t.Context())
	require.NoError(t, err)
	encoded, err = json.Marshal(injected)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), SettingKeyFastFirstTokenDisplayEnabled)
}
