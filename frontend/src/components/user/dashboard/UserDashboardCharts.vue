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
        <button @click="$emit('refresh')" :disabled="loading" :aria-busy="loading || undefined" class="btn btn-secondary">
          {{ t('common.refresh') }}
        </button>
      </div>
    </div>

    <div class="dashboard-chart-grid">
      <div class="dashboard-trend-panel">
        <TokenUsageTrend :trend-data="trend" :loading="loading" />
      </div>

      <section class="dashboard-model-panel">
        <div v-if="loading" class="dashboard-chart-loading">
          <LoadingSpinner size="md" />
        </div>
        <h2 class="dashboard-panel-title">{{ t('dashboard.modelDistribution') }}</h2>
        <div class="dashboard-model-layout">
          <div class="dashboard-model-plot">
            <Doughnut v-if="modelData" :data="modelData" :options="doughnutOptions" />
            <div v-else class="dashboard-chart-empty">{{ t('dashboard.noDataAvailable') }}</div>
          </div>
          <div class="dashboard-model-table-scroll" tabindex="0" role="region" :aria-label="t('dashboard.modelDistribution')">
            <table class="dashboard-model-table">
              <thead>
                <tr>
                  <th class="text-left">{{ t('dashboard.model') }}</th>
                  <th class="text-right">{{ t('dashboard.requests') }}</th>
                  <th class="text-right">{{ t('dashboard.tokens') }}</th>
                  <th class="text-right">{{ t('dashboard.actual') }}</th>
                  <th class="text-right">{{ t('dashboard.standard') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="model in models" :key="model.model">
                  <td class="dashboard-model-name" :title="model.model">{{ model.model }}</td>
                  <td class="technical-value text-right">{{ formatNumber(model.requests) }}</td>
                  <td class="technical-value text-right">{{ formatTokens(model.total_tokens) }}</td>
                  <td class="technical-value dashboard-model-cost text-right">${{ formatCost(model.actual_cost) }}</td>
                  <td class="technical-value dashboard-standard-cost text-right">${{ formatCost(model.cost) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import { Doughnut } from 'vue-chartjs'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import { formatCostFixed as formatCost, formatNumberLocaleString as formatNumber, formatTokensK as formatTokens } from '@/utils/format'
import { getChartJsAnimation } from '@/utils/chartAnimation'
import { expandChartPalette, useChartPalette, useChartThemeColors } from '@/utils/chartColors'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler } from 'chart.js'
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler)

const props = defineProps<{ loading: boolean, startDate: string, endDate: string, granularity: string, trend: TrendDataPoint[], models: ModelStat[] }>()
defineEmits(['update:startDate', 'update:endDate', 'update:granularity', 'dateRangeChange', 'granularityChange', 'refresh'])
const { t } = useI18n()
const chartPalette = useChartPalette()
const chartTheme = useChartThemeColors()

const modelData = computed(() => !props.models?.length ? null : {
  labels: props.models.map((m: ModelStat) => m.model),
  datasets: [{
    data: props.models.map((m: ModelStat) => m.total_tokens),
    backgroundColor: expandChartPalette(chartPalette.value, props.models.length),
    borderColor: chartTheme.value.surface,
    borderWidth: 2,
    spacing: 1
  }]
})

const doughnutOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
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
        label: (context: any) => `${context.label}: ${formatTokens(context.parsed)} tokens`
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
  gap: 16px;
  margin-bottom: 16px;
  padding: 14px 16px;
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
  font-size: 12px;
  font-weight: 500;
}

.dashboard-granularity-select {
  width: 112px;
  min-width: 0;
}

.dashboard-chart-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
  align-items: stretch;
  gap: 22px;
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
  padding: 22px;
  border: 1px solid var(--color-border);
  border-radius: 18px;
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
  height: 330px;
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
  display: grid;
  min-width: 0;
  justify-items: center;
  gap: 20px;
}

.dashboard-model-plot {
  width: 154px;
  height: 154px;
  min-width: 0;
}

.dashboard-chart-empty {
  display: flex;
  height: 100%;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}

.dashboard-model-table-scroll {
  width: 100%;
  min-width: 0;
  max-height: 240px;
  overflow: auto;
  scrollbar-gutter: stable;
}

.dashboard-model-table-scroll:focus-visible {
  border-radius: 8px;
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

.dashboard-model-table {
  width: 100%;
  min-width: 460px;
  border-collapse: collapse;
  font-size: 12px;
}

.dashboard-model-table th {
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
  padding: 11px 10px;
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

.dashboard-model-table .dashboard-model-cost {
  color: var(--color-primary);
}

.dashboard-model-table .dashboard-standard-cost {
  color: var(--color-text-muted);
}

@media (max-width: 1279px) {
  .dashboard-chart-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .dashboard-model-layout {
    grid-template-columns: 154px minmax(0, 1fr);
    align-items: center;
  }
}

@media (max-width: 767px) {
  .dashboard-model-layout {
    grid-template-columns: minmax(0, 1fr);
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
    padding: 18px;
    border-radius: 15px;
  }

  .dashboard-trend-panel :deep(.h-48) {
    height: 230px;
    min-height: 230px;
    flex: none;
  }
}
</style>
