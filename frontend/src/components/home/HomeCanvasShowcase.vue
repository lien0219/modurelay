<template>
  <figure
    ref="root"
    class="prism-canvas-preview home-canvas-showcase"
    :class="{ 'is-playing': isPlaying, 'is-motion-enabled': motionEnabled }"
    :style="{ '--canvas-play-state': isPlaying ? 'running' : 'paused' }"
    data-home-scene
  >
    <div class="prism-canvas-frame" :class="{ 'has-image-error': imageFailed }">
      <div v-if="!imageFailed" class="home-canvas-camera" :style="{ transform: cameraTransform }">
        <div class="home-canvas-drift">
          <img
            ref="image"
            :src="screenshotSource"
            :alt="copy.alt"
            width="1600"
            height="1000"
            loading="lazy"
            decoding="async"
            @load="handleImageLoad"
            @error="handleImageError"
          />
          <svg
            v-if="imageLoaded"
            class="home-canvas-overlay"
            viewBox="0 0 1440 900"
            fill="none"
            aria-hidden="true"
          >
            <g class="home-canvas-connections">
              <path
                v-for="(path, index) in connectionPaths"
                :key="path"
                :d="path"
                class="home-canvas-trace"
                :class="{
                  'is-active': activeFocus === 2 || (activeFocus === 0 ? index < 2 : index >= 2)
                }"
                pathLength="100"
                :style="{ '--connection-delay': index * -450 + 'ms' }"
              />
            </g>
            <g v-for="(focus, index) in focusRegions" :key="index">
              <rect
                v-for="(region, regionIndex) in focus"
                :key="regionIndex"
                :x="region.x"
                :y="region.y"
                :width="region.width"
                :height="region.height"
                :rx="region.radius"
                class="home-canvas-focus-ring"
                :class="{ 'is-active': activeFocus === index }"
              />
            </g>
            <circle
              v-for="(point, index) in focusPoints"
              :key="index"
              :cx="point.x"
              :cy="point.y"
              r="5"
              class="home-canvas-focus-point"
              :class="{ 'is-active': activeFocus === index }"
            />
          </svg>
        </div>
      </div>
      <div v-else class="home-canvas-fallback">
        <p class="home-canvas-fallback-label">{{ copy.unavailable }}</p>
        <div class="home-canvas-fallback-nodes" aria-hidden="true">
          <div
            v-for="(label, index) in copy.views"
            :key="index"
            class="home-canvas-fallback-node"
            :class="{ 'is-selected': activeFocus === index }"
          >
            <span>0{{ index + 1 }}</span>
            <strong>{{ label }}</strong>
            <div class="home-canvas-fallback-lines"><i></i><i></i></div>
          </div>
        </div>
      </div>
      <span class="home-canvas-frame-shine" aria-hidden="true"></span>
    </div>
    <div class="home-canvas-toolbar">
      <div class="home-canvas-views" role="group" :aria-label="copy.controls">
        <button
          v-for="(label, index) in copy.views"
          :key="index"
          type="button"
          class="home-canvas-view"
          :aria-pressed="activeFocus === index"
          @click="selectFocus(index)"
          @keydown="handleControlKeydown($event, index)"
          @pointerenter="handleControlPointerEnter"
          @pointerleave="controlHovered = false"
          @focus="controlFocused = true"
          @blur="handleControlBlur"
        >
          <span class="home-canvas-view-number" aria-hidden="true">0{{ index + 1 }}</span>
          <span>{{ label }}</span>
          <span
            v-if="activeFocus === index"
            :key="cycle"
            class="home-canvas-view-progress"
            aria-hidden="true"
          ></span>
        </button>
      </div>
      <span class="home-canvas-toolbar-mark" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="19" height="19" fill="none">
          <path d="M3 5h5M3 5v5m18-5h-5m5 0v5M3 19h5m-5 0v-5m18 5h-5m5 0v-5" />
          <path d="M8 12h8m-4-4v8" />
        </svg>
      </span>
    </div>
    <p class="home-canvas-announcement" role="status" aria-live="polite" aria-atomic="true">
      {{ manualAnnouncement }}
    </p>
  </figure>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ isDark: boolean; locale: 'zh' | 'en' }>()
const root = ref<HTMLElement | null>(null)
const image = ref<HTMLImageElement | null>(null)
const activeFocus = ref(0)
const cycle = ref(0)
const mounted = ref(false)
const inView = ref(false)
const pageVisible = ref(false)
const reducedMotion = ref(true)
const imageLoaded = ref(false)
const imageFailed = ref(false)
const controlHovered = ref(false)
const controlFocused = ref(false)
const manualAnnouncement = ref('')
const DURATION = 4200
let timer: number | undefined
let observer: IntersectionObserver | undefined
let media: MediaQueryList | undefined

