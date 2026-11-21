<template>
  <div ref="root" class="home-ambient-field" aria-hidden="true">
    <canvas v-show="!gpuReady" ref="canvas" class="home-ambient-field-canvas"></canvas>
    <canvas v-show="gpuReady" ref="gpuCanvas" class="home-ambient-field-canvas"></canvas>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createAmbientGpuRenderer, type AmbientGpuRenderer, type AmbientGpuFrame } from './ambientGpuRenderer'
import { AMBIENT_PALETTES, getAmbientAppearance } from './ambientParticleAppearance'
import { getAmbientAnimalSource, loadAmbientAnimalSource } from './ambientAnimalSource'
import { getAmbientShapeClouds, isAmbientShapeCloudReady, type AmbientShapeClouds } from './ambientShapeVolume'
import {
  advanceAmbientPosition,
  advanceAmbientScroll,
  AMBIENT_SHAPES,
  createAmbientParticles,
  getAmbientCanvasBudget,
  getAmbientCycle,
  getAmbientOpacity,
  getAmbientPoint,
  getAmbientPointerOffset,
  getAmbientProjection,
  type AmbientCycle,
  type AmbientParticle,
  type AmbientPoint,
  type AmbientPosition
} from './ambientFieldGeometry'

const props = defineProps<{ isDark: boolean }>()
const root = ref<HTMLElement | null>(null)
const canvas = ref<HTMLCanvasElement | null>(null)
const gpuCanvas = ref<HTMLCanvasElement | null>(null)
const gpuReady = ref(false)
let gpu: AmbientGpuRenderer | null = null
let gpuAbort: AbortController | null = null
let gpuRequested = false
let gpuRequestId = 0
let sourceTimer: ReturnType<typeof setTimeout> | null = null
let sourceRequested = false
let warmupIdle: number | null = null
let warmupTimer: ReturnType<typeof setTimeout> | null = null
let warmupClouds: AmbientShapeClouds | null = null
let warmupBudget = 0
let warmupVersion = 0
const gpuFrame: AmbientGpuFrame = {
  seconds: 0, cycle: { phase: 'scatter', shape: 'ai', reform: 0 },
  scroll: { velocity: 0, activity: 0 }, pointer: null,
  isDark: false, reducedMotion: true, delta: 0
}
const FRAME_INTERVAL = 1000 / 30
const cycle: AmbientCycle = { phase: 'scatter', shape: 'ai', reform: 0 }
const nextCycle: AmbientCycle = { phase: 'scatter', shape: 'ai', reform: 0 }
const point: AmbientPoint = { x: 0, y: 0, radius: 0, opacity: 0, trail: 0 }
const pointer = { x: 0, y: 0 }
const force = { x: 0, y: 0 }
const scroll = { velocity: 0, activity: 0 }
const projection = getAmbientProjection(0)
const cameraPointer = { x: 0, y: 0 }
const appearance = getAmbientAppearance(0, false, false, cycle)
const TONE_BUCKETS = 16
const SIZE_BUCKETS = 2
const COLOR_BUCKETS = 2
const bucketHeads = new Int32Array(TONE_BUCKETS * SIZE_BUCKETS * COLOR_BUCKETS)
const bucketColors = new Array<string>(TONE_BUCKETS * COLOR_BUCKETS)

let mounted = false
let context: CanvasRenderingContext2D | null = null
let resizeObserver: ResizeObserver | null = null
let media: MediaQueryList | null = null
let pointerMedia: MediaQueryList | null = null
let finePointer = false
let pointerHost: HTMLElement | null = null
let listeningForPointer = false
let listeningForScroll = false
let pointerActive = false
let reducedMotion = true
let frame = 0
let width = 0
let height = 0
let pixelRatio = 0
let idleSeconds = 0
let lastScrollY = 0
let pendingScroll = 0
let lastPaintAt: number | null = null
let needsResize = true
let dirty = true
let particles: AmbientParticle[] = []
let positions: AmbientPosition[] = []
let accent = ''
let ink = ''
let drawX = new Float32Array(0)
let drawY = new Float32Array(0)
let nextPoint = new Int32Array(0)

