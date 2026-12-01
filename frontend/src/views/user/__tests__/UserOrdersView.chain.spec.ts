import { createMemoryHistory, createRouter } from 'vue-router'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UserOrdersView from '../UserOrdersView.vue'
import Pagination from '@/components/common/Pagination.vue'
import en from '@/i18n/locales/en/cryptoRecharge'
import type { CryptoRechargeOrder } from '@/api/cryptoRecharge'

const mocks = vi.hoisted(() => ({
  settings: { payment_enabled: true, crypto_recharge_enabled: true },
  getMyOrders: vi.fn(), getRefundEligibleProviders: vi.fn(),
  cancelOrder: vi.fn(), requestRefund: vi.fn(),
  list: vi.fn(), detail: vi.fn(), createOrder: vi.fn(), copy: vi.fn(), refreshUser: vi.fn(),
}))
vi.mock('@/api/payment', () => ({ paymentAPI: mocks }))
vi.mock('@/api/cryptoRecharge', () => ({ cryptoRechargeAPI: { history: mocks.list, getOrder: mocks.detail, createOrder: mocks.createOrder } }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ cachedPublicSettings: mocks.settings, showError: vi.fn() }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ refreshUser: mocks.refreshUser }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: mocks.copy }) }))
vi.mock('qrcode', () => ({ default: { toDataURL: async () => 'data:image/png;base64,AA==' } }))
enableAutoUnmount(afterEach)

const clock = new Date('2026-11-30T07:00:00Z')
const at = (offset: number) => new Date(clock.getTime() + offset).toISOString()
const pending: CryptoRechargeOrder = {
  id: '11111111-1111-4111-8111-111111111111', provider: 'coinpayments',
  amount_cny: '50.00', payable_cny: '50.00', pay_usdt: '7.523812', credit: '50.00', rate: '6.65',
  rate_updated_at: at(0), address: 'test-only-deposit-address', status: 'pending', created_at: at(0), expires_at: at(60000),
}
const review: CryptoRechargeOrder = {
  ...pending, id: '22222222-2222-4222-8222-222222222222', status: 'needs_review',
  review_reason: 'outside_order_window', expires_at: at(-1000),
}

async function openOrders(path = '/orders?type=chain') {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/orders', component: UserOrdersView },
    { path: '/crypto-recharge', component: { template: '<div />' } }] })
  await router.push(path)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: { cryptoRecharge: en } }, missingWarn: false, fallbackWarn: false })
  const view = mount(UserOrdersView, { global: {
    plugins: [router, i18n],
    stubs: { AppLayout: { template: '<main><slot /></main>' }, teleport: true },
  } })
  await flushPromises()
  return { view, router }
}

beforeEach(() => {
  vi.resetAllMocks()
  vi.useFakeTimers()
  vi.setSystemTime(clock)
  mocks.settings.payment_enabled = true
  mocks.settings.crypto_recharge_enabled = true
  mocks.getMyOrders.mockResolvedValue({ data: { items: [], total: 0 } })
  mocks.getRefundEligibleProviders.mockResolvedValue({ data: { provider_instance_ids: [] } })
  mocks.list.mockResolvedValue({ items: [pending, review], total: 2, page: 1, pages: 1, page_size: 20 })
  mocks.detail.mockResolvedValue(pending)
  mocks.refreshUser.mockResolvedValue(undefined)
})

afterEach(() => vi.useRealTimers())

