/**
 * Admin Ops API endpoints (vNext)
 * - Error logs list/detail
 * - Dashboard overview (raw path)
 */

import { apiClient, buildGatewayUrl } from '../client'
import type { PaginatedResponse } from '@/types'

export type OpsQueryMode = 'auto' | 'raw' | 'preagg'

export interface OpsRequestOptions {
  signal?: AbortSignal
}

export type OpsUpstreamErrorEvent = {
  at_unix_ms?: number
  platform?: string
  account_id?: number
  account_name?: string
  upstream_status_code?: number
  upstream_request_id?: string
  kind?: string
  message?: string
  detail?: string
  /** 本次尝试实际发给上游的身份上报请求头（请求头覆写变量生成），键为小写头名 */
  reported_headers?: Record<string, string>
}

export interface OpsDashboardOverview {
  start_time: string
  end_time: string
  platform: string
  group_id?: number | null

  health_score?: number

  system_metrics?: OpsSystemMetricsSnapshot | null
  job_heartbeats?: OpsJobHeartbeat[] | null

  success_count: number
  error_count_total: number
  business_limited_count: number
  error_count_sla: number
  request_count_total: number
  request_count_sla: number

  token_consumed: number

  sla: number
  error_rate: number
  upstream_error_rate: number
  upstream_error_count_excl_429_529: number
  upstream_429_count: number
  upstream_529_count: number

  qps: {
    current: number
    peak: number
    avg: number
  }
  tps: {
    current: number
    peak: number
    avg: number
  }

  output_tps?: {
    p5: number | null
    p10: number | null
    p50: number | null
    avg: number | null
    sample_count: number
  } | null

  duration: OpsPercentiles
  ttft: OpsPercentiles
}

export interface OpsPercentiles {
  p50_ms?: number | null
  p90_ms?: number | null
  p95_ms?: number | null
  p99_ms?: number | null
  avg_ms?: number | null
  max_ms?: number | null
}

export interface OpsThroughputTrendPoint {
  bucket_start: string
  request_count: number
  token_consumed: number
  switch_count?: number
  qps: number
  tps: number
}

export interface OpsThroughputPlatformBreakdownItem {
  platform: string
  request_count: number
  token_consumed: number
}

export interface OpsThroughputGroupBreakdownItem {
  group_id: number
  group_name: string
  request_count: number
  token_consumed: number
}

export interface OpsThroughputTrendResponse {
  bucket: string
  points: OpsThroughputTrendPoint[]
  by_platform?: OpsThroughputPlatformBreakdownItem[]
  top_groups?: OpsThroughputGroupBreakdownItem[]
}

export type OpsRequestKind = 'success' | 'error'
export type OpsRequestDetailsKind = OpsRequestKind | 'all'
export type OpsRequestDetailsSort = 'created_at_desc' | 'duration_desc' | 'ttft_desc'

export interface OpsRequestDetail {
  kind: OpsRequestKind
  created_at: string
  request_id: string

  platform?: string
  model?: string
  duration_ms?: number | null
  first_token_ms?: number | null
  status_code?: number | null

  error_id?: number | null
  phase?: string
  severity?: string
  message?: string

  user_id?: number | null
  api_key_id?: number | null
  account_id?: number | null
  group_id?: number | null

  stream?: boolean
}

export interface OpsRequestDetailsParams {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string

  kind?: OpsRequestDetailsKind

  platform?: string
  group_id?: number | null

  user_id?: number
  api_key_id?: number
  account_id?: number

  model?: string
  request_id?: string
  q?: string

  min_duration_ms?: number
  max_duration_ms?: number

  sort?: OpsRequestDetailsSort

  page?: number
  page_size?: number
}

export type OpsRequestDetailsResponse = PaginatedResponse<OpsRequestDetail>

export interface OpsLatencyHistogramBucket {
  range: string
  count: number
}

export interface OpsLatencyHistogramResponse {
  start_time: string
  end_time: string
  platform: string
  group_id?: number | null

  total_requests: number
  buckets: OpsLatencyHistogramBucket[]
}

export interface OpsErrorTrendPoint {
  bucket_start: string
  error_count_total: number
  business_limited_count: number
  error_count_sla: number
  upstream_error_count_excl_429_529: number
  upstream_429_count: number
  upstream_529_count: number
}

export interface OpsErrorTrendResponse {
  bucket: string
  points: OpsErrorTrendPoint[]
}

export interface OpsErrorDistributionItem {
  status_code: number
  total: number
  sla: number
  business_limited: number
}

export interface OpsErrorDistributionResponse {
  total: number
  items: OpsErrorDistributionItem[]
}

export interface OpsDashboardSnapshotV2Response {
  generated_at: string
  overview: OpsDashboardOverview
  throughput_trend: OpsThroughputTrendResponse
  error_trend: OpsErrorTrendResponse
}

export type OpsOpenAITokenStatsTimeRange = '30m' | '1h' | '1d' | '15d' | '30d'

export interface OpsOpenAITokenStatsItem {
  model: string
  request_count: number
  avg_tokens_per_sec?: number | null
  avg_first_token_ms?: number | null
  total_output_tokens: number
  avg_duration_ms: number
  requests_with_first_token: number
}

export interface OpsOpenAITokenStatsResponse {
  time_range: OpsOpenAITokenStatsTimeRange
  start_time: string
  end_time: string
  platform?: string
  group_id?: number | null
  items: OpsOpenAITokenStatsItem[]
  total: number
  page?: number
  page_size?: number
  top_n?: number | null
}

export interface OpsOpenAITokenStatsParams {
  time_range?: OpsOpenAITokenStatsTimeRange
  platform?: string
  group_id?: number | null
  page?: number
  page_size?: number
  top_n?: number
}

export interface CapacityPlanInput {
  total: number
  hot: number
  replicas: number
  loss: number
  surge: number
  instance: number
  ordinary_user: number
  site: number
  writer_per_replica: number
  writer_budget: number
  body_mib: number
  dispatch_max: number
  burst: number
  burst_user: number
  headroom_pct: number
  tested_per_replica: number
  hot_quota: number
  dispatch_wait_ms: number
  queue_budget_ms: number
}

export interface CapacityPlanContext {
  cluster: boolean
  elastic: boolean
  replicas: number | null
  site: number
  instance: number
  ordinary_user: number
  burst: number
  burst_user: number
  journal: number
  user_journal: number
  body_mib: number
  dispatch_max: number
  dispatch_wait_ms: number
  queue_budget_ms: number
  admission_pool: number
  dispatch_window: number | null
  dispatch_ceiling: number | null
  dispatch_timeouts: number | null
  writer_per_replica: number | null
  postgresql: { used: number; limit: number } | null
  redis: { used: number; limit: number } | null
  sample_at: string | null
}

export interface CapacityPlanReport {
  issues: ('site' | 'writer' | 'lanes' | 'scale' | 'quota' | 'tested')[]
  plan: {
    required_total_per_replica: number
    burst_user_slots_per_replica: number
    required_ordinary_per_replica: number
    required_hot_per_replica: number
    minimum_replicas: number
    maximum_replicas: number
    dispatch_wait_ms: number
    queue_budget_ms: number
    site_grant_required_including_surge: number
    writer_client_ceiling_including_surge: number
    ordinary_slots_per_replica: number
    burst_slots_per_replica: number
    ordinary_slots_after_loss: number
    single_hot_user_slots_after_loss: number
    single_hot_user_handoff_ceiling_after_loss: number
    minimum_journal_max_in_flight_per_replica: number
    minimum_journal_max_in_flight_per_user: number
  }
}

