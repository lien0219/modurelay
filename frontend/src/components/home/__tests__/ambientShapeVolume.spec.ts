import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import animalData from '../ambientAnimalClouds.json'
import { loadAmbientAnimalFixture } from './ambientAnimalFixture'
import { AMBIENT_SHAPE_IDS, type AmbientShapeId } from '../ambientShapePaths'
import { getAmbientShapeClouds } from '../ambientShapeVolume'

const budgets = [1800, 3200, 5200, 6800, 49152]
const animals = ['lion', 'tiger', 'leopard', 'elephant', 'eagle'] as const
const words = ['ai', 'modurelay'] as const

beforeAll(loadAmbientAnimalFixture)

function extent(buffer: Float32Array, axis = 0, stride = 1) {
  let minimum = Infinity
  let maximum = -Infinity
  for (let index = axis; index < buffer.length; index += stride) {
    minimum = Math.min(minimum, buffer[index])
    maximum = Math.max(maximum, buffer[index])
  }
  return { minimum, maximum, span: maximum - minimum }
}

function maximumNormalError(normals: Float32Array) {
  let error = 0
  for (let index = 0; index < normals.length; index += 3) {
    error = Math.max(
      error,
      Math.abs(Math.hypot(normals[index], normals[index + 1], normals[index + 2]) - 1)
    )
  }
  return error
}

async function fixtureCloud(count: number) {
  vi.resetModules()
  // Independent field planes, not output produced by the baker: 16-bit XY,
  // depth, the three primary colors, and X/Y surface-normal directions.
  const bytes = [
    0, 0, 255, // X low byte
    0, 128, 255, // X high byte
    255, 0, 0, // Y low byte
    255, 128, 0, // Y high byte
    0, 255, 128, // Z
    255, 0, 0, // red
    0, 255, 0, // green
    0, 0, 255, // blue
    128, 255, 0, // normal X
    128, 128, 255 // normal Y
  ]
  const data = btoa(String.fromCharCode(...bytes))
  const source = await import('../ambientAnimalSource')
  await source.loadAmbientAnimalSource(async () => ({
    shapes: Object.fromEntries(animals.map((id) => [id, { aspect: 2, data }]))
  }))
  const volume = await import('../ambientShapeVolume')
  return volume.getAmbientShapeClouds(count).lion
}

