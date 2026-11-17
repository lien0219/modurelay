import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { useHomeNavigation } from '../useHomeNavigation'

enableAutoUnmount(afterEach)

let scrollY = 0
let frameId = 0
let reducedMotion = false
let now = 0
let mediaListener: (() => void) | undefined
let resizeListener: ResizeObserverCallback | undefined
let disconnectResize: ReturnType<typeof vi.fn>
const frames = new Map<number, FrameRequestCallback>()
const originalScrollY = Object.getOwnPropertyDescriptor(window, 'scrollY')!

function flushFrame(time = now + 16) {
  now = time
  const callbacks = [...frames.values()]
  frames.clear()
  callbacks.forEach((callback) => callback(now))
}

function settleMotion() {
  flushFrame(now + 560)
}

function scrollTo(y: number) {
  scrollY = y
  window.dispatchEvent(new Event('scroll'))
  flushFrame()
}

function mountNavigation(initiallyEnabled = true) {
  const enabled = ref(initiallyEnabled)
  let navigation!: ReturnType<typeof useHomeNavigation>
  const wrapper = mount(
    defineComponent({
      setup() {
        const root = ref<HTMLElement | null>(null)
        navigation = useHomeNavigation(root, enabled)
        return { root }
      },
      template:
        "<main ref=\"root\"><header class=\"prism-header-inner\"><a class=\"prism-brand\" /><nav class=\"prism-nav\" /><div class=\"prism-header-actions\" /></header><section v-for=\"id in ['home', 'about', 'canvas', 'relay', 'contact']\" :id=\"id\" data-home-section /></main>"
    })
  )
  wrapper.findAll('[data-home-section]').forEach((section, index) => {
    vi.spyOn(section.element, 'getBoundingClientRect').mockImplementation(() => ({
      top: index * 900 - scrollY,
      bottom: (index + 1) * 900 - scrollY,
      height: 900,
      left: 0,
      right: 1200,
      width: 1200,
      x: 0,
      y: index * 900 - scrollY,
      toJSON: () => ({})
    }))
  })
  const widths: Record<string, number> = {
    '.prism-header-inner': 1400,
    '.prism-brand': 180,
    '.prism-nav': 500,
    '.prism-header-actions': 240
  }
  for (const [selector, width] of Object.entries(widths)) {
    vi.spyOn(wrapper.get(selector).element, 'getBoundingClientRect').mockReturnValue({
      width, height: 80, top: 14, left: 20, right: 20 + width, bottom: 94,
      x: 20, y: 14, toJSON: () => ({})
    })
  }
  flushFrame()
  return { wrapper, enabled, navigation }
}

beforeEach(() => {
  scrollY = 0
  frameId = 0
  now = 0
  reducedMotion = false
  mediaListener = undefined
  resizeListener = undefined
  frames.clear()
  Object.defineProperty(window, 'scrollY', { configurable: true, get: () => scrollY })
  vi.stubGlobal('innerHeight', 1000)
  vi.stubGlobal('innerWidth', 1440)
  vi.spyOn(document.documentElement, 'scrollHeight', 'get').mockReturnValue(4600)
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
    frames.set(++frameId, callback)
    return frameId
  })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
    frames.delete(id)
  })
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({
      get matches() {
        return reducedMotion
      },
      addEventListener: vi.fn((_event: string, listener: () => void) => {
        mediaListener = listener
      }),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn()
    }))
  )
  disconnectResize = vi.fn()
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: ResizeObserverCallback) { resizeListener = callback }
    observe = vi.fn()
    disconnect = disconnectResize
  })
})

