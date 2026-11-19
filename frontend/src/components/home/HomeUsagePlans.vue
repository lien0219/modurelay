<template>
  <div class="home-usage-plans">
    <div
      ref="planRoot"
      class="usage-plan-grid"
      :class="{ 'is-playing': plansPlaying }"
      role="group"
      :aria-label="copy.planChoices"
      @pointerenter="onPlanPointerEnter"
      @pointerleave="plansHovered = false"
      @focusin="plansFocused = true"
      @focusout="onPlanFocusOut"
    >
      <button
        v-for="(plan, index) in copy.plans"
        :key="plan.id"
        type="button"
        data-testid="home-usage-plan"
        class="usage-plan"
        :class="{ 'is-active': activePlanIndex === index, 'is-featured': index === 1 }"
        :aria-pressed="activePlanIndex === index"
        @click="selectPlan(index)"
      >
        <span class="usage-plan-top"><span>0{{ index + 1 }}</span><span class="usage-plan-indicator" aria-hidden="true"></span></span>
        <span class="usage-plan-copy">
          <strong class="usage-plan-title">{{ plan.title }}</strong>
          <span class="usage-plan-mode">{{ plan.mode }}</span>
        </span>
        <svg class="usage-plan-visual" :class="'usage-plan-visual--' + plan.id" viewBox="0 0 220 64" aria-hidden="true" focusable="false">
          <path class="usage-plan-visual-line" :d="plan.path" />
        </svg>
      </button>
    </div>

    <section
      ref="chartPanel"
      class="usage-budget"
      :class="{ 'is-playing': chartPlaying, 'is-motion-enabled': chartMotionEnabled }"
      :aria-label="copy.chartTitle"
      @pointerenter="onChartPointerEnter"
      @pointerleave="chartHovered = false"
      @focusin="chartFocused = true"
      @focusout="onChartFocusOut"
    >
      <div class="usage-budget-heading">
        <div><h3>{{ copy.chartTitle }}</h3></div>
        <span class="usage-discount-badge"><i aria-hidden="true"></i>{{ copy.minimumDiscount }}</span>
      </div>

      <div class="usage-budget-layout">
        <div class="usage-chart-panel">
          <div class="usage-chart-legend">
          <span><i class="usage-legend-base"></i>{{ copy.referenceTrend }}</span>
            <span><i class="usage-legend-discount"></i>{{ copy.minimumDiscount }}</span>
          </div>
          <svg
            class="usage-chart"
            :viewBox="'0 0 ' + chartWidth + ' 280'"
            role="img"
            :aria-label="copy.chartDescription"
          >
            <defs>
              <linearGradient :id="areaGradientId" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stop-color="currentColor" stop-opacity=".24" />
                <stop offset="100%" stop-color="currentColor" stop-opacity="0" />
              </linearGradient>
              <linearGradient :id="lineGradientId" x1="0" y1="0" x2="1" y2="0">
                <stop offset="0%" stop-color="currentColor" stop-opacity=".68" />
                <stop offset="55%" stop-color="currentColor" />
                <stop offset="100%" stop-color="currentColor" stop-opacity=".82" />
              </linearGradient>
            </defs>
            <g v-for="y in gridLines" :key="y" class="usage-chart-grid"><line :x1="chartPlotLeft" :x2="chartRight" :y1="y" :y2="y" /></g>
            <text v-for="label in discountAxisLabels" :key="label.text" :x="chartPlotLeft - 8" :y="label.y + 4" text-anchor="end" class="usage-chart-y">{{ label.text }}</text>
            <path :d="areaPath" :fill="'url(#' + areaGradientId + ')'" class="usage-chart-area" />
            <path :d="referencePath" class="usage-chart-baseline" />
            <path :d="discountPath" class="usage-chart-current-glow" />
            <path :d="discountPath" class="usage-chart-current-trace" />
            <path :d="discountPath" :stroke="'url(#' + lineGradientId + ')'" class="usage-chart-current" pathLength="1" />
            <line :x1="selectedPoint.x" :x2="selectedPoint.x" y1="26" y2="230" class="usage-chart-cursor" />
            <circle :cx="selectedPoint.x" :cy="selectedPoint.y" r="12" class="usage-chart-halo" />
            <circle :cx="selectedPoint.x" :cy="selectedPoint.y" r="5" class="usage-chart-dot" />
            <text :x="chartPlotLeft" y="258" text-anchor="start" class="usage-chart-x">{{ copy.listPrice }}</text>
            <text :x="chartRight" y="258" text-anchor="end" class="usage-chart-x">{{ copy.minimumPrice }}</text>
          </svg>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance, onBeforeUnmount, onMounted, ref } from 'vue'