describe('on-chain history in My Orders', () => {
  it('switches from regular payment orders to chain history at the same route', async () => {
    const { view, router } = await openOrders('/orders')
    expect(mocks.getMyOrders).toHaveBeenCalledTimes(1)
    expect(mocks.list).not.toHaveBeenCalled()
    const chainLink = view.get('a[href="/orders?type=chain"]')
    await chainLink.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/orders?type=chain')
    expect(mocks.list).toHaveBeenCalledTimes(1)
    expect(view.text()).toContain('7.523812 USDT')
    expect(view.text()).toContain(en.statuses.needs_review)
    expect(view.text()).not.toContain(pending.address)
    expect(mocks.getMyOrders).toHaveBeenCalledTimes(1)
  })

  it('requests later pages and the full total from the server', async () => {
    mocks.list.mockImplementation(async ({ page }: { page: number }) => ({
      items: page === 3 ? [{ ...review, network: 'solana' }] : [pending],
      total: 51, page, pages: 3, page_size: 20,
    }))
    const { view } = await openOrders()
    const controls = view.getComponent(Pagination)
    expect(controls.props('total')).toBe(51)
    controls.vm.$emit('update:page', 3)
    await flushPromises()
    expect(mocks.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 3 }), expect.any(AbortSignal))
    expect(view.text()).toContain('Solana (SPL)')
    expect(view.text()).toContain(en.statuses.needs_review)
    controls.vm.$emit('update:pageSize', 10)
    await flushPromises()
    expect(mocks.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 10 }), expect.any(AbortSignal))
  })

  it('shows owned history even if both checkout switches are off', async () => {
    mocks.settings.payment_enabled = false
    mocks.settings.crypto_recharge_enabled = false
    mocks.detail.mockResolvedValue(review)
    const { view } = await openOrders('/orders')
    expect(mocks.getMyOrders).not.toHaveBeenCalled()
    expect(view.find('a[href="/crypto-recharge"]').exists()).toBe(false)
    const details = view.findAll('button').find(button => button.text() === en.viewDetails)
    expect(details).toBeDefined()
    await details!.trigger('click')
    await flushPromises()
    expect(mocks.detail).toHaveBeenCalledWith(review.id, expect.any(AbortSignal))
    expect(view.get('.crypto-order').text()).toContain(en.reviewHint)
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(mocks.requestRefund).not.toHaveBeenCalled()
  })

  it('polls the resumed order, keeping the transfer amount exact and hiding instructions after expiry', async () => {
    const { view } = await openOrders()
    const resume = view.findAll('button').find(button => button.text() === en.continuePayment)
    expect(resume).toBeDefined()
    await resume!.trigger('click')
    await flushPromises()
    expect(mocks.detail).toHaveBeenCalledWith(pending.id, expect.any(AbortSignal))
    expect(view.get('.crypto-address').text()).toBe(pending.address)
    const copyAmount = view.findAll('button').find(button => button.text() === en.copyAmount)
    await copyAmount!.trigger('click')
    expect(mocks.copy).toHaveBeenCalledWith('7.523812')
    await vi.advanceTimersByTimeAsync(61000)
    await flushPromises()
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(view.find('.crypto-qr').exists()).toBe(false)
    expect(view.get('.crypto-order').text()).toContain(en.lateWarning)
    expect(mocks.detail.mock.calls.length).toBeGreaterThan(1)
    expect(mocks.createOrder).not.toHaveBeenCalled()
    expect(mocks.cancelOrder).not.toHaveBeenCalled()
  })

  it('refreshes the visible balance after a pending order is confirmed as credited', async () => {
    const { view } = await openOrders()
    await view.findAll('button').find(button => button.text() === en.continuePayment)!.trigger('click')
    await flushPromises()
    mocks.detail.mockResolvedValue({ ...pending, status: 'completed', completed_at: at(15000) })
    await vi.advanceTimersByTimeAsync(15000)
    await flushPromises()
    expect(view.get('.crypto-order').text()).toContain(en.completedHint)
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(mocks.refreshUser).toHaveBeenCalledTimes(1)
  })

  it('hides transfer instructions if a later status lookup fails', async () => {
    const { view } = await openOrders()
    await view.findAll('button').find(button => button.text() === en.continuePayment)!.trigger('click')
    await flushPromises()
    expect(view.find('.crypto-address').exists()).toBe(true)
    mocks.detail.mockRejectedValue(new Error('network unavailable'))
    await vi.advanceTimersByTimeAsync(15000)
    await flushPromises()
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(view.get('.crypto-order').text()).toContain(en.progressError)
  })
})
