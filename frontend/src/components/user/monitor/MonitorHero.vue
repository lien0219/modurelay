<template>
  <section class="monitor-overview" :aria-label="t('channelStatus.overview')">
    <div class="monitor-overview__main">
      <div class="monitor-overview__status" :class="'is-' + tone">
        <span class="monitor-overview__icon" aria-hidden="true">
          <Icon :name="tone === 'success' ? 'checkCircle' : tone === 'warning' ? 'exclamationTriangle' : 'clock'" size="lg" />
        </span>
        <div class="min-w-0">
          <p class="monitor-overview__eyebrow">{{ t('channelStatus.overview') }}</p>
          <h2 class="monitor-overview__title" role="status" aria-atomic="true">{{ overallLabel }}</h2>
        </div>
      </div>
      <dl class="monitor-overview__summary" data-testid="monitor-summary">
        <div v-for="stat in stats" :key="stat.key" class="monitor-overview__stat">
          <dt><span v-if="stat.tone" class="monitor-overview__dot" :class="'is-' + stat.tone" aria-hidden="true" />{{ stat.label }}</dt>
          <dd>{{ loading && summary.total === 0 ? '—' : stat.value }}</dd>
        </div>
      </dl>
    </div>

    <div class="monitor-overview__controls">
      <div class="monitor-overview__range">
        <span class="monitor-overview__range-label">{{ t('channelStatus.timeRange') }}</span>
        <div class="monitor-overview__windows" role="group" :aria-label="t('channelStatus.timeRange')">
          <button
            v-for="opt in windowOptions"
            :key="opt.value"
            type="button"
            :aria-pressed="window === opt.value"
            :class="{ 'is-active': window === opt.value }"
            @click="emit('update:window', opt.value)"
          >{{ opt.label }}</button>
        </div>
      </div>

      <div class="monitor-overview__actions">
        <button
          type="button"
          class="btn btn-secondary monitor-overview__refresh"
          :disabled="loading"
          :title="t('common.refresh')"
          :aria-label="t('common.refresh')"
          @click="emit('refresh')"
        >
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
          {{ t('common.refresh') }}
        </button>
        <AutoRefreshButton
          v-if="autoRefresh"
          class="monitor-overview__auto-refresh"
          :enabled="autoRefresh.enabled.value"
          :interval-seconds="autoRefresh.intervalSeconds.value"
          :countdown="autoRefresh.countdown.value"
          :intervals="autoRefresh.intervals"
          @update:enabled="autoRefresh.setEnabled"
          @update:interval="autoRefresh.setInterval"
        />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import AutoRefreshButton from '@/components/common/AutoRefreshButton.vue'
export type MonitorWindow = '7d' | '15d' | '30d'
export type OverallStatus = 'operational' | 'degraded'

const props = defineProps<{
  overallStatus: OverallStatus
  intervalSeconds: number
  window: MonitorWindow
  loading: boolean
  summary: { total: number; operational: number; attention: number; pending: number }
  autoRefresh?: {
    enabled: { value: boolean }
    intervalSeconds: { value: number }
    countdown: { value: number }
    intervals: readonly number[]
    setEnabled: (v: boolean) => void
    setInterval: (v: number) => void
  }
}>()

const emit = defineEmits<{
  (e: 'update:window', value: MonitorWindow): void
  (e: 'refresh'): void
}>()
const { t } = useI18n()

const windowOptions = computed<{ value: MonitorWindow; label: string }[]>(() => [
  { value: '7d', label: t('channelStatus.windowTab.7d') },
  { value: '15d', label: t('channelStatus.windowTab.15d') },
  { value: '30d', label: t('channelStatus.windowTab.30d') },
])
const stats = computed(() => [
  { key: 'total', label: t('channelStatus.summary.total'), value: props.summary.total, tone: '' },
  { key: 'operational', label: t('channelStatus.summary.operational'), value: props.summary.operational, tone: 'success' },
  { key: 'attention', label: t('channelStatus.summary.attention'), value: props.summary.attention, tone: 'warning' },
  { key: 'pending', label: t('channelStatus.summary.pending'), value: props.summary.pending, tone: 'neutral' },
])
const tone = computed(() => {
  if (!props.summary.total || (!props.summary.attention && props.summary.pending)) return 'neutral'
  return props.overallStatus === 'operational' ? 'success' : 'warning'
})
const overallLabel = computed(() => {
  if (!props.summary.total) return t(props.loading ? 'common.loading' : 'channelStatus.empty.title')
  if (!props.summary.attention && props.summary.pending) return t('channelStatus.overall.pending')
  return t('channelStatus.overall.' + props.overallStatus)
})
</script>

