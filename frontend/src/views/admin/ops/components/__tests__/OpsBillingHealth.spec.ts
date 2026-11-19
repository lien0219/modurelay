import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import type { OpsBillingHealth as BillingHealth } from '@/api/admin/ops'
import OpsBillingHealth from '../OpsBillingHealth.vue'

const { getBillingHealth, recheckBillingOperation, acknowledgeBillingRecordingGap } = vi.hoisted(() => ({ getBillingHealth: vi.fn(), recheckBillingOperation: vi.fn(), acknowledgeBillingRecordingGap: vi.fn() }))
vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue')
  const locale = ref('en')
  return { useI18n: () => ({ t: (key: string) => key, locale }) }
})
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getBillingHealth, recheckBillingOperation, acknowledgeBillingRecordingGap } }))
enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.resetAllMocks()
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
  vi.setSystemTime(new Date(resolvedAt))
})
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks() })

const resolvedAt = '2026-10-22T01:05:00Z'
function health(resolved: boolean): BillingHealth {
  const freshness = { server_time: resolvedAt, stale_after_seconds: 180 }
  return {
    ...freshness,
    state: 'Available', checked_at: resolvedAt, window_start: '2026-10-21T01:00:00Z',
    operational_checked_at: resolvedAt,
    window_end: '2026-10-22T01:03:00Z', truncated: false,
    missing_usage_logs: resolved ? 0 : 1, amount_mismatches: 0,
    findings: [{ id: 1, settlement_id: 42, request_id: 'request-with-history', kind: 'missing_usage_log',
      expected_cost: '1.12345678', actual_cost: resolved ? '1.12345678' : null,
      first_seen_at: '2026-10-22T01:00:00Z', last_seen_at: resolvedAt, resolved_at: resolved ? resolvedAt : null }]
  }
}

