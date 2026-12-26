package routes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httpmetrics"
	"github.com/Wei-Shaw/sub2api/internal/pkg/lifecycle"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type monitoringMetricsSourceStub struct {
	metricsSourceStub
	capacity *service.OpsDatabaseCapacity
}

func (s *monitoringMetricsSourceStub) InstancePoolCounters() map[string]float64 {
	return map[string]float64{
		"modurelay_gateway_billing_handoff_window":                            384,
		"modurelay_gateway_billing_handoff_capacity":                          4800,
		"modurelay_gateway_billing_handoff_ceiling":                           512,
		"modurelay_gateway_billing_handoff_decreases_total":                   1,
		"modurelay_gateway_billing_handoff_increases_total":                   2,
		"modurelay_db_pool_wait_total":                                        7,
		"modurelay_gateway_user_slot_batch_queue_withdrawn_total":             7,
		"modurelay_gateway_user_slot_batch_acquire_items_total":               83,
		"modurelay_billing_usage_journal_oldest_pending_seconds":              3.5,
		"modurelay_billing_usage_journal_settled_total":                       29,
		"modurelay_billing_usage_journal_ordinary_publish_items_total":        128,
		"modurelay_billing_usage_journal_reserved_publish_batch_errors_total": 2,
		"modurelay_billing_inflight_batch_reserve_items_total":                64,
		"modurelay_billing_inflight_batch_queue_busy_total":                   5,
		"modurelay_billing_inflight_batch_wallet_retry_attempts_total":        4,
		"modurelay_billing_inflight_batch_wallet_retry_admitted_items_total":  6,
		"modurelay_billing_inflight_reservation_local_waits_total":            21,
		"modurelay_billing_inflight_reservation_local_wait_admitted_total":    20,
		"modurelay_billing_holds_patrol_only":                                 1,
		"modurelay_billing_holds_unconfirmed_handoffs_total":                  4,
		"modurelay_billing_holds_retained_usage":                              17,
		"modurelay_billing_usage_cleanup_errors_total":                        5,
		"modurelay_ops_log_cleanup_errors_total":                              3,
		"modurelay_ops_log_cleanup_pressure_total":                            2,
		"modurelay_billing_dedup_archive_errors_total":                        3,
		"modurelay_billing_dedup_archive_pressure_total":                      2,
		"modurelay_billing_inflight_reservation_attempts_total":               11,
		"modurelay_billing_inflight_reservation_admitted_total":               8,
		"modurelay_billing_inflight_reservation_rejected_total":               2,
		"modurelay_billing_inflight_reservation_store_errors_total":           1,
		"modurelay_billing_inflight_reservation_busy_total":                   3,
		"modurelay_billing_inflight_reservation_busy_local_user_total":        2,
		"modurelay_billing_inflight_reservation_busy_local_capacity_total":    1,
		"modurelay_billing_inflight_reservation_release_errors_total":         0,
		"modurelay_billing_inflight_reservation_duration_seconds_total":       0.25,
		"unexpected_secret_label":                                             99,
	}
}
func (s *monitoringMetricsSourceStub) BillingObservationCounters() map[string]float64 {
	return map[string]float64{"modurelay_billing_observation_missed_total": 3, "modurelay_billing_observation_unpersisted": 1, "modurelay_billing_observation_last_failure_timestamp_seconds": 123, "modurelay_billing_reconciliation_scanned_total": 1234, "modurelay_billing_reconciliation_backlog": 1, "unexpected_secret_label": 99}
}
func (s *monitoringMetricsSourceStub) InstanceDatabasePools() []service.OpsDatabasePoolStats {
	return []service.OpsDatabasePoolStats{
		{Role: "primary", Active: 3, Idle: 2, Limit: 20, WaitCount: 7},
		{Role: "advisory_lock", Active: 1, Limit: 3, WaitCount: 2},
		{Role: "read_replica", Active: 2, Limit: 10, WaitCount: 4},
		{Role: "billing_background", Active: 1, Limit: 2, WaitCount: 3},
		{Role: "unexpected_secret_label", Active: 99},
		{Role: "billing_admission", Active: 2, Idle: 2, Limit: 6, WaitCount: 7},
		{Role: "billing_settlement", Active: 2, Idle: 1, Limit: 8, WaitCount: 6},
	}
}
func (s *monitoringMetricsSourceStub) DatabaseInstanceCapacity(context.Context) *service.OpsDatabaseCapacity {
	return s.capacity
}
func (s *monitoringMetricsSourceStub) MonitoringJobHeartbeats(context.Context) (map[string]float64, error) {
	return map[string]float64{"ops_metrics_collector": 123, "ops_billing_reconciliation": 456, "unexpected_secret_label": 99}, nil
}

