import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useHomeAutoplay } from '../useHomeAutoplay'

let callback: IntersectionObserverCallback | undefined
let mediaListener: (() => void) | undefined
let connectionListener: (() => void) | undefined
let reduced: boolean
let saveData: boolean
let visibility: DocumentVisibilityState
let disconnect: ReturnType<typeof vi.fn>
let removeMedia: ReturnType<typeof vi.fn>
let removeConnection: ReturnType<typeof vi.fn>
const wrappers: VueWrapper[] = []
const originalConnection = Object.getOwnPropertyDescriptor(navigator, 'connection')

function setup(count = ref(3), suspended = ref(false)) {
  let playback!: ReturnType<typeof useHomeAutoplay>
  const wrapper = mount(defineComponent({
    setup() {
      const root = ref<HTMLElement | null>(null)
      playback = useHomeAutoplay(root, count, 1000, suspended)
      return () => h('div', { ref: root }, [h('button', 'First'), h('button', 'Second')])
    }
  }))
  wrappers.push(wrapper)
  return { wrapper, playback, count, suspended }
}

async function setVisible(value: boolean) {
  callback?.([{ isIntersecting: value }] as IntersectionObserverEntry[], {} as IntersectionObserver)
  await nextTick()
}

beforeEach(() => {
  vi.useFakeTimers()
  reduced = false
  saveData = false
  visibility = 'visible'
  callback = undefined
  mediaListener = undefined
  connectionListener = undefined
  disconnect = vi.fn()
  removeMedia = vi.fn()
  removeConnection = vi.fn()
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    get matches() { return reduced },
    addEventListener: vi.fn((_name: string, listener: () => void) => { mediaListener = listener }),
    removeEventListener: removeMedia
  })))
  vi.stubGlobal('IntersectionObserver', class {
    constructor(next: IntersectionObserverCallback) { callback = next }
    observe = vi.fn()
    disconnect = disconnect
  })
  Object.defineProperty(navigator, 'connection', { configurable: true, value: {
    get saveData() { return saveData },
    addEventListener: vi.fn((_name: string, listener: () => void) => { connectionListener = listener }),
    removeEventListener: removeConnection
  } })
})

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  if (originalConnection) Object.defineProperty(navigator, 'connection', originalConnection)
  else Reflect.deleteProperty(navigator, 'connection')
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('useHomeAutoplay', () => {
  it('cycles only while visible, wraps and restarts after manual selection', async () => {
    const { playback } = setup()
    expect(playback.isPlaying.value).toBe(false)
    await vi.advanceTimersByTimeAsync(3000)
    expect(playback.activeIndex.value).toBe(0)
    await setVisible(true)
    expect(playback.motionEnabled.value).toBe(true)
    await vi.advanceTimersByTimeAsync(1000)
    expect(playback.activeIndex.value).toBe(1)
    playback.select(2)
    const cycle = playback.cycle.value
    await vi.advanceTimersByTimeAsync(1000)
    expect(playback.activeIndex.value).toBe(0)
    expect(playback.cycle.value).toBeGreaterThan(cycle)
    playback.select(-1)
    playback.select(100)
    playback.select(Number.NaN)
    expect(playback.activeIndex.value).toBe(0)
  })

  it('pauses offscreen, in hidden tabs, for reduced motion and data saving', async () => {
    const { playback } = setup()
    await setVisible(true)
    for (const reason of ['offscreen', 'hidden', 'motion', 'data']) {
      if (reason === 'offscreen') await setVisible(false)
      if (reason === 'hidden') { visibility = 'hidden'; document.dispatchEvent(new Event('visibilitychange')) }
      if (reason === 'motion') { reduced = true; mediaListener?.() }
      if (reason === 'data') { saveData = true; connectionListener?.() }
      await nextTick()
      expect(playback.isPlaying.value).toBe(false)
      expect(playback.motionEnabled.value).toBe(false)
      const index = playback.activeIndex.value
      await vi.advanceTimersByTimeAsync(3000)
      expect(playback.activeIndex.value).toBe(index)
      if (reason === 'offscreen') await setVisible(true)
      if (reason === 'hidden') { visibility = 'visible'; document.dispatchEvent(new Event('visibilitychange')) }
      if (reason === 'motion') { reduced = false; mediaListener?.() }
      if (reason === 'data') { saveData = false; connectionListener?.() }
      await nextTick()
      expect(playback.isPlaying.value).toBe(true)
    }
  })

  it('pauses for mouse hover and keyboard focus without treating touch as hover', async () => {
    const { wrapper, playback } = setup()
    await setVisible(true)
    playback.onPointerEnter({ pointerType: 'touch' } as PointerEvent)
    expect(playback.hovered.value).toBe(false)
    playback.onPointerEnter({ pointerType: 'mouse' } as PointerEvent)
    expect(playback.isPlaying.value).toBe(false)
    playback.hovered.value = false
    playback.focused.value = true
    const second = wrapper.findAll('button')[1].element
    playback.onFocusOut({ relatedTarget: second } as unknown as FocusEvent)
    expect(playback.focused.value).toBe(true)
    playback.onFocusOut({ relatedTarget: document.body } as unknown as FocusEvent)
    expect(playback.isPlaying.value).toBe(true)
  })

  it('clamps selection when the reactive scene count shrinks and never cycles empty lists', async () => {
    const { playback, count } = setup()
    await setVisible(true)
    playback.select(2)
    count.value = 1
    await nextTick()
    expect(playback.activeIndex.value).toBe(0)
    expect(playback.isPlaying.value).toBe(false)
    count.value = 0
    await nextTick()
    playback.select(1)
    expect(playback.activeIndex.value).toBe(0)
    count.value = 3
    await nextTick()
    expect(playback.isPlaying.value).toBe(true)
  })

  it('keeps the current workload stable while an associated teleported menu is open', async () => {
    const { playback, suspended } = setup()
    await setVisible(true)
    playback.select(1)
    suspended.value = true
    playback.onFocusOut({ relatedTarget: document.body } as unknown as FocusEvent)
    playback.hovered.value = false
    await vi.advanceTimersByTimeAsync(4000)
    expect(playback.activeIndex.value).toBe(1)
    expect(vi.getTimerCount()).toBe(0)
    suspended.value = false
    await vi.advanceTimersByTimeAsync(1000)
    expect(playback.activeIndex.value).toBe(2)
  })

  it('keeps manual selection available without observation or motion APIs', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    vi.stubGlobal('matchMedia', undefined)
    const { playback } = setup()
    playback.select(2)
    await vi.advanceTimersByTimeAsync(4000)
    expect(playback.activeIndex.value).toBe(2)
    expect(playback.motionEnabled.value).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('cleans up listeners, observers and pending timers; stale callbacks cannot restart it', async () => {
    const removeDocument = vi.spyOn(document, 'removeEventListener')
    const { wrapper, playback } = setup()
    await setVisible(true)
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(disconnect).toHaveBeenCalled()
    expect(removeMedia).toHaveBeenCalledWith('change', expect.any(Function))
    expect(removeConnection).toHaveBeenCalledWith('change', expect.any(Function))
    expect(removeDocument).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    await setVisible(true)
    mediaListener?.()
    connectionListener?.()
    expect(playback.isPlaying.value).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
  })
})
