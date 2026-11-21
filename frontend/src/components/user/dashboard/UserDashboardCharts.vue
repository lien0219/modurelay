<template>
  <section class="dashboard-charts">
    <div class="dashboard-chart-tools">
      <div class="dashboard-date-control">
        <span class="dashboard-filter-label">{{ t('dashboard.timeRange') }}:</span>
        <DateRangePicker :start-date="startDate" :end-date="endDate" @update:startDate="$emit('update:startDate', $event)" @update:endDate="$emit('update:endDate', $event)" @change="$emit('dateRangeChange', $event)" />
      </div>
      <div class="dashboard-chart-settings">
        <div class="dashboard-granularity-control">
          <span class="dashboard-filter-label">{{ t('dashboard.granularity') }}:</span>
          <div class="dashboard-granularity-select">
            <Select :model-value="granularity" :options="[{value:'day', label:t('dashboard.day')}, {value:'hour', label:t('dashboard.hour')}]" @update:model-value="$emit('update:granularity', $event)" @change="$emit('granularityChange')" />
          </div>
        </div>
        <button type="button" @click="$emit('refresh')" :disabled="loading" :aria-busy="loading || undefined" class="btn btn-secondary dashboard-refresh">
          <Icon name="refresh" size="sm" aria-hidden="true" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </div>

    <div class="dashboard-chart-grid">
      <div class="dashboard-trend-panel">
        <TokenUsageTrend :trend-data="trend" :loading="loading">
          <template #empty>
            <div class="dashboard-chart-empty-state">
              <span class="dashboard-chart-empty-state__icon" aria-hidden="true"><Icon name="chart" size="lg" /></span>
              <p class="dashboard-chart-empty-state__title">{{ t('dashboard.noDataAvailable') }}</p>
              <p>{{ t('dashboard.chartEmptyHint') }}</p>
            </div>
          </template>
        </TokenUsageTrend>
      </div>

      <section class="dashboard-model-panel" :aria-labelledby="modelTitleId" :aria-busy="loading">
        <div v-if="loading" class="dashboard-chart-loading" role="status" :aria-label="t('common.loading')">
          <LoadingSpinner size="md" />
        </div>
        <header class="dashboard-model-header">
          <div class="min-w-0">
            <h2 :id="modelTitleId" class="dashboard-panel-title">{{ t('dashboard.modelDistribution') }}</h2>
            <p class="dashboard-panel-description">{{ t('dashboard.modelDistributionHint') }}</p>
          </div>
          <span class="dashboard-model-count">{{ t('dashboard.modelCount', { count: models.length }) }}</span>
        </header>

        <div v-if="models.length" class="dashboard-model-layout">
          <div class="dashboard-model-overview">
            <div class="dashboard-model-plot" :class="{ 'dashboard-model-plot--zero': !modelData }">
              <Doughnut v-if="modelData" :data="modelData" :options="doughnutOptions" :plugins="glassPlugins" role="img" :aria-label="t('dashboard.modelDistribution')" />
              <div class="dashboard-model-center">
                <span class="dashboard-model-center__label" :title="activeSegment?.label">{{ activeSegment?.label || t('dashboard.tokens') }}</span>
                <strong :title="formatNumber(activeSegment?.value ?? totalModelTokens)">{{ formatCompactNumber(activeSegment?.value ?? totalModelTokens) }}</strong>
                <span>{{ activeSegment ? formatShare(activeSegment.value) : t('common.total') }}</span>
              </div>
            </div>
            <div class="dashboard-model-legend" :aria-label="t('dashboard.tokenShare')">
              <p class="dashboard-model-legend__title">{{ t('dashboard.tokenShare') }}</p>
              <template v-if="modelData">
                <button
                  v-for="(segment, index) in modelSegments"
                  :key="index"
                  type="button"
                  class="dashboard-model-legend__item"
                  :data-chart-active="activeIndex === index || undefined"
                  @mouseenter="hoverModelSegment(index)"
                  @mouseleave="hoverModelSegment(null)"
                  @focus="focusModelSegment($event, index)"
                  @blur="clearModelFocus"
                  @click="setActiveIndex(index)"
                >
                  <span class="dashboard-model-dot" :style="{ backgroundColor: chartPalette[index % chartPalette.length] }" aria-hidden="true"></span>
                  <span class="dashboard-model-legend__name" :title="segment.label">{{ segment.label }}</span>
                  <span class="technical-value dashboard-model-legend__share">{{ formatShare(segment.value) }}</span>
                </button>
              </template>
              <p v-else class="dashboard-model-zero-hint">{{ t('dashboard.noTokenUsage') }}</p>
            </div>
          </div>

          <dl class="dashboard-model-summary">
            <div><dt>{{ t('dashboard.requests') }}</dt><dd class="technical-value">{{ formatNumber(totalModelRequests) }}</dd></div>
            <div><dt>{{ t('dashboard.actual') }}</dt><dd class="technical-value dashboard-model-cost">${{ formatCost(totalActualCost) }}</dd></div>
            <div><dt>{{ t('dashboard.standard') }}</dt><dd class="technical-value">${{ formatCost(totalStandardCost) }}</dd></div>
          </dl>

          <div class="dashboard-model-table-scroll" tabindex="0" role="region" :aria-label="t('dashboard.modelDistribution')">
            <table class="dashboard-model-table">
              <caption class="sr-only">{{ t('dashboard.modelDistribution') }}</caption>
              <thead>
                <tr>
                  <th scope="col" class="text-left">{{ t('dashboard.model') }}</th>
                  <th scope="col" class="text-right">{{ t('dashboard.requests') }}</th>
                  <th scope="col" class="text-right">{{ t('dashboard.tokens') }}</th>
                  <th scope="col" class="text-right">{{ t('dashboard.actual') }}</th>
                  <th scope="col" class="text-right">{{ t('dashboard.standard') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="(model, index) in models"
                  :key="model.model"
                  class="glass-chart-linked-row"
                  :data-chart-active="activeIndex === modelSegmentIndices[index] || undefined"
                  tabindex="0"
                  @mouseenter="hoverModelSegment(modelSegmentIndices[index])"
                  @mouseleave="hoverModelSegment(null)"
                  @focusin="focusModelSegment($event, modelSegmentIndices[index])"
                  @focusout="clearModelFocus"
                >
                  <td class="dashboard-model-name" :title="model.model">
                    <span class="dashboard-model-identity"><span class="dashboard-model-dot" :style="{ backgroundColor: chartPalette[modelSegmentIndices[index] % chartPalette.length] }" aria-hidden="true"></span><span>{{ model.model }}</span></span>
                    <span class="dashboard-model-share-track" aria-hidden="true"><span :style="{ width: `${totalModelTokens > 0 ? model.total_tokens / totalModelTokens * 100 : 0}%`, backgroundColor: chartPalette[modelSegmentIndices[index] % chartPalette.length] }"></span></span>
                  </td>
                  <td class="technical-value text-right">{{ formatNumber(model.requests) }}</td>
                  <td class="technical-value text-right">{{ formatTokens(model.total_tokens) }}</td>
                  <td class="technical-value dashboard-model-cost text-right">${{ formatCost(model.actual_cost) }}</td>
                  <td class="technical-value dashboard-standard-cost text-right">${{ formatCost(model.cost) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="dashboard-model-scroll-hint"><Icon name="arrowRight" size="sm" aria-hidden="true" />{{ t('dashboard.modelDetailsScrollHint') }}</p>
        </div>
        <div v-else class="dashboard-chart-empty-state dashboard-model-empty" :class="{ 'dashboard-model-empty--loading': loading }">
          <template v-if="!loading">
            <span class="dashboard-chart-empty-state__icon" aria-hidden="true"><Icon name="cube" size="lg" /></span>
            <p class="dashboard-chart-empty-state__title">{{ t('dashboard.noDataAvailable') }}</p>
            <p>{{ t('dashboard.chartEmptyHint') }}</p>
          </template>
        </div>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGlassChart } from '@/composables/useGlassChart'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { Doughnut } from 'vue-chartjs'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import { formatCompactNumber, formatCostFixed as formatCost, formatNumberLocaleString as formatNumber, formatTokensK as formatTokens } from '@/utils/format'
import { getChartJsAnimation } from '@/utils/chartAnimation'
import { doughnutDatasetOptions, doughnutLayoutOptions } from '@/utils/doughnutChartOptions'
import { expandChartPalette, useChartPalette, useChartThemeColors } from '@/utils/chartColors'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler } from 'chart.js'
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler)

const props = defineProps<{ loading: boolean, startDate: string, endDate: string, granularity: string, trend: TrendDataPoint[], models: ModelStat[] }>()
defineEmits(['update:startDate', 'update:endDate', 'update:granularity', 'dateRangeChange', 'granularityChange', 'refresh'])
const { t } = useI18n()
const modelTitleId = useId()
const { glassPlugins, activeIndex, setActiveIndex } = useGlassChart()
const chartPalette = useChartPalette()
const chartTheme = useChartThemeColors()

const totalModelTokens = computed(() => props.models.reduce((total, model) => total + model.total_tokens, 0))
const totalModelRequests = computed(() => props.models.reduce((total, model) => total + model.requests, 0))
const totalActualCost = computed(() => props.models.reduce((total, model) => total + model.actual_cost, 0))
const totalStandardCost = computed(() => props.models.reduce((total, model) => total + model.cost, 0))

// Limit the graphic to six segments; every original row stays in the detail table.
const modelSegments = computed(() => {
  const segments = props.models.map((model, index) => ({ label: model.model, value: model.total_tokens, modelIndices: [index] }))
  if (segments.length <= 6) return segments
  const ranked = [...segments].sort((a, b) => b.value - a.value)
  const others = ranked.slice(5)
  return [...ranked.slice(0, 5), {
    label: t('dashboard.otherModels', { count: others.length }),
    value: others.reduce((total, segment) => total + segment.value, 0),
    modelIndices: others.flatMap(segment => segment.modelIndices)
  }]
})
const modelSegmentIndices = computed(() => props.models.map((_, index) => modelSegments.value.findIndex(segment => segment.modelIndices.includes(index))))
const activeSegment = computed(() => activeIndex.value == null ? null : modelSegments.value[activeIndex.value])
const formatShare = (tokens: number) => `${totalModelTokens.value > 0 ? (tokens / totalModelTokens.value * 100).toFixed(1) : '0.0'}%`

let focusedModel: { element: HTMLElement, index: number } | null = null
let focusRestoreTimer: ReturnType<typeof setTimeout> | undefined

// Native keyboard focus can scroll for several frames. Keep overlays hidden while
// moving, then restore the focused segment once after scrolling has settled.
const scheduleModelFocusRestore = () => {
  if (!focusedModel) return
  clearTimeout(focusRestoreTimer)
  focusRestoreTimer = setTimeout(() => {
    focusRestoreTimer = undefined
    if (focusedModel?.element.isConnected && document.activeElement === focusedModel.element && !document.hidden && activeIndex.value !== focusedModel.index) {
      setActiveIndex(focusedModel.index)
    }
  }, 120)
}

const clearModelFocus = () => {
  focusedModel = null
  clearTimeout(focusRestoreTimer)
  focusRestoreTimer = undefined
  window.removeEventListener('scroll', scheduleModelFocusRestore, true)
  window.removeEventListener('resize', scheduleModelFocusRestore)
  setActiveIndex(null)
}

const focusModelSegment = (event: FocusEvent, index: number) => {
  clearModelFocus()
  focusedModel = { element: event.currentTarget as HTMLElement, index }
  window.addEventListener('scroll', scheduleModelFocusRestore, { capture: true, passive: true })
  window.addEventListener('resize', scheduleModelFocusRestore, { passive: true })
  setActiveIndex(index)
}

const hoverModelSegment = (index: number | null) => setActiveIndex(index ?? focusedModel?.index ?? null)

watch(() => props.models, clearModelFocus)
onBeforeUnmount(clearModelFocus)

const modelData = computed(() => totalModelTokens.value <= 0 ? null : {
  labels: modelSegments.value.map(segment => segment.label),
  datasets: [{
    data: modelSegments.value.map(segment => segment.value),
    backgroundColor: expandChartPalette(chartPalette.value, modelSegments.value.length),
    ...doughnutDatasetOptions(modelSegments.value.map(segment => segment.value))
  }]
})

const doughnutOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  cutout: '74%',
  ...doughnutLayoutOptions(),
  animation: getChartJsAnimation(),
  plugins: {
    legend: { display: false },
    tooltip: {
      backgroundColor: chartTheme.value.surfaceRaised,
      titleColor: chartTheme.value.text,
      bodyColor: chartTheme.value.text,
      borderColor: chartTheme.value.grid,
      borderWidth: 1,
      callbacks: {
        label: (context: any) => `${context.label}: ${formatTokens(context.parsed)} tokens (${formatShare(context.parsed)})`
      }
    }
  }
}))
</script>

