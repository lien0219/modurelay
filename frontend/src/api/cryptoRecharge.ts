import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'

export type ChainNetwork = 'trc20' | 'erc20' | 'bep20' | 'polygon' | 'arbitrum' | 'solana'
export type CryptoRechargeProvider = 'okx' | 'coinpayments'
export type CryptoRechargeStatus = 'preparing' | 'pending' | 'confirming' | 'completed' | 'expired' | 'needs_review'

export interface CryptoRechargeAvailability {
  networks?: ChainNetwork[]
  provider?: CryptoRechargeProvider
  accepting_orders: boolean
  reason?: string
  rate?: string
  source: string
  rate_updated_at?: string
  rate_valid_until?: string
  minimum_usdt?: string
}

export interface CryptoRechargeAmounts {
  network?: ChainNetwork
  amount_cny: string
  payable_cny: string
  credit: string
  pay_usdt: string
  rate: string
  rate_updated_at: string
}

export interface CryptoRechargeQuote extends CryptoRechargeAmounts {
  provider?: CryptoRechargeProvider
  estimated?: boolean
  id: string
  source: string
  valid_until: string
}

export interface CryptoRechargeOrder extends CryptoRechargeAmounts {
  provider?: CryptoRechargeProvider
  id: string
  address: string
  status: CryptoRechargeStatus
  review_reason?: string
  created_at: string
  expires_at: string
  completed_at?: string
}

export interface ChainOrderFilters {
  page: number
  page_size: number
  status?: CryptoRechargeStatus
  network?: ChainNetwork
}

const path = '/crypto-recharge'

export const cryptoRechargeAPI = {
  async availability(signal?: AbortSignal) {
    return (await apiClient.get<CryptoRechargeAvailability>(`${path}/availability`, { signal })).data
  },
  async quote(amount: string, signal?: AbortSignal, network: ChainNetwork = 'trc20') {
    return (await apiClient.get<CryptoRechargeQuote>(`${path}/quote`, { signal, params: { amount_cny: amount, network } })).data
  },
  async orders(signal?: AbortSignal) {
    return (await apiClient.get<CryptoRechargeOrder[]>(`${path}/orders`, { signal })).data
  },
  async history(params: ChainOrderFilters, signal?: AbortSignal) {
    return (await apiClient.get<PaginatedResponse<CryptoRechargeOrder>>(`${path}/orders/history`, { params, signal })).data
  },
  async checkoutOrders(orderID: string | null, signal?: AbortSignal) {
    return (await apiClient.get<CryptoRechargeOrder[]>(`${path}/orders/active`, { signal, params: { order_id: orderID || undefined } })).data
  },
  async getOrder(id: string, signal?: AbortSignal) {
    return (await apiClient.get<CryptoRechargeOrder>(`${path}/orders/${encodeURIComponent(id)}`, { signal })).data
  },
  async createOrder(amount: string, quoteID: string, requestID: string, signal?: AbortSignal, network: ChainNetwork = 'trc20') {
    return (await apiClient.post<CryptoRechargeOrder>(`${path}/orders`, {
      amount_cny: amount,
      quote_id: quoteID,
      request_id: requestID,
      network,
    }, { signal })).data
  },
}