import { useHomeAutoplay } from '@/composables/useHomeAutoplay'

const props = defineProps<{ locale: 'zh' | 'en' }>()
const planRoot = ref<HTMLElement | null>(null)
const chartPanel = ref<HTMLElement | null>(null)
const {
  activeIndex: activePlanIndex,
  isPlaying: plansPlaying,
  hovered: plansHovered,
  focused: plansFocused,
  select: selectPlan,
  onPointerEnter: onPlanPointerEnter,
  onFocusOut: onPlanFocusOut
} = useHomeAutoplay(planRoot, 3, 5600)
const {
  isPlaying: chartPlaying,
  motionEnabled: chartMotionEnabled,
  hovered: chartHovered,
  focused: chartFocused,
  onPointerEnter: onChartPointerEnter,
  onFocusOut: onChartFocusOut
} = useHomeAutoplay(chartPanel, 1, 6200)
const chartWidth = ref(760)
const chartPlotLeft = 48
const chartRight = computed(() => chartWidth.value - 16)
const instance = getCurrentInstance()?.uid ?? 0
const areaGradientId = 'home-usage-area-' + instance
const lineGradientId = 'home-usage-line-' + instance
const gridLines = [42, 88, 134, 180, 226]
const discountAxisLabels = computed(() => props.locale === 'zh'
  ? [{ text: '1折', y: 42 }, { text: '10折', y: 226 }]
  : [{ text: '10%', y: 42 }, { text: '100%', y: 226 }])
function measureChart() {
  const width = chartPanel.value?.clientWidth
  if (width) chartWidth.value = Math.max(260, Math.min(960, width))
}

let chartObserver: ResizeObserver | undefined
onMounted(() => {
  measureChart()
  window.addEventListener('resize', measureChart, { passive: true })
  if (chartPanel.value && typeof ResizeObserver === 'function') {
    chartObserver = new ResizeObserver(measureChart)
    chartObserver.observe(chartPanel.value)
  }
})
onBeforeUnmount(() => {
  chartObserver?.disconnect()
  window.removeEventListener('resize', measureChart)
})

const copy = computed(() => props.locale === 'zh' ? {
  planChoices: '使用计划演示',
  chartTitle: '用量与折扣',
  minimumDiscount: '最低1折',
  listPrice: '原价',
  minimumPrice: '最低价',
  referenceTrend: '原价（10折）',
  chartDescription: '原价10折与最低1折的对比图',
  plans: [
    { id: 'validation', title: '开发验证', mode: '灵活按量', path: 'M12 44 C48 44 60 20 98 20 S150 42 208 24' },
    { id: 'scale', title: '规模化应用', mode: '最低1折', path: 'M12 48 C54 48 58 34 102 34 S154 16 208 16' },
    { id: 'enterprise', title: '企业协作', mode: '商务定制', path: 'M12 32 C54 32 58 16 104 16 S158 32 208 32' }
  ]
} : {
  planChoices: 'Usage plan demos',
  chartTitle: 'Usage and discounts',
  minimumDiscount: 'As low as 10%',
  listPrice: 'List price',
  minimumPrice: 'Lowest price',
  referenceTrend: 'List price (100%)',
  chartDescription: 'Comparison of list price at 100% and a minimum price of 10%.',
  plans: [
    { id: 'validation', title: 'Build & validate', mode: 'Usage based', path: 'M12 44 C48 44 60 20 98 20 S150 42 208 24' },
    { id: 'scale', title: 'Scale in production', mode: 'As low as 10%', path: 'M12 48 C54 48 58 34 102 34 S154 16 208 16' },
    { id: 'enterprise', title: 'Enterprise collaboration', mode: 'Tailored procurement', path: 'M12 32 C54 32 58 16 104 16 S158 32 208 32' }
  ]
})

const referencePath = computed(() => `M ${chartPlotLeft} 226 H ${chartRight.value}`)
const discountPath = computed(() => {
  const handle = (chartRight.value - chartPlotLeft) * 0.4
  return `M ${chartPlotLeft} 226 C ${chartPlotLeft + handle} 226, ${chartRight.value - handle} 42, ${chartRight.value} 42`
})
const areaPath = computed(() => `${discountPath.value} L ${chartRight.value} 226 L ${chartPlotLeft} 226 Z`)
const selectedPoint = computed(() => ({ x: chartRight.value, y: 42 }))
</script>

