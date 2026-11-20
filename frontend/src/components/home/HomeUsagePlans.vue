<template>
  <div class="home-usage-plans">
    <div
      ref="planRoot"
      class="usage-plan-grid"
      :class="{ 'is-playing': plansPlaying, 'is-motion-enabled': plansMotionEnabled }"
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
          <ellipse class="usage-plan-ripple-center" cx="110" cy="32" rx="9" ry="3" />
          <ellipse
            v-for="ring in 3"
            :key="ring"
            class="usage-plan-ripple"
            cx="110"
            cy="32"
            rx="88"
            ry="26"
            vector-effect="non-scaling-stroke"
            :style="{ '--ripple-index': ring - 1 }"
          />
        </svg>
      </button>
    </div>

    <section
      ref="chartPanel"
      class="usage-budget"
      :class="{ 'is-motion-enabled': chartMotionEnabled }"
      :aria-label="copy.chartTitle"
    >
      <div class="usage-budget-heading">
        <div><h3>{{ copy.chartTitle }}</h3></div>
        <span class="usage-discount-badge"><i aria-hidden="true"></i>{{ copy.minimumDiscount }}</span>
      </div>

      <div class="usage-budget-layout">
        <div ref="chartPlotPanel" class="usage-chart-panel">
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
            <g v-for="y in gridLines" :key="y" class="usage-chart-grid"><line :x1="chartPlotLeft" :x2="chartRight" :y1="y" :y2="y" /></g>
            <text v-for="label in discountAxisLabels" :key="label.text" :x="chartPlotLeft - 8" :y="label.y + 4" text-anchor="end" class="usage-chart-y">{{ label.text }}</text>
            <path :d="referencePath" class="usage-chart-baseline" />
            <g class="usage-chart-bars" aria-hidden="true">
              <rect
                v-for="bar in chartBars"
                :key="bar.index"
                class="usage-chart-bar"
                :class="'usage-chart-bar--' + bar.tone"
                :x="bar.x"
                :y="bar.y"
                :width="bar.width"
                :height="bar.height"
                :rx="bar.radius"
                :style="{ '--bar-index': bar.index }"
              />
            </g>
            <text :x="chartPlotLeft" y="258" text-anchor="start" class="usage-chart-x">{{ copy.listPrice }}</text>
            <text :x="chartRight" y="258" text-anchor="end" class="usage-chart-x">{{ copy.minimumPrice }}</text>
          </svg>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useHomeAutoplay } from '@/composables/useHomeAutoplay'

const props = defineProps<{ locale: 'zh' | 'en' }>()
const planRoot = ref<HTMLElement | null>(null)
const chartPanel = ref<HTMLElement | null>(null)
const chartPlotPanel = ref<HTMLElement | null>(null)
const {
  activeIndex: activePlanIndex,
  isPlaying: plansPlaying,
  motionEnabled: plansMotionEnabled,
  hovered: plansHovered,
  focused: plansFocused,
  select: selectPlan,
  onPointerEnter: onPlanPointerEnter,
  onFocusOut: onPlanFocusOut
} = useHomeAutoplay(planRoot, 3, 5600)
const { motionEnabled: chartMotionEnabled } = useHomeAutoplay(chartPanel, 1)
const chartWidth = ref(760)
const chartPlotLeft = 48
const chartRight = computed(() => chartWidth.value - 16)
const chartBarCount = 10
const gridLines = [42, 88, 134, 180, 226]
const discountAxisLabels = computed(() => props.locale === 'zh'
  ? [{ text: '1折', y: 42 }, { text: '10折', y: 226 }]
  : [{ text: '10%', y: 42 }, { text: '100%', y: 226 }])
function measureChart() {
  const width = chartPlotPanel.value?.clientWidth
  if (width) chartWidth.value = Math.max(260, Math.min(960, width))
}

