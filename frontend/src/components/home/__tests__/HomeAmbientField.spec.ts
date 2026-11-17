import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadAmbientAnimalFixture } from './ambientAnimalFixture'
import { mount, type VueWrapper } from '@vue/test-utils'
import HomeAmbientField from '../HomeAmbientField.vue'
import {
  AMBIENT_SHAPES,
  AMBIENT_SHAPE_SECONDS,
  advanceAmbientPosition,
  advanceAmbientScroll,
  createAmbientParticles,
  getAmbientCycle,
  getAmbientOpacity,
  getAmbientPoint,
  getAmbientPointerOffset,
  getAmbientProjection,
  type AmbientCycle,
  type AmbientPoint,
  type AmbientProjection
} from '../ambientFieldGeometry'

type PaintedPoint = { x: number; y: number; radius: number; color: string; opacity: number }

const wrappers: VueWrapper[] = []
const hosts: HTMLElement[] = []
const frames = new Map<number, FrameRequestCallback>()
const idleTasks = new Map<number, IdleRequestCallback>()
const painted: PaintedPoint[] = []
const canvasPaints = new Map<HTMLCanvasElement, PaintedPoint[]>()
let frameId = 0
let hidden = false
let reduced = false
let finePointer = true
let scrollY = 0
let motionListener: (() => void) | undefined
let pointerListener: (() => void) | undefined
let resizeCallback: ResizeObserverCallback
let disconnectResize: ReturnType<typeof vi.fn>
let createIntersection: ReturnType<typeof vi.fn>
let bounds: { width: number; height: number; top: number; bottom: number }
let colors: { accent: string; border: string; ink: string }
let context: {
  clearRect: ReturnType<typeof vi.fn>
  setTransform: ReturnType<typeof vi.fn>
  beginPath: () => void
  moveTo: (x: number, y: number) => void
  lineTo: (x: number, y: number) => void
  stroke: () => void
  arc: (x: number, y: number, radius: number) => void
  fill: () => void
  globalAlpha: number
  fillStyle: string
  strokeStyle: string
  lineWidth: number
}
let fills = 0
let strokes = 0

beforeAll(loadAmbientAnimalFixture)

function clearPaints() {
  painted.length = 0
  canvasPaints.forEach((points) => {
    points.length = 0
  })
}

function pointsFor(wrapper: VueWrapper) {
  return canvasPaints.get(wrapper.get('canvas').element)!
}

function closestPoint(points: PaintedPoint[], target: { x: number; y: number }) {
  let closest = points[0]
  let distance = Infinity
  for (const point of points) {
    const candidate = (point.x - target.x) ** 2 + (point.y - target.y) ** 2
    if (candidate < distance) {
      closest = point
      distance = candidate
    }
  }
  return closest
}

