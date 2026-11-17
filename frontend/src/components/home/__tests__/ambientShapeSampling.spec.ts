import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  AMBIENT_SHAPE_IDS,
  AMBIENT_SHAPE_PATHS,
  type AmbientShapeDefinition
} from '../ambientShapePaths'
import { getAmbientShapeTargets } from '../ambientShapeSampling'

const budgets = [240, 360, 520, 640]
const numberPattern = /[-+]?(?:\d*\.\d+|\d+\.?\d*)(?:e[-+]?\d+)?/gi

function coordinates(buffer: Float32Array) {
  return Array.from({ length: buffer.length / 2 }, (_, index) => ({
    x: buffer[index * 2],
    y: buffer[index * 2 + 1]
  }))
}

function nearestDistance(buffer: Float32Array, x: number, y: number) {
  let nearest = Infinity
  for (let index = 0; index < buffer.length; index += 2) {
    nearest = Math.min(nearest, Math.hypot(buffer[index] - x, buffer[index + 1] - y))
  }
  return nearest
}

async function sampleFixture(paths: AmbientShapeDefinition['paths'], count: number) {
  vi.resetModules()
  vi.doMock('../ambientShapePaths', () => ({
    AMBIENT_SHAPE_IDS: ['ai'],
    AMBIENT_SHAPE_PATHS: {
      ai: {
        id: 'ai',
        viewBox: { x: 0, y: 0, width: 100, height: 100 },
        bounds: { x: 0, y: 0, width: 100, height: 100 },
        paths
      }
    }
  }))
  const sampling = await import('../ambientShapeSampling')
  return sampling.getAmbientShapeTargets(count).ai
}

