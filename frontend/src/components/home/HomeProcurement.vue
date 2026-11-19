<template>
  <div class="home-procurement">
    <div
      ref="demoRoot"
      class="procurement-demo"
      :class="{ 'is-playing': isPlaying, 'is-motion-enabled': motionEnabled }"
      :data-procurement-scene="currentScene.id"
      :data-scene="currentScene.id"
      @pointerenter="onPointerEnter"
      @pointerleave="hovered = false"
      @focusin="focused = true"
      @focusout="onFocusOut"
    >
      <div class="procurement-options" role="group" :aria-label="copy.optionsLabel">
        <button
          v-for="(scene, index) in scenes"
          :key="scene.id"
          type="button"
          data-procurement-option
          class="procurement-option"
          :class="{ 'is-active': activeIndex === index }"
          :aria-pressed="activeIndex === index"
          @click="select(index)"
        >
          <span class="procurement-option-index">0{{ index + 1 }}</span>
          <strong>{{ scene.title }}</strong>
          <span class="procurement-option-mark" aria-hidden="true"></span>
        </button>
      </div>

      <section class="procurement-canvas" :aria-label="currentScene.title">
        <div class="procurement-canvas-heading">
          <strong>{{ currentScene.title }}</strong>
          <span>0{{ activeIndex + 1 }} / 03</span>
        </div>
        <div class="procurement-flow-visual">
          <svg
            class="procurement-flow"
            viewBox="0 0 660 210"
            aria-hidden="true"
            focusable="false"
          >
            <defs>
              <linearGradient :id="gradientId" x1="0" y1="0" x2="1" y2="0">
                <stop offset="0%" stop-color="var(--home-accent, var(--prism-link))" stop-opacity=".32" />
                <stop offset="50%" stop-color="var(--home-accent, var(--prism-link))" />
                <stop offset="100%" stop-color="var(--home-accent, var(--prism-link))" stop-opacity=".48" />
              </linearGradient>
            </defs>
            <path d="M 182 105 C 208 105 234 105 260 105 M 400 105 C 426 105 452 105 478 105" class="procurement-route-base" />
            <path d="M 182 105 C 208 105 234 105 260 105 M 400 105 C 426 105 452 105 478 105" :stroke="'url(#' + gradientId + ')'" class="procurement-route-flow" />
            <g v-for="index in currentScene.stages.length" :key="currentScene.id + '-' + index" class="procurement-node" :class="{ 'is-current': activeIndex === index - 1 }" :transform="'translate(' + (42 + (index - 1) * 218) + ' 62)'">
              <rect width="140" height="86" rx="18" />
            </g>
          </svg>
          <div class="procurement-stage-icons" aria-hidden="true">
            <span
              v-for="(stage, index) in currentScene.stages"
              :key="currentScene.id + '-icon-' + index"
              class="procurement-stage-icon"
              :class="{ 'is-current': activeIndex === index }"
              :data-procurement-stage-icon="stage.icon"
              :data-icon="stage.icon"
            >
              <Icon :name="stage.icon" size="xl" />
            </span>
          </div>
        </div>
        <div class="procurement-stage-labels">
          <span v-for="(stage, index) in currentScene.stages" :key="currentScene.id + '-label-' + index">
            <i aria-hidden="true">0{{ index + 1 }}</i>{{ stage.label }}
          </span>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { useHomeAutoplay } from '@/composables/useHomeAutoplay'

const props = defineProps<{ locale: 'zh' | 'en' }>()
type ProcurementIconName = 'server' | 'creditCard' | 'shield' | 'link' | 'check' | 'swap' | 'terminal' | 'database'
const stageIcons: Record<string, readonly ProcurementIconName[]> = {
  corporate: ['server', 'creditCard', 'shield'],
  onchain: ['link', 'check', 'swap'],
  channels: ['database', 'terminal', 'link']
}
const demoRoot = ref<HTMLElement | null>(null)
const {
  activeIndex,
  isPlaying,
  motionEnabled,
  hovered,
  focused,
  select,
  onPointerEnter,
  onFocusOut
} = useHomeAutoplay(demoRoot, 3, 5200)
const gradientId = 'home-procurement-flow-' + (getCurrentInstance()?.uid ?? 0)

