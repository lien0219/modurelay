<template>
  <div
    ref="root"
    class="home-model-spectrum"
    :class="{ 'is-playing': isPlaying, 'is-motion-enabled': motionEnabled }"
    :style="{ '--spectrum-play-state': isPlaying ? 'running' : 'paused' }"
    @pointerenter="onPointerEnter"
    @pointerleave="hovered = false"
    @focusin="focused = true"
    @focusout="onFocusOut"
  >
    <div class="spectrum-toolbar">
      <div class="spectrum-tabs" role="tablist" :aria-label="copy.categoryLabel">
        <button
          v-for="(category, index) in categories"
          :id="panelId + '-tab-' + category"
          :key="category"
          type="button"
          role="tab"
          :data-category="category"
          :aria-selected="selectedCategory === category"
          :aria-controls="panelId"
          :tabindex="selectedCategory === category ? 0 : -1"
          @click="selectCategory(category)"
          @keydown="onCategoryKeydown($event, index)"
        >
          {{ copy.categories[category] }}
        </button>
      </div>
    </div>

    <div :id="panelId" class="spectrum-panel" role="tabpanel" :aria-labelledby="panelId + '-tab-' + selectedCategory" tabindex="0">
      <div class="spectrum-selection">
        <ul class="spectrum-families">
          <li v-for="(family, index) in visibleFamilies" :key="family.id">
            <button
              type="button"
              class="spectrum-family"
              :class="{ 'is-selected': activeFamily.id === family.id }"
              :data-family="family.id"
              :aria-pressed="activeFamily.id === family.id"
              @click="select(index)"
            >
              <span class="spectrum-family-icon" aria-hidden="true">
                <HomeProviderLogo
                  :provider-id="family.id"
                  :name="props.locale === 'zh' && family.chineseName ? family.chineseName : family.name"
                  :size="30"
                />
              </span>
              <span class="spectrum-family-copy">
                <strong>{{ props.locale === 'zh' && family.chineseName ? family.chineseName : family.name }}</strong>
              </span>
              <span class="spectrum-selection-mark" aria-hidden="true">{{ activeFamily.id === family.id ? '✓' : '' }}</span>
            </button>
          </li>
        </ul>
      </div>

      <div class="spectrum-demo" data-testid="model-spectrum-demo" :data-workflow="selectedCategory" :data-stage="activeIndex % 3">
        <div class="spectrum-demo-orbit" aria-hidden="true">
          <svg class="spectrum-orbit-lines" viewBox="0 0 480 180" fill="none">
            <path d="M10 90H130C175 90 175 28 240 28S305 90 350 90H470" />
            <path d="M10 90H130C175 90 175 152 240 152S305 90 350 90H470" />
            <path class="spectrum-flow" d="M10 90H130C175 90 175 28 240 28S305 90 350 90H470" />
            <path class="spectrum-flow spectrum-flow-secondary" d="M10 90H130C175 90 175 152 240 152S305 90 350 90H470" />
          </svg>
          <span class="spectrum-orbit-node spectrum-orbit-node-start">↗</span>
          <span class="spectrum-demo-core">
            <HomeProviderLogo :provider-id="activeFamily.id" :name="activeFamily.name" :size="48" />
          </span>
          <span class="spectrum-orbit-node spectrum-orbit-node-end">✓</span>
        </div>
        <div class="spectrum-demo-model">
          <strong :key="activeFamily.id">{{ activeFamily.name }}</strong>
        </div>
        <div class="spectrum-progress" aria-hidden="true">
          <i v-for="tick in 3" :key="tick" :class="{ 'is-active': activeIndex % 3 === tick - 1 }"></i>
        </div>
        <div class="spectrum-output" aria-hidden="true" :key="selectedCategory">
          <template v-if="selectedCategory === 'video'">
            <span v-for="frame in 3" :key="frame" class="spectrum-storyboard" :style="{ '--frame-order': frame }">
              <svg viewBox="0 0 90 55" fill="none"><rect x="1" y="1" width="88" height="53" rx="7" /><path d="m37 17 18 11-18 11V17Z" /><path class="spectrum-frame-scan" d="M8 10h74" /></svg>
              <small>0{{ frame }}</small>
            </span>
          </template>
          <template v-else>
            <div class="spectrum-output-glyph">{ }</div>
            <div class="spectrum-output-lines"><i></i><i></i><i></i></div>
            <span class="spectrum-output-check">✓</span>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance, nextTick, ref } from 'vue'
