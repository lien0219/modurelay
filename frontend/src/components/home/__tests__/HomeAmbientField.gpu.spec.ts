import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import HomeAmbientField from '../HomeAmbientField.vue'
import { createAmbientParticles } from '../ambientFieldGeometry'
import type { AmbientGpuFrame, AmbientGpuRenderer } from '../ambientGpuRenderer'

const { createRenderer } = vi.hoisted(() => ({ createRenderer: vi.fn() }))

vi.mock('../ambientGpuRenderer', () => ({ createAmbientGpuRenderer: createRenderer }))

const wrappers: VueWrapper[] = []
const hosts: HTMLElement[] = []
const frames = new Map<number, FrameRequestCallback>()
const idleTasks = new Map<number, IdleRequestCallback>()
const rendered: AmbientGpuFrame[] = []
const mediaQueries: { removeEventListener: ReturnType<typeof vi.fn> }[] = []
let frameId = 0
let hidden = false
let reduced = false
let finePointer = true
let scrollY = 0
let bounds = { width: 1440, height: 900 }
let motionListener: (() => void) | undefined
let pointerListener: (() => void) | undefined
let resizeCallback: ResizeObserverCallback
let disconnectResize: ReturnType<typeof vi.fn>
let failure: (() => void) | undefined
let gpuCount = 40960
let canvasArcs = 0
let context: {
  clearRect: ReturnType<typeof vi.fn>
  setTransform: ReturnType<typeof vi.fn>
  beginPath: () => void
  moveTo: () => void
  lineTo: () => void
  stroke: () => void
  arc: () => void
  fill: () => void
  globalAlpha: number
  fillStyle: string
  strokeStyle: string
  lineWidth: number
}
let renderer: AmbientGpuRenderer & {
  resize: ReturnType<typeof vi.fn>
  render: ReturnType<typeof vi.fn>
  dispose: ReturnType<typeof vi.fn>
}

function mountField(isDark = false) {
  const host = document.createElement('div')
  host.className = 'prism-home'
  document.body.append(host)
  hosts.push(host)
  const wrapper = mount(HomeAmbientField, { props: { isDark }, attachTo: host })
  wrappers.push(wrapper)
  return wrapper
}

function canvases(wrapper: VueWrapper) {
  const canvases = wrapper.findAll('canvas')
  return { fallback: canvases[0], gpu: canvases[1] }
}

function nextFrame(time: number) {
  const idleTask = idleTasks.entries().next().value
  if (idleTask) {
    idleTasks.delete(idleTask[0])
    idleTask[1]({ didTimeout: false, timeRemaining: () => 10 })
  }
  const callbacks = [...frames.values()]
  frames.clear()
  callbacks.forEach((callback) => callback(time))
}

function latestFrame() {
  return rendered[rendered.length - 1]
}

function scrollTo(y: number) {
  scrollY = y
  window.dispatchEvent(new Event('scroll'))
}

function movePointer(wrapper: VueWrapper, x: number, y: number, pointerType = 'mouse') {
  const event = new MouseEvent('pointermove', {
    clientX: x,
    clientY: y,
    bubbles: true,
    cancelable: true
  })
  Object.defineProperty(event, 'pointerType', { value: pointerType })
  wrapper.element.closest('.prism-home')?.dispatchEvent(event)
  return event
}

function deferredRenderer() {
  let resolve: (value: AmbientGpuRenderer | null) => void = () => {}
  const promise = new Promise<AmbientGpuRenderer | null>((complete) => { resolve = complete })
  createRenderer.mockImplementation((_canvas: HTMLCanvasElement, onFailure: () => void) => {
    failure = onFailure
    return promise
  })
  return { resolve }
}

