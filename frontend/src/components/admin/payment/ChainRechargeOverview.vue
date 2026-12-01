<template>
  <PaymentOverviewHeader v-model:days="days" :loading="loading" @refresh="load">
    <template #actions>
      <RouterLink to="/admin/orders?type=chain" class="btn btn-secondary shrink-0 whitespace-nowrap">{{ t('cryptoRecharge.admin.orderRecords') }}</RouterLink>
    </template>
  </PaymentOverviewHeader>
  <slot name="navigation" />

  <p v-if="error" class="text-sm text-[var(--color-danger)]" role="alert">{{ t('cryptoRecharge.admin.dashboardError') }}</p>
  <div v-else-if="loading" class="flex items-center justify-center py-12">
    <LoadingSpinner />
  </div>
  <template v-else-if="stats">
    <div class="grid min-w-0 grid-cols-2 gap-4 lg:grid-cols-4">
      <div v-for="metric in metrics" :key="metric.label" class="card min-w-0 p-3 sm:p-4">
        <div class="flex min-w-0 flex-col items-start gap-3 sm:flex-row sm:items-center">
          <span class="shrink-0 rounded-lg p-2" :class="metric.tone" aria-hidden="true">
            <Icon :name="metric.icon" size="md" :stroke-width="2" />
          </span>
          <div class="min-w-0 max-w-full">
            <p class="text-xs font-medium text-[var(--color-text-secondary)]">{{ metric.label }}</p>
            <p class="text-lg font-bold tabular-nums [overflow-wrap:anywhere] sm:text-xl">{{ metric.value }}</p>
            <p v-if="'count' in metric" class="text-xs text-[var(--color-text-secondary)]">
              {{ t('cryptoRecharge.admin.settledCount', { count: metric.count }) }}
            </p>
          </div>
        </div>
      </div>
    </div>
    <section class="card min-w-0 p-4" aria-labelledby="chain-daily-heading">
      <h2 id="chain-daily-heading" class="mb-4 text-sm font-semibold">{{ t('cryptoRecharge.admin.dailySettlements') }}</h2>
      <div class="h-64">
        <Line v-if="stats.daily.length" :data="chartData" :options="chartOptions" :plugins="glassPlugins" :aria-label="t('cryptoRecharge.admin.dailySettlements')" />
        <p v-else class="flex h-full items-center justify-center text-sm text-[var(--color-text-secondary)]">{{ t('payment.admin.noData') }}</p>
      </div>
      <details v-if="paidDays.length" class="mt-3">
        <summary class="cursor-pointer text-sm font-medium">{{ t('cryptoRecharge.admin.dailyBreakdown') }}</summary>
        <dl class="mt-3 grid gap-2">
          <div v-for="day in paidDays" :key="day.date" class="flex flex-wrap items-baseline justify-between gap-2 border-b border-[var(--color-border-subtle)] pb-1 text-sm">
            <dt>{{ day.date }}</dt>
            <dd class="min-w-0 tabular-nums [overflow-wrap:anywhere]">{{ day.received_usdt }} USDT · {{ t('cryptoRecharge.admin.settledCount', { count: day.orders }) }}</dd>
          </div>
        </dl>
      </details>
    </section>
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <section class="card min-w-0 p-4" aria-labelledby="chain-network-heading">
        <h2 id="chain-network-heading" class="mb-4 text-sm font-semibold">{{ t('cryptoRecharge.admin.networkBreakdown') }}</h2>
        <p v-if="!networkRows.length" class="flex h-32 items-center justify-center text-sm text-[var(--color-text-secondary)]">{{ t('payment.admin.noData') }}</p>
        <ul v-else class="space-y-3" role="list">
          <li v-for="item in networkRows" :key="item.network" class="space-y-2">
            <div class="flex items-start justify-between gap-3 text-sm">
              <p class="flex min-w-0 items-baseline gap-2 text-[var(--color-text-secondary)]">
                <span class="inline-block h-2.5 w-2.5 shrink-0 rounded-full bg-[var(--color-primary)]" aria-hidden="true" />
                <span class="min-w-0 [overflow-wrap:anywhere]">{{ chainNetworkLabel(item.network) }}</span>
              </p>
              <p class="min-w-0 text-right tabular-nums [overflow-wrap:anywhere]">
                <span class="font-medium">{{ item.received_usdt }} USDT</span>
                <span class="block text-xs text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.admin.settledCount', { count: item.orders }) }}</span>
              </p>
            </div>
            <div class="h-2.5 overflow-hidden rounded-full bg-[var(--color-surface-soft)]" aria-hidden="true">
              <div class="h-full rounded-full bg-[var(--color-primary)]" :style="{ width: item.width }" />
            </div>
          </li>
        </ul>
      </section>
      <section class="card min-w-0 p-4" aria-labelledby="chain-users-heading">
        <h2 id="chain-users-heading" class="mb-4 text-sm font-semibold">{{ t('cryptoRecharge.admin.topAccounts') }}</h2>
        <p v-if="!stats.top_users.length" class="flex h-32 items-center justify-center text-sm text-[var(--color-text-secondary)]">{{ t('payment.admin.noData') }}</p>
        <ol v-else class="space-y-2" role="list">
          <li v-for="(item, index) in stats.top_users" :key="item.user_id" class="flex min-w-0 items-center justify-between gap-3 rounded-lg px-3 py-2 text-sm hover:bg-[var(--color-surface-soft)]">
            <div class="flex min-w-0 items-center gap-3">
              <span class="grid h-6 w-6 shrink-0 place-items-center rounded-full text-xs font-semibold tabular-nums"
                :class="index === 0 ? 'bg-[var(--color-primary-soft)] text-[var(--color-primary)]' : 'bg-[var(--color-surface-soft)] text-[var(--color-text-secondary)]'" aria-hidden="true">{{ index + 1 }}</span>
              <span class="min-w-0 [overflow-wrap:anywhere]">{{ item.email || `#${item.user_id}` }}</span>
            </div>
            <span class="min-w-0 text-right font-medium tabular-nums [overflow-wrap:anywhere]">{{ formatChainMoney(item.credited_usd, locale, 'USD') }}</span>
          </li>
        </ol>
      </section>
    </div>
  </template>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler, type ChartData, type ChartOptions } from 'chart.js'