function readColors() {
  if (!root.value) return
  const style = window.getComputedStyle(root.value)
  accent = style.getPropertyValue('--home-accent').trim() || style.color
  ink = style.getPropertyValue('--prism-text').trim() || accent
  const palette = AMBIENT_PALETTES[props.isDark ? 'dark' : 'light']
  for (let group = 0; group < COLOR_BUCKETS; group++) {
    const shadow = group === 0 ? palette.shadowWarm : palette.shadowCool
    const highlight = group === 0 ? palette.highlightWarm : palette.highlightCool
    for (let tone = 0; tone < TONE_BUCKETS; tone++) {
      // Darker photographic details carry more ink on the light canvas.
      const amount = props.isDark ? (tone + 0.5) / TONE_BUCKETS : 1 - (tone + 0.5) / TONE_BUCKETS
      const red = Math.round((shadow[0] + (highlight[0] - shadow[0]) * amount) * 255)
      const green = Math.round((shadow[1] + (highlight[1] - shadow[1]) * amount) * 255)
      const blue = Math.round((shadow[2] + (highlight[2] - shadow[2]) * amount) * 255)
      bucketColors[group * TONE_BUCKETS + tone] = `rgb(${red}, ${green}, ${blue})`
    }
  }
}

function updateCycle() {
  getAmbientCycle(reducedMotion ? 5 : idleSeconds, cycle)
  const clouds = currentClouds()
  if (cycle.shape !== 'ai' && cycle.shape !== 'modurelay' &&
    (!getAmbientAnimalSource() || !clouds || !isAmbientShapeCloudReady(clouds, cycle.shape))) {
    cycle.shape = 'ai'
  }
}

function currentClouds(): AmbientShapeClouds | null {
  const count = gpu?.count || particles.length
  if (!count) return null
  const fallbackClouds = gpu ? null : particles[0]?.clouds
  if (count !== warmupBudget || (fallbackClouds && warmupClouds !== fallbackClouds)) {
    warmupBudget = count
    warmupClouds = fallbackClouds || getAmbientShapeClouds(count)
  }
  return warmupClouds
}

function cancelShapeWarmup() {
  warmupVersion++
  if (warmupIdle !== null) window.cancelIdleCallback?.(warmupIdle)
  if (warmupTimer !== null) clearTimeout(warmupTimer)
  warmupIdle = null
  warmupTimer = null
}

function nextShapeToPrepare(clouds: AmbientShapeClouds) {
  return AMBIENT_SHAPES.find((id) =>
    (id === 'ai' || id === 'modurelay' || getAmbientAnimalSource()) &&
    !isAmbientShapeCloudReady(clouds, id))
}

function queueShapeWarmup() {
  if (!mounted || document.hidden || reducedMotion ||
    warmupIdle !== null || warmupTimer !== null) return
  const clouds = currentClouds()
  if (!clouds || !nextShapeToPrepare(clouds)) return
  const version = warmupVersion
  const prepare = () => {
    warmupIdle = null
    warmupTimer = null
    if (version !== warmupVersion || !mounted || document.hidden || reducedMotion) return
    const activeClouds = currentClouds()
    const next = activeClouds && nextShapeToPrepare(activeClouds)
    // One original shape per idle task, never decoding a whole cycle in a render frame.
    if (activeClouds && next) void activeClouds[next]
    queueShapeWarmup()
  }
  if (typeof window.requestIdleCallback === 'function' && typeof window.cancelIdleCallback === 'function') {
    warmupIdle = window.requestIdleCallback(prepare, { timeout: 1000 })
  } else {
    warmupTimer = setTimeout(prepare, 0)
  }
}

function queueAnimalSource() {
  if (!mounted || document.hidden || reducedMotion || sourceRequested || sourceTimer !== null ||
    getAmbientAnimalSource()) return
  // The first text formation paints before photo download/parsing starts.
  sourceTimer = setTimeout(() => {
    sourceTimer = null
    if (!mounted || document.hidden || reducedMotion) return
    sourceRequested = true
    void loadAmbientAnimalSource().then(() => {
      if (!mounted) return
      dirty = true
      queueShapeWarmup()
      requestFrame()
    }).catch(() => {
      // Text formations remain usable when the optional local photo asset is unavailable.
    })
  }, 0)
}

