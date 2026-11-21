<template>
  <div class="home-procurement">
    <p class="procurement-introduction">{{ copy.introduction }}</p>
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
          v-for="(scene, index) in copy.scenes"
          :key="scene.id"
          type="button"
          data-procurement-option
          class="procurement-option"
          :class="{ 'is-active': activeIndex === index }"
          :aria-pressed="activeIndex === index"
          @click="select(index)"
        >
          <span class="procurement-option-index">0{{ index + 1 }}</span>
          <span class="procurement-option-copy">
            <strong>{{ scene.title }}</strong>
            <span>{{ scene.subtitle }}</span>
          </span>
          <Icon name="arrowRight" size="sm" class="procurement-option-arrow" aria-hidden="true" />
        </button>
      </div>

      <section class="procurement-canvas" :aria-label="currentScene.title">
        <div class="procurement-main">
          <div class="procurement-overview">
            <div :key="currentScene.id" class="procurement-overview-copy">
              <span class="procurement-kicker"><i aria-hidden="true"></i>{{ currentScene.code }} / 0{{ activeIndex + 1 }}</span>
              <h3>{{ currentScene.headline }}</h3>
              <p>{{ currentScene.description }}</p>
              <div class="procurement-tags">
                <span v-for="tag in currentScene.tags" :key="tag">{{ tag }}</span>
              </div>
            </div>
            <div class="procurement-coordination">
              <div class="procurement-globe" aria-hidden="true">
                <svg viewBox="0 0 300 158" fill="none" focusable="false">
                  <circle cx="150" cy="79" r="65" class="procurement-globe-orbit" />
                  <circle cx="150" cy="79" r="51" />
                  <ellipse cx="150" cy="79" rx="24" ry="51" />
                  <ellipse cx="150" cy="79" rx="51" ry="20" />
                  <path d="M99 79h102M150 28v102" />
                  <path class="procurement-globe-route" d="M28 113C61 113 62 49 108 49S163 109 198 109s46-65 75-65" />
                  <path class="procurement-globe-route procurement-globe-route-secondary" d="M32 48c38 0 38 61 77 61s60-60 89-60 48 65 76 65" />
                  <g class="procurement-globe-endpoints">
                    <circle cx="28" cy="113" r="4" /><circle cx="273" cy="44" r="4" />
                    <circle cx="32" cy="48" r="3" /><circle cx="274" cy="114" r="3" />
                  </g>
                </svg>
                <span class="procurement-relay-mark">M</span>
                <span class="procurement-globe-label">BUSINESS · FINANCE · ENGINEERING</span>
              </div>
              <div class="procurement-roles">
                <span v-for="(role, index) in copy.roles" :key="role">
                  <Icon :name="roleIcons[index]" size="sm" aria-hidden="true" />{{ role }}
                </span>
              </div>
            </div>
          </div>

          <div class="procurement-workspace">
            <div class="procurement-workspace-heading">
              <span class="procurement-workflow-title"><Icon name="group" size="sm" aria-hidden="true" />{{ copy.workflowLabel }}</span>
              <span class="procurement-illustration-label">{{ copy.illustrationLabel }}</span>
            </div>

            <div class="procurement-flow-visual">
              <svg class="procurement-flow" viewBox="0 0 660 210" preserveAspectRatio="none" aria-hidden="true" focusable="false">
                <path d="M110 105H550" class="procurement-route-base" />
                <path d="M110 105H550" class="procurement-route-flow" />
              </svg>
              <div class="procurement-stages" role="group" :aria-label="copy.stepsLabel">
                <button
                  v-for="(stage, index) in currentScene.stages"
                  :key="index"
                  type="button"
                  class="procurement-stage"
                  :class="{ 'is-current': stageIndex === index }"
                  :data-procurement-stage="index"
                  :aria-pressed="stageIndex === index"
                  :aria-controls="detailId"
                  @click="stageIndex = index"
                >
                  <span class="procurement-stage-topline"><span>0{{ index + 1 }}</span><span>{{ stage.code }}</span></span>
                  <span class="procurement-stage-symbol" aria-hidden="true">
                    <span class="procurement-symbol-back"></span>
                    <span class="procurement-symbol-ring"></span>
                    <span
                      class="procurement-stage-icon"
                      :data-procurement-stage-icon="stage.icon"
                      :data-icon="stage.icon"
                    ><Icon :name="stage.icon" size="xl" /></span>
                    <span class="procurement-symbol-dot"></span>
                  </span>
                  <span class="procurement-stage-label">{{ stage.label }}</span>
                  <span class="procurement-stage-summary">{{ stage.summary }}</span>
                  <span class="procurement-stage-indicator" aria-hidden="true"><Icon name="arrowRight" size="sm" /></span>
                </button>
              </div>
            </div>

            <div :id="detailId" class="procurement-detail" data-procurement-detail :aria-live="focused ? 'polite' : 'off'" aria-atomic="true">
              <div class="procurement-detail-index" aria-hidden="true">0{{ stageIndex + 1 }}<span>/ 03</span></div>
              <div :key="currentScene.id + '-' + stageIndex" class="procurement-detail-copy">
                <span class="procurement-detail-label">{{ copy.detailLabel }}<i aria-hidden="true">/</i><strong>{{ currentStage.label }}</strong></span>
                <p>{{ currentStage.detail }}</p>
                <div class="procurement-detail-fields">
                  <span v-for="field in currentStage.fields" :key="field"><Icon name="check" size="xs" aria-hidden="true" />{{ field }}</span>
                </div>
              </div>
            </div>

            <div class="procurement-playback-row">
              <span class="procurement-step-track" aria-hidden="true"><i v-for="index in 3" :key="index" :class="{ 'is-current': stageIndex === index - 1 }"></i></span>
              <button
                type="button"
                class="procurement-playback"
                data-procurement-playback
                :aria-pressed="paused"
                :aria-label="paused ? copy.resumeLabel : copy.pauseLabel"
                @click="paused = !paused"
              >
                <svg viewBox="0 0 16 16" fill="none" aria-hidden="true" focusable="false">
                  <path v-if="paused" d="m6 4 6 4-6 4V4Z" fill="currentColor" />
                  <path v-else d="M5.5 4v8m5-8v8" stroke="currentColor" stroke-width="1.5" />
                </svg>
                {{ paused ? copy.pausedLabel : copy.playingLabel }}
              </button>
            </div>
          </div>
        </div>

        <div class="procurement-preparation">
          <span class="procurement-preparation-title"><Icon name="clipboard" size="sm" aria-hidden="true" />{{ copy.preparationLabel }}</span>
          <ul>
            <li v-for="(item, index) in currentScene.preparation" :key="index"><span aria-hidden="true">0{{ index + 1 }}</span>{{ item }}</li>
          </ul>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { useHomeAutoplay } from '@/composables/useHomeAutoplay'
