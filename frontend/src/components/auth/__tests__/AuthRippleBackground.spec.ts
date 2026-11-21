import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import AuthRippleBackground from '../AuthRippleBackground.vue'

enableAutoUnmount(afterEach)
const frames = new Map<number, FrameRequestCallback>()
let sequence = 0
let hidden = false
let reduced = false
let onMotion: (() => void) | undefined
let onResize: (() => void) | undefined
let disconnect: ReturnType<typeof vi.fn>
let context: {
  clearRect: ReturnType<typeof vi.fn>
  setTransform: ReturnType<typeof vi.fn>
  beginPath: ReturnType<typeof vi.fn>
  moveTo: ReturnType<typeof vi.fn>
  arc: ReturnType<typeof vi.fn>
  fill: ReturnType<typeof vi.fn>
  fillStyle: string
  globalAlpha: number
}

function flushFrame(time = 0) {
  const callbacks = [...frames.values()]
  frames.clear()
  callbacks.forEach(callback => callback(time))
}

beforeEach(() => {
  frames.clear()
  sequence = 0
  hidden = false
  reduced = false
  onMotion = undefined
  onResize = undefined
  disconnect = vi.fn()
  context = {
    clearRect: vi.fn(), setTransform: vi.fn(), beginPath: vi.fn(),
    moveTo: vi.fn(), arc: vi.fn(), fill: vi.fn(), fillStyle: '', globalAlpha: 1
  }
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D)
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation(callback => {
    frames.set(++sequence, callback)
    return sequence
  })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(id => { frames.delete(id) })
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ width: 1440, height: 900 } as DOMRect)
  vi.stubGlobal('devicePixelRatio', 3)
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    get matches() { return reduced },
    addEventListener: vi.fn((_event, callback) => { onMotion = callback }),
    removeEventListener: vi.fn()
  })))
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => void) { onResize = callback }
    observe = vi.fn()
    disconnect = disconnect
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('authentication water background lifecycle', () => {
  it('uses a bounded canvas and batched particle paths without blocking pointer input', () => {
    const wrapper = mount(AuthRippleBackground, { props: { isDark: true } })
    expect(wrapper.attributes('aria-hidden')).toBe('true')
    flushFrame()
    const canvas = wrapper.get('canvas').element
    expect(canvas.width * canvas.height).toBeLessThanOrEqual(2_001_500)
    expect(Number(wrapper.attributes('data-particles'))).toBeLessThanOrEqual(4200)
    expect(context.arc.mock.calls.length).toBeGreaterThan(500)
    expect(context.fill.mock.calls.length).toBeLessThanOrEqual(12)
    expect(frames.size).toBe(1)
    const dimensions = context.setTransform.mock.calls.length
    onResize?.()
    flushFrame(40)
    expect(context.setTransform).toHaveBeenCalledTimes(dimensions)
    const click = new MouseEvent('pointerdown', { bubbles: true, cancelable: true })
    wrapper.element.parentElement?.dispatchEvent(click)
    expect(click.defaultPrevented).toBe(false)
  })

  it('pauses when hidden and releases its animation, observers and subscriptions on unmount', () => {
    const wrapper = mount(AuthRippleBackground, { props: { isDark: false } })
    flushFrame()
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(frames.size).toBe(0)
    const paints = context.clearRect.mock.calls.length
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    flushFrame(10000)
    expect(context.clearRect).toHaveBeenCalledTimes(paints + 1)
    wrapper.unmount()
    expect(frames.size).toBe(0)
    expect(disconnect).toHaveBeenCalledOnce()
    document.dispatchEvent(new Event('visibilitychange'))
    window.dispatchEvent(new Event('resize'))
    onMotion?.()
    expect(frames.size).toBe(0)
  })

  it('renders a still scene for reduced motion and updates theme without starting an idle loop', async () => {
    reduced = true
    const wrapper = mount(AuthRippleBackground, { props: { isDark: true } })
    flushFrame()
    expect(wrapper.attributes('data-mode')).toBe('static')
    expect(frames.size).toBe(0)
    const paints = context.clearRect.mock.calls.length
    await wrapper.setProps({ isDark: false })
    flushFrame(100)
    expect(context.clearRect).toHaveBeenCalledTimes(paints + 1)
    expect(frames.size).toBe(0)
    reduced = false
    onMotion?.()
    flushFrame(200)
    expect(wrapper.attributes('data-mode')).toBe('animated')
    expect(frames.size).toBe(1)
    reduced = true
    onMotion?.()
    flushFrame(300)
    expect(frames.size).toBe(0)
  })

  it('keeps a static scene for data saving and falls back when Canvas is unavailable', () => {
    Object.defineProperty(navigator, 'connection', { configurable: true, value: { saveData: true } })
    const wrapper = mount(AuthRippleBackground, { props: { isDark: true } })
    flushFrame()
    expect(wrapper.attributes('data-mode')).toBe('static')
    expect(Number(wrapper.attributes('data-particles'))).toBeLessThanOrEqual(1100)
    expect(frames.size).toBe(0)
    Reflect.deleteProperty(navigator, 'connection')
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockImplementation(() => { throw new Error('Canvas disabled') })
    const fallback = mount(AuthRippleBackground, { props: { isDark: false } })
    expect(fallback.attributes('data-mode')).toBe('fallback')
    expect(frames.size).toBe(0)
  })

  it('supports legacy media listeners and window resizing without ResizeObserver', () => {
    const add = vi.fn()
    const remove = vi.fn()
    vi.stubGlobal('ResizeObserver', undefined)
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true, addListener: add, removeListener: remove })))
    const wrapper = mount(AuthRippleBackground, { props: { isDark: true } })
    flushFrame()
    expect(add).toHaveBeenCalledOnce()
    window.dispatchEvent(new Event('resize'))
    flushFrame(100)
    expect(frames.size).toBe(0)
    wrapper.unmount()
    expect(remove).toHaveBeenCalledOnce()
  })
})
