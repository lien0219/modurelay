import { apiClient } from '../client'

export type DetectionProtocol = 'auto' | 'openai' | 'anthropic' | 'gemini' | 'azure_openai' | 'bedrock_runtime' | 'bedrock_mantle' | 'anthropic_compatible' | 'openai_compatible'
export type DetectionMode = 'standard' | 'deep' | 'source'
export type DetectionAuthType = 'api_key' | 'bearer' | 'azure_api_key' | 'azure_bearer' | 'aws_sigv4' | 'bedrock_api_key'
export type DetectionStatus = 'success' | 'failed' | 'partial' | 'inconclusive' | 'not_applicable' | 'unavailable'

export interface DetectionAttempt {
  protocol: string
  status: DetectionStatus | string
  http_status?: number
  latency_ms?: number
  message: string
}

export interface DetectedModel {
  id: string
  name: string
  provider?: string
  protocols: string[]
  capabilities?: Record<string, unknown>
}

export interface DetectionDiscoveryResponse {
  suggested_protocol: DetectionProtocol
  protocols: string[]
  models: DetectedModel[]
  attempts: DetectionAttempt[]
}

export interface DetectionEvidence {
  kind: string
  label: string
  expected?: string
  actual?: string
  http_status?: number
  duration_ms?: number
  response_excerpt?: string
  request_id?: string
  returned_model?: string
  usage?: Record<string, number>
  rate_limits?: Record<string, string>
  counter_evidence?: boolean
  redacted?: boolean
}

export interface DetectionProbeResult {
  id: string
  name: string
  category: string
  status: DetectionStatus
  confidence: number
  summary: string
  failure_reason?: string
  reason_code?: string
  possible_causes?: string[]
  recommendations?: string[]
  evidence?: DetectionEvidence[]
}

export interface DetectionSummary {
  total: number
  success: number
  failed: number
  partial: number
  inconclusive: number
  not_applicable: number
  unavailable: number
}

export interface DetectionReport {
  report_id: string
  started_at: string
  completed_at: string
  base_url: string
  protocol: string
  model: string
  mode: DetectionMode
  summary: DetectionSummary
  probes: DetectionProbeResult[]
  notes?: string[]
  source?: DetectionSourceConclusion
  rule_version?: string
  estimated_cost_usd?: number
  actual_cost_usd?: number
  integrity_sha256?: string
}

export type DetectionSourceLevel = 'verified_official' | 'endpoint_verified' | 'compatible_unverified' | 'unable_to_confirm'

export interface DetectionSourceConclusion {
  level: DetectionSourceLevel
  summary: string
  reasons?: string[]
  counter_evidence?: string[]
}

export interface DetectionHistoryItem extends Omit<DetectionReport, 'probes' | 'notes'> {
  created_at: string
}

export interface DetectionHistoryPage {
  items: DetectionHistoryItem[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface DetectionComparison {
  reports: DetectionReport[]
  probe_changes: Array<{
    id: string
    statuses: Record<string, DetectionStatus>
    confidence?: Record<string, number>
  }>
}

export interface DetectionConnectionPayload {
  base_url: string
  api_key: string
  protocol: DetectionProtocol
  auth_type?: DetectionAuthType
  azure_api_version?: string
  azure_deployment?: string
  aws_region?: string
  aws_access_key_id?: string
  aws_secret_access_key?: string
  aws_session_token?: string
  bedrock_model_id?: string
}

export interface DetectionRunPayload extends DetectionConnectionPayload {
  model: string
  mode: DetectionMode
  source_authorization?: boolean
  budget_usd?: number
}

export async function discover(payload: DetectionConnectionPayload): Promise<DetectionDiscoveryResponse> {
  const { data } = await apiClient.post<DetectionDiscoveryResponse>('/admin/detection-center/discover', payload, { timeout: 60000 })
  return data
}

export async function run(payload: DetectionRunPayload, signal?: AbortSignal): Promise<DetectionReport> {
  const { data } = await apiClient.post<DetectionReport>('/admin/detection-center/run', payload, { timeout: 600000, signal })
  return data
}

export async function history(params: { page?: number; page_size?: number; protocol?: string; model?: string; source_level?: string } = {}): Promise<DetectionHistoryPage> {
  const { data } = await apiClient.get<DetectionHistoryPage>('/admin/detection-center/history', { params })
  return data
}

export async function getHistory(reportId: string): Promise<DetectionReport> {
  const { data } = await apiClient.get<DetectionReport>('/admin/detection-center/history/' + encodeURIComponent(reportId))
  return data
}

export async function compare(reportIds: string[]): Promise<DetectionComparison> {
  const { data } = await apiClient.post<DetectionComparison>('/admin/detection-center/compare', { report_ids: reportIds })
  return data
}

export async function exportReport(reportId: string, format: 'json' | 'csv' | 'md' | 'pdf' = 'json'): Promise<Blob> {
  const { data } = await apiClient.get<Blob>('/admin/detection-center/history/' + encodeURIComponent(reportId) + '/export', {
    params: { format },
    responseType: 'blob'
  })
  return data
}

export function exportHistoryURL(reportId: string, format: 'json' | 'csv' | 'md' | 'pdf' = 'json'): string {
  return '/api/v1/admin/detection-center/history/' + encodeURIComponent(reportId) + '/export?format=' + encodeURIComponent(format)
}

export default { discover, run, history, getHistory, compare, exportReport, exportHistoryURL }
