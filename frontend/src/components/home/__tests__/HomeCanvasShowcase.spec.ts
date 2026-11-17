import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import HomeCanvasShowcase from '../HomeCanvasShowcase.vue'

const wrappers: VueWrapper[] = []
let intersectionCallback: IntersectionObserverCallback | undefined
let media: MediaQueryList
let motionListeners: Set<(event: MediaQueryListEvent) => void>
let visibility: DocumentVisibilityState
let disconnect: ReturnType<typeof vi.fn>

function mountShowcase(props: { isDark?: boolean; locale?: 'zh' | 'en' } = {}, attachTo?: Element) {
  const wrapper = mount(HomeCanvasShowcase, {
    props: { isDark: false, locale: 'zh', ...props },
    attachTo
  })
  wrappers.push(wrapper)
  return wrapper
}

async function setVisible(visible: boolean) {
  intersectionCallback?.([
    { isIntersecting: visible, intersectionRatio: visible ? 1 : 0 }
  ] as IntersectionObserverEntry[], {} as IntersectionObserver)
  await nextTick()
}

async function setReducedMotion(reduced: boolean) {
  Object.defineProperty(media, 'matches', { configurable: true, value: reduced })
  motionListeners.forEach((listener) => listener({ matches: reduced } as MediaQueryListEvent))
  await nextTick()
}

function selectedViews(wrapper: VueWrapper) {
  return wrapper.findAll('.home-canvas-view').map((button) => button.attributes('aria-pressed'))
}

