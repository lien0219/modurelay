import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import OpsDashboardHeader from '../OpsDashboardHeader.vue'
import type { OpsDashboardOverview, OpsJobHeartbeat } from '@/api/admin/ops'

vi.mock('@/api', () => ({ adminAPI: { groups: { getAll: vi.fn().mockResolvedValue([]) } } }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getRealtimeTrafficSummary: vi.fn().mockResolvedValue({ enabled: true, summary: null }) } }))
vi.mock('@/stores', () => ({ useAdminSettingsStore: () => ({ opsRealtimeMonitoringEnabled: true, setOpsRealtimeMonitoringEnabledLocal: vi.fn() }) }))
vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue')
  const locale = ref('en')
  return {
    ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
    useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => params ? `${key}:${JSON.stringify(params)}` : key, locale })
  }
})

const overview = { tps: { avg: 242.7 } } as OpsDashboardOverview
enableAutoUnmount(afterEach)
function mountHeader(value = overview) {
  return mount(OpsDashboardHeader, {
    props: { overview: value, platform: '', groupId: null, timeRange: '1h', queryMode: 'auto', loading: false, lastUpdated: null },
    global: { stubs: {
      Select: true, HelpTooltip: true, Icon: true,
      BaseDialog: { props: ['show', 'title'], template: '<div v-if="show" role="dialog" :aria-label="title"><slot /></div>' }
    } }
  })
}

describe('OpsDashboardHeader output TPS', () => {

  it('shows per-request P50, slower-tail percentiles and sample count separately from traffic TPS', async () => {
    const wrapper = mountHeader({ ...overview, output_tps: { p5: 2.35, p10: 3.7, p50: 55, avg: 277.75, sample_count: 4 } })
    await flushPromises()
    const card = wrapper.get('[data-testid="output-tps-card"]')
    expect(card.get('[data-testid="output-tps-p50"]').text()).toBe('55.0')
    expect(card.get('[data-testid="output-tps-p5"]').text()).toBe('2.4')
    expect(card.get('[data-testid="output-tps-p10"]').text()).toBe('3.7')
    expect(card.get('[data-testid="output-tps-avg"]').text()).toBe('277.8')
    expect(card.get('[data-testid="output-tps-samples"]').text()).toContain('4')
    expect(card.text()).toContain('tok/s (P50)')
    expect(card.text()).not.toContain('242.7')
    await wrapper.setProps({ fullscreen: true, overview: { ...overview, output_tps: { p5: 0.01, p10: 0.02, p50: 0.04, avg: 0.05, sample_count: 1 } } })
    expect(card.get('[data-testid="output-tps-p50"]').text()).toBe('0.0')
    expect(card.get('[data-testid="output-tps-samples"]').text()).toContain('1')
    wrapper.unmount()
  })

  it.each([undefined, null, { p5: null, p10: null, p50: null, avg: null, sample_count: 0 }])('shows missing output TPS as unavailable, not zero: %s', async (output_tps) => {
    const wrapper = mountHeader({ ...overview, output_tps })
    await flushPromises()
    for (const metric of ['p5', 'p10', 'p50', 'avg']) {
      expect(wrapper.get(`[data-testid="output-tps-${metric}"]`).text()).toBe('—')
    }
    expect(wrapper.get('[data-testid="output-tps-samples"]').text()).toContain(output_tps == null ? '—' : '0')
    wrapper.unmount()
  })

})

describe('OpsDashboardHeader job execution and historical errors', () => {
  const heartbeat: OpsJobHeartbeat = {
    job_name: 'billing_reconciliation', updated_at: '2026-11-07T02:00:00Z',
    last_success_at: '2026-11-07T01:59:00Z', last_error_at: '2026-11-07T09:30:00+08:00',
    last_error: 'historical database timeout', last_result: 'scan completed; integrity unknown',
  }
  function mountJob(value: OpsJobHeartbeat) {
    const wrapper = mountHeader({ ...overview, system_metrics: {}, job_heartbeats: [value] } as OpsDashboardOverview)
    const card = wrapper.get('[data-testid="jobs-card"]')
    return { wrapper, card }
  }

  it('uses actual instants when a newer success follows an error with a different timezone offset', async () => {
    const { wrapper, card } = mountJob(heartbeat)
    await flushPromises()
    expect(card.text()).toContain('admin.ops.ok')
    expect(card.findAll('.font-mono').at(-1)?.text()).toBe('0')
    await card.get('button').trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain('admin.ops.jobExecution.states.success')
    expect(dialog.text()).toContain('admin.ops.jobExecution.historicalError')
    expect(dialog.text()).toContain('historical database timeout')
    expect(dialog.text()).toContain('scan completed; integrity unknown')
    expect(dialog.get('[data-testid="job-error"]').classes()).not.toContain('text-[var(--color-danger)]')
  })

  it.each(['failed', 'timeout'] as const)('warns on a current %s execution', async (execution_state) => {
    const { wrapper, card } = mountJob({ ...heartbeat, execution_state, last_error_at: '2026-11-07T02:00:00Z' } as OpsJobHeartbeat)
    await flushPromises()
    expect(card.text()).not.toContain('admin.ops.ok')
    expect(card.findAll('.font-mono').at(-1)?.text()).toBe('1')
    await card.get('button').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain(`admin.ops.jobExecution.states.${execution_state}`)
  })

  it.each(['running', 'paused', 'skipped'] as const)('keeps %s distinct from an older error', async (execution_state) => {
    const { wrapper, card } = mountJob({ ...heartbeat, execution_state } as OpsJobHeartbeat)
    await flushPromises()
    expect(card.findAll('.font-mono').at(-1)?.text()).toBe('0')
    await card.get('button').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain(`admin.ops.jobExecution.states.${execution_state}`)
  })

  it('does not invent a successful execution for a legacy heartbeat without a valid result timestamp', async () => {
    const { wrapper, card } = mountJob({ job_name: heartbeat.job_name, updated_at: heartbeat.updated_at, last_success_at: 'invalid' })
    await flushPromises()
    expect(card.text()).toContain('admin.ops.noData')
    await card.get('button').trigger('click')
    expect(wrapper.get('[role="dialog"]').text()).toContain('admin.ops.jobExecution.states.unknown')
  })
})
