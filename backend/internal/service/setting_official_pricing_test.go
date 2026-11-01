package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type officialPricingToggleRepo struct {
	SettingRepository
	value string
	saved string
	err   error
}

func (r *officialPricingToggleRepo) GetValue(_ context.Context, key string) (string, error) {
	if key != SettingKeyOfficialPricingMVPEnabled {
		return "", errors.New("unexpected key")
	}
	if r.err != nil {
		return "", r.err
	}
	return r.value, nil
}
func (r *officialPricingToggleRepo) Set(_ context.Context, key, value string) error {
	if key != SettingKeyOfficialPricingMVPEnabled {
		return errors.New("unexpected key")
	}
	r.saved = value
	r.value = value
	r.err = nil
	return nil
}
func TestOfficialPricingToggleDefaultOffAndPersistence(t *testing.T) {
	repo := &officialPricingToggleRepo{err: ErrSettingNotFound}
	svc := &SettingService{settingRepo: repo}
	active, err := svc.OfficialPricingMVPEnabled(context.Background())
	require.NoError(t, err)
	require.False(t, active)
	require.NoError(t, svc.SetOfficialPricingMVPEnabled(context.Background(), true))
	require.Equal(t, "true", repo.saved)
	active, err = svc.OfficialPricingMVPEnabled(context.Background())
	require.NoError(t, err)
	require.True(t, active)
	require.NoError(t, svc.SetOfficialPricingMVPEnabled(context.Background(), false))
	require.Equal(t, "false", repo.saved)
}
func TestOfficialPricingToggleFailsClosedOnDBError(t *testing.T) {
	repo := &officialPricingToggleRepo{err: errors.New("offline")}
	svc := &SettingService{settingRepo: repo}
	active, err := svc.OfficialPricingMVPEnabled(context.Background())
	require.Error(t, err)
	require.False(t, active)
}
