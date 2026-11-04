import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import UsageTable from '../UsageTable.vue'
import type { AdminUsageLog } from '@/types'

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('@/utils/ipGeoLookup', () => ({ getEntry: vi.fn(), fetchBatch: vi.fn() }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))

const metricKeys = ['display_first_token_ms', 'upstream_internal_ttft_ms', 'first_output_ms', 'upstream_header_ms', 'gateway_duration_ms']
const row = (values: Partial<AdminUsageLog>): AdminUsageLog => ({
  id: 1, request_id: 'performance', first_token_ms: 65_000, duration_ms: 123_456, gateway_duration_ms: 223_456,
  display_first_token_ms: 0, upstream_internal_ttft_ms: null, first_output_ms: 12_345,
  upstream_header_ms: 1, output_tokens: 100, image_count: 0, image_output_tokens: 0,
  billing_mode: 'token', request_type: 'stream', ...values,
}) as AdminUsageLog

function mountTable(values: Partial<AdminUsageLog> = {}, user = false) {
  return mount(UsageTable, {
    props: {
      data: [row(values)], columns: (user ? ['latency'] : metricKeys).map(key => ({ key, label: key, sortable: true })),
      serverSideSort: true, useDisplayFirstToken: user,
    },
    global: { stubs: { Icon: true, EmptyState: true } },
  })
}

describe('usage performance timings', () => {
  it('renders five separate sortable admin metrics in seconds and preserves zero and missing values', async () => {
    const wrapper = mountTable()
    expect(wrapper.findAll('thead th').map(cell => cell.text())).toEqual(metricKeys)
    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(['0.00s', '--', '12.35s', '0.00s', '223.46s'])
    await wrapper.findAll('thead th')[2].trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['first_output_ms', 'asc']])
    expect(wrapper.find('.table-wrapper').exists()).toBe(true)
  })

  it('uses the raw first token for historical admin rows without a stored display value', () => {
    const wrapper = mountTable({ display_first_token_ms: null })
    expect(wrapper.findAll('tbody td')[0].text()).toBe('65.00s')
  })

  it.each([null, undefined])('falls back to legacy duration for missing administrator gateway duration: %s', (value) => {
    const wrapper = mountTable({ gateway_duration_ms: value })
    expect(wrapper.findAll('tbody td')[4].text()).toBe('123.46s')
    wrapper.unmount()
  })

  it('preserves a zero gateway duration and sorts by the gateway metric', async () => {
    const wrapper = mountTable({ gateway_duration_ms: 0 })
    expect(wrapper.findAll('tbody td')[4].text()).toBe('0.00s')
    await wrapper.findAll('thead th')[4].trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['gateway_duration_ms', 'asc']])
    wrapper.unmount()
  })

  it('uses native keyboard-operable buttons for the five new sortable headers', async () => {
    const wrapper = mountTable()
    const buttons = wrapper.findAll('thead th button')
    expect(buttons).toHaveLength(5)
    expect(buttons.map(button => button.attributes('type'))).toEqual(Array(5).fill('button'))
    expect(buttons.map(button => button.text())).toEqual(metricKeys)
    await buttons[0].trigger('click')
    await buttons[0].trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['display_first_token_ms', 'asc'], ['display_first_token_ms', 'desc']])
    expect(wrapper.find('thead th').attributes('aria-sort')).toBe('descending')
    expect(wrapper.get('table').classes()).toContain('min-w-max')
    wrapper.unmount()
  })

  it('keeps all five diagnostics visible in the existing mobile card layout', () => {
    const media = vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn(),
    }) as unknown as MediaQueryList)
    try {
      const wrapper = mountTable()
      expect(wrapper.find('table').exists()).toBe(false)
      for (const key of metricKeys) expect(wrapper.get(`[data-field="${key}"]`).text()).toContain(key)
      expect(wrapper.get('[data-field="display_first_token_ms"]').text()).toContain('0.00s')
      expect(wrapper.get('[data-field="upstream_internal_ttft_ms"]').text()).toContain('--')
      wrapper.unmount()
    } finally {
      media.mockRestore()
    }
  })

  it('shows missing measurements as double dashes without inventing a zero', () => {
    const wrapper = mountTable({ display_first_token_ms: null, first_token_ms: null, duration_ms: null, gateway_duration_ms: null, first_output_ms: null, upstream_header_ms: null })
    expect(wrapper.findAll('tbody td').map(cell => cell.text())).toEqual(Array(5).fill('--'))
    wrapper.unmount()
  })

  it('keeps large durations in seconds with two decimals', () => {
    const wrapper = mountTable({ gateway_duration_ms: 3_600_001, first_output_ms: 0 })
    expect(wrapper.findAll('tbody td')[2].text()).toBe('0.00s')
    expect(wrapper.findAll('tbody td')[4].text()).toBe('3600.00s')
  })

  it('uses the displayed user first-token value for text and colors while keeping the latency layout', () => {
    const wrapper = mountTable({ gateway_duration_ms: 3_600_001 }, true)
    expect(wrapper.findAll('thead th')).toHaveLength(1)
    const cell = wrapper.get('tbody td')
    expect(cell.find('.grid').classes()).toContain('grid-cols-[max-content_max-content]')
    expect(cell.text()).toContain('0ms')
    expect(cell.text()).not.toContain('1m 5s')
    expect(cell.find('.text-emerald-600').text()).toBe('0ms')
    expect(cell.find('.from-emerald-500').exists()).toBe(true)
    expect(cell.text()).toContain('2m 3s')
    expect(cell.find('.to-amber-400').exists()).toBe(true)
    expect(cell.find('.text-amber-600').text()).toBe('2m 3s')
    expect(cell.get('[data-testid="output-tps"]').text()).toBe('0.8 tok/s')
    expect(cell.findAll('[data-testid="output-tps"]')).toHaveLength(1)
    expect(wrapper.findAll('[role="dialog"]')).toHaveLength(0)
  })

  it.each([null, undefined])('falls back for missing user display values: %s', (value) => {
    const wrapper = mountTable({ display_first_token_ms: value }, true)
    expect(wrapper.get('tbody td').text()).toContain('1m 5s')
  })

  it('keeps the original first token in the administrator health evidence', () => {
    const wrapper = mount(UsageTable, {
      props: { data: [row({})], columns: [{ key: 'latency', label: 'Latency' }] },
      global: { stubs: { Icon: true, EmptyState: true } },
    })
    expect(wrapper.get('tbody td').text()).toContain('1m 5s')
    expect(wrapper.get('tbody td').text()).toContain('2m 3s')
    expect(wrapper.get('[data-testid="output-tps"]').text()).toBe('0.8 tok/s')
    expect(wrapper.find('.to-amber-400').exists()).toBe(true)
  })
})
