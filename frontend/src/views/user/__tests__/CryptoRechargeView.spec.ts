import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import CryptoRechargeView from '../CryptoRechargeView.vue'
import en from '@/i18n/locales/en/cryptoRecharge'

const mock = vi.hoisted(() => ({
  availability: vi.fn(),
  quote: vi.fn(),
  checkoutOrders: vi.fn(),
  createOrder: vi.fn(),
  refreshUser: vi.fn(),
}))
vi.mock('@/api/cryptoRecharge', () => ({ cryptoRechargeAPI: mock }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { balance: 103.503453 }, refreshUser: mock.refreshUser }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('qrcode', () => ({ default: { toDataURL: vi.fn().mockResolvedValue('data:image/png;base64,AA==') } }))

const clock = new Date('2026-11-30T07:00:00Z')
const at = (offset: number) => new Date(clock.getTime() + offset).toISOString()
const original = {
  id: 'original-quote', amount_cny: '50.00', payable_cny: '50.00', credit: '50.00', pay_usdt: '7.52',
  rate: '6.6510', source: 'CoinGecko', rate_updated_at: at(0), valid_until: at(60000),
}
const order = { ...original, id: 'test-order', status: 'pending', address: 'test-only-deposit-address', created_at: at(0), expires_at: at(4000) }
const available = { accepting_orders: true, rate: original.rate, source: original.source, rate_updated_at: at(0), rate_valid_until: at(60000) }
let wrapper: ReturnType<typeof mount> | undefined

async function start() {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: { cryptoRecharge: en, nav: { myOrders: 'My Orders' } } } })
  wrapper = mount(CryptoRechargeView, { global: { plugins: [i18n], stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } } })
  await flushPromises()
  await vi.advanceTimersByTimeAsync(200)
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.resetAllMocks()
  vi.useFakeTimers()
  vi.setSystemTime(clock)
  vi.spyOn(globalThis.crypto, 'randomUUID').mockReturnValue('11111111-1111-4111-8111-111111111111')
  mock.availability.mockResolvedValue(available)
  mock.quote.mockResolvedValue(original)
  mock.checkoutOrders.mockResolvedValue([])
  mock.createOrder.mockResolvedValue(order)
  mock.refreshUser.mockResolvedValue({ balance: 153.503453 })
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('independent crypto checkout', () => {
  it('shows plain preset amounts and only a dollar prefix while keeping the CNY summary', async () => {
    const view = await start()
    const presets = view.findAll('.crypto-presets button').map(button => button.text())
    expect(presets).toEqual(['10', '20', '50', '100', '200', '500', '1,000', '2,000', '5,000'])
    expect(view.get('.crypto-input-wrap').text()).toBe('$')
    expect(view.get('section[aria-labelledby="crypto-amount-title"] .badge').text()).toBe('CNY')
    expect(view.get('.crypto-summary .crypto-detail-row dd').text()).toBe('¥50.00')
  })

  it('shows current USDT, CNY and source, and asks for new confirmation if the quote changes on submit', async () => {
    mock.createOrder.mockRejectedValueOnce({ status: 409, reason: 'quote_changed' })
    const view = await start()
    expect(view.text()).toContain('7.52 USDT')
    expect(view.text()).toContain('CoinGecko')
    expect(view.text()).toContain('103.503453')
    mock.quote.mockResolvedValue({ ...original, id: 'new-quote', rate: '6.70', pay_usdt: '7.47' })
    await view.get('form').trigger('submit')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()
    expect(view.text()).toContain('7.47 USDT')
    expect(view.text()).toContain('Review the new amount')
    expect(mock.createOrder).toHaveBeenCalledTimes(1)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mock.createOrder.mock.calls[1]?.slice(0, 2)).toEqual(['50.00', 'new-quote'])
  })

  it('uses one request ID across an ambiguous failure and hides instructions at expiry', async () => {
    mock.createOrder.mockRejectedValueOnce({ status: 0 })
    const view = await start()
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.get('button[type="submit"]').text()).toContain('Retry order confirmation')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mock.createOrder.mock.calls[1]?.slice(0, 3)).toEqual(mock.createOrder.mock.calls[0]?.slice(0, 3))
    expect(view.get('.crypto-order').text()).toContain('test-only-deposit-address')
    expect(view.get('.crypto-order').text()).toContain('Locked rate')
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(view.find('.crypto-qr').exists()).toBe(false)
    expect(view.get('.crypto-order').text()).toContain('Do not transfer')
  })

  it('links to order history instead of listing old orders, without blocking a fresh order', async () => {
    mock.checkoutOrders.mockResolvedValue([{ ...order, status: 'needs_review', review_reason: 'outside_order_window', expires_at: at(-1000) }])
    const view = await start()
    expect(view.find('.crypto-history-row').exists()).toBe(false)
    expect(view.get('a[href="/orders?type=chain"]').exists()).toBe(true)
    expect(view.find('.crypto-order').exists()).toBe(false)
    expect(view.find('.crypto-address').exists()).toBe(false)
    expect(view.find('.crypto-qr').exists()).toBe(false)
    expect(view.get('button[type="submit"]').attributes()).not.toHaveProperty('disabled')
  })

  it('can resume the current pending order without creating a new one', async () => {
    mock.checkoutOrders.mockResolvedValue([order])
    const view = await start()
    expect(view.get('button[type="submit"]').attributes()).toHaveProperty('disabled')
    const resume = view.findAll('button').find(button => button.text() === en.refreshOrder)
    expect(resume).toBeDefined()
    await resume!.trigger('click')
    expect(view.get('.crypto-address').text()).toBe(order.address)
    expect(mock.createOrder).not.toHaveBeenCalled()
  })

  it('requotes for the selected network and binds it to order creation', async () => {
    mock.availability.mockResolvedValue({ ...available, networks: ['trc20', 'bep20'] })
    const view = await start()
    const networks = view.get('[role="radiogroup"][aria-labelledby="crypto-network-title"]')
    expect(view.get('#crypto-network-title').text()).toBe(en.chooseNetwork)
    expect(networks.attributes('aria-describedby')).toBe('crypto-network-hint')
    expect(networks.findAll<HTMLInputElement>('input[type="radio"]').map(input => input.element.value)).toEqual(['trc20', 'bep20'])
    expect(networks.get<HTMLInputElement>('input[value="trc20"]').element.checked).toBe(true)
    expect(networks.text()).toContain('BNB Smart Chain (BEP20)')
    expect(networks.text()).toContain('USDT')
    mock.quote.mockResolvedValue({ ...original, id: 'bep-quote', network: 'bep20' })
    mock.createOrder.mockResolvedValue({ ...order, network: 'bep20' })
    await networks.get('input[value="bep20"]').setValue(true)
    expect(view.get('button[type="submit"]').attributes()).toHaveProperty('disabled')
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()
    expect(mock.quote).toHaveBeenLastCalledWith('50.00', expect.any(AbortSignal), 'bep20')
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mock.createOrder).toHaveBeenCalledWith('50.00', 'bep-quote', expect.any(String), expect.any(AbortSignal), 'bep20')
    expect(view.get('.crypto-order').text()).toContain('BNB Smart Chain (BEP20)')
    expect(networks.findAll<HTMLInputElement>('input[type="radio"]').every(input => input.element.disabled)).toBe(true)
  })

  it('preselects the only configured network when TRC20 is not offered', async () => {
    mock.availability.mockResolvedValue({ ...available, networks: ['solana'] })
    mock.quote.mockResolvedValue({ ...original, network: 'solana' })
    const view = await start()
    const choices = view.get('[role="radiogroup"]').findAll<HTMLInputElement>('input[type="radio"]')
    expect(choices.map(input => input.element.value)).toEqual(['solana'])
    expect(choices[0].element.checked).toBe(true)
    expect(mock.quote).toHaveBeenLastCalledWith('50.00', expect.any(AbortSignal), 'solana')
  })

  it('does not flash a checkout before the backend replies', async () => {
    mock.availability.mockReturnValue(new Promise(() => {}))
    const view = await start()
    expect(view.text()).toContain('Checking on-chain recharge availability')
    expect(view.find('form').exists()).toBe(false)
    expect(mock.quote).not.toHaveBeenCalled()
  })

  it.each(['paused', 'pilot_only'])('shows a closed state without quoting when the backend reports %s', async reason => {
    mock.availability.mockResolvedValue({ ...available, networks: ['trc20', 'erc20'], accepting_orders: false, reason })
    const view = await start()
    expect(view.text()).toContain('On-chain recharge is not open to users yet')
    expect(view.find('form').exists()).toBe(false)
    expect(view.find('.crypto-summary').exists()).toBe(false)
    expect(view.get('a[href="/orders?type=chain"]').exists()).toBe(true)
    expect(mock.quote).not.toHaveBeenCalled()
    expect(mock.createOrder).not.toHaveBeenCalled()
  })

  it('can resume an existing unpaid order while new checkout is closed', async () => {
    mock.availability.mockResolvedValue({ ...available, networks: ['trc20'], accepting_orders: false, reason: 'paused' })
    mock.checkoutOrders.mockResolvedValue([order])
    const view = await start()
    expect(view.find('form').exists()).toBe(false)
    const resume = view.findAll('button').find(button => button.text() === en.refreshOrder)
    expect(resume).toBeDefined()
    await resume!.trigger('click')
    expect(view.get('.crypto-address').text()).toBe(order.address)
    expect(mock.createOrder).not.toHaveBeenCalled()
  })

  it('does not show checkout controls after an availability request fails', async () => {
    mock.availability.mockRejectedValue({ reason: 'request_failed' })
    const view = await start()
    expect(view.text()).toContain('On-chain recharge is temporarily unavailable')
    expect(view.find('form').exists()).toBe(false)
    expect(mock.quote).not.toHaveBeenCalled()
  })

  it('shows normal checkout when opened, then removes it when new orders are paused', async () => {
    const closed = { ...available, networks: ['trc20', 'erc20'], accepting_orders: false, reason: 'paused' }
    mock.availability.mockResolvedValue(closed)
    const view = await start()
    expect(view.find('form').exists()).toBe(false)
    mock.availability.mockResolvedValue({ ...available, networks: ['trc20', 'erc20'] })
    await vi.advanceTimersByTimeAsync(15100)
    await flushPromises()
    expect(view.get('button[type="submit"]').attributes()).not.toHaveProperty('disabled')
    expect(view.get('[role="radiogroup"]').findAll('input[type="radio"]')).toHaveLength(2)
    expect(mock.quote).toHaveBeenCalledTimes(1)
    mock.availability.mockResolvedValue(closed)
    await vi.advanceTimersByTimeAsync(15000)
    await flushPromises()
    expect(view.find('form').exists()).toBe(false)
    expect(mock.quote).toHaveBeenCalledTimes(1)
    expect(mock.createOrder).not.toHaveBeenCalled()
  })

  it('preserves an ambiguous request ID across a checkout pause without retrying while closed', async () => {
    mock.createOrder.mockImplementationOnce(async () => {
      mock.availability.mockResolvedValue({ ...available, networks: ['trc20'], accepting_orders: false, reason: 'paused' })
      throw { status: 0 }
    })
    const view = await start()
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(view.find('form').exists()).toBe(false)
    expect(mock.createOrder).toHaveBeenCalledTimes(1)
    mock.availability.mockResolvedValue(available)
    await vi.advanceTimersByTimeAsync(15100)
    await flushPromises()
    expect(view.get('button[type="submit"]').text()).toContain(en.retryOrder)
    await view.get('form').trigger('submit')
    await flushPromises()
    expect(mock.createOrder).toHaveBeenCalledTimes(2)
    expect(mock.createOrder.mock.calls[1]?.slice(0, 3)).toEqual(mock.createOrder.mock.calls[0]?.slice(0, 3))
  })

  it('treats an explicitly empty network list as unavailable', async () => {
    mock.availability.mockResolvedValue({ ...available, networks: [] })
    const view = await start()
    expect(view.text()).toContain(en.checkoutUnavailable)
    expect(view.find('form').exists()).toBe(false)
    expect(mock.quote).not.toHaveBeenCalled()
  })

  it('does not let a user submit a stale rate', async () => {
    const view = await start()
    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()
    expect(view.get('button[type="submit"]').attributes()).toHaveProperty('disabled')
    await view.get('form').trigger('submit')
    expect(mock.createOrder).not.toHaveBeenCalled()
  })
})
