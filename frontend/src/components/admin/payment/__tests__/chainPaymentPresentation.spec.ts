import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Line } from 'vue-chartjs'
import AdminPaymentDashboardView from '@/views/admin/orders/AdminPaymentDashboardView.vue'
import type { ChainDashboard } from '@/api/admin/chainRecharge'
import en from '@/i18n/locales/en/cryptoRecharge'
import AdminChainOrders from '../AdminChainOrders.vue'

const mock = vi.hoisted(() => ({ chainReport: vi.fn(), onlineReport: vi.fn(), history: vi.fn() }))
vi.mock('@/api/admin/chainRecharge', () => ({ chainRechargeAdminAPI: { dashboard: mock.chainReport, history: mock.history } }))
vi.mock('@/api/admin/payment', () => {
  const api = { getDashboard: mock.onlineReport }
  return { adminPaymentAPI: api, default: api }
})
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: { payment_enabled: true }, showError: vi.fn() }) }))
vi.mock('vue-chartjs', () => ({ Line: { name: 'Line', props: ['data'], template: '<canvas />' } }))
enableAutoUnmount(afterEach)
afterEach(() => vi.useRealTimers())

const zero = { orders: 0, received_usdt: '0', merchant_net_usdt: '0', credited_usd: '0.00' }
const emptyChainReport: ChainDashboard = {
  today: zero, period: zero, networks: [], top_users: [],
  daily: [{ ...zero, date: '2026-11-30' }, { ...zero, date: '2026-12-01' }],
}

async function openAt(path: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/admin/orders/dashboard', component: AdminPaymentDashboardView },
    { path: '/admin/orders', component: AdminChainOrders },
  ] })
  await router.push(path)
  const i18n = createI18n({ legacy: false, locale: 'en', missingWarn: false, fallbackWarn: false, messages: {
    en: {
      cryptoRecharge: en,
      nav: { paymentDashboard: 'Payment overview' },
      common: { refresh: 'Refresh', search: 'Search' },
      payment: { orders: { status: 'Status' }, admin: { daySuffix: 'd', overviewPeriod: 'Reporting period', orderCount: 'Orders', noData: 'No data', allStatuses: 'All statuses' } },
    },
  } })
  return { router, global: { plugins: [router, i18n], stubs: {
    AppLayout: { template: '<main><slot /></main>' }, TotpStepUpDialog: true, teleport: true,
  } } }
}

beforeEach(() => {
  vi.resetAllMocks()
  mock.chainReport.mockResolvedValue(emptyChainReport)
  mock.onlineReport.mockResolvedValue({ data: { today_amount: {}, total_amount: {}, avg_amount: {}, today_count: 0, total_count: 0, daily_series: [], payment_methods: [], top_users: {} } })
  mock.history.mockResolvedValue({ items: [], total: 0, page: 1, pages: 1, page_size: 20 })
})

describe('shared payment overview presentation', () => {
  it('keeps the chain period and shortcuts in the title row and charts the returned zero-valued days', async () => {
    const { global } = await openAt('/admin/orders/dashboard?type=chain')
    const view = mount(AdminPaymentDashboardView, { global })
    await flushPromises()

    const heading = view.get('.console-data-heading')
    expect(heading.get('button[aria-pressed="true"]').text()).toBe('30d')
    expect(heading.get('button[aria-label="Refresh"]').exists()).toBe(true)
    expect(heading.get('a[href="/admin/orders?type=chain"]').text()).toBe(en.admin.orderRecords)
    const chart = view.getComponent(Line).props('data')
    expect(chart.labels).toEqual(['2026-11-30', '2026-12-01'])
    expect(chart.datasets.map(({ data }: { data: number[] }) => data)).toEqual([[0, 0], [0, 0]])
    expect(mock.onlineReport).not.toHaveBeenCalled()
  })

  it('keeps the period and refresh requests bound to the selected payment tab', async () => {
    const { router, global } = await openAt('/admin/orders/dashboard?type=chain')
    const view = mount(AdminPaymentDashboardView, { global })
    await flushPromises()

    const chainPeriod = view.get('.console-data-heading').findAll('button').find(button => button.text() === '7d')!
    await chainPeriod.trigger('click')
    await flushPromises()
    expect(mock.chainReport).toHaveBeenLastCalledWith(7, expect.any(AbortSignal))
    await view.get('.console-data-heading button[aria-label="Refresh"]').trigger('click')
    await flushPromises()
    expect(mock.chainReport).toHaveBeenCalledTimes(3)
    expect(mock.chainReport).toHaveBeenLastCalledWith(7, expect.any(AbortSignal))

    await router.push('/admin/orders/dashboard')
    await flushPromises()
    expect(mock.onlineReport).toHaveBeenCalledWith(30)
    expect(mock.chainReport).toHaveBeenCalledTimes(3)
  })
})

describe('compact chain order filters', () => {
  it('keeps accessible filters and searches after typing without a submit button', async () => {
    const { global } = await openAt('/admin/orders?type=chain')
    const view = mount(AdminChainOrders, { global })
    await flushPromises()
    expect(view.get('#admin-chain-status').attributes('aria-label')).toBe('Status')
    expect(view.get('#admin-chain-network').attributes('aria-label')).toBe(en.chooseNetwork)
    expect(view.get('#admin-chain-provider').attributes('aria-label')).toBe(en.collection)
    expect(view.get('#admin-chain-status').text()).toBe('All statuses')

    vi.useFakeTimers()
    const input = view.get('#admin-chain-order-search')
    await input.setValue('operator')
    await vi.advanceTimersByTimeAsync(200)
    await input.setValue('  operator@example.test  ')
    await vi.advanceTimersByTimeAsync(299)
    expect(mock.history).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(mock.history).toHaveBeenCalledTimes(2)
    expect(mock.history).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, q: 'operator@example.test' }), expect.any(AbortSignal))
    expect(view.find('form button[type="submit"]').exists()).toBe(false)

    await input.setValue('')
    await vi.advanceTimersByTimeAsync(300)
    expect(mock.history).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, q: undefined }), expect.any(AbortSignal))
  })

  it('submits immediately on Enter without repeating the pending search', async () => {
    const { global } = await openAt('/admin/orders?type=chain')
    const view = mount(AdminChainOrders, { global })
    await flushPromises()
    vi.useFakeTimers()
    await view.get('#admin-chain-order-search').setValue('coinpayments')
    await view.get('form').trigger('submit')
    expect(mock.history).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'coinpayments' }), expect.any(AbortSignal))
    await vi.advanceTimersByTimeAsync(300)
    expect(mock.history).toHaveBeenCalledTimes(2)
  })
})