<style scoped>
.dashboard-charts {
  min-width: 0;
}

.dashboard-chart-tools {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
  padding: 12px 16px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface-soft);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

.dashboard-date-control,
.dashboard-chart-settings,
.dashboard-granularity-control {
  display: flex;
  min-width: 0;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.dashboard-chart-settings {
  margin-left: auto;
  gap: 16px;
}

.dashboard-filter-label {
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 500;
}

.dashboard-granularity-select {
  width: 112px;
  min-width: 0;
}

.dashboard-chart-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: stretch;
  gap: 20px;
  min-width: 0;
}

.dashboard-trend-panel,
.dashboard-model-panel {
  min-width: 0;
}

.dashboard-trend-panel :deep(.card),
.dashboard-model-panel {
  position: relative;
  height: 100%;
  padding: 20px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}

.dashboard-trend-panel :deep(.card) {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.dashboard-trend-panel :deep(h3),
.dashboard-panel-title {
  margin-bottom: 20px;
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 600;
  line-height: 1.5;
}

.dashboard-trend-panel :deep(.h-48) {
  position: relative;
  height: 320px;
  min-height: 260px;
  flex: 1;
}

.dashboard-chart-loading {
  position: absolute;
  z-index: 10;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: inherit;
  background: var(--color-surface);
  opacity: 0.94;
}

.dashboard-model-layout {
  min-width: 0;
}

.dashboard-model-plot {
  position: relative;
  width: 164px;
  height: 164px;
  min-width: 0;
}

.dashboard-model-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.dashboard-model-header .dashboard-panel-title {
  margin: 0;
}

.dashboard-panel-description {
  margin-top: 4px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.6;
}

.dashboard-model-count {
  flex-shrink: 0;
  padding: 4px 8px;
  border: 1px solid var(--color-border);
  border-radius: 7px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  font-size: 12px;
  line-height: 1.5;
  white-space: nowrap;
}

.dashboard-model-overview {
  display: grid;
  grid-template-columns: 164px minmax(0, 1fr);
  align-items: center;
  gap: 18px;
  min-width: 0;
}

.dashboard-model-center {
  position: absolute;
  inset: 23%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  color: var(--color-text-secondary);
  text-align: center;
  pointer-events: none;
}

.dashboard-model-center span {
  max-width: 100%;
  overflow: hidden;
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dashboard-model-center strong {
  max-width: 100%;
  color: var(--color-text-primary);
  font-size: 22px;
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
  white-space: nowrap;
}

.dashboard-model-plot--zero::before {
  position: absolute;
  inset: 6px;
  border: 17px solid var(--color-surface-soft);
  border-radius: 50%;
  box-shadow: inset 0 0 0 1px var(--color-border-subtle), 0 0 0 1px var(--color-border-subtle);
  content: '';
}

.dashboard-model-legend {
  min-width: 0;
}

.dashboard-model-legend__title {
  margin-bottom: 6px;
  color: var(--color-text-secondary);
  font-size: 12px;
}

.dashboard-model-legend__item {
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 29px;
  align-items: center;
  gap: 8px;
  padding: 4px 6px;
  border-radius: 6px;
  color: var(--color-text-primary);
  text-align: left;
  transition: background-color 150ms ease;
}

.dashboard-model-legend__item:hover,
.dashboard-model-legend__item[data-chart-active] {
  background: var(--color-primary-soft);
}

.dashboard-model-legend__item:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}

.dashboard-model-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  flex: 0 0 7px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 50%;
}