function expectStaticAi(wrapper: VueWrapper) {
  const points = pointsFor(wrapper)
  const particles = createAmbientParticles(1440)
  const bins = new Map<string, PaintedPoint[]>()
  for (const point of points) {
    const key = `${Math.floor(point.x)}:${Math.floor(point.y)}`
    const bin = bins.get(key)
    if (bin) bin.push(point)
    else bins.set(key, [point])
  }
  let maxError = 0
  for (const particle of particles) {
    const target = getAmbientPoint(particle, 1440, 900, 5)
    let error = Infinity
    for (let x = -1; x <= 1; x++) {
      for (let y = -1; y <= 1; y++) {
        for (const point of bins.get(`${Math.floor(target.x) + x}:${Math.floor(target.y) + y}`) ?? []) {
          error = Math.min(error, Math.hypot(point.x - target.x, point.y - target.y))
        }
      }
    }
    maxError = Math.max(maxError, error)
  }
  expect(points).toHaveLength(particles.length)
  // The drawing buffers intentionally quantize coordinates to Float32.
  expect(maxError).toBeLessThan(0.001)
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

function scrollTo(y: number) {
  scrollY = y
  window.dispatchEvent(new Event('scroll'))
}

beforeEach(() => {
  frameId = 0
  frames.clear()
  idleTasks.clear()
  painted.length = 0
  canvasPaints.clear()
  fills = 0
  strokes = 0
  hidden = false
  reduced = false
  finePointer = true
  scrollY = 0
  motionListener = undefined
  pointerListener = undefined
  bounds = { width: 1440, height: 900, top: 0, bottom: 900 }
  colors = { accent: 'rgb(39, 139, 85)', border: 'rgb(223, 230, 222)', ink: 'rgb(31, 43, 36)' }
  function createContext(output: PaintedPoint[]) {
    const path: { x: number; y: number; radius: number }[] = []
    const current = {
      clearRect: vi.fn(),
      setTransform: vi.fn(),
      beginPath: () => {
        path.length = 0
      },
      moveTo: () => {},
      lineTo: () => {},
      stroke: () => {
        strokes++
      },
      arc: (x: number, y: number, radius: number) => {
        path.push({ x, y, radius })
      },
      fill: () => {
        fills++
        for (const point of path) {
          const snapshot = { ...point, color: current.fillStyle, opacity: current.globalAlpha }
          painted.push(snapshot)
          output.push(snapshot)
        }
      },
      globalAlpha: 1,
      fillStyle: '',
      strokeStyle: '',
      lineWidth: 0
    }
    return current
  }
  context = createContext([])
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (this: HTMLCanvasElement) {
    const output: PaintedPoint[] = []
    canvasPaints.set(this, output)
    const current = createContext(output)
    if (canvasPaints.size === 1) context = current
    return current as unknown as CanvasRenderingContext2D
  })
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(
    () => ({ ...bounds, left: 0, right: bounds.width, x: 0, y: bounds.top }) as DOMRect
  )
  vi.spyOn(window, 'getComputedStyle').mockImplementation(
    () =>
      ({
        color: colors.accent,
        getPropertyValue: (name: string) => {
          if (name === '--home-accent') return colors.accent
          if (name === '--prism-border') return colors.border
          if (name === '--prism-text') return colors.ink
          return ''
        }
      }) as CSSStyleDeclaration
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
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
    frames.delete(id)
  })
  vi.stubGlobal(
    'matchMedia',
    vi.fn((query: string) => ({
      get matches() {
        return query.includes('prefers-reduced-motion') ? reduced : finePointer
      },
      addEventListener: vi.fn((_event, callback) => {
        if (query.includes('prefers-reduced-motion')) motionListener = callback
        else pointerListener = callback
      }),
      removeEventListener: vi.fn()
    }))
  )
  createIntersection = vi.fn()
  vi.stubGlobal('IntersectionObserver', createIntersection)
  disconnectResize = vi.fn()
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: ResizeObserverCallback) {
        resizeCallback = callback
      }
      observe = vi.fn()
      disconnect = disconnectResize
    }
  )
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  hosts.splice(0).forEach((host) => host.remove())
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('HomeAmbientField idle preparation', () => {
  it('prepares the next complete shape in separate idle tasks after its first paint', () => {
    const decode = vi.spyOn(window, 'atob')
    mountField()
    expect(idleTasks.size).toBe(0)
    nextFrame(0)
    expect(idleTasks.size).toBe(1)
    expect(decode).not.toHaveBeenCalled()
    nextFrame(34)
    expect(idleTasks.size).toBe(1)
    expect(decode).not.toHaveBeenCalled()
    nextFrame(68)
    expect(idleTasks.size).toBe(1)
    expect(decode).toHaveBeenCalledOnce()
    for (let time = 102; time <= 238; time += 34) nextFrame(time)
    expect(decode).toHaveBeenCalledTimes(5)
    expect(idleTasks.size).toBe(0)
  })

  it('cancels preparation while hidden, for reduced motion and after unmount', () => {
    bounds = { width: 390, height: 844, top: 0, bottom: 844 }
    const wrapper = mountField()
    nextFrame(0)
    expect(idleTasks.size).toBe(1)
    const stale = [...idleTasks.values()][0]
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(idleTasks.size).toBe(0)
    stale({ didTimeout: false, timeRemaining: () => 10 })
    expect(idleTasks.size).toBe(0)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    nextFrame(100)
    expect(idleTasks.size).toBe(1)
    reduced = true
    motionListener?.()
    expect(idleTasks.size).toBe(0)
    nextFrame(134)
    expect(idleTasks.size).toBe(0)
    reduced = false
    motionListener?.()
    nextFrame(168)
    expect(idleTasks.size).toBe(1)
    const pending = [...idleTasks.values()][0]
    wrapper.unmount()
    expect(idleTasks.size).toBe(0)
    pending({ didTimeout: false, timeRemaining: () => 10 })
    expect(idleTasks.size).toBe(0)
    expect(frames.size).toBe(0)
  })
})

