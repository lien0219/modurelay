<template>
  <section
    ref="root"
    class="home-flow"
    :class="{ 'is-playing': isPlaying, 'is-motion-enabled': motionEnabled }"
    :style="{ '--flow-play-state': isPlaying ? 'running' : 'paused' }"
    :aria-label="previewLabel"
    @pointerleave="pointerInside = false"
    @focusin="focusInside = true"
    @focusout="handleFocusOut"
  >
    <div class="home-flow-stage">
      <svg
        class="home-flow-lines"
        viewBox="0 0 1000 320"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path v-for="(_, index) in inputs" :key="'in-' + index" :d="inputPath(index)" />
        <path v-for="(_, index) in outputs" :key="'out-' + index" :d="outputPath(index)" />
        <path
          v-if="inputs.length"
          :key="'selected-in-' + inputIndex"
          class="home-flow-trace home-flow-trace-input"
          :d="inputPath(inputIndex)"
        />
        <path
          v-if="outputs.length"
          :key="'selected-out-' + outputIndex"
          class="home-flow-trace home-flow-trace-output"
          :d="outputPath(outputIndex)"
        />
      </svg>

      <div class="home-flow-list home-flow-inputs">
        <button
          v-for="(input, index) in inputs"
          :key="index"
          type="button"
          class="home-flow-item home-flow-input"
          :aria-pressed="inputIndex === index"
          @pointerenter="pausePointer"
          @pointerleave="pointerInside = false"
          @click="selectNode('input', index)"
        >
          <span class="home-flow-item-index">0{{ index + 1 }}</span>
          <span>{{ input }}</span>
          <span class="home-flow-item-arrow" aria-hidden="true">
            {{ inputIndex === index ? '↗' : '·' }}
          </span>
        </button>
      </div>

      <div class="home-flow-center">
        <div
          class="home-flow-card-stack"
          @pointerenter="pausePointer"
          @pointerleave="pointerInside = false"
        >
          <span class="home-flow-card-back home-flow-card-back-far" aria-hidden="true"></span>
          <span class="home-flow-card-back home-flow-card-back-near" aria-hidden="true"></span>
          <Transition name="home-flow-card" :css="motionEnabled" @before-leave="hideLeavingCard">
            <div :key="selectionKey" class="home-flow-core">
              <div class="home-flow-brand">
                <span class="home-flow-mark"><img :src="logo" alt="" /></span>
                <strong>{{ name }}</strong>
              </div>
              <div class="home-flow-core-capability">
                {{ capabilities[capabilityIndex] || label }}
              </div>
              <div class="home-flow-core-footer">
                <span>{{ label }}</span>
                <span aria-hidden="true">→</span>
                <span>{{ outputs[outputIndex] }}</span>
              </div>
            </div>
          </Transition>
        </div>
        <p class="home-flow-selection">
          <span>{{ inputs[inputIndex] }}</span>
          <span v-if="inputs.length && outputs.length" aria-hidden="true">→</span>
          <span>{{ outputs[outputIndex] }}</span>
        </p>
      </div>

      <div class="home-flow-list home-flow-outputs">
        <button
          v-for="(output, index) in outputs"
          :key="index"
          type="button"
          class="home-flow-item home-flow-output"
          :aria-pressed="outputIndex === index"
          @pointerenter="pausePointer"
          @pointerleave="pointerInside = false"
          @click="selectNode('output', index)"
        >
          <span class="home-flow-output-mark" aria-hidden="true"></span>
          <span>{{ output }}</span>
          <span class="home-flow-item-arrow" aria-hidden="true">
            {{ outputIndex === index ? '↗' : '·' }}
          </span>
        </button>
      </div>
    </div>
    <div v-if="capabilities.length" class="home-flow-steps" role="group" :aria-label="label">
      <button
        v-for="(capability, index) in capabilities"
        :key="index"
        class="home-flow-step"
        type="button"
        :aria-pressed="capabilityIndex === index"
        @pointerenter="pausePointer"
        @pointerleave="pointerInside = false"
        @click="selectNode('capability', index)"
      >
        <span>0{{ index + 1 }}</span>
        {{ capability }}
      </button>
    </div>
    <p class="home-flow-announcement" role="status" aria-live="polite" aria-atomic="true">
      {{ manualAnnouncement }}
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

const props = withDefaults(
  defineProps<{
    name: string
    logo: string
    inputs: string[]
    outputs: string[]
    capabilities: string[]
    label: string
    previewLabel: string
    locale?: 'zh' | 'en'
  }>(),
  { locale: 'en' }
)

