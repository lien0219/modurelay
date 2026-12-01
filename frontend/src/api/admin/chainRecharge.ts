import { apiClient } from '../client'
import type { ChainNetwork, ChainOrderFilters, CryptoRechargeOrder, CryptoRechargeStatus } from '../cryptoRecharge'
import type { PaginatedResponse } from '@/types'

export type ChainProvider = 'coinpayments' | 'okx'
export type ChainAdmission = 'off' | 'pilot' | 'public'

export interface ChainProfileInput {
  provider: ChainProvider
  name: string
  region: string
  client_id: string
  client_secret: string
  passphrase: string
  market_key: string
  addresses: string[]
  networks: ChainNetwork[]
  pilot_user_ids: number[]
  min_cny: string
  max_cny: string
  daily_cny: string
  webhook_origin: string
  base_profile_id?: string
}

export interface ChainProfile {
  id: string
  name: string
  provider: ChainProvider
  region: string
  pilot_user_ids: number[]
  networks?: ChainNetwork[]
  min_cny: string
  max_cny: string
  daily_cny: string
  webhook_url?: string
  checked_at?: string
  healthy: boolean
  created_at: string
}

export interface ChainRechargeState {
  profiles: ChainProfile[]
  mode: ChainAdmission
  active_profile_id?: string
  credentials_ready: boolean
  pending_orders: number
  review_orders: number
  legacy_orders?: number
}

export interface ChainAdminOrder extends CryptoRechargeOrder {
  user_id: number
  user_email?: string
  provider: ChainProvider
  profile_id?: string
  profile_name?: string
  invoice_id?: string
  tx_hash?: string
  received_at?: string
  received_usdt?: string
  net_usdt?: string
  submitted_at?: string
  next_check?: string
  failed_checks: number
  can_reconcile: boolean
  events?: Array<{ actor_id: number; action: string; created_at: string }>
}

export interface ChainTotals {
  orders: number
  received_usdt: string
  merchant_net_usdt: string
  credited_usd: string
}

export interface ChainDashboard {
  period: ChainTotals
  today: ChainTotals
  daily: Array<ChainTotals & { date: string }>
  networks: Array<ChainTotals & { network: ChainNetwork }>
  top_users: Array<ChainTotals & { user_id: number; email?: string }>
}

const path = '/admin/crypto-recharge'
export const chainRechargeAdminAPI = {
  async read(signal?: AbortSignal) {
    return (await apiClient.get<ChainRechargeState>(path, { signal })).data
  },
  async save(input: ChainProfileInput) {
    return (await apiClient.post<ChainProfile>(`${path}/profiles`, input)).data
  },
  async verify(id: string) {
    return (await apiClient.post(`${path}/profiles/${id}/verify`, undefined, { timeout: 22000 })).data
  },
  async adopt(id: string) {
    return (await apiClient.post(`${path}/profiles/${id}/adopt-okx`, undefined, { timeout: 16000 })).data
  },
  async setAdmission(mode: ChainAdmission, id?: string) {
    return (await apiClient.put(`${path}/admission`, { mode, profile_id: id })).data
  },
  async history(filters: ChainOrderFilters & { q?: string; provider?: ChainProvider }, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<ChainAdminOrder>>(`${path}/orders/history`, { params: filters, signal })).data
  },
  async detail(id: string, signal?: AbortSignal) {
    return (await apiClient.get<ChainAdminOrder>(`${path}/orders/${encodeURIComponent(id)}`, { signal })).data
  },
  async scheduleReconcile(id: string) {
    await apiClient.post(`${path}/orders/${encodeURIComponent(id)}/reconcile`)
  },
  async dashboard(days: number, signal?: AbortSignal) {
    return (await apiClient.get<ChainDashboard>(`${path}/dashboard`, { params: { days }, signal })).data
  },
  async orders(filters: { user_id?: string; order_id?: string; status?: CryptoRechargeStatus }) {
    return (await apiClient.get<ChainAdminOrder[]>(`${path}/orders`, { params: filters })).data
  },
}