afterEach(() => {
  vi.resetModules()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('offline ambient volume clouds', () => {
  it.each(budgets)('provides seven complete finite clouds at budget %i', (count) => {
    const clouds = getAmbientShapeClouds(count)
    expect(Object.keys(clouds)).toEqual([
      'ai', 'modurelay', 'lion', 'tiger', 'leopard', 'elephant', 'eagle'
    ])
    for (const id of AMBIENT_SHAPE_IDS) {
      const cloud = clouds[id]
      expect(cloud.positions).toBeInstanceOf(Float32Array)
      expect(cloud.normals).toBeInstanceOf(Float32Array)
      expect(cloud.tones).toBeInstanceOf(Float32Array)
      expect(cloud.colors).toBeInstanceOf(Float32Array)
      expect(cloud.positions).toHaveLength(count * 3)
      expect(cloud.normals).toHaveLength(count * 3)
      expect(cloud.tones).toHaveLength(count)
      expect(cloud.colors).toHaveLength(count * 3)
      expect(cloud.positions.every(Number.isFinite)).toBe(true)
      expect(cloud.normals.every(Number.isFinite)).toBe(true)
      expect(cloud.tones.every(Number.isFinite)).toBe(true)
      expect(cloud.colors.every((value) => Number.isFinite(value) && value >= 0 && value <= 1)).toBe(true)
      expect(Number.isFinite(cloud.aspect)).toBe(true)
      expect(cloud.aspect).toBeGreaterThan(0)
      expect(maximumNormalError(cloud.normals)).toBeLessThan(0.000001)
      const tones = extent(cloud.tones)
      expect(tones.minimum).toBeGreaterThanOrEqual(0)
      expect(tones.maximum).toBeLessThanOrEqual(1)
      expect(tones.span).toBeGreaterThan(0.05)
    }
  })

  it.each(budgets)('preserves bounded animal relief and front-facing surfaces at budget %i', (count) => {
    const clouds = getAmbientShapeClouds(count)
    for (const id of animals) {
      const cloud = clouds[id]
      const x = extent(cloud.positions, 0, 3)
      const y = extent(cloud.positions, 1, 3)
      const z = extent(cloud.positions, 2, 3)
      expect(x.minimum).toBeGreaterThanOrEqual(-0.500001)
      expect(x.maximum).toBeLessThanOrEqual(0.500001)
      expect(y.minimum).toBeGreaterThanOrEqual(-cloud.aspect / 2 - 0.000001)
      expect(y.maximum).toBeLessThanOrEqual(cloud.aspect / 2 + 0.000001)
      expect(z.minimum).toBeGreaterThanOrEqual(0)
      expect(z.maximum).toBeLessThanOrEqual(0.280001)
      // A nonzero depth span rejects an accidental return to a flat XY cloud.
      expect(z.span).toBeGreaterThan(0.01)
      let frontFaces = 0
      for (let index = 2; index < cloud.normals.length; index += 3) {
        if (cloud.normals[index] > 0) frontFaces++
      }
      expect(frontFaces / count).toBeGreaterThan(0.5)
    }
  })

  it.each(budgets)('keeps solid text fronts and backwards-facing extrusion at budget %i', (count) => {
    const clouds = getAmbientShapeClouds(count)
    for (const id of words) {
      const cloud = clouds[id]
      const x = extent(cloud.positions, 0, 3)
      const y = extent(cloud.positions, 1, 3)
      const z = extent(cloud.positions, 2, 3)
      expect(x.minimum).toBeGreaterThanOrEqual(-0.550001)
      expect(x.maximum).toBeLessThanOrEqual(0.550001)
      expect(y.minimum).toBeGreaterThanOrEqual(-cloud.aspect / 2 - 0.000001)
      expect(y.maximum).toBeLessThanOrEqual(cloud.aspect / 2 + 0.000001)
      expect(z.minimum).toBeCloseTo(-0.045, 6)
      expect(z.maximum).toBeGreaterThan(0.025)
      expect(z.maximum).toBeLessThanOrEqual(0.080001)
      let fronts = 0
      let backs = 0
      for (let index = 0; index < count; index++) {
        const point = index * 3
        if (cloud.positions[point + 2] < 0) {
          backs++
          expect(cloud.normals[point + 2]).toBeLessThan(0)
        } else {
          fronts++
          expect(cloud.positions[point + 2]).toBeGreaterThanOrEqual(0.025 - 0.000001)
          expect(cloud.normals[point + 2]).toBeGreaterThan(0)
        }
      }
      expect(fronts).toBeGreaterThan(0)
      expect(backs).toBeGreaterThan(0)
    }
  })

  it('preserves unique high-resolution animal samples and photographic color variation', () => {
    const count = 49152
    const clouds = getAmbientShapeClouds(count)
    for (const id of animals) {
      const cloud = clouds[id]
      const coordinates = new Set<number>()
      const columns = new Set<number>()
      let chromatic = 0
      for (let index = 0; index < count; index++) {
        const offset = index * 3
        const x = Math.round((cloud.positions[offset] + 0.5) * 65535)
        const y = Math.round((cloud.positions[offset + 1] / cloud.aspect + 0.5) * 65535)
        coordinates.add(y * 65536 + x)
        columns.add(x)
        const red = cloud.colors[offset]
        const green = cloud.colors[offset + 1]
        const blue = cloud.colors[offset + 2]
        if (Math.max(red, green, blue) - Math.min(red, green, blue) > 0.06) chromatic++
      }
      expect(coordinates.size).toBe(count)
      // Reject an accidental return to the old 8-bit coordinate grid.
      expect(columns.size).toBeGreaterThan(256)
      expect(chromatic / count).toBeGreaterThan(0.01)
    }
  })

  it('reuses cached clouds without sharing mutable buffers between shapes, fields or budgets', () => {
    const small = getAmbientShapeClouds(1800)
    const before = Object.fromEntries(AMBIENT_SHAPE_IDS.map((id) => [id, {
      positions: small[id].positions.slice(),
      normals: small[id].normals.slice(),
      tones: small[id].tones.slice(),
      colors: small[id].colors.slice()
    }])) as Record<AmbientShapeId, {
      positions: Float32Array
      normals: Float32Array
      tones: Float32Array
      colors: Float32Array
    }>
    const large = getAmbientShapeClouds(6800)
    expect(getAmbientShapeClouds(1800)).toBe(small)
    expect(getAmbientShapeClouds(6800)).toBe(large)
    expect(large).not.toBe(small)
    const buffers = new Set<ArrayBufferLike>()
    for (const clouds of [small, large]) {
      for (const id of AMBIENT_SHAPE_IDS) {
        for (const field of ['positions', 'normals', 'tones', 'colors'] as const) {
          const buffer = clouds[id][field].buffer
          expect(buffers.has(buffer)).toBe(false)
          buffers.add(buffer)
        }
      }
    }
    for (const id of AMBIENT_SHAPE_IDS) {
      expect(getAmbientShapeClouds(1800)[id]).toBe(small[id])
      expect(small[id].positions).toEqual(before[id].positions)
      expect(small[id].normals).toEqual(before[id].normals)
      expect(small[id].tones).toEqual(before[id].tones)
      expect(small[id].colors).toEqual(before[id].colors)
    }
  })

  it('rebuilds loaded source data deterministically without browser image, canvas or network APIs', async () => {
    const expected = getAmbientShapeClouds(1800)
    vi.resetModules()
    const fetch = vi.fn(() => { throw new Error('Runtime cloud loading must remain offline') })
    vi.stubGlobal('window', undefined)
    vi.stubGlobal('document', undefined)
    vi.stubGlobal('Image', undefined)
    vi.stubGlobal('HTMLCanvasElement', undefined)
    vi.stubGlobal('OffscreenCanvas', undefined)
    vi.stubGlobal('Path2D', undefined)
    vi.stubGlobal('fetch', fetch)
    const source = await import('../ambientAnimalSource')
    await source.loadAmbientAnimalSource(async () => animalData)
    const volume = await import('../ambientShapeVolume')
    const actual = volume.getAmbientShapeClouds(1800)
    for (const id of AMBIENT_SHAPE_IDS) {
      expect(actual[id]).not.toBe(expected[id])
      expect(actual[id].positions).toEqual(expected[id].positions)
      expect(actual[id].normals).toEqual(expected[id].normals)
      expect(actual[id].tones).toEqual(expected[id].tones)
      expect(actual[id].colors).toEqual(expected[id].colors)
      expect(actual[id].aspect).toBe(expected[id].aspect)
    }
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe('independently specified packed photo relief', () => {
  it('decodes known 16-bit endpoints, RGB colors, luminance and normalized directions', async () => {
    const cloud = await fixtureCloud(3)
    expect(cloud.aspect).toBe(2)
    const expected = [
      [-0.5, 1, 0],
      [1 / 131070, 1 / 65535, 0.28],
      [0.5, -1, 128 * 0.28 / 255]
    ]
    expected.forEach((point, index) => {
      point.forEach((value, axis) => {
        expect(cloud.positions[index * 3 + axis]).toBeCloseTo(value, 6)
      })
    })
    expect(Array.from(cloud.colors)).toEqual([1, 0, 0, 0, 1, 0, 0, 0, 1])
    expect(cloud.tones[0]).toBeCloseTo(0.2126, 6)
    expect(cloud.tones[1]).toBeCloseTo(0.7152, 6)
    expect(cloud.tones[2]).toBeCloseTo(0.0722, 6)
    // The first normal reconstructs a positive unit Z; values just beyond the
    // unit disk clamp to its equator, then normalize rather than producing NaN.
    const tiny = 1 / 255
    const equator = Math.sqrt(1 + tiny * tiny)
    const diagonal = 1 / Math.sqrt(2)
    const normals = [
      [tiny, tiny, Math.sqrt(1 - 2 * tiny * tiny)],
      [1 / equator, tiny / equator, 0],
      [-diagonal, diagonal, 0]
    ]
    normals.forEach((normal, index) => {
      normal.forEach((value, axis) => {
        expect(cloud.normals[index * 3 + axis]).toBeCloseTo(value, 6)
      })
    })
  })

  it('expands a smaller baked cloud without mixing position, normal, tone or color records', async () => {
    const cloud = await fixtureCloud(6)
    expect(Array.from(cloud.tones)).toEqual([
      expect.closeTo(0.2126, 6), expect.closeTo(0.2126, 6),
      expect.closeTo(0.7152, 6), expect.closeTo(0.7152, 6),
      expect.closeTo(0.0722, 6), expect.closeTo(0.0722, 6)
    ])
    for (let index = 0; index < 6; index += 2) {
      expect(cloud.positions.slice(index * 3, index * 3 + 3)).toEqual(
        cloud.positions.slice((index + 1) * 3, (index + 1) * 3 + 3)
      )
      expect(cloud.normals.slice(index * 3, index * 3 + 3)).toEqual(
        cloud.normals.slice((index + 1) * 3, (index + 1) * 3 + 3)
      )
      expect(cloud.colors.slice(index * 3, index * 3 + 3)).toEqual(
        cloud.colors.slice((index + 1) * 3, (index + 1) * 3 + 3)
      )
    }
  })
})
