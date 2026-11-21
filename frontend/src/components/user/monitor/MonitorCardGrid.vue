<template>
  <section class="monitor-directory" :aria-label="t('channelStatus.monitoredChannels')" :aria-busy="loading">
    <header class="monitor-directory__heading">
      <h2>{{ t('channelStatus.monitoredChannels') }}<span v-if="items.length">{{ items.length }}</span></h2>
      <div class="monitor-directory__legend">
        <span><i class="is-operational" aria-hidden="true" />{{ t('monitorCommon.status.operational') }}</span>
        <span><i class="is-degraded" aria-hidden="true" />{{ t('monitorCommon.status.degraded') }}</span>
        <span><i class="is-failed" aria-hidden="true" />{{ t('monitorCommon.status.failed') }}</span>
        <span><i class="is-empty" aria-hidden="true" />{{ t('channelStatus.summary.pending') }}</span>
      </div>
    </header>
    <div
      v-if="loading && items.length === 0"
      class="monitor-grid"
      aria-hidden="true"
    >
      <div
        v-for="i in 4"
        :key="i"
        class="monitor-grid__skeleton animate-pulse"
      >
        <div class="flex items-start gap-3">
          <div class="w-9 h-9 rounded-xl bg-gray-200 dark:bg-dark-700"></div>
          <div class="flex-1 space-y-2">
            <div class="h-4 w-2/3 rounded bg-gray-200 dark:bg-dark-700"></div>
            <div class="h-3 w-1/2 rounded bg-gray-200 dark:bg-dark-700"></div>
          </div>
          <div class="h-6 w-16 rounded-full bg-gray-200 dark:bg-dark-700"></div>
        </div>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <div class="h-16 rounded-xl bg-gray-100 dark:bg-dark-900/40"></div>
          <div class="h-16 rounded-xl bg-gray-100 dark:bg-dark-900/40"></div>
        </div>
        <div class="mt-6 h-5 w-full rounded bg-gray-100 dark:bg-dark-900/40"></div>
      </div>
    </div>

    <EmptyState
      v-else-if="items.length === 0"
      :title="t('channelStatus.empty.title')"
      :description="t('channelStatus.empty.description')"
    />

    <div
      v-else
      class="monitor-grid"
      :class="{ 'monitor-grid--single': items.length === 1 }"
    >
      <MonitorCard
        v-for="item in items"
        :key="item.id"
        :item="item"
        :window="window"
        :availability-value="resolveAvailability(item)"
        :countdown-seconds="countdownSeconds"
        @click="emit('cardClick', item)"
      />
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { UserMonitorView, UserMonitorDetail } from '@/api/channelMonitor'
import EmptyState from '@/components/common/EmptyState.vue'
import MonitorCard from './MonitorCard.vue'

const props = defineProps<{
  items: UserMonitorView[]
  window: '7d' | '15d' | '30d'
  countdownSeconds: number
  loading: boolean
  detailCache: Record<number, UserMonitorDetail>
}>()

const emit = defineEmits<{
  (e: 'cardClick', item: UserMonitorView): void
}>()

const { t } = useI18n()

function resolveAvailability(item: UserMonitorView): number | null {
  if (props.window === '7d') {
    return item.availability_7d ?? null
  }
  const detail = props.detailCache[item.id]
  if (!detail) return null
  const primary = detail.models.find(m => m.model === item.primary_model)
  if (!primary) return null
  return props.window === '15d' ? primary.availability_15d ?? null : primary.availability_30d ?? null
}
</script>

<style scoped>
.monitor-directory { min-width: 0; }
.monitor-directory__heading { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; margin-bottom: 14px; }
.monitor-directory__heading h2 { display: flex; align-items: center; gap: 9px; margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 600; }
.monitor-directory__heading h2 > span { min-width: 24px; padding: 1px 7px; border-radius: 6px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 12px; font-variant-numeric: tabular-nums; text-align: center; }
.monitor-directory__legend { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; }
.monitor-directory__legend > span { display: inline-flex; align-items: center; gap: 5px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.monitor-directory__legend i { display: inline-block; width: 5px; height: 12px; border-radius: 2px; background: var(--color-success); }
.monitor-directory__legend i.is-degraded { height: 9px; background: var(--color-warning); }
.monitor-directory__legend i.is-failed { height: 6px; background: var(--color-danger); }
.monitor-directory__legend i.is-empty { height: 3px; background: var(--color-text-disabled); }
.monitor-grid { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr); gap: 20px; }
.monitor-grid--single { max-width: 800px; }
.monitor-grid__skeleton { min-width: 0; min-height: 338px; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); }
@media (min-width: 768px) { .monitor-grid { grid-template-columns: repeat(auto-fit, minmax(340px, 1fr)); } }
@media (prefers-reduced-motion: reduce) { .monitor-grid__skeleton { animation: none; } }
@media (forced-colors: active) { .monitor-directory__legend i { forced-color-adjust: none; } }
</style>