const copy = computed(() => props.locale === 'zh'
  ? {
      optionsLabel: '采购方式',
      scenes: [
        { id: 'corporate', title: '企业对公', stages: ['企业账户', '对公转账', '采购核验'] },
        { id: 'onchain', title: '链上结算', stages: ['结算网络', '网络确认', '链上结算'] },
        { id: 'channels', title: '多渠道对接', stages: ['业务系统', 'API 接入', '平台联通'] }
      ]
    }
  : {
      optionsLabel: 'Procurement options',
      scenes: [
        { id: 'corporate', title: 'Corporate transfer', stages: ['Company account', 'Bank transfer', 'Procurement review'] },
        { id: 'onchain', title: 'On-chain settlement', stages: ['Settlement network', 'Network confirmation', 'On-chain settlement'] },
        { id: 'channels', title: 'Multi-channel integration', stages: ['Business app', 'API access', 'Validate APIs'] }
      ]
    })
const scenes = computed(() => copy.value.scenes.map((scene) => ({
  ...scene,
  stages: scene.stages.map((label, index) => ({
    label,
    icon: stageIcons[scene.id]?.[index] ?? 'server'
  }))
})))
const currentScene = computed(() => scenes.value[activeIndex.value] ?? scenes.value[0])
</script>

<style scoped>
.home-procurement {
  min-width: 0;
  --procurement-line: var(--home-line, var(--prism-border));
  --procurement-accent: var(--home-accent, var(--prism-link));
}