import { getProcurementContent } from './homeProcurementContent'

const props = defineProps<{ locale: 'zh' | 'en' }>()
const demoRoot = ref<HTMLElement | null>(null)
const paused = ref(false)
const stageIndex = ref(0)
const roleIcons = ['users', 'document', 'terminal'] as const
const { activeIndex, isPlaying, motionEnabled, hovered, focused, select, onPointerEnter, onFocusOut } = useHomeAutoplay(demoRoot, 3, 5200, paused)
const detailId = 'home-procurement-detail-' + (getCurrentInstance()?.uid ?? 0)
const copy = computed(() => getProcurementContent(props.locale))
const currentScene = computed(() => copy.value.scenes[activeIndex.value] ?? copy.value.scenes[0])
const currentStage = computed(() => currentScene.value.stages[stageIndex.value] ?? currentScene.value.stages[0])
watch(activeIndex, () => { stageIndex.value = 0 }, { flush: 'sync' })
</script>

<style scoped>
.home-procurement {
  min-width: 0;
  --procurement-line: var(--home-line, var(--prism-border));
  --procurement-accent: var(--home-accent, var(--prism-link));
}

.procurement-introduction {
  max-width: 660px;
  margin: -10px auto 30px;
  color: var(--prism-body);
  font-size: 15px;
  line-height: 1.8;
  text-align: center;
  text-wrap: pretty;
}