function resizeCanvas() {
  if (!root.value || !canvas.value || (!context && !gpu)) return
  const bounds = root.value.getBoundingClientRect()
  const nextWidth = Math.max(1, Math.round(bounds.width || window.innerWidth))
  const nextHeight = Math.max(1, Math.round(bounds.height || window.innerHeight))
  const ratio = Math.max(1, Math.min(window.devicePixelRatio || 1, 1.5))
  if (gpu) {
    try {
      gpu.resize(nextWidth, nextHeight, ratio)
      width = nextWidth
      height = nextHeight
      pixelRatio = ratio
      root.value.dataset.count = String(gpu.count)
      needsResize = false
      return
    } catch {
      releaseGpu()
    }
  }
  if (width !== nextWidth || height !== nextHeight || pixelRatio !== ratio) {
    width = nextWidth
    height = nextHeight
    pixelRatio = ratio
    canvas.value.width = Math.round(width * ratio)
    canvas.value.height = Math.round(height * ratio)
    context?.setTransform(ratio, 0, 0, ratio, 0, 0)
    if (particles.length !== getAmbientCanvasBudget(width)) {
      particles = createAmbientParticles(width)
      drawX = new Float32Array(particles.length)
      drawY = new Float32Array(particles.length)
      nextPoint = new Int32Array(particles.length)
      positions = particles.map(() => ({ x: 0, y: 0, pointerX: 0, pointerY: 0 }))
    }
    root.value.dataset.count = String(particles.length)
    updateCycle()
    getAmbientProjection(reducedMotion ? 0 : idleSeconds, 0, 0, projection)
    particles.forEach((particle, index) => {
      getAmbientPoint(particle, width, height, idleSeconds, cycle, point, projection)
      const position = positions[index]
      position.x = point.x
      position.y = point.y
      position.pointerX = 0
      position.pointerY = 0
    })
    pointerActive = false
  }
  needsResize = false
  readColors()
}