<style scoped>
.home-usage-plans { min-width: 0; --usage-ink: var(--prism-text); --usage-line: var(--home-line, var(--prism-border)); --usage-accent: var(--home-accent, var(--prism-link)); --usage-chart-accent: var(--color-info, var(--prism-link)); }
.usage-plan-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 18px; }
.usage-plan { display: grid; min-width: 0; min-height: 168px; grid-template-columns: minmax(0, 1fr) minmax(90px, 42%); grid-template-rows: auto 1fr; align-items: center; gap: 12px 16px; padding: 21px 23px; border: 1px solid var(--usage-line); border-radius: 16px; color: var(--usage-ink); background: var(--prism-panel); text-align: start; cursor: pointer; transition: transform 200ms ease, border-color 200ms ease, box-shadow 200ms ease, background-color 200ms ease; }
.usage-plan.is-featured { border-color: var(--usage-accent); background: var(--home-panel, var(--prism-soft)); }
.usage-plan.is-active { box-shadow: 0 16px 34px -30px var(--prism-shadow-color); }
.usage-plan-top { display: flex; min-height: 22px; grid-column: 1 / -1; align-items: center; justify-content: space-between; color: var(--prism-muted); font-size: 11px; font-variant-numeric: tabular-nums; }
.usage-plan-indicator { width: 7px; height: 7px; border: 1px solid var(--usage-line); border-radius: 50%; background: transparent; transition: border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease; }
.usage-plan.is-active .usage-plan-indicator { border-color: var(--usage-accent); background: var(--usage-accent); box-shadow: 0 0 0 4px var(--prism-soft); }
.usage-plan-copy { display: grid; min-width: 0; align-content: center; gap: 10px; }
.usage-plan-title { color: var(--usage-ink); font-size: 17px; font-weight: 650; line-height: 1.4; overflow-wrap: anywhere; }
.usage-plan-mode { color: var(--usage-accent); font-size: 25px; font-weight: 650; line-height: 1.25; overflow-wrap: anywhere; }
.usage-plan-visual { display: block; width: 100%; height: auto; overflow: visible; color: var(--usage-accent); }
.usage-plan-visual-line { fill: none; stroke: currentColor; stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round; opacity: .88; transition: opacity 180ms ease, stroke 180ms ease; }
.usage-plan-visual--scale { color: var(--prism-accent, var(--usage-accent)); }
.usage-plan-visual--enterprise { color: var(--prism-link, var(--usage-accent)); }
.usage-budget { margin-top: 22px; padding: clamp(22px, 2.5vw, 36px); overflow: hidden; border: 1px solid var(--usage-line); border-radius: 22px; background: var(--prism-panel); }
.usage-budget-heading { display: flex; align-items: center; justify-content: space-between; gap: 18px; margin-bottom: 24px; }
.usage-overline { color: var(--usage-accent); font-size: 10px; font-weight: 650; letter-spacing: .12em; }
.usage-budget-heading h3 { margin-top: 8px; color: var(--usage-ink); font-size: 24px; font-weight: 650; line-height: 1.35; }
.usage-discount-badge { display: inline-flex; flex-shrink: 0; align-items: center; gap: 8px; padding: 9px 13px; border: 1px solid var(--usage-line); border-radius: 999px; color: var(--usage-accent); background: var(--prism-soft); font-size: 12px; font-weight: 600; }
.usage-discount-badge i { width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
.usage-budget-layout { min-width: 0; }
.usage-chart-panel { min-width: 0; }
.usage-chart-legend { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 12px 22px; color: var(--prism-body); font-size: 11px; }
.usage-chart-legend > span { display: inline-flex; align-items: center; gap: 8px; }
.usage-chart-legend i { width: 22px; border-top: 2px solid var(--usage-chart-accent); }
.usage-chart-legend .usage-legend-base { border-top-color: var(--prism-muted); border-top-style: dashed; }
.usage-chart { display: block; width: 100%; height: auto; margin-top: 11px; overflow: visible; color: var(--usage-chart-accent); }
.usage-chart-grid line { stroke: var(--usage-line); stroke-width: .8; }
.usage-chart text { fill: var(--prism-muted); font-size: 11px; font-family: inherit; }
.usage-chart-baseline, .usage-chart-current, .usage-chart-current-glow { fill: none; stroke-linecap: round; stroke-linejoin: round; }
.usage-chart-baseline { stroke: var(--prism-muted); stroke-width: 1.8; stroke-dasharray: 4 7; opacity: .72; }
.usage-chart-current-glow { stroke: var(--usage-chart-accent); stroke-width: 12; opacity: .15; }
.usage-chart-current-trace { fill: none; stroke: var(--usage-chart-accent); stroke-width: 5; stroke-linecap: round; stroke-linejoin: round; stroke-dasharray: 2 16; opacity: .62; }
.usage-chart-current { stroke-width: 3; }
.is-motion-enabled .usage-chart-current { stroke-dasharray: 1; animation: usage-line-reveal 1050ms cubic-bezier(.2, .7, .2, 1) both; }
.is-motion-enabled .usage-chart-current-trace { animation: usage-line-flow 2.8s linear infinite; }
.usage-chart-cursor { stroke: var(--usage-chart-accent); stroke-opacity: .48; stroke-width: 1; stroke-dasharray: 3 6; transition: x1 320ms ease, x2 320ms ease; }
.usage-chart-dot { fill: var(--usage-chart-accent); stroke: var(--prism-panel); stroke-width: 2; transition: cx 320ms ease, cy 320ms ease; }
.usage-chart-halo { fill: var(--usage-chart-accent); fill-opacity: .16; transition: cx 320ms ease, cy 320ms ease, r 320ms ease; }
.usage-budget.is-playing .usage-chart-halo { animation: usage-chart-pulse 1.8s ease-in-out infinite; }
button:focus-visible { outline: 2px solid var(--usage-accent); outline-offset: 3px; }
@keyframes usage-line-reveal { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
@keyframes usage-line-flow { to { stroke-dashoffset: -36; } }
@keyframes usage-chart-pulse { 50% { fill-opacity: .32; r: 17px; } }
@media (hover: hover) and (pointer: fine) {
  .usage-plan:hover { border-color: var(--usage-accent); transform: translateY(-2px); }
}
@media (max-width: 960px) {
  .usage-plan-grid { gap: 12px; }
  .usage-plan { min-height: 166px; grid-template-columns: minmax(0, 1fr); grid-template-rows: auto auto 1fr; gap: 9px; padding: 20px; }
  .usage-plan-top { grid-column: 1; }
  .usage-plan-copy { align-content: start; gap: 8px; }
  .usage-plan-mode { font-size: 22px; }
  .usage-plan-visual { width: 100%; max-height: 40px; }
}
@media (max-width: 700px) {
  .usage-plan-grid { grid-template-columns: 1fr; }
  .usage-plan { min-height: 132px; grid-template-columns: minmax(0, 1fr) minmax(110px, 35%); grid-template-rows: auto 1fr; gap: 8px 16px; padding: 19px 21px; }
  .usage-plan-top { grid-column: 1 / -1; }
  .usage-plan-copy { align-content: center; }
  .usage-plan-title { font-size: 15px; }
  .usage-plan-mode { font-size: 22px; }
  .usage-plan-visual { grid-column: 2; grid-row: 2; }
  .usage-budget { margin-top: 17px; padding: 21px 18px; }
  .usage-budget-heading { align-items: flex-start; gap: 12px; margin-bottom: 22px; }
  .usage-budget-heading h3 { font-size: 20px; }
  .usage-discount-badge { padding: 7px 9px; font-size: 11px; }
  .usage-budget-layout { min-width: 0; }
  .usage-chart-legend { justify-content: flex-start; gap: 12px; font-size: 10px; }
}
@media (prefers-reduced-motion: reduce) {
  .usage-plan, .usage-plan-indicator, .usage-chart-cursor, .usage-chart-dot, .usage-chart-halo { transition: none; }
  .usage-plan:hover { transform: none; }
  .usage-plan-visual-line { transition: none; }
  .is-motion-enabled .usage-chart-current, .is-motion-enabled .usage-chart-current-trace, .usage-budget.is-playing .usage-chart-halo { animation: none; stroke-dashoffset: 0; }
}
@media (forced-colors: active) {
  .usage-plan.is-active, .usage-plan.is-featured { border-color: Highlight; }
  .usage-chart-current, .usage-chart-dot, .usage-plan-visual-line { stroke: Highlight; }
  .usage-chart-current-glow, .usage-chart-current-trace, .usage-chart-cursor { stroke: Highlight; }
  .usage-chart-baseline, .usage-chart-grid line { stroke: CanvasText; }
  .usage-chart text { fill: CanvasText; }
  .usage-chart-dot, .usage-plan-indicator { fill: Highlight; }
}
</style>