const root = ref<HTMLElement | null>(null)
const selectedInput = ref(0)
const selectedOutput = ref(0)
const selectedCapability = ref(0)
const mounted = ref(false)
const inView = ref(false)
const pageVisible = ref(false)
const reducedMotion = ref(false)
const pointerInside = ref(false)
const focusInside = ref(false)
const manualAnnouncement = ref('')
let timer: number | undefined
let observer: IntersectionObserver | undefined
let media: MediaQueryList | null = null
let stopMedia: (() => void) | undefined
const inputIndex = computed(() =>
  Math.min(selectedInput.value, Math.max(0, props.inputs.length - 1))
)
const outputIndex = computed(() =>
  Math.min(selectedOutput.value, Math.max(0, props.outputs.length - 1))
)
const capabilityIndex = computed(() =>
  Math.min(selectedCapability.value, Math.max(0, props.capabilities.length - 1))
)
const selectionKey = computed(
  () => inputIndex.value + '-' + outputIndex.value + '-' + capabilityIndex.value
)
const hasMultipleSelections = computed(
  () => Math.max(props.inputs.length, props.outputs.length, props.capabilities.length) > 1
)
const motionEnabled = computed(
  () => mounted.value && inView.value && pageVisible.value && !reducedMotion.value
)
const isPlaying = computed(
  () =>
    motionEnabled.value && hasMultipleSelections.value && !pointerInside.value && !focusInside.value
)

function stopTimer() {
  if (timer !== undefined) window.clearTimeout(timer)
  timer = undefined
}

function scheduleNext() {
  stopTimer()
  if (!isPlaying.value) return
  timer = window.setTimeout(() => {
    timer = undefined
    if (!isPlaying.value) return
    selectedInput.value = (inputIndex.value + 1) % Math.max(1, props.inputs.length)
    selectedOutput.value = (outputIndex.value + 1) % Math.max(1, props.outputs.length)
    selectedCapability.value = (capabilityIndex.value + 1) % Math.max(1, props.capabilities.length)
    scheduleNext()
  }, 4000)
}

function selectNode(type: 'input' | 'output' | 'capability', index: number) {
  if (type === 'input') selectedInput.value = index
  if (type === 'output') selectedOutput.value = index
  if (type === 'capability') selectedCapability.value = index
  manualAnnouncement.value = [
    props.inputs[inputIndex.value],
    props.outputs[outputIndex.value],
    props.capabilities[capabilityIndex.value] || props.label
  ]
    .filter(Boolean)
    .join(' → ')
  scheduleNext()
}

function hideLeavingCard(element: Element) {
  element.setAttribute('aria-hidden', 'true')
}

function pausePointer(event: PointerEvent) {
  if (event.pointerType !== 'touch') pointerInside.value = true
}

function handleFocusOut(event: FocusEvent) {
  focusInside.value = !!event.relatedTarget && !!root.value?.contains(event.relatedTarget as Node)
}

function handleVisibility() {
  pageVisible.value = document.visibilityState !== 'hidden'
}

function handleMotionChange() {
  reducedMotion.value = media?.matches ?? false
}

watch(isPlaying, scheduleNext, { flush: 'sync' })
watch(() => [props.inputs.length, props.outputs.length, props.capabilities.length], scheduleNext)

onMounted(() => {
  media = getReducedMotionQuery()
  reducedMotion.value = media?.matches ?? true
  stopMedia = listenToMediaQuery(media, handleMotionChange)
  handleVisibility()
  document.addEventListener('visibilitychange', handleVisibility)
  mounted.value = true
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
  stopMedia?.()
  document.removeEventListener('visibilitychange', handleVisibility)
})

function inputPath(index: number) {
  const y = (((index + 0.5) * 320) / props.inputs.length).toFixed(3)
  return 'M 240 ' + y + ' C 350 ' + y + ' 345 160 400 160'
}

function outputPath(index: number) {
  const y = (((index + 0.5) * 320) / props.outputs.length).toFixed(3)
  return 'M 600 160 C 655 160 650 ' + y + ' 760 ' + y
}
</script>