function draw(delta = 0) {
  if (!context && !gpu) return
  updateCycle()
  const direction = scroll.velocity > 8 ? 'down' : scroll.velocity < -8 ? 'up' : 'idle'
  if (root.value) {
    if (root.value.dataset.phase !== cycle.phase) root.value.dataset.phase = cycle.phase
    if (root.value.dataset.shape !== cycle.shape) root.value.dataset.shape = cycle.shape
    if (root.value.dataset.motion !== direction) root.value.dataset.motion = direction
  }
  const localPointer =
    pointerActive && pointer.x >= 0 && pointer.x <= width && pointer.y >= 0 && pointer.y <= height
      ? pointer
      : null
  if (gpu) {
    gpuFrame.seconds = idleSeconds
    gpuFrame.cycle = cycle
    gpuFrame.scroll = scroll
    gpuFrame.pointer = localPointer
    gpuFrame.isDark = props.isDark
    gpuFrame.reducedMotion = reducedMotion
    gpuFrame.delta = delta
    try {
      gpu.render(gpuFrame)
      return
    } catch {
      releaseGpu()
      resizeCanvas()
    }
  }
  if (!context) return
  context.clearRect(0, 0, width, height)
  getAmbientAppearance(idleSeconds, props.isDark, reducedMotion, cycle, appearance)
  const opacity = appearance.entry * appearance.breath *
    (appearance.fieldAlpha + (appearance.portraitAlpha - appearance.fieldAlpha) * cycle.reform)
  const easing = 1 - Math.exp(-delta / (localPointer ? 0.085 : 0.2))
  const cameraEase = reducedMotion ? 1 : 1 - Math.exp(-delta / 0.55)
  cameraPointer.x +=
    ((localPointer ? (localPointer.x / width - 0.5) * 2 : 0) - cameraPointer.x) * cameraEase
  cameraPointer.y +=
    ((localPointer ? (localPointer.y / height - 0.5) * 2 : 0) - cameraPointer.y) * cameraEase
  getAmbientProjection(
    reducedMotion ? 0 : idleSeconds,
    cameraPointer.x,
    cameraPointer.y,
    projection
  )
  bucketHeads.fill(-1)
  const turn = appearance.spin * 0.018
  const sinTurn = Math.sin(turn)
  const cosTurn = Math.cos(turn)
  const expansion = 1 + appearance.transition * 0.007
  const centerX = width * 0.5
  const centerY = height * 0.55
  const cloud = particles[0]?.clouds[cycle.shape]
  const lightAnimal = !props.isDark && cycle.shape !== 'ai' && cycle.shape !== 'modurelay'
  const trail = Math.max(-12, Math.min(12, scroll.velocity * 0.026))
  if (Math.abs(trail) > 1) context.beginPath()
  // Warm/cool materials share fixed buffers: at most 64 fills, without per-point gradients.
  for (let index = 0; index < particles.length; index++) {
    const particle = particles[index]
    const position = positions[index]
    getAmbientPoint(particle, width, height, idleSeconds, cycle, point, projection)
    if (reducedMotion) {
      position.x = point.x
      position.y = point.y
      position.pointerX = 0
      position.pointerY = 0
    } else {
      advanceAmbientPosition(position, point, particle, height, delta, scroll)
      getAmbientPointerOffset(position, localPointer, width, force)
      position.pointerX += (force.x - position.pointerX) * easing
      position.pointerY += (force.y - position.pointerY) * easing
    }
    const localX = position.x + position.pointerX - centerX
    const localY = position.y + position.pointerY - centerY
    const x = centerX + (localX * cosTurn - localY * sinTurn) * expansion
    const y = centerY + (localX * sinTurn + localY * cosTurn) * expansion
    point.opacity = getAmbientOpacity(particle, width, height, x, y)
    if (point.opacity < 0.025) continue
    const fieldShade = 0.36 + particle.depth * 0.28
    const shade = fieldShade + ((point.shade ?? 0.5) - fieldShade) * cycle.reform
    const material = props.isDark
      ? 0.16 + shade * 0.84
      : lightAnimal
        ? (0.2 + (1 - shade) * 0.8) * (1 - cycle.reform) + (0.4 + shade * 0.6) * cycle.reform
        : 0.2 + (1 - shade) * 0.8
    const tone = Math.min(TONE_BUCKETS - 1, Math.floor(point.opacity * material * TONE_BUCKETS))
    const fieldRadius = particle.size * (width < 600 ? 0.85 : 1.15)
    const radius = fieldRadius + (point.radius - fieldRadius) * cycle.reform
    const size = radius > (width < 600 ? 1.05 : 1.45) ? 1 : 0
    const source = index * 3
    const warmth = cloud ? cloud.colors[source] - cloud.colors[source + 2] : 0
    const fieldWarm = particle.spreadX > 0.5
    const sourceWarm = Math.abs(warmth) > 0.025 ? warmth > 0 : fieldWarm
    // Stable seed thresholds stagger palette changes instead of recoloring the whole field.
    const warm = cycle.reform > particle.depth ? sourceWarm : fieldWarm
    const group = warm ? 0 : 1
    const bucket = (group * TONE_BUCKETS + tone) * SIZE_BUCKETS + size
    drawX[index] = x
    drawY[index] = y
    nextPoint[index] = bucketHeads[bucket]
    bucketHeads[bucket] = index
    if (Math.abs(trail) > 1) {
      context.moveTo(x - position.pointerX * 0.08, y - trail)
      context.lineTo(x, y - Math.sign(trail) * point.radius)
    }
  }
  if (Math.abs(trail) > 1) {
    context.strokeStyle = props.isDark ? accent : ink
    context.globalAlpha = opacity * 0.12
    context.lineWidth = 0.75
    context.stroke()
  }
  for (let bucket = 0; bucket < bucketHeads.length; bucket++) {
    if (bucketHeads[bucket] < 0) continue
    const color = Math.floor(bucket / SIZE_BUCKETS)
    const tone = color % TONE_BUCKETS
    const radius = ((width < 600 ? 0.95 : 1.25) +
      (bucket % SIZE_BUCKETS) * (width < 600 ? 0.36 : 0.5)) *
      (lightAnimal ? 1 + cycle.reform * 0.15 : 1)
    context.globalAlpha = ((tone + 0.5) / TONE_BUCKETS) * opacity
    context.fillStyle = bucketColors[color]
    context.beginPath()
    for (let index = bucketHeads[bucket]; index >= 0; index = nextPoint[index]) {
      context.moveTo(drawX[index] + radius, drawY[index])
      context.arc(drawX[index], drawY[index], radius, 0, Math.PI * 2)
    }
    context.fill()
  }
  context.globalAlpha = 1
}

function cancelFrame() {
  if (frame) window.cancelAnimationFrame(frame)
  frame = 0
  lastPaintAt = null
}

function requestFrame() {
  if (mounted && (context || gpu) && !document.hidden && !frame) {
    frame = window.requestAnimationFrame(render)
  }
}

