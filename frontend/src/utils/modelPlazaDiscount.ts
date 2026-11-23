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

export type ModelPlazaPriceField = typeof PRICE_FIELDS[number]
export type ModelPlazaComparisonField = ModelPlazaPriceField | 'context'

export interface ModelPlazaDiscount {
  status: 'discount'
  /** Lowest recharge-cost / official-cost ratio among comparable items and contexts. */
  ratio: number
  /** A varying item, tier, or partial comparison must say "starting at". */
  isStartingAt: boolean
  isPartial: boolean
  excludedFields: ModelPlazaComparisonField[]
}

export type ModelPlazaComparison =
  | ModelPlazaDiscount
  | {
    status: 'above_official'
    aboveFields: ModelPlazaPriceField[]
    excludedFields: ModelPlazaComparisonField[]
  }
  | {
    status: 'insufficient'
    excludedFields: ModelPlazaComparisonField[]
  }
  | {
    status: 'no_discount'
    excludedFields: ModelPlazaComparisonField[]
  }

export interface ModelPlazaDiscountValues {
  ratio: number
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

function coversSegment(segment: PriceSegment, references: PriceSegment[]): boolean {
  let coveredThrough = segment.min
  for (const reference of references) {
    if (reference.max <= coveredThrough) continue
    if (reference.min > coveredThrough) return false
    coveredThrough = Math.max(coveredThrough, reference.max)
    if (coveredThrough >= segment.max) return true
  }
  return coveredThrough >= segment.max
}

/**
 * Presentation-only cost comparison using 1:1 platform recharge and USD:CNY 1:7.
 * Table prices, billing multipliers and all payment/accounting behavior stay unchanged.
 * A billing multiplier alone is not an official discount. Match whole-request
 * contexts by intersection, and leave different units or uncertain comparisons unpromoted.
 */
export function getModelPlazaComparison(model: PlazaModel, rate: number): ModelPlazaComparison | null {
  const paid = model.pricing
  const official = model.official_pricing
  if (!paid || (paid.billing_mode || BILLING_MODE_TOKEN) !== BILLING_MODE_TOKEN ||
    model.long_context_basis === 'marginal' || !Number.isFinite(rate) || rate < 0) return null

  const paidSegments = priceSegments(paid, paid.intervals ?? [], true)
  if (!paidSegments) return null
  if (!official) {
    const excludedFields = new Set<ModelPlazaComparisonField>()
    for (const segment of paidSegments) {
      for (const field of PRICE_FIELDS) {
        if (segment.prices[field] != null) excludedFields.add(field)
      }
    }
    return { status: 'insufficient', excludedFields: [...excludedFields] }
  }

  const officialSegments = priceSegments(official, official.intervals ?? [], false)
  if (!officialSegments) return null

  let minRatio = Infinity
  let maxRatio = -Infinity
  const excludedFields = new Set<ModelPlazaComparisonField>()
  const aboveFields = new Set<ModelPlazaPriceField>()
  for (const local of paidSegments) {
    const references = officialSegments.filter(reference =>
      Math.max(local.min, reference.min) < Math.min(local.max, reference.max)
    )
    const hasLocalPrice = PRICE_FIELDS.some(field => local.prices[field] != null)
    if (hasLocalPrice && !coversSegment(local, officialSegments)) excludedFields.add('context')
    if (!references.length && hasLocalPrice) {
      for (const field of PRICE_FIELDS) {
        if (local.prices[field] != null) excludedFields.add(field)
      }
      continue
    }

    for (const reference of references) {
      for (const field of PRICE_FIELDS) {
        const localPrice = local.prices[field]
        const officialPrice = reference.prices[field]
        if (localPrice == null) {
          if (officialPrice != null) excludedFields.add(field)
          continue
        }
        // An uncovered pricing tier can fall back to zero; it is not discount evidence.
        if (localPrice === 0) {
          excludedFields.add(field)
          continue
        }
        const paidPrice = localPrice * rate
        if (!Number.isFinite(paidPrice)) return null
        if (officialPrice == null) {
          excludedFields.add(field)
          continue
        }
        if (officialPrice === 0) {
          if (paidPrice > 0) aboveFields.add(field)
          else excludedFields.add(field)
          continue
        }
        const ratio = paidPrice / officialPrice / MARKETING_CNY_PER_OFFICIAL_USD
        if (!Number.isFinite(ratio)) return null
        if (ratio > 1 + EPSILON) {
          aboveFields.add(field)
          continue
        }
        minRatio = Math.min(minRatio, ratio)
        maxRatio = Math.max(maxRatio, ratio)
      }
    }
  }

  const excluded = [...excludedFields]
  if (aboveFields.size) {
    return { status: 'above_official', aboveFields: [...aboveFields], excludedFields: excluded }
  }
  if (!Number.isFinite(minRatio)) return { status: 'insufficient', excludedFields: excluded }

  // Do not round a microscopic saving into an advertised "10折 / 0% off" offer.
  if (Math.ceil(minRatio * 1000 - EPSILON) >= 1000) {
    return { status: 'no_discount', excludedFields: excluded }
  }
  const isPartial = excluded.length > 0
  return {
    status: 'discount',
    ratio: minRatio,
    isStartingAt: isPartial || maxRatio - minRatio > EPSILON,
    isPartial,
    excludedFields: excluded
  }
}

/** Compatibility helper for callers that only need the numeric offer. */
export function getModelPlazaDiscount(model: PlazaModel, rate: number): ModelPlazaDiscountValues | null {
  const comparison = getModelPlazaComparison(model, rate)
  return comparison?.status === 'discount'
    ? { ratio: comparison.ratio, isStartingAt: comparison.isStartingAt }
    : null
}