.dashboard-model-legend__name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dashboard-model-legend__share {
  flex-shrink: 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.dashboard-model-zero-hint {
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.7;
}

.dashboard-model-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin: 18px 0 12px;
  padding: 12px 0;
  border-top: 1px solid var(--color-border-subtle);
  border-bottom: 1px solid var(--color-border-subtle);
}

.dashboard-model-summary dt {
  margin-bottom: 4px;
  color: var(--color-text-secondary);
  font-size: 12px;
}

.dashboard-model-summary dd {
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.dashboard-model-summary .dashboard-model-cost {
  color: var(--color-primary);
}

.dashboard-chart-empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  max-width: 36ch;
  margin: 0 auto;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.7;
  text-align: center;
}

.dashboard-chart-empty-state__icon {
  display: grid;
  width: 44px;
  height: 44px;
  margin-bottom: 4px;
  place-items: center;
  border: 1px solid var(--color-border);
  border-radius: 13px;
  color: var(--color-primary);
  background: var(--color-surface-soft);
}

.dashboard-chart-empty-state .dashboard-chart-empty-state__title {
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 500;
}

.dashboard-model-empty {
  min-height: 266px;
}

.dashboard-refresh {
  gap: 7px;
}

.dashboard-model-table-scroll {
  width: 100%;
  min-width: 0;
  max-height: 220px;
  overflow: auto;
  scrollbar-gutter: auto;
}

