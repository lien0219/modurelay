package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const fastFirstTokenDisplaySetting = "fast_first_token_display_enabled"

func getFastFirstTokenDisplaySettings(t *testing.T, h *SettingHandler) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
	h.GetSettings(c)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Data
}

func TestSettingsFastFirstTokenDisplayDefaultsFalse(t *testing.T) {
	h, _ := newStepUpSwitchTestHandler(t, map[string]string{})
	settings := getFastFirstTokenDisplaySettings(t, h)
	require.Contains(t, settings, fastFirstTokenDisplaySetting)
	require.Equal(t, false, settings[fastFirstTokenDisplaySetting])
}

func TestUpdateSettingsFastFirstTokenDisplayPartialPayload(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		"openai_ttft_mode": "visible",
		"site_name":        "Example Gateway",
	})

	rec := doUpdateSettings(t, h, map[string]any{fastFirstTokenDisplaySetting: true}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "true", repo.values[fastFirstTokenDisplaySetting])
	require.Equal(t, true, getFastFirstTokenDisplaySettings(t, h)[fastFirstTokenDisplaySetting])
	require.Equal(t, "visible", repo.values["openai_ttft_mode"])
	require.Equal(t, "Example Gateway", repo.values["site_name"])

	rec = doUpdateSettings(t, h, map[string]any{"site_name": "Updated Gateway"}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "true", repo.values[fastFirstTokenDisplaySetting])

	rec = doUpdateSettings(t, h, map[string]any{fastFirstTokenDisplaySetting: false}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "false", repo.values[fastFirstTokenDisplaySetting])
	require.Equal(t, false, getFastFirstTokenDisplaySettings(t, h)[fastFirstTokenDisplaySetting])
	require.Equal(t, "visible", repo.values["openai_ttft_mode"])
}

func TestUpdateSettingsFirstTokenResponseMatchesSavedSettings(t *testing.T) {
	tests := []struct {
		name          string
		storedEnabled string
		storedMode    string
		payload       map[string]any
		wantEnabled   bool
		wantMode      string
	}{
		{
			name: "enable display preserves mode", storedEnabled: "false", storedMode: "visible",
			payload:     map[string]any{fastFirstTokenDisplaySetting: true},
			wantEnabled: true, wantMode: "visible",
		},
		{
			name: "disable display preserves mode", storedEnabled: "true", storedMode: "visible",
			payload:     map[string]any{fastFirstTokenDisplaySetting: false},
			wantEnabled: false, wantMode: "visible",
		},
		{
			name: "visible mode preserves display", storedEnabled: "true", storedMode: "semantic",
			payload:     map[string]any{"openai_ttft_mode": "visible"},
			wantEnabled: true, wantMode: "visible",
		},
		{
			name: "semantic mode preserves display", storedEnabled: "true", storedMode: "visible",
			payload:     map[string]any{"openai_ttft_mode": "semantic"},
			wantEnabled: true, wantMode: "semantic",
		},
		{
			name: "unrelated update preserves both", storedEnabled: "true", storedMode: "visible",
			payload:     map[string]any{"site_name": "Updated Gateway"},
			wantEnabled: true, wantMode: "visible",
		},
		{
			name:        "unconfigured settings return defaults",
			payload:     map[string]any{"site_name": "Updated Gateway"},
			wantEnabled: false, wantMode: "semantic",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newStepUpSwitchTestHandler(t, map[string]string{
				fastFirstTokenDisplaySetting: tt.storedEnabled,
				"openai_ttft_mode":           tt.storedMode,
			})
			rec := doUpdateSettings(t, h, tt.payload, nil)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var updated struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))
			fetched := getFastFirstTokenDisplaySettings(t, h)

			require.Equal(t, tt.wantEnabled, fetched[fastFirstTokenDisplaySetting], "GET display setting")
			require.Equal(t, tt.wantMode, fetched["openai_ttft_mode"], "GET TTFT mode")
			require.Equal(t, tt.wantEnabled, updated.Data[fastFirstTokenDisplaySetting], "PUT display setting")
			require.Equal(t, tt.wantMode, updated.Data["openai_ttft_mode"], "PUT TTFT mode")
		})
	}
}

func TestSettingsFastFirstTokenDisplayAuditsChange(t *testing.T) {
	h, _ := newStepUpSwitchTestHandler(t, map[string]string{})
	before, err := h.settingService.GetAllSettings(t.Context())
	require.NoError(t, err)
	rec := doUpdateSettings(t, h, map[string]any{fastFirstTokenDisplaySetting: true}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	after, err := h.settingService.GetAllSettings(t.Context())
	require.NoError(t, err)
	changed := diffSettings(before, after, nil, nil, UpdateSettingsRequest{})
	require.Contains(t, changed, fastFirstTokenDisplaySetting)
	require.NotContains(t, diffSettings(after, after, nil, nil, UpdateSettingsRequest{}), fastFirstTokenDisplaySetting)
}

func TestSettingsFastFirstTokenDisplayRequiresAdminAuthentication(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{fastFirstTokenDisplaySetting: "false"})
	router := gin.New()
	auth := middleware.NewAdminAuthMiddleware(nil, nil, h.settingService, nil)
	router.GET("/api/v1/admin/settings", gin.HandlerFunc(auth), h.GetSettings)
	router.PUT("/api/v1/admin/settings", gin.HandlerFunc(auth), h.UpdateSettings)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "/api/v1/admin/settings", bytes.NewBufferString(`{"fast_first_token_display_enabled":true}`))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "false", repo.values[fastFirstTokenDisplaySetting])
		})
	}
}

func TestUpdateSettingsFastFirstTokenDisplayRejectsNonBoolean(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{fastFirstTokenDisplaySetting: "false"})
	rec := doUpdateSettings(t, h, map[string]any{fastFirstTokenDisplaySetting: "true"}, nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "false", repo.values[fastFirstTokenDisplaySetting])
}
