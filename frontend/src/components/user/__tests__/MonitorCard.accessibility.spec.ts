import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type { UserMonitorView } from '@/api/channelMonitor'
import MonitorCard from '../monitor/MonitorCard.vue'

vi.mock('@/utils/featureFlags', () => ({
  isChannelMonitorQuotaVisible: () => false,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const { default: messages } = await import('@/i18n/locales/en/dashboard')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        let message: unknown = messages
        for (const part of key.split('.')) {
          message = typeof message === 'object' && message !== null
            ? (message as Record<string, unknown>)[part]
            : undefined
        }
        return (typeof message === 'string' ? message : key)
          .replace(/\{(\w+)\}/g, (_, name: string) => String(params?.[name] ?? ''))
      },
      te: () => true,
    }),
  }
})

enableAutoUnmount(afterEach)

function makeItem(overrides: Partial<UserMonitorView> = {}): UserMonitorView {
  return {
    id: 42,
    name: 'Primary channel',
    provider: 'openai',
    group_name: 'Default',
    primary_model: 'gpt-5',
    primary_status: 'degraded',
    primary_latency_ms: 218.6,
    primary_ping_latency_ms: 31.2,
    availability_7d: 99.99,
    extra_models: [],
    timeline: [],
    ...overrides,
  }
}

function mountCard(item = makeItem()) {
  return mount(MonitorCard, {
    props: {
      item,
      window: '15d',
      availabilityValue: 97.25,
      countdownSeconds: 30,
    },
  })
}

describe('MonitorCard accessible monitoring summary', () => {
  it('describes the detail button with rendered status, selected-period availability and both latencies', () => {
    const wrapper = mountCard()
    const button = wrapper.get('button')
    const ids = button.attributes('aria-describedby').split(/\s+/)

    expect(button.attributes('aria-label')).toBe('View monitoring details for Primary channel')
    expect(ids).toHaveLength(3)
    expect(new Set(ids).size).toBe(3)
    const descriptions = ids.map(id => wrapper.get(`[id="${id}"]`))
    expect(descriptions[0].text()).toBe('Degraded')
    expect(descriptions[1].text()).toContain('15 days')
    expect(descriptions[1].text()).toContain('97.25')
    expect(descriptions[1].text()).toContain('%')
    expect(descriptions[1].text()).not.toContain('99.99')
    expect(descriptions[2].findAll('dt').map(label => label.text())).toEqual([
      'Dialog Latency',
      'Endpoint PING',
    ])
    expect(descriptions[2].findAll('dd').map(value => value.text().replace(/\s+/g, ''))).toEqual([
      '219ms',
      '31ms',
    ])
  })

  it('keeps the referenced description current when the period and latest probe values change', async () => {
    const wrapper = mountCard()
    const ids = wrapper.get('button').attributes('aria-describedby').split(/\s+/)

    await wrapper.setProps({
      item: makeItem({ primary_status: 'failed', primary_latency_ms: 784, primary_ping_latency_ms: 0 }),
      window: '30d',
      availabilityValue: 86.42,
    })

    expect(wrapper.get('button').attributes('aria-describedby').split(/\s+/)).toEqual(ids)
    expect(wrapper.get(`[id="${ids[0]}"]`).text()).toBe('Failed')
    const availability = wrapper.get(`[id="${ids[1]}"]`).text()
    expect(availability).toContain('30 days')
    expect(availability).toContain('86.42')
    expect(availability).not.toContain('15 days')
    expect(availability).not.toContain('97.25')
    expect(wrapper.get(`[id="${ids[2]}"]`).findAll('dd').map(value => value.text().replace(/\s+/g, '')))
      .toEqual(['784ms', '0ms'])
  })

  it('gives different channels distinct descriptions that resolve within their own cards', () => {
    const first = mountCard()
    const second = mountCard(makeItem({ id: 73, name: 'Secondary channel', primary_status: 'operational' }))
    const firstIds = first.get('button').attributes('aria-describedby').split(/\s+/)
    const secondIds = second.get('button').attributes('aria-describedby').split(/\s+/)

    expect(new Set([...firstIds, ...secondIds]).size).toBe(6)
    for (const id of firstIds) expect(first.find(`[id="${id}"]`).exists()).toBe(true)
    for (const id of secondIds) expect(second.find(`[id="${id}"]`).exists()).toBe(true)
    expect(second.get(`[id="${secondIds[0]}"]`).text()).toBe('Operational')
  })
})
