import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AvailableChannelsView from '../AvailableChannelsView.vue'
import AvailableChannelsTable from '@/components/channels/AvailableChannelsTable.vue'
import type { UserAvailableChannel, UserAvailableGroup } from '@/api/channels'

const api = vi.hoisted(() => ({
  getAvailable: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/channels', () => ({ default: { getAvailable: api.getAvailable } }))
vi.mock('@/api/groups', () => ({ default: { getUserGroupRates: api.getUserGroupRates } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: api.showError }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))

enableAutoUnmount(afterEach)
afterEach(() => vi.restoreAllMocks())

const group = (id: number, name: string, platform: string): UserAvailableGroup => ({
  id, name, platform,
  subscription_type: 'standard',
  rate_multiplier: 1,
  peak_rate_enabled: false,
  peak_start: '',
  peak_end: '',
  peak_rate_multiplier: 1,
  is_exclusive: false,
})

const rows: UserAvailableChannel[] = [
  {
    name: 'Primary channel',
    description: 'Low latency access',
    platforms: [
      {
        platform: 'anthropic',
        groups: [group(1, 'Private Team', 'anthropic'), group(2, 'Public', 'anthropic')],
        supported_models: [
          { name: 'claude-first', platform: 'anthropic', pricing: null },
          { name: 'claude-second', platform: 'anthropic', pricing: null },
        ],
      },
      {
        platform: 'openai',
        groups: [group(3, 'OpenAI access', 'openai')],
        supported_models: [{ name: 'gpt-test', platform: 'openai', pricing: null }],
      },
    ],
  },
  {
    name: 'Backup channel',
    description: 'General availability',
    platforms: [{ platform: 'gemini', groups: [], supported_models: [] }],
  },
]

function mountView() {
  return shallowMount(AvailableChannelsView, {
    global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
  })
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}

beforeEach(() => {
  api.getAvailable.mockReset().mockResolvedValue(structuredClone(rows))
  api.getUserGroupRates.mockReset().mockResolvedValue({ 1: 0, 2: 0.8 })
  api.showError.mockReset()
})

describe('available channel directory page', () => {
  it('loads channels and personal rates concurrently and keeps zero personal rates', async () => {
    const channels = deferred<UserAvailableChannel[]>()
    const rates = deferred<Record<number, number>>()
    api.getAvailable.mockReturnValueOnce(channels.promise)
    api.getUserGroupRates.mockReturnValueOnce(rates.promise)
    const wrapper = mountView()
    await nextTick()
    const directory = wrapper.getComponent(AvailableChannelsTable)

    expect(api.getAvailable).toHaveBeenCalledTimes(1)
    expect(api.getUserGroupRates).toHaveBeenCalledTimes(1)
    expect(directory.props('loading')).toBe(true)
    expect(wrapper.get('button[aria-label="common.refresh"]').attributes('disabled')).toBeDefined()
    channels.resolve(structuredClone(rows))
    await flushPromises()
    expect(directory.props('loading')).toBe(true)
    rates.resolve({ 1: 0, 2: 0.8 })
    await flushPromises()

    expect(directory.props('rows')).toEqual(rows)
    expect(directory.props('userGroupRates')).toEqual({ 1: 0, 2: 0.8 })
    expect(directory.props('loading')).toBe(false)
    expect(wrapper.get('button[aria-label="common.refresh"]').attributes('disabled')).toBeUndefined()
  })

  it.each(['  PRIMARY  ', '  LOW LATENCY  '])('retains all channel platforms for a name or description match: %s', async (query) => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#available-channels-search').setValue(query)

    expect(wrapper.get('label[for="available-channels-search"]').exists()).toBe(true)
    expect(wrapper.getComponent(AvailableChannelsTable).props('rows')).toEqual([rows[0]])
  })

  it.each(['ANTHROPIC', 'Private Team', 'CLAUDE-FIRST'])('matches platform, group or model without trimming section content: %s', async (query) => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#available-channels-search').setValue(query)

    expect(wrapper.getComponent(AvailableChannelsTable).props('rows')).toEqual([
      { ...rows[0], platforms: [rows[0].platforms[0]] },
    ])
  })

  it('shows no results for an unmatched search and restores all channels for whitespace', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#available-channels-search').setValue('not-a-channel')
    const directory = wrapper.getComponent(AvailableChannelsTable)
    expect(directory.props('rows')).toEqual([])
    expect(directory.props('emptyLabel')).toBe('availableChannels.empty')
    await wrapper.get('#available-channels-search').setValue('   ')
    expect(directory.props('rows')).toEqual(rows)
  })

  it('keeps channel data available when the optional personal rate request fails', async () => {
    const error = new Error('Rates unavailable')
    vi.spyOn(console, 'error').mockImplementation(() => {})
    api.getUserGroupRates.mockRejectedValueOnce(error)
    const wrapper = mountView()
    await flushPromises()

    const directory = wrapper.getComponent(AvailableChannelsTable)
    expect(directory.props('rows')).toEqual(rows)
    expect(directory.props('userGroupRates')).toEqual({})
    expect(directory.props('loading')).toBe(false)
    expect(api.showError).not.toHaveBeenCalled()
    expect(console.error).toHaveBeenCalledWith('Failed to load user group rates:', error)
  })

  it('reports refresh errors and restores the existing results, personal rates and search', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#available-channels-search').setValue('PRIMARY')
    api.getAvailable.mockRejectedValueOnce({ message: 'Channels unavailable' })
    api.getUserGroupRates.mockResolvedValueOnce({ 1: 0.5 })
    await wrapper.get('button[aria-label="common.refresh"]').trigger('click')
    await flushPromises()

    const directory = wrapper.getComponent(AvailableChannelsTable)
    expect(api.getAvailable).toHaveBeenCalledTimes(2)
    expect(api.getUserGroupRates).toHaveBeenCalledTimes(2)
    expect(api.showError).toHaveBeenCalledWith('Channels unavailable')
    expect(directory.props('rows')).toEqual([rows[0]])
    expect(directory.props('userGroupRates')).toEqual({ 1: 0, 2: 0.8 })
    expect(directory.props('loading')).toBe(false)
    expect(wrapper.get<HTMLInputElement>('#available-channels-search').element.value).toBe('PRIMARY')
  })

  it('refreshes data without clearing the active filter', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('#available-channels-search').setValue('backup')
    const updated = { ...rows[1], description: 'Updated availability' }
    api.getAvailable.mockResolvedValueOnce([updated])
    api.getUserGroupRates.mockResolvedValueOnce({})
    await wrapper.get('button[aria-label="common.refresh"]').trigger('click')
    await flushPromises()

    expect(wrapper.getComponent(AvailableChannelsTable).props('rows')).toEqual([updated])
    expect(wrapper.getComponent(AvailableChannelsTable).props('userGroupRates')).toEqual({})
    expect(wrapper.get<HTMLInputElement>('#available-channels-search').element.value).toBe('backup')
  })
})
