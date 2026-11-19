import type { ModelPlazaResponse } from '@/api/modelPlaza'
import { BILLING_MODE_TOKEN } from '@/constants/channel'

export interface HomePriceQuote {
  id: string
  modelName: string
  groupName: string
  baseInputPerMillion: number
  baseOutputPerMillion: number
  rate: number
}

function isNonnegativeFinite(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
}

/** Actual published IDs only; routing-qualified supplier model names stay intact. */
export function getHomeModelNames(catalog: ModelPlazaResponse | null): string[] {
  return [...new Set((catalog?.groups ?? []).flatMap(group =>
    group.models.map(model => model.name).filter(name => typeof name === 'string' && name.trim())
  ))]
}

/**
 * Flat, standard-time platform-unit quotes suitable for a small workload estimate.
 * This does not interpret a group multiplier as an official USD discount or reuse
 * the model plaza's separate, presentation-only recharge/FX marketing calculation.
 */
export function getHomePriceQuotes(catalog: ModelPlazaResponse | null): HomePriceQuote[] {
  const quotes: HomePriceQuote[] = []
  const seen = new Set<string>()
  for (const group of catalog?.groups ?? []) {
    if (group.subscription_type !== 'standard' || group.is_exclusive ||
      group.user_whitelist_allowed === false || group.peak_rate_enabled) continue
    const rate = group.user_rate_multiplier ?? group.rate_multiplier
    if (!isNonnegativeFinite(rate)) continue

    for (const model of group.models) {
      const pricing = model.pricing
      if (!pricing || pricing.billing_mode !== BILLING_MODE_TOKEN || !model.name.trim() ||
        pricing.intervals?.length || model.long_context_basis === 'marginal' || model.time_pricing ||
        Object.keys(pricing.reasoning_effort_multipliers ?? {}).length) continue
      if (!isNonnegativeFinite(pricing.input_price) || !isNonnegativeFinite(pricing.output_price)) continue

      const input = pricing.input_price * 1_000_000
      const output = pricing.output_price * 1_000_000
      if (!Number.isFinite(input) || !Number.isFinite(output) || input + output <= 0) continue
      const id = group.id + ':' + model.platform + ':' + model.name
      if (seen.has(id)) continue
      seen.add(id)
      quotes.push({
        id, modelName: model.name, groupName: group.name,
        baseInputPerMillion: input, baseOutputPerMillion: output, rate
      })
    }
  }
  return quotes
}

/** Both series use the same platform units and an explicitly hypothetical workload. */
export function estimateHomeCost(quote: HomePriceQuote, inputMillions: number, outputMillions: number) {
  const empty = { base: 0, payable: 0, savingPercent: null }
  if (![inputMillions, outputMillions, quote.baseInputPerMillion, quote.baseOutputPerMillion, quote.rate]
    .every(isNonnegativeFinite)) return empty

  const base = inputMillions * quote.baseInputPerMillion + outputMillions * quote.baseOutputPerMillion
  const payable = base * quote.rate
  if (!Number.isFinite(base) || !Number.isFinite(payable)) return empty
  return {
    base,
    payable,
    savingPercent: base > 0 && quote.rate < 1 ? (1 - quote.rate) * 100 : null
  }
}