const copy = computed(() =>
  props.locale === 'zh'
    ? {
        alt: '无限画布实际工作区，展示文字节点、图片素材与工作流连线',
        controls: '画布视角',
        unavailable: '画布预览暂时不可用',
        views: ['提示词', '参考素材', '工作流连线']
      }
    : {
        alt: 'Infinite canvas workspace with text nodes, image assets and workflow connections',
        controls: 'Canvas views',
        unavailable: 'Canvas preview unavailable',
        views: ['Prompts', 'Reference assets', 'Connections']
      }
)
const screenshotSource = computed(() =>
  props.isDark
    ? '/images/home/canvas-workspace-dark.webp'
    : '/images/home/canvas-workspace-light.webp'
)

// Coordinates follow the real 1440 × 900 screenshots; the image remains untouched.
const connectionPaths = [
  'M377 331 C420 331 410 254 458 254',
  'M377 331 C420 331 410 566 458 566',
  'M888 254 C935 254 930 366 971 366',
  'M889 566 C935 566 930 366 971 366'
]
const focusRegions = [
  [{ x: 106, y: 237, width: 271, height: 188, radius: 20 }],
  [
    { x: 458, y: 147, width: 431, height: 215, radius: 3 },
    { x: 513, y: 458, width: 322, height: 214, radius: 3 }
  ],
  [{ x: 970, y: 268, width: 271, height: 199, radius: 20 }]
]
const focusPoints = [
  { x: 377, y: 331 },
  { x: 888, y: 254 },
  { x: 971, y: 366 }
]
const cameraViews = [
  'translate3d(2.4%, 0.8%, 0) scale(1.06)',
  'translate3d(0.3%, 0.6%, 0) scale(1.04)',
  'translate3d(-2.3%, 0.8%, 0) scale(1.06)'
]
const motionEnabled = computed(() =>
  mounted.value && inView.value && pageVisible.value && imageLoaded.value && !reducedMotion.value
)
const isPlaying = computed(
  () => motionEnabled.value && !controlHovered.value && !controlFocused.value
)
const cameraTransform = computed(() =>
  reducedMotion.value || !imageLoaded.value ? 'none' : cameraViews[activeFocus.value]
)

function stopTimer() {
  if (timer !== undefined) window.clearTimeout(timer)
  timer = undefined
}

function scheduleNext() {
  stopTimer()
  if (!isPlaying.value) return
  cycle.value += 1
  timer = window.setTimeout(() => {
    timer = undefined
    if (!isPlaying.value) return
    activeFocus.value = (activeFocus.value + 1) % copy.value.views.length
    scheduleNext()
  }, DURATION)
}

function selectFocus(index: number) {
  activeFocus.value = index
  manualAnnouncement.value = copy.value.views[index]
  scheduleNext()
}

async function handleControlKeydown(event: KeyboardEvent, index: number) {
  let next: number
  if (event.key === 'ArrowRight') next = (index + 1) % copy.value.views.length
  else if (event.key === 'ArrowLeft') {
    next = (index + copy.value.views.length - 1) % copy.value.views.length
  }
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = copy.value.views.length - 1
  else return
  event.preventDefault()
  selectFocus(next)
  await nextTick()
  root.value?.querySelectorAll<HTMLButtonElement>('.home-canvas-view')[next]?.focus()
}

function handleControlPointerEnter(event: PointerEvent) {
  if (event.pointerType !== 'touch') controlHovered.value = true
}

function handleControlBlur(event: FocusEvent) {
  const target = event.relatedTarget
  controlFocused.value =
    target instanceof Element &&
    target.matches('.home-canvas-view') &&
    !!root.value?.contains(target)
}

function handleImageLoad() {
  if (!mounted.value) return
  imageFailed.value = false
  imageLoaded.value = true
}

function handleImageError() {
  if (!mounted.value) return
  imageLoaded.value = false
  imageFailed.value = true
}

function handleVisibility() {
  pageVisible.value = document.visibilityState !== 'hidden'
}

function handleMotionChange() {
  reducedMotion.value = media?.matches ?? true
}

watch(isPlaying, scheduleNext, { flush: 'sync' })
watch(screenshotSource, () => {
  imageLoaded.value = false
  imageFailed.value = false
})