function render(now: number) {
  frame = 0
  if (!mounted || (!context && !gpu) || document.hidden) return
  if (lastPaintAt === null || now - lastPaintAt >= FRAME_INTERVAL) {
    const delta = lastPaintAt === null ? 0 : Math.min(0.1, Math.max(0, now - lastPaintAt) / 1000)
    if (!reducedMotion) {
      advanceAmbientScroll(scroll, delta, pendingScroll)
      pendingScroll = 0
      const nextSeconds = idleSeconds + delta * (1 - scroll.activity)
      getAmbientCycle(nextSeconds, nextCycle)
      const clouds = currentClouds()
      const waitingForShape = clouds &&
        (nextCycle.shape === 'ai' || nextCycle.shape === 'modurelay' || getAmbientAnimalSource()) &&
        !isAmbientShapeCloudReady(clouds, nextCycle.shape)
      if (!waitingForShape) idleSeconds = nextSeconds
    }
    if (needsResize) resizeCanvas()
    if (dirty || !reducedMotion) draw(delta)
    queueAnimalSource()
    queueShapeWarmup()
    dirty = false
    lastPaintAt = now
  }
  if (!reducedMotion || dirty) requestFrame()
}

function handleScroll() {
  if (!mounted || !listeningForScroll) return
  // scrollY is cached by the browser; input never reads element layout.
  const next = window.scrollY
  const delta = next - lastScrollY
  lastScrollY = next
  if (delta * pendingScroll < 0) pendingScroll = delta
  else pendingScroll += delta
  pendingScroll = Math.max(-1000, Math.min(1000, pendingScroll))
}

function syncScrollInteraction() {
  const enabled = mounted && (context || gpu) && !document.hidden && !reducedMotion
  if (!enabled) {
    if (listeningForScroll) window.removeEventListener('scroll', handleScroll)
    listeningForScroll = false
    pendingScroll = 0
    scroll.velocity = 0
    scroll.activity = 0
    return
  }
  if (listeningForScroll) return
  lastScrollY = window.scrollY
  window.addEventListener('scroll', handleScroll, { passive: true })
  listeningForScroll = true
}

function handlePointerMove(event: PointerEvent) {
  if (!mounted || !listeningForPointer || (event.pointerType && event.pointerType !== 'mouse'))
    return
  // The fixed viewport canvas uses client coordinates directly, with no layout read.
  pointer.x = event.clientX
  pointer.y = event.clientY
  pointerActive = true
}

function handlePointerLeave() {
  pointerActive = false
}

function stopPointerInteraction() {
  if (listeningForPointer && pointerHost) {
    pointerHost.removeEventListener('pointermove', handlePointerMove)
    pointerHost.removeEventListener('pointerleave', handlePointerLeave)
    pointerHost.removeEventListener('pointercancel', handlePointerLeave)
    window.removeEventListener('blur', handlePointerLeave)
  }
  listeningForPointer = false
  pointerActive = false
  for (let index = 0; index < positions.length; index++) {
    positions[index].pointerX = 0
    positions[index].pointerY = 0
  }
}

function syncPointerInteraction() {
  const enabled = mounted && (context || gpu) && !document.hidden && !reducedMotion && finePointer
  if (!enabled || !pointerHost) {
    stopPointerInteraction()
    return
  }
  if (listeningForPointer) return
  pointerHost.addEventListener('pointermove', handlePointerMove, { passive: true })
  pointerHost.addEventListener('pointerleave', handlePointerLeave, { passive: true })
  pointerHost.addEventListener('pointercancel', handlePointerLeave, { passive: true })
  window.addEventListener('blur', handlePointerLeave)
  listeningForPointer = true
}

function syncPlayback() {
  cancelFrame()
  syncScrollInteraction()
  syncPointerInteraction()
  dirty = true
  requestFrame()
  ensureGpu()
}

function handlePointerPreference() {
  finePointer = pointerMedia?.matches ?? false
  syncPointerInteraction()
}

function handleResize() {
  if (!mounted) return
  needsResize = true
  dirty = true
  requestFrame()
}

function handleVisibility() {
  cancelShapeWarmup()
  if (document.hidden) cancelPendingGpu()
  else readColors()
  syncPlayback()
}

function handleMotionChange() {
  reducedMotion = media?.matches ?? true
  cancelShapeWarmup()
  if (reducedMotion) cancelPendingGpu()
  syncPlayback()
}

function releaseGpu() {
  gpu?.dispose()
  gpu = null
  gpuReady.value = false
  // Rebuild the lower-density Canvas path when WebGL is lost or unavailable.
  width = 0
  height = 0
  needsResize = true
  dirty = true
  if (root.value) root.value.dataset.renderer = 'canvas'
  if (mounted) syncPlayback()
}

