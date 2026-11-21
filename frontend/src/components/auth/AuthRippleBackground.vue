<template>
  <div ref="root" class="auth-ripple-background" aria-hidden="true">
    <canvas ref="canvas"></canvas>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

const props = defineProps<{ isDark: boolean }>()
const root = ref<HTMLElement | null>(null)
const canvas = ref<HTMLCanvasElement | null>(null)
const BUCKETS = 12
const heads = new Int32Array(BUCKETS)
const pointer = { x: -1000, y: -1000, active: false }
const ripples: { x: number; y: number; start: number }[] = []
const disposers: (() => void)[] = []
let context: CanvasRenderingContext2D | null = null
let media: MediaQueryList | null = null
let observer: ResizeObserver | null = null
let points = new Float32Array(0)
let positions = new Float32Array(0)
let links = new Int32Array(0)
let width = 0
let height = 0
let ratio = 0
let frame = 0
let lastPaint: number | null = null
let elapsed = 0
let needsResize = true
let mounted = false
let reduced = true
let saveData = false
let interval = 1000 / 30
let primary = ''
let accent = ''

function readColors() {
  if (!root.value) return
  const style = window.getComputedStyle(root.value)
  primary = style.getPropertyValue('--prism-primary').trim() || style.color
  accent = style.getPropertyValue('--gateway-info').trim() || primary
}

function resize() {
  if (!canvas.value || !root.value || !context) return
  const bounds = root.value.getBoundingClientRect()
  const nextWidth = Math.max(1, Math.round(bounds.width || window.innerWidth))
  const nextHeight = Math.max(1, Math.round(bounds.height || window.innerHeight))
  // Bound the backing store even on wide, high-DPI displays.
  const nextRatio = Math.min(window.devicePixelRatio || 1, 1.25, Math.sqrt(2_000_000 / (nextWidth * nextHeight)))
  needsResize = false
  if (width === nextWidth && height === nextHeight && ratio === nextRatio) return
  width = nextWidth
  height = nextHeight
  ratio = nextRatio
  canvas.value.width = Math.round(width * ratio)
  canvas.value.height = Math.round(height * ratio)
  context.setTransform(ratio, 0, 0, ratio, 0, 0)

  const constrained = width < 720 || (navigator.hardwareConcurrency > 0 && navigator.hardwareConcurrency <= 4)
  interval = 1000 / (constrained ? 24 : 30)
  const spacing = saveData ? 36 : constrained ? 24 : 22
  const columns = Math.max(18, Math.ceil(width / spacing))
  const rows = Math.max(22, Math.min(66, Math.ceil(height / spacing)))
  const count = Math.min(saveData ? 1100 : constrained ? 2200 : 4200, columns * rows)
  points = new Float32Array(count * 5)
  positions = new Float32Array(count * 2)
  links = new Int32Array(count)
  // Cache the water sheet's coordinates and phase offsets; no per-frame allocation.
  for (let i = 0; i < count; i++) {
    const row = Math.floor(i / columns)
    const x = ((i % columns) + (row % 2) * 0.5) / Math.max(1, columns - 1)
    const y = row / Math.max(1, Math.ceil(count / columns) - 1)
    const offset = i * 5
    points[offset] = x
    points[offset + 1] = y
    points[offset + 2] = Math.hypot((x - 0.3) * 1.1, (y - 0.5) * 0.8) * 23
    points[offset + 3] = Math.sin(x * 8 + y * 5)
    // Keep the entire viewport covered, with a calmer region behind the form.
    points[offset + 4] = 0.45 + Math.min(0.55, Math.abs(x - 0.64) * 1.1)
  }
  root.value.dataset.particles = String(count)
}

function draw() {
  if (!context) return
  if (needsResize) resize()
  context.clearRect(0, 0, width, height)
  heads.fill(-1)
  const time = reduced || saveData ? 0 : elapsed
  const amplitude = Math.min(height * 0.044, 42)
  for (let index = 0; index < links.length; index++) {
    const source = index * 5
    const u = points[source]
    const v = points[source + 1]
    const phase = points[source + 2] - time * 0.62
    const crest = Math.sin(phase)
    let x = u * (width + 64) - 32 + Math.cos(v * 7 + time * 0.34) * 14 + crest * (u - 0.3) * 22
    let y = v * (height + 100) - 50 + crest * amplitude + Math.sin(u * 8 + v * 9 + time * 0.42) * amplitude * 0.45
    let lift = 0
    if (pointer.active && !reduced && !saveData) {
      const dx = x - pointer.x
      const dy = y - pointer.y
      const distance = Math.hypot(dx, dy)
      const influence = Math.max(0, 1 - distance / 180)
      lift += influence * Math.sin(distance * 0.045 - time * 2) * 10
      x += dx * influence * 0.035
    }
    for (const ripple of ripples) {
      const age = time - ripple.start
      const distance = Math.hypot(x - ripple.x, y - ripple.y)
      const edge = distance - age * 125
      if (Math.abs(edge) < 90) {
        lift += Math.cos(edge * 0.035) * (1 - Math.abs(edge) / 90) * (1 - age / 3.2) * 15
      }
    }
    y += lift
    positions[index * 2] = x
    positions[index * 2 + 1] = y
    const strength = (0.18 + ((crest + 1) * 0.5) ** 2 * 0.72 + points[source + 3] * 0.08) * points[source + 4]
    const bucket = Math.max(0, Math.min(BUCKETS - 1, Math.floor(strength * BUCKETS)))
    links[index] = heads[bucket]
    heads[bucket] = index
  }
  // Batch the particles into twelve paths rather than thousands of fill calls.
  for (let bucket = 0; bucket < BUCKETS; bucket++) {
    if (heads[bucket] < 0) continue
    context.beginPath()
    context.fillStyle = bucket % 3 === 0 ? accent : primary
    context.globalAlpha = (props.isDark ? 0.055 : 0.07) + (bucket / BUCKETS) * (props.isDark ? 0.44 : 0.42)
    const radius = 0.55 + bucket / BUCKETS * 0.75
    for (let index = heads[bucket]; index >= 0; index = links[index]) {
      const x = positions[index * 2]
      const y = positions[index * 2 + 1]
      context.moveTo(x + radius, y)
      context.arc(x, y, radius, 0, Math.PI * 2)
    }
    context.fill()
  }
  context.globalAlpha = 1
}