import HomeProviderLogo from './HomeProviderLogo.vue'
import { useHomeAutoplay } from '@/composables/useHomeAutoplay'
import { getHomeModelFamilies, type HomeModelCategory } from './homeModelFamilies'

const props = defineProps<{
  locale: 'zh' | 'en'
}>()

const categories: HomeModelCategory[] = ['text', 'video']
const selectedCategory = ref<HomeModelCategory>('text')
const root = ref<HTMLElement | null>(null)
const panelId = 'home-model-spectrum-' + getCurrentInstance()?.uid
const visibleFamilies = computed(() => getHomeModelFamilies(selectedCategory.value))
const familyCount = computed(() => visibleFamilies.value.length)
const { activeIndex, motionEnabled, isPlaying, hovered, focused, select, onPointerEnter, onFocusOut } = useHomeAutoplay(root, familyCount, 4800)
const activeFamily = computed(() => visibleFamilies.value[activeIndex.value % visibleFamilies.value.length])

const copy = computed(() => props.locale === 'zh' ? {
  categoryLabel: '模型类型', categories: { text: '文本模型', video: '视频模型' }
} : {
  categoryLabel: 'Model type', categories: { text: 'Text models', video: 'Video models' }
})
function selectCategory(category: HomeModelCategory) {
  selectedCategory.value = category
  select(0)
}
async function onCategoryKeydown(event: KeyboardEvent, index: number) {
  let next = index
  if (event.key === 'ArrowRight') next = (index + 1) % categories.length
  else if (event.key === 'ArrowLeft') next = (index + categories.length - 1) % categories.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = categories.length - 1
  else return
  event.preventDefault()
  selectCategory(categories[next])
  await nextTick()
  root.value?.querySelector<HTMLElement>('[data-category="' + categories[next] + '"]')?.focus()
}
</script>

