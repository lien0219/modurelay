import { describe, expect, it } from 'vitest'
import type { PlazaModel } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'
import { getModelPlazaComparison, getModelPlazaDiscount } from '../modelPlazaDiscount'

function model(): PlazaModel {
  return {
    name: 'comparison-test',
    platform: 'openai',
    pricing: {
      billing_mode: 'token', input_price: 2e-6, output_price: 10e-6,
      cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null,
      per_request_price: null, intervals: []
    },
    official_pricing: {
      input_price: 2e-6, output_price: 10e-6,
      cache_write_price: null, cache_read_price: null
    }
  }
}

function interval(min: number, max: number | null, input = 2e-6, output = 10e-6): UserPricingInterval {
  return {
    min_tokens: min, max_tokens: max, input_price: input, output_price: output,
    cache_write_price: null, cache_read_price: null, per_request_price: null
  }
}

describe('getModelPlazaDiscount', () => {
  it.each([0.1, 0.4, 0.9, 1, 4])('compares 1:1 recharge cost with the official 1:7 cost at effective rate %s', (rate) => {
    const result = getModelPlazaDiscount(model(), rate)
    expect(result?.ratio).toBeCloseTo(rate / 7)
    expect(result?.isStartingAt).toBe(false)
  })

  it('uses the actual official baseline rather than treating the multiplier as a discount', () => {
    const m = model()
    m.pricing!.input_price = 1e-6
    m.pricing!.output_price = 5e-6
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.25 / 7, isStartingAt: false })
  })

  it('uses the caller supplied effective custom or time-period rate without multiplying twice', () => {
    const m = model()
    m.time_pricing = { timezone: 'UTC', periods: [{ start_time: '00:00', end_time: '08:00', multiplier: 0.5 }] }
    expect(getModelPlazaDiscount(m, 0.8 * 0.5)?.ratio).toBeCloseTo(0.4 / 7)
  })

  it.each([
    { rate: 0.1, ratio: 0.1 / 7, discount: 0.15, savings: 98.57 },
    { rate: 0.4, ratio: 0.4 / 7, discount: 0.58, savings: 94.28 }
  ])('produces the conservative marketing figures for the screenshot rate $rate', ({ rate, ratio, discount, savings }) => {
    const offer = getModelPlazaDiscount(model(), rate)!
    expect(offer.ratio).toBeCloseTo(ratio)
    expect(Math.ceil((offer.ratio * 10 - 1e-9) * 100) / 100).toBe(discount)
    expect(Math.floor(((1 - offer.ratio) * 100 + 1e-9) * 100) / 100).toBe(savings)
  })

  it('compares a flat paid price against each official context tier before applying the currency conversion', () => {
    const m = model()
    m.official_pricing!.intervals = [interval(0, 272000), interval(272000, null, 4e-6, 20e-6)]
    expect(getModelPlazaDiscount(m, 0.1)).toEqual({ ratio: 0.05 / 7, isStartingAt: true })
  })

  it('applies the marketing exchange rate once even when the numeric channel price exceeds official USD pricing', () => {
    const m = model()
    m.pricing!.input_price = 12e-6
    m.pricing!.output_price = 60e-6
    expect(getModelPlazaDiscount(m, 1)?.ratio).toBeCloseTo(6 / 7)
    expect(getModelPlazaDiscount(m, 7)).toBeNull()
  })

  it.each([7, 28, -0.1, NaN, Infinity, -Infinity])('does not advertise a discount for rate %s', (rate) => {
    expect(getModelPlazaDiscount(model(), rate)).toBeNull()
  })

  it('supports an explicit zero rate against positive official prices', () => {
    expect(getModelPlazaDiscount(model(), 0)).toEqual({ ratio: 0, isStartingAt: false })
  })

  it('does not promote a sub-cent rounding difference as a visible discount', () => {
    expect(getModelPlazaDiscount(model(), 6.99993)).toBeNull()
  })

  it.each(['image', 'video', 'per_request'] as const)('does not compare %s prices with official token prices', (mode) => {
    const m = model()
    m.pricing!.billing_mode = mode
    expect(getModelPlazaDiscount(m, 0.1)).toBeNull()
  })

  it('treats a missing legacy billing mode as token pricing', () => {
    const m = model()
    Reflect.deleteProperty(m.pricing!, 'billing_mode')
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: false })
  })

  it('does not compare marginal billed tiers with whole-request reference prices', () => {
    const m = model()
    m.long_context_basis = 'marginal'
    expect(getModelPlazaDiscount(m, 0.1)).toBeNull()
  })

  it.each(['pricing', 'official_pricing'] as const)('requires %s', (field) => {
    const m = model()
    m[field] = null
    expect(getModelPlazaDiscount(m, 0.1)).toBeNull()
  })

  it.each([NaN, Infinity, -1])('rejects invalid channel prices (%s)', (price) => {
    const m = model()
    m.pricing!.input_price = price
    expect(getModelPlazaDiscount(m, 0.1)).toBeNull()
  })

  it.each([NaN, Infinity, -1])('rejects invalid official prices (%s)', (price) => {
    const m = model()
    m.official_pricing!.input_price = price
    expect(getModelPlazaDiscount(m, 0.1)).toBeNull()
  })

  it('marks missing official fields as a partial comparison and uses the remaining references', () => {
    const m = model()
    m.pricing!.cache_write_1h_price = 8e-6
    m.official_pricing!.cache_write_1h_price = null
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'discount',
      ratio: 0.5 / 7,
      isStartingAt: true,
      isPartial: true,
      excludedFields: ['cache_write_1h_price']
    })
  })

  it('reports insufficient references when the official pricing object is missing', () => {
    const m = model()
    m.official_pricing = null
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'insufficient',
      excludedFields: ['input_price', 'output_price']
    })
  })

  it('marks locally missing price fields as excluded when official references exist', () => {
    const m = model()
    m.pricing!.cache_write_12h_price = null
    m.official_pricing!.cache_write_12h_price = 2e-6
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'discount',
      ratio: 0.5 / 7,
      isStartingAt: true,
      isPartial: true,
      excludedFields: ['cache_write_12h_price']
    })
  })

  it('reports supported prices above the official baseline without advertising a discount', () => {
    const m = model()
    m.pricing!.input_price = 3e-6
    expect(getModelPlazaComparison(m, 5)).toEqual({
      status: 'above_official',
      aboveFields: ['input_price'],
      excludedFields: []
    })
  })

  it('reports insufficient references when no paid fields can be compared', () => {
    const m = model()
    m.official_pricing!.input_price = null
    m.official_pricing!.output_price = null
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'insufficient',
      excludedFields: ['input_price', 'output_price']
    })
  })

  it('marks uncovered context intervals as partial instead of implying full coverage', () => {
    const m = model()
    m.pricing!.intervals = [interval(0, 100), interval(200, null)]
    m.official_pricing!.intervals = [interval(0, 100)]
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'discount',
      ratio: 0.5 / 7,
      isStartingAt: true,
      isPartial: true,
      excludedFields: ['context', 'input_price', 'output_price']
    })
  })

  it('marks zero-priced uncovered intervals as excluded from an otherwise valid comparison', () => {
    const m = model()
    m.pricing!.intervals = [interval(0, 100), interval(200, null, 0, 0)]
    m.official_pricing!.intervals = [interval(0, 100)]
    expect(getModelPlazaComparison(m, 0.5)).toEqual({
      status: 'discount',
      ratio: 0.5 / 7,
      isStartingAt: true,
      isPartial: true,
      excludedFields: ['context', 'input_price', 'output_price']
    })
  })

  it('ignores zero against zero and compares the remaining meaningful prices', () => {
    const m = model()
    m.pricing!.input_price = 0
    m.official_pricing!.input_price = 0
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: true })
  })

  it('ignores zero-priced paid fields when other price comparisons are valid', () => {
    const m = model()
    m.pricing!.cache_write_12h_price = 0
    m.official_pricing!.cache_write_12h_price = 2e-6
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: true })
  })

  it('does not advertise a discount when all local price fields are zero', () => {
    const m = model()
    m.pricing!.input_price = 0
    m.pricing!.output_price = 0
    expect(getModelPlazaDiscount(m, 0.5)).toBeNull()
  })

  it('marks missing paid fields as excluded without inventing values', () => {
    const m = model()
    m.pricing!.input_price = null
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: true })
    expect(getModelPlazaComparison(m, 0.5)).toMatchObject({
      status: 'discount',
      isPartial: true,
      excludedFields: ['input_price']
    })
  })

  it('requires at least one positive official price to establish a comparison', () => {
    const m = model()
    m.pricing!.input_price = 0
    m.pricing!.output_price = 0
    m.official_pricing!.input_price = 0
    m.official_pricing!.output_price = 0
    expect(getModelPlazaDiscount(m, 0.5)).toBeNull()
  })

  it('does not advertise a mixed comparison with any price above official', () => {
    const m = model()
    m.pricing!.input_price = 0.2e-6
    m.pricing!.output_price = 84e-6
    expect(getModelPlazaDiscount(m, 1)).toBeNull()
  })

  it('marks varying item discounts as starting-at rather than a uniform claim', () => {
    const m = model()
    m.pricing!.input_price = 0.2e-6
    m.pricing!.output_price = 4e-6
    expect(getModelPlazaDiscount(m, 1)?.ratio).toBeCloseTo(0.1 / 7)
    expect(getModelPlazaDiscount(m, 1)?.isStartingAt).toBe(true)
  })

  it('ignores ordinary floating point noise when checking whether rates are uniform', () => {
    const m = model()
    m.pricing!.input_price = 0.6e-6
    m.pricing!.output_price = 3e-6
    expect(getModelPlazaDiscount(m, 1)?.isStartingAt).toBe(false)
  })

  it('aligns tier intersections instead of comparing tier array indexes or labels', () => {
    const m = model()
    m.pricing!.intervals = [interval(100, null, 4e-6, 20e-6), interval(0, 100)]
    m.official_pricing!.intervals = [interval(200, null, 8e-6, 40e-6), interval(0, 200, 4e-6, 20e-6)]
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.25 / 7, isStartingAt: true })
  })

  it('does not fill gaps in explicit tiers with base pricing', () => {
    const m = model()
    m.pricing!.input_price = 200
    m.pricing!.output_price = 1000
    m.pricing!.intervals = [interval(0, 100), interval(200, null)]
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: false })
  })

  it('does not treat touching interval boundaries as an overlapping price range', () => {
    const m = model()
    m.pricing!.intervals = [interval(0, 100)]
    m.official_pricing!.intervals = [interval(100, null)]
    expect(getModelPlazaDiscount(m, 0.5)).toBeNull()
  })

  it.each([
    [interval(0, 200), interval(100, null)],
    [interval(-1, null)],
    [interval(100, 100)],
    [interval(0, Infinity)]
  ])('rejects invalid or internally overlapping tiers', (...intervals) => {
    const m = model()
    m.pricing!.intervals = intervals
    expect(getModelPlazaDiscount(m, 0.5)).toBeNull()
  })

  it('resolves channel cache multipliers using the same interval helper as the table', () => {
    const m = model()
    m.pricing!.input_price = null
    m.pricing!.output_price = null
    m.pricing!.cache_write_price = 4e-6
    m.pricing!.cache_write_1h_price = 8e-6
    m.official_pricing!.cache_write_price = 4e-6
    m.official_pricing!.cache_write_1h_price = 8e-6
    m.pricing!.intervals = [{ ...interval(0, null), input_price: null, output_price: null, cache_write_multiplier: 0.5 }]
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.25 / 7, isStartingAt: true })
    expect(getModelPlazaComparison(m, 0.5)).toMatchObject({
      status: 'discount',
      isPartial: true,
      excludedFields: ['input_price', 'output_price']
    })
  })

  it('uses base official cache values only when the table falls back the entire cache column', () => {
    const m = model()
    m.pricing!.cache_read_price = 0.2e-6
    m.official_pricing!.cache_read_price = 0.2e-6
    m.official_pricing!.intervals = [interval(0, 100), interval(100, null)]
    expect(getModelPlazaDiscount(m, 0.5)).toEqual({ ratio: 0.5 / 7, isStartingAt: false })
    m.official_pricing!.intervals[0].cache_read_price = 0.2e-6
    expect(getModelPlazaComparison(m, 0.5)).toMatchObject({
      status: 'discount',
      isPartial: true,
      excludedFields: ['cache_read_price']
    })
  })

  it('does not fill missing official tier input prices from the official base', () => {
    const m = model()
    m.official_pricing!.intervals = [{ ...interval(0, null), input_price: null }]
    expect(getModelPlazaComparison(m, 0.5)).toMatchObject({
      status: 'discount',
      isPartial: true,
      excludedFields: ['input_price']
    })
  })

  it('rejects overlapping official tiers instead of selecting the most favorable reference', () => {
    const m = model()
    m.official_pricing!.intervals = [interval(0, 200), interval(100, null, 4e-6, 20e-6)]
    expect(getModelPlazaDiscount(m, 0.5)).toBeNull()
  })

  it('does not mutate incoming pricing, tier order, or model metadata', () => {
    const m = model()
    m.pricing!.intervals = [interval(100, null), interval(0, 100)]
    const before = JSON.stringify(m)
    getModelPlazaDiscount(m, 0.5)
    expect(JSON.stringify(m)).toBe(before)
  })
})