describe('ambient particle geometry', () => {
  it('bounds deterministic particle budgets for phones and ultra-wide screens', () => {
    expect(createAmbientParticles(390)).toHaveLength(1800)
    expect(createAmbientParticles(800)).toHaveLength(3200)
    expect(createAmbientParticles(1440)).toHaveLength(5200)
    expect(createAmbientParticles(2400)).toHaveLength(6800)
    expect(createAmbientParticles(5000)).toHaveLength(6800)
    const first = createAmbientParticles(1440)
    const second = createAmbientParticles(1440)
    expect(first[0].clouds).toBe(second[0].clouds)
    expect(first.map(({ spreadX, spreadY, size }) => [spreadX, spreadY, size])).toEqual(
      second.map(({ spreadX, spreadY, size }) => [spreadX, spreadY, size])
    )
  })

  it('cycles all seven letter and animal clouds with a four-second hold', () => {
    expect(AMBIENT_SHAPES).toEqual([
      'ai',
      'modurelay',
      'lion',
      'tiger',
      'leopard',
      'elephant',
      'eagle'
    ])
    expect(AMBIENT_SHAPE_SECONDS).toBe(9)
    expect(AMBIENT_SHAPES.map((_, index) => getAmbientCycle(index * 9 + 5).shape)).toEqual(
      AMBIENT_SHAPES
    )
    expect([0, 2, 3.5, 7.499, 8].map((time) => getAmbientCycle(time).phase)).toEqual([
      'scatter',
      'reform',
      'hold',
      'hold',
      'scatter'
    ])
    const particles = createAmbientParticles(1440)
    const shapes = AMBIENT_SHAPES.map((shape) =>
      particles.map((particle) =>
        getAmbientPoint(particle, 1440, 900, 4, { phase: 'hold', shape, reform: 1 })
      )
    )
    for (let a = 0; a < shapes.length; a++) {
      for (let b = a + 1; b < shapes.length; b++) {
        const distance = shapes[a].reduce((sum, point, index) => {
          const other = shapes[b][index]
          return sum + Math.hypot(point.x - other.x, point.y - other.y)
        }, 0)
        expect(distance / particles.length).toBeGreaterThan(10)
      }
    }
  })

  it('projects every surface point during hold, including indices formerly left as dust', () => {
    for (const width of [390, 1440, 2400]) {
      const particles = createAmbientParticles(width)
      for (let shape = 0; shape < AMBIENT_SHAPES.length; shape++) {
        const id = AMBIENT_SHAPES[shape]
        const cloud = particles[0].clouds[id]
        const scale = Math.min(width * 0.88, (900 * 0.76) / cloud.aspect, 1380)
        const points = particles.map((particle) =>
          getAmbientPoint(particle, width, 900, shape * 9 + 5)
        )
        let maxProjectionError = 0
        for (let index = 0; index < points.length; index++) {
          const point = points[index]
          const source = index * 3
          const perspective = 2.8 / (2.8 - (cloud.positions[source + 2] - 0.07))
          maxProjectionError = Math.max(
            maxProjectionError,
            Math.abs(point.x - (width * 0.5 + cloud.positions[source] * scale * perspective)),
            Math.abs(point.y - (900 * 0.55 + cloud.positions[source + 1] * scale * perspective))
          )
        }
        expect(maxProjectionError).toBeLessThan(1e-8)
        expect(points.every((point) => Number.isFinite(point.x + point.y + point.radius))).toBe(true)
        expect(points.every((point) => point.x >= 0 && point.x <= width && point.y > 0 && point.y < 900)).toBe(true)
        expect(points.every((point) => point.opacity >= 0 && point.opacity <= 1)).toBe(true)
        expect(points.every((point) => point.shade !== undefined && point.shade >= 0 && point.shade <= 1)).toBe(true)
      }
    }
  })

  it('retains full-width scatter and deterministic hold geometry for a fixed camera pose', () => {
    for (const width of [390, 1440, 2400]) {
      const particles = createAmbientParticles(width)
      const scattered = particles.map((particle) => getAmbientPoint(particle, width, 900, 0))
      expect(Math.min(...scattered.map((point) => point.x))).toBeLessThan(width * 0.1)
      expect(Math.max(...scattered.map((point) => point.x))).toBeGreaterThan(width * 0.9)
      let stable = true
      for (let shape = 0; shape < AMBIENT_SHAPES.length; shape++) {
        for (const particle of particles) {
          const start = getAmbientPoint(particle, width, 900, shape * 9 + 3.5)
          const middle = getAmbientPoint(particle, width, 900, shape * 9 + 5.5)
          const end = getAmbientPoint(particle, width, 900, shape * 9 + 7.499)
          stable &&= start.x === middle.x && start.y === middle.y && start.x === end.x && start.y === end.y
        }
      }
      expect(stable).toBe(true)
      expect(particles.every(({ size }) => size >= 0.95 && size <= 1.5)).toBe(true)
    }
  })

  it('projects real depth with coherent rigid rotations and shades transformed surface normals', () => {
    const base = createAmbientParticles(1440)[0]
    const cloud = {
      positions: new Float32Array([0.25, 0, 0.07, 0.25, 0, 0.27]),
      normals: new Float32Array([0, 0, 1, 0, 0, 1]),
      tones: new Float32Array([1, 1]),
      aspect: 1
    }
    const particle = { ...base, index: 0, clouds: { ...base.clouds, ai: cloud } }
    const hold: AmbientCycle = { shape: 'ai', phase: 'hold', reform: 1 }
    const output: AmbientPoint = { x: 0, y: 0, radius: 0, opacity: 0, trail: 0 }
    const front = { ...getAmbientPoint(particle, 1000, 1000, 5, hold, output) }
    const near = getAmbientPoint({ ...particle, index: 1 }, 1000, 1000, 5, hold, output)
    expect(front.x).toBeCloseTo(690, 4)
    expect(front.y).toBeCloseTo(550, 4)
    expect(near.x).toBeGreaterThan(front.x)
    expect(near.radius).toBeGreaterThan(front.radius)
    const side: AmbientProjection = { sinYaw: 1, cosYaw: 0, sinPitch: 0, cosPitch: 1 }
    const turned = getAmbientPoint(particle, 1000, 1000, 5, hold, output, side)
    expect(turned.x).toBeCloseTo(500, 4)
    expect(turned.y).toBeCloseTo(550, 4)
    expect(turned.shade).toBeLessThan(front.shade!)
    const pitched: AmbientProjection = { sinYaw: 0, cosYaw: 1, sinPitch: 1, cosPitch: 0 }
    const raised = getAmbientPoint({ ...particle, index: 1 }, 1000, 1000, 5, hold, output, pitched)
    expect(raised.x).toBeCloseTo(690, 4)
    expect(raised.y).toBeCloseTo(398, 4)
    // Camera orientation changes geometry and illumination together, without modifying source points.
    expect(cloud.positions).toEqual(new Float32Array([0.25, 0, 0.07, 0.25, 0, 0.27]))
  })

  it('bounds the micro rotation, smooths time continuously and clamps pointer parallax', () => {
    const output: AmbientProjection = { sinYaw: 0, cosYaw: 1, sinPitch: 0, cosPitch: 1 }
    expect(getAmbientProjection(0, 0, 0, output)).toBe(output)
    expect(output).toEqual({ sinYaw: 0, cosYaw: 1, sinPitch: 0, cosPitch: 1 })
    expect(getAmbientProjection(17, 100, -100)).toEqual(getAmbientProjection(17, 1, -1))
    let maxChange = 0
    for (let frame = 0; frame < 63 * 30; frame++) {
      const previous = { ...output }
      getAmbientProjection(frame / 30, 0.4, -0.3, output)
      expect(Math.hypot(output.sinYaw, output.cosYaw)).toBeCloseTo(1, 12)
      expect(Math.hypot(output.sinPitch, output.cosPitch)).toBeCloseTo(1, 12)
      expect(Math.abs(Math.atan2(output.sinYaw, output.cosYaw))).toBeLessThanOrEqual(0.12)
      expect(Math.abs(Math.atan2(output.sinPitch, output.cosPitch))).toBeLessThanOrEqual(0.057)
      if (frame > 0) maxChange = Math.max(maxChange, Math.abs(output.sinYaw - previous.sinYaw), Math.abs(output.sinPitch - previous.sinPitch))
    }
    expect(maxChange).toBeLessThan(0.001)
  })

  it('keeps morphs continuous at stage and shape boundaries including the full loop', () => {
    const particles = createAmbientParticles(1440)
    for (let shape = 0; shape < AMBIENT_SHAPES.length; shape++) {
      for (const boundary of [1.5, 3.5, 7.5, 9]) {
        const seconds = shape * 9 + boundary
        for (const particle of particles) {
          const before = getAmbientPoint(particle, 1440, 900, seconds - 0.001, undefined, undefined, getAmbientProjection(seconds - 0.001))
          const after = getAmbientPoint(particle, 1440, 900, seconds + 0.001, undefined, undefined, getAmbientProjection(seconds + 0.001))
          expect(Math.hypot(before.x - after.x, before.y - after.y)).toBeLessThan(1)
        }
      }
    }
  })

  it('reuses caller-owned cycle, point and pointer vectors in the animation path', () => {
    const cycle: AmbientCycle = { phase: 'scatter', shape: 'ai', reform: 0 }
    const point: AmbientPoint = { x: 0, y: 0, radius: 0, opacity: 0, trail: 0 }
    const projection = getAmbientProjection(0)
    const offset = { x: 0, y: 0 }
    expect(getAmbientCycle(12, cycle)).toBe(cycle)
    expect(getAmbientPoint(createAmbientParticles(1440)[0], 1440, 900, 12, cycle, point)).toBe(
      point
    )
    expect(getAmbientPointerOffset(point, null, 1440, offset)).toBe(offset)
    expect(getAmbientProjection(12, 0, 0, projection)).toBe(projection)
  })

  it('softens particles behind the copy without clearing a central band', () => {
    const particle = createAmbientParticles(1440)[0]
    const center = getAmbientOpacity(particle, 1440, 900, 720, 270)
    const edge = getAmbientOpacity(particle, 1440, 900, 120, 270)
    const below = getAmbientOpacity(particle, 1440, 900, 720, 750)
    expect(center).toBeGreaterThan(0.1)
    expect(center).toBeLessThan(edge)
    expect(below).toBeGreaterThan(center)
  })

  it('limits pointer repulsion to a bounded local outward flow', () => {
    const point = { x: 500, y: 500 }
    const close = getAmbientPointerOffset(point, { x: 480, y: 500 }, 1440)
    expect(close.x).toBeGreaterThan(0)
    expect(Math.hypot(close.x, close.y)).toBeLessThan(10)
    expect(getAmbientPointerOffset(point, { x: 100, y: 100 }, 1440)).toEqual({ x: 0, y: 0 })
    expect(getAmbientPointerOffset(point, null, 1440)).toEqual({ x: 0, y: 0 })
    const coincident = getAmbientPointerOffset(point, point, 1440)
    expect(Number.isFinite(coincident.x + coincident.y)).toBe(true)
    for (let angle = 0; angle < Math.PI * 2; angle += 0.2) {
      const offset = getAmbientPointerOffset(
        point,
        { x: 500 + Math.cos(angle), y: 500 + Math.sin(angle) },
        1440
      )
      expect(Math.hypot(offset.x, offset.y)).toBeLessThan(10)
    }
  })

  it('smooths scroll direction changes, bounds speed and decays back to idle', () => {
    const motion = { velocity: 0, activity: 0 }
    expect(advanceAmbientScroll(motion, 0.034, 150)).toBe(motion)
    expect(motion.velocity).toBeGreaterThan(0)
    for (let index = 0; index < 20; index++) advanceAmbientScroll(motion, 0.034, 150)
    expect(motion.velocity).toBeLessThanOrEqual(480)
    const before = motion.velocity
    advanceAmbientScroll(motion, 0.034, -150)
    expect(motion.velocity).toBeLessThan(before)
    expect(motion.velocity).toBeGreaterThan(-480)
    for (let index = 0; index < 20; index++) advanceAmbientScroll(motion, 0.034, -150)
    expect(motion.velocity).toBeLessThan(-400)
    for (let index = 0; index < 150; index++) advanceAmbientScroll(motion, 0.034, 0)
    expect(Math.abs(motion.velocity)).toBeLessThan(0.01)
    expect(motion.activity).toBeLessThan(0.001)
  })

  it('honors one small reverse input after fast scrolling and keeps the new direction while coasting', () => {
    for (const reverse of [-10, -120, 10, 120]) {
      const motion = { velocity: reverse < 0 ? 480 : -480, activity: 1 }
      const particle = createAmbientParticles(1440)[0]
      const position = { x: 720, y: 450, pointerX: 0, pointerY: 0 }
      const target: AmbientPoint = { x: 720, y: 450, radius: 1, opacity: 1, trail: 0 }
      advanceAmbientScroll(motion, 0.033, reverse)
      expect(Math.sign(motion.velocity)).toBe(Math.sign(reverse))
      advanceAmbientPosition(position, target, particle, 900, 0.033, motion)
      expect(Math.abs(position.y - 450)).toBeLessThan(18)
      for (let frame = 0; frame < 60; frame++) {
        advanceAmbientScroll(motion, 0.033, 0)
        expect(Math.sign(motion.velocity)).toBe(Math.sign(reverse))
      }
    }
  })

  it('tracks every slowly rotating cloud for over three seconds of each hold in the full 63-second cycle', () => {
    const particles = createAmbientParticles(1440)
    const cycle: AmbientCycle = { phase: 'scatter', shape: 'ai', reform: 0 }
    const target: AmbientPoint = { x: 0, y: 0, radius: 0, opacity: 0, trail: 0 }
    const idle = { velocity: 0, activity: 0 }
    const projection = getAmbientProjection(0)
    const positions = particles.map((particle) => {
      getAmbientPoint(particle, 1440, 900, 0, getAmbientCycle(0, cycle), target)
      return { x: target.x, y: target.y, pointerX: 0, pointerY: 0 }
    })
    const checked = Array(AMBIENT_SHAPES.length).fill(0)
    for (let frame = 1; frame <= 63 * 30; frame++) {
      const seconds = frame / 30
      getAmbientCycle(seconds, cycle)
      getAmbientProjection(seconds, 0, 0, projection)
      let totalError = 0
      let maxError = 0
      particles.forEach((particle, index) => {
        getAmbientPoint(particle, 1440, 900, seconds, cycle, target, projection)
        const position = positions[index]
        advanceAmbientPosition(position, target, particle, 900, 1 / 30, idle)
        const error = Math.hypot(position.x - target.x, position.y - target.y)
        totalError += error
        maxError = Math.max(maxError, error)
      })
      const stage = seconds % 9
      if (stage >= 4.3 && stage < 7.5) {
        checked[Math.floor(seconds / 9)]++
        expect(totalError / particles.length).toBeLessThan(2)
        expect(maxError).toBeLessThan(5)
      }
    }
    expect(checked.every((frames) => frames >= 95)).toBe(true)
  })

  it('moves continuously down or up and wraps only through invisible viewport edges', () => {
    const particle = createAmbientParticles(1440)[1]
    const target: AmbientPoint = { x: 720, y: 450, radius: 1, opacity: 1, trail: 0 }
    const down = { x: 720, y: 450, pointerX: 0, pointerY: 0 }
    const up = { ...down }
    advanceAmbientPosition(down, target, particle, 900, 0.034, { velocity: 300, activity: 1 })
    advanceAmbientPosition(up, target, particle, 900, 0.034, { velocity: -300, activity: 1 })
    expect(down.y).toBeGreaterThan(450)
    expect(up.y).toBeLessThan(450)
    expect(down.y - up.y).toBeLessThan(25)
    const beforeIdle = down.y
    advanceAmbientPosition(down, target, particle, 900, 0.034, { velocity: 0, activity: 0 })
    expect(down.y).toBeLessThan(beforeIdle)
    expect(down.y).toBeGreaterThan(target.y)
    const edge = { x: 720, y: 923, pointerX: 0, pointerY: 0 }
    expect(getAmbientOpacity(particle, 1440, 900, edge.x, edge.y)).toBe(0)
    advanceAmbientPosition(edge, target, particle, 900, 0.034, { velocity: 300, activity: 1 })
    expect(edge.y).toBeLessThan(0)
    expect(getAmbientOpacity(particle, 1440, 900, edge.x, edge.y)).toBe(0)
  })
})

