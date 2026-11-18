import { apiClient } from '../client'
import type { Activity, ActivityCenterAdminView, ActivityStatus } from '@/types'

export interface ActivityUpdatePayload {
  title?: string
  description?: string
  status?: ActivityStatus
  enabled?: boolean
  sort_order?: number
}

export interface LotteryPrizePayload {
  name: string
  amount: string
  probability_ppm: number
  sort_order: number
}

export interface LotteryConfigPayload {
  currency: 'USD'
  recharge_threshold: string
  draws_per_threshold: number
  max_chances_per_order: number
  per_user_draw_limit: number
  daily_draw_limit: number
  daily_limit_timezone: string
  starts_at: string | null
  ends_at: string | null
  prizes: LotteryPrizePayload[]
}

export interface BenefitConfigPayload {
  currency: 'USD'
  reward_amount: string
  random_min_amount: string
  random_max_amount: string
  total_stock: number
  per_user_limit: number
  starts_at: string | null
  ends_at: string | null
}

export type ActivityRecordKind = 'lottery' | 'benefit'
export type ActivityRechargeSource = 'platform' | 'redeem'
export type ActivityRecordSortKey = 'created_at' | 'reward_amount' | 'balance_before' | 'balance_after' | 'user_total_recharged' | 'current_balance' | 'user_id'

export interface ActivityRecordQuery {
  kind: ActivityRecordKind
  page: number
  page_size: number
  search?: string
  activity_id?: number
  start_time?: string
  end_time?: string
  min_amount?: string
  max_amount?: string
  recharge_source?: '' | ActivityRechargeSource | 'both' | 'none'
  user_status?: '' | 'active' | 'disabled'
  reward_result?: '' | 'won' | 'zero'
  min_total_recharged?: string
  max_total_recharged?: string
  sort_by?: ActivityRecordSortKey
  sort_order?: 'asc' | 'desc'
}

export interface ActivityRechargeEntry {
  id: number
  source: ActivityRechargeSource
  amount: string
  credited_at: string | null
  payment_type: string
  /** Masked merchant order reference; never the redemption code or provider transaction ID. */
  order_no: string
}

export interface ActivityRechargeQuery {
  source: ActivityRechargeSource
  page: number
  page_size: number
}

export interface ActivityRechargesPage {
  items: ActivityRechargeEntry[]
  total: number
  page: number
  page_size: number
}

export interface ActivityAdminRecord {
  id: number
  kind: ActivityRecordKind
  activity_id: number
  activity_slug: string
  activity_title: string
  config_version: number
  user_id: number
  user_email: string
  user_name: string
  user_status: string
  reward_amount: string
  balance_before: string | null
  balance_after: string | null
  created_at: string
  request_id: string
  prize_name?: string
  claim_day?: string | null
  current_balance: string
  user_total_recharged: string
  platform_recharge_count: number
  platform_recharge_amount: string
  redeem_recharge_count: number
  redeem_recharge_amount: string
  platform_recharge_preview: ActivityRechargeEntry[]
  redeem_recharge_preview: ActivityRechargeEntry[]
  lottery_granted_draws: number
  lottery_used_draws: number
  lottery_available_draws: number
  lottery_reward_total: string
  benefit_claim_count: number
  benefit_reward_total: string
  benefit_claim_days: number
}

export interface ActivityRecordsPage {
  items: ActivityAdminRecord[]
  total: number
  page: number
  page_size: number
}

export async function listRecords(params: ActivityRecordQuery): Promise<ActivityRecordsPage> {
  const { data } = await apiClient.get<ActivityRecordsPage>('/admin/activities/records', { params })
  return data
}

export async function getRecord(kind: ActivityRecordKind, id: number): Promise<ActivityAdminRecord> {
  const { data } = await apiClient.get<ActivityAdminRecord>(`/admin/activities/records/${kind}/${id}`)
  return data
}

export async function getRecordRecharges(kind: ActivityRecordKind, id: number, params: ActivityRechargeQuery): Promise<ActivityRechargesPage> {
  const { data } = await apiClient.get<ActivityRechargesPage>(`/admin/activities/records/${kind}/${id}/recharges`, { params })
  return data
}

export async function getActivityCenter(): Promise<ActivityCenterAdminView> {
  const { data } = await apiClient.get<ActivityCenterAdminView>('/admin/activities')
  return data
}

export async function updateCenterSettings(enabled: boolean): Promise<ActivityCenterAdminView> {
  const { data } = await apiClient.put<ActivityCenterAdminView>('/admin/activities/settings', { enabled })
  return data
}

export async function updateActivity(slug: string, payload: ActivityUpdatePayload): Promise<Activity> {
  const { data } = await apiClient.patch<Activity>(`/admin/activities/${encodeURIComponent(slug)}`, payload)
  return data
}

export async function publishLotteryConfig(slug: string, payload: LotteryConfigPayload): Promise<Activity> {
  const { data } = await apiClient.post<Activity>(`/admin/activities/${encodeURIComponent(slug)}/lottery-config`, payload)
  return data
}

export async function publishBenefitConfig(slug: string, payload: BenefitConfigPayload): Promise<Activity> {
  const { data } = await apiClient.post<Activity>(`/admin/activities/${encodeURIComponent(slug)}/benefit-config`, payload)
  return data
}

export default { getActivityCenter, updateCenterSettings, updateActivity, publishLotteryConfig, publishBenefitConfig, listRecords, getRecord, getRecordRecharges }
