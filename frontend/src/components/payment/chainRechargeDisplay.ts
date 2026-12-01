import type { ChainNetwork, CryptoRechargeOrder, CryptoRechargeStatus } from '@/api/cryptoRecharge'

export const chainNetworkLabels: Record<ChainNetwork, string> = {
  trc20: 'Tron (TRC20)',
  erc20: 'Ethereum (ERC20)',
  bep20: 'BNB Smart Chain (BEP20)',
  polygon: 'Polygon PoS',
  arbitrum: 'Arbitrum One',
  solana: 'Solana (SPL)',
}
export const chainNetworkOptions = (Object.keys(chainNetworkLabels) as ChainNetwork[]).map(value => ({ value, label: chainNetworkLabels[value] }))

export function chainNetworkLabel(network?: ChainNetwork) {
  return chainNetworkLabels[network ?? 'trc20'] ?? '—'
}

export const chainOrderStatuses = [
  'preparing', 'pending', 'confirming', 'completed', 'expired', 'needs_review',
] as const satisfies readonly CryptoRechargeStatus[]

export const chainStatusBadge: Record<CryptoRechargeStatus, string> = {
  preparing: 'badge-gray',
  pending: 'badge-warning',
  confirming: 'bg-[var(--color-info-soft)] text-[var(--color-info)]',
  completed: 'badge-success',
  expired: 'badge-gray',
  needs_review: 'badge-warning',
}

export function chainOrderStatus(order: CryptoRechargeOrder, now: number): CryptoRechargeStatus {
  // A stale pending response must never keep payment instructions visible.
  return order.status === 'pending' && !(Date.parse(order.expires_at) > now) ? 'expired' : order.status
}

export function canShowChainTransfer(order: CryptoRechargeOrder, now: number): boolean {
  return chainNetworkLabel(order.network) !== '—' && chainOrderStatus(order, now) === 'pending' && !order.review_reason && !!order.address && !!order.pay_usdt
}

export function formatChainMoney(value: number | string, locale: string, currency: 'CNY' | 'USD', digits = 2, maxDigits = digits): string {
  return new Intl.NumberFormat(locale, {
    style: 'currency', currency, currencyDisplay: 'narrowSymbol', minimumFractionDigits: digits, maximumFractionDigits: maxDigits,
  }).format(Number(value))
}
