<template>
  <section
    ref="railRoot"
    class="home-provider-rail"
    :class="{
      'is-playing': isPlaying,
      'is-static': isStatic,
      'is-reduced-motion': reducedMotion
    }"
    :style="{ '--provider-play-state': isPlaying ? 'running' : 'paused' }"
    :aria-label="displayLabel"
    tabindex="0"
    @pointerenter="onPointerEnter"
    @pointerleave="hovered = false"
    @focusin="focused = true"
    @focusout="onFocusOut"
  >
    <div class="home-provider-heading">
      <p class="home-provider-label">{{ displayLabel }}</p>
    </div>

    <ul class="home-provider-names">
      <li v-for="provider in providers" :key="provider.name">{{ provider.name }}</li>
    </ul>

    <div class="home-provider-viewport" aria-hidden="true">
      <div v-for="(row, rowIndex) in rows" :key="rowIndex" class="home-provider-row">
        <div class="home-provider-track" :class="{ 'is-reversed': rowIndex === 1 }">
          <div
            v-for="copyIndex in 2"
            :key="copyIndex"
            class="home-provider-group"
            :data-copy="copyIndex === 2 ? '' : undefined"
            :aria-hidden="copyIndex === 2 ? true : undefined"
          >
            <div
              v-for="(provider, providerIndex) in row"
              :key="providerIndex"
              class="home-provider-card"
              :class="{ 'is-repeat': providerIndex >= providers.length }"
            >
              <span
                class="home-provider-symbol"
                :class="{ 'is-openai': provider.model === 'gpt-4' }"
              >
                <ModelIcon :model="provider.model" size="27px" />
              </span>
              <span>{{ provider.name }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'
import ModelIcon from '@/components/common/ModelIcon.vue'

const props = withDefaults(defineProps<{ locale?: string; label?: string }>(), {
  locale: 'zh',
  label: ''
})
const providers = [
  { name: 'OpenAI', model: 'gpt-4' },
  { name: 'Anthropic', model: 'claude' },
  { name: 'Gemini', model: 'gemini' },
  { name: 'DeepSeek', model: 'deepseek' }
]
const rows = [
  [...providers, ...providers],
  [...providers.slice(2), ...providers.slice(0, 2), ...providers.slice(2), ...providers.slice(0, 2)]
]
const displayLabel = computed(
  () => props.label || (props.locale.startsWith('zh') ? '模型厂商' : 'Model providers')
)
const railRoot = ref<HTMLElement | null>(null)
const hovered = ref(false)
const focused = ref(false)
const visible = ref(false)
const tabVisible = ref(typeof document !== 'undefined' && document.visibilityState !== 'hidden')
const media = getReducedMotionQuery()
const reducedMotion = ref(media?.matches ?? true)
let stopMedia: (() => void) | undefined
const supportsObserver = typeof IntersectionObserver === 'function'
const isStatic = computed(() => reducedMotion.value || !supportsObserver)
const isPlaying = computed(
  () => !isStatic.value && visible.value && tabVisible.value && !hovered.value && !focused.value
)
let observer: IntersectionObserver | undefined

function onPointerEnter(event: PointerEvent) {
  if (event.pointerType !== 'touch') hovered.value = true
}

function onFocusOut(event: FocusEvent) {
  const next = event.relatedTarget
  if (!(next instanceof Node) || !railRoot.value?.contains(next)) focused.value = false
}

function onMotionChange() {
  reducedMotion.value = media?.matches ?? false
}

function onVisibilityChange() {
  tabVisible.value = document.visibilityState !== 'hidden'
}

onMounted(() => {
  stopMedia = listenToMediaQuery(media, onMotionChange)
  document.addEventListener('visibilitychange', onVisibilityChange)
  if (supportsObserver && railRoot.value) {
    observer = new IntersectionObserver(
      (entries) => {
        visible.value = entries.some((entry) => entry.isIntersecting)
      },
      { threshold: 0.05 }
    )
    observer.observe(railRoot.value)
  }
})

onBeforeUnmount(() => {
  observer?.disconnect()
  stopMedia?.()
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>

<style scoped>
.home-provider-rail {
  --provider-line: var(--home-line, var(--prism-border, #d8e4df));
  --provider-surface: var(--home-panel, var(--prism-panel, #f6faf8));
  --provider-ink: var(--prism-text, #1b3029);
  --provider-muted: var(--prism-muted, #657b72);
  --provider-accent: var(--home-accent, var(--prism-mint-ink, #137a5a));
  position: relative;
  inline-size: 100%;
  max-inline-size: 1600px;
  min-inline-size: 0;
  margin-inline: auto;
  color: var(--provider-ink);
}
.home-provider-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-block-end: 18px;
}
.home-provider-label {
  margin: 0;
  color: var(--provider-muted);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.6;
  letter-spacing: 0.04em;
}
.home-provider-rail:focus-visible {
  outline: 2px solid var(--provider-accent);
  outline-offset: 5px;
}
.home-provider-viewport {
  position: relative;
  overflow: hidden;
  padding-block: 14px;
  border-block: 1px solid var(--provider-line);
  background: radial-gradient(ellipse at center, #d9f0e5 0%, transparent 68%);
  background: radial-gradient(
    ellipse at center,
    color-mix(in srgb, var(--provider-accent) 9%, transparent) 0%,
    transparent 68%
  );
  -webkit-mask-image: linear-gradient(90deg, transparent, #000 8%, #000 92%, transparent);
  mask-image: linear-gradient(90deg, transparent, #000 8%, #000 92%, transparent);
}
.home-provider-viewport::after {
  position: absolute;
  z-index: 1;
  inset-block: 12px;
  inset-inline-start: 50%;
  inline-size: 1px;
  background: linear-gradient(transparent, var(--provider-line), transparent);
  content: '';
  pointer-events: none;
}
.home-provider-row + .home-provider-row {
  margin-block-start: 10px;
}
.home-provider-track {
  display: flex;
  inline-size: max-content;
  animation: provider-drift 38s linear infinite;
  animation-play-state: var(--provider-play-state, paused);
}
.home-provider-track.is-reversed {
  animation-duration: 44s;
  animation-direction: reverse;
}
.is-playing .home-provider-track {
  will-change: transform;
}
.home-provider-group {
  display: flex;
  flex-shrink: 0;
  gap: 14px;
  padding-inline-end: 14px;
}
.home-provider-card {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 11px;
  box-sizing: border-box;
  inline-size: 156px;
  min-block-size: 62px;
  padding: 12px 16px;
  border: 1px solid var(--provider-line);
  border-radius: 14px;
  background: var(--provider-surface);
  background:
    linear-gradient(125deg, var(--home-glass-shine, #ffffffb3), transparent 64%),
    var(--home-glass-bg, var(--provider-surface));
  box-shadow:
    inset 0 1px 0 var(--home-glass-edge, var(--prism-highlight, #ffffffb3)),
    0 5px 12px -10px var(--prism-shadow-color);
  font-size: 13px;
  font-weight: 650;
  line-height: 1.4;
  white-space: nowrap;
}
.home-provider-symbol {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  inline-size: 30px;
  block-size: 30px;
}
.home-provider-symbol.is-openai :deep(path) {
  fill: currentColor;
}
.home-provider-names {
  position: absolute;
  overflow: hidden;
  inline-size: 1px;
  block-size: 1px;
  padding: 0;
  border: 0;
  clip-path: inset(50%);
  white-space: nowrap;
}
.is-static .home-provider-viewport {
  mask-image: none;
  -webkit-mask-image: none;
}
.is-static .home-provider-track {
  inline-size: 100%;
  animation: none;
}
.is-static .home-provider-row + .home-provider-row,
.is-static .home-provider-group[data-copy],
.is-static .home-provider-card.is-repeat {
  display: none;
}
.is-static .home-provider-group {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  inline-size: 100%;
  padding-inline-end: 0;
}
.is-static .home-provider-card {
  inline-size: auto;
  min-inline-size: 0;
  justify-content: center;
}
@keyframes provider-drift {
  from {
    transform: translateX(0);
  }
  to {
    transform: translateX(-50%);
  }
}
@media (max-width: 640px) {
  .home-provider-heading {
    gap: 10px;
    margin-block-end: 12px;
  }
  .home-provider-label {
    font-size: 11px;
  }
  .home-provider-card {
    inline-size: 140px;
    min-block-size: 56px;
    gap: 9px;
    padding: 10px 12px;
    font-size: 12px;
  }
  .home-provider-group {
    gap: 10px;
    padding-inline-end: 10px;
  }
  .home-provider-track {
    animation-duration: 44s;
  }
  .home-provider-track.is-reversed {
    animation-duration: 50s;
  }
  .is-static .home-provider-group {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (prefers-reduced-motion: reduce) {
  .home-provider-track {
    animation: none;
  }
  .home-provider-rail:focus-visible {
    outline: 2px solid var(--provider-accent);
    outline-offset: 5px;
  }
  .home-provider-viewport {
    background: none;
    mask-image: none;
    -webkit-mask-image: none;
  }
}
</style>
