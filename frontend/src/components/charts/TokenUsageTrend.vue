<template>
  <div class="card flex h-full min-h-0 flex-col p-4">
    <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">
      {{ t('admin.dashboard.tokenUsageTrend') }}
    </h3>
    <div data-testid="token-trend-content" class="h-48 min-h-[12rem] min-w-0 flex-1">
      <div v-if="loading" class="flex h-full items-center justify-center">
        <LoadingSpinner />
      </div>
      <Line v-else-if="trendData.length > 0 && chartData" :data="chartData" :options="lineOptions" :plugins="glassPlugins" />
      <div v-else class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400">
        <slot name="empty">{{ t('admin.dashboard.noDataAvailable') }}</slot>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGlassChart } from '@/composables/useGlassChart'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
} from 'chart.js'
import { Line } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import type { TrendDataPoint } from '@/types'
import { getChartJsAnimation } from '@/utils/chartAnimation'
import {
  getChartSeriesStyle,
  useChartPalette,
  useChartThemeColors,
  withChartAlpha
} from '@/utils/chartColors'

ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler
)

const { t } = useI18n()
const { glassPlugins } = useGlassChart()

const props = defineProps<{
  trendData: TrendDataPoint[]
  loading?: boolean
}>()

const themeColors = useChartThemeColors()
const chartPalette = useChartPalette()
const chartColors = computed(() => ({
  text: themeColors.value.text,
  grid: themeColors.value.grid,
  input: chartPalette.value[0],
  output: chartPalette.value[1],
  cacheCreation: chartPalette.value[2],
  cacheRead: chartPalette.value[3],
  cacheHitRate: chartPalette.value[9]
}))

const chartData = computed(() => {
  if (!props.trendData?.length) return null

  return {
    labels: props.trendData.map((d) => d.date),
    datasets: [
      {
        label: 'Input',
        data: props.trendData.map((d) => d.input_tokens),
        borderColor: chartColors.value.input,
        backgroundColor: withChartAlpha(chartColors.value.input, 0.12),
        fill: true,
        tension: 0.3,
        ...getChartSeriesStyle(0),
        pointRadius: 2.5,
        borderWidth: 2.5
      },
      {
        label: 'Output',
        data: props.trendData.map((d) => d.output_tokens),
        borderColor: chartColors.value.output,
        backgroundColor: withChartAlpha(chartColors.value.output, 0.12),
        fill: true,
        tension: 0.3,
        ...getChartSeriesStyle(1),
        pointRadius: 2.5,
        borderWidth: 2.5
      },
      {
        label: 'Cache Creation',
        data: props.trendData.map((d) => d.cache_creation_tokens),
        borderColor: chartColors.value.cacheCreation,
        backgroundColor: withChartAlpha(chartColors.value.cacheCreation, 0.12),
        fill: false,
        tension: 0.3,
        ...getChartSeriesStyle(2),
        pointRadius: 2.5,
        borderWidth: 2.5
      },
      {
        label: 'Cache Read',
        data: props.trendData.map((d) => d.cache_read_tokens),
        borderColor: chartColors.value.cacheRead,
        backgroundColor: withChartAlpha(chartColors.value.cacheRead, 0.12),
        fill: false,
        tension: 0.3,
        ...getChartSeriesStyle(3),
        pointRadius: 2.5,
        borderWidth: 2.5
      },
      {
        label: 'Cache Hit Rate',
        data: props.trendData.map((d) => {
          const totalPromptTokens = d.input_tokens + d.cache_read_tokens + d.cache_creation_tokens
          return totalPromptTokens > 0 ? (d.cache_read_tokens / totalPromptTokens) * 100 : 0
        }),
        borderColor: chartColors.value.cacheHitRate,
        backgroundColor: withChartAlpha(chartColors.value.cacheHitRate, 0.12),
        fill: false,
        tension: 0.3,
        ...getChartSeriesStyle(4),
        pointRadius: 2.5,
        borderWidth: 2.5,
        yAxisID: 'yPercent'
      }
    ]
  }
})

const lineOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: getChartJsAnimation(),
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      position: 'top' as const,
      labels: {
        color: chartColors.value.text,
        usePointStyle: true,
        padding: 15,
        font: {
          size: 11
        }
      }
    },
    tooltip: {
      callbacks: {
        label: (context: any) => {
          if (context.dataset.yAxisID === 'yPercent') {
            return `${context.dataset.label}: ${context.raw.toFixed(1)}%`
          }
          return `${context.dataset.label}: ${formatTokens(context.raw)}`
        },
        footer: (tooltipItems: any) => {
          const dataIndex = tooltipItems[0]?.dataIndex
          if (dataIndex !== undefined && props.trendData[dataIndex]) {
            const data = props.trendData[dataIndex]
            return `Actual: $${formatCost(data.actual_cost)} | Standard: $${formatCost(data.cost)}`
          }
          return ''
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.value.grid,
        drawBorder: false
      },
      ticks: {
        color: chartColors.value.text,
        maxRotation: 0,
        autoSkip: true,
        maxTicksLimit: 6,
        autoSkipPadding: 10,
        font: {
          size: 10
        }
      }
    },
    y: {
      grid: {
        color: chartColors.value.grid,
        drawBorder: false
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 10
        },
        callback: (value: string | number) => formatTokens(Number(value))
      }
    },
    yPercent: {
      position: 'right' as const,
      min: 0,
      max: 100,
      grid: {
        drawOnChartArea: false
      },
      ticks: {
        color: chartColors.value.cacheHitRate,
        font: {
          size: 10
        },
        callback: (value: string | number) => `${value}%`
      }
    }
  }
}))

const formatTokens = (value: number): string => {
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const formatCost = (value: number): string => {
  if (value >= 1000) {
    return (value / 1000).toFixed(2) + 'K'
  } else if (value >= 1) {
    return value.toFixed(2)
  } else if (value >= 0.01) {
    return value.toFixed(3)
  }
  return value.toFixed(4)
}
</script>
