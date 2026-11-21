import { AMBIENT_SHAPE_IDS, type AmbientShapeId } from './ambientShapePaths'
import { ambientSpatialOrder } from './ambientShapeSampling'
import { getAmbientShapeClouds, type AmbientShapeClouds } from './ambientShapeVolume'

export const AMBIENT_SHAPES = AMBIENT_SHAPE_IDS
export const AMBIENT_SHAPE_SECONDS = 9
export type AmbientShape = AmbientShapeId
export type AmbientPhase = 'scatter' | 'reform' | 'hold'

export interface AmbientParticle {
  index: number
  count: number
  spreadX: number
  spreadY: number
  depth: number
  size: number
  strength: number
  clouds: AmbientShapeClouds
}

export interface AmbientPoint {
  x: number
  y: number
  radius: number
  opacity: number
  trail: number
  shade?: number
}

export interface AmbientProjection {
  sinYaw: number
  cosYaw: number
  sinPitch: number
  cosPitch: number
}

const FRONT_PROJECTION: AmbientProjection = {
  sinYaw: 0,
  cosYaw: 1,
  sinPitch: 0,
  cosPitch: 1
}

/** One camera pose per frame; the small arc preserves photographic relief detail. */
export function getAmbientProjection(
  seconds: number,
  pointerX = 0,
  pointerY = 0,
  out: AmbientProjection = { ...FRONT_PROJECTION }
) {
  const yaw = Math.sin(seconds * 0.32) * 0.075 + Math.max(-1, Math.min(1, pointerX)) * 0.045
  const pitch = Math.sin(seconds * 0.23) * 0.032 + Math.max(-1, Math.min(1, pointerY)) * 0.025
  out.sinYaw = Math.sin(yaw)
  out.cosYaw = Math.cos(yaw)
  out.sinPitch = Math.sin(pitch)
  out.cosPitch = Math.cos(pitch)
  return out
}

export interface AmbientCycle {
  phase: AmbientPhase
  shape: AmbientShape
  reform: number
}

export interface AmbientScroll {
  velocity: number
  activity: number
}

export interface AmbientPosition {
  x: number
  y: number
  pointerX: number
  pointerY: number
}

function fraction(seed: number) {
  const value = Math.sin(seed * 127.1 + 311.7) * 43758.5453
  return value - Math.floor(value)
}

function smooth(value: number) {
  const bounded = Math.max(0, Math.min(1, value))
  return bounded * bounded * (3 - 2 * bounded)
}

/** Sampled paths and spatially ordered seeds are allocated only for each responsive budget. */
export function getAmbientCanvasBudget(width: number): number {
  return width < 600 ? 1800 : width < 1000 ? 3200 : width < 1700 ? 5200 : 6800
}

export function createAmbientParticles(width: number): AmbientParticle[] {
  const count = getAmbientCanvasBudget(width)
  const clouds = getAmbientShapeClouds(count)
  const seeds = Array.from({ length: count }, (_, index) => {
    const spreadX = fraction(index + 1)
    const spreadY = fraction(index + 101)
    return { spreadX, spreadY, order: ambientSpatialOrder(spreadX, spreadY) }
  }).sort((a, b) => a.order - b.order)
  return seeds.map((seed, index) => ({
    index,
    count,
    spreadX: seed.spreadX,
    spreadY: seed.spreadY,
    clouds,
    depth: fraction(index + 501),
    size: 0.95 + fraction(index + 301) * 0.55,
    strength: 0.76 + fraction(index + 401) * 0.16
  }))
}

/** A measured morph surrounds four seconds of a stable, readable outline. */
export function getAmbientCycle(
  seconds: number,
  out: AmbientCycle = { phase: 'scatter', shape: 'ai', reform: 0 }
): AmbientCycle {
  const time = Math.max(0, seconds)
  const stage = time % AMBIENT_SHAPE_SECONDS
  out.shape = AMBIENT_SHAPES[Math.floor(time / AMBIENT_SHAPE_SECONDS) % AMBIENT_SHAPES.length]
  if (stage < 1.5) {
    out.phase = 'scatter'
    out.reform = 0
  } else if (stage < 3.5) {
    out.phase = 'reform'
    out.reform = smooth((stage - 1.5) / 2)
  } else if (stage < 7.5) {
    out.phase = 'hold'
    out.reform = 1
  } else {
    out.phase = 'scatter'
    out.reform = 1 - smooth((stage - 7.5) / 1.5)
  }
  return out
}

export function getAmbientOpacity(
  particle: AmbientParticle,
  width: number,
  height: number,
  x: number,
  y: number
) {
  const textX = (x - width * 0.5) / Math.min(width * 0.4, 540)
  const textY = (y - height * 0.3) / Math.min(height * 0.38, 320)
  const readingFade = 1 - 0.55 * Math.exp(-(textX * textX + textY * textY) * 0.5)
  const edgeFade =
    smooth(x / 30) * smooth((width - x) / 30) * smooth(y / 50) * smooth((height - y) / 65)
  return particle.strength * readingFade * edgeFade
}

