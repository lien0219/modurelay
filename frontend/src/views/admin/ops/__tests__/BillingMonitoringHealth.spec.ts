import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import BillingMonitoringHealth from '../BillingMonitoringHealth.vue'

const { summary, ledger, gaps, acknowledgeBillingRecordingGap } = vi.hoisted(() => ({
  summary: vi.fn(), ledger: vi.fn(), gaps: vi.fn(), acknowledgeBillingRecordingGap: vi.fn(),
}))
vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue')
  const locale = ref('en')
  return { useI18n: () => ({ t: (key: string) => key, locale }) }
})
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
  it('shows the reconciliation backlog independently from unknown integrity and operational coverage', async () => {
    summary.mockResolvedValue({ ...status, state: 'Unknown', operational_state: 'Unknown',
      state_reason: 'incomplete_scan', operational_state_reason: 'recording_gap',
      backlog: true, lag_seconds: 91, scanned_total: 8245, recovered_total: 28 })
    const wrapper = render()
    await flushPromises()
    const progress = wrapper.get('[data-testid="billing-progress"]')
    expect(progress.text()).toContain('admin.ops.monitoring.billing.progress.backlog')
    expect(progress.text()).toContain('91')
    expect(progress.text()).toContain('8245')
    expect(progress.text()).toContain('28')
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.reasons.recording_gap')
    expect(wrapper.text()).toContain('billingCenter.unknown')
    expect(wrapper.get('[data-testid="pager"]').text()).toContain('328|1|20')
  })

  it('keeps older health APIs usable when optional reconciliation progress is absent', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.find('[data-testid="billing-progress"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="pager"]').text()).toContain('328|1|20')
  })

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
  it('keeps a zero-count crash interval unknown until an audited acknowledgement refreshes its coverage', async () => {
    const crashGap = { instance_id: 'crashed-observer', missed_count: 0, acknowledged_count: 0,
      first_missed_at: '0001-01-01T00:00:00Z', last_missed_at: '0001-01-01T00:00:00Z', coverage_unknown: true }
    summary.mockResolvedValue({ ...status, operational_state: 'Unknown', operational_state_reason: 'recording_gap' })
    gaps.mockResolvedValueOnce(page([crashGap], 174))
    gaps.mockResolvedValue(page([{ ...crashGap, coverage_unknown: false }], 174))
    acknowledgeBillingRecordingGap.mockResolvedValue(undefined)
    const wrapper = render()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('billingCenter.recordingGaps'))!.trigger('click')
    await flushPromises()
    const row = wrapper.get('tbody tr')
    expect(row.text()).toContain('admin.ops.monitoring.billing.coverageUnknown')
    expect(row.findAll('td').slice(1, 3).map(cell => cell.text())).toEqual(['0', '0'])
    expect(row.findAll('td')[3].text()).toBe('billingCenter.unknown')
    expect(row.text()).not.toContain('billingCenter.resolved')
    const form = row.get('form')
    expect(form.get('button').attributes('disabled')).toBeDefined()
    await form.trigger('submit')
    expect(acknowledgeBillingRecordingGap).not.toHaveBeenCalled()
    await form.get('input').setValue('reviewed the ledger for the unverified crash interval')
    await form.trigger('submit')
    await flushPromises()
    expect(acknowledgeBillingRecordingGap).toHaveBeenCalledWith('crashed-observer', 'reviewed the ledger for the unverified crash interval')
    expect(wrapper.get('tbody tr').findAll('td').slice(1, 3).map(cell => cell.text())).toEqual(['0', '0'])
    expect(wrapper.get('tbody tr').find('form').exists()).toBe(false)
    expect(wrapper.get('tbody tr').text()).not.toContain('admin.ops.monitoring.billing.coverageUnknown')
    expect(wrapper.get('[data-testid="pager"]').text()).toContain('174|1|20')
    expect(wrapper.text()).toContain('billingCenter.unknown')
  })
  it('does not convert unknown coverage into zero when summary is stale', async () => {
    summary.mockResolvedValue({ ...status, operational_state: 'Unknown', ledger_mismatches: null })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('billingCenter.unknown')
    expect(wrapper.text()).not.toContain('null')
  })
})