onMounted(() => {
  if (typeof window.matchMedia === 'function') {
    media = window.matchMedia('(prefers-reduced-motion: reduce)')
    reducedMotion.value = media.matches
    if (typeof media.addEventListener === 'function') {
      media.addEventListener('change', handleMotionChange)
    }
    else media.addListener?.(handleMotionChange)
  }
  handleVisibility()
  document.addEventListener('visibilitychange', handleVisibility)
  mounted.value = true
  if (image.value?.complete && image.value.naturalWidth > 0) imageLoaded.value = true
  if (typeof IntersectionObserver === 'function') {
    observer = new IntersectionObserver(
      (entries) => {
        if (mounted.value) inView.value = entries.some((entry) => entry.isIntersecting)
      },
      { threshold: 0 }
    )
    if (root.value) observer.observe(root.value)
  }
})

onBeforeUnmount(() => {
  mounted.value = false
  stopTimer()
  observer?.disconnect()
  if (typeof media?.removeEventListener === 'function') {
    media.removeEventListener('change', handleMotionChange)
  }
  else media?.removeListener?.(handleMotionChange)
  document.removeEventListener('visibilitychange', handleVisibility)
})
</script>

<style scoped>
.home-canvas-showcase {
  --canvas-accent: var(--home-accent, var(--prism-mint-ink));
  --canvas-line: var(--home-glass-edge, var(--prism-border));
  min-width: 0;
  padding: 9px;
  border: 1px solid var(--canvas-line);
  border-radius: 24px;
  background: var(--prism-panel);
  background: var(--home-glass-bg, var(--prism-panel));
  box-shadow: var(--home-glass-shadow, 0 24px 52px -40px var(--prism-shadow-color));
  color: var(--prism-text);
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px)) saturate(115%);
  backdrop-filter: blur(var(--home-glass-blur, 16px)) saturate(115%);
}
.prism-canvas-frame {
  position: relative;
  overflow: hidden;
  isolation: isolate;
  aspect-ratio: 16 / 10;
  border: 1px solid var(--prism-border);
  border-radius: 17px;
  background: var(--prism-soft);
}
.prism-canvas-frame.has-image-error {
  aspect-ratio: auto;
}
.home-canvas-fallback {
  display: grid;
  gap: 24px;
  padding: clamp(28px, 4vw, 64px);
}
.home-canvas-fallback-label {
  margin: 0;
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.6;
  text-align: center;
}
.home-canvas-fallback-nodes {
  display: grid;
  width: 100%;
  max-width: 760px;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-inline: auto;
}
.home-canvas-fallback-node {
  display: grid;
  min-width: 0;
  min-height: 124px;
  gap: 12px;
  padding: 18px;
  border: 1px solid var(--prism-border);
  border-radius: 14px;
  background: var(--prism-panel);
  color: var(--prism-body);
}
.home-canvas-fallback-node.is-selected {
  border-color: var(--canvas-accent);
  color: var(--prism-text);
}
.home-canvas-fallback-node > span {
  color: var(--prism-muted);
  font-family: ui-monospace, monospace;
  font-size: 11px;
}
.home-canvas-fallback-node > strong {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.home-canvas-fallback-lines {
  display: grid;
  gap: 6px;
}
.home-canvas-fallback-lines i {
  height: 4px;
  border-radius: 2px;
  background: var(--prism-soft);
}
.home-canvas-fallback-lines i:last-child {
  width: 62%;
}
.home-canvas-camera {
  width: 100%;
  height: 100%;
  transform-origin: 50% 42%;
}
.is-motion-enabled .home-canvas-camera {
  transition: transform 1100ms cubic-bezier(.22, .7, .22, 1);
}
.home-canvas-drift {
  position: relative;
  width: 100%;
  height: 100%;
  transform-origin: 50% 45%;
}
.is-motion-enabled .home-canvas-drift {
  animation: canvas-camera-drift 8400ms ease-in-out infinite alternate;
  animation-play-state: var(--canvas-play-state, paused);
}
.prism-canvas-preview img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.home-canvas-overlay {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}
.home-canvas-trace {
  stroke: var(--canvas-accent);
  stroke-width: 2;
  stroke-linecap: round;
  stroke-dasharray: 3 11;
  opacity: 0;
}
.home-canvas-trace.is-active {
  opacity: 0.72;
}
.is-motion-enabled .home-canvas-trace.is-active {
  animation: canvas-connection-flow 2800ms linear infinite;
  animation-delay: var(--connection-delay, 0ms);
  animation-play-state: var(--canvas-play-state, paused);
}
.home-canvas-focus-ring {
  stroke: var(--canvas-accent);
  stroke-width: 1.75;
  opacity: 0;
}
.home-canvas-focus-ring.is-active {
  opacity: 0.72;
}
.is-motion-enabled .home-canvas-focus-ring.is-active {
  animation: canvas-node-highlight 4200ms ease-in-out infinite;
  animation-play-state: var(--canvas-play-state, paused);
}
.home-canvas-focus-point {
  fill: var(--canvas-accent);
  stroke: var(--prism-panel);
  stroke-width: 2;
  opacity: 0;
}
.home-canvas-focus-point.is-active {
  opacity: 1;
}
.home-canvas-frame-shine {
  position: absolute;
  z-index: 2;
  inset: 0;
  border: 1px solid transparent;
  border-top-color: var(--home-glass-shine, var(--prism-highlight));
  border-radius: inherit;
  pointer-events: none;
}
.home-canvas-toolbar {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 8px 5px;
}
.home-canvas-views {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: 7px;
}
.home-canvas-view {
  position: relative;
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  padding: 8px 12px;
  border: 1px solid transparent;
  border-radius: 9px;
  background: transparent;
  color: var(--prism-body);
  cursor: pointer;
  font-size: 12px;
  line-height: 1.5;
  text-align: left;
  transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease;
}
.home-canvas-view-number {
  color: var(--prism-muted);
  font-family: ui-monospace, monospace;
  font-size: 10px;
}
.home-canvas-view[aria-pressed='true'] {
  border-color: var(--prism-border);
  background: color-mix(in srgb, var(--canvas-accent) 7%, var(--prism-panel));
  color: var(--prism-link, var(--canvas-accent));
}
.home-canvas-view:hover {
  color: var(--prism-link, var(--canvas-accent));
}
.home-canvas-view:focus-visible {
  outline: 2px solid var(--canvas-accent);
  outline-offset: 3px;
}
.home-canvas-view-progress {
  position: absolute;
  bottom: 0;
  left: 0;
  width: 100%;
  height: 2px;
  background: var(--canvas-accent);
  transform: scaleX(0);
  transform-origin: left;
}
.is-motion-enabled .home-canvas-view-progress {
  animation: canvas-focus-progress 4200ms linear both;
  animation-play-state: var(--canvas-play-state, paused);
}
.home-canvas-toolbar-mark {
  display: grid;
  width: 28px;
  height: 28px;
  flex: 0 0 auto;
  place-items: center;
  color: var(--prism-muted);
}
.home-canvas-toolbar-mark path {
  stroke: currentColor;
  stroke-width: 1.25;
  stroke-linecap: round;
}
.home-canvas-announcement {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
}
@keyframes canvas-camera-drift {
  from {
    transform: translate3d(-0.35%, 0.15%, 0) scale(1);
  }
  to {
    transform: translate3d(0.35%, -0.2%, 0) scale(1.012);
  }
}
@keyframes canvas-connection-flow {
  from {
    stroke-dashoffset: 0;
  }
  to {
    stroke-dashoffset: -56;
  }
}
@keyframes canvas-node-highlight {
  0%,
  100% {
    opacity: 0.45;
  }
  40%,
  70% {
    opacity: 0.95;
  }
}
@keyframes canvas-focus-progress {
  from {
    transform: scaleX(0);
  }
  to {
    transform: scaleX(1);
  }
}
@media (max-width: 680px) {
  .home-canvas-showcase {
    padding: 6px;
    border-radius: 18px;
  }
  .prism-canvas-frame {
    border-radius: 12px;
  }
  .home-canvas-fallback {
    gap: 18px;
    padding: 24px 18px;
  }
  .home-canvas-fallback-nodes {
    grid-template-columns: 1fr;
    gap: 8px;
  }
  .home-canvas-fallback-node {
    min-height: 0;
    grid-template-columns: 24px minmax(0, 1fr);
    align-items: center;
    padding: 12px;
  }
  .home-canvas-fallback-lines {
    display: none;
  }
  .home-canvas-toolbar {
    gap: 5px;
    padding: 10px 3px 3px;
  }
  .home-canvas-views {
    gap: 4px;
  }
  .home-canvas-view {
    min-height: 40px;
    gap: 5px;
    padding: 8px 9px;
    font-size: 11px;
  }
  .home-canvas-toolbar-mark {
    display: none;
  }
}
@media (max-width: 370px) {
  .home-canvas-view {
    padding-inline: 7px;
    font-size: 10px;
  }
  .home-canvas-view-number {
    font-size: 9px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .home-canvas-showcase .home-canvas-camera,
  .home-canvas-showcase .home-canvas-view {
    transition: none;
  }
  .home-canvas-showcase *,
  .home-canvas-showcase *::before,
  .home-canvas-showcase *::after {
    animation: none !important;
  }
}
</style>
