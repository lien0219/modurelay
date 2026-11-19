import { describe, expect, it } from 'vitest'
import type { ModelPlazaGroup, ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'
import { estimateHomeCost, getHomeModelNames, getHomePriceQuotes, type HomePriceQuote } from '../homeBusinessCatalog'

function model(overrides: Partial<PlazaModel> = {}): PlazaModel {
  return {
    name: 'deepseek-chat', platform: 'deepseek',
    pricing: {
      billing_mode: 'token', input_price: 0.000002, output_price: 0.000008,
      cache_write_price: null, cache_read_price: null, image_input_price: null,
      image_output_price: null, per_request_price: null, intervals: []
    },
    official_pricing: null, ...overrides
  }
}

function group(overrides: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id: 3, name: 'Standard', description: '', platform: 'deepseek',
    subscription_type: 'standard', rate_multiplier: 0.75,
    peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1,
    is_exclusive: false, image_rate_independent: false, image_rate_multiplier: 1,
    video_rate_independent: false, video_rate_multiplier: 1,
    long_context_pricing_enabled: false, models: [model()], ...overrides
  }
}

function catalog(groups = [group()]): ModelPlazaResponse {
  return { description: '', groups }
}

const quote: HomePriceQuote = {
  id: '3:deepseek:deepseek-chat', modelName: 'deepseek-chat', groupName: 'Standard',
  baseInputPerMillion: 2, baseOutputPerMillion: 8, rate: 0.75
}

describe('homepage business catalog', () => {
  it('uses only real model names, keeping supplier-qualified IDs intact and deduplicated', () => {
    expect(getHomeModelNames(catalog([group({ models: [
      model(), model(), model({ name: '48:seedance-2.0', platform: 'openai' }), model({ name: '' })
    ] })]))).toEqual(['deepseek-chat', '48:seedance-2.0'])
    expect(getHomeModelNames(null)).toEqual([])
  })

  it('converts actual token prices into per-million platform units without an FX conversion', () => {
    expect(getHomePriceQuotes(catalog())).toEqual([quote])
    expect(getHomePriceQuotes(null)).toEqual([])
  })

  it('uses the personal rate when present and preserves a real free rate', () => {
    expect(getHomePriceQuotes(catalog([group({ user_rate_multiplier: 0 })]))[0]?.rate).toBe(0)
    expect(getHomePriceQuotes(catalog([group({ user_rate_multiplier: 0.5 })]))[0]?.rate).toBe(0.5)
  })

  it.each<Partial<ModelPlazaGroup>>([
    { subscription_type: 'subscription' }, { is_exclusive: true },
    { user_whitelist_allowed: false }, { peak_rate_enabled: true },
    { rate_multiplier: -1 }, { rate_multiplier: Infinity },
    { user_rate_multiplier: NaN }
  ])('does not promote ineligible or variable group quotes: %j', overrides => {
    expect(getHomePriceQuotes(catalog([group(overrides)]))).toEqual([])
  })

  it.each(['video', 'image', 'per_request'] as const)('excludes %s unit pricing from token comparisons', billingMode => {
    const entry = model()
    entry.pricing!.billing_mode = billingMode
    expect(getHomePriceQuotes(catalog([group({ models: [entry] })]))).toEqual([])
  })

  it.each([null, NaN, Infinity, -0.01])('rejects missing or unsafe token prices: %s', price => {
    const entry = model()
    entry.pricing!.input_price = price
    expect(getHomePriceQuotes(catalog([group({ models: [entry] })]))).toEqual([])
  })

  it('does not invent a price when the actual model has no pricing', () => {
    expect(getHomePriceQuotes(catalog([group({ models: [model({ pricing: null })] })]))).toEqual([])
    const free = model()
    free.pricing!.input_price = 0
    free.pricing!.output_price = 0
    expect(getHomePriceQuotes(catalog([group({ models: [free] })]))).toEqual([])
  })

  it('excludes stepped, marginal, scheduled and reasoning-dependent prices', () => {
    const stepped = model()
    stepped.pricing!.intervals = [{
      min_tokens: 0, max_tokens: 128000, input_price: 0.000002, output_price: 0.000008,
      cache_write_price: null, cache_read_price: null, per_request_price: null
    }]
    const reasoning = model()
    reasoning.pricing!.reasoning_effort_multipliers = { high: 2 }
    expect(getHomePriceQuotes(catalog([group({ models: [
      stepped, reasoning, model({ long_context_basis: 'marginal' }),
      model({ time_pricing: { timezone: 'UTC', periods: [{ start_time: '09:00', end_time: '18:00', multiplier: 2 }] } })
    ] })]))).toEqual([])
  })

  it('keeps unique quotes for distinct groups without duplicating repeated model rows', () => {
    const quotes = getHomePriceQuotes(catalog([group({ models: [model(), model()] }), group({ id: 4, name: 'Team' })]))
    expect(quotes).toHaveLength(2)
    expect(new Set(quotes.map(item => item.id)).size).toBe(2)
  })

  it('estimates a hypothetical workload in the same platform units as its base pricing', () => {
    expect(estimateHomeCost(quote, 5, 1)).toEqual({ base: 18, payable: 13.5, savingPercent: 25 })
    expect(estimateHomeCost({ ...quote, rate: 0 }, 1, 0)).toEqual({ base: 2, payable: 0, savingPercent: 100 })
    expect(estimateHomeCost(quote, 0, 0)).toEqual({ base: 0, payable: 0, savingPercent: null })
  })

  it('never describes a multiplier of one or more as a discount', () => {
    expect(estimateHomeCost({ ...quote, rate: 1 }, 1, 1)).toEqual({ base: 10, payable: 10, savingPercent: null })
    expect(estimateHomeCost({ ...quote, rate: 2 }, 1, 1)).toEqual({ base: 10, payable: 20, savingPercent: null })
  })

  it.each([-1, NaN, Infinity])('returns a finite empty estimate for unsafe workload input: %s', amount => {
    expect(estimateHomeCost(quote, amount, 1)).toEqual({ base: 0, payable: 0, savingPercent: null })
    expect(estimateHomeCost(quote, 1, amount)).toEqual({ base: 0, payable: 0, savingPercent: null })
  })

  it('guards overflow and malformed direct quote inputs', () => {
    expect(estimateHomeCost(quote, Number.MAX_VALUE, 1)).toEqual({ base: 0, payable: 0, savingPercent: null })
    expect(estimateHomeCost({ ...quote, rate: -1 }, 1, 1)).toEqual({ base: 0, payable: 0, savingPercent: null })
    const huge = model()
    huge.pricing!.input_price = Number.MAX_VALUE
    expect(getHomePriceQuotes(catalog([group({ models: [huge] })]))).toEqual([])
  })
})
