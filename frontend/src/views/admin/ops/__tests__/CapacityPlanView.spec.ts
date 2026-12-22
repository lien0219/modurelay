import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import CapacityPlanView from '../CapacityPlanView.vue'
import { examples, parseScenarios } from '../capacityScenarios'
import Select from '@/components/common/Select.vue'
import enOps from '@/i18n/locales/en/admin/ops'
import zhOps from '@/i18n/locales/zh/admin/ops'

const { context, calculate, copy, auth } = vi.hoisted(() => ({ context: vi.fn(), calculate: vi.fn(), copy: vi.fn(), auth: { user: { id: 7 } } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/admin/ops', () => ({ capacityPlanAPI: { context, calculate } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
enableAutoUnmount(afterEach)
const live = {
  cluster: true, elastic: true, replicas: 1, instance: 4800, burst: 2400, burst_user: 2200,
  ordinary_user: 1000, site: 168000, writer_per_replica: 82, body_mib: 1024, dispatch_max: 0,
  dispatch_wait_ms: 800, queue_budget_ms: 1000, dispatch_window: 512, dispatch_ceiling: 512, admission_pool: 8, dispatch_timeouts: 78,
  journal: 5200, user_journal: 2200, postgresql: { used: 55, limit: 100 }, redis: null, sample_at: '2026-12-22T10:00:00Z'
}
const plan = {
  required_total_per_replica: 4800, burst_user_slots_per_replica: 2200,
  required_ordinary_per_replica: 2600, required_hot_per_replica: 2200, minimum_replicas: 1, maximum_replicas: 1, dispatch_wait_ms: 800, queue_budget_ms: 1000,
  ordinary_slots_per_replica: 2600, burst_slots_per_replica: 2200, site_grant_required_including_surge: 4800,
  writer_client_ceiling_including_surge: 82, ordinary_slots_after_loss: 2600, single_hot_user_slots_after_loss: 2200,
  single_hot_user_handoff_ceiling_after_loss: 2200, minimum_journal_max_in_flight_per_replica: 4800,
  minimum_journal_max_in_flight_per_user: 2200
}
function render(locale = 'zh') {
  const i18n = createI18n({ legacy: false, locale, messages: { zh: { admin: zhOps }, en: { admin: enOps } } })
  return mount(CapacityPlanView, { global: { plugins: [i18n], stubs: {
    BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' }
  } } })
}
beforeEach(() => {
  localStorage.clear()
  auth.user.id = 7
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
    await page.get('[data-testid=auto-split]').trigger('click')
    await page.get('#plan-total').setValue('4800')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(calculate.mock.calls[0][0]).toMatchObject({ total: 4800, hot: 2200, replicas: 1, loss: 0, writer_budget: 97 })
    await page.get('[data-testid="copy-plan"]').trigger('click')
    expect(copy.mock.calls[0][0]).toContain('GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT=2200')
    expect(copy.mock.calls[0][0]).not.toContain('PASSWORD')
    expect(page.get('[data-testid=current-lanes]').text()).toContain('缺口 200')
    await page.get('#plan-hot').setValue('4801')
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
  it('preserves live lanes for a pure hot-user target and reproduces the same waits', async () => {
    const page = render()
    await flushPromises()
    expect(page.text()).toContain('512 / 512')
    expect(page.text()).toContain('800 / 1,000 ms')
    await page.get('[data-testid=custom]').trigger('click')
    expect(page.get<HTMLInputElement>('#plan-hot').element.value).toBe('')
    for (const [key, value] of Object.entries({ total: '2000', hot: '2000', hot_quota: '2200', writer_budget: '97', tested_per_replica: '2000' })) {
      await page.get(`#plan-${key}`).setValue(value)
    }
    calculate.mockResolvedValueOnce({ issues: [], plan: { ...plan, required_total_per_replica: 2000, required_ordinary_per_replica: 0,
      required_hot_per_replica: 2000, burst_slots_per_replica: 2400, ordinary_slots_per_replica: 2400 } })
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(calculate.mock.calls[0][0]).toMatchObject({ total: 2000, hot: 2000, burst: 2400, burst_user: 2200, dispatch_wait_ms: 800, queue_budget_ms: 1000 })
    expect(page.text()).toContain('规划预算通过')
    const draft = page.get('pre').text()
    expect(draft).toContain('GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT=2400')
    expect(draft).toContain('GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT=2200')
    expect(draft).toContain('GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS=800')
    expect(page.findAll('pre')[1].text()).toContain('-tested-per-replica 2000')
  })
  it('validates manual partitions, flags conflicting budgets and blocks configuration export', async () => {
    const page = render()
    await flushPromises()
    await page.get('#plan-writer_budget').setValue('97')
    await page.get('#plan-burst_user').setValue('2401')
    await page.get('form').trigger('submit')
    expect(page.get('#plan-burst_user').attributes('aria-invalid')).toBe('true')
    expect(calculate).not.toHaveBeenCalled()
    await page.get('#plan-burst_user').setValue('2200')
    await page.get('#plan-dispatch_wait_ms').setValue('1000')
    calculate.mockResolvedValueOnce({ issues: [], plan: { ...plan, dispatch_wait_ms: 1000 } })
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.text()).toContain('前置等待可耗尽累计预算')
    expect(page.find('[data-testid=copy-plan]').exists()).toBe(false)
    await page.get('#plan-dispatch_wait_ms').setValue('800')
    await page.get('#plan-hot_quota').setValue('1800')
    await page.get('#plan-tested_per_replica').setValue('2000')
    calculate.mockResolvedValueOnce({ issues: ['quota', 'tested'], plan: { ...plan, minimum_replicas: 3 } })
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(page.text()).toContain('热点全局授权不足')
    expect(page.text()).toContain('单机需求超过')
    expect(page.text()).toContain('现有预算容纳不了')
    expect(page.find('[data-testid=copy-plan]').exists()).toBe(false)
  })
  it('saves, reloads, updates and deletes named plans per admin without saving live data', async () => {
    const storage = 'modurelay:ops:capacity:v1:7'
    const page = render()
    await flushPromises()
    await page.get('#plan-writer_budget').setValue('97')
    await page.get('[data-testid=save-scenario]').trigger('click')
    await page.get('#scenario-name').setValue('  WAN  ')
    await page.get('[data-testid=confirm-scenario]').trigger('click')
    expect(JSON.parse(localStorage.getItem(storage)!)[0]).toMatchObject({ name: 'WAN', input: { burst: 2400, dispatch_wait_ms: 800 } })
    expect(localStorage.getItem(storage)).not.toContain('dispatch_timeouts')
    const reloaded = render()
    await flushPromises()
    reloaded.getComponent(Select).vm.$emit('update:modelValue', 'WAN')
    await flushPromises()
    expect(reloaded.get<HTMLInputElement>('#plan-writer_budget').element.value).toBe('97')
    await reloaded.get('#plan-loss').setValue('0')
    await reloaded.get('#plan-dispatch_wait_ms').setValue('950')
    await reloaded.get('[data-testid=save-scenario]').trigger('click')
    await reloaded.get('[data-testid=confirm-scenario]').trigger('click')
    expect(parseScenarios(localStorage.getItem(storage))[0].input.dispatch_wait_ms).toBe(950)
    auth.user.id = 8
    const peer = render()
    await flushPromises()
    expect(peer.findComponent(Select).exists()).toBe(false)
    auth.user.id = 7
    await reloaded.get('[data-testid=remove-scenario]').trigger('click')
    await reloaded.get('[data-testid=confirm-scenario]').trigger('click')
    expect(parseScenarios(localStorage.getItem(storage))).toHaveLength(0)
    expect(calculate).not.toHaveBeenCalled()
  })
  it('rejects malformed storage without breaking calculation or copying extraneous keys', async () => {
    const extra = parseScenarios(JSON.stringify([{ name: 'one', input: { ...examples.single, unexpected: 5 } }]))
    expect(extra[0].input).not.toHaveProperty('unexpected')
    localStorage.setItem('modurelay:ops:capacity:v1:7', JSON.stringify([{ name: 'bad', input: { ...examples.single, total: 'not a number' } }]))
    const page = render()
    await flushPromises()
    expect(page.get('[data-testid=save-scenario]').attributes('disabled')).toBeDefined()
    await page.get('[data-testid=single]').trigger('click')
    await page.get('form').trigger('submit')
    await flushPromises()
    expect(calculate).toHaveBeenCalledOnce()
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