function stop() {
  if (frame) window.cancelAnimationFrame(frame)
  frame = 0
  lastPaint = null
}

function requestPaint() {
  if (mounted && context && !frame && !document.hidden) frame = window.requestAnimationFrame(paint)
}

function paint(now: number) {
  frame = 0
  if (!mounted || document.hidden || !context) return
  if (lastPaint === null || now - lastPaint >= interval || needsResize) {
    if (lastPaint !== null && !reduced && !saveData) elapsed += Math.min((now - lastPaint) / 1000, 0.08)
    lastPaint = now
    while (ripples.length && elapsed - ripples[0].start > 3.2) ripples.shift()
    draw()
  }
  if (!reduced && !saveData) requestPaint()
}

function handleMotion() {
  reduced = media?.matches ?? true
  pointer.active = false
  ripples.length = 0
  stop()
  if (root.value) root.value.dataset.mode = reduced || saveData ? 'static' : 'animated'
  requestPaint()
}

function handleResize() {
  needsResize = true
  requestPaint()
}

function handleVisibility() {
  if (document.hidden) stop()
  else requestPaint()
}

function movePointer(event: PointerEvent) {
  if (reduced || saveData || event.pointerType === 'touch') return
  pointer.x = event.clientX
  pointer.y = event.clientY
  pointer.active = true
}

function releasePointer() {
  pointer.active = false
}

function addRipple(event: PointerEvent) {
  if (reduced || saveData) return
  if (ripples.length >= 3) ripples.shift()
  ripples.push({ x: event.clientX, y: event.clientY, start: elapsed })
}

watch(() => props.isDark, () => {
  readColors()
  lastPaint = null
  requestPaint()
}, { flush: 'post' })

onMounted(() => {
  mounted = true
  try {
    context = canvas.value?.getContext('2d', { alpha: true }) ?? null
  } catch {
    context = null
  }
  if (!context) {
    if (root.value) root.value.dataset.mode = 'fallback'
    return
  }
  saveData = Boolean((navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData)
  media = getReducedMotionQuery()
  disposers.push(listenToMediaQuery(media, handleMotion))
  readColors()
  handleMotion()
  if (typeof ResizeObserver === 'function' && root.value) {
    observer = new ResizeObserver(handleResize)
    observer.observe(root.value)
  }
  window.addEventListener('resize', handleResize, { passive: true })
  document.addEventListener('visibilitychange', handleVisibility)
  const host = root.value?.parentElement
  host?.addEventListener('pointermove', movePointer, { passive: true })
  host?.addEventListener('pointerdown', addRipple, { passive: true })
  host?.addEventListener('pointerleave', releasePointer, { passive: true })
  disposers.push(() => {
    window.removeEventListener('resize', handleResize)
    document.removeEventListener('visibilitychange', handleVisibility)
    host?.removeEventListener('pointermove', movePointer)
    host?.removeEventListener('pointerdown', addRipple)
    host?.removeEventListener('pointerleave', releasePointer)
  })
})

onBeforeUnmount(() => {
  mounted = false
  stop()
  observer?.disconnect()
  disposers.forEach(dispose => dispose())
  ripples.length = 0
  context = null
  points = new Float32Array(0)
  positions = new Float32Array(0)
  links = new Int32Array(0)
  if (canvas.value) canvas.value.width = canvas.value.height = 1
})
</script>

<style scoped>
.auth-ripple-background {
  position: fixed;
  z-index: 0;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
  background: radial-gradient(ellipse at 15% 75%, var(--color-primary-soft), transparent 65%);
}
.auth-ripple-background canvas { display: block; width: 100%; height: 100%; }
.auth-ripple-background[data-mode='fallback'] canvas { display: none; }
@media (forced-colors: active) {
  .auth-ripple-background { display: none; }
}
</style>
