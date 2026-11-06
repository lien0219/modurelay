import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import GroupBadge from '../GroupBadge.vue'
import Icon from '@/components/icons/Icon.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: null }) }))

describe('GroupBadge user whitelist state', () => {
  it.each([undefined, true])('keeps the existing badge for allowed or legacy responses (%s)', (allowed) => {
    const wrapper = mount(GroupBadge, { props: {
      name: 'Public group', platform: 'openai', rateMultiplier: 1.5,
      ...(allowed === undefined ? {} : { userWhitelistAllowed: allowed })
    } })
    expect(wrapper.text()).toContain('Public group')
    expect(wrapper.text()).toContain('1.5x')
    expect(wrapper.text()).not.toContain('common.groupUnauthorized')
    expect(wrapper.attributes('title')).toBeUndefined()
  })

  it('shows a lock and explanation while preserving the name and rates', () => {
    const wrapper = mount(GroupBadge, { props: {
      name: 'Restricted group', platform: 'openai', rateMultiplier: 1.5,
      userRateMultiplier: 0.8, userWhitelistAllowed: false
    } })
    expect(wrapper.text()).toContain('Restricted group')
    expect(wrapper.text()).toContain('1.5x')
    expect(wrapper.text()).toContain('0.8x')
    expect(wrapper.text()).toContain('common.groupUnauthorized')
    expect(wrapper.attributes('title')).toBe('common.groupUnauthorizedHint')
    expect(wrapper.findComponent(Icon).props('name')).toBe('lock')
    expect(wrapper.classes()).toContain('group-badge-unauthorized')
  })
})
