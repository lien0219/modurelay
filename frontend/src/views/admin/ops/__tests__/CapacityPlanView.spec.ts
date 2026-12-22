import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import CapacityPlanView from '../CapacityPlanView.vue'
import enOps from '@/i18n/locales/en/admin/ops'
import zhOps from '@/i18n/locales/zh/admin/ops'

const { context, calculate, copy } = vi.hoisted(() => ({ context: vi.fn(), calculate: vi.fn(), copy: vi.fn() }))
vi.mock('@/api/admin/ops', () => ({ capacityPlanAPI: { context, calculate } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
enableAutoUnmount(afterEach)
const live = {
  cluster: true, elastic: true, replicas: 1, instance: 4800, burst: 2400, burst_user: 2200,
  ordinary_user: 1000, site: 168000, writer_per_replica: 82, body_mib: 1024, dispatch_max: 0,
  journal: 5200, user_journal: 2200, postgresql: { used: 55, limit: 100 }, redis: null, sample_at: '2026-12-22T10:00:00Z'
}
const plan = {
  ordinary_slots_per_replica: 2600, burst_slots_per_replica: 2200, site_grant_required_including_surge: 4800,
  writer_client_ceiling_including_surge: 82, ordinary_slots_after_loss: 2600, single_hot_user_slots_after_loss: 2200,
  single_hot_user_handoff_ceiling_after_loss: 2200, minimum_journal_max_in_flight_per_replica: 4800,
  minimum_journal_max_in_flight_per_user: 2200
}
function render(locale = 'zh') {
  const i18n = createI18n({ legacy: false, locale, messages: { zh: { admin: zhOps }, en: { admin: enOps } } })
  return mount(CapacityPlanView, { global: { plugins: [i18n] } })
}
beforeEach(() => {
  vi.resetAllMocks()
  context.mockResolvedValue(live)
  calculate.mockResolvedValue({ plan, issues: [] })
  copy.mockResolvedValue(true)
})

describe('cluster capacity planning', () => {
  it('loads real settings without treating max_connections as an approved budget', async () => {
    const page = render()
    await flushPromises()
    expect(page.text()).toContain('集群容量规划')
    expect(page.text()).toContain('55 / 100')
    expect(page.get<HTMLInputElement>('#plan-writer_per_replica').element.value).toBe('82')
    expect(page.get<HTMLInputElement>('#plan-writer_budget').element.value).toBe('')
    expect(calculate).not.toHaveBeenCalled()
    await page.get('#plan-writer_budget').setValue('97')
    await page.get('#plan-total').setValue('4800')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(calculate.mock.calls[0][0]).toMatchObject({ total: 4800, hot: 2200, replicas: 1, loss: 0, writer_budget: 97 })
    await page.get('[data-testid="copy-plan"]').trigger('click')
    expect(copy.mock.calls[0][0]).toContain('GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT=2200')
    expect(copy.mock.calls[0][0]).not.toContain('PASSWORD')
    await page.get('#plan-hot').setValue('4800')
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
    await page.get('form').trigger('submit')
    expect(calculate).toHaveBeenCalledTimes(1)
    expect(page.find('[aria-invalid="true"]').exists()).toBe(true)
  })
  it('keeps the scenarios available without monitoring samples and blocks copying an inadequate plan', async () => {
    context.mockRejectedValueOnce(new Error('unavailable'))
    calculate.mockResolvedValue({ issues: ['site', 'writer'], plan: { ...plan, site_grant_required_including_surge: 489600, writer_client_ceiling_including_surge: 8364 } })
    const page = render('en')
    await flushPromises()
    await page.get('[data-testid="long-term"]').trigger('click')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.text()).toContain('321,600')
    expect(page.text()).toContain('8,267')
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
    expect(page.text()).not.toContain('admin.ops.')
  })
  it('keeps manual inputs on refresh but invalidates the previous configuration', async () => {
    const page = render()
    await flushPromises()
    await page.get('#plan-writer_budget').setValue('89')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.get('[data-testid="copy-plan"]').exists()).toBe(true)
    context.mockResolvedValueOnce({ ...live, replicas: 4, journal: 6200 })
    await page.get('header button').trigger('click')
    await flushPromises()
    expect(page.get<HTMLInputElement>('#plan-writer_budget').element.value).toBe('89')
    expect(page.get<HTMLInputElement>('#plan-replicas').element.value).toBe('1')
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
    await page.get('form').trigger('submit')
    await flushPromises()
    await page.get('[data-testid="copy-plan"]').trigger('click')
    expect(copy.mock.calls[0][0]).toContain('BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT=6200')
    await page.get('.text-action').trigger('click')
    expect(page.get<HTMLInputElement>('#plan-replicas').element.value).toBe('4')
  })
  it('does not invent live targets or generate a draft for non-elastic deployments', async () => {
    context.mockResolvedValueOnce({ ...live, elastic: false, replicas: null })
    const page = render('en')
    await flushPromises()
    for (const key of ['hot', 'total', 'replicas']) {
      expect(page.get<HTMLInputElement>(`#plan-${key}`).element.value).toBe('')
    }
    await page.get('[data-testid="single"]').trigger('click')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.text()).toContain('Simulation only')
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
    expect(page.get('pre').text()).toContain('-ordinary-user 1000')
  })
  it('hides partial allocations on lane failure and supports retry after a request error', async () => {
    calculate.mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce({ issues: ['lanes'], plan })
    const page = render('en')
    await flushPromises()
    await page.get('[data-testid="single"]').trigger('click')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.get('[role="alert"]').text()).toContain('Could not calculate')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.get('[role="alert"]').text()).toContain('Surviving replicas')
    expect(page.find('table').exists()).toBe(false)
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
  })
  it('discards a stale result after editing the inputs', async () => {
    let finish!: (value: unknown) => void
    calculate.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const page = render()
    await flushPromises()
    await page.get('#plan-writer_budget').setValue('97')
    await page.get('form').trigger('submit')
    await page.get('#plan-replicas').setValue('10')
    finish({ plan, issues: [] })
    await flushPromises()
    expect(page.find('[data-testid="copy-plan"]').exists()).toBe(false)
    expect(calculate.mock.calls[0][1].aborted).toBe(true)
  })
})
