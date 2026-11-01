package service

import (
	"context"
	"errors"
)

const SettingKeyOfficialPricingMVPEnabled = "official_pricing_mvp_enabled"

// OfficialPricingMVPEnabled fails closed on unavailable storage.
func (s *SettingService) OfficialPricingMVPEnabled(ctx context.Context) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return false, errors.New("settings storage unavailable")
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyOfficialPricingMVPEnabled)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return false, nil
		}
		return false, err
	}
	return raw == "true", nil
}
func (s *SettingService) SetOfficialPricingMVPEnabled(ctx context.Context, enabled bool) error {
	if s == nil || s.settingRepo == nil {
		return errors.New("settings storage unavailable")
	}
	value := "false"
	if enabled {
		value = "true"
	}
	return s.settingRepo.Set(ctx, SettingKeyOfficialPricingMVPEnabled, value)
}