func (s *monitoringMetricsSourceStub) BillingIntegrityMetrics(context.Context) (map[string]float64, error) {
	return map[string]float64{"modurelay_billing_recording_gaps_unreviewed": 2, "modurelay_billing_integrity_available": 1, "unexpected_secret_label": 99}, nil
}

func TestMonitoringMetricsKeepSharedCapacityOutOfInstanceCounters(t *testing.T) {
	used, limit := int64(12), int64(100)
	source := &monitoringMetricsSourceStub{capacity: &service.OpsDatabaseCapacity{
		PostgreSQL: service.OpsDatabaseInstanceCapacity{State: "Available", Used: &used, Limit: &limit},
		Redis:      service.OpsDatabaseInstanceCapacity{State: "Unknown", Used: &used, Limit: &limit},
	}}
	router := gin.New()
	cfg := &config.Config{}
	cfg.Ops.Metrics = config.OpsMetricsConfig{Enabled: true, Token: "scrape-token"}
	gate, err := service.NewGatewayAdmission(context.Background(), config.GatewayAdmissionConfig{Enabled: true, SiteRegularLimit: 4, InstanceRegularLimit: 4, RegularUserInstanceLimit: 2}, admissionRouteStore{}, "fixture")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, gate.Close(context.Background())) })
	done, err := gate.Acquire(5, 0)
	require.NoError(t, err)
	defer done()
	RegisterMetricsRoutes(router, cfg, source, gate)
	handler := lifecycle.New().Wrap(router)
	scrape := func(path string) string {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer scrape-token")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotContains(t, rec.Body.String(), "unexpected_secret_label")
		return rec.Body.String()
	}
	instance := scrape("/metrics/instance")
	require.Zero(t, source.calls, "instance scrape must not perform shared database queries")
	require.Contains(t, instance, "# TYPE modurelay_db_pool_wait_total counter\n")
	require.Contains(t, instance, "modurelay_db_pool_wait_total 7\n")
	require.Contains(t, instance, "# TYPE modurelay_gateway_user_slot_batch_acquire_items_total counter\n")
	require.Contains(t, instance, "modurelay_gateway_user_slot_batch_acquire_items_total 83\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_usage_journal_oldest_pending_seconds gauge\n")
	require.Contains(t, instance, "modurelay_billing_usage_journal_oldest_pending_seconds 3.5\n")
	require.Contains(t, instance, "modurelay_billing_usage_journal_settled_total 29\n")
	require.Contains(t, instance, "modurelay_billing_usage_cleanup_errors_total 5\n")
	require.Contains(t, instance, "modurelay_ops_log_cleanup_errors_total 3\n")
	require.Contains(t, instance, "modurelay_ops_log_cleanup_pressure_total 2\n")
	require.Contains(t, instance, "modurelay_billing_holds_unconfirmed_handoffs_total 4\n")
	require.Contains(t, instance, "modurelay_billing_holds_retained_usage 17\n")
	require.Contains(t, instance, "modurelay_billing_holds_patrol_only 1\n")
	require.Contains(t, instance, "modurelay_billing_dedup_archive_errors_total 3\n")
	require.Contains(t, instance, "modurelay_billing_dedup_archive_pressure_total 2\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_usage_journal_ordinary_publish_items_total counter\n")
	require.Contains(t, instance, "modurelay_billing_usage_journal_ordinary_publish_items_total 128\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_usage_journal_reserved_publish_batch_errors_total counter\n")
	require.Contains(t, instance, "modurelay_billing_usage_journal_reserved_publish_batch_errors_total 2\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_inflight_batch_reserve_items_total counter\n")
	require.Contains(t, instance, "modurelay_billing_inflight_batch_reserve_items_total 64\n")
	require.Contains(t, instance, "modurelay_billing_inflight_batch_queue_busy_total 5\n")
	require.Contains(t, instance, "modurelay_gateway_user_slot_batch_queue_withdrawn_total 7\n")
	require.Contains(t, instance, `modurelay_billing_inflight_batch_queue_withdrawn_total{stage="eligibility"}`)
	require.Contains(t, instance, `modurelay_billing_inflight_batch_queue_withdrawn_total{stage="reserve"}`)
	require.Contains(t, instance, "# TYPE modurelay_billing_inflight_batch_queue_rejections_total counter\n")
	require.Contains(t, instance, `modurelay_billing_inflight_batch_queue_rejections_total{stage="eligibility",cause="timeout"}`)
	require.Contains(t, instance, `modurelay_billing_inflight_batch_queue_rejections_total{stage="reserve",cause="full"}`)
	require.Contains(t, instance, "# TYPE modurelay_billing_inflight_admission_phase_duration_seconds histogram\n")
	require.Contains(t, instance, `modurelay_billing_inflight_admission_phase_duration_seconds_count{phase="pg_commit"}`)
	require.Contains(t, instance, `modurelay_billing_inflight_admission_phase_duration_seconds_count{phase="pg_release"}`)
	for name, value := range map[string]string{
		"modurelay_billing_inflight_batch_wallet_retry_attempts_total":       "4",
		"modurelay_billing_inflight_batch_wallet_retry_admitted_items_total": "6",
		"modurelay_billing_inflight_reservation_local_waits_total":           "21",
		"modurelay_billing_inflight_reservation_local_wait_admitted_total":   "20",
	} {
		require.Contains(t, instance, "# TYPE "+name+" counter\n")
		require.Contains(t, instance, name+" "+value+"\n")
	}
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_attempts_total 11\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_admitted_total 8\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_rejected_total 2\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_store_errors_total 1\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_busy_total 3\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_inflight_reservation_busy_local_user_total counter\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_busy_local_user_total 2\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_busy_local_capacity_total 1\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_release_errors_total 0\n")
	require.Contains(t, instance, "modurelay_billing_inflight_reservation_duration_seconds_total 0.25\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_observation_missed_total counter\n")
	require.Contains(t, instance, "modurelay_billing_observation_unpersisted 1\n")
	require.Contains(t, instance, "# TYPE modurelay_billing_reconciliation_scanned_total counter\n")
	require.Contains(t, instance, "modurelay_billing_reconciliation_scanned_total 1234\n")
	require.Contains(t, instance, "modurelay_billing_reconciliation_backlog 1\n")
	require.NotContains(t, instance, "modurelay_database_instance_connections")
	require.NotContains(t, instance, "modurelay_billing_recording_gaps_unreviewed")
	require.Contains(t, instance, `modurelay_database_pool_open_connections{pool="primary"} 5`)
	require.Contains(t, instance, `modurelay_database_pool_max_open_connections{pool="advisory_lock"} 3`)
	require.Contains(t, instance, `modurelay_database_pool_wait_total{pool="read_replica"} 4`)
	require.Contains(t, instance, `modurelay_database_pool_max_open_connections{pool="billing_background"} 2`)
	require.Contains(t, instance, `modurelay_database_pool_max_open_connections{pool="billing_settlement"} 8`)
	require.Contains(t, instance, `modurelay_database_pool_max_open_connections{pool="billing_admission"} 6`)
	for _, name := range []string{"window 384", "capacity 4800", "ceiling 512", "decreases_total 1", "increases_total 2"} {
		require.Contains(t, instance, "modurelay_gateway_billing_handoff_"+name+"\n")
	}
	require.Contains(t, instance, "modurelay_gateway_admission_regular_in_flight 1\n")
	require.Contains(t, instance, "modurelay_gateway_admission_regular_limit 4\n")
	shared := scrape("/metrics")
	require.Contains(t, shared, "modurelay_billing_recording_gaps_unreviewed 2\n")
	require.Contains(t, shared, "modurelay_billing_integrity_available 1\n")
	require.Contains(t, shared, "modurelay_database_instance_connections 12\n")
	require.Contains(t, shared, "modurelay_database_instance_max_connections 100\n")
	require.NotContains(t, shared, "modurelay_redis_instance_connections", "Unknown capacity must be absent, not zero")
	require.NotContains(t, shared, "modurelay_db_pool_wait_total")
	require.NotContains(t, shared, "modurelay_billing_inflight_batch_")
	require.NotContains(t, shared, "modurelay_billing_inflight_reservation_busy_")
	require.NotContains(t, shared, "modurelay_billing_usage_journal_ordinary_publish_")
	require.NotContains(t, shared, "modurelay_billing_usage_journal_reserved_publish_")
	require.NotContains(t, shared, "modurelay_gateway_admission_")
	require.NotContains(t, shared, "modurelay_gateway_user_slot_batch_")
	require.Contains(t, shared, `modurelay_ops_job_last_success_timestamp_seconds{job_name="ops_metrics_collector"} 123`)
	require.Contains(t, shared, `modurelay_ops_job_last_success_timestamp_seconds{job_name="ops_billing_reconciliation"} 456`)
}

