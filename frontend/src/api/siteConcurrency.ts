import { apiClient } from './client'

export interface SiteConcurrencyConfig {
  enabled: boolean
  off_peak_min: number
  off_peak_max: number
  peak_min: number
  peak_max: number
  peak_start: string
  peak_end: string
  refresh_interval_seconds: number
}
export interface SiteConcurrencySettings extends SiteConcurrencyConfig { timezone: string }
export interface SiteConcurrencyValue {
  enabled: boolean
  value: number | null
  available: boolean
  updated_at?: string
  refresh_interval_seconds: number
}
export interface SiteConcurrencyPreview {
  base: number
  actual: number | null
  value: number | null
  peak: boolean
  updated_at: string
  timezone: string
  refresh_interval_seconds: number
  available: boolean
}
export interface SiteConcurrencyPreviewInput { config: SiteConcurrencyConfig; previous_base?: number; previous_at?: string }
const path = '/admin/settings/site-concurrency'
export async function getSiteConcurrency(signal?: AbortSignal) {
  return (await apiClient.get<SiteConcurrencyValue>('/site-concurrency', { signal })).data
}
export async function getSiteConcurrencySettings(signal?: AbortSignal) {
  return (await apiClient.get<SiteConcurrencySettings>(path, { signal })).data
}
export async function saveSiteConcurrencySettings(config: SiteConcurrencyConfig, signal?: AbortSignal) {
  return (await apiClient.put<SiteConcurrencySettings>(path, config, { signal })).data
}
export async function previewSiteConcurrency(input: SiteConcurrencyPreviewInput, signal?: AbortSignal) {
  return (await apiClient.post<SiteConcurrencyPreview>(`${path}/preview`, input, { signal })).data
}