.procurement-demo {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.procurement-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.procurement-option {
  position: relative;
  display: grid;
  min-width: 0;
  min-height: 72px;
  grid-template-columns: 36px minmax(0, 1fr) 8px;
  align-items: center;
  gap: 12px;
  padding: 15px 18px;
  border: 1px solid var(--procurement-line);
  border-radius: 14px;
  color: var(--prism-body);
  background: var(--prism-panel);
  text-align: start;
  cursor: pointer;
  transition: border-color 180ms ease, background-color 180ms ease, color 180ms ease, transform 180ms ease;
}

.procurement-option.is-active {
  border-color: var(--procurement-accent);
  color: var(--prism-text);
  background: color-mix(in srgb, var(--prism-panel) 90%, var(--procurement-accent));
}

.procurement-option-index {
  display: grid;
  width: 32px;
  aspect-ratio: 1;
  place-items: center;
  border: 1px solid var(--procurement-line);
  border-radius: 10px;
  color: var(--prism-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  transition: color 180ms ease, border-color 180ms ease, background-color 180ms ease;
}

.procurement-option.is-active .procurement-option-index {
  border-color: var(--procurement-accent);
  color: var(--procurement-accent);
  background: var(--prism-panel);
}

.procurement-option strong {
  min-width: 0;
  font-size: 14px;
  font-weight: 620;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.procurement-option-mark {
  width: 8px;
  aspect-ratio: 1;
  border: 1px solid var(--procurement-line);
  border-radius: 50%;
  background: transparent;
  transition: background-color 180ms ease, border-color 180ms ease;
}

.procurement-option.is-active .procurement-option-mark {
  border-color: var(--procurement-accent);
  background: var(--procurement-accent);
}

.procurement-canvas {
  position: relative;
  display: grid;
  min-width: 0;
  min-height: 340px;
  grid-template-rows: auto minmax(0, 1fr) auto;
  align-content: center;
  padding: 25px clamp(20px, 3.2vw, 42px) 27px;
  overflow: hidden;
  border: 1px solid var(--procurement-line);
  border-radius: 18px;
  background: var(--prism-panel);
}

.procurement-canvas-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  color: var(--prism-text);
}

.procurement-canvas-heading strong {
  min-width: 0;
  font-size: 16px;
  font-weight: 640;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.procurement-canvas-heading span {
  flex-shrink: 0;
  color: var(--prism-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.procurement-flow {
  display: block;
  width: 100%;
  height: auto;
  align-self: center;
  overflow: visible;
}

.procurement-flow-visual {
  position: relative;
  display: grid;
  min-width: 0;
  align-self: center;
  aspect-ratio: 22 / 7;
}

.procurement-route-base,
.procurement-route-flow {
  fill: none;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.procurement-route-base {
  stroke: var(--procurement-line);
  stroke-width: 2;
}

.procurement-route-flow {
  stroke-width: 3;
  stroke-dasharray: 7 13;
  opacity: .86;
}

.procurement-demo.is-playing .procurement-route-flow {
  animation: procurement-flow 2.4s linear infinite;
}

.procurement-node rect {
  fill: var(--prism-soft);
  stroke: var(--procurement-line);
  stroke-width: 1;
  transition: stroke 220ms ease, fill 220ms ease;
}

.procurement-node.is-current rect {
  fill: color-mix(in srgb, var(--prism-soft) 84%, var(--procurement-accent));
  stroke: var(--procurement-accent);
}

.procurement-stage-icons {
  position: absolute;
  inset: 0;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  align-items: center;
  justify-items: center;
  pointer-events: none;
}

.procurement-stage-icon {
  display: grid;
  width: 38px;
  aspect-ratio: 1;
  place-items: center;
  border: 1px solid var(--procurement-line);
  border-radius: 12px;
  color: var(--prism-body);
  background: var(--prism-panel);
  transition: color 180ms ease, border-color 180ms ease, background-color 180ms ease, transform 180ms ease;
}

.procurement-stage-icon.is-current {
  border-color: var(--procurement-accent);
  color: var(--procurement-accent);
  background: var(--prism-panel);
  transform: translateY(-2px);
}

.procurement-demo.is-playing .procurement-stage-icon.is-current {
  animation: procurement-node-pulse 1.8s ease-in-out infinite;
}

.procurement-stage-labels {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.procurement-stage-labels span {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 8px;
  color: var(--prism-body);
  font-size: 13px;
  font-weight: 560;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.procurement-demo.is-motion-enabled .procurement-stage-icon {
  animation: procurement-icon-in 260ms ease both;
}

.procurement-stage-labels i {
  flex-shrink: 0;
  color: var(--procurement-accent);
  font-size: 11px;
  font-style: normal;
  font-variant-numeric: tabular-nums;
}

.procurement-option:focus-visible {
  outline: 2px solid var(--procurement-accent);
  outline-offset: 3px;
}

@keyframes procurement-flow {
  to { stroke-dashoffset: -40; }
}

@keyframes procurement-node-pulse {
  50% { transform: translateY(-2px) scale(1.08); }
}

@keyframes procurement-icon-in {
  from { opacity: .55; transform: translateY(5px); }
  to { opacity: 1; transform: translateY(0); }
}

@media (hover: hover) and (pointer: fine) {
  .procurement-option:hover {
    border-color: var(--procurement-accent);
    transform: translateY(-1px);
  }
}

@media (max-width: 760px) {
  .procurement-options { gap: 8px; }
  .procurement-option { min-height: 76px; grid-template-columns: 30px minmax(0, 1fr) 7px; gap: 8px; padding: 12px; }
  .procurement-option-index { width: 28px; border-radius: 9px; }
  .procurement-option strong { font-size: 13px; }
  .procurement-canvas { min-height: 294px; padding: 21px 18px 23px; }
  .procurement-stage-labels { gap: 10px; }
}

@media (max-width: 430px) {
  .procurement-demo { gap: 12px; }
  .procurement-options { gap: 6px; }
  .procurement-option { min-height: 78px; grid-template-columns: minmax(0, 1fr) 7px; grid-template-rows: 22px minmax(0, 1fr); gap: 5px 7px; padding: 10px 9px; }
  .procurement-option-index { width: 22px; grid-column: 1; border-radius: 7px; font-size: 10px; }
  .procurement-option-mark { grid-column: 2; grid-row: 1; }
  .procurement-option strong { grid-column: 1 / -1; grid-row: 2; align-self: start; font-size: 12px; }
  .procurement-canvas { min-height: 252px; padding: 16px 12px 18px; border-radius: 14px; }
  .procurement-canvas-heading strong { font-size: 14px; }
  .procurement-flow { margin-block: 8px; }
  .procurement-stage-labels { gap: 5px; }
  .procurement-stage-labels span { gap: 4px; font-size: 11px; }
  .procurement-stage-labels i { font-size: 10px; }
}

@media (prefers-reduced-motion: reduce) {
  .procurement-option,
  .procurement-option-index,
  .procurement-option-mark,
  .procurement-node rect { transition: none; }
  .procurement-option:hover { transform: none; }
  .procurement-demo.is-playing .procurement-route-flow,
  .procurement-demo.is-playing .procurement-stage-icon.is-current,
  .procurement-demo.is-motion-enabled .procurement-stage-icon { animation: none; }
}

@media (forced-colors: active) {
  .procurement-option,
  .procurement-canvas,
  .procurement-node rect { border-color: CanvasText; }
  .procurement-option.is-active,
  .procurement-stage-icon { color: Highlight; }
  .procurement-route-base,
  .procurement-route-flow { stroke: CanvasText; }
}
</style>