import { Line } from 'vue-chartjs'
import { chainRechargeAdminAPI, type ChainDashboard } from '@/api/admin/chainRecharge'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import PaymentOverviewHeader from './PaymentOverviewHeader.vue'
import { chainNetworkLabel, formatChainMoney } from '@/components/payment/chainRechargeDisplay'
import { useGlassChart } from '@/composables/useGlassChart'
import { getChartJsAnimation } from '@/utils/chartAnimation'
import { getChartSeriesStyle, useChartPalette, useChartThemeColors, withChartAlpha } from '@/utils/chartColors'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)
const { t, locale } = useI18n()
const { glassPlugins } = useGlassChart()
const palette = useChartPalette()
const colors = useChartThemeColors()
const days = ref(30), loading = ref(true), error = ref(false)
const stats = ref<ChainDashboard | null>(null)
const paidDays = computed(() => stats.value?.daily.filter(day => day.orders) ?? [])
let request: AbortController | undefined

const metrics = computed(() => {
  const report = stats.value
  if (!report) return []
  return [
    { label: t('cryptoRecharge.admin.todayReceived'), value: `${report.today.received_usdt} USDT`, count: report.today.orders,
      icon: 'dollar', tone: 'bg-[var(--color-success-soft)] text-[var(--color-success)]' },
    { label: t('cryptoRecharge.admin.receivedUSDT'), value: `${report.period.received_usdt} USDT`, count: report.period.orders,
      icon: 'creditCard', tone: 'bg-[var(--color-primary-soft)] text-[var(--color-primary)]' },
    { label: t('cryptoRecharge.admin.netUSDT'), value: `${report.period.merchant_net_usdt} USDT`,
      icon: 'chart', tone: 'bg-[var(--color-info-soft)] text-[var(--color-info)]' },
    { label: t('cryptoRecharge.admin.creditedUSD'), value: formatChainMoney(report.period.credited_usd, locale.value, 'USD'),
      icon: 'checkCircle', tone: 'bg-[var(--color-accent-soft)] text-[var(--color-accent)]' },
  ] as const
})
const networkRows = computed(() => {
  const items = stats.value?.networks ?? []
  // Only the bar's relative width uses numbers; the visible amount stays exact.
  const amounts = items.map(({ received_usdt }) => Math.max(0, Number(received_usdt) || 0))
  const max = Math.max(0, ...amounts)
  return items.map((item, index) => ({ ...item, width: max > 0 ? `${100 * (amounts[index] / max)}%` : '0%' }))
})
const chartData = computed<ChartData<'line'>>(() => {
  const series = stats.value?.daily ?? []
  return { labels: series.map(day => day.date), datasets: [{
    label: t('cryptoRecharge.admin.receivedUSDT'), data: series.map(day => Number(day.received_usdt)),
    borderColor: palette.value[0], backgroundColor: withChartAlpha(palette.value[0], 0.12), fill: true, tension: 0.25,
    ...getChartSeriesStyle(0), borderWidth: 2.5, pointRadius: 3, pointHoverRadius: 5,
  }, {
    label: t('payment.admin.orderCount'), data: series.map(day => day.orders), borderColor: palette.value[1],
    ...getChartSeriesStyle(1), borderDash: [5, 4], yAxisID: 'orders', tension: 0.25, borderWidth: 2.5, pointRadius: 3, pointHoverRadius: 5,
  }] }
})
const chartOptions = computed<ChartOptions<'line'>>(() => ({
  responsive: true, maintainAspectRatio: false, animation: getChartJsAnimation(),
  interaction: { mode: 'index', intersect: false },
  scales: {
    x: { ticks: { color: colors.value.text, maxRotation: 0, autoSkip: true, maxTicksLimit: 6, autoSkipPadding: 10 }, grid: { display: false } },
    y: { min: 0, ticks: { color: colors.value.text }, grid: { color: colors.value.grid }, title: { display: true, text: 'USDT', color: colors.value.text } },
    orders: { min: 0, position: 'right', ticks: { color: colors.value.text, precision: 0 }, grid: { drawOnChartArea: false },
      title: { display: true, text: t('payment.admin.orderCount'), color: colors.value.text } },
  },
  plugins: { legend: { labels: { color: colors.value.text, usePointStyle: true } } },
}))

async function load() {
  request?.abort()
  const current = new AbortController()
  request = current
  loading.value = true
  error.value = false
  try {
    const result = await chainRechargeAdminAPI.dashboard(days.value, current.signal)
    if (!current.signal.aborted) stats.value = result
  } catch { if (!current.signal.aborted) error.value = true }
  finally { if (request === current) loading.value = false }
}
watch(days, load)
onMounted(load)
onBeforeUnmount(() => request?.abort())
</script>