afterEach(() => {
  Object.defineProperty(window, 'scrollY', originalScrollY)
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('useHomeNavigation', () => {
  it('keeps navigation visible while easing the first 160 pixels over 560ms in both directions', () => {
    const { navigation } = mountNavigation()
    expect(navigation.compact.value).toBe(false)
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(0)
    scrollTo(49)
    expect(navigation.compact.value).toBe(true)
    expect(navigation.collapse.value).toBe(0)
    settleMotion()
    expect(navigation.collapse.value).toBeCloseTo(49 / 160)
    scrollTo(80)
    settleMotion()
    expect(navigation.collapse.value).toBe(0.5)
    scrollTo(160)
    flushFrame(now + 280)
    expect(navigation.collapse.value).toBeCloseTo(0.9375)
    expect(frames.size).toBe(1)
    flushFrame(now + 280)
    expect(navigation.collapse.value).toBe(1)
    expect(frames.size).toBe(0)
    scrollTo(320)
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(1)
    scrollTo(100)
    expect(navigation.collapse.value).toBe(1)
    settleMotion()
    expect(navigation.collapse.value).toBe(0.625)
    expect(navigation.hidden.value).toBe(false)
    scrollTo(0)
    expect(navigation.compact.value).toBe(false)
    settleMotion()
    expect(navigation.collapse.value).toBe(0)
    expect(navigation.hidden.value).toBe(false)
    scrollTo(-20)
    expect(navigation.collapse.value).toBe(0)
    expect(navigation.hidden.value).toBe(false)
  })

  it('keeps a 32–48px compact-state buffer instead of flickering around its entry threshold', () => {
    const { navigation } = mountNavigation()
    scrollTo(48)
    expect(navigation.compact.value).toBe(false)
    scrollTo(49)
    expect(navigation.compact.value).toBe(true)
    for (const y of [47, 50, 40, 33]) {
      scrollTo(y)
      expect(navigation.compact.value).toBe(true)
    }
    scrollTo(32)
    expect(navigation.compact.value).toBe(false)
  })

  it('reverses an unfinished tween from its rendered position and stops after settling', () => {
    const { navigation } = mountNavigation()
    scrollTo(160)
    flushFrame(now + 200)
    const before = navigation.collapse.value
    expect(before).toBeGreaterThan(0)
    expect(before).toBeLessThan(1)
    scrollTo(0)
    const reversal = navigation.collapse.value
    expect(reversal).toBeGreaterThanOrEqual(before)
    expect(reversal - before).toBeLessThan(0.05)
    flushFrame(now + 100)
    expect(navigation.collapse.value).toBeLessThan(reversal)
    expect(navigation.collapse.value).toBeGreaterThan(0)
    settleMotion()
    expect(navigation.collapse.value).toBe(0)
    expect(navigation.hidden.value).toBe(false)
    expect(frames.size).toBe(0)
  })

  it('tracks sections and reading progress from the normally scrolling document', () => {
    const { navigation } = mountNavigation()
    expect(navigation.activeSection.value).toBe('home')
    expect(navigation.progress.value).toBe(0)
    scrollTo(600)
    expect(navigation.activeSection.value).toBe('about')
    expect(navigation.progress.value).toBeCloseTo(1 / 6)
    scrollTo(1800)
    expect(navigation.activeSection.value).toBe('canvas')
    expect(navigation.progress.value).toBe(0.5)
    scrollTo(3600)
    expect(navigation.activeSection.value).toBe('contact')
    expect(navigation.progress.value).toBe(1)
  })

  it('batches scroll and resize input and avoids layout reads throughout a running tween', () => {
    const { wrapper } = mountNavigation()
    expect(frames.size).toBe(0)
    const request = vi.mocked(window.requestAnimationFrame)
    request.mockClear()
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('resize'))
    expect(request).toHaveBeenCalledTimes(1)
    expect(frames.size).toBe(1)
    flushFrame()
    expect(frames.size).toBe(0)
    scrollTo(160)
    const sectionReads = wrapper.findAll('[data-home-section]').map((section) =>
      vi.mocked(section.element.getBoundingClientRect).mock.calls.length
    )
    const inner = vi.mocked(wrapper.get('.prism-header-inner').element.getBoundingClientRect)
    const headerReads = inner.mock.calls.length
    flushFrame(now + 280)
    settleMotion()
    expect(inner).toHaveBeenCalledTimes(headerReads)
    wrapper.findAll('[data-home-section]').forEach((section, index) => {
      expect(section.element.getBoundingClientRect).toHaveBeenCalledTimes(sectionReads[index]!)
    })
    expect(frames.size).toBe(0)
  })

  it('uses discrete compact states for reduced motion, including a live preference change', () => {
    const { navigation } = mountNavigation()
    scrollTo(80)
    flushFrame(now + 100)
    expect(navigation.collapse.value).toBeGreaterThan(0)
    expect(navigation.collapse.value).toBeLessThan(0.5)
    reducedMotion = true
    mediaListener?.()
    flushFrame()
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(1)
    expect(frames.size).toBe(0)
    scrollTo(20)
    expect(navigation.compact.value).toBe(false)
    expect(navigation.collapse.value).toBe(0)
    reducedMotion = false
    mediaListener?.()
    flushFrame()
    settleMotion()
    expect(navigation.collapse.value).toBe(0.125)
    scrollTo(1800)
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.compact.value).toBe(true)
    expect(navigation.activeSection.value).toBe('canvas')
  })

  it('keeps focus and hover compatibility without expanding the header or changing document position', () => {
    const { navigation } = mountNavigation()
    scrollTo(700)
    settleMotion()
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(1)
    navigation.reveal()
    navigation.reveal()
    expect(frames.size).toBe(1)
    flushFrame()
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(1)
    expect(scrollY).toBe(700)
    scrollTo(705)
    expect(navigation.hidden.value).toBe(false)
  })

  it('measures only free edge space and remeasures long labels without compressing the text grid', () => {
    const { wrapper } = mountNavigation()
    expect(wrapper.element.style.getPropertyValue('--nav-inline-inset')).toBe('120px')
    expect(Number(wrapper.element.style.getPropertyValue('--nav-compact-scale'))).toBeCloseTo(1160 / 1400)
    vi.mocked(wrapper.get('.prism-header-actions').element.getBoundingClientRect).mockReturnValue({
      width: 420, height: 40, top: 14, left: 0, right: 420, bottom: 54,
      x: 0, y: 14, toJSON: () => ({})
    })
    resizeListener?.([], {} as ResizeObserver)
    flushFrame()
    expect(wrapper.element.style.getPropertyValue('--nav-inline-inset')).toBe('0px')
    expect(wrapper.element.style.getPropertyValue('--nav-compact-scale')).toBe('1')
    vi.stubGlobal('innerWidth', 390)
    window.dispatchEvent(new Event('resize'))
    flushFrame()
    expect(wrapper.element.style.getPropertyValue('--nav-inline-inset')).toBe('0px')
  })

  it('does not install scrolling behavior for custom modes and cleans up when disabled or unmounted', async () => {
    const add = vi.spyOn(window, 'addEventListener')
    const remove = vi.spyOn(window, 'removeEventListener')
    const { wrapper, enabled, navigation } = mountNavigation(false)
    expect(add.mock.calls.filter(([type]) => type === 'scroll')).toHaveLength(0)
    enabled.value = true
    await nextTick()
    flushFrame()
    expect(add).toHaveBeenCalledWith('scroll', expect.any(Function), { passive: true })
    expect(add).toHaveBeenCalledWith('resize', expect.any(Function), { passive: true })
    scrollTo(600)
    expect(navigation.hidden.value).toBe(false)
    expect(frames.size).toBe(1)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(1)
    enabled.value = false
    await nextTick()
    expect(frames.size).toBe(0)
    expect(remove).toHaveBeenCalledWith('scroll', expect.any(Function))
    expect(disconnectResize).toHaveBeenCalledOnce()
    expect(wrapper.element.style.getPropertyValue('--nav-inline-inset')).toBe('')
    expect(navigation.hidden.value).toBe(false)
    expect(navigation.collapse.value).toBe(0)
    enabled.value = true
    await nextTick()
    window.dispatchEvent(new Event('resize'))
    expect(frames.size).toBe(1)
    wrapper.unmount()
    expect(frames.size).toBe(0)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(0)
  })
})
