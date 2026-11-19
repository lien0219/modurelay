import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import AutoRefreshButton from '@/components/common/AutoRefreshButton.vue'
import MonitorHero, { type MonitorWindow, type OverallStatus } from '../monitor/MonitorHero.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

enableAutoUnmount(afterEach)

type Summary = {
  total: number
  operational: number
  attention: number
  pending: number
}

type HeroProps = {
  overallStatus: OverallStatus
  intervalSeconds: number
  window: MonitorWindow
  loading: boolean
  summary: Summary
  autoRefresh?: {
    enabled: { value: boolean }
    intervalSeconds: { value: number }
    countdown: { value: number }
    intervals: readonly number[]
    setEnabled: (value: boolean) => void
    setInterval: (value: number) => void
  }
}

const emptySummary: Summary = { total: 0, operational: 0, attention: 0, pending: 0 }

function mountHero(overrides: Partial<HeroProps> = {}) {
  return mount(MonitorHero, {
    props: {
      overallStatus: 'operational',
      intervalSeconds: 60,
      window: '7d',
      loading: false,
      summary: { total: 6, operational: 6, attention: 0, pending: 0 },
      ...overrides,
    },
    global: {
      stubs: { Icon: true, AutoRefreshButton: true },
    },
  })
}

describe('MonitorHero status overview and controls', () => {
  it('does not claim an operational status before the first result arrives', () => {
    const wrapper = mountHero({ loading: true, summary: emptySummary })

    expect(wrapper.text()).not.toContain('channelStatus.overall.operational')
  })

  it('shows the empty state after a completed request returns no channels', () => {
    const wrapper = mountHero({ summary: emptySummary })

    expect(wrapper.text()).toContain('channelStatus.empty.title')
    expect(wrapper.text()).not.toContain('channelStatus.overall.operational')
  })

  it('shows the operational status with four labeled summary counts', () => {
    const wrapper = mountHero()
    const summary = wrapper.get('[data-testid="monitor-summary"]')

    expect(wrapper.text()).toContain('channelStatus.overall.operational')
    expect(summary.findAll('dt')).toHaveLength(4)
    expect(summary.findAll('dt').every(label => label.text().trim().length > 0)).toBe(true)
    expect(summary.findAll('dd').map(value => value.text())).toEqual(['6', '6', '0', '0'])
  })

  it('preserves the supplied pending count without folding it into operational channels', () => {
    const wrapper = mountHero({
      overallStatus: 'degraded',
      summary: { total: 9, operational: 2, attention: 3, pending: 4 },
    })
    const summary = wrapper.get('[data-testid="monitor-summary"]')

    expect(summary.findAll('dt')).toHaveLength(4)
    expect(summary.findAll('dd').map(value => value.text())).toEqual(['9', '2', '3', '4'])
  })

  it('uses a button group with pressed state and emits the requested time window', async () => {
    const wrapper = mountHero({ window: '15d' })
    const group = wrapper.get('[role="group"]')
    const buttons = group.findAll('button')

    expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
    expect(wrapper.find('[role="tab"]').exists()).toBe(false)
    expect(buttons.map(button => button.text())).toEqual([
      'channelStatus.windowTab.7d',
      'channelStatus.windowTab.15d',
      'channelStatus.windowTab.30d',
    ])
    expect(buttons.map(button => button.attributes('aria-pressed'))).toEqual(['false', 'true', 'false'])

    await buttons[2].trigger('click')
    expect(wrapper.emitted('update:window')).toEqual([['30d']])

    await wrapper.setProps({ window: '30d' })
    expect(buttons.map(button => button.attributes('aria-pressed'))).toEqual(['false', 'false', 'true'])
  })

  it('labels refresh accessibly, disables it while loading, and emits refresh when ready', async () => {
    const wrapper = mountHero({ loading: true })
    const refresh = wrapper.get<HTMLButtonElement>('button[aria-label="common.refresh"]')

    expect(refresh.element.disabled).toBe(true)
    await refresh.trigger('click')
    expect(wrapper.emitted('refresh')).toBeUndefined()

    await wrapper.setProps({ loading: false })
    expect(refresh.element.disabled).toBe(false)
    await refresh.trigger('click')
    expect(wrapper.emitted('refresh')).toEqual([[]])
  })

  it('passes auto-refresh values and both update events through unchanged', async () => {
    const autoRefresh = {
      enabled: { value: true },
      intervalSeconds: { value: 30 },
      countdown: { value: 17 },
      intervals: [15, 30, 60] as const,
      setEnabled: vi.fn(),
      setInterval: vi.fn(),
    }
    const wrapper = mountHero({ autoRefresh })
    const button = wrapper.getComponent(AutoRefreshButton)

    expect(button.props()).toEqual({
      enabled: true,
      intervalSeconds: 30,
      countdown: 17,
      intervals: [15, 30, 60],
    })

    button.vm.$emit('update:enabled', false)
    button.vm.$emit('update:interval', 60)
    expect(autoRefresh.setEnabled).toHaveBeenCalledTimes(1)
    expect(autoRefresh.setEnabled).toHaveBeenCalledWith(false)
    expect(autoRefresh.setInterval).toHaveBeenCalledTimes(1)
    expect(autoRefresh.setInterval).toHaveBeenCalledWith(60)

    await wrapper.setProps({
      autoRefresh: {
        ...autoRefresh,
        enabled: { value: false },
        intervalSeconds: { value: 60 },
        countdown: { value: 55 },
      },
    })
    expect(button.props()).toEqual({
      enabled: false,
      intervalSeconds: 60,
      countdown: 55,
      intervals: [15, 30, 60],
    })
  })

  it('omits the auto-refresh control when no auto-refresh contract is supplied', () => {
    const wrapper = mountHero()

    expect(wrapper.findComponent(AutoRefreshButton).exists()).toBe(false)
  })
})