const capacityEndpoint = '/admin/ops/monitoring/capacity-plan'
export const capacityPlanAPI = {
  async context(signal: AbortSignal) {
    const { data } = await apiClient.get<CapacityPlanContext>(capacityEndpoint, { signal })
    return data
  },
  async calculate(input: CapacityPlanInput, signal: AbortSignal) {
    const { data } = await apiClient.post<CapacityPlanReport>(capacityEndpoint, input, { signal })
    return data
  }
}

export interface OpsDatabasePoolStats {
  instance: string
  role: 'primary' | 'advisory_lock' | 'read_replica' | 'billing_background' | 'billing_settlement' | 'billing_admission'
  active: number
  idle: number
  limit: number
  wait_count: number
  wait_seconds: number
}
export interface OpsDatabaseInstanceCapacity {
  state: 'Available' | 'Unknown'
  source: string
  used: number | null
  limit: number | null
  node?: string
  nodes?: OpsDatabaseInstanceCapacity[]
}
export interface OpsDatabaseCapacity {
  database_pools?: OpsDatabasePoolStats[]
  postgresql: OpsDatabaseInstanceCapacity
  redis: OpsDatabaseInstanceCapacity
  postgresql_pool_limit: number | null
  redis_pool_limit: number | null
}

export interface OpsSystemMetricsSnapshot {
  capacity?: OpsDatabaseCapacity | null
  id: number
  created_at: string
  window_minutes: number

  cpu_usage_percent?: number | null
  memory_used_mb?: number | null
  memory_total_mb?: number | null
  memory_usage_percent?: number | null

  db_ok?: boolean | null
  redis_ok?: boolean | null

  // Config-derived limits (best-effort) for rendering "current vs max".
  db_max_open_conns?: number | null
  redis_pool_size?: number | null

  redis_conn_total?: number | null
  redis_conn_idle?: number | null

  db_conn_active?: number | null
  db_conn_idle?: number | null
  db_conn_waiting?: number | null

  goroutine_count?: number | null
  concurrency_queue_depth?: number | null
  account_switch_count?: number | null
}

export type OpsJobExecutionState = 'success' | 'failed' | 'timeout' | 'skipped' | 'running' | 'paused'

export interface OpsJobHeartbeat {
  job_name: string
  execution_state?: OpsJobExecutionState
  last_run_at?: string | null
  last_success_at?: string | null
  last_error_at?: string | null
  last_error?: string | null
  last_duration_ms?: number | null
  last_result?: string | null
  updated_at: string
}

export interface PlatformConcurrencyInfo {
  platform: string
  current_in_use: number
  max_capacity: number
  load_percentage: number
  waiting_in_queue: number
}

export interface GroupConcurrencyInfo {
  group_id: number
  group_name: string
  platform: string
  current_in_use: number
  max_capacity: number
  load_percentage: number
  waiting_in_queue: number
}

export interface AccountConcurrencyInfo {
  account_id: number
  account_name?: string
  platform: string
  group_id: number
  group_name: string
  current_in_use: number
  max_capacity: number
  load_percentage: number
  waiting_in_queue: number
}

export interface OpsConcurrencyStatsResponse {
  enabled: boolean
  platform: Record<string, PlatformConcurrencyInfo>
  group: Record<string, GroupConcurrencyInfo>
  account: Record<string, AccountConcurrencyInfo>
  timestamp?: string
}

export interface UserConcurrencyInfo {
  user_id: number
  user_email: string
  username: string
  current_in_use: number
  max_capacity: number
  load_percentage: number
  waiting_in_queue: number
}

export interface OpsUserConcurrencyStatsResponse {
  enabled: boolean
  user: Record<string, UserConcurrencyInfo>
  timestamp?: string
}

export async function getConcurrencyStats(platform?: string, groupId?: number | null): Promise<OpsConcurrencyStatsResponse> {
  const params: Record<string, any> = {}
  if (platform) {
    params.platform = platform
  }
  if (typeof groupId === 'number' && groupId > 0) {
    params.group_id = groupId
  }

  const { data } = await apiClient.get<OpsConcurrencyStatsResponse>('/admin/ops/concurrency', { params })
  return data
}

export async function getUserConcurrencyStats(): Promise<OpsUserConcurrencyStatsResponse> {
  const { data } = await apiClient.get<OpsUserConcurrencyStatsResponse>('/admin/ops/user-concurrency')
  return data
}

export interface PlatformAvailability {
  platform: string
  total_accounts: number
  available_count: number
  rate_limit_count: number
  error_count: number
}

export interface GroupAvailability {
  group_id: number
  group_name: string
  platform: string
  total_accounts: number
  available_count: number
  rate_limit_count: number
  error_count: number
}

export interface AccountAvailability {
  account_id: number
  account_name: string
  platform: string
  group_id: number
  group_name: string
  status: string
  is_available: boolean
  is_rate_limited: boolean
  rate_limit_reset_at?: string
  rate_limit_remaining_sec?: number
  is_overloaded: boolean
  overload_until?: string
  overload_remaining_sec?: number
  has_error: boolean
  error_message?: string
}

export interface OpsAccountAvailabilityStatsResponse {
  enabled: boolean
  platform: Record<string, PlatformAvailability>
  group: Record<string, GroupAvailability>
  account: Record<string, AccountAvailability>
  timestamp?: string
}

export async function getAccountAvailabilityStats(platform?: string, groupId?: number | null): Promise<OpsAccountAvailabilityStatsResponse> {
  const params: Record<string, any> = {}
  if (platform) {
    params.platform = platform
  }
  if (typeof groupId === 'number' && groupId > 0) {
    params.group_id = groupId
  }
  const { data } = await apiClient.get<OpsAccountAvailabilityStatsResponse>('/admin/ops/account-availability', { params })
  return data
}

export interface OpsRateSummary {
  current: number
  peak: number
  avg: number
}

export interface OpsRealtimeTrafficSummary {
  window: string
  start_time: string
  end_time: string
  platform: string
  group_id?: number | null
  qps: OpsRateSummary
  tps: OpsRateSummary
}

export interface OpsRealtimeTrafficSummaryResponse {
  enabled: boolean
  summary: OpsRealtimeTrafficSummary | null
  timestamp?: string
}

export async function getRealtimeTrafficSummary(
  window: string,
  platform?: string,
  groupId?: number | null
): Promise<OpsRealtimeTrafficSummaryResponse> {
  const params: Record<string, any> = { window }
  if (platform) {
    params.platform = platform
  }
  if (typeof groupId === 'number' && groupId > 0) {
    params.group_id = groupId
  }

  const { data } = await apiClient.get<OpsRealtimeTrafficSummaryResponse>('/admin/ops/realtime-traffic', { params })
  return data
}

