import { getAmbientAnimalSource } from './ambientAnimalSource'
import { AMBIENT_SHAPE_IDS, type AmbientShapeId } from './ambientShapePaths'
import { ambientSpatialOrder, getAmbientShapeTargets } from './ambientShapeSampling'

export interface AmbientShapeCloud {
  positions: Float32Array
  normals: Float32Array
  tones: Float32Array
  /** Photographic color in sRGB, normalized to 0..1. */
  colors: Float32Array
  /** Height divided by width, before the small perspective rotation. */
  aspect: number
}

export type AmbientShapeClouds = Readonly<Record<AmbientShapeId, AmbientShapeCloud>>
type AnimalId = Exclude<AmbientShapeId, 'ai' | 'modurelay'>

const cache = new Map<number, AmbientShapeClouds>()
const decoded = new Map<AnimalId, Uint8Array>()

function random(seed: number) {
  const value = Math.sin(seed * 127.1 + 311.7) * 43758.5453
  return value - Math.floor(value)
}

function createCloud(count: number, aspect: number): AmbientShapeCloud {
  return {
    positions: new Float32Array(count * 3),
    normals: new Float32Array(count * 3),
    tones: new Float32Array(count),
    colors: new Float32Array(count * 3),
    aspect
  }
}

/** Decode the local, attributed photo relief once, never inside an animation frame. */
function animalCloud(id: AnimalId, count: number): AmbientShapeCloud {
  const source = getAmbientAnimalSource()!.shapes[id]
  let bytes = decoded.get(id)
  if (!bytes) {
    const binary = atob(source.data)
    bytes = new Uint8Array(binary.length)
    for (let index = 0; index < binary.length; index++) bytes[index] = binary.charCodeAt(index)
    decoded.set(id, bytes)
  }
  // Ten byte planes: X low/high, Y low/high, Z, R/G/B, normal X/Y.
  // Plane storage retains 16-bit geometry while compressing repeated fields.
  const available = bytes.length / 10
  const cloud = createCloud(count, source.aspect)
  for (let index = 0; index < count; index++) {
    const offset = Math.min(available - 1, Math.floor(((index + 0.5) * available) / count))
    const point = index * 3
    cloud.positions[point] = (bytes[offset] + bytes[offset + available] * 256) / 65535 - 0.5
    cloud.positions[point + 1] =
      ((bytes[offset + available * 2] + bytes[offset + available * 3] * 256) / 65535 - 0.5) *
      source.aspect
    cloud.positions[point + 2] = (bytes[offset + available * 4] / 255) * 0.28
    const red = bytes[offset + available * 5] / 255
    const green = bytes[offset + available * 6] / 255
    const blue = bytes[offset + available * 7] / 255
    cloud.colors[point] = red
    cloud.colors[point + 1] = green
    cloud.colors[point + 2] = blue
    cloud.tones[index] = red * 0.2126 + green * 0.7152 + blue * 0.0722
    let nx = bytes[offset + available * 8] / 127.5 - 1
    let ny = bytes[offset + available * 9] / 127.5 - 1
    let nz = Math.sqrt(Math.max(0, 1 - nx * nx - ny * ny))
    const length = Math.hypot(nx, ny, nz) || 1
    nx /= length
    ny /= length
    nz /= length
    cloud.normals[point] = nx
    cloud.normals[point + 1] = ny
    cloud.normals[point + 2] = nz
  }
  return cloud
}

export function isAmbientShapeCloudReady(clouds: AmbientShapeClouds, id: AmbientShapeId): boolean {
  return Object.getOwnPropertyDescriptor(clouds, id)?.value !== undefined
}

/** Rounded, solid strokes have a filled front, bevel and actual extrusion depth. */
function textCloud(id: 'ai' | 'modurelay', count: number): AmbientShapeCloud {
  const centerlines = getAmbientShapeTargets(count)[id]
  const radius = id === 'ai' ? 0.034 : 0.012
  const aspect = id === 'ai' ? 0.68 : 0.4
  const samples = Array.from({ length: count }, (_, index) => {
    const angle = random(index + 21) * Math.PI * 2
    const distance = Math.sqrt(random(index + 91))
    const nx = Math.cos(angle) * distance
    const ny = Math.sin(angle) * distance
    const nz = Math.sqrt(1 - distance * distance)
    const back = index % 7 === 0
    const x = centerlines[index * 2] + nx * radius
    const y = centerlines[index * 2 + 1] + ny * radius
    return {
      x,
      y,
      order: ambientSpatialOrder(x + 0.55, y / aspect + 0.5),
      z: back ? -0.045 : 0.025 + nz * 0.055,
      nx: nx * 0.7,
      ny: ny * 0.7,
      nz: back ? -1 : nz,
      tone: 0.64 + random(index + 701) * 0.36
    }
  }).sort((a, b) => a.order - b.order)
  const cloud = createCloud(count, aspect)
  samples.forEach((sample, index) => {
    const point = index * 3
    cloud.positions[point] = sample.x
    cloud.positions[point + 1] = sample.y
    cloud.positions[point + 2] = sample.z
    const normalLength = Math.hypot(sample.nx, sample.ny, sample.nz) || 1
    cloud.normals[point] = sample.nx / normalLength
    cloud.normals[point + 1] = sample.ny / normalLength
    cloud.normals[point + 2] = sample.nz / normalLength
    cloud.tones[index] = sample.tone
    // Neutral front material lets the renderer apply the page's theme accent.
    cloud.colors[point] = sample.tone
    cloud.colors[point + 1] = sample.tone
    cloud.colors[point + 2] = sample.tone
  })
  return cloud
}

/** Materialize only the displayed shape; keep at most two responsive budgets cached. */
export function getAmbientShapeClouds(count: number): AmbientShapeClouds {
  const stored = cache.get(count)
  if (stored) {
    cache.delete(count)
    cache.set(count, stored)
    return stored
  }
  const clouds = {} as Record<AmbientShapeId, AmbientShapeCloud>
  for (const id of AMBIENT_SHAPE_IDS) {
    Object.defineProperty(clouds, id, {
      configurable: true,
      enumerable: true,
      get() {
        const word = id === 'ai' || id === 'modurelay'
        // A delayed/offline photo request still leaves a complete text formation.
        // Do not cache this placeholder: the original photo becomes available on load.
        if (!word && !getAmbientAnimalSource()) return clouds.ai
        const cloud = word ? textCloud(id, count) : animalCloud(id, count)
        Object.defineProperty(clouds, id, { value: cloud, enumerable: true })
        return cloud
      }
    })
  }
  cache.set(count, clouds)
  if (cache.size > 2) cache.delete(cache.keys().next().value!)
  return clouds
}
