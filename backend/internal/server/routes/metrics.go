package routes

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httpmetrics"
	"github.com/Wei-Shaw/sub2api/internal/pkg/lifecycle"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type clusterMetricsSource interface {
	GetClusterMetrics(context.Context) (*service.OpsWindowStats, *service.OpsSystemMetricsSnapshot, error)
}

// RegisterMetricsRoutes exposes one logical cluster scrape target. Every pod
// returns the same shared traffic totals; summing targets would double-count.
func RegisterMetricsRoutes(r *gin.Engine, cfg *config.Config, source clusterMetricsSource, admissions ...*service.GatewayAdmission) {
	if cfg == nil || !cfg.Ops.Metrics.Enabled {
		return
	}
	token := strings.TrimSpace(cfg.Ops.Metrics.Token)
	expected := sha256.Sum256([]byte(token))
	// This endpoint is local to the scraped instance; it deliberately does not
	// query Redis/DB or change the cluster-wide semantics of /metrics.
	r.GET("/metrics/instance", func(c *gin.Context) {
		provided, valid := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		actual := sha256.Sum256([]byte(provided))
		if token == "" || !valid || subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		manager := lifecycle.ManagerFromContext(c.Request.Context())
		if manager == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		snapshot := manager.Snapshot()
		draining := 0
		if snapshot.Draining {
			draining = 1
		}
		var out strings.Builder
		gauge := func(name, help string, value int) {
			fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", name, help, name, name, value)
		}
		gauge("modurelay_instance_draining", "Whether this instance is draining (1) or accepting traffic (0).", draining)
		gauge("modurelay_instance_active_http_requests", "HTTP handlers still running on this instance, excluding probes and metrics.", snapshot.ActiveHTTP)
		gauge("modurelay_instance_active_websocket_sessions", "Upgraded sessions still running or finalizing on this instance.", snapshot.ActiveWebSockets)
		gauge("modurelay_instance_active_websocket_turns", "Admitted Responses WebSocket turns still running on this instance.", snapshot.ActiveTurns)
		// Instance counters and histograms. Do not copy these onto /metrics;
		// that endpoint returns cluster gauges which must not be summed per pod.
		_, _ = out.WriteString(httpmetrics.Render())
		service.WriteDurableBalanceAdmissionMetrics(&out)
		lastUsed := service.APIKeyLastUsedMetricsSnapshot()
		gauge("modurelay_api_key_last_used_pending", "API key activity updates waiting for a local batch; not billing data.", int(lastUsed.Pending))
		for _, metric := range []struct {
			name, help string
			value      uint64
		}{
			{"modurelay_api_key_last_used_batches_total", "Successful database batches for API key activity.", lastUsed.Batches},
			{"modurelay_api_key_last_used_flushed_items_total", "API key activity observations handled by successful batches, including no-op stale observations.", lastUsed.Flushed},
			{"modurelay_api_key_last_used_batch_errors_total", "Failed batch writes of best-effort API key activity.", lastUsed.Errors},
			{"modurelay_api_key_last_used_dropped_items_total", "Best-effort API key activity observations discarded due to queue capacity, write failure or shutdown budget.", lastUsed.Dropped},
		} {
			fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s counter\n%s %d\n", metric.name, metric.help, metric.name, metric.name, metric.value)
		}
		if len(admissions) > 0 && admissions[0] != nil {
			s := admissions[0].Snapshot()
			gauge("modurelay_gateway_admission_regular_limit", "Locally granted regular API handlers and sessions.", s.RegularLimit)
			gauge("modurelay_gateway_admission_reserved_limit", "Locally granted isolated-tenant API handlers and sessions.", s.ReservedLimit)
			gauge("modurelay_gateway_admission_regular_in_flight", "Regular API handlers and sessions currently holding local admission.", int(s.RegularActive))
			gauge("modurelay_gateway_admission_reserved_in_flight", "Isolated-tenant API handlers and sessions currently holding local admission.", int(s.ReservedActive))
			gauge("modurelay_gateway_admission_burst_limit", "Locally granted capacity shared among burst-eligible API users.", s.BurstLimit)
			gauge("modurelay_gateway_admission_burst_in_flight", "Burst-eligible API handlers and sessions currently holding shared burst admission.", int(s.BurstActive))
			name := "modurelay_gateway_admission_rejected_total"
			fmt.Fprintf(&out, "# HELP %s API requests rejected before gateway execution by local admission.\n# TYPE %s counter\n", name, name)
			fmt.Fprintf(&out, "%s{reason=\"regular_capacity\"} %d\n%s{reason=\"reserved_capacity\"} %d\n%s{reason=\"burst_capacity\"} %d\n%s{reason=\"tenant_capacity\"} %d\n",
				name, s.RegularBusy, name, s.ReservedBusy, name, s.BurstBusy, name, s.TenantBusy)
		}
		if observation, ok := source.(interface{ BillingObservationCounters() map[string]float64 }); ok {
			values := observation.BillingObservationCounters()
			for _, metric := range []struct{ name, kind, help string }{
				{"modurelay_billing_observation_missed_total", "counter", "Billing observations missed on this instance; financial operations remain unaffected."},
				{"modurelay_billing_observation_unpersisted", "gauge", "Missed observations on this instance awaiting durable gap recording."},
				{"modurelay_billing_observation_last_failure_timestamp_seconds", "gauge", "Unix timestamp of the latest missed billing observation on this instance."},
				{"modurelay_billing_reconciliation_backlog", "gauge", "Whether the latest completed reconciliation batch has further work (1 or 0)."},
				{"modurelay_billing_reconciliation_lag_seconds", "gauge", "Reconciliation cursor lag beyond the safety and lookback windows."},
				{"modurelay_billing_reconciliation_scanned_total", "counter", "Settlement evidence rows scanned on this instance."},
				{"modurelay_billing_reconciliation_duration_seconds", "gauge", "Duration of the latest executed reconciliation round."},
				{"modurelay_billing_reconciliation_errors_total", "counter", "Failed reconciliation rounds on this instance."},
				{"modurelay_billing_reconciliation_recovery_total", "counter", "Monitoring evidence and findings recovered on this instance."},
			} {
				if value, present := values[metric.name]; present {
					fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s %s\n%s %.12g\n", metric.name, metric.help, metric.name, metric.kind, metric.name, value)
				}
			}
		}
		if pools, ok := source.(interface {
			InstanceDatabasePools() []service.OpsDatabasePoolStats
		}); ok {
			stats := pools.InstanceDatabasePools()
			for _, metric := range []struct {
				suffix, kind string
				value        func(service.OpsDatabasePoolStats) float64
			}{
				{"open_connections", "gauge", func(p service.OpsDatabasePoolStats) float64 { return float64(p.Active + p.Idle) }},
				{"max_open_connections", "gauge", func(p service.OpsDatabasePoolStats) float64 { return float64(p.Limit) }},
				{"wait_total", "counter", func(p service.OpsDatabasePoolStats) float64 { return float64(p.WaitCount) }},
				{"wait_duration_seconds_total", "counter", func(p service.OpsDatabasePoolStats) float64 { return p.WaitSeconds }},
			} {
				name := "modurelay_database_pool_" + metric.suffix
				fmt.Fprintf(&out, "# HELP %s Local SQL pool %s; pool role is bounded.\n# TYPE %s %s\n", name, metric.suffix, name, metric.kind)
				for _, pool := range stats {
					if pool.Role != "primary" && pool.Role != "advisory_lock" && pool.Role != "read_replica" && pool.Role != "billing_background" && pool.Role != "billing_settlement" && pool.Role != "billing_admission" {
						continue
					}
					fmt.Fprintf(&out, "%s{pool=%q} %.12g\n", name, pool.Role, metric.value(pool))
				}
			}
		}
		if pools, ok := source.(interface{ InstancePoolCounters() map[string]float64 }); ok {
			values := pools.InstancePoolCounters()
			for _, metric := range []struct{ name, kind, help string }{
				{"modurelay_db_pool_wait_total", "counter", "Cumulative waits for this instance primary SQL pool."},
				{"modurelay_db_pool_wait_duration_seconds_total", "counter", "Cumulative seconds waiting for this instance primary SQL pool."},
				{"modurelay_gateway_billing_handoff_window", "gauge", "Current local execution window, excluding queued and streaming requests."},
				{"modurelay_gateway_billing_handoff_ceiling", "gauge", "Maximum local handoffs executing at once."},
				{"modurelay_gateway_billing_handoff_capacity", "gauge", "Maximum executing plus waiting handoffs across all wallets."},
				{"modurelay_gateway_billing_handoff_decreases_total", "counter", "Execution window decreases after sustained pressure."},
				{"modurelay_gateway_billing_handoff_increases_total", "counter", "Execution window increases after healthy windows."},
				{"modurelay_gateway_billing_handoff_active", "gauge", "Local pacing credits held by text requests from before Redis user slot acquisition through the first balance hold attempt."},
				{"modurelay_gateway_billing_handoff_waiting", "gauge", "Text requests waiting for balance handoff credit before Redis."},
				{"modurelay_gateway_billing_handoff_queue_full_total", "counter", "Text requests refused by local balance handoff population bounds before Redis."},
				{"modurelay_gateway_billing_handoff_queue_timeout_total", "counter", "Text requests whose queueing allowance expired waiting for balance handoff credit."},
				{"modurelay_gateway_user_slot_batch_acquire_total", "counter", "Redis user slot acquire batch attempts."},
				{"modurelay_gateway_user_slot_batch_acquire_items_total", "counter", "Requests evaluated by Redis user slot acquire batches."},
				{"modurelay_gateway_user_slot_batch_acquire_errors_total", "counter", "Redis user slot acquire batches without a confirmed result."},
				{"modurelay_gateway_user_slot_batch_busy_total", "counter", "User slot acquire requests shed before Redis due to local batch queue pressure."},
				{"modurelay_gateway_user_slot_batch_queue_withdrawn_total", "counter", "Pending Redis user slot requests removed before their turn after cancellation or timeout."},
				{"modurelay_gateway_user_slot_batch_queue_full_total", "counter", "User slot acquires refused by a tenant or process queue bound before Redis."},
				{"modurelay_gateway_user_slot_batch_queue_timeout_total", "counter", "User slot acquires whose queueing allowance expired before Redis."},
				{"modurelay_gateway_user_slot_batch_quota_denied_items_total", "counter", "User slot acquire attempts explicitly denied by Redis; a request may later obtain a slot."},
				{"modurelay_gateway_user_slot_batch_release_total", "counter", "Redis user slot release batch attempts."},
				{"modurelay_gateway_user_slot_batch_release_items_total", "counter", "Slots submitted to Redis batch removal."},
				{"modurelay_gateway_user_slot_batch_release_unconfirmed_total", "counter", "Slots whose batched removal could not be confirmed."},
				{"modurelay_gateway_user_slot_batch_release_wait_timeouts_total", "counter", "Handlers that stopped waiting for an already enqueued user slot release."},
				{"modurelay_gateway_user_slot_batch_abandoned_released_total", "counter", "Confirmed user slots reclaimed before handoff to a request."},
				{"modurelay_redis_pool_timeout_total", "counter", "Cumulative Redis pool timeouts for this instance."},
				{"modurelay_db_pool_open_connections", "gauge", "Open connections in this instance primary SQL pool."},
				{"modurelay_db_pool_max_open_connections", "gauge", "Configured maximum connections in this instance primary SQL pool; zero means unlimited."},
				{"modurelay_redis_pool_connections", "gauge", "Open Redis connections from this instance."},
				{"modurelay_redis_pool_max_connections", "gauge", "Configured Redis connection budget for this instance."},
				{"modurelay_billing_usage_journal_in_flight", "gauge", "In-flight requests admitted by this instance durable usage canary."},
				{"modurelay_billing_usage_journal_oldest_pending_seconds", "gauge", "Last fresh sample of the oldest pending job in the shared usage journal; do not sum across replicas."},
				{"modurelay_billing_usage_journal_accepted_total", "counter", "Usage journal writes acknowledged to this instance."},
				{"modurelay_billing_usage_journal_append_retry_total", "counter", "Usage append retries after a confirmed pre-commit failure."},
				{"modurelay_billing_usage_journal_append_retry_recovered_items_total", "counter", "Priced items acknowledged after a pre-commit append retry."},
				{"modurelay_billing_usage_journal_capture_errors_total", "counter", "Usage journal captures not confirmed to this instance."},
				{"modurelay_billing_usage_journal_admission_busy_total", "counter", "Canary requests refused by instance or user admission bounds."},
				{"modurelay_billing_usage_journal_unavailable_total", "counter", "Canary requests refused due to missing journal health or publisher backoff."},
				{"modurelay_billing_usage_journal_ordinary_publish_batches_total", "counter", "Durable journal batch write attempts by the ordinary publisher on this instance."},
				{"modurelay_billing_usage_journal_ordinary_publish_items_total", "counter", "Items attempted by the ordinary durable journal publisher on this instance."},
				{"modurelay_billing_usage_journal_ordinary_publish_batch_errors_total", "counter", "Ordinary durable journal batches without a confirmed write on this instance."},
				{"modurelay_billing_usage_journal_reserved_publish_batches_total", "counter", "Durable journal batch write attempts by the reserved publisher on this instance."},
				{"modurelay_billing_usage_journal_reserved_publish_items_total", "counter", "Items attempted by the reserved durable journal publisher on this instance."},
				{"modurelay_billing_usage_journal_reserved_publish_batch_errors_total", "counter", "Reserved durable journal batches without a confirmed write on this instance."},
				{"modurelay_billing_usage_journal_health_errors_total", "counter", "Failed bounded samples of journal health."},
				{"modurelay_billing_usage_journal_worker_errors_total", "counter", "Durable usage settlement batches with an unconfirmed outcome."},
				{"modurelay_billing_usage_journal_projection_errors_total", "counter", "Post-commit display or notification projection errors."},
				{"modurelay_billing_usage_journal_projection_dropped_batches_total", "counter", "Already-committed presentation batches dropped on queue saturation or shutdown."},
				{"modurelay_billing_usage_journal_settled_total", "counter", "Journal jobs settled or confirmed as identical duplicates by this instance."},
				{"modurelay_billing_usage_journal_quarantined_total", "counter", "Journal jobs quarantined by this instance and retained for review."},
				{"modurelay_billing_inflight_batch_balance_reads_total", "counter", "Primary balance eligibility batches attempted on this instance."},
				{"modurelay_billing_inflight_batch_balance_read_items_total", "counter", "Requests evaluated by primary balance eligibility batches."},
				{"modurelay_billing_inflight_batch_lock_busy_items_total", "counter", "Durable reservation items refused by the wallet lock contention budget."},
				{"modurelay_billing_inflight_batch_wallet_retry_attempts_total", "counter", "Reserved wallet batches containing retries after known pre-write lock misses."},
				{"modurelay_billing_inflight_batch_wallet_retry_admitted_items_total", "counter", "Reserved wallet holds committed after a bounded wallet lock retry."},
				{"modurelay_billing_inflight_batch_wallet_retry_budget_denied_items_total", "counter", "Adaptive wallet pre-write lock misses refused by the retry population cap."},
				{"modurelay_billing_inflight_batch_backlog_busy_items_total", "counter", "Durable reservation items backpressured by their user's aged settlement backlog."},
				{"modurelay_billing_inflight_batch_reserve_errors_total", "counter", "Failed durable reservation batch transactions excluding known contention."},
				{"modurelay_billing_inflight_batch_queue_busy_total", "counter", "Wallet batch operations refused before SQL due to queue capacity or dwell time."},
				{"modurelay_billing_inflight_batch_queue_full_total", "counter", "Wallet batch operations refused by local queue or admission headroom bounds before SQL."},
				{"modurelay_billing_inflight_batch_queue_timeout_total", "counter", "Wallet batch operations whose queueing allowance expired before starting a turn."},
				{"modurelay_billing_inflight_batch_reserve_attempts_total", "counter", "Durable balance reservation batch attempts on this instance."},
				{"modurelay_billing_inflight_batch_reserve_items_total", "counter", "Requests submitted in durable balance reservation batches."},
				{"modurelay_billing_inflight_batch_abandoned_released_total", "counter", "Acknowledged undelivered holds released without dispatch."},
				{"modurelay_billing_primary_balance_invalid_reads_total", "counter", "Primary balance reads with a non-finite amount; denied for that user without opening the dependency breaker."},
				{"modurelay_billing_inflight_reservation_wallet_retry_attempts_total", "counter", "Additional ordinary durable balance attempts after a known pre-write wallet lock miss."},
				{"modurelay_billing_inflight_reservation_wallet_retry_admitted_total", "counter", "Ordinary durable balance holds committed on a single short wallet lock retry."},
				{"modurelay_billing_inflight_reservation_attempts_total", "counter", "Balance in-flight reservation attempts on this instance."},
				{"modurelay_billing_inflight_reservation_admitted_total", "counter", "Balance in-flight reservations admitted on this instance."},
				{"modurelay_billing_inflight_reservation_rejected_total", "counter", "Balance in-flight reservations rejected on this instance."},
				{"modurelay_billing_inflight_reservation_busy_total", "counter", "Durable balance admission refusals, summed across the fixed causes."},
				{"modurelay_billing_inflight_reservation_busy_local_user_total", "counter", "Durable balance admission refused because this instance is already processing an operation for the user."},
				{"modurelay_billing_inflight_reservation_busy_local_capacity_total", "counter", "Durable balance admission refused after the local queue filled or the wait budget expired."},
				{"modurelay_billing_inflight_reservation_local_waits_total", "counter", "Durable balance operations that waited for a local SQL admission slot."},
				{"modurelay_billing_inflight_reservation_local_wait_admitted_total", "counter", "Durable balance operations that acquired a local SQL slot after waiting."},
				{"modurelay_billing_inflight_reservation_busy_wallet_lock_total", "counter", "Durable balance admission refused by primary wallet advisory-lock contention."},
				{"modurelay_billing_inflight_reservation_busy_settlement_backlog_total", "counter", "Durable balance admission refused due to the user's aged settlement journal."},
				{"modurelay_billing_inflight_reservation_busy_reserved_queue_total", "counter", "Durable balance admission refused by the reserved lane queue limit or dwell time."},
				{"modurelay_billing_inflight_reservation_busy_unclassified_total", "counter", "Durable balance admission refusals without a classified cause."},
				{"modurelay_billing_holds_late_charges_24h", "gauge", "Released holds with new contrary billed statements detected within 24 hours."},
				{"modurelay_billing_holds_conflicts", "gauge", "Automatic release proofs quarantined for contrary evidence."},
				{"modurelay_billing_holds_conflict_usd", "gauge", "Original USD in quarantined release proofs; not an additional deduction."},
				{"modurelay_billing_holds_elevated_users", "gauge", "Wallets with unresolved holds covering 50 to below 80 percent of ledger balance."},
				{"modurelay_billing_holds_critical_users", "gauge", "Wallets with unresolved holds covering at least 80 percent of ledger balance."},
				{"modurelay_billing_holds_denial_streaks_total", "counter", "Hold-only denial streaks claimed by this instance (shared Redis or local fallback)."},
				{"modurelay_billing_holds_depleted_streaks_total", "counter", "Repeated denials confirmed with depleted available balance on this instance."},
				{"modurelay_billing_holds_pressure_dropped_total", "counter", "Hold pressure observations dropped or unconfirmed on this instance."},
				{"modurelay_billing_holds_aged", "gauge", "Holds older than two hours on the primary."},
				{"modurelay_billing_holds_aged_usd", "gauge", "Reserved USD on holds older than two hours."},
				{"modurelay_billing_holds_oldest_seconds", "gauge", "Age of the oldest aged hold."},
				{"modurelay_billing_usage_cleanup_errors_total", "counter", "Failed usage log retention runs or cleanup task batches, including evidence preservation failures."},
				{"modurelay_ops_log_cleanup_errors_total", "counter", "Failed or incomplete Ops log cleanup runs on this instance."},
				{"modurelay_ops_log_cleanup_pressure_total", "counter", "Ops log cleanup failures due to database memory pressure, deadlocks or unavailable locks."},
				{"modurelay_billing_holds_patrol_only", "gauge", "Automatic hold recovery paused on the primary, as of the last patrol."},
				{"modurelay_billing_holds_retained_usage", "gauge", "Active reservations with retired usage evidence, not new debits."},
				{"modurelay_billing_dedup_archive_errors_total", "counter", "Failed billing dedup archive runs on this instance, including retained conflicts."},
				{"modurelay_billing_dedup_archive_pressure_total", "counter", "Archive failures due to memory pressure, unavailable locks or deadlocks on this instance."},
				{"modurelay_billing_holds_unconfirmed_handoffs_total", "counter", "HTTP 2xx/3xx handoffs without a durable confirmation at final task return, not confirmed loss or debits."},
				{"modurelay_billing_holds_terminal_errors_total", "counter", "Failed terminal evidence writes on this instance."},
				{"modurelay_billing_holds_waiver_errors_total", "counter", "Failed or unconfirmed platform waiver attempts on this instance."},
				{"modurelay_billing_holds_blocked_settlements_total", "counter", "Late settlement attempts blocked by a platform waiver, not unique bills."},
				{"modurelay_billing_holds_marked_review", "gauge", "Aged holds with a persisted zero-charge review event, excluding unmarked legacy records."},
				{"modurelay_billing_holds_unresolved_day", "gauge", "Holds over 24 hours without a proof, settlement or deferred job. Not a release decision."},
				{"modurelay_billing_holds_missing_proof", "gauge", "Aged holds without a release proof, settlement or deferred job."},
				{"modurelay_billing_holds_missing_usd", "gauge", "Reserved USD awaiting independent evidence."},
				{"modurelay_billing_holds_blocked_users", "gauge", "Wallets with nonpositive available balance and unresolved holds older than ten minutes."},
				{"modurelay_billing_holds_pending", "gauge", "Incomplete durable release proofs."},
				{"modurelay_billing_holds_oldest_pending_seconds", "gauge", "Age of the oldest incomplete proof."},
				{"modurelay_billing_holds_repeated", "gauge", "Pending proofs claimed at least three times."},
				{"modurelay_billing_holds_sample_timestamp_seconds", "gauge", "Unix time of the last primary hold sample."},
				{"modurelay_billing_holds_patrol_errors_total", "counter", "Failed patrol samples."},
				{"modurelay_billing_holds_proof_retries_total", "counter", "Captured decisions retried by this process."},
				{"modurelay_billing_holds_proof_exhausted_total", "counter", "Captured decisions that exhausted the bounded retry buffer."},
				{"modurelay_billing_inflight_reservation_pending_review_total", "counter", "Anthropic durable holds retained after unconfirmed attempts without billing handoff."},
				{"modurelay_billing_inflight_reservation_rejection_releases_total", "counter", "Durable holds released after only verified non-billable upstream rejections."},
				{"modurelay_billing_inflight_reservation_release_errors_total", "counter", "Unconfirmed releases of non-billable durable reservations."},
				{"modurelay_billing_inflight_reservation_store_errors_total", "counter", "Balance in-flight reservation store errors on this instance."},
				{"modurelay_billing_inflight_reservation_duration_seconds_total", "counter", "Cumulative balance reservation admission duration on this instance."},
			} {
				if value, present := values[metric.name]; present {
					fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s %s\n%s %.12g\n", metric.name, metric.help, metric.name, metric.kind, metric.name, value)
				}
			}
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", []byte(out.String()))
	})
	r.GET("/metrics", func(c *gin.Context) {
		provided, valid := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		actual := sha256.Sum256([]byte(provided))
		if token == "" || !valid || subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		if source == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		stats, snapshot, err := source.GetClusterMetrics(ctx)
		if err != nil || stats == nil || snapshot == nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		var out strings.Builder
		gauge := func(name, help string, value float64) {
			fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s gauge\n%s %.12g\n", name, help, name, name, value)
		}
		gauge("modurelay_cluster_qps", "Completed requests per second across the cluster over the last 60 seconds.", float64(stats.SuccessCount+stats.ErrorCountTotal)/60)
		gauge("modurelay_cluster_tps", "Input output and cache tokens per second across the cluster over the last 60 seconds.", float64(stats.TokenConsumed)/60)
		gauge("modurelay_cluster_requests_window", "Completed successful and failed requests across the cluster in the last 60 seconds.", float64(stats.SuccessCount+stats.ErrorCountTotal))
		gauge("modurelay_cluster_errors_window", "Failed requests across the cluster in the last 60 seconds.", float64(stats.ErrorCountTotal))
		gauge("modurelay_cluster_tokens_window", "Tokens across the cluster in the last 60 seconds.", float64(stats.TokenConsumed))
		gauge("modurelay_cluster_window_end_timestamp_seconds", "End timestamp of the shared traffic measurement window.", float64(stats.EndTime.Unix()))
		gauge("modurelay_cluster_instances", "Instances with a fresh runtime heartbeat; expired instances are excluded after 45 seconds.", float64(snapshot.InstanceCount))
		gauge("modurelay_cluster_runtime_timestamp_seconds", "Newest runtime heartbeat timestamp.", float64(snapshot.CreatedAt.Unix()))
		if capacitySource, ok := source.(interface {
			DatabaseInstanceCapacity(context.Context) *service.OpsDatabaseCapacity
		}); ok {
			if capacity := capacitySource.DatabaseInstanceCapacity(ctx); capacity != nil {
				for _, item := range []struct {
					prefix string
					value  service.OpsDatabaseInstanceCapacity
				}{
					{"modurelay_database_instance", capacity.PostgreSQL},
					{"modurelay_redis_instance", capacity.Redis},
				} {
					if item.value.State == "Available" && item.value.Used != nil && item.value.Limit != nil && *item.value.Limit > 0 {
						gauge(item.prefix+"_connections", "Shared database-server connections; do not sum across application pods.", float64(*item.value.Used))
						gauge(item.prefix+"_max_connections", "Shared database-server connection capacity from standard server protocol.", float64(*item.value.Limit))
					}
				}
			}
		}
		if limits, ok := source.(interface{ MonitoringPodLimitMetrics(context.Context) string }); ok {
			_, _ = out.WriteString(limits.MonitoringPodLimitMetrics(ctx))
		}
		if jobs, ok := source.(interface {
			MonitoringJobHeartbeats(context.Context) (map[string]float64, error)
		}); ok {
			if heartbeats, err := jobs.MonitoringJobHeartbeats(ctx); err == nil {
				_, _ = out.WriteString("# HELP modurelay_ops_job_last_success_timestamp_seconds Last successful shared Ops background job.\n# TYPE modurelay_ops_job_last_success_timestamp_seconds gauge\n")
				for _, job := range []string{"ops_metrics_collector", "ops_alert_evaluator", "ops_billing_reconciliation"} {
					if timestamp, present := heartbeats[job]; present {
						fmt.Fprintf(&out, "modurelay_ops_job_last_success_timestamp_seconds{job_name=%q} %.12g\n", job, timestamp)
					}
				}
			}
		}
		if integritySource, ok := source.(interface {
			BillingIntegrityMetrics(context.Context) (map[string]float64, error)
		}); ok {
			// Unknown shared integrity is explicitly fail-closed. A missing metric
			// or a failed query must never be interpreted as a healthy snapshot.
			integrityAvailable := 0.0
			values, integrityErr := integritySource.BillingIntegrityMetrics(ctx)
			if integrityErr == nil {
				if value, present := values["modurelay_billing_integrity_available"]; present {
					integrityAvailable = value
				}
				if value, present := values["modurelay_billing_recording_gaps_unreviewed"]; present {
					gauge("modurelay_billing_recording_gaps_unreviewed", "Unreviewed billing observation gaps across the shared cluster.", value)
				}
			}
			gauge("modurelay_billing_integrity_available", "Whether the shared billing integrity snapshot is fresh and complete (1 or 0).", integrityAvailable)
		}
		for _, metric := range []struct {
			name, help string
			value      *int
		}{
			{"modurelay_cluster_db_connections_active", "Sum of active primary database pool connections across live instances.", snapshot.DBConnActive},
			{"modurelay_cluster_db_connections_idle", "Sum of idle primary database pool connections across live instances.", snapshot.DBConnIdle},
			{"modurelay_cluster_db_connections_limit", "Sum of configured primary database pool connection limits across live instances.", snapshot.DBMaxOpenConns},
			{"modurelay_cluster_redis_connections", "Sum of Redis connections across live instances and Redis nodes.", snapshot.RedisConnTotal},
			{"modurelay_cluster_redis_connections_idle", "Sum of idle Redis connections across live instances and Redis nodes.", snapshot.RedisConnIdle},
			{"modurelay_cluster_goroutines", "Sum of goroutines across live instances.", snapshot.GoroutineCount},
		} {
			if metric.value != nil {
				gauge(metric.name, metric.help, float64(*metric.value))
			}
		}
		if snapshot.CPUUsagePercent != nil {
			gauge("modurelay_cluster_cpu_usage_percent", "Mean CPU utilization percentage across live instances.", *snapshot.CPUUsagePercent)
		}
		if snapshot.MemoryUsedMB != nil {
			gauge("modurelay_cluster_memory_used_bytes", "Sum of memory usage across live instances.", float64(*snapshot.MemoryUsedMB)*1024*1024)
		}
		if snapshot.MemoryTotalMB != nil {
			gauge("modurelay_cluster_memory_limit_bytes", "Sum of reported memory capacity across live instances.", float64(*snapshot.MemoryTotalMB)*1024*1024)
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", []byte(out.String()))
	})
}
