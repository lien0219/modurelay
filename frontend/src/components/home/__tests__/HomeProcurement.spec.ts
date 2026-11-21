import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeProcurement from '../HomeProcurement.vue'

const wrappers: VueWrapper[] = []
let callback: IntersectionObserverCallback | undefined
let reduced: boolean

function render(props: { locale?: 'zh' | 'en' } = {}) {
  const wrapper = mount(HomeProcurement, {
    props: { locale: 'zh', ...props }
  })
  wrappers.push(wrapper)
  return wrapper
}

beforeEach(() => {
  vi.useFakeTimers()
  reduced = false
  callback = undefined
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    get matches() { return reduced },
    addEventListener: vi.fn(), removeEventListener: vi.fn()
  })))
  vi.stubGlobal('IntersectionObserver', class {
    constructor(next: IntersectionObserverCallback) { callback = next }
    observe = vi.fn()
    disconnect = vi.fn()
  })
})

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeProcurement', () => {
  it('shows all three business workflows without inventing payment or availability promises', () => {
    const wrapper = render()
    expect(wrapper.findAll('[data-procurement-option]').map(option => option.find('strong').text())).toEqual([
      '企业对公', '链上结算', '多渠道对接'
    ])
    expect(wrapper.text()).not.toMatch(/自动到账|立即支付|钱包地址|SLA|全球第一|99.99/)
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.find('canvas').exists()).toBe(false)
    expect(wrapper.findAll('a')).toHaveLength(0)
    expect(wrapper.find('.procurement-benefits').exists()).toBe(false)
    expect(wrapper.find('.procurement-actions').exists()).toBe(false)
    expect(wrapper.find('.procurement-demo-note').exists()).toBe(false)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('corporate')
    expect(wrapper.findAll('[data-procurement-stage-icon]').map(icon => icon.attributes('data-icon'))).toEqual([
      'server', 'creditCard', 'shield'
    ])
  })

  it('selects the matching flow manually and cycles automatically only in view', async () => {
    const wrapper = render()
    const options = wrapper.findAll('[data-procurement-option]')
    await options[1].trigger('click')
    expect(options[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('onchain')
    expect(wrapper.get('[data-procurement-scene]').text()).toContain('结算网络')
    expect(wrapper.findAll('[data-procurement-stage-icon]').map(icon => icon.attributes('data-icon'))).toEqual([
      'link', 'check', 'swap'
    ])
    callback?.([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    await vi.advanceTimersByTimeAsync(5200)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('channels')
    callback?.([{ isIntersecting: false }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    await vi.advanceTimersByTimeAsync(10400)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('channels')
  })

  it('keeps business workflow switching in place without shortcut links', async () => {
    const wrapper = render()
    const options = wrapper.findAll('[data-procurement-option]')
    await options[1].trigger('click')
    expect(options[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('onchain')
    expect(wrapper.findAll('a')).toHaveLength(0)
  })

  it('lets readers inspect each procurement step and resets the detail when switching workflows', async () => {
    const wrapper = render()
    const steps = wrapper.findAll('[data-procurement-stage]')
    expect(steps).toHaveLength(3)
    expect(steps[0].attributes('aria-pressed')).toBe('true')
    const detailId = steps[1].attributes('aria-controls')
    expect(detailId).toBeTruthy()
    await steps[1].trigger('click')
    expect(steps[1].attributes('aria-pressed')).toBe('true')
    expect(steps[0].attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-procurement-detail]').attributes('id')).toBe(detailId)
    expect(wrapper.get('[data-procurement-detail]').text()).toContain('付款信息')
    await wrapper.findAll('[data-procurement-option]')[1].trigger('click')
    expect(wrapper.findAll('[data-procurement-stage]')[0].attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-procurement-detail]').text()).toContain('结算网络')
  })

  it('allows readers to pause and resume the visible workflow preview', async () => {
    const wrapper = render()
    callback?.([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    const toggle = wrapper.get('[data-procurement-playback]')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    await vi.advanceTimersByTimeAsync(10400)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('corporate')
    await toggle.trigger('click')
    await vi.advanceTimersByTimeAsync(5200)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('onchain')
  })

  it('preserves English content and a manually usable static experience under reduced motion', async () => {
    reduced = true
    const wrapper = render({ locale: 'en' })
    callback?.([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await nextTick()
    await vi.advanceTimersByTimeAsync(10400)
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('corporate')
    expect(wrapper.text()).toContain('Corporate transfer')
    await wrapper.findAll('[data-procurement-option]')[2].trigger('click')
    expect(wrapper.get('[data-procurement-scene]').attributes('data-scene')).toBe('channels')
    expect(wrapper.text()).toContain('Validate APIs')
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
