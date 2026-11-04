import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import BillingMonitoringHealth from '../BillingMonitoringHealth.vue'

const { summary, ledger, gaps, acknowledgeBillingRecordingGap } = vi.hoisted(() => ({
  summary: vi.fn(), ledger: vi.fn(), gaps: vi.fn(), acknowledgeBillingRecordingGap: vi.fn(),
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/admin/ops', () => ({
  billingHealthAPI: { summary, ledger, gaps },
  opsAPI: { acknowledgeBillingRecordingGap },
}))
enableAutoUnmount(afterEach)

const at = '2026-11-04T00:00:00Z'
const status = {
  state: 'Available', operational_state: 'Available',
  checked_at: at, operational_checked_at: at, window_start: at, window_end: at,
  missing_usage_logs: 0, amount_mismatches: 0, failed_settlements: 0,
  compensation_backlog: 0, ledger_mismatches: 2, unacknowledged_gap_count: 1,
  scanned: 1800, truncated: false,
}
const page = <T,>(items: T[], total: number) => ({ items, total, page: 1, page_size: 20 })
function render() {
  return mount(BillingMonitoringHealth, {
    global: { stubs: { Pagination: { props: ['total', 'page', 'pageSize'], template: '<div data-testid="pager">{{total}}|{{page}}|{{pageSize}}</div>' } } },
  })
}
beforeEach(() => {
  vi.clearAllMocks()
  summary.mockResolvedValue(status)
  ledger.mockResolvedValue(page([{ account_type: 'user', account_id: 8, field: 'balance',
    opening_amount: '10.0', expected_amount: '9.0', actual_amount: '8.0' }], 328))
  gaps.mockResolvedValue(page([{ instance_id: 'pod-x', missed_count: 3, acknowledged_count: 1, first_missed_at: at, last_missed_at: at }], 174))
})
afterEach(() => { vi.restoreAllMocks() })

describe('paginated billing monitoring health', () => {
  it('loads only a bounded page, while displaying the full matching total', async () => {
    const wrapper = render()
    await flushPromises()
    expect(ledger).toHaveBeenCalledWith(1, 20, expect.anything())
    expect(gaps).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="pager"]').text()).toContain('328|1|20')
    expect(wrapper.text()).toContain('9.0')
    expect(wrapper.text()).toContain('1800')
  })
  it('switches to recording-gap history and leaves data loading to its API', async () => {
    const wrapper = render()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('billingCenter.recordingGaps'))!.trigger('click')
    await flushPromises()
    expect(gaps).toHaveBeenCalledWith(1, 20, expect.anything())
    expect(wrapper.get('[data-testid="pager"]').text()).toContain('174|1|20')
    expect(wrapper.text()).toContain('pod-x')
  })
  it('does not convert unknown coverage into zero when summary is stale', async () => {
    summary.mockResolvedValue({ ...status, operational_state: 'Unknown', ledger_mismatches: null })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('billingCenter.unknown')
    expect(wrapper.text()).not.toContain('null')
  })
})
