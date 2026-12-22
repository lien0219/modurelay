package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsCapacityPlan(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.Ops.Enabled = true
	cfg.Gateway.Admission.DispatchQueueWaitMS = 800
	cfg.Billing.InflightReservation.AdmissionPoolMaxOpenConns = 8
	cfg.Database.Password = "never-return-the-writer-password"
	cfg.Gateway.Admission.InstanceRegularLimit = 4800
	cfg.Gateway.Admission.SiteRegularLimit = 168000
	api := NewOpsHandler(service.NewOpsService(nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil))
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/monitoring/capacity-plan", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		if method == http.MethodGet {
			api.GetCapacityPlanContext(c)
		} else {
			api.CalculateCapacityPlan(c)
		}
		return w
	}
	current := call(http.MethodGet, "")
	require.Equal(t, 200, current.Code)
	require.Equal(t, "no-store", current.Header().Get("Cache-Control"))
	require.NotContains(t, current.Body.String(), cfg.Database.Password)
	require.Contains(t, current.Body.String(), `"instance":4800`)
	require.Contains(t, current.Body.String(), `"dispatch_wait_ms":800`)
	require.Contains(t, current.Body.String(), `"queue_budget_ms":1000`)
	require.Contains(t, current.Body.String(), `"admission_pool":8`)
	require.Contains(t, current.Body.String(), `"replicas":null`)
	const valid = `{"total":400000,"hot":60000,"replicas":100,"loss":1,"surge":2,"instance":4800,"ordinary_user":512,"site":489600,"writer_per_replica":82,"writer_budget":9000,"body_mib":1024,"dispatch_max":0}`
	for _, tc := range []struct {
		body  string
		codes []string
	}{
		{valid, []string{}},
		{strings.NewReplacer("489600", "168000", "9000", "97").Replace(valid), []string{"site", "writer"}},
		{strings.Replace(valid, `"replicas":100`, `"replicas":80`, 1), []string{"lanes"}},
		{strings.Replace(valid, `"replicas":100`, `"replicas":500`, 1), []string{"scale"}},
	} {
		w := call(http.MethodPost, tc.body)
		require.Equal(t, 200, w.Code, w.Body.String())
		var payload struct {
			Data struct {
				Issues []string `json:"issues"`
				Plan   struct {
					Burst    int `json:"burst_slots_per_replica"`
					Required int `json:"site_grant_required_including_surge"`
				} `json:"plan"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		require.Equal(t, tc.codes, payload.Data.Issues)
		if len(tc.codes) != 1 {
			require.Equal(t, 720, payload.Data.Plan.Burst)
			require.Equal(t, 489600, payload.Data.Plan.Required)
		}
	}
	for _, body := range []string{`{}`, valid + `{}`, strings.Replace(valid, `"hot":60000,`, "", 1), strings.Replace(valid, `"hot":60000`, `"hot":null`, 1), valid + strings.Repeat(" ", 4096), strings.Replace(valid, "{", `{"unexpected":0,`, 1), strings.Replace(valid, "60000", "400001", 1), strings.Replace(valid, "9000", "-1", 1), strings.Replace(valid, `"loss":1`, `"loss":100`, 1), strings.Replace(valid, "1024", "3.5", 1)} {
		require.Equal(t, 400, call(http.MethodPost, body).Code, body)
	}
	const custom = `{"total":2000,"hot":2000,"replicas":1,"loss":0,"surge":0,"instance":4800,"ordinary_user":1000,"burst":2400,"burst_user":2200,"hot_quota":2200,"tested_per_replica":2000,"headroom_pct":0,"site":168000,"writer_per_replica":82,"writer_budget":97,"body_mib":4096,"dispatch_max":0,"dispatch_wait_ms":800,"queue_budget_ms":1000}`
	report := call(http.MethodPost, custom)
	require.Equal(t, 200, report.Code)
	require.Contains(t, report.Body.String(), `"issues":[]`)
	require.Contains(t, report.Body.String(), `"burst_user_slots_per_replica":2200`)
	require.Contains(t, report.Body.String(), `"minimum_replicas":1`)
	exceeded := strings.NewReplacer(`"headroom_pct":0`, `"headroom_pct":10`, `"hot_quota":2200`, `"hot_quota":1900`, `"writer_budget":97`, `"writer_budget":80`).Replace(custom)
	require.Contains(t, call(http.MethodPost, exceeded).Body.String(), `"issues":["lanes","quota","tested","writer"]`)
	require.Equal(t, 400, call(http.MethodPost, strings.Replace(custom, `"burst_user":2200`, `"burst_user":2401`, 1)).Code)
	cfg.Ops.Enabled = false
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		require.Equal(t, 404, call(method, valid).Code)
	}
}