/**
 * Subscribe to realtime QPS updates via WebSocket.
 *
 * Note: browsers cannot set Authorization headers for WebSockets.
 * We authenticate via Sec-WebSocket-Protocol using a prefixed token item:
 *   ["sub2api-admin", "jwt.<token>"]
 */
export interface SubscribeQPSOptions {
  token?: string | null
  onOpen?: () => void
  onClose?: (event: CloseEvent) => void
  onError?: (event: Event) => void
  /**
   * Called when the server closes with an application close code that indicates
   * reconnecting is not useful (e.g. feature flag disabled).
   */
  onFatalClose?: (event: CloseEvent) => void
  /**
   * More granular status updates for UI (connecting/reconnecting/offline/etc).
   */
  onStatusChange?: (status: OpsWSStatus) => void
  /**
   * Called when a reconnect is scheduled (helps display "retry in Xs").
   */
  onReconnectScheduled?: (info: { attempt: number, delayMs: number }) => void
  wsBaseUrl?: string
  /**
   * Maximum reconnect attempts. Defaults to Infinity to keep the dashboard live.
   * Set to 0 to disable reconnect.
   */
  maxReconnectAttempts?: number
  reconnectBaseDelayMs?: number
  reconnectMaxDelayMs?: number
  /**
   * Stale connection detection (heartbeat-by-observation).
   * If no messages are received within this window, the socket is closed to trigger a reconnect.
   * Set to 0 to disable.
   */
  staleTimeoutMs?: number
  /**
   * How often to check staleness. Only used when `staleTimeoutMs > 0`.
   */
  staleCheckIntervalMs?: number
}

export type OpsWSStatus = 'connecting' | 'connected' | 'reconnecting' | 'offline' | 'closed'

export const OPS_WS_CLOSE_CODES = {
  REALTIME_DISABLED: 4001
} as const

const OPS_WS_BASE_PROTOCOL = 'sub2api-admin'