let chartObserver: ResizeObserver | undefined
onMounted(() => {
  measureChart()
  window.addEventListener('resize', measureChart, { passive: true })
  if (chartPlotPanel.value && typeof ResizeObserver === 'function') {
    chartObserver = new ResizeObserver(measureChart)
    chartObserver.observe(chartPlotPanel.value)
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
  chartDescription: '从原价10折到最低1折的折扣区间示意，共10根柱形。',
  plans: [
    { id: 'validation', title: '开发验证', mode: '灵活按量' },
    { id: 'scale', title: '规模化应用', mode: '最低1折' },
    { id: 'enterprise', title: '企业协作', mode: '商务定制' }
  ]
} : {
  planChoices: 'Usage plan demos',
  chartTitle: 'Usage and discounts',
  minimumDiscount: 'As low as 10%',
  listPrice: 'List price',
  minimumPrice: 'Lowest price',
  referenceTrend: 'List price (100%)',
  chartDescription: 'Schematic discount range from list price at 100% to a minimum price of 10%, shown as 10 bars.',
  plans: [
    { id: 'validation', title: 'Build & validate', mode: 'Usage based' },
    { id: 'scale', title: 'Scale in production', mode: 'As low as 10%' },
    { id: 'enterprise', title: 'Enterprise collaboration', mode: 'Tailored procurement' }
  ]
})

const referencePath = computed(() => `M ${chartPlotLeft} 226 H ${chartRight.value}`)
const chartBars = computed(() => {
  const lastIndex = chartBarCount - 1
  const slotWidth = (chartRight.value - chartPlotLeft) / chartBarCount
  const width = Math.min(44, slotWidth * 0.58)
  const bottom = 226
  const minimumHeight = 12
  const maximumHeight = 184

  return Array.from({ length: chartBarCount }, (_, index) => {
    const progress = index / lastIndex
    const height = minimumHeight + (maximumHeight - minimumHeight) * progress
    const tone = index === lastIndex ? 'minimum' : index >= 6 ? 'teal' : index >= 3 ? 'forest' : 'context'
    return {
      index,
      x: chartPlotLeft + slotWidth * (index + 0.5) - width / 2,
      y: bottom - height,
      width,
      height,
      radius: Math.min(5, width / 2),
      tone
    }
  })
})
</script>

<style scoped>
.home-usage-plans { min-width: 0; --usage-ink: var(--prism-text); --usage-line: var(--home-line, var(--prism-border)); --usage-accent: var(--home-accent, var(--prism-link)); --usage-chart-accent: var(--color-info, var(--prism-link)); --usage-chart-forest: var(--prism-primary); --usage-chart-teal: var(--color-info, var(--prism-mint)); }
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
.usage-plan-visual { display: block; width: 100%; height: auto; overflow: hidden; color: var(--usage-accent); }
.usage-plan-ripple-center { fill: currentColor; opacity: .18; }
.usage-plan-ripple { fill: none; stroke: currentColor; stroke-width: 1.25; transform-box: fill-box; transform-origin: center; transform: scale(calc(.32 + var(--ripple-index) * .32)); opacity: calc(.62 - var(--ripple-index) * .2); }
.usage-plan-grid.is-motion-enabled .usage-plan-ripple { animation: usage-water-ripple 4200ms cubic-bezier(.15, .4, .35, 1) infinite both; animation-delay: calc(var(--ripple-index) * -1400ms); }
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
.usage-chart-legend .usage-legend-discount { width: 10px; height: 12px; border: 0; border-radius: 2px; background: var(--usage-chart-accent); }
.usage-chart { display: block; width: 100%; height: auto; margin-top: 11px; overflow: hidden; color: var(--usage-chart-accent); }
.usage-chart-grid line { stroke: var(--usage-line); stroke-width: .8; }
.usage-chart text { fill: var(--prism-muted); font-size: 11px; font-family: inherit; }
.usage-chart-baseline { fill: none; stroke: var(--prism-muted); stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; stroke-dasharray: 4 7; opacity: .72; }
.usage-chart-bar { transform-box: fill-box; transform-origin: center bottom; }
.usage-chart-bar--context { fill: var(--prism-muted); opacity: .42; }
.usage-chart-bar--forest { fill: var(--usage-chart-forest); opacity: .74; }
.usage-chart-bar--teal { fill: var(--usage-chart-teal); opacity: .86; }
.usage-chart-bar--minimum { fill: var(--usage-chart-accent); }
.is-motion-enabled .usage-chart-bar { animation: usage-bar-cycle 3600ms ease-in-out infinite both; animation-delay: calc(var(--bar-index) * -210ms); }
button:focus-visible { outline: 2px solid var(--usage-accent); outline-offset: 3px; }
@keyframes usage-water-ripple {
  0% { transform: scale(.12); opacity: 0; }
  18% { opacity: .65; }
  100% { transform: scale(1); opacity: 0; }
}
@keyframes usage-bar-cycle { 0%, 100% { transform: scaleY(.58); } 50% { transform: scaleY(1); } }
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
  .usage-plan, .usage-plan-indicator { transition: none; }
  .usage-plan:hover { transform: none; }
  .usage-plan-grid.is-motion-enabled .usage-plan-ripple { animation: none; }
  .is-motion-enabled .usage-chart-bar { animation: none; transform: none; }
}
@media (forced-colors: active) {
  .usage-plan.is-active, .usage-plan.is-featured { border-color: Highlight; }
  .usage-chart-bar { fill: Highlight; }
  .usage-plan-ripple { stroke: Highlight; }
  .usage-plan-ripple-center { fill: Highlight; }
  .usage-chart-baseline, .usage-chart-grid line { stroke: CanvasText; }
  .usage-chart text { fill: CanvasText; }
  .usage-plan-indicator { fill: Highlight; }
}
</style>