function cancelPendingGpu() {
  if (gpu || !gpuRequested || !gpuAbort) return
  gpuRequestId++
  gpuAbort.abort()
  gpuAbort = null
  gpuRequested = false
}

function ensureGpu() {
  if (!mounted || document.hidden || reducedMotion || gpuRequested || !gpuCanvas.value) return
  gpuRequested = true
  const requestId = ++gpuRequestId
  gpuAbort = typeof AbortController === 'function' ? new AbortController() : null
  void createAmbientGpuRenderer(gpuCanvas.value, releaseGpu, gpuAbort?.signal).then((renderer) => {
    if (!mounted || requestId !== gpuRequestId) {
      renderer?.dispose()
      return
    }
    if (!renderer) {
      if (root.value) root.value.dataset.renderer = 'canvas'
      return
    }
    gpu = renderer
    gpuReady.value = true
    if (root.value) root.value.dataset.renderer = 'webgl'
    needsResize = true
    syncPlayback()
  }).catch(() => {
    if (mounted && requestId === gpuRequestId && root.value) root.value.dataset.renderer = 'canvas'
  })
}

watch(
  () => props.isDark,
  () => {
    if (!mounted || (!context && !gpu)) return
    dirty = true
    if (document.hidden) return
    if (needsResize) resizeCanvas()
    readColors()
    draw()
  },
  { flush: 'post' }
)

onMounted(() => {
  mounted = true
  if (root.value) root.value.dataset.renderer = 'canvas'
  try {
    context = canvas.value?.getContext('2d', { alpha: true }) ?? null
  } catch {
    context = null
  }
  pointerHost = root.value?.closest<HTMLElement>('.prism-home') ?? root.value?.parentElement ?? null
  if (typeof window.matchMedia === 'function') {
    media = window.matchMedia('(prefers-reduced-motion: reduce)')
    reducedMotion = media.matches
    if (typeof media.addEventListener === 'function')
      media.addEventListener('change', handleMotionChange)
    else media.addListener?.(handleMotionChange)
    pointerMedia = window.matchMedia('(hover: hover) and (pointer: fine)')
    finePointer = pointerMedia.matches
    if (typeof pointerMedia.addEventListener === 'function')
      pointerMedia.addEventListener('change', handlePointerPreference)
    else pointerMedia.addListener?.(handlePointerPreference)
  }
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(handleResize)
    if (root.value) resizeObserver.observe(root.value)
  }
  window.addEventListener('resize', handleResize, { passive: true })
  document.addEventListener('visibilitychange', handleVisibility)
  syncPlayback()
})

onBeforeUnmount(() => {
  mounted = false
  cancelShapeWarmup()
  gpuAbort?.abort()
  gpuAbort = null
  if (sourceTimer !== null) clearTimeout(sourceTimer)
  sourceTimer = null
  gpu?.dispose()
  gpu = null
  cancelFrame()
  syncScrollInteraction()
  stopPointerInteraction()
  resizeObserver?.disconnect()
  if (typeof media?.removeEventListener === 'function')
    media.removeEventListener('change', handleMotionChange)
  else media?.removeListener?.(handleMotionChange)
  if (typeof pointerMedia?.removeEventListener === 'function')
    pointerMedia.removeEventListener('change', handlePointerPreference)
  else pointerMedia?.removeListener?.(handlePointerPreference)
  window.removeEventListener('resize', handleResize)
  document.removeEventListener('visibilitychange', handleVisibility)
  context?.clearRect(0, 0, width, height)
  if (canvas.value) {
    canvas.value.width = 0
    canvas.value.height = 0
  }
  if (gpuCanvas.value) {
    gpuCanvas.value.width = 0
    gpuCanvas.value.height = 0
  }
  particles = []
  positions = []
  warmupClouds = null
  drawX = new Float32Array(0)
  drawY = new Float32Array(0)
  nextPoint = new Int32Array(0)
  context = null
  resizeObserver = null
  media = null
  pointerMedia = null
  pointerHost = null
})
</script>

<style scoped>
.home-ambient-field {
  position: fixed;
  z-index: 0;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: hidden;
  color: var(--home-accent, var(--color-primary));
  pointer-events: none;
  contain: paint;
}
.home-ambient-field-canvas {
  display: block;
  width: 100%;
  height: 100%;
}
</style>
