import { describe, expect, it } from 'vitest'
import { buildKeyGroupOptions, buildKeyGroupSections } from '../key-group-options'
import type { Group } from '@/types'

describe('key group presentation', () => {
  it('classifies only by the whitelist switch, independently of visibility type or authorization', () => {
    const groups = [
      { id: 1, name: 'Public enterprise', user_whitelist_enabled: true, user_whitelist_allowed: true, is_exclusive: false },
      { id: 2, name: 'Exclusive regular', user_whitelist_enabled: false, user_whitelist_allowed: true, is_exclusive: true },
      { id: 3, name: 'Denied enterprise', user_whitelist_enabled: true, user_whitelist_allowed: false },
      { id: 4, name: 'Legacy response' }
    ] as Group[]
    const options = buildKeyGroupOptions(groups, {}, (key) => key)
    const sections = buildKeyGroupSections(options)
    expect(sections.map((section) => section.options.map((option) => option.value))).toEqual([[2, 4], [1, 3]])
    expect(options.find((option) => option.value === 3)?.disabled).toBe(true)
    expect(options.find((option) => option.value === 4)?.disabled).toBe(false)
    expect(groups.map((group) => group.id)).toEqual([1, 2, 3, 4])
  })

  it('sorts numerically by the displayed user rate including zero, with persistent IDs breaking ties', () => {
    const groups = [
      { id: 8, rate_multiplier: 10 },
      { id: 7, rate_multiplier: 2 },
      { id: 6, rate_multiplier: 0.2 },
      { id: 5, rate_multiplier: 0.07 },
      { id: 4, rate_multiplier: 5 },
      { id: 3, rate_multiplier: 8 },
      { id: 9, rate_multiplier: 0.12, user_whitelist_enabled: true },
      { id: 10, rate_multiplier: 1, user_whitelist_enabled: true, peak_rate_enabled: true, peak_rate_multiplier: 2 }
    ] as Group[]
    const options = buildKeyGroupOptions(groups, { 3: 0, 4: 0.07, 10: 0.06 }, (key) => key)
    Object.freeze(options)
    const expected = [[3, 4, 5, 6, 7, 8], [10, 9]]
    expect(buildKeyGroupSections(options).map((section) => section.options.map((option) => option.value))).toEqual(expected)
    expect(buildKeyGroupSections([...options].reverse()).map((section) => section.options.map((option) => option.value))).toEqual(expected)
    expect(options.map((option) => option.rate)).toEqual([10, 2, 0.2, 0.07, 5, 8, 0.12, 1])
  })
})