type incompleteBillingIntegrityMetricsSourceStub struct {
	metricsSourceStub
	err error
}

func (s *incompleteBillingIntegrityMetricsSourceStub) BillingIntegrityMetrics(context.Context) (map[string]float64, error) {
	return map[string]float64{}, s.err
}

func TestSharedMetricsFailClosedWhenBillingIntegrityIsUnknown(t *testing.T) {
	r := gin.New()
	cfg := &config.Config{}
	cfg.Ops.Metrics = config.OpsMetricsConfig{Enabled: true, Token: "scrape-token"}
	source := &incompleteBillingIntegrityMetricsSourceStub{err: errors.New("integrity unavailable")}
	RegisterMetricsRoutes(r, cfg, source)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer scrape-token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "modurelay_billing_integrity_available 0\n")
	require.NotContains(t, rec.Body.String(), "modurelay_billing_recording_gaps_unreviewed")
}

func TestInstanceMetricsAuthenticatedDuringDrainWithoutSharedDependencies(t *testing.T) {
	r := gin.New()
	cfg := &config.Config{}
	cfg.Ops.Metrics = config.OpsMetricsConfig{Enabled: true, Token: "scrape-token"}
	RegisterMetricsRoutes(r, cfg, nil)
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	r.GET("/work", func(c *gin.Context) { close(entered); <-release; c.Status(http.StatusNoContent) })
	m := lifecycle.New()
	h := m.Wrap(r)
	go func() {
		defer close(finished)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/work", nil))
	}()
	<-entered
	defer func() { close(release); <-finished }()
	for _, auth := range []string{"", "Bearer wrong", "Bearer scrape-token"} {
		req := httptest.NewRequest(http.MethodGet, "/metrics/instance", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if auth != "Bearer scrape-token" {
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			continue
		}
		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), "modurelay_instance_active_http_requests 1\n")
		require.Contains(t, rec.Body.String(), "modurelay_instance_draining 0\n")
		require.NotContains(t, rec.Body.String(), "modurelay_cluster_qps")
	}
	m.BeginDrain()
	m.StopAdmission()
	req := httptest.NewRequest(http.MethodGet, "/metrics/instance", nil)
	req.Header.Set("Authorization", "Bearer scrape-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "modurelay_instance_draining 1\n")
	require.Contains(t, rec.Body.String(), "modurelay_instance_active_http_requests 1\n")
}