.procurement-demo { display: grid; gap: 16px; min-width: 0; }
.procurement-options { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.procurement-option {
  position: relative;
  display: grid;
  min-width: 0;
  min-height: 90px;
  grid-template-columns: 40px minmax(0, 1fr) 18px;
  align-items: center;
  gap: 16px;
  padding: 18px 22px;
  border: 1px solid var(--procurement-line);
  border-radius: 14px;
  color: var(--prism-body);
  background: var(--prism-panel);
  text-align: start;
  cursor: pointer;
  transition: border-color 180ms ease, background-color 180ms ease, color 180ms ease, transform 180ms ease;
}
.procurement-option.is-active { border-color: var(--procurement-accent); color: var(--prism-text); background: color-mix(in srgb, var(--prism-panel) 95%, var(--procurement-accent)); }
.procurement-option-index { display: grid; width: 40px; aspect-ratio: 1; place-items: center; border: 1px solid var(--procurement-line); border-radius: 12px; color: var(--prism-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.procurement-option.is-active .procurement-option-index { border-color: color-mix(in srgb, var(--procurement-accent) 36%, var(--procurement-line)); color: var(--procurement-accent); background: var(--prism-panel); }
.procurement-option-copy { display: grid; min-width: 0; gap: 5px; }
.procurement-option-copy strong { font-size: 15px; font-weight: 650; line-height: 1.4; overflow-wrap: anywhere; }
.procurement-option-copy > span { color: var(--prism-muted); font-size: 12px; line-height: 1.5; }
.procurement-option-arrow { color: var(--prism-muted); transition: transform 180ms ease; }
.procurement-option.is-active .procurement-option-arrow { color: var(--procurement-accent); transform: rotate(-35deg); }

.procurement-canvas { min-width: 0; overflow: hidden; border: 1px solid var(--procurement-line); border-radius: 18px; background: var(--prism-panel); }
.procurement-main { display: grid; grid-template-columns: minmax(0, .82fr) minmax(0, 1.65fr); }
.procurement-overview { display: flex; min-width: 0; flex-direction: column; justify-content: space-between; gap: 22px; padding: clamp(26px, 2.8vw, 44px); background: color-mix(in srgb, var(--prism-soft) 65%, var(--prism-panel)); }
.procurement-kicker { display: flex; align-items: center; gap: 9px; color: var(--procurement-accent); font-family: var(--font-mono, ui-monospace, monospace); font-size: 11px; font-weight: 550; letter-spacing: .06em; }
.procurement-kicker i { width: 6px; height: 6px; border-radius: 2px; background: currentColor; }
.procurement-overview h3 { max-width: 16em; margin: 19px 0 14px; color: var(--prism-text); font-size: clamp(24px, 2vw, 32px); font-weight: 630; line-height: 1.45; letter-spacing: -.035em; text-wrap: balance; }
.procurement-overview p { max-width: 38em; margin: 0; color: var(--prism-body); font-size: 14px; line-height: 1.9; text-wrap: pretty; }
.procurement-tags { display: flex; flex-wrap: wrap; gap: 7px; margin-top: 22px; }
.procurement-tags span { padding: 5px 9px; border: 1px solid var(--procurement-line); border-radius: 6px; color: var(--prism-body); background: var(--prism-panel); font-size: 11px; line-height: 1.3; }
.procurement-coordination { min-width: 0; }
.procurement-globe { position: relative; width: min(100%, 300px); margin: 0 auto 16px; color: var(--procurement-accent); }
.procurement-globe > svg { width: 100%; height: auto; stroke: color-mix(in srgb, var(--procurement-accent) 25%, var(--procurement-line)); stroke-width: 1; }
.procurement-globe-orbit { stroke-dasharray: 2 6; }
.procurement-globe .procurement-globe-route { stroke: var(--procurement-accent); opacity: .65; }
.procurement-globe .procurement-globe-route-secondary { stroke-dasharray: 3 5; opacity: .38; }
.procurement-demo.is-playing .procurement-globe-route-secondary { animation: procurement-route 3s linear infinite; }
.procurement-globe .procurement-globe-endpoints circle { fill: var(--prism-panel); stroke: var(--procurement-accent); }
.procurement-relay-mark { position: absolute; top: 50%; left: 50%; display: grid; width: 43px; height: 43px; place-items: center; border: 1px solid color-mix(in srgb, var(--procurement-accent) 45%, var(--procurement-line)); border-radius: 13px; color: var(--procurement-accent); background: var(--prism-panel); font-size: 22px; font-weight: 750; transform: translate(-50%, -50%); box-shadow: 0 5px 16px -9px var(--prism-shadow-color); }
.procurement-globe-label { display: block; margin-top: 2px; color: var(--prism-muted); font-family: var(--font-mono, ui-monospace, monospace); font-size: 9px; letter-spacing: .04em; text-align: center; }
.procurement-roles { display: flex; flex-wrap: wrap; justify-content: center; gap: 12px; }
.procurement-roles > span { display: inline-flex; align-items: center; gap: 5px; color: var(--prism-body); font-size: 11px; }
.procurement-roles svg { color: var(--prism-muted); }

.procurement-workspace { display: flex; min-width: 0; flex-direction: column; padding: 28px clamp(20px, 2.7vw, 42px) 16px; }
.procurement-workspace-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
.procurement-workflow-title { display: inline-flex; align-items: center; gap: 8px; color: var(--prism-text); font-size: 13px; font-weight: 600; }
.procurement-workflow-title svg { color: var(--procurement-accent); }
.procurement-illustration-label { padding: 4px 8px; border-radius: 5px; color: var(--prism-muted); background: var(--prism-soft); font-size: 11px; line-height: 1.5; }
.procurement-flow-visual { position: relative; min-width: 0; margin: auto 0; padding-block: 30px 28px; }
.procurement-flow { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.procurement-route-base, .procurement-route-flow { fill: none; stroke-linecap: round; }
.procurement-route-base { stroke: var(--procurement-line); stroke-width: 1; }
.procurement-route-flow { stroke: var(--procurement-accent); stroke-width: 1.5; stroke-dasharray: 3 12; opacity: .55; }
.procurement-demo.is-playing .procurement-route-flow { animation: procurement-route 2s linear infinite; }
.procurement-stages { position: relative; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: clamp(12px, 1.8vw, 28px); }
.procurement-stage { position: relative; display: flex; min-width: 0; min-height: 226px; align-items: center; flex-direction: column; padding: 15px 12px 26px; border: 1px solid var(--procurement-line); border-radius: 14px; color: var(--prism-body); background: var(--prism-panel); cursor: pointer; transition: border-color 200ms ease, background-color 200ms ease, transform 200ms ease; }
.procurement-stage.is-current { border-color: var(--procurement-accent); background: color-mix(in srgb, var(--prism-panel) 96%, var(--procurement-accent)); }
.procurement-stage-topline { display: flex; width: 100%; justify-content: space-between; align-items: baseline; gap: 4px; color: var(--prism-muted); font-family: var(--font-mono, ui-monospace, monospace); font-size: 9px; letter-spacing: .04em; }
.procurement-stage-topline > span:first-child { font-size: 11px; }
.procurement-stage.is-current .procurement-stage-topline { color: var(--procurement-accent); }
.procurement-stage-symbol { position: relative; display: grid; width: 104px; height: 104px; margin: 12px 0 5px; place-items: center; }
.procurement-symbol-back { position: absolute; width: 52px; height: 60px; border: 1px solid var(--procurement-line); border-radius: 11px; background: var(--prism-soft); transform: translate(10px, -6px) rotate(12deg); }
.procurement-symbol-ring { position: absolute; inset: 4px; border: 1px dashed var(--procurement-line); border-radius: 50%; }
.procurement-stage-icon { position: relative; display: grid; width: 57px; aspect-ratio: 1; place-items: center; border: 1px solid var(--procurement-line); border-radius: 14px; color: var(--prism-body); background: var(--prism-panel); box-shadow: 0 8px 14px -10px var(--prism-shadow-color); transition: color 200ms ease, border-color 200ms ease, transform 200ms ease; }
.procurement-stage.is-current .procurement-stage-icon { color: var(--procurement-accent); border-color: color-mix(in srgb, var(--procurement-accent) 48%, var(--procurement-line)); transform: translateY(-2px); }
.procurement-symbol-dot { position: absolute; top: 14px; right: 13px; width: 6px; height: 6px; border-radius: 50%; background: var(--procurement-line); }
.procurement-stage.is-current .procurement-symbol-dot { background: var(--procurement-accent); }
.procurement-stage:nth-child(2) .procurement-symbol-back { width: 66px; height: 44px; border-radius: 9px; transform: translate(0, 10px) rotate(-9deg); }
.procurement-stage:nth-child(3) .procurement-symbol-back { width: 57px; height: 57px; border-radius: 16px; transform: rotate(45deg); }
.procurement-stage-label { color: var(--prism-text); font-size: 14px; font-weight: 630; line-height: 1.55; overflow-wrap: anywhere; }
.procurement-stage-summary { margin-top: 7px; color: var(--prism-body); font-size: 11px; line-height: 1.65; overflow-wrap: anywhere; }
.procurement-stage-indicator { position: absolute; right: -10px; bottom: -10px; display: grid; width: 27px; height: 27px; place-items: center; border: 1px solid var(--procurement-line); border-radius: 50%; color: var(--prism-muted); background: var(--prism-panel); }
.procurement-stage.is-current .procurement-stage-indicator { color: var(--prism-on-primary); border-color: var(--prism-action); background: var(--prism-action); }
.procurement-detail { display: flex; min-height: 134px; align-items: flex-start; gap: 18px; padding: 19px 20px; border-radius: 12px; background: var(--prism-soft); }
.procurement-detail-index { display: grid; flex-shrink: 0; gap: 4px; padding-top: 1px; color: var(--procurement-accent); font-size: 25px; font-weight: 500; font-variant-numeric: tabular-nums; line-height: 1.1; }
.procurement-detail-index > span { color: var(--prism-muted); font-size: 10px; }
.procurement-detail-copy { min-width: 0; }
.procurement-detail-label { display: flex; flex-wrap: wrap; align-items: center; gap: 9px; color: var(--prism-muted); font-size: 11px; line-height: 1.5; }
.procurement-detail-label i { opacity: .5; font-style: normal; }
.procurement-detail-label strong { color: var(--prism-text); font-size: 12px; font-weight: 600; }
.procurement-detail p { margin: 8px 0 10px; color: var(--prism-body); font-size: 12px; line-height: 1.75; text-wrap: pretty; }
.procurement-detail-fields { display: flex; flex-wrap: wrap; gap: 14px; }
.procurement-detail-fields > span { display: inline-flex; align-items: center; gap: 5px; color: var(--prism-body); font-size: 11px; }
.procurement-detail-fields svg { color: var(--procurement-accent); }
.procurement-playback-row { display: flex; min-height: 40px; align-items: center; justify-content: space-between; gap: 12px; padding-top: 4px; }
.procurement-step-track { display: flex; gap: 5px; }
.procurement-step-track i { width: 16px; height: 3px; border-radius: 2px; background: var(--procurement-line); transition: background-color 180ms ease; }
.procurement-step-track i.is-current { background: var(--procurement-accent); }
.procurement-playback { display: inline-flex; min-height: 32px; align-items: center; gap: 5px; padding: 5px 2px 5px 7px; border: 0; border-radius: 5px; color: var(--prism-muted); background: transparent; font-size: 11px; cursor: pointer; }
.procurement-playback > svg { width: 14px; height: 14px; }
.procurement-preparation { display: grid; grid-template-columns: minmax(170px, .82fr) minmax(0, 1.65fr); align-items: center; gap: 18px; padding: 22px clamp(26px, 2.8vw, 44px); border-top: 1px solid var(--procurement-line); }
.procurement-preparation-title { display: inline-flex; align-items: center; gap: 8px; color: var(--prism-text); font-size: 12px; font-weight: 600; }
.procurement-preparation-title svg { color: var(--procurement-accent); }
.procurement-preparation ul { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; margin: 0; padding: 0; list-style: none; }
.procurement-preparation li { display: flex; min-width: 0; align-items: baseline; gap: 8px; color: var(--prism-body); font-size: 12px; line-height: 1.7; }
.procurement-preparation li > span { flex-shrink: 0; color: var(--procurement-accent); font-family: var(--font-mono, ui-monospace, monospace); font-size: 10px; }

.procurement-demo button:focus-visible { outline: 2px solid var(--procurement-accent); outline-offset: 4px; }
@keyframes procurement-route { to { stroke-dashoffset: -60; } }
@keyframes procurement-node-enter { from { opacity: .4; transform: translateY(4px); } to { opacity: 1; transform: translateY(0); } }
.procurement-demo.is-motion-enabled .procurement-detail-copy,
.procurement-demo.is-motion-enabled .procurement-overview-copy { animation: procurement-node-enter 240ms ease; }
@media (hover: hover) and (pointer: fine) {
  .procurement-option:hover, .procurement-stage:hover { border-color: var(--procurement-accent); transform: translateY(-2px); }
  .procurement-playback:hover { color: var(--prism-text); background: var(--prism-soft); }
}
@media (max-width: 1100px) {
  .procurement-main { grid-template-columns: minmax(0, 1fr); }
  .procurement-overview { display: grid; grid-template-columns: minmax(0, 1fr) 240px; align-items: center; gap: 30px; padding: 28px; }
  .procurement-overview h3 { max-width: 24em; font-size: 26px; }
  .procurement-workspace { padding: 25px 28px 12px; }
  .procurement-flow-visual { padding-block: 26px; }
  .procurement-stage { min-height: 215px; }
  .procurement-detail { min-height: 120px; }
  .procurement-preparation { grid-template-columns: minmax(0, 1fr); gap: 14px; padding: 22px 28px; }
}
@media (max-width: 760px) {
  .procurement-introduction { margin: -6px auto 24px; font-size: 13px; }
  .procurement-options { gap: 8px; }
  .procurement-option { grid-template-columns: 28px minmax(0, 1fr); gap: 9px; padding: 14px 12px; }
  .procurement-option-index { width: 28px; border-radius: 8px; font-size: 10px; }
  .procurement-option-copy strong { font-size: 13px; }
  .procurement-option-copy > span { font-size: 10px; }
  .procurement-option-arrow { display: none; }
  .procurement-overview { grid-template-columns: minmax(0, 1fr); padding: 24px; }
  .procurement-overview h3 { margin-top: 14px; font-size: 25px; }
  .procurement-overview p { font-size: 13px; }
  .procurement-tags { margin-top: 17px; }
  .procurement-coordination { display: none; }
  .procurement-workspace { padding: 22px 24px 12px; }
  .procurement-stages { gap: 14px; }
  .procurement-stage { padding-inline: 9px; }
  .procurement-stage-symbol { width: 88px; height: 88px; }
  .procurement-stage-topline { font-size: 8px; }
  .procurement-preparation { padding: 20px 24px; }
}
@media (max-width: 520px) {
  .procurement-demo { gap: 12px; }
  .procurement-options { gap: 6px; }
  .procurement-option { grid-template-columns: minmax(0, 1fr); align-content: start; min-height: 92px; gap: 9px; padding: 11px 10px; border-radius: 11px; }
  .procurement-option-copy { gap: 0; }
  .procurement-option-copy strong { font-size: 12px; }
  .procurement-option-copy > span { display: none; }
  .procurement-canvas { border-radius: 14px; }
  .procurement-overview { padding: 23px 20px; }
  .procurement-overview h3 { font-size: 24px; }
  .procurement-workspace { padding: 20px 18px 9px; }
  .procurement-workspace-heading { gap: 8px; }
  .procurement-workflow-title { font-size: 12px; }
  .procurement-illustration-label { font-size: 10px; }
  .procurement-flow-visual { padding-block: 20px; }
  .procurement-flow { display: none; }
  .procurement-stages { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .procurement-stage { min-height: 97px; display: grid; grid-template-columns: 64px minmax(0, 1fr); grid-template-rows: auto auto; align-content: center; justify-items: start; gap: 3px 14px; padding: 17px 27px 17px 14px; }
  .procurement-stage-topline { position: absolute; inset: 11px 11px auto auto; width: auto; }
  .procurement-stage-topline > span:first-child { font-size: 10px; }
  .procurement-stage-topline > span:last-child { display: none; }
  .procurement-stage-symbol { width: 64px; height: 64px; grid-column: 1; grid-row: 1 / 3; margin: 0; }
  .procurement-stage-icon { width: 39px; border-radius: 10px; }
  .procurement-stage-icon > svg { width: 24px; height: 24px; }
  .procurement-symbol-back { width: 35px; height: 39px; border-radius: 8px; transform: translate(6px, -4px) rotate(12deg); }
  .procurement-stage:nth-child(2) .procurement-symbol-back { width: 45px; height: 30px; }
  .procurement-stage:nth-child(3) .procurement-symbol-back { width: 36px; height: 36px; border-radius: 10px; }
  .procurement-symbol-dot { top: 5px; right: 7px; width: 4px; height: 4px; }
  .procurement-stage-label { grid-column: 2; grid-row: 1; align-self: end; font-size: 13px; text-align: start; }
  .procurement-stage-summary { grid-column: 2; grid-row: 2; align-self: start; margin: 0; font-size: 11px; text-align: start; }
  .procurement-stage-indicator { right: 13px; bottom: -9px; width: 22px; height: 22px; transform: rotate(90deg); }
  .procurement-stage:last-child .procurement-stage-indicator { transform: none; }
  .procurement-detail { min-height: 152px; gap: 13px; padding: 17px 14px; }
  .procurement-detail-index { font-size: 22px; }
  .procurement-preparation { gap: 14px; padding: 20px; }
  .procurement-preparation ul { grid-template-columns: minmax(0, 1fr); gap: 10px; }
}
@media (prefers-reduced-motion: reduce) {
  .procurement-demo *, .procurement-demo *::before, .procurement-demo *::after { animation: none !important; transition: none !important; }
  .procurement-option:hover, .procurement-stage:hover { transform: none; }
}
@media (forced-colors: active) {
  .procurement-option, .procurement-canvas, .procurement-stage, .procurement-detail { border: 1px solid CanvasText; }
  .procurement-option.is-active, .procurement-stage.is-current { border-color: Highlight; }
  .procurement-route-base, .procurement-route-flow { stroke: CanvasText; }
}
</style>