.dashboard-model-table-scroll:focus-visible {
  border-radius: 8px;
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.dashboard-model-table {
  width: 100%;
  min-width: 480px;
  border-collapse: collapse;
  font-size: 13px;
}

.dashboard-model-table th {
  position: sticky;
  z-index: 1;
  top: 0;
  padding: 9px 10px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  font-weight: 500;
  white-space: nowrap;
}

.dashboard-model-table th:first-child {
  border-radius: 7px 0 0 7px;
}

.dashboard-model-table th:last-child {
  border-radius: 0 7px 7px 0;
}

.dashboard-model-table td {
  padding: 12px 10px;
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

.dashboard-model-table .dashboard-model-name {
  width: 34%;
  max-width: 190px;
  color: var(--color-text-primary);
  font-weight: 500;
  overflow-wrap: anywhere;
}

.dashboard-model-identity {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 8px;
}

.dashboard-model-share-track {
  display: block;
  height: 3px;
  max-width: 140px;
  margin: 7px 0 0 15px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--color-surface-soft);
}

.dashboard-model-share-track > span {
  display: block;
  height: 100%;
  border-radius: inherit;
}

.dashboard-model-scroll-hint {
  display: none;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  color: var(--color-text-secondary);
  font-size: 12px;
}

.dashboard-model-table .dashboard-model-cost {
  color: var(--color-primary);
}

.dashboard-model-table .dashboard-standard-cost {
  color: var(--color-text-muted);
}

@media (max-width: 1199px) {
  .dashboard-chart-grid {
    grid-template-columns: minmax(0, 1fr);
  }

}

@media (min-width: 768px) and (max-width: 1199px) {
  .dashboard-model-overview {
    grid-template-columns: 180px minmax(0, 1fr);
  }

  .dashboard-model-legend {
    max-width: 480px;
  }
}

@media (max-width: 599px) {
  .dashboard-chart-tools {
    gap: 12px;
    padding: 14px;
  }

  .dashboard-chart-settings {
    width: 100%;
    justify-content: space-between;
    gap: 12px;
  }

  .dashboard-chart-grid {
    gap: 18px;
  }

  .dashboard-trend-panel :deep(.card),
  .dashboard-model-panel {
    padding: 16px;
    border-radius: 15px;
  }

  .dashboard-trend-panel :deep(.h-48) {
    height: 240px;
    min-height: 240px;
    flex: none;
  }

  .dashboard-model-overview {
    grid-template-columns: 124px minmax(0, 1fr);
    gap: 12px;
  }

  .dashboard-model-plot {
    width: 124px;
    height: 124px;
  }

  .dashboard-model-center strong {
    font-size: 17px;
  }

  .dashboard-model-center span {
    font-size: 11px;
  }

  .dashboard-model-plot--zero::before {
    border-width: 13px;
  }

  .dashboard-model-legend__item {
    min-height: 36px;
    padding: 7px 3px;
    gap: 6px;
  }

  .dashboard-model-summary {
    gap: 8px;
    margin-top: 16px;
  }

  .dashboard-model-scroll-hint {
    display: flex;
  }

  .dashboard-model-empty {
    min-height: 214px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dashboard-model-legend__item {
    transition: none;
  }
}

@media (forced-colors: active) {
  .dashboard-model-legend__item[data-chart-active],
  .dashboard-model-table tr[data-chart-active] {
    outline: 1px solid Highlight;
    outline-offset: -1px;
  }

  .dashboard-model-share-track {
    display: none;
  }
}
</style>