<style scoped>
.monitor-overview {
  position: relative;
  z-index: 2;
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--glass-fallback-strong);
  box-shadow: var(--shadow-xs);
}
.monitor-overview__main { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 24px 32px; padding: 22px 24px; }
.monitor-overview__status { display: flex; min-width: 0; align-items: center; gap: 14px; }
.monitor-overview__icon { display: grid; width: 46px; height: 46px; flex: none; place-items: center; border-radius: 14px; color: var(--color-text-muted); background: var(--color-surface-soft); }
.is-success .monitor-overview__icon { color: var(--color-success); background: var(--color-success-soft); }
.is-warning .monitor-overview__icon { color: var(--color-warning); background: var(--color-warning-soft); }
.monitor-overview__eyebrow { margin: 0 0 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.monitor-overview__title { margin: 0; color: var(--color-text-primary); font-size: 18px; font-weight: 650; line-height: 1.5; overflow-wrap: anywhere; }
.monitor-overview__summary { display: grid; grid-template-columns: repeat(4, minmax(64px, 1fr)); gap: 16px 32px; margin: 0; }
.monitor-overview__stat { min-width: 0; }
.monitor-overview__stat dt { display: flex; align-items: center; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.monitor-overview__stat dd { margin: 5px 0 0; color: var(--color-text-primary); font-size: 24px; font-weight: 650; font-variant-numeric: tabular-nums; line-height: 1.2; }
.monitor-overview__dot { width: 6px; height: 6px; flex: none; border-radius: 50%; background: var(--color-text-muted); }
.monitor-overview__dot.is-success { background: var(--color-success); }
.monitor-overview__dot.is-warning { background: var(--color-warning); }
.monitor-overview__controls { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; padding: 12px 24px; border-top: 1px solid var(--color-border-subtle); }
.monitor-overview__range, .monitor-overview__actions { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 10px; }
.monitor-overview__range-label { color: var(--color-text-secondary); font-size: 12px; }
.monitor-overview__windows { display: flex; gap: 3px; padding: 3px; border-radius: 10px; background: var(--color-surface-soft); }
.monitor-overview__windows button { min-height: 32px; padding: 4px 14px; border: 0; border-radius: 7px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.5; transition: color var(--motion-fast) var(--ease-standard), background-color var(--motion-fast) var(--ease-standard), box-shadow var(--motion-fast) var(--ease-standard); }
.monitor-overview__windows button:hover { color: var(--color-text-primary); }
.monitor-overview__windows button.is-active { color: var(--color-primary); background: var(--color-surface-raised); box-shadow: var(--shadow-xs); font-weight: 600; }
.monitor-overview__windows button:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.monitor-overview__refresh { min-height: 36px; font-size: 12px; }
.monitor-overview__auto-refresh :deep(button) { min-height: 36px; font-variant-numeric: tabular-nums; }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .monitor-overview { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(var(--glass-blur)); backdrop-filter: blur(var(--glass-blur)); }
}
@media (max-width: 767px) {
  .monitor-overview__main { padding: 20px; gap: 20px; }
  .monitor-overview__summary { width: 100%; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
  .monitor-overview__controls { padding: 12px 20px; }
}
@media (max-width: 479px) {
  .monitor-overview__main { padding: 16px; }
  .monitor-overview__title { font-size: 16px; }
  .monitor-overview__summary { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 20px; }
  .monitor-overview__stat dd { font-size: 22px; }
  .monitor-overview__controls { padding: 12px 16px; }
  .monitor-overview__range { width: 100%; justify-content: space-between; }
  .monitor-overview__actions { width: 100%; }
  .monitor-overview__refresh, .monitor-overview__auto-refresh :deep(button), .monitor-overview__windows button { min-height: 40px; }
}
@media (prefers-reduced-motion: reduce) { .monitor-overview :deep(*) { animation: none; transition: none; } }
@media (prefers-reduced-transparency: reduce) { .monitor-overview { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; } }
@media (forced-colors: active) {
  .monitor-overview { border-color: CanvasText; -webkit-backdrop-filter: none; backdrop-filter: none; }
  .monitor-overview__windows button.is-active { outline: 2px solid Highlight; outline-offset: -2px; }
}
</style>