describe('billing reconciliation history', () => {
  it('shows catch-up progress while incomplete accounting coverage stays unknown', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), state: 'Unknown', state_reason: 'incomplete_scan',
      operational_state: 'Unknown', operational_state_reason: 'recording_gap', findings: [],
      backlog: true, lag_seconds: 47, scanned_total: 1923, recovered_total: 17,
      cursor_created_at: '2026-10-22T01:02:00Z', cursor_id: 543, batch_size: 200 })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    const progress = wrapper.get('[data-testid="billing-progress"]')
    expect(progress.text()).toContain('admin.ops.monitoring.billing.progress.backlog')
    expect(progress.text()).toContain('47')
    expect(progress.text()).toContain('1923')
    expect(progress.text()).toContain('17')
    expect(progress.text()).toContain('543')
    expect(wrapper.findAll('[data-quality="clear"]')).toHaveLength(0)
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.reasons.recording_gap')
  })

  it('explains known settlement errors and keeps the original error code visible', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), findings: [],
      operations: [{ id: 8, request_id: 'failed-request', operation: 'usage', state: 'manual_required', error_code: 'settlement_failed' }] })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    const errorCell = wrapper.find('tbody tr').findAll('td')[3]
    expect(errorCell.text()).toContain('admin.ops.monitoring.billing.errorCodes.settlement_failed')
    expect(errorCell.text()).toContain('settlement_failed')
  })

  it('does not treat an empty scan backlog as proof that recording gaps were repaired', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), findings: [], backlog: false, lag_seconds: 0,
      operational_state: 'Unknown', operational_state_reason: 'recording_gap',
      failed_settlements: null, compensation_backlog: null, ledger_mismatches: null })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.get('[data-testid="billing-progress"]').text()).toContain('admin.ops.monitoring.billing.progress.caughtUp')
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.reasons.recording_gap')
    expect(wrapper.findAll('dd').slice(2).map(cell => cell.text())).toEqual(Array(3).fill('admin.ops.monitoring.states.Unknown'))
  })

  it('retains recording gaps and requires a review note to acknowledge them', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), findings: [], operational_state: 'Unknown', observation_unpersisted: 1, recording_gaps: [{ instance_id: 'pod-a', missed_count: 3, acknowledged_count: 1, first_missed_at: resolvedAt, last_missed_at: resolvedAt }] })
    acknowledgeBillingRecordingGap.mockResolvedValue(undefined)
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.get('[data-testid="recording-gap-form"] button').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="recording-gap-form"] input').setValue('checked ledger for the affected period')
    await wrapper.get('[data-testid="recording-gap-form"]').trigger('submit')
    await flushPromises()
    expect(acknowledgeBillingRecordingGap).toHaveBeenCalledWith('pod-a', 'checked ledger for the affected period')
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.gapHint')
    expect(wrapper.find('tbody tr').text()).toContain('pod-a')
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
  })
  it('requires audited review for an unknown crash interval even when recorded missing counts are zero', async () => {
    const crashGap = { instance_id: 'crashed-observer', missed_count: 0, acknowledged_count: 0,
      first_missed_at: '0001-01-01T00:00:00Z', last_missed_at: '0001-01-01T00:00:00Z', coverage_unknown: true }
    getBillingHealth.mockResolvedValueOnce({ ...health(true), findings: [], operational_state: 'Unknown',
      operational_state_reason: 'recording_gap', recording_gaps: [crashGap] })
    getBillingHealth.mockResolvedValue({ ...health(true), findings: [], operational_state: 'Unknown',
      recording_gaps: [{ ...crashGap, coverage_unknown: false }] })
    acknowledgeBillingRecordingGap.mockResolvedValue(undefined)
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    const row = wrapper.get('tbody tr')
    expect(row.text()).toContain('admin.ops.monitoring.billing.coverageUnknown')
    expect(row.findAll('td').slice(1, 3).map(cell => cell.text())).toEqual(['0', '0'])
    expect(row.find('time').exists()).toBe(false)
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
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
  })
  it('keeps resolved history distinct from zero current unresolved counts', async () => {
    getBillingHealth.mockResolvedValue(health(true))
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()

    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(['0', '0'])
    expect(wrapper.find('caption').text()).toBe('admin.ops.monitoring.billing.history')
    const row = wrapper.find('tbody tr')
    expect(row.text()).toContain('request-with-history')
    expect(row.text()).toContain('admin.ops.monitoring.billing.resolved')
    expect(row.text()).not.toContain('admin.ops.monitoring.billing.active')
    expect(row.findAll('td')[7].find('time').attributes('datetime')).toBe(resolvedAt)
    expect(row.findAll('td')[7].text()).toBe(new Date(resolvedAt).toLocaleString('en'))
    expect(row.text()).toContain('1.12345678')
  })

  it('marks unresolved findings explicitly without inventing a recovery timestamp', async () => {
    getBillingHealth.mockResolvedValue(health(false))
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()

    const row = wrapper.find('tbody tr')
    expect(row.text()).toContain('admin.ops.monitoring.billing.active')
    expect(row.text()).not.toContain('admin.ops.monitoring.billing.resolved')
    expect(row.findAll('td')[7].find('time').exists()).toBe(false)
    expect(row.findAll('td')[7].text()).toBe('—')
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(['1', '0'])
  })
  it('requires an audit note to recheck failed settlement evidence and refreshes the result', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), findings: [], operational_state: 'Available', failed_settlements: 1, compensation_backlog: 1, ledger_mismatches: 0, operations: [{ id: 8, request_id: 'failed-request', operation: 'usage', state: 'manual_required', error_code: 'settlement_failed' }] })
    recheckBillingOperation.mockResolvedValue(undefined)
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.get('form button').attributes('disabled')).toBeDefined()
    await wrapper.get('form input').setValue('verified existing receipt')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(recheckBillingOperation).toHaveBeenCalledWith(8, 'verified existing receipt')
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.recheckHint')
  })
  it('does not present unknown operational coverage as zero failed settlements', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), operational_state: 'Unknown', failed_settlements: null, compensation_backlog: null, ledger_mismatches: null })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.findAll('dd').slice(2).map(cell => cell.text())).toEqual(Array(3).fill('admin.ops.monitoring.states.Unknown'))
  })
  it('does not color unavailable reconciliation or operational counts as a successful zero', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), state: 'Unknown', findings: [], operational_state: 'Unknown', failed_settlements: 0, compensation_backlog: 0, ledger_mismatches: 0 })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(5).fill('admin.ops.monitoring.states.Unknown'))
  })
  it('refreshes with the dashboard token and ignores an aborted older response', async () => {
    getBillingHealth.mockResolvedValue(health(true))
    const wrapper = mount(OpsBillingHealth, { props: { refreshToken: 0 } })
    await flushPromises()
    let resolveOld!: (value: BillingHealth) => void
    getBillingHealth.mockImplementationOnce(() => new Promise<BillingHealth>(resolve => { resolveOld = resolve }))
    await wrapper.setProps({ refreshToken: 1 })
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
    const oldSignal = getBillingHealth.mock.lastCall![0].signal as AbortSignal
    getBillingHealth.mockResolvedValueOnce(health(false))
    await wrapper.setProps({ refreshToken: 2 })
    await flushPromises()
    expect(oldSignal.aborted).toBe(true)
    resolveOld(health(true))
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(['1', '0'])
  })
  it('expires both groups while the page stays open without another request', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), operational_state: 'Available', failed_settlements: 0, compensation_backlog: 0, ledger_mismatches: 0 })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(5).fill('0'))
    await vi.advanceTimersByTimeAsync(180_001)
    expect(getBillingHealth).toHaveBeenCalledTimes(1)
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(5).fill('admin.ops.monitoring.states.Unknown'))
    expect(wrapper.findAll('[data-quality="clear"]')).toHaveLength(0)
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.reasons.stale')
  })
  it('does not renew a snapshot that spent its validity window in a delayed request', async () => {
    let resolveResponse!: (value: BillingHealth) => void
    getBillingHealth.mockImplementationOnce(() => new Promise<BillingHealth>(resolve => { resolveResponse = resolve }))
    const wrapper = mount(OpsBillingHealth)
    // The wall clock can advance while a sleeping device pauses performance.now().
    vi.setSystemTime(new Date(Date.parse(resolvedAt) + 181_000))
    resolveResponse(health(true))
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(2).fill('admin.ops.monitoring.states.Unknown'))
    expect(wrapper.findAll('[data-quality="clear"]')).toHaveLength(0)
  })
  it('ages the operational snapshot independently and uses server time despite client clock skew', async () => {
    vi.setSystemTime(new Date('2026-10-23T01:05:00Z'))
    getBillingHealth.mockResolvedValue({ ...health(true), operational_checked_at: '2026-10-22T01:03:30Z', operational_state: 'Available', failed_settlements: 0, compensation_backlog: 0, ledger_mismatches: 0 })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(5).fill('0'))
    await vi.advanceTimersByTimeAsync(91_000)
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(['0', '0', ...Array(3).fill('admin.ops.monitoring.states.Unknown')])
  })
  it.each([
    { checked_at: null },
    { checked_at: 'invalid-timestamp' },
    { checked_at: '2026-10-22T01:15:00Z' },
    { server_time: 'invalid-server-time' }
  ])('keeps unverifiable reconciliation timestamps unknown: %o', async (timestamps) => {
    getBillingHealth.mockResolvedValue({ ...health(true), ...timestamps })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.findAll('dd').map(cell => cell.text())).toEqual(Array(2).fill('admin.ops.monitoring.states.Unknown'))
    expect(wrapper.findAll('[data-quality="clear"]')).toHaveLength(0)
  })
  it('refreshes when returning to the tab and releases its clock and request on unmount', async () => {
    getBillingHealth.mockResolvedValue(health(true))
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
    const signal = getBillingHealth.mock.lastCall![0].signal as AbortSignal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    expect(vi.getTimerCount()).toBe(0)
    document.dispatchEvent(new Event('visibilitychange'))
    expect(getBillingHealth).toHaveBeenCalledTimes(2)
  })
  it('shows the scan window, processed count and the scope of the checks', async () => {
    getBillingHealth.mockResolvedValue({ ...health(true), scanned: 23 })
    const wrapper = mount(OpsBillingHealth)
    await flushPromises()
    expect(wrapper.get('[data-testid="billing-coverage"]').text()).toContain('23')
    expect(wrapper.get('[data-testid="billing-coverage"] time').attributes('datetime')).toBe('2026-10-21T01:00:00Z')
    expect(wrapper.text()).toContain('admin.ops.monitoring.billing.coverageHint')
  })
})
