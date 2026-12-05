//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestSupportEntrySettingsDefaultAndPublicInjection(t *testing.T) {
	for _, value := range []string{"", "true", "false"} {
		t.Run("stored_"+value, func(t *testing.T) {
			values := map[string]string{}
			if value != "" {
				values[SettingKeySupportEntryEnabled] = value
			}
			svc := NewSettingService(&settingPublicRepoStub{values: values}, &config.Config{})
			expected := value != "false"
			require.Equal(t, expected, svc.parseSettings(values).SupportEntryEnabled)
			public, err := svc.GetPublicSettings(context.Background())
			require.NoError(t, err)
			require.Equal(t, expected, public.SupportEntryEnabled)
			injection, err := svc.GetPublicSettingsForInjection(context.Background())
			require.NoError(t, err)
			data, err := json.Marshal(injection)
			require.NoError(t, err)
			var payload map[string]any
			require.NoError(t, json.Unmarshal(data, &payload))
			require.Equal(t, expected, payload["support_entry_enabled"])
		})
	}
}