<style scoped>
.home-flow {
  --flow-accent: var(--home-accent, var(--prism-mint-ink));
  --flow-text-accent: var(--prism-link, var(--flow-accent));
  --flow-line: var(--home-line, var(--prism-border));
  --flow-glass-bg: var(
    --home-glass-bg,
    color-mix(in srgb, var(--home-panel, var(--prism-panel)) 84%, transparent)
  );
  --flow-glass-edge: var(--home-glass-edge, var(--flow-line));
  --flow-glass-shine: var(--home-glass-shine, var(--prism-highlight));
  width: 100%;
  min-width: 0;
  color: var(--prism-text);
}
.home-flow-stage {
  position: relative;
  display: grid;
  min-height: 320px;
  grid-template-columns: minmax(0, 24fr) minmax(0, 52fr) minmax(0, 24fr);
  align-items: center;
}
.home-flow-lines {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}
.home-flow-lines path {
  fill: none;
  stroke: var(--flow-line);
  stroke-width: 1;
  vector-effect: non-scaling-stroke;
}
.home-flow-lines .home-flow-trace {
  stroke: var(--flow-accent);
  stroke-width: 1.8;
  stroke-dasharray: 6 5;
  animation: home-flow-stream 1100ms linear infinite;
  animation-play-state: var(--flow-play-state, paused);
}
.home-flow-lines .home-flow-trace-output {
  animation-delay: -550ms;
}
.home-flow-list {
  position: relative;
  z-index: 1;
  display: grid;
  min-width: 0;
  min-height: 320px;
  grid-auto-rows: minmax(min-content, 1fr);
  align-self: stretch;
}
.home-flow-item {
  position: relative;
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 64px;
  align-self: center;
  align-items: center;
  gap: 12px;
  margin-block: 6px;
  padding: 13px 15px;
  border: 1px solid var(--flow-glass-edge);
  border-radius: 19px;
  background: var(--home-panel, var(--prism-panel));
  background: var(--flow-glass-bg);
  box-shadow:
    inset 0 1px 0 var(--flow-glass-shine),
    inset 0 -1px 0 color-mix(in srgb, var(--flow-line) 26%, transparent),
    0 9px 22px -17px var(--prism-shadow-color);
  color: var(--prism-body);
  font-size: 14px;
  font-weight: 550;
  line-height: 1.65;
  text-align: left;
  cursor: pointer;
  isolation: isolate;
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px));
  backdrop-filter: blur(var(--home-glass-blur, 16px));
  transition: transform 200ms ease;
}
.home-flow-item::before {
  position: absolute;
  z-index: -1;
  inset: 0;
  border-radius: inherit;
  background: linear-gradient(
    128deg,
    var(--flow-glass-shine),
    transparent 43%,
    color-mix(in srgb, var(--flow-accent) 7%, transparent)
  );
  opacity: 0.52;
  content: '';
  pointer-events: none;
  transition: opacity 200ms ease;
}
.home-flow-item::after {
  position: absolute;
  top: calc(50% - 4px);
  width: 8px;
  height: 8px;
  border: 2px solid var(--flow-glass-edge);
  border-radius: 50%;
  background: var(--home-panel, var(--prism-panel));
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--prism-panel) 55%, transparent);
  content: '';
  pointer-events: none;
}
.home-flow-input::after {
  right: -4px;
}
.home-flow-output::after {
  left: -4px;
}
.home-flow-item
  > span:not(.home-flow-item-index):not(.home-flow-item-arrow):not(.home-flow-output-mark) {
  min-width: 0;
  overflow-wrap: anywhere;
}
.home-flow-item-index {
  flex: 0 0 auto;
  color: var(--prism-muted);
  font:
    10px/1.6 ui-monospace,
    monospace;
}
.home-flow-item-arrow {
  flex: 0 0 auto;
  margin-left: auto;
  color: var(--prism-muted);
  font-size: 16px;
}
.home-flow-item[aria-pressed='true'] {
  border-color: color-mix(in srgb, var(--flow-accent) 32%, var(--flow-glass-edge));
  color: var(--prism-text);
  background:
    linear-gradient(128deg, color-mix(in srgb, var(--flow-accent) 6%, transparent), transparent),
    var(--flow-glass-bg);
}
.home-flow-item[aria-pressed='true']::before {
  opacity: 0.8;
}
.home-flow-item[aria-pressed='true']::after {
  border-color: var(--flow-accent);
  background: var(--flow-accent);
}
.home-flow-item[aria-pressed='true'] .home-flow-item-arrow,
.home-flow-item[aria-pressed='true'] .home-flow-item-index {
  color: var(--flow-text-accent);
}
.home-flow-step:hover {
  color: var(--prism-text);
  background: color-mix(in srgb, var(--flow-accent) 7%, transparent);
}
.home-flow-item:focus-visible {
  transform: translateY(-2px);
}
.home-flow-item:focus-visible::before {
  opacity: 1;
}
.home-flow :where(button):focus-visible {
  outline: 2px solid var(--flow-accent);
  outline-offset: 4px;
}
.home-flow-output-mark {
  width: 7px;
  height: 7px;
  flex: 0 0 auto;
  border: 1px solid var(--prism-muted);
  border-radius: 50%;
}
.home-flow-output[aria-pressed='true'] .home-flow-output-mark {
  border-color: var(--flow-accent);
  background: var(--flow-accent);
}
.home-flow-center {
  position: relative;
  z-index: 1;
  display: grid;
  min-width: 0;
  width: min(280px, calc(100% - 48px));
  justify-self: center;
}
.home-flow-card-stack {
  position: relative;
  display: grid;
  min-width: 0;
  isolation: isolate;
  transition: transform 220ms ease;
}
.home-flow-card-back {
  position: absolute;
  z-index: -1;
  inset: 0;
  border: 1px solid var(--flow-glass-edge);
  border-radius: 24px;
  background: var(--home-panel, var(--prism-panel));
  background:
    linear-gradient(145deg, var(--flow-glass-shine), transparent 50%), var(--flow-glass-bg);
  box-shadow: inset 0 1px 0 var(--flow-glass-shine);
  pointer-events: none;
}
.home-flow-card-back-far {
  opacity: 0.4;
  transform: translate3d(12px, -12px, 0) rotate(3deg) scale(0.93);
}
.home-flow-card-back-near {
  opacity: 0.7;
  transform: translate3d(-7px, -6px, 0) rotate(-2deg) scale(0.97);
}
.home-flow-core {
  position: relative;
  grid-area: 1 / 1;
  min-width: 0;
  padding: 24px 22px 0;
  overflow: hidden;
  border: 1px solid var(--flow-glass-edge);
  border-radius: 24px;
  background: var(--home-panel, var(--prism-panel));
  background:
    linear-gradient(
      132deg,
      color-mix(in srgb, var(--flow-glass-shine) 46%, transparent),
      transparent 42%,
      color-mix(in srgb, var(--flow-accent) 6%, transparent)
    ),
    var(--flow-glass-bg);
  box-shadow:
    inset 0 1px 0 var(--flow-glass-shine),
    inset 0 -1px 0 color-mix(in srgb, var(--flow-line) 30%, transparent),
    var(--home-glass-shadow, 0 24px 48px -32px var(--prism-shadow-color));
  -webkit-backdrop-filter: blur(var(--home-glass-blur, 16px));
  backdrop-filter: blur(var(--home-glass-blur, 16px));
}
.home-flow-core::before,
.home-flow-core::after {
  position: absolute;
  inset: 0;
  border-radius: inherit;
  content: '';
  pointer-events: none;
}
.home-flow-core::before {
  background: linear-gradient(
    125deg,
    transparent 13%,
    color-mix(in srgb, var(--flow-glass-shine) 65%, transparent) 13.3%,
    transparent 28%,
    transparent 64%,
    color-mix(in srgb, var(--flow-glass-shine) 45%, transparent) 64.3%,
    transparent 79%
  );
  opacity: 0.6;
}
.home-flow-core::after {
  inset: 2px;
  border: 1px solid color-mix(in srgb, var(--flow-glass-shine) 38%, transparent);
  border-radius: 22px;
}
.home-flow-core > * {
  position: relative;
  z-index: 1;
}
.home-flow-card-enter-active,
.home-flow-card-leave-active {
  transition:
    transform 480ms cubic-bezier(0.22, 0.8, 0.25, 1),
    opacity 360ms ease;
}
.home-flow-card-enter-active {
  z-index: 2;
}
.home-flow-card-leave-active {
  z-index: 1;
  pointer-events: none;
}
.home-flow-card-enter-from {
  opacity: 0;
  transform: translate3d(18px, 14px, 0) rotate(3deg) scale(0.97);
}
.home-flow-card-leave-to {
  opacity: 0;
  transform: translate3d(-20px, -10px, 0) rotate(-3deg) scale(0.97);
}
.home-flow:not(.is-motion-enabled) :is(.home-flow-card-enter-active, .home-flow-card-leave-active) {
  transition: none;
}
.home-flow-brand {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  margin-top: 0;
}
.home-flow-mark {
  display: grid;
  width: 30px;
  height: 30px;
  flex: 0 0 auto;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--flow-line);
  border-radius: 9px;
  background: var(--prism-panel);
}
.home-flow-mark img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.home-flow-brand strong {
  min-width: 0;
  font-size: 15px;
  font-weight: 650;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.home-flow-core-capability {
  min-height: 35px;
  margin-block: 15px 23px;
  color: var(--prism-text);
  font-size: clamp(18px, 2vw, 23px);
  font-weight: 650;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.home-flow-core-footer {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-inline: -22px;
  padding: 12px 22px;
  border-top: 1px solid var(--flow-line);
  background: color-mix(in srgb, var(--prism-panel) 24%, transparent);
  color: var(--flow-text-accent);
  font-size: 11px;
  line-height: 1.6;
}
.home-flow-core-footer > span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.home-flow-selection {
  position: absolute;
  top: calc(100% + 17px);
  left: -25%;
  display: flex;
  width: 150%;
  justify-content: center;
  gap: 10px;
  margin: 0;
  color: var(--prism-muted);
  font-size: 11px;
  line-height: 1.8;
  text-align: center;
}
.home-flow-selection > span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.home-flow-steps {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 38px;
}
.home-flow-step {
  display: inline-flex;
  min-height: 44px;
  align-items: center;
  gap: 10px;
  padding: 8px 16px;
  border: 1px solid transparent;
  border-radius: 999px;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.6;
  transition:
    color 180ms ease,
    background-color 180ms ease,
    border-color 180ms ease;
}
.home-flow-step > span {
  font:
    10px/1.6 ui-monospace,
    monospace;
}
.home-flow-step[aria-pressed='true'] {
  border-color: var(--flow-line);
  color: var(--prism-text);
  background: var(--home-panel, var(--prism-panel));
}
.home-flow-step[aria-pressed='true'] > span {
  color: var(--flow-text-accent);
}
.home-flow-announcement {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
@keyframes home-flow-stream {
  to {
    stroke-dashoffset: -22;
  }
}
@media (hover: hover) and (pointer: fine) {
  .home-flow-item:hover {
    border-color: color-mix(in srgb, var(--flow-accent) 38%, var(--flow-glass-edge));
    color: var(--prism-text);
    box-shadow:
      inset 0 1px 0 var(--flow-glass-shine),
      0 14px 28px -19px var(--prism-shadow-color);
    transform: translateY(-2px);
  }
  .home-flow-item:hover::before {
    opacity: 1;
  }
  .home-flow-card-stack:hover {
    transform: translateY(-2px);
  }
}
.home-flow-item:active {
  transform: translateY(0);
}
@media (max-width: 760px) {
  .home-flow-stage {
    grid-template-columns: minmax(0, 1fr);
    gap: 30px;
  }
  .home-flow-lines {
    display: none;
  }
  .home-flow-list {
    min-height: 0;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .home-flow-item {
    min-height: 64px;
    gap: 8px;
    margin-block: 0;
    padding: 11px 12px;
    border-radius: 16px;
    font-size: 12px;
  }
  .home-flow-item::after {
    display: none;
  }
  .home-flow-center {
    width: min(290px, calc(100% - 28px));
    margin-block: 7px 38px;
  }
  .home-flow-core {
    padding-top: 20px;
  }
  .home-flow-core-capability {
    margin-block: 13px 18px;
    font-size: 23px;
  }
  .home-flow-selection {
    left: -7%;
    width: 114%;
    gap: 7px;
    font-size: 10px;
  }
  .home-flow-steps {
    gap: 2px;
    margin-top: 24px;
  }
  .home-flow-step {
    gap: 6px;
    padding-inline: 10px;
    font-size: 11px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .home-flow-lines .home-flow-trace {
    animation: none;
  }
  .home-flow-item,
  .home-flow-item::before,
  .home-flow-card-stack,
  .home-flow-step,
  .home-flow-card-enter-active,
  .home-flow-card-leave-active {
    transition: none;
  }
  .home-flow-card-enter-from,
  .home-flow-card-leave-to,
  .home-flow-item:hover,
  .home-flow-item:focus-visible,
  .home-flow-card-stack:hover {
    transform: none;
  }
}
@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .home-flow-item,
  .home-flow-core {
    background: var(--home-panel, var(--prism-panel));
  }
}
</style>
