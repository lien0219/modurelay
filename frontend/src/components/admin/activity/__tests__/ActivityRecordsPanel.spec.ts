import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ActivityAdminRecord, ActivityRechargeEntry } from '@/api/admin/activity'
import Pagination from '@/components/common/Pagination.vue'
import ActivityRecordsPanel from '../ActivityRecordsPanel.vue'

const { listRecords, getRecord, getRecordRecharges } = vi.hoisted(() => ({ listRecords: vi.fn(), getRecord: vi.fn(), getRecordRecharges: vi.fn() }))
vi.mock('@/api/admin/activity', () => ({ default: { listRecords, getRecord, getRecordRecharges } }))
vi.mock('vue-i18n', async importOriginal => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))

const record: ActivityAdminRecord = {
  id: 41, kind: 'lottery', activity_id: 1, activity_slug: 'lottery', activity_title: 'Lottery',
  config_version: 3, user_id: 7, user_email: 'user@example.com', user_name: 'Alice', user_status: 'active',
  reward_amount: '3.27', balance_before: null, balance_after: null, created_at: '2026-11-17T10:20:30Z', request_id: 'request-12345678',
  prize_name: 'Reward', current_balance: '80.12345678', user_total_recharged: '100',
  platform_recharge_count: 2, platform_recharge_amount: '60', redeem_recharge_count: 3, redeem_recharge_amount: '40',
  lottery_granted_draws: 10, lottery_used_draws: 4, lottery_available_draws: 2, lottery_reward_total: '12.34',
  benefit_claim_count: 0, benefit_reward_total: '0', benefit_claim_days: 0,
  platform_recharge_preview: [], redeem_recharge_preview: [],
}
const defaultSort = { sort_by: 'created_at', sort_order: 'desc' }
const platformRecharge: ActivityRechargeEntry = { id: 90, source: 'platform', amount: '8.12345678', credited_at: '2026-11-16T09:00:00Z', payment_type: 'wechat', order_no: 'order-90' }
const redeemRecharge: ActivityRechargeEntry = { id: 91, source: 'redeem', amount: '12.34', credited_at: '2026-11-16T10:00:00Z', payment_type: '', order_no: '' }

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(res => { resolve = res })
  return { promise, resolve }
}

