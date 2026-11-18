import type { PlazaModel } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'
import { BILLING_MODE_TOKEN } from '@/constants/channel'
import { resolveIntervalPrices } from './pricing'

const PRICE_FIELDS = [
  'input_price', 'output_price', 'cache_write_price',
  'cache_write_1h_price', 'cache_write_12h_price', 'cache_read_price'
] as const
const CACHE_FIELDS = ['cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'cache_read_price'] as const
const EPSILON = 1e-10
// Model plaza marketing only: one platform credit costs ¥1; official USD costs ¥7.
// This constant must not be reused for balances, checkout or billing.
const MARKETING_CNY_PER_OFFICIAL_USD = 7
type TokenPrices = Pick<UserPricingInterval, typeof PRICE_FIELDS[number]>

interface PriceSegment {
  min: number
  max: number
  prices: TokenPrices
}

export interface ModelPlazaDiscount {
  /** Lowest recharge-cost / official-cost ratio among comparable items and contexts. */
  ratio: number
  /** A varying item or tier comparison must say "starting at", not imply a flat discount. */
  isStartingAt: boolean
}

function priceSegments(base: TokenPrices, intervals: UserPricingInterval[], resolvePaid: boolean): PriceSegment[] | null {
  if (intervals.some(iv => iv.max_tokens != null && !Number.isFinite(iv.max_tokens))) return null
  // Match the table's whole-column cache fallback; official input/output tiers never inherit base prices.
  const useBaseCache = !resolvePaid && !intervals.some(iv =>
    CACHE_FIELDS.some(field => iv[field] != null) ||
    iv.cache_write_multiplier != null || iv.cache_read_multiplier != null
  )
  const segments: PriceSegment[] = intervals.length
    ? intervals.map(iv => {
      const prices = resolvePaid ? resolveIntervalPrices(iv, base) : { ...iv }
      if (useBaseCache) {
        for (const field of CACHE_FIELDS) prices[field] = base[field] ?? null
      }
      return { min: iv.min_tokens, max: iv.max_tokens ?? Infinity, prices }
    })
    : [{ min: 0, max: Infinity, prices: base }]

  for (const segment of segments) {
    if (!Number.isFinite(segment.min) || segment.min < 0 || segment.max <= segment.min) return null
    if (PRICE_FIELDS.some(field => {
      const value = segment.prices[field]
      return value != null && (!Number.isFinite(value) || value < 0)
    })) return null
  }

  segments.sort((a, b) => a.min - b.min)
  if (segments.some((segment, i) => i > 0 && segment.min < segments[i - 1].max)) return null
  return segments
}

/**
 * Presentation-only cost comparison using 1:1 platform recharge and USD:CNY 1:7.
 * Table prices, billing multipliers and all payment/accounting behavior stay unchanged.
 * A billing multiplier alone is not an official discount. Match whole-request
 * contexts by intersection, and leave different units or uncertain comparisons unpromoted.
 */
export function getModelPlazaDiscount(model: PlazaModel, rate: number): ModelPlazaDiscount | null {
  const paid = model.pricing
  const official = model.official_pricing
  if (!paid || !official || (paid.billing_mode || BILLING_MODE_TOKEN) !== BILLING_MODE_TOKEN ||
    model.long_context_basis === 'marginal' || !Number.isFinite(rate) || rate < 0) return null

  const paidSegments = priceSegments(paid, paid.intervals ?? [], true)
  const officialSegments = priceSegments(official, official.intervals ?? [], false)
  if (!paidSegments || !officialSegments) return null

  let minRatio = Infinity
  let maxRatio = -Infinity
  for (const local of paidSegments) {
    for (const reference of officialSegments) {
      if (Math.max(local.min, reference.min) >= Math.min(local.max, reference.max)) continue
      for (const field of PRICE_FIELDS) {
        const localPrice = local.prices[field]
        if (localPrice == null) continue
        const paidPrice = localPrice * rate
        if (!Number.isFinite(paidPrice)) return null
        const officialPrice = reference.prices[field]
        if (officialPrice == null || officialPrice === 0) {
          if (paidPrice > 0) return null
          continue
        }
        const ratio = paidPrice / officialPrice / MARKETING_CNY_PER_OFFICIAL_USD
        if (!Number.isFinite(ratio) || ratio > 1 + EPSILON) return null
        minRatio = Math.min(minRatio, ratio)
        maxRatio = Math.max(maxRatio, ratio)
      }
    }
  }

  // Do not round a microscopic saving into an advertised "10折 / 0% off" offer.
  if (!Number.isFinite(minRatio) || Math.ceil(minRatio * 1000 - EPSILON) >= 1000) return null
  return { ratio: minRatio, isStartingAt: maxRatio - minRatio > EPSILON }
}
