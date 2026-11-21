import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeProviderRail from '../HomeProviderRail.vue'

const wrappers: VueWrapper[] = []
let intersectionCallback: IntersectionObserverCallback | undefined
let motionListener: (() => void) | undefined
let reducedMotion = false
let visibility: DocumentVisibilityState = 'visible'
let disconnect: ReturnType<typeof vi.fn>
let observe: ReturnType<typeof vi.fn>
let media: MediaQueryList

function mountRail(props: { locale?: string; label?: string } = {}) {
  const wrapper = mount(HomeProviderRail, { props })
  wrappers.push(wrapper)
  return wrapper
}

async function setVisible(visible: boolean) {
  intersectionCallback?.(
    [{ isIntersecting: visible }] as IntersectionObserverEntry[],
    {} as IntersectionObserver
  )
  await nextTick()
}

async function setReducedMotion(reduced: boolean) {
  reducedMotion = reduced
  motionListener?.()
  await nextTick()
}

beforeEach(() => {
  visibility = 'visible'
  reducedMotion = false
  motionListener = undefined
  intersectionCallback = undefined
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  media = {
    get matches() {
      return reducedMotion
    },
    addEventListener: vi.fn((_event, listener: () => void) => {
      motionListener = listener
    }),
    removeEventListener: vi.fn()
  } as unknown as MediaQueryList
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => media)
  )
  disconnect = vi.fn()
  observe = vi.fn()
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(callback: IntersectionObserverCallback) {
        intersectionCallback = callback
      }
      observe = observe
      disconnect = disconnect
    }
  )
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeProviderRail', () => {
  it('retains four unique accessible provider names while hiding repeated visual copies', () => {
    const wrapper = mountRail({ label: 'Original provider description' })
    expect(wrapper.attributes('aria-label')).toBe('Original provider description')
    expect(wrapper.get('.home-provider-label').text()).toBe('Original provider description')
    expect(wrapper.findAll('.home-provider-names li').map((item) => item.text())).toEqual([
      'OpenAI',
      'Anthropic',
      'Gemini',
      'DeepSeek'
    ])
    expect(wrapper.findAll('.home-provider-row')).toHaveLength(2)
    expect(wrapper.get('.home-provider-viewport').attributes('aria-hidden')).toBe('true')
    expect(wrapper.findAll('.home-provider-group[data-copy]')).toHaveLength(2)
    for (const copy of wrapper.findAll('.home-provider-group[data-copy]')) {
      expect(copy.attributes('aria-hidden')).toBe('true')
    }
    const logos = wrapper.findAll('[data-home-provider-logo]')
    expect(logos).toHaveLength(32)
    expect(new Set(logos.map((logo) => logo.attributes('data-brand')))).toEqual(
      new Set(['openai', 'anthropic', 'gemini', 'deepseek'])
    )
    expect(logos.every((logo) => logo.find('img').attributes('src').startsWith('/images/home/providers/'))
    ).toBe(true)
  })

  it('only plays CSS motion while visible and pauses offscreen or in a background tab', async () => {
    const frame = vi.spyOn(window, 'requestAnimationFrame')
    const interval = vi.spyOn(window, 'setInterval')
    const timeout = vi.spyOn(window, 'setTimeout')
    const wrapper = mountRail()
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(observe).toHaveBeenCalledWith(wrapper.element)
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-playing')
    expect(wrapper.attributes('style')).toContain('--provider-play-state: running')
    await setVisible(false)
    expect(wrapper.attributes('style')).toContain('--provider-play-state: paused')
    await setVisible(true)
    visibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(wrapper.classes()).not.toContain('is-playing')
    visibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(wrapper.classes()).toContain('is-playing')
    expect(frame).not.toHaveBeenCalled()
    expect(interval).not.toHaveBeenCalled()
    expect(timeout).not.toHaveBeenCalled()
  })

  it('pauses for pointer hover and keyboard focus without resuming while either remains inside', async () => {
    const wrapper = mountRail()
    await setVisible(true)
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    expect(wrapper.classes()).not.toContain('is-playing')
    await wrapper.trigger('focusin')
    await wrapper.trigger('pointerleave')
    expect(wrapper.classes()).not.toContain('is-playing')
    await wrapper.trigger('focusout', {
      relatedTarget: wrapper.get('.home-provider-label').element
    })
    expect(wrapper.classes()).not.toContain('is-playing')
    await wrapper.trigger('focusout', { relatedTarget: null })
    expect(wrapper.classes()).toContain('is-playing')
    await wrapper.trigger('pointerenter', { pointerType: 'touch' })
    expect(wrapper.classes()).toContain('is-playing')
  })

  it('provides a keyboard focus target with Chinese and English labels without playback controls', async () => {
    const wrapper = mountRail()
    expect(wrapper.attributes('tabindex')).toBe('0')
    expect(wrapper.attributes('aria-label')).toBe('模型厂商')
    expect(wrapper.get('.home-provider-label').text()).toBe('模型厂商')
    expect(wrapper.findAll('button')).toHaveLength(0)
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-playing')
    await wrapper.setProps({ locale: 'en' })
    expect(wrapper.attributes('aria-label')).toBe('Model providers')
    expect(wrapper.get('.home-provider-label').text()).toBe('Model providers')
    await wrapper.setProps({ locale: 'zh-CN' })
    expect(wrapper.attributes('aria-label')).toBe('模型厂商')
    expect(wrapper.get('.home-provider-label').text()).toBe('模型厂商')
    expect(wrapper.find('.home-provider-playback').exists()).toBe(false)
  })

  it('keeps reduced motion static on mount and preference changes, while retaining all names', async () => {
    reducedMotion = true
    const wrapper = mountRail()
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-reduced-motion')
    expect(wrapper.classes()).toContain('is-static')
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(wrapper.attributes('style')).toContain('--provider-play-state: paused')
    expect(wrapper.findAll('.home-provider-names li')).toHaveLength(4)
    await setReducedMotion(false)
    expect(wrapper.classes()).toContain('is-playing')
    await setReducedMotion(true)
    expect(wrapper.classes()).not.toContain('is-playing')
  })

  it('cleans up visibility, preference and intersection observation when unmounted', async () => {
    const remove = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountRail()
    await setVisible(true)
    wrapper.unmount()
    expect(disconnect).toHaveBeenCalledOnce()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    expect(remove).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })

  it('uses a static fallback when intersection observation is unavailable', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const wrapper = mountRail()
    expect(wrapper.classes()).toContain('is-static')
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(wrapper.findAll('.home-provider-names li')).toHaveLength(4)
    expect(wrapper.attributes('tabindex')).toBe('0')
    expect(wrapper.attributes('aria-label')).toBe('模型厂商')
    expect(wrapper.findAll('button')).toHaveLength(0)
  })
})