afterEach(() => {
  vi.doUnmock('../ambientShapePaths')
  vi.resetModules()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('original ambient shape targets', () => {
  it('includes both words and all five distinct animals', () => {
    expect(AMBIENT_SHAPE_IDS).toEqual([
      'ai',
      'modurelay',
      'lion',
      'tiger',
      'leopard',
      'elephant',
      'eagle'
    ])
  })

  it.each(budgets)('builds exactly %i finite normalized target points for every shape', (count) => {
    const targets = getAmbientShapeTargets(count)
    expect(Object.keys(targets)).toEqual(AMBIENT_SHAPE_IDS)
    for (const id of AMBIENT_SHAPE_IDS) {
      const buffer = targets[id]
      const { width, height } = AMBIENT_SHAPE_PATHS[id].bounds
      expect(buffer).toBeInstanceOf(Float32Array)
      expect(buffer).toHaveLength(count * 2)
      expect(Array.from(buffer).every(Number.isFinite)).toBe(true)
      for (const point of coordinates(buffer)) {
        expect(Math.abs(point.x)).toBeLessThanOrEqual(0.500001)
        expect(Math.abs(point.y)).toBeLessThanOrEqual(height / width / 2 + 0.000001)
      }
    }
  })

  it.each(budgets)(
    'preserves every original stroke start and open endpoint at budget %i',
    (count) => {
      const targets = getAmbientShapeTargets(count)
      for (const id of AMBIENT_SHAPE_IDS) {
        const definition = AMBIENT_SHAPE_PATHS[id]
        const { x, y, width, height } = definition.bounds
        const assertEndpoint = (pathX: number, pathY: number) => {
          expect(
            nearestDistance(
              targets[id],
              (pathX - x - width / 2) / width,
              (pathY - y - height / 2) / width
            )
          ).toBeLessThan(0.000001)
        }
        for (const path of definition.paths) {
          // Read only authored subpath endpoints, independently of curve flattening
          // and arc-length allocation. This covers every glyph and detail stroke.
          const subpaths = path.d.match(/M[^M]*/g) ?? []
          expect(subpaths.length).toBeGreaterThan(0)
          for (const subpath of subpaths) {
            const numbers = (subpath.match(numberPattern) ?? []).map(Number)
            assertEndpoint(numbers[0], numbers[1])
            if (!/Z\s*$/.test(subpath)) {
              assertEndpoint(numbers[numbers.length - 2], numbers[numbers.length - 1])
            }
          }
        }
      }
    }
  )

  it('reuses each complete target set by particle budget without aliasing other budgets or shapes', () => {
    const first = getAmbientShapeTargets(240)
    const snapshot = first.modurelay.slice()
    const second = getAmbientShapeTargets(360)
    expect(second).not.toBe(first)
    expect(getAmbientShapeTargets(240)).toBe(first)
    expect(getAmbientShapeTargets(360)).toBe(second)
    for (const id of AMBIENT_SHAPE_IDS) {
      expect(getAmbientShapeTargets(240)[id]).toBe(first[id])
      expect(second[id].buffer).not.toBe(first[id].buffer)
      for (const other of AMBIENT_SHAPE_IDS.filter((shape) => shape !== id)) {
        expect(first[id].buffer).not.toBe(first[other].buffer)
      }
    }
    expect(first.modurelay).toEqual(snapshot)
  })

  it('can build a fresh uncached target set without window, document, SVG or canvas APIs', async () => {
    vi.resetModules()
    vi.stubGlobal('window', undefined)
    vi.stubGlobal('document', undefined)
    vi.stubGlobal('Path2D', undefined)
    vi.stubGlobal('OffscreenCanvas', undefined)
    const sampling = await import('../ambientShapeSampling')
    const targets = sampling.getAmbientShapeTargets(520)
    expect(targets.eagle).toHaveLength(1040)
    expect(Array.from(targets.elephant).every(Number.isFinite)).toBe(true)
  })
})

describe('independent arc-length and detail allocation examples', () => {
  it('spaces samples by path distance rather than by segment count on a 30-40 right angle', async () => {
    const points = coordinates(await sampleFixture([{ d: 'M0 0 L30 0 L30 40' }], 8))
    const distances = points
      .map(({ x, y }) => {
        const pathX = (x + 0.5) * 100
        const pathY = (y + 0.5) * 100
        expect(pathX >= -0.00001 && pathX <= 30.00001).toBe(true)
        expect(pathY >= -0.00001 && pathY <= 40.00001).toBe(true)
        expect(Math.min(Math.abs(pathY), Math.abs(pathX - 30))).toBeLessThan(0.00001)
        return pathY < 0.00001 ? pathX : 30 + pathY
      })
      .sort((a, b) => a - b)
    expect(distances).toHaveLength(8)
    distances.forEach((distance, index) => expect(distance).toBeCloseTo(index * 10, 4))
  })

  it('allocates extra points to a weighted detail without dropping a tiny independent stroke', async () => {
    const points = coordinates(
      await sampleFixture(
        [{ d: 'M0 0 L100 0' }, { d: 'M0 50 L100 50', weight: 3 }, { d: 'M49 100 L51 100' }],
        80
      )
    )
    const atY = (pathY: number) =>
      points.filter((point) => Math.abs((point.y + 0.5) * 100 - pathY) < 0.00001)
    expect(points).toHaveLength(80)
    expect(atY(100).length).toBeGreaterThanOrEqual(3)
    expect(atY(50).length).toBeGreaterThan(atY(0).length * 2)
    expect(atY(0).length).toBeGreaterThanOrEqual(3)
  })

  it('follows a quadratic arch with its independently known midpoint and both endpoints', async () => {
    const buffer = await sampleFixture([{ d: 'M0 0 Q50 100 100 0' }], 5)
    expect(nearestDistance(buffer, -0.5, -0.5)).toBeLessThan(0.000001)
    expect(nearestDistance(buffer, 0.5, -0.5)).toBeLessThan(0.000001)
    // A symmetric quadratic has its half-distance point at t=.5: (50, 50).
    expect(nearestDistance(buffer, 0, 0)).toBeLessThan(0.000001)
    for (const point of coordinates(buffer)) {
      const x = (point.x + 0.5) * 100
      const y = (point.y + 0.5) * 100
      expect(Math.abs(y - 2 * x * (1 - x / 100))).toBeLessThan(0.2)
    }
  })

  it('samples a closed square around its perimeter without duplicating the closing vertex', async () => {
    const points = coordinates(await sampleFixture([{ d: 'M0 0 L100 0 L100 100 L0 100 Z' }], 8))
    const expected = [
      [-0.5, -0.5],
      [0, -0.5],
      [0.5, -0.5],
      [0.5, 0],
      [0.5, 0.5],
      [0, 0.5],
      [-0.5, 0.5],
      [-0.5, 0]
    ]
    expect(points).toHaveLength(8)
    for (const [x, y] of expected) {
      expect(
        points.filter((point) => Math.hypot(point.x - x, point.y - y) < 0.000001)
      ).toHaveLength(1)
    }
  })

  it('preserves a symmetric cubic arch whose half-distance point is known independently', async () => {
    const buffer = await sampleFixture([{ d: 'M0 0 C0 100 100 100 100 0' }], 5)
    expect(nearestDistance(buffer, -0.5, -0.5)).toBeLessThan(0.000001)
    expect(nearestDistance(buffer, 0.5, -0.5)).toBeLessThan(0.000001)
    // At t=.5 this cubic is exactly (50, 75); symmetry also halves arc length.
    expect(nearestDistance(buffer, 0, 0.25)).toBeLessThan(0.000001)
    for (const point of coordinates(buffer)) {
      expect(point.x).toBeGreaterThanOrEqual(-0.5)
      expect(point.x).toBeLessThanOrEqual(0.5)
      expect(point.y).toBeGreaterThanOrEqual(-0.5)
      expect(point.y).toBeLessThanOrEqual(0.25)
    }
  })
})
