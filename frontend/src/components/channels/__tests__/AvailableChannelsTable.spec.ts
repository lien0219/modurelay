import { createPinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AvailableChannelsTable from '../AvailableChannelsTable.vue'
import type { UserAvailableChannel } from '@/api/channels'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const rows: UserAvailableChannel[] = [
  {
    name: 'Primary channel',
    description: 'Fast and reliable access',
    platforms: [
      {
        platform: 'anthropic',
        groups: [
          {
            id: 1,
            name: 'Exclusive Pro',
            platform: 'anthropic',
            subscription_type: 'standard',
            rate_multiplier: 1.2,
            peak_rate_enabled: true,
            peak_start: '08:00',
            peak_end: '10:00',
            peak_rate_multiplier: 1.5,
            is_exclusive: true,
          },
          {
            id: 2,
            name: 'Public',
            platform: 'anthropic',
            subscription_type: 'standard',
            rate_multiplier: 1,
            peak_rate_enabled: false,
            peak_start: '',
            peak_end: '',
            peak_rate_multiplier: 1,
            is_exclusive: false,
          },
        ],
        supported_models: [{ name: 'claude-test', platform: 'anthropic', pricing: null }],
      },
    ],
  },
]

const baseProps = {
  columns: {
    name: 'Channel',
    description: 'Description',
    platform: 'Platform',
    groups: 'Groups and rates',
    supportedModels: 'Models and pricing',
  },
  rows,
  loading: false,
  pricingKeyPrefix: 'availableChannels.pricing',
  noPricingLabel: 'No pricing',
  noModelsLabel: 'No models',
  emptyLabel: 'No channels',
  userGroupRates: { 1: 0.8 },
}

function mountTable(props = {}) {
  return mount(AvailableChannelsTable, {
    props: { ...baseProps, ...props },
    global: {
      plugins: [createPinia()],
      stubs: {
        Icon: { props: ['name'], template: '<i :data-icon="name" />' },
        PlatformIcon: { template: '<i data-platform-icon />' },
        GroupBadge: {
          name: 'GroupBadge',
          props: {
            name: String,
            platform: String,
            subscriptionType: String,
            rateMultiplier: Number,
            userRateMultiplier: { type: Number, default: null },
            userWhitelistAllowed: { type: Boolean, default: undefined },
            alwaysShowRate: Boolean,
            truncate: Boolean,
            fullNameTitle: Boolean,
          },
          template:
            '<span data-group-badge>{{ name }}:{{ rateMultiplier }}:{{ userRateMultiplier }}</span>',
        },
        SupportedModelChip: {
          name: 'SupportedModelChip',
          props: ['model', 'pricingKeyPrefix', 'noPricingLabel', 'showPlatform', 'platformHint'],
          template: '<span data-model-chip>{{ model.name }}:{{ noPricingLabel }}</span>',
        },
      },
    },
  })
}

describe('AvailableChannelsTable channel directory', () => {
  it('passes authorization to badges on desktop and mobile without filtering public data', () => {
    const restrictedRows = structuredClone(rows)
    restrictedRows[0].platforms[0].groups[0].user_whitelist_allowed = false
    const wrapper = mountTable({ rows: restrictedRows })
    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const section = wrapper.get(`[data-testid="${surface}"]`)
      expect(section.findAll('[data-group-badge]')).toHaveLength(2)
      expect(section.findAllComponents({ name: 'GroupBadge' })[0].props('userWhitelistAllowed')).toBe(false)
      expect(section.get('[data-model-chip]').text()).toContain('claude-test')
    }
  })
  it('groups each channel by its heading and gives each platform separate groups and models regions', () => {
    const multiplePlatforms = structuredClone(rows)
    multiplePlatforms[0].platforms.push({
      platform: 'openai',
      groups: [],
      supported_models: [{ name: 'gpt-test', platform: 'openai', pricing: null }],
    })
    const multiPlatformWrapper = mountTable({ rows: multiplePlatforms })
    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const directory = multiPlatformWrapper.get(`[data-testid="${surface}"]`)
      expect(directory.find('table').exists()).toBe(false)
      const channel = directory.get('section[aria-label="Primary channel"]')
      expect(channel.get('header h2').text()).toBe('Primary channel')
      expect(channel.get('header p').text()).toBe('Fast and reliable access')
      expect(channel.findAll('dl')).toHaveLength(2)
      expect(channel.findAll('dl').map((platform) => platform.findAll('dt').map((heading) => heading.text())))
        .toEqual([
          ['Groups and rates', 'Models and pricing'],
          ['Groups and rates', 'Models and pricing'],
        ])
      expect(channel.findAll('[data-model-chip]').map((model) => model.text()))
        .toEqual(['claude-test:No pricing', 'gpt-test:No pricing'])
    }
  })

  it('retains groups, personal rates, peak windows and pricing chips on both responsive surfaces', () => {
    const wrapper = mountTable()
    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const directory = wrapper.get(`[data-testid="${surface}"]`)
      expect(directory.text()).toContain('availableChannels.exclusive')
      expect(directory.text()).toContain('availableChannels.public')
      expect(directory.get('[data-group-badge]').text()).toBe('Exclusive Pro:1.2:0.8')
      expect(directory.findAll('[data-group-badge]')).toHaveLength(2)
      expect(directory.get('[data-icon="clock"]').element.parentElement?.title)
        .toBe('common.peakRateTooltipcommon.peakRateImageNote')
      expect(directory.text()).toContain('08:00')
      expect(directory.text()).toContain('10:00')
      expect(directory.text()).toContain('×1.5')
      expect(directory.get('[data-model-chip]').text()).toBe('claude-test:No pricing')
    }
  })

  it('keeps exclusive groups first, API order within each category, zero rates and subscription metadata', () => {
    const mixedRows = structuredClone(rows)
    const [exclusive, publicGroup] = mixedRows[0].platforms[0].groups
    mixedRows[0].platforms[0].groups = [
      publicGroup,
      { ...exclusive, subscription_type: 'subscription' },
      { ...exclusive, id: 3, name: 'Second exclusive', subscription_type: '' },
      { ...publicGroup, id: 4, name: 'Second public' },
    ]
    const wrapper = mountTable({ rows: mixedRows, userGroupRates: { 1: 0 } })

    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const badges = wrapper.get(`[data-testid="${surface}"]`).findAllComponents({ name: 'GroupBadge' })
      expect(badges.map((badge) => badge.props('name')))
        .toEqual(['Exclusive Pro', 'Second exclusive', 'Public', 'Second public'])
      expect(badges[0].props()).toMatchObject({
        platform: 'anthropic', subscriptionType: 'subscription', rateMultiplier: 1.2,
        userRateMultiplier: 0, alwaysShowRate: true, truncate: false, fullNameTitle: true,
      })
      expect(badges[1].props('subscriptionType')).toBe('standard')
      expect(badges[1].props('userRateMultiplier')).toBeNull()
    }
  })

  it('forwards complete pricing DTOs to the existing pricing popover component', () => {
    const pricedRows = structuredClone(rows)
    const model = pricedRows[0].platforms[0].supported_models[0]
    model.pricing = {
      billing_mode: 'token', input_price: 3, output_price: 15,
      cache_write_price: 3.75, cache_write_1h_price: 6, cache_read_price: 0.3,
      image_input_price: null, image_output_price: null, per_request_price: null,
      intervals: [{
        min_tokens: 200000, max_tokens: null, tier_label: 'Long context',
        input_price: 6, output_price: 22.5, cache_write_price: 7.5,
        cache_read_price: 0.6, per_request_price: null,
      }],
    }
    const wrapper = mountTable({ rows: pricedRows })

    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const chip = wrapper.get(`[data-testid="${surface}"]`).getComponent({ name: 'SupportedModelChip' })
      expect(chip.props()).toMatchObject({
        model, pricingKeyPrefix: 'availableChannels.pricing', noPricingLabel: 'No pricing',
        showPlatform: false, platformHint: 'anthropic',
      })
    }
  })

  it('keeps descriptions and platform placeholders when groups or models are absent', () => {
    const wrapper = mountTable({
      rows: [
        {
          name: 'Fallback channel',
          description: '',
          platforms: [{ platform: 'openai', groups: [], supported_models: [] }],
        },
      ],
    })
    for (const surface of ['desktop-channels', 'mobile-channels']) {
      const directory = wrapper.get(`[data-testid="${surface}"]`)
      expect(directory.text()).toContain('Fallback channel')
      expect(directory.get('header p').text()).toBe('-')
      expect(directory.text()).toContain('openai')
      expect(directory.text()).toContain('No models')
      expect(directory.findAll('dd')[0].text()).toBe('-')
    }
  })

  it('provides loading and empty states on both responsive surfaces', async () => {
    const wrapper = mountTable({ loading: true, rows: [] })

    expect(wrapper.get('[data-testid="desktop-channels"] [data-icon="refresh"]')).toBeTruthy()
    expect(wrapper.get('[data-testid="mobile-loading"] [data-icon="refresh"]')).toBeTruthy()

    await wrapper.setProps({ loading: false })

    expect(wrapper.get('[data-testid="desktop-channels"]').text()).toContain('No channels')
    expect(wrapper.get('[data-testid="mobile-empty"]').text()).toContain('No channels')
  })
})
