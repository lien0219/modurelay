import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadAmbientAnimalFixture } from './ambientAnimalFixture'
import type { BufferGeometry, Material, Points, Scene, ShaderMaterial } from 'three'
import { loadThree } from '../../../utils/threeRuntime'
import { getAmbientCycle } from '../ambientFieldGeometry'
import { getAmbientShapeClouds } from '../ambientShapeVolume'
import { AMBIENT_PALETTES, getAmbientAppearance } from '../ambientParticleAppearance'
import {
  createAmbientGpuRenderer,
  getAmbientGpuBudget,
  type AmbientGpuFrame
} from '../ambientGpuRenderer'

const mock = vi.hoisted(() => ({
  rejectLoad: false,
  failConstruction: false,
  failRender: false,
  renderers: [] as Array<{
    canvas: HTMLCanvasElement
    scenes: Scene[]
    dispose: ReturnType<typeof vi.fn>
    forceContextLoss: ReturnType<typeof vi.fn>
    setSize: ReturnType<typeof vi.fn>
    setPixelRatio: ReturnType<typeof vi.fn>
    render: ReturnType<typeof vi.fn>
  }>
}))

vi.mock('../../../utils/threeRuntime', () => ({
  loadThree: vi.fn(async () => {
    if (mock.rejectLoad) throw new Error('Unavailable Three module')
    const three = await import('three')
    class Renderer {
      canvas: HTMLCanvasElement
      domElement: HTMLCanvasElement
      scenes: Scene[] = []
      capabilities = { isWebGL2: true, maxVertexAttributes: 16 }
      info = { render: { calls: 0, points: 0 } }
      debug = { checkShaderErrors: true }
      renderLists = { dispose: vi.fn() }
      dispose = vi.fn()
      forceContextLoss = vi.fn()
      setSize = vi.fn()
      setPixelRatio = vi.fn()
      setClearColor = vi.fn()
      clear = vi.fn()
      getPixelRatio = () => 1
      render = vi.fn((scene: Scene) => {
        if (mock.failRender) throw new Error('Context is unavailable')
        this.scenes.push(scene)
      })

      constructor(options: { canvas: HTMLCanvasElement }) {
        if (mock.failConstruction) throw new Error('Cannot initialize WebGL')
        this.canvas = options.canvas
        this.domElement = options.canvas
        mock.renderers.push(this)
      }
    }
    return { ...three, WebGLRenderer: Renderer }
  })
}))

const cleanups: Array<() => void> = []

beforeAll(loadAmbientAnimalFixture)

function frame(seconds = 23, overrides: Partial<AmbientGpuFrame> = {}): AmbientGpuFrame {
  return {
    seconds,
    cycle: getAmbientCycle(seconds),
    scroll: { velocity: 0, activity: 0 },
    pointer: null,
    isDark: true,
    reducedMotion: false,
    delta: 1 / 30,
    ...overrides
  }
}

async function initialize(width = 1440) {
  const canvas = document.createElement('canvas')
  const onFailure = vi.fn()
  const gpu = await createAmbientGpuRenderer(canvas, onFailure)
  expect(gpu).not.toBeNull()
  cleanups.push(() => gpu?.dispose())
  gpu!.resize(width, 980, 1.5)
  return { gpu: gpu!, canvas, onFailure, renderer: mock.renderers.at(-1)! }
}

function renderedPoints(renderer: (typeof mock.renderers)[number]) {
  const scene = renderer.scenes.at(-1)
  expect(scene).toBeDefined()
  let points: Points | undefined
  scene!.traverse((node) => {
    if ((node as Points).isPoints) points = node as Points
  })
  expect(points).toBeDefined()
  return points!
}