<style scoped>
.home-model-spectrum { min-width: 0; color: var(--prism-text); }
.spectrum-toolbar { display: flex; flex-wrap: wrap; justify-content: flex-start; align-items: center; gap: 16px; padding-bottom: 18px; }
.spectrum-tabs { display: inline-flex; max-width: 100%; gap: 4px; padding: 4px; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 14px; background: var(--prism-soft); }
.spectrum-tabs button { min-width: 0; min-height: 42px; padding: 9px 22px; border: 0; border-radius: 10px; color: var(--prism-body); background: transparent; font-size: 13px; font-weight: 600; line-height: 1.4; transition: color 180ms ease, background-color 180ms ease; }
.spectrum-tabs button[aria-selected='true'] { color: var(--prism-on-primary); background: var(--prism-action); }
.spectrum-tabs button:not([aria-selected='true']):hover { color: var(--prism-text); background: var(--prism-soft); }
.spectrum-panel { display: grid; grid-template-columns: minmax(0, 1.7fr) minmax(290px, .85fr); align-items: stretch; gap: clamp(20px, 2.2vw, 32px); }
.spectrum-selection { min-width: 0; align-self: center; }
.spectrum-families { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 9px; margin: 0; padding: 0; list-style: none; }
.spectrum-families li { min-width: 0; }
.spectrum-family { position: relative; display: flex; width: 100%; min-width: 0; min-height: 68px; align-items: center; gap: 8px; padding: 11px 12px; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 12px; color: var(--prism-text); background: var(--home-panel, var(--prism-panel)); text-align: start; transition: transform 180ms ease, border-color 180ms ease, background-color 180ms ease; }
.spectrum-family:hover { transform: translateY(-1px); }
.spectrum-family.is-selected { background: var(--home-panel, var(--prism-soft)); }
.spectrum-family-icon { display: grid; flex: 0 0 30px; place-items: center; color: var(--prism-text); }
.spectrum-family-icon :deep(.home-provider-logo) { border-radius: 8px; }
.spectrum-family-copy { min-width: 0; }
.spectrum-family-copy strong { overflow-wrap: anywhere; font-size: 12px; font-weight: 650; line-height: 1.4; letter-spacing: 0; }
.spectrum-selection-mark { display: grid; width: 16px; height: 16px; flex: 0 0 16px; place-items: center; border-radius: 50%; color: var(--home-accent, var(--prism-link)); font-size: 11px; }
.spectrum-demo { position: relative; display: grid; min-width: 0; min-height: 370px; grid-template-rows: minmax(145px, 1fr) auto 4px auto; align-content: center; gap: 16px; padding: clamp(20px, 2.4vw, 30px); overflow: hidden; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 18px; background: var(--prism-panel); box-shadow: var(--home-glass-shadow); }
@supports ((-webkit-backdrop-filter: blur(12px)) or (backdrop-filter: blur(12px))) {
  .spectrum-demo { background: var(--home-glass-bg, var(--prism-panel)); -webkit-backdrop-filter: blur(12px); backdrop-filter: blur(12px); }
}
.spectrum-demo-orbit { position: relative; display: grid; min-height: 155px; place-items: center; }
.spectrum-orbit-lines { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
.spectrum-orbit-lines > path { stroke: var(--home-line, var(--prism-border)); stroke-width: 1; vector-effect: non-scaling-stroke; }
.spectrum-orbit-lines > .spectrum-flow { stroke: var(--home-accent, var(--prism-link)); stroke-width: 1.4; stroke-dasharray: 10 170; stroke-dashoffset: 0; opacity: .8; animation: spectrum-flow 6s linear infinite; animation-play-state: var(--spectrum-play-state, paused); }
.spectrum-orbit-lines > .spectrum-flow-secondary { animation-delay: -3s; }
.spectrum-demo-core { position: relative; z-index: 0; display: grid; width: 78px; height: 78px; flex-shrink: 0; place-items: center; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 22px; color: var(--home-accent, var(--prism-link)); background: var(--prism-panel); box-shadow: inset 0 1px 0 var(--home-glass-shine, var(--prism-highlight)); }
.spectrum-demo-core::before, .spectrum-demo-core::after { position: absolute; inset: -12px; z-index: -1; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 30px; content: ''; opacity: .5; }
.spectrum-demo-core::after { inset: -25px; border-radius: 38px; opacity: .25; }
.spectrum-orbit-node { position: absolute; top: 50%; display: grid; width: 28px; height: 28px; place-items: center; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 50%; color: var(--home-accent, var(--prism-link)); background: var(--prism-panel); transform: translateY(-50%); font-size: 12px; }
.spectrum-orbit-node-start { left: 0; }
.spectrum-orbit-node-end { right: 0; }
.spectrum-demo-model { display: flex; min-width: 0; align-items: center; justify-content: center; margin: 0; }
.spectrum-demo-model strong { min-height: 36px; max-width: 100%; overflow-wrap: anywhere; color: var(--prism-text); font-size: clamp(24px, 2vw, 31px); font-weight: 600; letter-spacing: 0; text-align: center; }
.is-motion-enabled .spectrum-demo-model strong { animation: spectrum-model-in 350ms ease both; }
.spectrum-progress { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; }
.spectrum-progress i { height: 3px; border-radius: 99px; background: var(--home-line, var(--prism-border)); transition: background-color 180ms ease; }
.spectrum-progress i.is-active { background: var(--home-accent, var(--prism-link)); }
.spectrum-output { display: flex; min-height: 64px; align-items: center; gap: 15px; margin-top: 0; padding: 12px 14px; border: 1px solid var(--home-line, var(--prism-border)); border-radius: 11px; background: var(--prism-panel); }
.spectrum-output-glyph { color: var(--home-accent, var(--prism-link)); font-family: ui-monospace, monospace; font-size: 21px; }
.spectrum-output-lines { display: flex; flex: 1; flex-direction: column; gap: 7px; }
.spectrum-output-lines i { display: block; width: 95%; height: 4px; border-radius: 3px; background: var(--home-line, var(--prism-border)); transform-origin: left; }
.spectrum-output-lines i:nth-child(2) { width: 77%; }
.spectrum-output-lines i:nth-child(3) { width: 86%; }
.is-playing .spectrum-output-lines i { animation: spectrum-output-breathe 4.8s ease-in-out infinite; }
.is-playing .spectrum-output-lines i:nth-child(2) { animation-delay: .15s; }
.is-playing .spectrum-output-lines i:nth-child(3) { animation-delay: .3s; }
.spectrum-output-check { color: var(--home-accent, var(--prism-link)); font-size: 14px; }
.spectrum-storyboard { display: grid; min-width: 0; flex: 1; gap: 5px; justify-items: center; color: var(--home-accent, var(--prism-link)); }
.spectrum-storyboard svg { width: 100%; max-width: 90px; height: 55px; }
.spectrum-storyboard svg rect { fill: var(--prism-soft); stroke: var(--home-line, var(--prism-border)); stroke-width: 1; }
.spectrum-storyboard svg path { stroke: currentColor; stroke-width: 1; }
.spectrum-storyboard .spectrum-frame-scan { opacity: .3; animation: spectrum-frame-scan 3.5s ease-in-out infinite; animation-delay: calc(var(--frame-order) * -.7s); animation-play-state: var(--spectrum-play-state, paused); }
.spectrum-storyboard small { display: none; }
@keyframes spectrum-flow { to { stroke-dashoffset: -360; } }
@keyframes spectrum-output-breathe { 0%, 100% { opacity: .55; transform: scaleX(.92); } 45%, 75% { opacity: 1; transform: scaleX(1); } }
@keyframes spectrum-model-in { from { opacity: .5; transform: translateY(5px); } to { opacity: 1; transform: translateY(0); } }
@keyframes spectrum-frame-scan { 0%, 100% { transform: translateY(0); opacity: .15; } 50% { transform: translateY(34px); opacity: .55; } }

@media (max-width: 1180px) {
  .spectrum-panel { grid-template-columns: minmax(0, 1.3fr) minmax(270px, .9fr); gap: 20px; }
  .spectrum-families { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .spectrum-family { min-height: 64px; padding-inline: 10px; }
}
@media (max-width: 900px) {
  .spectrum-panel { grid-template-columns: minmax(0, 1fr); gap: 18px; }
  .spectrum-families { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .spectrum-demo { min-height: 330px; }
}
@media (max-width: 760px) {
  .spectrum-families { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 540px) {
  .spectrum-tabs { width: 100%; }
  .spectrum-tabs button { flex: 1; padding-inline: 12px; }
  .spectrum-families { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .spectrum-family { min-height: 62px; padding: 10px; }
  .spectrum-demo { min-height: 300px; padding: 18px; }
  .spectrum-demo-orbit { min-height: 130px; }
  .spectrum-orbit-node { width: 24px; height: 24px; }
  .spectrum-output { min-height: 58px; }
}
@media (prefers-reduced-motion: reduce) {
  .home-model-spectrum *, .home-model-spectrum *::before, .home-model-spectrum *::after { animation: none !important; transition: none !important; }
  .spectrum-family:hover { transform: none; }
}
@media (forced-colors: active) {
  .spectrum-family, .spectrum-demo, .spectrum-tabs { border-color: CanvasText; }
  .spectrum-tabs button[aria-selected='true'], .spectrum-family.is-selected { outline: 2px solid Highlight; outline-offset: -3px; }
  .spectrum-flow { stroke: Highlight; }
}
</style>
