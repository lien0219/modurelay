import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import PaymentMethodChart from '../PaymentMethodChart.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  Reflect.deleteProperty(document, 'hidden')
})

describe('payment distribution', () => {
  it('preserves provider order, amounts and counts and compares each currency independently', () => {
    const wrapper = mount(PaymentMethodChart, { props: { methods: [
      { type: 'alipay', amount: { USD: 100, EUR: 200 }, count: 3 },
      { type: 'wxpay', amount: { EUR: 400, USD: 25 }, count: 7 },
    ] } })
    const rows = wrapper.findAll('.payment-method-row')
    expect(rows[0].text()).toContain('payment.methods.alipay')
    expect(rows[1].text()).toContain('payment.methods.wxpay')
    expect(rows[0].text()).toContain('(3)')
    expect(rows[1].text()).toContain('(7)')
    expect(rows[0].text()).toContain('€200.00')
    expect(rows[0].text()).toContain('$100.00')
    expect(wrapper.findAll('.payment-method-bar').map(bar => (bar.element as HTMLElement).style.width)).toEqual(['50%', '100%', '100%', '25%'])
  })

  it('shows empty state and keeps zero-only currency bars finite', async () => {
    const wrapper = mount(PaymentMethodChart, { props: { methods: [] } })
    expect(wrapper.text()).toContain('payment.admin.noData')
    await wrapper.setProps({ methods: [{ type: 'stripe', amount: { USD: 0 }, count: 0 }] })
    expect((wrapper.get('.payment-method-bar').element as HTMLElement).style.width).toBe('0%')
    expect(wrapper.text()).not.toContain('NaN')
  })

  it('releases its viewport observer on unmount', () => {
    const observe = vi.fn(), disconnect = vi.fn()
    vi.stubGlobal('IntersectionObserver', class { observe = observe; disconnect = disconnect })
    const wrapper = mount(PaymentMethodChart, { props: { methods: [] } })
    expect(observe).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    expect(disconnect).toHaveBeenCalledTimes(1)
  })

  it('pauses entrance while offscreen or the document is hidden', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    let notify: IntersectionObserverCallback
    vi.stubGlobal('IntersectionObserver', class {
      constructor(callback: IntersectionObserverCallback) { notify = callback }
      observe = vi.fn()
      disconnect = vi.fn()
    })
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    const wrapper = mount(PaymentMethodChart, { props: { methods: [{ type: 'alipay', amount: { USD: 1 }, count: 1 }] } })
    await nextTick()
    expect(wrapper.attributes('data-animate')).toBe('true')
    expect(wrapper.attributes('data-paused')).toBe('true')
    notify!([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    expect(wrapper.attributes('data-paused')).toBe('false')
    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(wrapper.attributes('data-paused')).toBe('true')
  })
})
