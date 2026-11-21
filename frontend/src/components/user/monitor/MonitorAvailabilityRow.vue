<template>
  <div class="monitor-availability">
    <div class="monitor-availability__label">
      {{ windowLabel }}
      <span v-if="samplesLabel" class="monitor-availability__samples">{{ samplesLabel }}</span>
    </div>
    <div class="monitor-availability__value" :style="colorStyle">
      <span
        class="monitor-availability__number"
      >
        {{ displayValue }}
      </span>
      <span v-if="value !== null && !Number.isNaN(value)" class="monitor-availability__unit">%</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { hslForPct } from '@/composables/useChannelMonitorFormat'

const props = defineProps<{
  windowLabel: string
  value: number | null
  samplesLabel?: string
}>()

const { t } = useI18n()

const displayValue = computed(() => {
  if (props.value === null || Number.isNaN(props.value)) return t('monitorCommon.latencyEmpty')
  return props.value.toFixed(2)
})

const colorStyle = computed(() => {
  const colour = hslForPct(props.value)
  return { '--monitor-availability-color': colour || 'var(--color-text-muted)' }
})
</script>

<style scoped>
.monitor-availability { display: flex; min-width: 0; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 8px 16px; margin-top: 24px; }
.monitor-availability__label { display: flex; flex-direction: column; gap: 5px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.monitor-availability__samples { color: var(--color-text-muted); }
.monitor-availability__value { display: flex; align-items: baseline; gap: 2px; color: var(--color-text-primary); }
.monitor-availability__number { font-size: 32px; font-weight: 650; font-variant-numeric: tabular-nums; letter-spacing: -.035em; line-height: 1; }
.monitor-availability__unit { font-size: 16px; font-weight: 600; }
@supports (color: color-mix(in srgb, green, black)) {
  .monitor-availability__value { color: color-mix(in srgb, var(--monitor-availability-color) 60%, var(--color-text-primary)); }
}
@media (forced-colors: active) { .monitor-availability__value { color: CanvasText; } }
</style>
