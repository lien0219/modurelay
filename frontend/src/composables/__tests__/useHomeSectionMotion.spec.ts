import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useHomeSectionMotion } from '../useHomeSectionMotion'

type ObservedSession = {
  callback: IntersectionObserverCallback
  observe: ReturnType<typeof vi.fn>
  disconnect: ReturnType<typeof vi.fn>
}

type TestAnimation = {
  cancel: ReturnType<typeof vi.fn>
  finish: ReturnType<typeof vi.fn>
  onfinish: (() => void) | null
}

const wrappers: VueWrapper[] = []
const sessions: ObservedSession[] = []
const frames = new Map<number, FrameRequestCallback>()
const animations: TestAnimation[] = []
const originalAnimate = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'animate')
let frameId = 0
let reducedMotion = false
let hidden = false
let mediaListeners: Set<() => void>
let animate: ReturnType<typeof vi.fn>

function flushFrame() {
  const callbacks = [...frames.values()]
  frames.clear()
  callbacks.forEach((callback) => callback(0))
}

function observe(element: Element, isIntersecting = true, session = sessions[sessions.length - 1]) {
  session.callback(
    [{ target: element, isIntersecting }] as IntersectionObserverEntry[],
    {} as IntersectionObserver
  )
}

function setMotion(reduce: boolean) {
  reducedMotion = reduce
  Array.from(mediaListeners).forEach((listener) => listener())
}

function mountMotion(initiallyEnabled = true) {
  const enabled = ref(initiallyEnabled)
  const replacement = ref(false)
  const wrapper = mount(
    defineComponent({
      setup() {
        const root = ref<HTMLElement | null>(null)
        useHomeSectionMotion(root, enabled)
        return { root, replacement }
      },
      template: `
        <main v-if="!replacement" ref="root">
          <section data-home-reveal />
          <figure data-home-scene />
          <article data-home-scene data-home-reveal />
        </main>
        <main v-else ref="root"><figure data-home-scene /></main>
      `
    })
  )
  wrappers.push(wrapper)
  return { wrapper, enabled, replacement }
}