beforeEach(() => {
  mock.rejectLoad = false
  mock.failConstruction = false
  mock.failRender = false
  mock.renderers.length = 0
  vi.mocked(loadThree).mockClear()
  vi.stubGlobal('WebGLRenderingContext', class {})
  vi.stubGlobal('WebGL2RenderingContext', class {})
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({} as WebGL2RenderingContext)
})

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup())
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('ambient GPU renderer', () => {
  it.each([
    [320, 12288], [599, 12288], [600, 24576], [999, 24576],
    [1000, 40960], [1699, 40960], [1700, 49152], [2560, 49152]
  ])('bounds the complete point cloud at width %i', (width, count) => {
    expect(getAmbientGpuBudget(width)).toBe(count)
  })

  it('returns a usable fallback result when module loading fails', async () => {
    mock.rejectLoad = true
    const onFailure = vi.fn()
    await expect(createAmbientGpuRenderer(document.createElement('canvas'), onFailure)).resolves.toBeNull()
  })

  it('skips loading Three when WebGL2 is unavailable', async () => {
    vi.stubGlobal('WebGL2RenderingContext', undefined)
    await expect(createAmbientGpuRenderer(document.createElement('canvas'), vi.fn())).resolves.toBeNull()
    expect(loadThree).not.toHaveBeenCalled()
  })

  it('skips loading Three when an exposed WebGL2 API cannot create a context', async () => {
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(null)
    await expect(createAmbientGpuRenderer(document.createElement('canvas'), vi.fn())).resolves.toBeNull()
    expect(loadThree).not.toHaveBeenCalled()
  })

  it('does not probe or load a renderer for an already aborted request', async () => {
    const controller = new AbortController()
    controller.abort()
    await expect(createAmbientGpuRenderer(
      document.createElement('canvas'), vi.fn(), controller.signal
    )).resolves.toBeNull()
    expect(HTMLCanvasElement.prototype.getContext).not.toHaveBeenCalled()
    expect(loadThree).not.toHaveBeenCalled()
  })

  it('releases a probed context when cancelled while Three is loading', async () => {
    const controller = new AbortController()
    const loseContext = vi.fn()
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue({
      getExtension: () => ({ loseContext })
    } as unknown as WebGL2RenderingContext)
    let complete: (three: Awaited<ReturnType<typeof loadThree>>) => void = () => {}
    vi.mocked(loadThree).mockImplementationOnce(() => new Promise((resolve) => { complete = resolve }))
    const pending = createAmbientGpuRenderer(document.createElement('canvas'), vi.fn(), controller.signal)
    controller.abort()
    expect(loseContext).toHaveBeenCalledOnce()
    complete(await import('three'))
    await expect(pending).resolves.toBeNull()
    expect(mock.renderers).toHaveLength(0)
    expect(loseContext).toHaveBeenCalledOnce()
  })

  it('returns to Canvas if the probed context is lost during module loading', async () => {
    const loseContext = vi.fn()
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue({
      isContextLost: () => true,
      getExtension: () => ({ loseContext })
    } as unknown as WebGL2RenderingContext)
    await expect(createAmbientGpuRenderer(document.createElement('canvas'), vi.fn())).resolves.toBeNull()
    expect(mock.renderers).toHaveLength(0)
    expect(loseContext).toHaveBeenCalledOnce()
  })

  it('returns a usable fallback result when WebGL initialization fails', async () => {
    mock.failConstruction = true
    await expect(createAmbientGpuRenderer(document.createElement('canvas'), vi.fn())).resolves.toBeNull()
  })

  it('renders one complete colored geometry and reuses its typed buffers within a shape', async () => {
    const { gpu, renderer } = await initialize()
    gpu.render(frame())
    const points = renderedPoints(renderer)
    const geometry = points.geometry as BufferGeometry
    const attributes = Object.values(geometry.attributes)
    expect(gpu.count).toBe(40960)
    expect(attributes.length).toBeGreaterThanOrEqual(3)
    expect(attributes.every((attribute) => attribute.count === gpu.count)).toBe(true)
    expect(attributes.every((attribute) => ArrayBuffer.isView(attribute.array))).toBe(true)
    const references = attributes.map((attribute) => attribute.array)
    gpu.render(frame(23.1))
    expect(renderedPoints(renderer).geometry).toBe(geometry)
    Object.values(geometry.attributes).forEach((attribute, index) => {
      expect(attribute.array).toBe(references[index])
    })
  })

  it('uploads the complete source positions, unit normals and RGB without truncation', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const geometry = renderedPoints(renderer).geometry as BufferGeometry
    const lion = getAmbientShapeClouds(12288).lion
    expect(geometry.getAttribute('position').array).toEqual(lion.positions)
    expect(geometry.getAttribute('normal').array).toEqual(lion.normals)
    expect(geometry.getAttribute('aColor').array).toEqual(lion.colors)
    expect(geometry.drawRange).toEqual({ start: 0, count: 12288 })
  })

  it('retains photographic RGB variation instead of a single theme tint', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const geometry = renderedPoints(renderer).geometry as BufferGeometry
    const color = Object.entries(geometry.attributes).find(([name]) => /color/i.test(name))?.[1]
    expect(color).toBeDefined()
    expect(color!.itemSize).toBe(3)
    const values = Array.from(color!.array)
    expect(values.every(Number.isFinite)).toBe(true)
    expect(new Set(values.map((value) => Math.round(value * 255))).size).toBeGreaterThan(32)
    let chromatic = 0
    for (let index = 0; index < values.length; index += 3) {
      if (Math.max(...values.slice(index, index + 3)) - Math.min(...values.slice(index, index + 3)) > 0.03) chromatic++
    }
    expect(chromatic / gpu.count).toBeGreaterThan(0.15)
  })

  it('renders the lion with a steadier particle edge', async () => {
    const { gpu, renderer } = await initialize(1280)
    gpu.render(frame(23))

    const material = renderedPoints(renderer).material as ShaderMaterial
    expect(material.uniforms.uLion.value).toBe(1)
    expect(material.vertexShader).toContain(
      'mix(0.72 + aSeed.z * 0.48, 0.84 + aSeed.z * 0.24, uLion)'
    )
    expect(material.vertexShader).toContain('vLion = uLion;')
    expect(material.fragmentShader).toContain('mix(0.28, 0.68, vLion)')

    gpu.render(frame(5))
    expect((renderedPoints(renderer).material as ShaderMaterial).uniforms.uLion.value).toBe(0)
  })

  it('uses the source RGB for animal portraits in dark mode', async () => {
    const { gpu, renderer } = await initialize(1280)
    gpu.render(frame(23))
    const material = renderedPoints(renderer).material as ShaderMaterial
    expect(material.vertexShader).toContain('mix(photo, aColor, uDark * (1.0 - uWord))')
  })

  it('updates all particle targets across all seven shapes while preserving the renderer', async () => {
    const { gpu, renderer } = await initialize(390)
    const signatures = new Set<string>()
    for (const seconds of [5, 14, 23, 32, 41, 50, 59]) {
      gpu.render(frame(seconds))
      const geometry = renderedPoints(renderer).geometry as BufferGeometry
      const signature = Object.values(geometry.attributes).map((attribute) => {
        const array = attribute.array
        return Array.from(array.slice(0, 60)).map((value) => value.toFixed(4)).join(',')
      }).join('|')
      signatures.add(signature)
      expect(Object.values(geometry.attributes).every((attribute) => attribute.count === 12288)).toBe(true)
    }
    expect(signatures.size).toBe(7)
    expect(mock.renderers).toHaveLength(1)
  })

  it('rebuilds only at a new responsive budget and releases prior geometry', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const firstGeometry = renderedPoints(renderer).geometry as BufferGeometry
    const dispose = vi.spyOn(firstGeometry, 'dispose')
    gpu.resize(430, 900, 1)
    gpu.render(frame(23.1))
    expect(renderedPoints(renderer).geometry).toBe(firstGeometry)
    expect(dispose).not.toHaveBeenCalled()
    gpu.resize(1920, 1080, 1.5)
    gpu.render(frame(23.2))
    expect(gpu.count).toBe(49152)
    expect(renderedPoints(renderer).geometry).not.toBe(firstGeometry)
    expect(dispose).toHaveBeenCalledOnce()
  })

  it('does not reallocate an unchanged backing viewport', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const geometry = renderedPoints(renderer).geometry
    renderer.setSize.mockClear()
    renderer.setPixelRatio.mockClear()
    gpu.resize(390, 980, 1.5)
    gpu.render(frame(23.1))
    expect(renderer.setSize).not.toHaveBeenCalled()
    expect(renderer.setPixelRatio).not.toHaveBeenCalled()
    expect(renderedPoints(renderer).geometry).toBe(geometry)
  })

  it('bounds backing resolution and changes theme uniforms without replacing geometry', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const points = renderedPoints(renderer)
    const geometry = points.geometry
    const uniforms = (points.material as ShaderMaterial).uniforms
    expect(uniforms.uDark.value).toBe(1)
    gpu.resize(390, 844, 4)
    expect(renderer.setPixelRatio).toHaveBeenLastCalledWith(1.5)
    expect(renderer.setSize).toHaveBeenLastCalledWith(390, 844, false)
    gpu.render(frame(23.1, { isDark: false }))
    expect(uniforms.uDark.value).toBe(0)
    expect(points.geometry).toBe(geometry)
    gpu.resize(390, 844, 0.5)
    expect(renderer.setPixelRatio).toHaveBeenLastCalledWith(1)
  })

  it('applies entrance, breath and transition envelopes with reusable theme palette uniforms', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame(0))
    const points = renderedPoints(renderer)
    const geometry = points.geometry
    const uniforms = (points.material as ShaderMaterial).uniforms
    const paletteVectors = [
      uniforms.uShadowWarm.value, uniforms.uHighlightWarm.value,
      uniforms.uShadowCool.value, uniforms.uHighlightCool.value
    ]
    expect(uniforms.uEntry.value).toBe(0)
    for (const seconds of [0.5, 2.5, 5, 8.25, 9, 10.2]) {
      const state = frame(seconds, { isDark: seconds < 5 })
      gpu.render(state)
      const value = getAmbientAppearance(seconds, state.isDark, false, state.cycle)
      expect(uniforms.uEntry.value).toBeCloseTo(value.entry, 12)
      expect(uniforms.uBreath.value).toBeCloseTo(value.breath, 12)
      expect(uniforms.uTransition.value).toBeCloseTo(value.transition, 12)
      expect(uniforms.uSpin.value).toBeCloseTo(value.spin, 12)
      expect(uniforms.uFieldAlpha.value).toBe(value.fieldAlpha)
      expect(uniforms.uPortraitAlpha.value).toBe(value.portraitAlpha)
      const palette = state.isDark ? AMBIENT_PALETTES.dark : AMBIENT_PALETTES.light
      expect(uniforms.uShadowWarm.value.toArray()).toEqual(palette.shadowWarm)
      expect(uniforms.uHighlightWarm.value.toArray()).toEqual(palette.highlightWarm)
      expect(uniforms.uShadowCool.value.toArray()).toEqual(palette.shadowCool)
      expect(uniforms.uHighlightCool.value.toArray()).toEqual(palette.highlightCool)
    }
    expect(points.geometry).toBe(geometry)
    expect(uniforms.uShadowWarm.value).toBe(paletteVectors[0])
    expect(uniforms.uHighlightWarm.value).toBe(paletteVectors[1])
    expect(uniforms.uShadowCool.value).toBe(paletteVectors[2])
    expect(uniforms.uHighlightCool.value).toBe(paletteVectors[3])
  })

  it('updates scroll and mouse uniforms without allocating new shader state', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const uniforms = (renderedPoints(renderer).material as ShaderMaterial).uniforms
    const viewport = uniforms.uViewport.value
    const pointer = uniforms.uPointer.value
    const rotation = uniforms.uRotation.value
    gpu.render(frame(23.2, {
      pointer: { x: 120, y: 300 },
      scroll: { velocity: 80, activity: 0.7 },
      delta: 0.1
    }))
    expect(uniforms.uScroll.value).toBe(0.7)
    expect(uniforms.uScrollOffset.value).toBe(8)
    expect(uniforms.uPointerActive.value).toBeGreaterThan(0)
    expect(uniforms.uPointer.value.toArray()).toEqual([120, 300])
    expect(uniforms.uViewport.value).toBe(viewport)
    expect(uniforms.uPointer.value).toBe(pointer)
    expect(uniforms.uRotation.value).toBe(rotation)
  })

  it('keeps scroll integration continuous across a full viewport and resets before reversing from idle', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame())
    const uniforms = (renderedPoints(renderer).material as ShaderMaterial).uniforms
    let previousOffset = 0
    for (let index = 0; index < 30; index++) {
      gpu.render(frame(23 + index * 0.1, {
        delta: 0.1,
        scroll: { velocity: 480, activity: 1 }
      }))
      expect(uniforms.uScrollOffset.value - previousOffset).toBeCloseTo(48, 8)
      previousOffset = uniforms.uScrollOffset.value
    }
    // The per-particle depth multiplier prevents a CPU modulo from matching
    // the shader's wrap. Keep the integral beyond the 980+48 viewport period.
    expect(uniforms.uScrollOffset.value).toBeCloseTo(1440, 8)
    expect(uniforms.uScrollOffset.value).toBeGreaterThan(1028)
    gpu.render(frame(26.1, { scroll: { velocity: 0, activity: 0 } }))
    expect(uniforms.uScrollOffset.value).toBe(0)
    gpu.render(frame(26.2, {
      delta: 0.1,
      scroll: { velocity: -480, activity: 0.6 }
    }))
    expect(uniforms.uScrollOffset.value).toBeCloseTo(-48, 8)
  })

  it('freezes animation time, scroll and pointer when reduced motion is requested', async () => {
    const { gpu, renderer } = await initialize(390)
    gpu.render(frame(5, {
      reducedMotion: true,
      pointer: { x: 120, y: 300 },
      scroll: { velocity: 200, activity: 0.8 }
    }))
    const uniforms = (renderedPoints(renderer).material as ShaderMaterial).uniforms
    expect(uniforms.uTime.value).toBe(0)
    expect(uniforms.uScroll.value).toBe(0)
    expect(uniforms.uPointerActive.value).toBe(0)
    expect(uniforms.uRotation.value.toArray()).toEqual([0, 1, 0, 1])
    expect(uniforms.uReform.value).toBe(1)
    expect(uniforms.uWord.value).toBe(1)
    expect(uniforms.uEntry.value).toBe(1)
    expect(uniforms.uBreath.value).toBe(1)
    expect(uniforms.uTransition.value).toBe(0)
    expect(uniforms.uSpin.value).toBeCloseTo(0, 12)
  })

  it('lets the owning component handle render failure without starting an internal loop', async () => {
    const { gpu } = await initialize(390)
    const raf = vi.spyOn(window, 'requestAnimationFrame')
    mock.failRender = true
    expect(() => gpu.render(frame())).toThrow('Context is unavailable')
    expect(raf).not.toHaveBeenCalled()
  })

  it('notifies fallback and releases GPU work when the context is lost', async () => {
    const { gpu, canvas, onFailure, renderer } = await initialize(390)
    gpu.render(frame())
    const event = new Event('webglcontextlost', { cancelable: true })
    canvas.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(onFailure).toHaveBeenCalledOnce()
    gpu.dispose()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    expect(renderer.forceContextLoss).toHaveBeenCalledOnce()
    const calls = renderer.render.mock.calls.length
    gpu.render(frame(23.2))
    expect(renderer.render).toHaveBeenCalledTimes(calls)
  })

  it('cleans geometry, material, renderer and context listeners exactly once', async () => {
    const { gpu, canvas, renderer, onFailure } = await initialize(390)
    gpu.render(frame())
    const points = renderedPoints(renderer)
    const geometryDispose = vi.spyOn(points.geometry, 'dispose')
    const materialDispose = vi.spyOn(points.material as Material, 'dispose')
    gpu.dispose()
    gpu.dispose()
    expect(geometryDispose).toHaveBeenCalledOnce()
    expect(materialDispose).toHaveBeenCalledOnce()
    expect(renderer.dispose).toHaveBeenCalledOnce()
    canvas.dispatchEvent(new Event('webglcontextlost', { cancelable: true }))
    expect(onFailure).not.toHaveBeenCalled()
  })
})
