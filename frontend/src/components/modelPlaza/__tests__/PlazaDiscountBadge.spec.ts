import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/dashboard'
import en from '@/i18n/locales/en/dashboard'
import PlazaDiscountBadge from '../PlazaDiscountBadge.vue'

type ObserverSession = {
  callback: IntersectionObserverCallback
  observe: ReturnType<typeof vi.fn>
  disconnect: ReturnType<typeof vi.fn>
}

const wrappers: VueWrapper[] = []
const sessions: ObserverSession[] = []
let reducedMotion = false
let pageVisibility: DocumentVisibilityState = 'visible'
let mediaListeners: Set<() => void>
let matchMedia: ReturnType<typeof vi.fn>
let addMediaListener: ReturnType<typeof vi.fn>
let removeMediaListener: ReturnType<typeof vi.fn>

function mountBadge(ratio = 0.4, options: {
  locale?: 'zh' | 'en'
  compact?: boolean
  startingAt?: boolean
  partial?: boolean
  hint?: string
} = {}) {
  const wrapper = mount(PlazaDiscountBadge, {
    props: {
      offer: {
        ratio,
        isStartingAt: options.startingAt ?? false,
        isPartial: options.partial ?? false
      },
      compact: options.compact,
      hint: options.hint
    },
    global: {
      plugins: [createI18n({
        legacy: false,
        locale: options.locale ?? 'zh',
        messages: { zh: { modelPlaza: { promotion: zh.modelPlaza.promotion } }, en: { modelPlaza: { promotion: en.modelPlaza.promotion } } }
      })]
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

async function setIntersecting(visible: boolean) {
  const session = sessions[sessions.length - 1]
  session.callback([{ isIntersecting: visible }] as IntersectionObserverEntry[], {} as IntersectionObserver)
  await nextTick()
}

async function setReducedMotion(reduce: boolean) {
  reducedMotion = reduce
  mediaListeners.forEach(listener => listener())
  await nextTick()
}

beforeEach(() => {
  reducedMotion = false
  pageVisibility = 'visible'
  sessions.length = 0
  mediaListeners = new Set()
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => pageVisibility)
  addMediaListener = vi.fn((_event: string, listener: () => void) => mediaListeners.add(listener))
  removeMediaListener = vi.fn((_event: string, listener: () => void) => mediaListeners.delete(listener))
  matchMedia = vi.fn(() => ({
    get matches() { return reducedMotion },
    addEventListener: addMediaListener,
    removeEventListener: removeMediaListener
  }))
  vi.stubGlobal('matchMedia', matchMedia)
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: IntersectionObserverCallback) {
      sessions.push({ callback, observe: vi.fn(), disconnect: vi.fn() })
    }
    observe(element: Element) { sessions[sessions.length - 1].observe(element) }
    disconnect() { sessions[sessions.length - 1].disconnect() }
  })
})

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('PlazaDiscountBadge', () => {
  it.each([
    { ratio: 0.1, discount: '1', savings: '省 90%' },
    { ratio: 0.4, discount: '4', savings: '省 60%' },
    { ratio: 0.1 / 7, discount: '0.15', savings: '省 98.57%' },
    { ratio: 0.4 / 7, discount: '0.58', savings: '省 94.28%' },
    { ratio: 0.05 / 7, discount: '0.08', savings: '省 99.28%' }
  ])('makes a Chinese ratio $ratio understandable as 折 and savings', ({ ratio, discount, savings }) => {
    const wrapper = mountBadge(ratio, { compact: true })
    expect(wrapper.get('.plaza-discount__prefix').text()).toBe('官方')
    expect(wrapper.get('.plaza-discount__number').text()).toBe(discount)
    expect(wrapper.get('.plaza-discount__unit').text()).toBe('折')
    expect(wrapper.get('.plaza-discount__saving').text()).toBe(savings)
  })

  it('uses the English percentage-of-official convention rather than Chinese tenths', () => {
    const wrapper = mountBadge(0.4, { locale: 'en', compact: true })
    expect(wrapper.get('.plaza-discount__number').text()).toBe('40')
    expect(wrapper.get('.plaza-discount__unit').text()).toBe('% of official')
    expect(wrapper.get('.plaza-discount__saving').text()).toBe('Save 60%')
  })

  it('rounds displayed prices upward and savings downward so precision never overstates a discount', () => {
    const chinese = mountBadge(0.3333333333, { compact: true })
    const english = mountBadge(0.3333333333, { locale: 'en', compact: true })
    expect(chinese.get('.plaza-discount__number').text()).toBe('3.34')
    expect(english.get('.plaza-discount__number').text()).toBe('33.34')
    expect(chinese.get('.plaza-discount__saving').text()).toBe('省 66.66%')
    expect(english.get('.plaza-discount__saving').text()).toBe('Save 66.66%')
  })

  it('qualifies mixed-item discounts as starting-at and up-to savings', () => {
    const wrapper = mountBadge(0.4, { compact: true, startingAt: true })
    expect(wrapper.get('.plaza-discount__prefix').text()).toBe('官方低至')
    expect(wrapper.get('.plaza-discount__saving').text()).toBe('最高省 60%')
  })

  it('labels partial comparisons as comparable items and explains their scope', () => {
    const wrapper = mountBadge(0.4, {
      compact: true,
      startingAt: true,
      partial: true,
      hint: 'Only comparable prices are included.'
    })
    expect(wrapper.get('.plaza-discount__prefix').text()).toBe(zh.modelPlaza.promotion.comparableStartingAt)
    expect(wrapper.attributes('data-discount-partial')).toBe('true')
    expect(wrapper.attributes('title')).toBe('Only comparable prices are included.')
  })

  it('keeps compact row badges static without installing animation observers or controls', async () => {
    const wrapper = mountBadge(0.4, { compact: true })
    await nextTick()
    expect(matchMedia).not.toHaveBeenCalled()
    expect(sessions).toHaveLength(0)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    expect(wrapper.text()).toContain('省 60%')
  })

  it('starts the summary animation only after its observed region becomes visible', async () => {
    const wrapper = mountBadge()
    await nextTick()
    expect(sessions[0].observe).toHaveBeenCalledWith(wrapper.element)
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    await setIntersecting(true)
    expect(wrapper.classes()).toContain('plaza-discount--running')
  })

  it('plays the visible summary automatically without pause controls or expanded explanations', async () => {
    const wrapper = mountBadge()
    await setIntersecting(true)
    const before = wrapper.get('.plaza-discount__benefit').text()
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.find('details').exists()).toBe(false)
    expect(wrapper.get('.plaza-discount__scope').text()).toBe(zh.modelPlaza.promotion.scope)
    expect(wrapper.classes()).toContain('plaza-discount--running')
    await nextTick()
    expect(wrapper.get('.plaza-discount__benefit').text()).toBe(before)
    expect(wrapper.classes()).toContain('plaza-discount--running')
  })

  it('suspends an offscreen summary and resumes when it returns to view', async () => {
    const wrapper = mountBadge()
    await setIntersecting(true)
    await setIntersecting(false)
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    await setIntersecting(true)
    expect(wrapper.classes()).toContain('plaza-discount--running')
  })

  it('suspends background tabs and automatically resumes after returning', async () => {
    const wrapper = mountBadge()
    await setIntersecting(true)
    pageVisibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    pageVisibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(wrapper.classes()).toContain('plaza-discount--running')
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('reacts to reduced motion and removes media, visibility and observation listeners on unmount', async () => {
    const removeVisibilityListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountBadge()
    await setIntersecting(true)
    expect(wrapper.classes()).toContain('plaza-discount--running')
    await setReducedMotion(true)
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.text()).toContain('省 60%')
    const motionListener = addMediaListener.mock.calls[0][1]
    wrapper.unmount()
    expect(sessions[0].disconnect).toHaveBeenCalledOnce()
    expect(removeMediaListener).toHaveBeenCalledWith('change', motionListener)
    expect(mediaListeners.size).toBe(0)
    expect(removeVisibilityListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
  })

  it('supports the older matchMedia listener API without losing reduced-motion handling or cleanup', async () => {
    const addListener = vi.fn((listener: () => void) => mediaListeners.add(listener))
    const removeListener = vi.fn((listener: () => void) => mediaListeners.delete(listener))
    matchMedia.mockImplementation(() => ({ get matches() { return reducedMotion }, addListener, removeListener }))
    const wrapper = mountBadge()
    await setIntersecting(true)
    expect(wrapper.classes()).toContain('plaza-discount--running')
    await setReducedMotion(true)
    expect(wrapper.classes()).not.toContain('plaza-discount--running')
    wrapper.unmount()
    expect(removeListener).toHaveBeenCalledWith(addListener.mock.calls[0][0])
    expect(mediaListeners.size).toBe(0)
  })
})
