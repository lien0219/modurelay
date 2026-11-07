import type { Group, GroupPlatform, SubscriptionType } from '@/types'
import { groupAccessOption } from './group-access'

export interface KeyGroupOption {
  value: number
  label: string
  description: string | null
  userWhitelistEnabled?: boolean
  userWhitelistAllowed?: boolean
  disabled: boolean
  disabledReason?: string
  disabledLabel?: string
  rate: number
  userRate: number | null
  peakRateEnabled: boolean
  peakStart: string
  peakEnd: string
  peakRateMultiplier: number
  subscriptionType: SubscriptionType
  platform: GroupPlatform
}

export type KeyGroupCategory = 'regular' | 'enterprise'

export function buildKeyGroupOptions(groups: Group[], userRates: Record<number, number>, t: (key: string) => string): KeyGroupOption[] {
  return groups.map((group) => ({
    value: group.id,
    label: group.name,
    description: group.description,
    userWhitelistEnabled: group.user_whitelist_enabled,
    userWhitelistAllowed: group.user_whitelist_allowed,
    ...groupAccessOption(group, t),
    rate: group.rate_multiplier,
    userRate: userRates[group.id] ?? null,
    peakRateEnabled: group.peak_rate_enabled,
    peakStart: group.peak_start,
    peakEnd: group.peak_end,
    peakRateMultiplier: group.peak_rate_multiplier,
    subscriptionType: group.subscription_type,
    platform: group.platform
  }))
}

// Presentation only: the caller has already applied visibility/provider rules.
// Match GroupOptionItem's primary displayed rate; peak windows remain separate.
export function buildKeyGroupSections(options: readonly KeyGroupOption[]) {
  const sections: Array<{ key: KeyGroupCategory; options: KeyGroupOption[] }> = [
    { key: 'regular', options: [] },
    { key: 'enterprise', options: [] }
  ]
  for (const option of options) {
    sections[option.userWhitelistEnabled === true ? 1 : 0].options.push(option)
  }
  const rate = (option: KeyGroupOption) => {
    const value = option.userRate ?? option.rate
    return Number.isFinite(value) ? value : Number.POSITIVE_INFINITY
  }
  for (const section of sections) {
    section.options.sort((a, b) => rate(a) - rate(b) || a.value - b.value)
  }
  return sections
}
