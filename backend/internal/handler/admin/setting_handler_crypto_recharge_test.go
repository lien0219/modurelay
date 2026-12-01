//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCryptoRechargeSettingsSwitchPersistsAndUpdatesPublicFlag(t *testing.T) {
	const key = "crypto_recharge_enabled"
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{key: "inherit"})
	// Old configuration remains the default until an administrator saves the switch.
	readAdmin := func() map[string]any {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
		h.GetSettings(c)
		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body.Data
	}
	readPublic := func(svc *service.SettingService) any {
		data, err := svc.GetPublicSettingsForInjection(t.Context())
		require.NoError(t, err)
		raw, err := json.Marshal(data)
		require.NoError(t, err)
		var flags map[string]any
		require.NoError(t, json.Unmarshal(raw, &flags))
		return flags[key]
	}
	legacyEnvOn := service.NewSettingService(repo, &config.Config{CryptoRecharge: config.CryptoRechargeConfig{Enabled: true}})
	require.Equal(t, false, readAdmin()[key])
	require.Equal(t, true, readPublic(legacyEnvOn))
	for _, enabled := range []bool{true, false} {
		rec := doUpdateSettings(t, h, map[string]any{key: enabled}, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, enabled, body.Data[key])
		require.Equal(t, strconv.FormatBool(enabled), repo.values[key])
		require.Equal(t, enabled, readAdmin()[key])
		require.Equal(t, enabled, readPublic(legacyEnvOn) == true)
	}
	for _, payload := range []map[string]any{{"risk_control_enabled": true}, {key: nil}} {
		rec := doUpdateSettings(t, h, payload, nil)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotContains(t, repo.lastUpdates, key)
		require.Equal(t, "false", repo.values[key])
	}
}
