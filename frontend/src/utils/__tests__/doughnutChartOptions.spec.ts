import { describe, expect, it } from 'vitest'
import { doughnutDatasetOptions, doughnutLayoutOptions } from '../doughnutChartOptions'

describe('doughnut chart options', () => {
  it.each([
    { values: [], spacing: 0 },
    { values: [0, 0], spacing: 0 },
    { values: [12], spacing: 0 },
    { values: [0, 12, 0], spacing: 0 },
    { values: [12, 0, 3], spacing: 1 },
    { values: [Number.NaN, 12, Number.POSITIVE_INFINITY], spacing: 0 },
  ])('uses only a gap between multiple visible sectors: $values', ({ values, spacing }) => {
    const original = [...values]
    Object.freeze(values)
    expect(doughnutDatasetOptions(values)).toEqual({ borderWidth: 0, spacing, hoverOffset: 5 })
    expect(values).toEqual(original)
  })

  it('reserves padding larger than the hover offset', () => {
    expect(doughnutLayoutOptions()).toEqual({ layout: { padding: 6 } })
    expect(doughnutLayoutOptions().layout.padding).toBeGreaterThan(doughnutDatasetOptions([1]).hoverOffset)
  })
})
