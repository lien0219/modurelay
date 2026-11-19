import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, shallowRef, type ComputedRef } from 'vue'
import { useActivityAmbience } from '../useActivityAmbience'

interface ObserverFixture {
  callback: IntersectionObserverCallback
  observe: ReturnType<typeof vi.fn>
  disconnect: ReturnType<typeof vi.fn>
}

const observers: ObserverFixture[] = []
const originalConnection = Object.getOwnPropertyDescriptor(navigator, 'connection')
let hidden = false
let media: EventTarget & { matches: boolean }
let connection: EventTarget & { saveData: boolean }

enableAutoUnmount(afterEach)

beforeEach(() => {
  observers.length = 0
  hidden = false
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  media = Object.assign(new EventTarget(), { matches: false })
  connection = Object.assign(new EventTarget(), { saveData: false })
  vi.stubGlobal('matchMedia', vi.fn(() => media))
  Object.defineProperty(navigator, 'connection', { configurable: true, get: () => connection })
  vi.stubGlobal('IntersectionObserver', vi.fn(function (callback: IntersectionObserverCallback) {
    const observer = { callback, observe: vi.fn(), disconnect: vi.fn() }
    observers.push(observer)
    return observer
  }))
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  if (originalConnection) Object.defineProperty(navigator, 'connection', originalConnection)
  else Reflect.deleteProperty(navigator, 'connection')
})

function mountAmbience(element: HTMLElement | null = document.createElement('section')) {
  const target = shallowRef<HTMLElement | null>(element)
  let ambienceActive!: ComputedRef<boolean>
  const wrapper = mount(defineComponent({
    setup() {
      ambienceActive = useActivityAmbience(target).ambienceActive
      return () => h('div')
    },
  }))
  return { wrapper, target, active: () => ambienceActive.value }
}

function intersect(observer: ObserverFixture, target: HTMLElement, isIntersecting: boolean) {
  observer.callback([{ target, isIntersecting } as IntersectionObserverEntry], observer as unknown as IntersectionObserver)
}

describe('useActivityAmbience', () => {
  it('enables decorative animation only while its target intersects a visible document', () => {
    const state = mountAmbience()
    expect(state.active()).toBe(false)
    expect(observers[0].observe).toHaveBeenCalledWith(state.target.value)
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(true)
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(state.active()).toBe(false)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    expect(state.active()).toBe(true)
    intersect(observers[0], state.target.value!, false)
    expect(state.active()).toBe(false)
  })

  it('honors initial and live reduced-motion preferences', () => {
    media.matches = true
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(false)
    media.matches = false
    media.dispatchEvent(new Event('change'))
    expect(state.active()).toBe(true)
    media.matches = true
    media.dispatchEvent(new Event('change'))
    expect(state.active()).toBe(false)
  })

  it('applies the newest intersection when a notification batches several changes for the same target', () => {
    const state = mountAmbience()
    observers[0].callback([
      { target: state.target.value, isIntersecting: true },
      { target: state.target.value, isIntersecting: false },
    ] as IntersectionObserverEntry[], observers[0] as unknown as IntersectionObserver)
    expect(state.active()).toBe(false)
  })

  it('honors initial and live save-data preferences', () => {
    connection.saveData = true
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(false)
    connection.saveData = false
    connection.dispatchEvent(new Event('change'))
    expect(state.active()).toBe(true)
    connection.saveData = true
    connection.dispatchEvent(new Event('change'))
    expect(state.active()).toBe(false)
  })

  it('waits for a loading target and observes replacement stages without accepting stale callbacks', async () => {
    const state = mountAmbience(null)
    expect(state.active()).toBe(false)
    expect(observers).toHaveLength(0)
    const first = document.createElement('section')
    state.target.value = first
    await nextTick()
    intersect(observers[0], first, true)
    expect(state.active()).toBe(true)
    const second = document.createElement('section')
    state.target.value = second
    await nextTick()
    expect(observers[0].disconnect).toHaveBeenCalledOnce()
    expect(observers[1].observe).toHaveBeenCalledWith(second)
    expect(state.active()).toBe(false)
    intersect(observers[0], first, true)
    expect(state.active()).toBe(false)
    intersect(observers[1], second, true)
    expect(state.active()).toBe(true)
    state.target.value = null
    await nextTick()
    expect(observers[1].disconnect).toHaveBeenCalledOnce()
    expect(state.active()).toBe(false)
  })

  it('supports legacy media listeners and removes them on unmount', () => {
    let listener: (() => void) | undefined
    const legacyMedia = {
      matches: false,
      addListener: vi.fn((callback: () => void) => { listener = callback }),
      removeListener: vi.fn(),
    }
    vi.stubGlobal('matchMedia', vi.fn(() => legacyMedia))
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(true)
    legacyMedia.matches = true
    listener?.()
    expect(state.active()).toBe(false)
    state.wrapper.unmount()
    expect(legacyMedia.removeListener).toHaveBeenCalledWith(listener)
  })

  it('disconnects observers and removes all modern event listeners on unmount', () => {
    const visibilityRemoval = vi.spyOn(document, 'removeEventListener')
    const mediaRemoval = vi.spyOn(media, 'removeEventListener')
    const connectionRemoval = vi.spyOn(connection, 'removeEventListener')
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(true)
    state.wrapper.unmount()
    expect(state.active()).toBe(false)
    expect(observers[0].disconnect).toHaveBeenCalledOnce()
    expect(visibilityRemoval).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    expect(mediaRemoval).toHaveBeenCalledWith('change', expect.any(Function))
    expect(connectionRemoval).toHaveBeenCalledWith('change', expect.any(Function))
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(false)
  })

  it('keeps a static decoration when IntersectionObserver is unavailable', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const state = mountAmbience()
    expect(state.active()).toBe(false)
    state.wrapper.unmount()
  })

  it('supports browsers without matchMedia or connection APIs', () => {
    vi.stubGlobal('matchMedia', undefined)
    Object.defineProperty(navigator, 'connection', { configurable: true, get: () => undefined })
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(true)
    state.wrapper.unmount()
  })

  it('does not enable animation when the document is initially hidden', () => {
    hidden = true
    const state = mountAmbience()
    intersect(observers[0], state.target.value!, true)
    expect(state.active()).toBe(false)
  })
})