beforeEach(() => {
  vi.useFakeTimers()
  visibility = 'visible'
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  motionListeners = new Set()
  media = {
    matches: false,
    addEventListener: vi.fn((_event, listener) => motionListeners.add(listener)),
    removeEventListener: vi.fn((_event, listener) => motionListeners.delete(listener))
  } as unknown as MediaQueryList
  vi.stubGlobal('matchMedia', vi.fn(() => media))
  disconnect = vi.fn()
  intersectionCallback = undefined
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: IntersectionObserverCallback) {
      intersectionCallback = callback
    }
    observe = vi.fn()
    disconnect = disconnect
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeCanvasShowcase', () => {
  it('preserves the actual screenshot, image contract and original Chinese alternative text', async () => {
    const wrapper = mountShowcase()
    expect(wrapper.element.tagName).toBe('FIGURE')
    expect(wrapper.classes()).toContain('prism-canvas-preview')
    expect(wrapper.attributes('data-home-scene')).toBeDefined()
    const image = wrapper.get('.prism-canvas-preview img')
    expect(image.attributes()).toMatchObject({
      src: '/images/home/canvas-workspace-light.webp',
      alt: '无限画布实际工作区，展示文字节点、图片素材与工作流连线',
      width: '1600',
      height: '1000',
      loading: 'lazy',
      decoding: 'async'
    })
    expect(wrapper.find('.home-canvas-overlay').exists()).toBe(false)
    await wrapper.get('img').trigger('load')
    expect(wrapper.get('.home-canvas-overlay').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('.home-canvas-overlay').attributes('viewBox')).toBe('0 0 1440 900')
    expect(wrapper.findAll('.home-canvas-view').map((button) => button.text())).toEqual([
      '01提示词', '02参考素材', '03工作流连线'
    ])
    expect(wrapper.get('[role="status"]').text()).toBe('')
    expect(vi.getTimerCount()).toBe(0)
  })

  it('waits for both the real image load and viewport visibility before starting motion', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-playing')
    await wrapper.get('img').trigger('load')
    expect(wrapper.classes()).toContain('is-playing')
    expect(wrapper.classes()).toContain('is-motion-enabled')
    expect(wrapper.attributes('style')).toContain('--canvas-play-state: running')
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.get('.home-canvas-camera').attributes('style')).toContain('scale(1.06)')
  })

  it('replaces a failed screenshot with a static preview and keeps manual controls available', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-playing')

    await wrapper.get('img').trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('.home-canvas-overlay').exists()).toBe(false)
    expect(wrapper.get('.home-canvas-fallback').text()).toContain('画布预览暂时不可用')
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.findAll('.home-canvas-view')).toHaveLength(3)

    await wrapper.findAll('.home-canvas-view')[2].trigger('click')
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    expect(wrapper.get('.home-canvas-fallback-node.is-selected').text()).toContain('工作流连线')
    expect(wrapper.get('[role="status"]').text()).toBe('工作流连线')
    await vi.advanceTimersByTimeAsync(12600)
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    expect(vi.getTimerCount()).toBe(0)
  })

  it('retries a failed preview with the next theme image and resumes only after it loads', async () => {
    const wrapper = mountShowcase()
    await setVisible(true)
    await wrapper.findAll('.home-canvas-view')[1].trigger('click')
    await wrapper.get('img').trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)

    await wrapper.setProps({ isDark: true, locale: 'en' })
    expect(wrapper.get('img').attributes('src')).toBe('/images/home/canvas-workspace-dark.webp')
    expect(wrapper.find('.home-canvas-fallback').exists()).toBe(false)
    expect(wrapper.find('.home-canvas-overlay').exists()).toBe(false)
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
    expect(vi.getTimerCount()).toBe(0)

    await wrapper.get('img').trigger('load')
    expect(wrapper.find('.home-canvas-overlay').exists()).toBe(true)
    expect(wrapper.classes()).toContain('is-playing')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(4200)
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])

    await wrapper.get('img').trigger('error')
    expect(wrapper.get('.home-canvas-fallback').text()).toContain('Canvas preview unavailable')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('.home-canvas-overlay').exists()).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('rotates three real focus regions and their connections without network actions or live announcements', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    expect(vi.getTimerCount()).toBe(0)
    await setVisible(true)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    expect(wrapper.findAll('.home-canvas-focus-ring.is-active')).toHaveLength(1)
    expect(wrapper.findAll('.home-canvas-trace.is-active')).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(4199)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    await vi.advanceTimersByTimeAsync(1)
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
    expect(wrapper.findAll('.home-canvas-focus-ring.is-active')).toHaveLength(2)
    expect(wrapper.get('.home-canvas-camera').attributes('style')).toContain('scale(1.04)')
    await vi.advanceTimersByTimeAsync(4200)
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    expect(wrapper.findAll('.home-canvas-trace.is-active')).toHaveLength(4)
    await vi.advanceTimersByTimeAsync(4200)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    expect(wrapper.get('[role="status"]').text()).toBe('')
    expect(fetch).not.toHaveBeenCalled()
    expect(wrapper.emitted()).not.toHaveProperty('request')
  })

  it('restarts the rotation delay after manual selection and only announces the manual choice', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    await vi.advanceTimersByTimeAsync(3000)
    await wrapper.findAll('.home-canvas-view')[2].trigger('click')
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    expect(wrapper.get('[role="status"]').text()).toBe('工作流连线')
    await vi.advanceTimersByTimeAsync(4199)
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    await vi.advanceTimersByTimeAsync(1)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    expect(wrapper.get('[role="status"]').text()).toBe('工作流连线')
  })

  it('keeps playing when the pointer rests over the figure or screenshot', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    await wrapper.trigger('pointerenter', { pointerType: 'mouse' })
    await wrapper.get('img').trigger('pointerenter', { pointerType: 'mouse' })
    expect(wrapper.classes()).toContain('is-playing')
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(4200)
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
  })

  it('pauses for hovered or focused controls and resumes after both have left', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    const buttons = wrapper.findAll('.home-canvas-view')
    await buttons[0].trigger('pointerenter', { pointerType: 'mouse' })
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.attributes('style')).toContain('--canvas-play-state: paused')
    await buttons[0].trigger('focus')
    await buttons[0].trigger('pointerleave')
    expect(vi.getTimerCount()).toBe(0)
    await buttons[0].trigger('blur', { relatedTarget: buttons[1].element })
    expect(vi.getTimerCount()).toBe(0)
    await vi.advanceTimersByTimeAsync(12600)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    await buttons[1].trigger('blur', { relatedTarget: null })
    expect(vi.getTimerCount()).toBe(1)
    await buttons[0].trigger('pointerenter', { pointerType: 'touch' })
    expect(vi.getTimerCount()).toBe(1)
  })

  it('supports arrow keys, Home and End with native button focus', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const wrapper = mountShowcase({}, host)
    try {
      await wrapper.get('img').trigger('load')
      await setVisible(true)
      const buttons = wrapper.findAll<HTMLButtonElement>('.home-canvas-view')
      buttons[0].element.focus()
      await buttons[0].trigger('keydown', { key: 'ArrowRight' })
      expect(document.activeElement).toBe(buttons[1].element)
      expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
      // Native focus schedules jsdom's zero-delay selectionchange events.
      await vi.advanceTimersByTimeAsync(0)
      expect(vi.getTimerCount()).toBe(0)
      await buttons[1].trigger('keydown', { key: 'End' })
      expect(document.activeElement).toBe(buttons[2].element)
      await buttons[2].trigger('keydown', { key: 'Home' })
      expect(document.activeElement).toBe(buttons[0].element)
      await buttons[0].trigger('keydown', { key: 'ArrowLeft' })
      expect(document.activeElement).toBe(buttons[2].element)
      expect(wrapper.get('[role="status"]').text()).toBe('工作流连线')
    } finally {
      wrapper.unmount()
      host.remove()
    }
  })

  it('stops offscreen or in a background tab and resumes without skipping focus regions', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    await setVisible(false)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    await vi.advanceTimersByTimeAsync(12600)
    expect(selectedViews(wrapper)).toEqual(['true', 'false', 'false'])
    await setVisible(true)
    visibility = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    visibility = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(4200)
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
  })

  it('retains a full static screenshot and manual focus controls under reduced motion', async () => {
    await setReducedMotion(true)
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
    expect(wrapper.get('.home-canvas-camera').attributes('style')).toContain('transform: none')
    await wrapper.findAll('.home-canvas-view')[2].trigger('click')
    expect(selectedViews(wrapper)).toEqual(['false', 'false', 'true'])
    expect(wrapper.get('.home-canvas-camera').attributes('style')).toContain('transform: none')
    await setReducedMotion(false)
    expect(vi.getTimerCount()).toBe(1)
    expect(wrapper.classes()).toContain('is-motion-enabled')
    await setReducedMotion(true)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('switches to the genuine dark screenshot and localized labels while retaining the selected focus', async () => {
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    await wrapper.findAll('.home-canvas-view')[1].trigger('click')
    await wrapper.setProps({ isDark: true, locale: 'en' })
    expect(wrapper.get('img').attributes('src')).toBe('/images/home/canvas-workspace-dark.webp')
    expect(wrapper.get('img').attributes('alt')).toBe('Infinite canvas workspace with text nodes, image assets and workflow connections')
    expect(wrapper.get('[role="group"]').attributes('aria-label')).toBe('Canvas views')
    expect(wrapper.findAll('.home-canvas-view')[1].text()).toBe('02Reference assets')
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.get('img').trigger('load')
    expect(vi.getTimerCount()).toBe(1)
    await wrapper.get('img').trigger('error')
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-motion-enabled')
  })

  it('starts normally when the real screenshot is already loaded from cache', async () => {
    vi.spyOn(HTMLImageElement.prototype, 'complete', 'get').mockReturnValue(true)
    vi.spyOn(HTMLImageElement.prototype, 'naturalWidth', 'get').mockReturnValue(1440)
    const wrapper = mountShowcase()
    await setVisible(true)
    expect(wrapper.classes()).toContain('is-playing')
    expect(vi.getTimerCount()).toBe(1)
  })

  it.each([undefined, null])('keeps a static manual preview when IntersectionObserver is %s', async (value) => {
    vi.stubGlobal('IntersectionObserver', value)
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await wrapper.findAll('.home-canvas-view')[1].trigger('click')
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.classes()).not.toContain('is-playing')
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
  })

  it('uses a static fallback when motion preference detection is unavailable', async () => {
    vi.stubGlobal('matchMedia', undefined)
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(0)
    expect(wrapper.get('.home-canvas-camera').attributes('style')).toContain('transform: none')
    await wrapper.findAll('.home-canvas-view')[1].trigger('click')
    expect(selectedViews(wrapper)).toEqual(['false', 'true', 'false'])
  })

  it('cleans up the timer, observer and preference listeners on unmount', async () => {
    const removeEventListener = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountShowcase()
    await wrapper.get('img').trigger('load')
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
    expect(disconnect).toHaveBeenCalledOnce()
    expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    expect(removeEventListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    await setVisible(true)
    await vi.advanceTimersByTimeAsync(12600)
    expect(vi.getTimerCount()).toBe(0)
  })
})