beforeEach(() => {
  sessions.length = 0
  animations.length = 0
  frames.clear()
  frameId = 0
  reducedMotion = false
  hidden = false
  mediaListeners = new Set()
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  vi.stubGlobal('innerHeight', 1000)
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
      addEventListener: vi.fn((_event, listener) => mediaListeners.add(listener)),
      removeEventListener: vi.fn((_event, listener) => mediaListeners.delete(listener))
    }))
  )
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      observe: ReturnType<typeof vi.fn>
      disconnect: ReturnType<typeof vi.fn>
      constructor(callback: IntersectionObserverCallback) {
        this.observe = vi.fn()
        this.disconnect = vi.fn()
        sessions.push({ callback, observe: this.observe, disconnect: this.disconnect })
      }
    }
  )
  animate = vi.fn(() => {
    const animation: TestAnimation = { cancel: vi.fn(), finish: vi.fn(), onfinish: null }
    animations.push(animation)
    return animation
  })
  Object.defineProperty(HTMLElement.prototype, 'animate', {
    configurable: true,
    writable: true,
    value: animate
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  if (originalAnimate) Object.defineProperty(HTMLElement.prototype, 'animate', originalAnimate)
  else Reflect.deleteProperty(HTMLElement.prototype, 'animate')
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('useHomeSectionMotion', () => {
  it('reveals each entry once and batches only visible scene updates without an idle loop', () => {
    const { wrapper } = mountMotion()
    expect(sessions[0].observe).toHaveBeenCalledTimes(3)
    expect(animate).not.toHaveBeenCalled()
    expect(frames.size).toBe(0)
    const reveal = wrapper.get('[data-home-reveal]').element as HTMLElement
    observe(reveal)
    observe(reveal)
    expect(animate).toHaveBeenCalledOnce()
    animations[0].onfinish?.()

    const scene = wrapper.get('figure').element as HTMLElement
    vi.spyOn(scene, 'getBoundingClientRect').mockReturnValue({ top: 100, height: 400 } as DOMRect)
    observe(scene)
    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('resize'))
    expect(frames.size).toBe(1)
    flushFrame()
    expect(scene.style.getPropertyValue('--scene-rise')).toBe('-2.86px')
    expect(frames.size).toBe(0)
    expect(animations[0].cancel).not.toHaveBeenCalled()
  })

  it('cancels a leaving entry and clears its scene position immediately', () => {
    const { wrapper } = mountMotion()
    const scene = wrapper.get('article').element as HTMLElement
    observe(scene)
    flushFrame()
    expect(scene.style.getPropertyValue('--scene-rise')).not.toBe('')
    expect(animate).toHaveBeenCalledOnce()
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(1)
    observe(scene, false)
    expect(animations[0].cancel).toHaveBeenCalledOnce()
    expect(scene.style.getPropertyValue('--scene-rise')).toBe('')
    expect(frames.size).toBe(0)
    observe(scene)
    flushFrame()
    expect(animate).toHaveBeenCalledOnce()
  })

  it('remains static with reduced motion and reacts to preference changes without stale callbacks', () => {
    reducedMotion = true
    const { wrapper } = mountMotion()
    expect(sessions).toHaveLength(0)
    expect(mediaListeners.size).toBe(1)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(0)

    setMotion(false)
    expect(sessions).toHaveLength(1)
    const firstSession = sessions[0]
    const scene = wrapper.get('article').element as HTMLElement
    observe(scene)
    flushFrame()
    setMotion(true)
    expect(firstSession.disconnect).toHaveBeenCalledOnce()
    expect(animations[0].cancel).toHaveBeenCalledOnce()
    expect(scene.style.getPropertyValue('--scene-rise')).toBe('')
    expect(frames.size).toBe(0)
    observe(scene, true, firstSession)
    expect(frames.size).toBe(0)
    expect(animate).toHaveBeenCalledOnce()
    setMotion(false)
    expect(sessions).toHaveLength(2)
    expect(mediaListeners.size).toBe(1)
  })

  it('stops running presentation work while the document is hidden', () => {
    const { wrapper } = mountMotion()
    const scene = wrapper.get('article').element as HTMLElement
    observe(scene)
    expect(frames.size).toBe(1)
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(frames.size).toBe(0)
    expect(animations[0].cancel).toHaveBeenCalledOnce()
    const reveal = wrapper.get('section').element
    observe(reveal)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(0)
    expect(animate).toHaveBeenCalledOnce()

    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    expect(frames.size).toBe(1)
    flushFrame()
    expect(frames.size).toBe(0)
  })

  it('cleans old roots and ignores queued observer callbacks after disabling or unmounting', async () => {
    const add = vi.spyOn(window, 'addEventListener')
    const remove = vi.spyOn(window, 'removeEventListener')
    const documentRemove = vi.spyOn(document, 'removeEventListener')
    const { wrapper, enabled, replacement } = mountMotion(false)
    expect(sessions).toHaveLength(0)
    expect(add.mock.calls.filter(([event]) => event === 'scroll')).toHaveLength(0)
    enabled.value = true
    await nextTick()
    const firstSession = sessions[0]
    const oldScene = wrapper.get('figure').element as HTMLElement
    const oldReveal = wrapper.get('section').element
    observe(oldScene)
    flushFrame()
    replacement.value = true
    await nextTick()
    expect(firstSession.disconnect).toHaveBeenCalledOnce()
    expect(oldScene.style.getPropertyValue('--scene-rise')).toBe('')
    observe(oldScene, true, firstSession)
    observe(oldReveal, true, firstSession)
    expect(frames.size).toBe(0)
    expect(animate).not.toHaveBeenCalled()

    const secondSession = sessions[sessions.length - 1]
    const newScene = wrapper.get('figure').element as HTMLElement
    observe(newScene)
    enabled.value = false
    await nextTick()
    expect(frames.size).toBe(0)
    expect(secondSession.disconnect).toHaveBeenCalledOnce()
    observe(newScene, true, secondSession)
    expect(frames.size).toBe(0)
    expect(remove).toHaveBeenCalledWith('scroll', expect.any(Function))
    expect(remove).toHaveBeenCalledWith('resize', expect.any(Function))
    expect(documentRemove).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    enabled.value = true
    await nextTick()
    const finalSession = sessions[sessions.length - 1]
    observe(newScene)
    wrapper.unmount()
    expect(frames.size).toBe(0)
    expect(mediaListeners.size).toBe(0)
    observe(newScene, true, finalSession)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(0)
  })

  it('keeps entries readable and avoids scroll listeners when IntersectionObserver is unavailable', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const add = vi.spyOn(window, 'addEventListener')
    const { wrapper } = mountMotion()
    expect(wrapper.get('section').attributes('style')).toBeUndefined()
    expect(animate).not.toHaveBeenCalled()
    expect(add.mock.calls.filter(([event]) => event === 'scroll')).toHaveLength(0)
    window.dispatchEvent(new Event('scroll'))
    expect(frames.size).toBe(0)
  })

  it('keeps reveal content readable when WAAPI is unavailable while retaining scroll feedback', () => {
    Reflect.deleteProperty(HTMLElement.prototype, 'animate')
    const { wrapper } = mountMotion()
    const reveal = wrapper.get('section').element as HTMLElement
    expect(() => observe(reveal)).not.toThrow()
    expect(reveal.style.opacity).toBe('')
    expect(reveal.style.transform).toBe('')
    expect(animate).not.toHaveBeenCalled()
    const scene = wrapper.get('figure').element as HTMLElement
    observe(scene)
    flushFrame()
    expect(scene.style.getPropertyValue('--scene-rise')).not.toBe('')
  })
})