/** Pass reusable output objects from the animation loop to avoid frame allocations. */
export function getAmbientPoint(
  particle: AmbientParticle,
  width: number,
  height: number,
  seconds: number,
  cycle = getAmbientCycle(seconds),
  out: AmbientPoint = { x: 0, y: 0, radius: 0, opacity: 0, trail: 0 },
  projection: AmbientProjection = FRONT_PROJECTION
): AmbientPoint {
  const scatterX = width * (0.045 + particle.spreadX * 0.91)
  const scatterY = height * (0.09 + particle.spreadY * 0.82)
  const cloud = particle.clouds[cycle.shape]
  const scale = Math.min(width * 0.88, (height * 0.76) / cloud.aspect, 1380)
  const index = particle.index * 3
  const x = cloud.positions[index]
  const y = cloud.positions[index + 1]
  const z = cloud.positions[index + 2] - 0.07
  const rotatedX = x * projection.cosYaw + z * projection.sinYaw
  const yawZ = z * projection.cosYaw - x * projection.sinYaw
  const rotatedY = y * projection.cosPitch - yawZ * projection.sinPitch
  const depth = y * projection.sinPitch + yawZ * projection.cosPitch
  const perspective = 2.8 / (2.8 - depth)
  const shapeX = width * 0.5 + rotatedX * scale * perspective
  const shapeY = height * 0.55 + rotatedY * scale * perspective
  // Every point belongs to the filled surface, including former background dust.
  out.x = scatterX + (shapeX - scatterX) * cycle.reform
  out.y = scatterY + (shapeY - scatterY) * cycle.reform
  out.radius = particle.size * (width < 600 ? 0.85 : 1.15) * perspective
  out.opacity = getAmbientOpacity(particle, width, height, out.x, out.y)
  out.trail = 0
  const nx = cloud.normals[index]
  const ny = cloud.normals[index + 1]
  const nz = cloud.normals[index + 2]
  const lightX = nx * projection.cosYaw + nz * projection.sinYaw
  const normalZ = nz * projection.cosYaw - nx * projection.sinYaw
  const lightY = ny * projection.cosPitch - normalZ * projection.sinPitch
  const lightZ = ny * projection.sinPitch + normalZ * projection.cosPitch
  const diffuse = Math.max(0, -lightX * 0.42 - lightY * 0.48 + lightZ * 0.77)
  const texture = cloud.tones[particle.index]
  const material = (0.16 + texture * 0.84) * (0.48 + diffuse * 0.52)
  out.shade = 0.42 + (material - 0.42) * cycle.reform
  return out
}

/** Scroll input is sampled once per paint and decays into the idle loop without a snap. */
export function advanceAmbientScroll(state: AmbientScroll, delta: number, pixels: number) {
  if (delta <= 0) return state
  if (Math.abs(pixels) > 0.1) {
    const target = Math.max(-480, Math.min(480, (pixels / Math.max(delta, 0.016)) * 0.42))
    const response = 1 - Math.exp(-delta / 0.09)
    // A new direction wins even for a single small wheel event. Keeping the
    // prior sign here would only decay the old direction after input stops.
    if (target * state.velocity < 0) state.velocity = 0
    state.velocity += (target - state.velocity) * response
    state.activity += (1 - state.activity) * response
  } else {
    state.velocity *= Math.exp(-delta / 0.34)
    state.activity *= Math.exp(-delta / 0.55)
  }
  return state
}

export function advanceAmbientPosition(
  state: AmbientPosition,
  target: AmbientPoint,
  particle: AmbientParticle,
  height: number,
  delta: number,
  scroll: AmbientScroll
) {
  const restore = (1 - Math.exp(-delta * 5.5)) * (1 - scroll.activity) ** 2
  state.x += (target.x - state.x) * restore
  state.y += scroll.velocity * (0.65 + particle.depth * 0.5) * delta
  state.y += (target.y - state.y) * restore
  if (state.y > height + 24) state.y -= height + 48
  else if (state.y < -24) state.y += height + 48
  return state
}

/** Bounded outward flow with a small tangent; the caller eases the reusable offset. */
export function getAmbientPointerOffset(
  point: { x: number; y: number },
  pointer: { x: number; y: number } | null,
  width: number,
  out = { x: 0, y: 0 }
) {
  out.x = 0
  out.y = 0
  if (!pointer) return out
  const dx = point.x - pointer.x
  const dy = point.y - pointer.y
  const distance = Math.hypot(dx, dy)
  const radius = Math.max(90, Math.min(180, width * 0.13))
  if (distance >= radius) return out
  const force = (1 - distance / radius) ** 2 * 9.5
  const normalX = distance > 0.001 ? dx / distance : 0
  const normalY = distance > 0.001 ? dy / distance : -1
  out.x = (normalX - normalY * 0.25) * force
  out.y = (normalY + normalX * 0.25) * force
  return out
}