func TestInstanceMetricsExposeHTTPSeriesWithoutChangingClusterGauges(t *testing.T) {
	httpmetrics.Reset()
	t.Cleanup(httpmetrics.Reset)
	httpmetrics.Observe("POST", 200, httpmetrics.SourceApp, 1500*time.Millisecond, 200*time.Millisecond, true)

	r := gin.New()
	cfg := &config.Config{}
	cfg.Ops.Metrics = config.OpsMetricsConfig{Enabled: true, Token: "scrape-token"}
	RegisterMetricsRoutes(r, cfg, &metricsSourceStub{})
	m := lifecycle.New()
	h := m.Wrap(r)

	req := httptest.NewRequest(http.MethodGet, "/metrics/instance", nil)
	req.Header.Set("Authorization", "Bearer scrape-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `modurelay_http_requests_total{method="POST",source="app",route="other",protocol="http",status_code="200"} 1`)
	require.Contains(t, rec.Body.String(), "modurelay_http_request_duration_seconds_bucket")
	require.Contains(t, rec.Body.String(), "modurelay_http_ttft_seconds_bucket")
	require.NotContains(t, rec.Body.String(), "modurelay_cluster_qps")

	cluster := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	cluster.Header.Set("Authorization", "Bearer scrape-token")
	clusterRec := httptest.NewRecorder()
	h.ServeHTTP(clusterRec, cluster)
	require.Equal(t, http.StatusOK, clusterRec.Code)
	require.NotContains(t, clusterRec.Body.String(), "modurelay_http_requests_total")
	require.Contains(t, clusterRec.Body.String(), "modurelay_cluster_qps")
}

func TestInstanceMetricsDoesNotFabricateZerosWithoutLifecycle(t *testing.T) {
	r := gin.New()
	cfg := &config.Config{}
	cfg.Ops.Metrics = config.OpsMetricsConfig{Enabled: true, Token: "scrape-token"}
	RegisterMetricsRoutes(r, cfg, nil)
	req := httptest.NewRequest(http.MethodGet, "/metrics/instance", nil)
	req.Header.Set("Authorization", "Bearer scrape-token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}