function mountPanel(kind: 'lottery' | 'benefit' = 'lottery', attachTo?: HTMLElement, renderPagination = false) {
  return mount(ActivityRecordsPanel, {
    attachTo,
    props: { kind, activities: [{ id: 1, type: 'recharge_lottery', title: 'Lottery' }, { id: 2, type: 'limited_time_benefit', title: 'Benefit' }] },
    global: { stubs: {
      Icon: true,
      Select: { props: ['modelValue', 'options'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>' },
      Pagination: renderPagination ? false : { props: ['page', 'total', 'pageSize'], emits: ['update:page', 'update:page-size'], template: '<div data-testid="pagination"><button @click="$emit(\'update:page\', 2)">page2</button><button @click="$emit(\'update:page-size\', 50)">size50</button></div>' },
      BaseDialog: { props: ['show', 'title'], emits: ['close'], template: '<div v-if="show" role="dialog"><h3>{{ title }}</h3><button data-testid="close-detail" @click="$emit(\'close\')">close</button><slot /></div>' },
    } },
  })
}

describe('ActivityRecordsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listRecords.mockResolvedValue({ items: [record], total: 30, page: 1, page_size: 20 })
    getRecord.mockResolvedValue(record)
    getRecordRecharges.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10 })
  })

  afterEach(() => {
    delete window.__APP_CONFIG__
    vi.useRealTimers()
  })

  it('renders individual amounts and current statistics without inventing a missing balance snapshot', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(listRecords).toHaveBeenCalledWith({ kind: 'lottery', page: 1, page_size: 20, ...defaultSort })
    expect(wrapper.get('tbody').text()).toContain('user@example.com')
    expect(wrapper.get('tbody').text()).toContain('$3.27')
    expect(wrapper.get('tbody').text()).toContain('$80.12345678')
    expect(wrapper.get('[data-field="balance_after"]').text()).toBe('—')
    expect(wrapper.get('[data-field="lottery_granted_draws"]').text()).toBe('10')
    expect(wrapper.get('[data-field="lottery_available_draws"]').text()).toBe('2')
  })

  it('applies filters on submit, preserves them through pagination and resets page for a size change', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-search"]').setValue(' user@example.com ')
    await wrapper.get('[data-testid="record-min"]').setValue('1.25')
    await wrapper.get('[data-testid="record-start"]').setValue('2026-11-17T09:00')
    expect(listRecords).toHaveBeenCalledTimes(1)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const query = { kind: 'lottery', page: 1, page_size: 20, ...defaultSort, search: 'user@example.com', min_amount: '1.25', start_time: new Date('2026-11-17T09:00').toISOString() }
    expect(listRecords).toHaveBeenLastCalledWith(query)
    await wrapper.get('[data-testid="pagination"] button').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ ...query, page: 2 })
    await wrapper.findAll('[data-testid="pagination"] button')[1].trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ ...query, page: 1, page_size: 50 })
    await wrapper.get('[data-testid="record-reset"]').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 50, ...defaultSort })
    expect((wrapper.get('[data-testid="record-search"]').element as HTMLInputElement).value).toBe('')
  })

  it('rejects reversed amount or date ranges without making a request', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-min"]').setValue('5')
    await wrapper.get('[data-testid="record-max"]').setValue('2')
    await wrapper.get('form').trigger('submit')
    expect(listRecords).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.activities.records.invalidAmount')
    await wrapper.get('[data-testid="record-min"]').setValue('')
    await wrapper.get('[data-testid="record-max"]').setValue('')
    await wrapper.get('[data-testid="record-start"]').setValue('2026-11-18T10:00')
    await wrapper.get('[data-testid="record-end"]').setValue('2026-11-17T10:00')
    await wrapper.get('form').trigger('submit')
    expect(listRecords).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.activities.invalidWindow')
  })

  it.each([
    { configured: [10, 50, 100, 200, 500], expected: [10, 50, 100] },
    { configured: [200, 500, 1000], expected: [10, 20, 50, 100] },
  ])('keeps configured pagination options within the records API limit: $configured', async ({ configured, expected }) => {
    window.__APP_CONFIG__ = { table_page_size_options: configured } as NonNullable<Window['__APP_CONFIG__']>
    const wrapper = mountPanel('lottery', undefined, true)
    await flushPromises()
    const pagination = wrapper.getComponent(Pagination)
    expect(pagination.props('pageSizeOptions')).toEqual(expected)
    const selector = pagination.get('select')
    const selectableSizes = selector.findAll('option').map(option => Number(option.element.value))
    expect(selectableSizes).not.toContain(200)
    expect(selectableSizes).not.toContain(500)
    expect(selectableSizes).not.toContain(1000)
    await selector.setValue('100')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 100, ...defaultSort })
    wrapper.unmount()
  })

  it('does not send out-of-range page sizes emitted by pagination', async () => {
    window.__APP_CONFIG__ = { table_page_size_options: [20, 200, 500] } as NonNullable<Window['__APP_CONFIG__']>
    const wrapper = mountPanel('lottery', undefined, true)
    await flushPromises()
    const pagination = wrapper.getComponent(Pagination)
    for (const value of [0, -1, 101, 200, 500, 1000, 1.5, Number.NaN, Number.POSITIVE_INFINITY]) {
      pagination.vm.$emit('update:pageSize', value)
      await flushPromises()
    }
    expect(listRecords).toHaveBeenCalledTimes(1)
    expect(pagination.props('pageSize')).toBe(20)
    wrapper.unmount()
  })

  it('preserves eight decimal places in amount filters and rejects values above the server limit', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-min"]').setValue('0.12345678')
    await wrapper.get('[data-testid="record-max"]').setValue('1000000000000')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 20, ...defaultSort, min_amount: '0.12345678', max_amount: '1000000000000' })
    await wrapper.get('[data-testid="record-max"]').setValue('1000000000000.00000001')
    await wrapper.get('form').trigger('submit')
    expect(listRecords).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.activities.records.invalidAmount')
    await wrapper.get('[data-testid="record-min"]').setValue('999999999999.00000002')
    await wrapper.get('[data-testid="record-max"]').setValue('999999999999.00000001')
    await wrapper.get('form').trigger('submit')
    expect(listRecords).toHaveBeenCalledTimes(2)
  })

  it('uses a fresh detail read and includes identifiers and historical snapshot availability', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-detail-41"]').trigger('click')
    await flushPromises()
    expect(getRecord).toHaveBeenCalledWith('lottery', 41)
    expect(wrapper.get('[role="dialog"]').text()).toContain('request-12345678')
    expect(wrapper.get('[role="dialog"]').text()).toContain('admin.activities.records.snapshotUnavailable')
    await wrapper.get('[data-testid="close-detail"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('focuses the detail trigger before opening so the dialog can restore focus across browsers', async () => {
    const wrapper = mountPanel('lottery', document.body)
    await flushPromises()
    const trigger = wrapper.get('[data-testid="record-detail-41"]')
    expect(document.activeElement).not.toBe(trigger.element)
    await trigger.trigger('click')
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })

  it('ignores an old list response after switching record kind', async () => {
    const old = deferred<{ items: ActivityAdminRecord[]; total: number; page: number; page_size: number }>()
    listRecords.mockReturnValueOnce(old.promise)
    const wrapper = mountPanel()
    listRecords.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    await wrapper.setProps({ kind: 'benefit' })
    await flushPromises()
    old.resolve({ items: [record], total: 30, page: 1, page_size: 20 })
    await flushPromises()
    expect(wrapper.text()).not.toContain('user@example.com')
  })

  it('shows read failures and allows retry without claiming an empty success', async () => {
    listRecords.mockRejectedValueOnce(new Error('Offline'))
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.activities.records.loadFailed')
    await wrapper.get('[data-testid="record-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.get('tbody').text()).toContain('user@example.com')
  })

  it('discards a detail response after closing and keeps a failed detail read retryable', async () => {
    const pending = deferred<ActivityAdminRecord>()
    getRecord.mockReturnValueOnce(pending.promise)
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-detail-41"]').trigger('click')
    await wrapper.get('[data-testid="close-detail"]').trigger('click')
    pending.resolve(record)
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    getRecord.mockRejectedValueOnce(new Error('Offline'))
    await wrapper.get('[data-testid="record-detail-41"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"] [role="alert"]').text()).toContain('admin.activities.records.detailFailed')
    await wrapper.get('[role="dialog"] [role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"]').text()).toContain('request-12345678')
    expect(wrapper.find('[role="dialog"] [role="alert"]').exists()).toBe(false)
  })

  it('shows claim counts, distinct days and individual red packet amounts', async () => {
    const benefit: ActivityAdminRecord = { ...record, kind: 'benefit', benefit_claim_count: 5, benefit_claim_days: 4, benefit_reward_total: '21.50', claim_day: '2026-11-17' }
    listRecords.mockResolvedValue({ items: [benefit], total: 1, page: 1, page_size: 20 })
    const wrapper = mountPanel('benefit')
    await flushPromises()
    expect(wrapper.get('[data-field="benefit_claim_count"]').text()).toBe('5')
    expect(wrapper.get('[data-field="benefit_claim_days"]').text()).toBe('4')
    expect(wrapper.get('[data-field="benefit_reward_total"]').text()).toBe('$21.50')
    expect(wrapper.get('[data-field="claim_day"]').text()).toBe('2026-11-17')
    expect(wrapper.find('[data-field="lottery_used_draws"]').exists()).toBe(false)
  })

  it('shows exact before balances, real names and both sources of individual credited amounts', async () => {
    listRecords.mockResolvedValue({ items: [{ ...record, balance_before: '76.85345678', balance_after: '80.12345678', platform_recharge_preview: [platformRecharge], redeem_recharge_preview: [redeemRecharge] }], total: 1 })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('.records-user strong').text()).toBe('Alice')
    expect(wrapper.get('[data-field="balance_before"]').text()).toBe('$76.85345678')
    expect(wrapper.get('[data-field="platform_recharge_preview"]').text()).toContain('$8.12345678')
    expect(wrapper.get('[data-field="redeem_recharge_preview"]').text()).toContain('$12.34')
    await wrapper.get('[data-testid="record-recharges-redeem-41"]').trigger('click')
    await flushPromises()
    expect(getRecordRecharges).toHaveBeenLastCalledWith('lottery', 41, { source: 'redeem', page: 1, page_size: 10 })
    expect(wrapper.get('[data-testid="record-recharge-tab-redeem"]').attributes('aria-selected')).toBe('true')
  })

  it('uses a valid name fallback while leaving missing historical balances unrecorded', async () => {
    listRecords.mockResolvedValue({ items: [{ ...record, user_name: '  ' }], total: 1 })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('.records-user strong').text()).toBe('user')
    expect(wrapper.get('[data-field="balance_before"]').text()).toBe('—')
  })

  it('replaces the activity selector with practical source, status, result and precise cumulative filters', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[data-testid="record-activity"]').exists()).toBe(false)
    await wrapper.get('[data-testid="record-recharge-source"]').setValue('both')
    await wrapper.get('[data-testid="record-user-status"]').setValue('disabled')
    await wrapper.get('[data-testid="record-reward-result"]').setValue('won')
    await wrapper.get('[data-testid="record-advanced-toggle"]').trigger('click')
    expect(wrapper.get('[data-testid="record-advanced-toggle"]').attributes('aria-expanded')).toBe('true')
    await wrapper.get('[data-testid="record-total-min"]').setValue('123.12345678')
    await wrapper.get('[data-testid="record-total-max"]').setValue('900')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 20, ...defaultSort, recharge_source: 'both', user_status: 'disabled', reward_result: 'won', min_total_recharged: '123.12345678', max_total_recharged: '900' })
    await wrapper.setProps({ kind: 'benefit' })
    await flushPromises()
    expect(wrapper.find('[data-testid="record-reward-result"]').exists()).toBe(false)
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'benefit', page: 1, page_size: 20, ...defaultSort })
  })

  it('rejects reversed cumulative recharge ranges without losing decimal precision', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-total-min"]').setValue('999999999999.00000002')
    await wrapper.get('[data-testid="record-total-max"]').setValue('999999999999.00000001')
    await wrapper.get('form').trigger('submit')
    expect(listRecords).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.activities.records.invalidAmount')
  })

  it('keeps the precise current instant in quick date ranges so the latest minute is included', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-11-17T12:34:56.789Z'))
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('.records-preset').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 20, ...defaultSort, start_time: '2026-11-16T12:34:56.789Z', end_time: '2026-11-17T12:34:56.789Z' })
    expect(wrapper.get('.records-preset').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="record-end"]').setValue('2026-11-17T23:00')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(listRecords.mock.lastCall?.[0].end_time).toBe(new Date('2026-11-17T23:00').toISOString())
    expect(wrapper.get('.records-preset').attributes('aria-pressed')).toBe('false')
  })

  it('sorts on the server with accessible headers and retains the order through paging and refresh', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('[data-testid="record-sort-created_at"]').element.closest('th')?.getAttribute('aria-sort')).toBe('descending')
    await wrapper.get('[data-testid="record-sort-reward_amount"]').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 20, sort_by: 'reward_amount', sort_order: 'desc' })
    await wrapper.get('[data-testid="record-sort-reward_amount"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="record-sort-reward_amount"]').element.closest('th')?.getAttribute('aria-sort')).toBe('ascending')
    await wrapper.get('[data-testid="pagination"] button').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 2, page_size: 20, sort_by: 'reward_amount', sort_order: 'asc' })
    await wrapper.get('.records-heading button').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 2, page_size: 20, sort_by: 'reward_amount', sort_order: 'asc' })
    await wrapper.setProps({ kind: 'benefit' })
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'benefit', page: 1, page_size: 20, ...defaultSort })
  })

  it('paginates recharge history independently and resets its page when switching source', async () => {
    getRecordRecharges.mockResolvedValue({ items: [platformRecharge], total: 24, page: 1, page_size: 10 })
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-detail-41"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="record-recharge-history"]').text()).toContain('$8.12345678')
    expect(wrapper.get('[data-testid="record-recharge-history"]').text()).toContain('order-90')
    await wrapper.get('[data-testid="record-recharge-pagination"] button').trigger('click')
    await flushPromises()
    expect(getRecordRecharges).toHaveBeenLastCalledWith('lottery', 41, { source: 'platform', page: 2, page_size: 10 })
    expect(listRecords).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-testid="record-recharge-tab-redeem"]').trigger('click')
    await flushPromises()
    expect(getRecordRecharges).toHaveBeenLastCalledWith('lottery', 41, { source: 'redeem', page: 1, page_size: 10 })
  })

  it('ignores stale recharge responses and exposes retryable history errors', async () => {
    const pending = deferred<{ items: ActivityRechargeEntry[]; total: number; page: number; page_size: number }>()
    getRecordRecharges.mockReturnValueOnce(pending.promise)
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="record-detail-41"]').trigger('click')
    await flushPromises()
    getRecordRecharges.mockRejectedValueOnce(new Error('Offline'))
    await wrapper.get('[data-testid="record-recharge-tab-redeem"]').trigger('click')
    await flushPromises()
    pending.resolve({ items: [platformRecharge], total: 1, page: 1, page_size: 10 })
    await flushPromises()
    expect(wrapper.get('[data-testid="record-recharge-error"]').text()).toContain('admin.activities.records.rechargeFailed')
    expect(wrapper.get('[data-testid="record-recharge-history"]').text()).not.toContain('order-90')
    getRecordRecharges.mockResolvedValue({ items: [redeemRecharge], total: 1, page: 1, page_size: 10 })
    await wrapper.get('[data-testid="record-recharge-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="record-recharge-history"]').text()).toContain('$12.34')
    expect(wrapper.find('[data-testid="record-recharge-error"]').exists()).toBe(false)
  })
})