describe('HomeAmbientField', () => {
  it('starts over the viewport without hero visibility gates and paints at most thirty FPS', () => {
    const wrapper = mountField()
    expect(wrapper.attributes('aria-hidden')).toBe('true')
    expect(frames.size).toBe(1)
    expect(context.clearRect).not.toHaveBeenCalled()
    nextFrame(0)
    const canvas = wrapper.get('canvas').element
    expect(canvas.width).toBe(2160)
    expect(canvas.height).toBe(1350)
    expect(context.setTransform).toHaveBeenCalledWith(1.5, 0, 0, 1.5, 0, 0)
    expect(painted.length).toBe(5200)
    expect(fills).toBeGreaterThan(1)
    expect(fills).toBeLessThanOrEqual(64)
    expect(wrapper.attributes('data-phase')).toBe('scatter')
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expect(wrapper.attributes('data-motion')).toBe('idle')
    expect(createIntersection).not.toHaveBeenCalled()
    nextFrame(16)
    nextFrame(32)
    expect(context.clearRect).toHaveBeenCalledTimes(1)
    nextFrame(34)
    expect(context.clearRect).toHaveBeenCalledTimes(2)
    expect(fills).toBeLessThanOrEqual(128)
    expect(frames.size).toBe(1)
  })

  it('keeps painting far down the page and batches scroll inputs without layout reads', () => {
    const wrapper = mountField()
    nextFrame(0)
    const readBounds = vi.mocked(HTMLElement.prototype.getBoundingClientRect)
    readBounds.mockClear()
    scrollTo(1600)
    scrollTo(3000)
    expect(readBounds).not.toHaveBeenCalled()
    nextFrame(34)
    expect(readBounds).not.toHaveBeenCalled()
    expect(wrapper.attributes('data-motion')).toBe('down')
    expect(frames.size).toBe(1)
    expect(createIntersection).not.toHaveBeenCalled()
  })

  it('moves rendered particles down and up with scroll and returns smoothly to idle', () => {
    scrollY = 1200
    const wrapper = mountField()
    nextFrame(0)
    const particle = createAmbientParticles(1440).find((item) => {
      const point = getAmbientPoint(item, 1440, 900, 0)
      return point.opacity > 0.2 && point.y > 150 && point.y < 650
    })!
    const target = getAmbientPoint(particle, 1440, 900, 0)
    const expectedPosition = { x: target.x, y: target.y, pointerX: 0, pointerY: 0 }
    const expectedScroll = { velocity: 0, activity: 0 }
    let previous = closestPoint(pointsFor(wrapper), expectedPosition)
    scrollTo(1380)
    clearPaints()
    advanceAmbientScroll(expectedScroll, 0.034, 180)
    advanceAmbientPosition(expectedPosition, target, particle, 900, 0.034, expectedScroll)
    nextFrame(34)
    let current = closestPoint(pointsFor(wrapper), expectedPosition)
    expect(Math.hypot(current.x - expectedPosition.x, current.y - expectedPosition.y)).toBeLessThan(0.001)
    expect(current.y).toBeGreaterThan(previous.y)
    expect(strokes).toBe(1)
    for (let index = 2; index <= 10; index++) {
      previous = current
      scrollTo(scrollY - 90)
      clearPaints()
      advanceAmbientScroll(expectedScroll, 0.034, -90)
      advanceAmbientPosition(expectedPosition, target, particle, 900, 0.034, expectedScroll)
      nextFrame(index * 34)
      current = closestPoint(pointsFor(wrapper), expectedPosition)
      expect(Math.hypot(current.x - expectedPosition.x, current.y - expectedPosition.y)).toBeLessThan(0.001)
      expect(Math.hypot(current.x - previous.x, current.y - previous.y)).toBeLessThan(25)
    }
    expect(current.y).toBeLessThan(previous.y)
    expect(wrapper.attributes('data-motion')).toBe('up')
    for (let index = 11; index <= 110; index++) nextFrame(index * 34)
    expect(wrapper.attributes('data-motion')).toBe('idle')
    expect(frames.size).toBe(1)
  })

  it('pauses in hidden tabs, removes inputs and resumes without a wall-clock jump', () => {
    const remove = vi.spyOn(window, 'removeEventListener')
    mountField()
    nextFrame(0)
    const firstPoint = painted[0]
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(frames.size).toBe(0)
    expect(remove).toHaveBeenCalledWith('scroll', expect.any(Function))
    scrollTo(3000)
    nextFrame(5000)
    expect(context.clearRect).toHaveBeenCalledTimes(1)
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    clearPaints()
    nextFrame(6000)
    expect(painted[0].x).toBeCloseTo(firstPoint.x)
    expect(painted[0].y).toBeCloseTo(firstPoint.y)
    expect(frames.size).toBe(1)
  })

  it('uses one static frame for reduced motion and handles live preference changes', () => {
    reduced = true
    const add = vi.spyOn(window, 'addEventListener')
    const wrapper = mountField()
    nextFrame(0)
    expect(context.clearRect).toHaveBeenCalledTimes(1)
    expect(frames.size).toBe(0)
    expect(wrapper.attributes('data-phase')).toBe('hold')
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expectStaticAi(wrapper)
    expect(add).not.toHaveBeenCalledWith('scroll', expect.any(Function), expect.anything())
    scrollTo(1000)
    expect(wrapper.attributes('data-motion')).toBe('idle')
    reduced = false
    motionListener?.()
    nextFrame(40)
    expect(frames.size).toBe(1)
    reduced = true
    motionListener?.()
    nextFrame(80)
    expect(frames.size).toBe(0)
  })

  it('switches a later outline to the static AI fallback when reduced motion is enabled', () => {
    const wrapper = mountField()
    nextFrame(0)
    for (let time = 100; time <= 14000; time += 100) nextFrame(time)
    expect(wrapper.attributes('data-shape')).toBe('modurelay')
    reduced = true
    motionListener?.()
    clearPaints()
    nextFrame(14100)
    expect(frames.size).toBe(0)
    expect(wrapper.attributes('data-phase')).toBe('hold')
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expectStaticAi(wrapper)
  })

  it('binds fine-pointer input to the whole homepage and disables it for hidden or reduced modes', () => {
    finePointer = false
    const wrapper = mountField()
    const host = wrapper.element.closest('.prism-home') as HTMLElement
    const add = vi.spyOn(host, 'addEventListener')
    const remove = vi.spyOn(host, 'removeEventListener')
    const addCanvas = vi.spyOn(wrapper.get('canvas').element, 'addEventListener')
    nextFrame(0)
    expect(add).not.toHaveBeenCalled()
    finePointer = true
    pointerListener?.()
    expect(add).toHaveBeenCalledWith('pointermove', expect.any(Function), { passive: true })
    expect(addCanvas).not.toHaveBeenCalled()
    reduced = true
    motionListener?.()
    expect(remove).toHaveBeenCalledWith('pointermove', expect.any(Function))
    add.mockClear()
    reduced = false
    motionListener?.()
    expect(add).toHaveBeenCalledWith('pointermove', expect.any(Function), { passive: true })
    remove.mockClear()
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    expect(remove).toHaveBeenCalledWith('pointermove', expect.any(Function))
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    remove.mockClear()
    finePointer = false
    pointerListener?.()
    expect(remove).toHaveBeenCalledWith('pointermove', expect.any(Function))
  })

  it('repels nearby particles and eases back while leaving page clicks available', () => {
    const control = mountField()
    const wrapper = mountField()
    const host = wrapper.element.closest('.prism-home') as HTMLElement
    nextFrame(0)
    const particle = createAmbientParticles(1440).find((item) => {
      const point = getAmbientPoint(item, 1440, 900, 0)
      return (
        point.opacity > 0.25 && point.x > 150 && point.x < 1200 && point.y > 100 && point.y < 650
      )
    })!
    const base = getAmbientPoint(particle, 1440, 900, 0)
    const readBounds = vi.mocked(HTMLElement.prototype.getBoundingClientRect)
    readBounds.mockClear()
    movePointer(wrapper, base.x - 30, base.y)
    const event = movePointer(wrapper, base.x - 20, base.y)
    expect(readBounds).not.toHaveBeenCalled()
    clearPaints()
    nextFrame(34)
    expect(readBounds).not.toHaveBeenCalled()
    const offset = getAmbientPointerOffset(base, { x: base.x - 20, y: base.y }, 1440)
    const easing = 1 - Math.exp(-0.034 / 0.085)
    const expected = { x: base.x + offset.x * easing, y: base.y + offset.y * easing }
    let untouched = closestPoint(pointsFor(control), base)
    let affected = closestPoint(pointsFor(wrapper), expected)
    expect(Math.hypot(affected.x - expected.x, affected.y - expected.y)).toBeLessThan(0.001)
    expect(affected.x - untouched.x).toBeGreaterThan(0.75)
    expect(Math.hypot(affected.x - untouched.x, affected.y - untouched.y)).toBeLessThan(10)
    expect(event.defaultPrevented).toBe(false)
    const button = document.createElement('button')
    const click = vi.fn()
    button.addEventListener('click', click)
    host.append(button)
    button.click()
    expect(click).toHaveBeenCalledOnce()
    host.dispatchEvent(new Event('pointerleave'))
    for (let time = 68; time <= 1054; time += 34) {
      clearPaints()
      nextFrame(time)
    }
    untouched = closestPoint(pointsFor(control), base)
    affected = closestPoint(pointsFor(wrapper), base)
    expect(Math.hypot(affected.x - untouched.x, affected.y - untouched.y)).toBeLessThan(0.1)
  })

  it('ignores touch input even on a fine-pointer device', () => {
    const control = mountField()
    const wrapper = mountField()
    nextFrame(0)
    const particle = createAmbientParticles(1440).find((item) => {
      const point = getAmbientPoint(item, 1440, 900, 0)
      return point.opacity > 0.2 && point.y > 150 && point.y < 650
    })!
    const base = getAmbientPoint(particle, 1440, 900, 0)
    movePointer(wrapper, base.x - 20, base.y, 'touch')
    clearPaints()
    nextFrame(34)
    const untouched = closestPoint(pointsFor(control), base)
    const affected = closestPoint(pointsFor(wrapper), base)
    expect(affected.x).toBeCloseTo(untouched.x)
    expect(affected.y).toBeCloseTo(untouched.y)
  })

  it('updates phase and shape diagnostics as the idle cycle advances', () => {
    const wrapper = mountField()
    nextFrame(0)
    for (let time = 100; time <= 4000; time += 100) nextFrame(time)
    expect(wrapper.attributes('data-phase')).toBe('hold')
    expect(wrapper.attributes('data-shape')).toBe('ai')
    for (let time = 4100; time <= 9200; time += 100) nextFrame(time)
    expect(wrapper.attributes('data-phase')).toBe('scatter')
    expect(wrapper.attributes('data-shape')).toBe('modurelay')
  })

  it('redraws immediately with layered amber and steel-blue colors in both themes', async () => {
    reduced = true
    const wrapper = mountField()
    nextFrame(0)
    const readRgb = (color: string) => color.match(/\d+/g)!.map(Number)
    const lightColors = [...new Set(painted.map((point) => point.color))]
    const lightRgb = lightColors.map(readRgb)
    expect(lightColors.length).toBeGreaterThan(4)
    expect(lightRgb.some(([red, , blue]) => red > blue + 15)).toBe(true)
    expect(lightRgb.some(([red, , blue]) => blue > red + 15)).toBe(true)
    expect(painted.every((point) => point.color !== colors.accent)).toBe(true)
    const before = painted.length
    expect(painted.every((point) => point.opacity > 0 && point.opacity < 1)).toBe(true)
    colors = { accent: 'rgb(101, 220, 152)', border: 'rgb(42, 55, 46)', ink: 'rgb(227, 241, 232)' }
    await wrapper.setProps({ isDark: true })
    const darkPoints = painted.slice(before)
    expect(darkPoints.length).toBeGreaterThan(0)
    const darkColors = [...new Set(darkPoints.map((point) => point.color))]
    const darkRgb = darkColors.map(readRgb)
    expect(darkColors).not.toEqual(lightColors)
    expect(darkRgb.some(([red, , blue]) => red > blue + 15)).toBe(true)
    expect(darkRgb.some(([red, , blue]) => blue > red + 15)).toBe(true)
    expect(darkPoints.every((point) => point.color !== colors.accent)).toBe(true)
    expect(darkPoints.every((point) => point.opacity > 0 && point.opacity < 1)).toBe(true)
    expect(new Set(darkPoints.map((point) => point.opacity)).size).toBeGreaterThan(1)
    expect(frames.size).toBe(0)
  })

  it('fades in once and gives later scattered particles a bounded breathing opacity', () => {
    const wrapper = mountField()
    nextFrame(0)
    expect(Math.max(...painted.map((point) => point.opacity))).toBe(0)
    clearPaints()
    nextFrame(100)
    const entering = Math.max(...painted.map((point) => point.opacity))
    expect(entering).toBeGreaterThan(0)
    const laterScatter: number[] = []
    let formed = 0
    for (let time = 200; time <= 10400; time += 100) {
      clearPaints()
      nextFrame(time)
      const maximum = Math.max(...painted.map((point) => point.opacity))
      if (time === 5000) formed = maximum
      if (time >= 9100) {
        expect(wrapper.attributes('data-phase')).toBe('scatter')
        laterScatter.push(maximum)
      }
    }
    expect(Math.min(...laterScatter)).toBeGreaterThan(entering * 5)
    expect(Math.max(...laterScatter) - Math.min(...laterScatter)).toBeGreaterThan(0.004)
    expect(Math.max(...laterScatter)).toBeLessThan(formed)
    expect(Math.max(...laterScatter)).toBeLessThan(0.25)
    expect(frames.size).toBe(1)
  })

  it('refreshes a hidden theme change when the static Canvas becomes visible again', async () => {
    reduced = true
    mountField()
    const wrapper = wrappers.at(-1)!
    nextFrame(0)
    const lightColors = [...new Set(painted.map((point) => point.color))]
    const paints = context.clearRect.mock.calls.length
    const readStyles = vi.mocked(window.getComputedStyle).mock.calls.length
    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))
    await wrapper.setProps({ isDark: true })
    expect(context.clearRect).toHaveBeenCalledTimes(paints)
    expect(window.getComputedStyle).toHaveBeenCalledTimes(readStyles)
    expect(frames.size).toBe(0)
    clearPaints()
    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    nextFrame(1000)
    const resumedColors = [...new Set(painted.map((point) => point.color))]
    expect(resumedColors.length).toBeGreaterThan(4)
    expect(resumedColors).not.toEqual(lightColors)
    expect(window.getComputedStyle).toHaveBeenCalledTimes(readStyles + 1)
    expect(context.clearRect).toHaveBeenCalledTimes(paints + 1)
    expect(frames.size).toBe(0)
  })

  it('resizes to the viewport, lowers the phone budget and avoids unchanged-size rebuilds', () => {
    const wrapper = mountField()
    nextFrame(0)
    bounds = { width: 390, height: 844, top: 0, bottom: 844 }
    clearPaints()
    resizeCallback([], {} as ResizeObserver)
    window.dispatchEvent(new Event('resize'))
    expect(frames.size).toBe(1)
    nextFrame(40)
    expect(wrapper.get('canvas').element.width).toBe(585)
    expect(wrapper.get('canvas').element.height).toBe(1266)
    expect(painted.length).toBe(1800)
    expect(context.setTransform).toHaveBeenCalledTimes(2)
    resizeCallback([], {} as ResizeObserver)
    nextFrame(80)
    expect(context.setTransform).toHaveBeenCalledTimes(2)
  })

  it('uses a static fallback without matchMedia and window resize without ResizeObserver', () => {
    vi.stubGlobal('matchMedia', undefined)
    vi.stubGlobal('ResizeObserver', undefined)
    const wrapper = mountField()
    nextFrame(0)
    expect(frames.size).toBe(0)
    expect(wrapper.attributes('data-shape')).toBe('ai')
    expect(wrapper.attributes('data-phase')).toBe('hold')
    bounds = { width: 600, height: 700, top: 0, bottom: 700 }
    window.dispatchEvent(new Event('resize'))
    nextFrame(40)
    expect(wrapper.get('canvas').element.width).toBe(900)
    expect(wrapper.get('canvas').element.height).toBe(1050)
    expect(frames.size).toBe(0)
  })

  it('releases frames, observers, input listeners and the backing canvas on unmount', () => {
    const removeWindow = vi.spyOn(window, 'removeEventListener')
    const removeDocument = vi.spyOn(document, 'removeEventListener')
    const wrapper = mountField()
    const host = wrapper.element.closest('.prism-home') as HTMLElement
    const removePointer = vi.spyOn(host, 'removeEventListener')
    nextFrame(0)
    const pending = [...frames.values()][0]
    const canvas = wrapper.get('canvas').element
    const mediaResults = vi.mocked(window.matchMedia).mock.results
    wrapper.unmount()
    expect(frames.size).toBe(0)
    expect(disconnectResize).toHaveBeenCalledOnce()
    expect(removeWindow).toHaveBeenCalledWith('resize', expect.any(Function))
    expect(removeWindow).toHaveBeenCalledWith('scroll', expect.any(Function))
    expect(removeWindow).toHaveBeenCalledWith('blur', expect.any(Function))
    expect(removeDocument).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    mediaResults.forEach((result) => {
      expect(result.value.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function))
    })
    expect(removePointer).toHaveBeenCalledWith('pointermove', expect.any(Function))
    expect(removePointer).toHaveBeenCalledWith('pointerleave', expect.any(Function))
    expect(removePointer).toHaveBeenCalledWith('pointercancel', expect.any(Function))
    expect(canvas.width).toBe(0)
    expect(canvas.height).toBe(0)
    const paints = context.clearRect.mock.calls.length
    pending(100)
    resizeCallback([], {} as ResizeObserver)
    scrollTo(400)
    expect(frames.size).toBe(0)
    expect(context.clearRect).toHaveBeenCalledTimes(paints)
  })

  it('silently leaves the decorative layer empty when Canvas2D is unavailable', () => {
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(null)
    expect(() => mountField()).not.toThrow()
    expect(frames.size).toBe(0)
    expect(context.clearRect).not.toHaveBeenCalled()
  })
})