beforeEach(() => {
  frameId = 0
  frames.clear()
  idleTasks.clear()
  rendered.length = 0
  mediaQueries.length = 0
  hidden = false
  reduced = false
  finePointer = true
  scrollY = 0
  bounds = { width: 1440, height: 900 }
  motionListener = undefined
  pointerListener = undefined
  failure = undefined
  gpuCount = 40960
  canvasArcs = 0
  disconnectResize = vi.fn()
  context = {
    clearRect: vi.fn(),
    setTransform: vi.fn(),
    beginPath: () => {},
    moveTo: () => {},
    lineTo: () => {},
    stroke: () => {},
    arc: () => { canvasArcs++ },
    fill: () => {},
    globalAlpha: 1,
    fillStyle: '',
    strokeStyle: '',
    lineWidth: 0
  }
  renderer = {
    get count() { return gpuCount },
    resize: vi.fn((width: number) => { gpuCount = width < 600 ? 12288 : 40960 }),
    render: vi.fn((frame: AmbientGpuFrame) => {
      // The host reuses frame, cycle, scroll and pointer objects in the animation loop.
      rendered.push({
        ...frame,
        cycle: { ...frame.cycle },
        scroll: { ...frame.scroll },
        pointer: frame.pointer ? { ...frame.pointer } : null
      })
    }),
    dispose: vi.fn()
  }
  createRenderer.mockReset()
  createRenderer.mockImplementation(async (_canvas: HTMLCanvasElement, onFailure: () => void) => {
    failure = onFailure
    return renderer
  })
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(
    context as unknown as CanvasRenderingContext2D
  )
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(
    () => ({ ...bounds, top: 0, bottom: bounds.height, left: 0, right: bounds.width, x: 0, y: 0 }) as DOMRect
  )
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  vi.spyOn(window, 'scrollY', 'get').mockImplementation(() => scrollY)
  vi.stubGlobal('innerHeight', 900)
  vi.stubGlobal('innerWidth', 1440)
  vi.stubGlobal('devicePixelRatio', 3)
  vi.stubGlobal('requestIdleCallback', vi.fn((callback: IdleRequestCallback) => {
    idleTasks.set(++frameId, callback)
    return frameId
  }))
  vi.stubGlobal('cancelIdleCallback', vi.fn((id: number) => { idleTasks.delete(id) }))
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
    frames.set(++frameId, callback)
    return frameId
  })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => { frames.delete(id) })
  vi.stubGlobal('matchMedia', vi.fn((query: string) => {
    const media = {
      get matches() { return query.includes('prefers-reduced-motion') ? reduced : finePointer },
      addEventListener: vi.fn((_event: string, callback: () => void) => {
        if (query.includes('prefers-reduced-motion')) motionListener = callback
        else pointerListener = callback
      }),
      removeEventListener: vi.fn()
    }
    mediaQueries.push(media)
    return media
  }))
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: ResizeObserverCallback) { resizeCallback = callback }
    observe = vi.fn()
    disconnect = disconnectResize
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  hosts.splice(0).forEach((host) => host.remove())
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeAmbientField GPU host', () => {
  it('defers GPU loading for reduced motion until animation is enabled', async () => {
    reduced = true
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    expect(createRenderer).not.toHaveBeenCalled()
    expect(canvasArcs).toBe(5200)
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expect(frames.size).toBe(0)
    reduced = false
    motionListener?.()
    await flushPromises()
    expect(createRenderer).toHaveBeenCalledOnce()
    nextFrame(34)
    expect(wrapper.attributes('data-renderer')).toBe('webgl')
    expect(renderer.render).toHaveBeenCalledOnce()
  })

  it('defers GPU loading while initially hidden and initializes on visibility', async () => {
    hidden = true
    const wrapper = mountField()
    await flushPromises()
    expect(createRenderer).not.toHaveBeenCalled()
    expect(frames.size).toBe(0)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(createRenderer).toHaveBeenCalledOnce()
    nextFrame(0)
    expect(wrapper.attributes('data-renderer')).toBe('webgl')
    expect(renderer.render).toHaveBeenCalledOnce()
  })

  it.each(['hidden', 'reduced'] as const)('cancels pending GPU work for %s without replacing a resumed renderer', async (preference) => {
    const pending = deferredRenderer()
    const wrapper = mountField()
    const signal = createRenderer.mock.calls[0][2] as AbortSignal
    if (preference === 'hidden') {
      hidden = true
      document.dispatchEvent(new Event('visibilitychange'))
    } else {
      reduced = true
      motionListener?.()
    }
    expect(signal.aborted).toBe(true)
    expect(createRenderer).toHaveBeenCalledOnce()
    createRenderer.mockResolvedValue(renderer)
    if (preference === 'hidden') {
      hidden = false
      document.dispatchEvent(new Event('visibilitychange'))
    } else {
      reduced = false
      motionListener?.()
    }
    await flushPromises()
    expect(createRenderer).toHaveBeenCalledTimes(2)
    nextFrame(0)
    expect(wrapper.attributes('data-renderer')).toBe('webgl')
    const late = { ...renderer, dispose: vi.fn() }
    pending.resolve(late)
    await flushPromises()
    expect(late.dispose).toHaveBeenCalledOnce()
    expect(renderer.dispose).not.toHaveBeenCalled()
    expect(wrapper.attributes('data-renderer')).toBe('webgl')
    nextFrame(34)
    expect(renderer.render).toHaveBeenCalledTimes(2)
  })

  it('keeps Canvas visible while initialization is pending, then switches to the resized GPU renderer', async () => {
    const pending = deferredRenderer()
    const wrapper = mountField()
    expect(canvases(wrapper).fallback.isVisible()).toBe(true)
    expect(canvases(wrapper).gpu.isVisible()).toBe(false)
    expect(createRenderer).toHaveBeenCalledWith(
      canvases(wrapper).gpu.element, expect.any(Function), expect.any(AbortSignal)
    )
    nextFrame(0)
    expect(canvasArcs).toBe(createAmbientParticles(1440).length)
    pending.resolve(renderer)
    await flushPromises()
    expect(canvases(wrapper).fallback.isVisible()).toBe(false)
    expect(canvases(wrapper).gpu.isVisible()).toBe(true)
    expect(wrapper.attributes('data-renderer')).toBe('webgl')
    const before = canvasArcs
    nextFrame(34)
    expect(renderer.resize).toHaveBeenCalledWith(1440, 900, 1.5)
    expect(wrapper.attributes('data-count')).toBe('40960')
    expect(renderer.render).toHaveBeenCalledOnce()
    expect(canvasArcs).toBe(before)
    expect(latestFrame()).toMatchObject({
      seconds: 0,
      cycle: { phase: 'scatter', shape: 'ai', reform: 0 },
      scroll: { velocity: 0, activity: 0 },
      pointer: null,
      isDark: false,
      reducedMotion: false,
      delta: 0
    })
    nextFrame(50)
    nextFrame(66)
    expect(renderer.render).toHaveBeenCalledOnce()
    nextFrame(68)
    expect(latestFrame().seconds).toBeCloseTo(0.034)
    expect(latestFrame().delta).toBeCloseTo(0.034)
    expect(frames.size).toBe(1)
  })

  it('updates the GPU budget diagnostic when the viewport crosses a responsive breakpoint', async () => {
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    bounds = { width: 390, height: 844 }
    resizeCallback([], {} as ResizeObserver)
    nextFrame(34)
    expect(renderer.resize).toHaveBeenLastCalledWith(390, 844, 1.5)
    expect(wrapper.attributes('data-count')).toBe('12288')
    expect(context.clearRect).not.toHaveBeenCalled()
  })

  it('passes batched scroll direction and valid mouse coordinates without input layout reads', async () => {
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    const readBounds = vi.mocked(HTMLElement.prototype.getBoundingClientRect)
    readBounds.mockClear()
    scrollTo(120)
    scrollTo(240)
    const event = movePointer(wrapper, 800, 320)
    expect(readBounds).not.toHaveBeenCalled()
    nextFrame(34)
    expect(readBounds).not.toHaveBeenCalled()
    expect(latestFrame().scroll.velocity).toBeGreaterThan(0)
    expect(latestFrame().scroll.activity).toBeGreaterThan(0)
    expect(latestFrame().pointer).toEqual({ x: 800, y: 320 })
    expect(wrapper.attributes('data-motion')).toBe('down')
    expect(event.defaultPrevented).toBe(false)
    scrollTo(230)
    nextFrame(68)
    expect(latestFrame().scroll.velocity).toBeLessThan(0)
    expect(wrapper.attributes('data-motion')).toBe('up')
    wrapper.element.closest('.prism-home')?.dispatchEvent(new Event('pointerleave'))
    nextFrame(102)
    expect(latestFrame().pointer).toBeNull()
    movePointer(wrapper, 400, 300, 'touch')
    nextFrame(136)
    expect(latestFrame().pointer).toBeNull()
  })

  it('disables coarse-pointer input while retaining scroll-linked GPU frames', async () => {
    finePointer = false
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    movePointer(wrapper, 400, 300)
    scrollTo(200)
    nextFrame(34)
    expect(latestFrame().pointer).toBeNull()
    expect(latestFrame().scroll.velocity).toBeGreaterThan(0)
    finePointer = true
    pointerListener?.()
    movePointer(wrapper, 400, 300)
    nextFrame(68)
    expect(latestFrame().pointer).toEqual({ x: 400, y: 300 })
  })

  it('pauses hidden tabs and resumes without advancing the idle clock by hidden wall time', async () => {
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    nextFrame(34)
    movePointer(wrapper, 700, 300)
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(frames.size).toBe(0)
    const count = rendered.length
    scrollTo(2500)
    nextFrame(6000)
    expect(rendered).toHaveLength(count)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    nextFrame(7000)
    expect(latestFrame().seconds).toBeCloseTo(0.034)
    expect(latestFrame().delta).toBe(0)
    expect(latestFrame().pointer).toBeNull()
    expect(latestFrame().scroll).toEqual({ velocity: 0, activity: 0 })
    expect(frames.size).toBe(1)
  })

  it('renders the complete static AI formation once for reduced motion and stops requesting frames', async () => {
    const wrapper = mountField()
    await flushPromises()
    reduced = true
    motionListener?.()
    nextFrame(0)
    expect(wrapper.attributes('data-count')).toBe('40960')
    expect(latestFrame()).toMatchObject({
      cycle: { shape: 'ai', phase: 'hold', reform: 1 },
      reducedMotion: true,
      pointer: null,
      scroll: { velocity: 0, activity: 0 }
    })
    expect(frames.size).toBe(0)
    scrollTo(1000)
    movePointer(wrapper, 720, 300)
    nextFrame(1000)
    expect(renderer.render).toHaveBeenCalledOnce()
    reduced = false
    motionListener?.()
    nextFrame(1100)
    expect(frames.size).toBe(1)
    for (let time = 1200; time <= 15100; time += 100) nextFrame(time)
    expect(latestFrame().cycle.shape).toBe('modurelay')
    movePointer(wrapper, 720, 300)
    scrollTo(1200)
    reduced = true
    motionListener?.()
    nextFrame(15200)
    expect(latestFrame()).toMatchObject({
      cycle: { shape: 'ai', phase: 'hold', reform: 1 },
      reducedMotion: true,
      pointer: null,
      scroll: { velocity: 0, activity: 0 }
    })
    expect(frames.size).toBe(0)
  })

  it('redraws the GPU immediately on either theme switch even when animation is stopped', async () => {
    const wrapper = mountField()
    await flushPromises()
    reduced = true
    motionListener?.()
    nextFrame(0)
    expect(renderer.render).toHaveBeenCalledOnce()
    await wrapper.setProps({ isDark: true })
    expect(renderer.render).toHaveBeenCalledTimes(2)
    expect(latestFrame().isDark).toBe(true)
    expect(latestFrame().delta).toBe(0)
    await wrapper.setProps({ isDark: false })
    expect(renderer.render).toHaveBeenCalledTimes(3)
    expect(latestFrame().isDark).toBe(false)
    expect(frames.size).toBe(0)
  })

  it('keeps the full Canvas fallback active when GPU support is unavailable', async () => {
    createRenderer.mockResolvedValue(null)
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    expect(wrapper.attributes('data-renderer')).toBe('canvas')
    expect(canvases(wrapper).fallback.isVisible()).toBe(true)
    expect(canvases(wrapper).gpu.isVisible()).toBe(false)
    expect(canvasArcs).toBe(createAmbientParticles(1440).length)
    expect(renderer.render).not.toHaveBeenCalled()
    expect(renderer.dispose).not.toHaveBeenCalled()
    expect(frames.size).toBe(1)
  })

  it('falls back to Canvas in the same frame when GPU rendering throws', async () => {
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    renderer.render.mockImplementationOnce(() => { throw new Error('draw failed') })
    expect(() => nextFrame(34)).not.toThrow()
    await flushPromises()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(wrapper.attributes('data-renderer')).toBe('canvas')
    expect(wrapper.attributes('data-count')).toBe('5200')
    expect(canvases(wrapper).fallback.isVisible()).toBe(true)
    expect(canvases(wrapper).gpu.isVisible()).toBe(false)
    expect(canvasArcs).toBe(5200)
    const before = renderer.render.mock.calls.length
    nextFrame(68)
    expect(renderer.render).toHaveBeenCalledTimes(before)
    expect(canvasArcs).toBe(10400)
    expect(frames.size).toBe(1)
  })

  it('rebuilds the resized Canvas fallback when GPU viewport allocation throws', async () => {
    const wrapper = mountField()
    await flushPromises()
    nextFrame(0)
    bounds = { width: 390, height: 844 }
    renderer.resize.mockImplementationOnce(() => { throw new Error('allocation failed') })
    resizeCallback([], {} as ResizeObserver)
    expect(() => nextFrame(34)).not.toThrow()
    await flushPromises()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(wrapper.attributes('data-renderer')).toBe('canvas')
    expect(wrapper.attributes('data-count')).toBe('1800')
    expect(canvases(wrapper).fallback.isVisible()).toBe(true)
    expect(canvases(wrapper).gpu.isVisible()).toBe(false)
    expect(canvases(wrapper).fallback.element.width).toBe(585)
    expect(canvases(wrapper).fallback.element.height).toBe(1266)
    expect(canvasArcs).toBe(1800)
    expect(renderer.render).toHaveBeenCalledOnce()
    expect(frames.size).toBe(1)
  })

  it('disposes a failed GPU context and rebuilds a complete static Canvas fallback', async () => {
    const wrapper = mountField()
    await flushPromises()
    reduced = true
    motionListener?.()
    nextFrame(0)
    expect(frames.size).toBe(0)
    failure?.()
    await flushPromises()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(canvases(wrapper).gpu.isVisible()).toBe(false)
    expect(frames.size).toBe(1)
    nextFrame(34)
    expect(wrapper.attributes('data-renderer')).toBe('canvas')
    expect(wrapper.attributes('data-count')).toBe('5200')
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expect(wrapper.attributes('data-phase')).toBe('hold')
    expect(canvasArcs).toBe(5200)
    expect(frames.size).toBe(0)
  })

  it('can start the GPU even when Canvas2D is unavailable', async () => {
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(null)
    const wrapper = mountField()
    expect(frames.size).toBe(0)
    await flushPromises()
    expect(canvases(wrapper).gpu.isVisible()).toBe(true)
    nextFrame(0)
    expect(renderer.resize).toHaveBeenCalledWith(1440, 900, 1.5)
    expect(renderer.render).toHaveBeenCalledOnce()
    expect(canvasArcs).toBe(0)
    expect(frames.size).toBe(1)
  })

  it('disposes a late initialization result after unmount without scheduling another frame', async () => {
    const pending = deferredRenderer()
    const wrapper = mountField()
    const signal = createRenderer.mock.calls[0][2] as AbortSignal
    expect(signal.aborted).toBe(false)
    nextFrame(0)
    const paints = context.clearRect.mock.calls.length
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    expect(frames.size).toBe(0)
    pending.resolve(renderer)
    await flushPromises()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(renderer.resize).not.toHaveBeenCalled()
    expect(renderer.render).not.toHaveBeenCalled()
    expect(frames.size).toBe(0)
    expect(context.clearRect).toHaveBeenCalledTimes(paints + 1)
  })

  it('releases the renderer, pending frames, observers and all interaction listeners on unmount', async () => {
    const removeWindow = vi.spyOn(window, 'removeEventListener')
    const removeDocument = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountField()
    const host = wrapper.element.closest('.prism-home') as HTMLElement
    const removePointer = vi.spyOn(host, 'removeEventListener')
    await flushPromises()
    nextFrame(0)
    const pending = [...frames.values()][0]
    const renders = rendered.length
    wrapper.unmount()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(frames.size).toBe(0)
    expect(disconnectResize).toHaveBeenCalledOnce()
    expect(removeWindow).toHaveBeenCalledWith('scroll', expect.any(Function))
    expect(removeWindow).toHaveBeenCalledWith('resize', expect.any(Function))
    expect(removeWindow).toHaveBeenCalledWith('blur', expect.any(Function))
    expect(removeDocument).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    for (const event of ['pointermove', 'pointerleave', 'pointercancel']) {
      expect(removePointer).toHaveBeenCalledWith(event, expect.any(Function))
    }
    mediaQueries.forEach((media) => {
      expect(media.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    })
    pending(1000)
    resizeCallback([], {} as ResizeObserver)
    scrollTo(1000)
    failure?.()
    expect(rendered).toHaveLength(renders)
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(frames.size).toBe(0)
  })
})
