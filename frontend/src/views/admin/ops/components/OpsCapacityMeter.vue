<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  used?: number | null
  limit?: number | null
  label: string
  secondary?: boolean
}>()

const percentage = computed(() => {
  if (props.used == null || props.limit == null || !Number.isFinite(props.used) || !Number.isFinite(props.limit) || props.used < 0 || props.limit <= 0) return null
  return props.used / props.limit * 100
})
const percentageText = computed(() => {
  if (percentage.value == null) return '—'
  // Keep nonzero utilization distinguishable from an actual zero at this precision.
  const belowPrecision = percentage.value > 0 && percentage.value < 0.01
  const value = belowPrecision ? 0.01 : percentage.value
  return `${belowPrecision ? '<' : ''}${value.toLocaleString(undefined, { maximumFractionDigits: 2 })}%`
})
</script>

<template>
  <div class="ops-capacity-meter" :class="{ 'ops-capacity-meter--secondary': secondary }">
    <div
      v-if="percentage != null"
      class="ops-capacity-meter__track"
      role="meter"
      :aria-label="label"
      :aria-valuemin="0"
      :aria-valuemax="limit!"
      :aria-valuenow="Math.min(used!, limit!)"
      :aria-valuetext="`${used} / ${limit} · ${percentageText}`"
    >
      <span class="ops-capacity-meter__fill" :style="{ width: `${Math.min(percentage, 100)}%` }" />
    </div>
    <div v-else class="ops-capacity-meter__track ops-capacity-meter__track--unknown" aria-hidden="true" />
    <span class="ops-capacity-meter__value">{{ percentageText }}</span>
  </div>
</template>