export function subscribeQPS(onMessage: (data: any) => void, options: SubscribeQPSOptions = {}): () => void {
  let ws: WebSocket | null = null
  let reconnectAttempts = 0
  const maxReconnectAttempts = Number.isFinite(options.maxReconnectAttempts as number)
    ? (options.maxReconnectAttempts as number)
    : Infinity
  const baseDelayMs = options.reconnectBaseDelayMs ?? 1000
  const maxDelayMs = options.reconnectMaxDelayMs ?? 30000
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let shouldReconnect = true
  let isConnecting = false
  let hasConnectedOnce = false
  let lastMessageAt = 0
  const staleTimeoutMs = options.staleTimeoutMs ?? 120_000
  const staleCheckIntervalMs = options.staleCheckIntervalMs ?? 30_000
  let staleTimer: ReturnType<typeof setInterval> | null = null

  const setStatus = (status: OpsWSStatus) => {
    options.onStatusChange?.(status)
  }

  const clearReconnectTimer = () => {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  const clearStaleTimer = () => {
    if (staleTimer) {
      clearInterval(staleTimer)
      staleTimer = null
    }
  }

  const startStaleTimer = () => {
    clearStaleTimer()
    if (!staleTimeoutMs || staleTimeoutMs <= 0) return
    staleTimer = setInterval(() => {
      if (!shouldReconnect) return
      if (!ws || ws.readyState !== WebSocket.OPEN) return
      if (!lastMessageAt) return
      const ageMs = Date.now() - lastMessageAt
      if (ageMs > staleTimeoutMs) {
        // Treat as a half-open connection; closing triggers the normal reconnect path.
        ws.close()
      }
    }, staleCheckIntervalMs)
  }

  const scheduleReconnect = () => {
    if (!shouldReconnect) return
    if (hasConnectedOnce && reconnectAttempts >= maxReconnectAttempts) return

    // If we're offline, wait for the browser to come back online.
    if (typeof navigator !== 'undefined' && 'onLine' in navigator && !navigator.onLine) {
      setStatus('offline')
      return
    }

    const expDelay = baseDelayMs * Math.pow(2, reconnectAttempts)
    const delay = Math.min(expDelay, maxDelayMs)
    const jitter = Math.floor(Math.random() * 250)
    clearReconnectTimer()
    reconnectTimer = setTimeout(() => {
      reconnectAttempts++
      connect()
    }, delay + jitter)
    options.onReconnectScheduled?.({ attempt: reconnectAttempts + 1, delayMs: delay + jitter })
  }

  const handleOnline = () => {
    if (!shouldReconnect) return
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return
    connect()
  }

  const handleOffline = () => {
    setStatus('offline')
  }

  const connect = () => {
    if (!shouldReconnect) return
    if (isConnecting) return
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return
    if (hasConnectedOnce && reconnectAttempts >= maxReconnectAttempts) return

    isConnecting = true
    setStatus(hasConnectedOnce ? 'reconnecting' : 'connecting')
    const wsBaseUrl = options.wsBaseUrl || import.meta.env.VITE_WS_BASE_URL
    const wsURL = wsBaseUrl
      ? new URL(`${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${wsBaseUrl}/api/v1/admin/ops/ws/qps`)
      : new URL(buildGatewayUrl('/api/v1/admin/ops/ws/qps').replace(/^http/, 'ws'))

    // Do NOT put admin JWT in the URL query string (it can leak via access logs, proxies, etc).
    // Browsers cannot set Authorization headers for WebSockets, so we pass the token via
    // Sec-WebSocket-Protocol (subprotocol list): ["sub2api-admin", "jwt.<token>"].
    const rawToken = String(options.token ?? localStorage.getItem('auth_token') ?? '').trim()
    const protocols: string[] = [OPS_WS_BASE_PROTOCOL]
    if (rawToken) protocols.push(`jwt.${rawToken}`)

    ws = new WebSocket(wsURL.toString(), protocols)

    ws.onopen = () => {
      reconnectAttempts = 0
      isConnecting = false
      hasConnectedOnce = true
      clearReconnectTimer()
      lastMessageAt = Date.now()
      startStaleTimer()
      setStatus('connected')
      options.onOpen?.()
    }

    ws.onmessage = (e) => {
      try {
        const data = JSON.parse(e.data)
        lastMessageAt = Date.now()
        onMessage(data)
      } catch (err) {
        console.warn('[OpsWS] Failed to parse message:', err)
      }
    }

    ws.onerror = (error) => {
      console.error('[OpsWS] Connection error:', error)
      options.onError?.(error)
    }

    ws.onclose = (event) => {
      isConnecting = false
      options.onClose?.(event)
      clearStaleTimer()
      ws = null

      // If the server explicitly tells us to stop reconnecting, honor it.
      if (event && typeof event.code === 'number' && event.code === OPS_WS_CLOSE_CODES.REALTIME_DISABLED) {
        shouldReconnect = false
        clearReconnectTimer()
        setStatus('closed')
        options.onFatalClose?.(event)
        return
      }

      scheduleReconnect()
    }
  }

  window.addEventListener('online', handleOnline)
  window.addEventListener('offline', handleOffline)
  connect()

  return () => {
    shouldReconnect = false
    window.removeEventListener('online', handleOnline)
    window.removeEventListener('offline', handleOffline)
    clearReconnectTimer()
    clearStaleTimer()
    if (ws) ws.close()
    ws = null
    setStatus('closed')
  }
}

export type OpsSeverity = string
export type OpsPhase = string

export type AlertSeverity = 'critical' | 'warning' | 'info'
export type ThresholdMode = 'count' | 'percentage' | 'both'
export type MetricType =
  | 'db_advisory_lock_pool_usage_percent'
  | 'db_read_replica_pool_usage_percent'
  | 'billing_ledger_mismatches'
  | 'billing_compensation_backlog'
  | 'billing_failed_settlements'
  | 'request_count_started'
  | 'pod_oom_count'
  | 'hpa_target_cpu_utilization_percent'
  | 'hpa_target_memory_utilization_percent'
  | 'deployment_cpu_usage_percent'
  | 'deployment_memory_usage_percent'
  | 'deployment_restarts'
  | 'deployment_oom'
  | 'deployment_oom_count'
  | 'db_instance_connections'
  | 'db_instance_limit'
  | 'redis_instance_connections'
  | 'redis_instance_limit'
  | 'qps_started'
  | 'rpm_started'
  | 'db_instance_usage_percent'
  | 'redis_instance_usage_percent'
  | 'db_pool_wait_count'
  | 'db_pool_wait_duration_ms'
  | 'redis_pool_timeout_count'
  | 'qps'
  | 'rpm'
  | 'request_count'
  | 'pod_cpu_cores'
  | 'pod_cpu_limit_cores'
  | 'cluster_cpu_usage_percent'
  | 'pod_memory_bytes'
  | 'pod_memory_limit_bytes'
  | 'pod_ready'
  | 'pod_pending'
  | 'pod_unschedulable'
  | 'pod_crash_loop'
  | 'pod_cpu_throttling_percent'
  | 'hpa_current_replicas'
  | 'hpa_desired_replicas'
  | 'hpa_max_replicas'
  | 'hpa_at_max'
  | 'deployment_desired_replicas'
  | 'deployment_available_replicas'
  | 'deployment_ready_replicas'
  | 'scrape_up'
  | 'monitoring_source_unavailable'
  | 'billing_missing_usage_logs'
  | 'billing_amount_mismatches'
  | 'http_p95_ms'
  | 'http_p99_ms'
  | 'ttft_p95_ms'
  | 'ttft_p99_ms'
  | 'http_4xx_count'
  | 'http_5xx_count'
  | 'http_429_count'
  | 'http_4xx_rate'
  | 'http_5xx_rate'
  | 'pod_cpu_usage_percent'
  | 'pod_memory_usage_percent'
  | 'pod_restarts'
  | 'pod_oom'
  | 'success_rate'
  | 'error_rate'
  | 'upstream_error_rate'
  | 'cpu_usage_percent'
  | 'memory_usage_percent'
  | 'db_pool_usage_percent'
  | 'redis_pool_usage_percent'
  | 'concurrency_queue_depth'
  | 'group_available_accounts'
  | 'group_available_ratio'
  | 'group_rate_limit_ratio'
  | 'account_rate_limited_count'
  | 'account_error_count'
  | 'account_error_ratio'
  | 'account_temp_unscheduled_count'
  | 'overload_account_count'
export type Operator = '>' | '>=' | '<' | '<=' | '==' | '!='

export interface AlertRule {
  id?: number
  name: string
  description?: string
  enabled: boolean
  metric_type: MetricType
  operator: Operator
  threshold: number
  window_minutes: number
  sustained_minutes: number
  severity: OpsSeverity
  cooldown_minutes: number
  min_requests?: number
  notify_email: boolean
  data_status?: string
  filters?: Record<string, any>
  created_at?: string
  updated_at?: string
  last_triggered_at?: string | null
}

export interface AlertEvent {
  id: number
  rule_id: number
  severity: OpsSeverity | string
  status: 'firing' | 'resolved' | 'manual_resolved' | string
  title?: string
  description?: string
  metric_value?: number
  threshold_value?: number
  dimensions?: Record<string, any>
  fired_at: string
  resolved_at?: string | null
  email_sent: boolean
  created_at: string
}

export interface EmailNotificationConfig {
  alert: {
    enabled: boolean
    recipients: string[]
    min_severity: AlertSeverity | ''
    rate_limit_per_hour: number
    batching_window_seconds: number
    include_resolved_alerts: boolean
  }
  report: {
    enabled: boolean
    recipients: string[]
    daily_summary_enabled: boolean
    daily_summary_schedule: string
    weekly_summary_enabled: boolean
    weekly_summary_schedule: string
    error_digest_enabled: boolean
    error_digest_schedule: string
    error_digest_min_count: number
    account_health_enabled: boolean
    account_health_schedule: string
    account_health_error_rate_threshold: number
  }
}

export interface OpsMetricThresholds {
  sla_percent_min?: number | null                 // SLA低于此值变红
  ttft_p99_ms_max?: number | null                 // TTFT P99高于此值变红
  request_error_rate_percent_max?: number | null  // 请求错误率高于此值变红
  upstream_error_rate_percent_max?: number | null // 上游错误率高于此值变红
}

export interface OpsDistributedLockSettings {
  enabled: boolean
  key: string
  ttl_seconds: number
}

export interface OpsAlertRuntimeSettings {
  evaluation_interval_seconds: number
  distributed_lock: OpsDistributedLockSettings
  silencing: {
    enabled: boolean
    global_until_rfc3339: string
    global_reason: string
    entries?: Array<{
      rule_id?: number
      severities?: Array<OpsSeverity | string>
      until_rfc3339: string
      reason: string
    }>
  }
  thresholds: OpsMetricThresholds // 指标阈值配置
}

export interface OpsOpenAIAccountQuotaAutoPauseSettings {
  default_threshold_5h: number // 0~1，0 表示不启用全局默认 5h 阈值
  default_threshold_7d: number // 0~1，0 表示不启用全局默认 7d 阈值
}

export interface OpsAdvancedSettings {
  data_retention: OpsDataRetentionSettings
  aggregation: OpsAggregationSettings
  openai_account_quota_auto_pause: OpsOpenAIAccountQuotaAutoPauseSettings
  ignore_count_tokens_errors: boolean
  ignore_context_canceled: boolean
  ignore_no_available_accounts: boolean
  ignore_invalid_api_key_errors: boolean
  ignore_insufficient_balance_errors: boolean
  display_openai_token_stats: boolean
  display_alert_events: boolean
  auto_refresh_enabled: boolean
  auto_refresh_interval_seconds: number
}

export interface OpsDataRetentionSettings {
  cleanup_enabled: boolean
  cleanup_schedule: string
  error_log_retention_days: number
  minute_metrics_retention_days: number
  hourly_metrics_retention_days: number
}

export interface OpsAggregationSettings {
  aggregation_enabled: boolean
}

export interface OpsRuntimeLogConfig {
  level: 'debug' | 'info' | 'warn' | 'error'
  persist_access_logs: boolean
  enable_sampling: boolean
  sampling_initial: number
  sampling_thereafter: number
  caller: boolean
  stacktrace_level: 'none' | 'error' | 'fatal'
  retention_days: number
  request_retention_days: number
  source?: string
  updated_at?: string
  updated_by_user_id?: number
}

export interface OpsSystemLog {
  id: number
  created_at: string
  host: string
  level: string
  component: string
  message: string
  request_id?: string
  client_request_id?: string
  user_id?: number | null
  api_key_id?: number | null
  account_id?: number | null
  platform?: string
  model?: string
  extra?: Record<string, any>
}

export type OpsSystemLogListResponse = PaginatedResponse<OpsSystemLog>

export interface OpsSystemLogQuery {
  page?: number
  page_size?: number
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h' | '7d' | '30d'
  start_time?: string
  end_time?: string
  host?: string
  level?: string
  component?: string
  request_id?: string
  client_request_id?: string
  user_id?: number | null
  api_key_id?: number | null
  account_id?: number | null
  platform?: string
  model?: string
  q?: string
}

export interface OpsSystemLogCleanupRequest {
  start_time?: string
  end_time?: string
  host?: string
  level?: string
  component?: string
  request_id?: string
  client_request_id?: string
  user_id?: number | null
  api_key_id?: number | null
  account_id?: number | null
  platform?: string
  model?: string
  q?: string
}

export interface OpsSystemLogSinkHealth {
  queue_depth: number
  queue_capacity: number
  dropped_count: number
  write_failed_count: number
  written_count: number
  avg_write_delay_ms: number
  last_error?: string
}

export interface OpsErrorLog {
  id: number
  created_at: string

  // Standardized classification
  phase: OpsPhase
  type: string
  error_owner: 'client' | 'provider' | 'platform' | string
  error_source: 'client_request' | 'upstream_http' | 'gateway' | string

  severity: OpsSeverity
  status_code: number
  platform: string
  model: string

  resolved: boolean
  resolved_at?: string | null
  resolved_by_user_id?: number | null

  client_request_id: string
  request_id: string
  message: string

  user_id?: number | null
  user_email: string
  api_key_id?: number | null
  // 关联 api_key 名称（后端 LEFT JOIN api_keys；软删保留 name，故已删 key 仍有原名）。
  api_key_name?: string
  api_key_deleted?: boolean
  account_id?: number | null
  account_name: string
  group_id?: number | null
  group_name: string

  client_ip?: string | null
  request_path?: string
  stream?: boolean

  // Error observability context (endpoint + model mapping)
  inbound_endpoint?: string
  upstream_endpoint?: string
  requested_model?: string
  upstream_model?: string
  request_type?: number | null
  user_agent?: string

}

export interface OpsErrorDetail extends OpsErrorLog {
  error_body: string

  // Upstream context (optional; enriched by gateway services)
  upstream_status_code?: number | null
  upstream_error_message?: string
  upstream_error_detail?: string
  upstream_errors?: string

  auth_latency_ms?: number | null
  routing_latency_ms?: number | null
  upstream_latency_ms?: number | null
  response_latency_ms?: number | null
  time_to_first_token_ms?: number | null

  is_business_limited: boolean

  // Bound (non-deleted) key prefix, snapshotted at error time
  api_key_prefix?: string | null
}

export type OpsErrorLogsResponse = PaginatedResponse<OpsErrorLog>

export async function getDashboardOverview(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsDashboardOverview> {
  const { data } = await apiClient.get<OpsDashboardOverview>('/admin/ops/dashboard/overview', {
    params,
    signal: options.signal
  })
  return data
}

export async function getDashboardSnapshotV2(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsDashboardSnapshotV2Response> {
  const { data } = await apiClient.get<OpsDashboardSnapshotV2Response>('/admin/ops/dashboard/snapshot-v2', {
    params,
    signal: options.signal
  })
  return data
}

export async function getThroughputTrend(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsThroughputTrendResponse> {
  const { data } = await apiClient.get<OpsThroughputTrendResponse>('/admin/ops/dashboard/throughput-trend', {
    params,
    signal: options.signal
  })
  return data
}

export async function getLatencyHistogram(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsLatencyHistogramResponse> {
  const { data } = await apiClient.get<OpsLatencyHistogramResponse>('/admin/ops/dashboard/latency-histogram', {
    params,
    signal: options.signal
  })
  return data
}

export async function getErrorTrend(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsErrorTrendResponse> {
  const { data } = await apiClient.get<OpsErrorTrendResponse>('/admin/ops/dashboard/error-trend', {
    params,
    signal: options.signal
  })
  return data
}

export async function getErrorDistribution(
  params: {
  time_range?: '5m' | '30m' | '1h' | '6h' | '24h'
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  mode?: OpsQueryMode
  },
  options: OpsRequestOptions = {}
): Promise<OpsErrorDistributionResponse> {
  const { data } = await apiClient.get<OpsErrorDistributionResponse>('/admin/ops/dashboard/error-distribution', {
    params,
    signal: options.signal
  })
  return data
}

export async function getOpenAITokenStats(
  params: OpsOpenAITokenStatsParams,
  options: OpsRequestOptions = {}
): Promise<OpsOpenAITokenStatsResponse> {
  const { data } = await apiClient.get<OpsOpenAITokenStatsResponse>('/admin/ops/dashboard/openai-token-stats', {
    params,
    signal: options.signal
  })
  return data
}

export type OpsErrorListView = 'errors' | 'excluded' | 'all'

export type OpsErrorListQueryParams = {
  page?: number
  page_size?: number
  time_range?: string
  start_time?: string
  end_time?: string
  platform?: string
  group_id?: number | null
  account_id?: number | null
  user_id?: number
  api_key_id?: number
  // 模型过滤：后端以 COALESCE(requested_model, model) 精确匹配（admin 路径）。
  model?: string

  phase?: string
  // 分类(用户侧粗分类码,如 auth/rate_limit/upstream),后端反查为 phase/type ANY 条件
  category?: string
  error_owner?: string
  error_source?: string
  resolved?: string
  view?: OpsErrorListView

  q?: string
  status_codes?: string
  status_codes_other?: string

  // 服务端排序,列白名单见后端 opsErrorLogsOrderBy(created_at/model/status_code)
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

// Legacy unified endpoints
export async function listErrorLogs(params: OpsErrorListQueryParams): Promise<OpsErrorLogsResponse> {
  const { data } = await apiClient.get<OpsErrorLogsResponse>('/admin/ops/errors', { params })
  return data
}

export async function getErrorLogDetail(id: number): Promise<OpsErrorDetail> {
  const { data } = await apiClient.get<OpsErrorDetail>(`/admin/ops/errors/${id}`)
  return data
}

export async function updateErrorResolved(errorId: number, resolved: boolean): Promise<void> {
  await apiClient.put(`/admin/ops/errors/${errorId}/resolve`, { resolved })
}

// New split endpoints
export async function listRequestErrors(params: OpsErrorListQueryParams): Promise<OpsErrorLogsResponse> {
  const { data } = await apiClient.get<OpsErrorLogsResponse>('/admin/ops/request-errors', { params })
  return data
}

export async function listUpstreamErrors(params: OpsErrorListQueryParams): Promise<OpsErrorLogsResponse> {
  const { data } = await apiClient.get<OpsErrorLogsResponse>('/admin/ops/upstream-errors', { params })
  return data
}

export async function getRequestErrorDetail(id: number): Promise<OpsErrorDetail> {
  const { data } = await apiClient.get<OpsErrorDetail>(`/admin/ops/request-errors/${id}`)
  return data
}

export async function getUpstreamErrorDetail(id: number): Promise<OpsErrorDetail> {
  const { data } = await apiClient.get<OpsErrorDetail>(`/admin/ops/upstream-errors/${id}`)
  return data
}

export async function updateRequestErrorResolved(errorId: number, resolved: boolean): Promise<void> {
  await apiClient.put(`/admin/ops/request-errors/${errorId}/resolve`, { resolved })
}

export async function updateUpstreamErrorResolved(errorId: number, resolved: boolean): Promise<void> {
  await apiClient.put(`/admin/ops/upstream-errors/${errorId}/resolve`, { resolved })
}

export async function listRequestErrorUpstreamErrors(
  id: number,
  params: OpsErrorListQueryParams = {},
  options: { include_detail?: boolean } = {}
): Promise<PaginatedResponse<OpsErrorDetail>> {
  const query: Record<string, any> = { ...params }
  if (options.include_detail) query.include_detail = '1'
  const { data } = await apiClient.get<PaginatedResponse<OpsErrorDetail>>(`/admin/ops/request-errors/${id}/upstream-errors`, { params: query })
  return data
}

export async function listRequestDetails(params: OpsRequestDetailsParams): Promise<OpsRequestDetailsResponse> {
  const { data } = await apiClient.get<OpsRequestDetailsResponse>('/admin/ops/requests', { params })
  return data
}

export interface OpsBillingReconciliationProgress {
  backlog?: boolean
  lag_seconds?: number
  scanned_total?: number
  recovered_total?: number
  cursor_created_at?: string | null
  cursor_id?: number
  batch_size?: number
}

export interface OpsBillingHealth extends OpsBillingReconciliationProgress {
  server_time?: string
  stale_after_seconds?: number
  state_reason?: OpsBillingUnknownReason
  operational_state_reason?: OpsBillingUnknownReason
  recording_gaps?: BillingRecordingGap[]
  observation_unpersisted?: number
  operational_state?: 'Available' | 'Unknown'
  operational_checked_at?: string | null
  failed_settlements?: number | null
  compensation_backlog?: number | null
  ledger_mismatches?: number | null
  operations?: Array<{ id: number; intent_id: number; request_id: string; operation: string; state: string; error_code: string; attempts: number; created_at: string; checked_at: string | null }>
  ledger_findings?: Array<{ account_type: string; account_id: number; field: string; opening_amount: string; expected_amount: string; actual_amount: string | null }>

  state: 'Available' | 'Unknown'
  checked_at: string | null
  window_start: string | null
  window_end: string | null
  scanned?: number
  missing_usage_logs: number | null
  amount_mismatches: number | null
  truncated: boolean
  findings: Array<{
    id: number
    settlement_id: number
    request_id: string
    kind: string
    expected_cost: string
    actual_cost: string | null
    first_seen_at: string
    last_seen_at: string
    resolved_at: string | null
  }>
}

export type OpsBillingUnknownReason = 'not_started' | 'stale' | 'clock_skew' | 'incomplete_scan' | 'query_failed' | 'runtime_unavailable' | 'recording_gap' | 'coverage_incomplete'

export async function recheckBillingOperation(id: number, note: string): Promise<void> {
  await apiClient.post(`/admin/ops/monitoring/billing/operations/${id}/recheck`, { note })
}

export async function acknowledgeBillingRecordingGap(instanceId: string, note: string): Promise<void> {
  await apiClient.post(`/admin/ops/monitoring/billing/recording-gaps/${encodeURIComponent(instanceId)}/acknowledge`, { note })
}

export async function getBillingHealth(options: OpsRequestOptions = {}): Promise<OpsBillingHealth> {
  const { data } = await apiClient.get<OpsBillingHealth>('/admin/ops/monitoring/billing', options)
  return data
}

export type OpsMonitoringState = 'Available' | 'Unknown' | 'InsufficientData' | 'NotApplicable'

export interface OpsMonitoringMetric {
  id: string
  unit: string
  kubernetes_only: boolean
}

export interface OpsMonitoringCapabilities {
  sources?: string[]
  external_ingress_adapter?: string
  kubernetes_resources?: boolean
  mode: 'standalone' | 'kubernetes'
  prometheus_configured: boolean
  kubernetes: boolean
  kubernetes_events?: boolean
  cluster_name?: string
  resource_scope?: OpsMonitoringResourceScope
  history: boolean
  max_range_seconds?: number
  max_points_per_series?: number
  metrics: OpsMonitoringMetric[]
}

export interface OpsMonitoringResourceScope {
  cluster?: string
  namespace?: string
  service?: string
  deployment?: string
}

export interface OpsMonitoringPod extends OpsMonitoringResourceScope {
  pod: string
  uid?: string
}

export interface OpsMonitoringResources {
  state: OpsMonitoringState
  reason?: string
  scope: OpsMonitoringResourceScope
  pods: OpsMonitoringPod[]
}

export interface OpsMonitoringQuery {
  protocol?: string
  route?: string
  status_code?: string
  metric: string
  cluster?: string
  namespace?: string
  deployment?: string
  service?: string
  pod?: string
  uid?: string
  source?: string
  window?: '1m' | '5m' | '15m' | '60m'
  start?: string
  end?: string
  step?: number
  min_requests?: number
}

export interface OpsKubernetesEvent {
  object_kind?: string
  object_name?: string
  object_uid?: string
  cluster: string
  namespace: string
  event_uid: string
  pod: string
  pod_uid: string
  reason: string
  type: string
  message: string
  first_seen_at: string
  last_seen_at: string
  count: number
  source: string
}

export interface OpsKubernetesEventsResult {
  state: 'Available' | 'Unknown' | 'NotApplicable'
  reason?: string
  last_collected_at?: string
  events: OpsKubernetesEvent[]
}

export async function getKubernetesEvents(params: Pick<OpsMonitoringQuery, 'cluster' | 'namespace' | 'pod' | 'uid' | 'start' | 'end'> & { limit?: number; object_kind?: string; object_name?: string; object_uid?: string }, options: OpsRequestOptions = {}): Promise<OpsKubernetesEventsResult> {
  const { data } = await apiClient.get<OpsKubernetesEventsResult>('/admin/ops/monitoring/events', { params, signal: options.signal })
  return data
}

export interface OpsMonitoringSeries {
  labels: Record<string, string>
  points: Array<{ timestamp: string; value: number | null; state?: OpsMonitoringState }>
}

export interface OpsMonitoringResult {
  metric: string
  state: OpsMonitoringState
  unit: string
  reason?: string
  source?: string
  step_seconds?: number
  series: OpsMonitoringSeries[]
}

export async function getMonitoringCapabilities(options: OpsRequestOptions = {}): Promise<OpsMonitoringCapabilities> {
  const { data } = await apiClient.get<OpsMonitoringCapabilities>('/admin/ops/monitoring/capabilities', options)
  return data
}

export async function getMonitoringResources(options: OpsRequestOptions = {}): Promise<OpsMonitoringResources> {
  const { data } = await apiClient.get<OpsMonitoringResources>('/admin/ops/monitoring/resources', options)
  return data
}

export async function queryMonitoring(params: OpsMonitoringQuery, options: OpsRequestOptions = {}): Promise<OpsMonitoringResult> {
  const { data } = await apiClient.get<OpsMonitoringResult>('/admin/ops/monitoring/query', { params, signal: options.signal })
  return data
}

export interface OpsAlertDelivery {
  id: number
  event_id: number
  channel: 'email' | 'webhook'
  transition: 'firing' | 'upgrade' | 'resolved'
  target: string
  status: 'pending' | 'sending' | 'sent' | 'failed'
  attempt_history?: Array<{ attempt: number; status: string; error?: string; completed_at: string }>
  attempts: number
  last_error?: string
  next_attempt_at?: string
  created_at: string
  sent_at?: string
}

export async function listAlertDeliveries(eventId: number): Promise<OpsAlertDelivery[]> {
  const { data } = await apiClient.get<OpsAlertDelivery[]>('/admin/ops/alert-deliveries', { params: { event_id: eventId } })
  return data
}

export async function retryAlertDelivery(id: number): Promise<void> {
  await apiClient.post(`/admin/ops/alert-deliveries/${id}/retry`)
}

export async function testAlertWebhook(url: string): Promise<void> {
  await apiClient.post('/admin/ops/alert-webhooks/test', { url })
}

// Alert rules
export async function listAlertRules(): Promise<AlertRule[]> {
  const { data } = await apiClient.get<AlertRule[]>('/admin/ops/alert-rules')
  return data
}

export async function createAlertRule(rule: AlertRule): Promise<AlertRule> {
  const { data } = await apiClient.post<AlertRule>('/admin/ops/alert-rules', rule)
  return data
}

export async function updateAlertRule(id: number, rule: Partial<AlertRule>): Promise<AlertRule> {
  const { data } = await apiClient.put<AlertRule>(`/admin/ops/alert-rules/${id}`, rule)
  return data
}

export async function deleteAlertRule(id: number): Promise<void> {
  await apiClient.delete(`/admin/ops/alert-rules/${id}`)
}

export interface AlertEventsQuery {
  rule_id?: number
  resource_key?: string
  limit?: number
  status?: string
  severity?: string
  email_sent?: boolean
  time_range?: string
  start_time?: string
  end_time?: string
  before_fired_at?: string
  before_id?: number
  platform?: string
  group_id?: number
}

export async function listAlertEvents(params: AlertEventsQuery = {}): Promise<AlertEvent[]> {
  const { data } = await apiClient.get<AlertEvent[]>('/admin/ops/alert-events', { params })
  return data
}

export async function getAlertEvent(id: number): Promise<AlertEvent> {
  const { data } = await apiClient.get<AlertEvent>(`/admin/ops/alert-events/${id}`)
  return data
}

export async function updateAlertEventStatus(id: number, status: 'resolved' | 'manual_resolved'): Promise<void> {
  await apiClient.put(`/admin/ops/alert-events/${id}/status`, { status })
}

export async function createAlertSilence(payload: {
  rule_id: number
  resource_key?: string
  platform: string
  group_id?: number | null
  region?: string | null
  until: string
  reason?: string
}): Promise<void> {
  await apiClient.post('/admin/ops/alert-silences', payload)
}

// Email notification config
export async function getEmailNotificationConfig(): Promise<EmailNotificationConfig> {
  const { data } = await apiClient.get<EmailNotificationConfig>('/admin/ops/email-notification/config')
  return data
}

export async function updateEmailNotificationConfig(config: EmailNotificationConfig): Promise<EmailNotificationConfig> {
  const { data } = await apiClient.put<EmailNotificationConfig>('/admin/ops/email-notification/config', config)
  return data
}

// Runtime settings (DB-backed)
export async function getAlertRuntimeSettings(): Promise<OpsAlertRuntimeSettings> {
  const { data } = await apiClient.get<OpsAlertRuntimeSettings>('/admin/ops/runtime/alert')
  return data
}

export async function updateAlertRuntimeSettings(config: OpsAlertRuntimeSettings): Promise<OpsAlertRuntimeSettings> {
  const { data } = await apiClient.put<OpsAlertRuntimeSettings>('/admin/ops/runtime/alert', config)
  return data
}

export async function getRuntimeLogConfig(): Promise<OpsRuntimeLogConfig> {
  const { data } = await apiClient.get<OpsRuntimeLogConfig>('/admin/ops/runtime/logging')
  return data
}

export async function updateRuntimeLogConfig(config: OpsRuntimeLogConfig): Promise<OpsRuntimeLogConfig> {
  const { data } = await apiClient.put<OpsRuntimeLogConfig>('/admin/ops/runtime/logging', config)
  return data
}

export async function resetRuntimeLogConfig(): Promise<OpsRuntimeLogConfig> {
  const { data } = await apiClient.post<OpsRuntimeLogConfig>('/admin/ops/runtime/logging/reset')
  return data
}

export async function listSystemLogs(params: OpsSystemLogQuery): Promise<OpsSystemLogListResponse> {
  const { data } = await apiClient.get<OpsSystemLogListResponse>('/admin/ops/system-logs', { params })
  return data
}

export async function cleanupSystemLogs(payload: OpsSystemLogCleanupRequest): Promise<{ deleted: number }> {
  const { data } = await apiClient.post<{ deleted: number }>('/admin/ops/system-logs/cleanup', payload)
  return data
}

export async function getSystemLogSinkHealth(): Promise<OpsSystemLogSinkHealth> {
  const { data } = await apiClient.get<OpsSystemLogSinkHealth>('/admin/ops/system-logs/health')
  return data
}

// Advanced settings (DB-backed)
export async function getAdvancedSettings(): Promise<OpsAdvancedSettings> {
  const { data } = await apiClient.get<OpsAdvancedSettings>('/admin/ops/advanced-settings')
  return data
}

export async function updateAdvancedSettings(config: OpsAdvancedSettings): Promise<OpsAdvancedSettings> {
  const { data } = await apiClient.put<OpsAdvancedSettings>('/admin/ops/advanced-settings', config)
  return data
}

// ==================== Metric Thresholds ====================

async function getMetricThresholds(): Promise<OpsMetricThresholds> {
  const { data } = await apiClient.get<OpsMetricThresholds>('/admin/ops/settings/metric-thresholds')
  return data
}

async function updateMetricThresholds(thresholds: OpsMetricThresholds): Promise<void> {
  await apiClient.put('/admin/ops/settings/metric-thresholds', thresholds)
}

export const opsAPI = {
  getKubernetesEvents,
  getBillingHealth,
  recheckBillingOperation,
  acknowledgeBillingRecordingGap,
  getMonitoringCapabilities,
  getMonitoringResources,
  queryMonitoring,
  getDashboardSnapshotV2,
  getDashboardOverview,
  getThroughputTrend,
  getLatencyHistogram,
  getErrorTrend,
  getErrorDistribution,
  getOpenAITokenStats,
  getConcurrencyStats,
  getUserConcurrencyStats,
  getAccountAvailabilityStats,
  getRealtimeTrafficSummary,
  subscribeQPS,

  // Legacy unified endpoints
  listErrorLogs,
  getErrorLogDetail,
  updateErrorResolved,

  // New split endpoints
  listRequestErrors,
  listUpstreamErrors,
  getRequestErrorDetail,
  getUpstreamErrorDetail,
  updateRequestErrorResolved,
  updateUpstreamErrorResolved,
  listRequestErrorUpstreamErrors,

  listRequestDetails,
  listAlertRules,
  listAlertDeliveries,
  retryAlertDelivery,
  testAlertWebhook,
  createAlertRule,
  updateAlertRule,
  deleteAlertRule,
  listAlertEvents,
  getAlertEvent,
  updateAlertEventStatus,
  createAlertSilence,
  getEmailNotificationConfig,
  updateEmailNotificationConfig,
  getAlertRuntimeSettings,
  updateAlertRuntimeSettings,
  getRuntimeLogConfig,
  updateRuntimeLogConfig,
  resetRuntimeLogConfig,
  getAdvancedSettings,
  updateAdvancedSettings,
  getMetricThresholds,
  updateMetricThresholds,
  listSystemLogs,
  cleanupSystemLogs,
  getSystemLogSinkHealth
}

export default opsAPI


// Independent, opt-in billing-center read APIs. No financial writes are performed
// by any request except append-only manual review attestations.
export type BillingCenterFinding = {
  id: number; settlement_id: number; request_id: string; kind: string
  classification: string; expected_cost: string; actual_cost: string | null
  difference: string | null; first_seen_at: string; last_seen_at: string
  resolved_at: string | null
}
export type BillingCenterDetail = BillingCenterFinding & {
  request_created_at: string | null; api_key_id: number | null; usage_log_id: number | null; user_id: number | null
  account_id: number | null; model: string | null; requested_model: string | null
  upstream_model: string | null; input_tokens: number | null; output_tokens: number | null
  cache_creation_tokens: number | null; cache_read_tokens: number | null
  rate_multiplier: string | null; billing_type: number | null; balance_cost: string | null
  subscription_cost: string | null; account_stats_cost: string | null
  evidence_status: string
}
export type BillingCenterPage<T> = { items: T[]; total: number; page: number; page_size: number }
export type BillingCenterOperation = {
  id: number; intent_id: number; request_id: string; user_id: number; api_key_id: number
  operation: string; state: string; error_code: string; attempts: number
  created_at: string; checked_at: string | null
}
export type BillingCenterSummary = {
  state: 'Available' | 'Unknown'; checked_at: string | null
  amount_mismatches: number | null; missing_usage_logs: number | null
  micro_variances: number; unacknowledged_gaps: number
  manually_confirmed_loss_usd: string; manually_recorded_recovery_usd: string
  manually_unrecovered_loss_usd: string; confirmed_review_count: number
}
export type BillingCenterReview = {
  id: number; finding_id: number; state: string; note: string; evidence_ref: string
  confirmed_loss_usd: string; recovered_usd: string; reviewer_id: number; created_at: string
}
export type BillingReviewPayload = {
  state: string; note: string; evidence_ref: string
  confirmed_loss_usd: string; recovered_usd: string
}
export type BillingCenterCapabilities = { enabled: boolean; reason?: 'migration_pending' | 'monitoring_unavailable' }
export const billingCenterAPI = {
  async capabilities(signal?: AbortSignal): Promise<BillingCenterCapabilities> {
    const { data } = await apiClient.get<BillingCenterCapabilities>('/admin/ops/billing/capabilities', { signal })
    return data
  },
  async summary(signal?: AbortSignal): Promise<BillingCenterSummary> {
    const { data } = await apiClient.get<BillingCenterSummary>('/admin/ops/billing/summary', { signal })
    return data
  },
  async findings(params: { page: number; page_size: number; state: string; kind?: string; request_id?: string }, signal?: AbortSignal): Promise<BillingCenterPage<BillingCenterFinding>> {
    const { data } = await apiClient.get<BillingCenterPage<BillingCenterFinding>>('/admin/ops/billing/findings', { params, signal })
    return data
  },
  async detail(id: number): Promise<BillingCenterDetail> {
    const { data } = await apiClient.get<BillingCenterDetail>(`/admin/ops/billing/findings/${id}`)
    return data
  },
  async operations(params: { page: number; page_size: number; state?: string; request_id?: string }, signal?: AbortSignal): Promise<BillingCenterPage<BillingCenterOperation>> {
    const { data } = await apiClient.get<BillingCenterPage<BillingCenterOperation>>('/admin/ops/billing/operations', { params, signal })
    return data
  },
  async reviews(id: number): Promise<BillingCenterReview[]> {
    const { data } = await apiClient.get<BillingCenterReview[]>(`/admin/ops/billing/findings/${id}/reviews`)
    return data
  },
  async review(id: number, payload: BillingReviewPayload): Promise<void> {
    await apiClient.post(`/admin/ops/billing/findings/${id}/reviews`, payload)
  },
}

export type BillingCenterReviewHistoryItem = BillingCenterReview & { request_id: string; settlement_id: number; source_available: boolean }
export async function listBillingReviewHistory(page: number, pageSize = 20, signal?: AbortSignal): Promise<BillingCenterPage<BillingCenterReviewHistoryItem>> {
  const { data } = await apiClient.get<BillingCenterPage<BillingCenterReviewHistoryItem>>('/admin/ops/billing/reviews', { params: { page, page_size: pageSize }, signal })
  return data
}

export type BillingHealthStatus = OpsBillingReconciliationProgress & {
  state: 'Available' | 'Unknown'
  state_reason?: string
  checked_at: string | null
  window_start: string | null
  window_end: string | null
  scanned: number
  truncated: boolean
  missing_usage_logs: number | null
  amount_mismatches: number | null
  operational_state: 'Available' | 'Unknown'
  operational_state_reason?: string
  operational_checked_at: string | null
  failed_settlements: number | null
  compensation_backlog: number | null
  ledger_mismatches: number | null
  unacknowledged_gap_count: number
}
export type BillingLedgerFinding = {
  account_type: string; account_id: number; field: string
  opening_amount: string; expected_amount: string; actual_amount: string | null
}
export type BillingRecordingGap = {
  instance_id: string; missed_count: number; acknowledged_count: number
  first_missed_at: string; last_missed_at: string
  coverage_unknown?: boolean
}
export const billingHealthAPI = {
  async summary(signal?: AbortSignal): Promise<BillingHealthStatus> {
    const { data } = await apiClient.get<BillingHealthStatus>('/admin/ops/billing/health', { signal })
    return data
  },
  async ledger(page: number, pageSize: number, signal?: AbortSignal): Promise<BillingCenterPage<BillingLedgerFinding>> {
    const { data } = await apiClient.get<BillingCenterPage<BillingLedgerFinding>>('/admin/ops/billing/ledger-findings', {
      params: { page, page_size: pageSize }, signal
    })
    return data
  },
  async gaps(page: number, pageSize: number, signal?: AbortSignal): Promise<BillingCenterPage<BillingRecordingGap>> {
    const { data } = await apiClient.get<BillingCenterPage<BillingRecordingGap>>('/admin/ops/billing/recording-gaps', {
      params: { page, page_size: pageSize }, signal
    })
    return data
  },
}
