<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OpsBillingReconciliationProgress } from '@/api/admin/ops'

const props = defineProps<{ progress?: OpsBillingReconciliationProgress | null }>()
const { t, locale } = useI18n()
const validCount = (value: number | undefined) => typeof value === 'number' && Number.isFinite(value) && value >= 0
const counters = computed(() => (['lag_seconds', 'scanned_total', 'recovered_total'] as const)
  .filter(key => validCount(props.progress?.[key]))
  .map(key => ({ key, value: props.progress![key] })))
const cursorTime = computed(() => {
  const value = props.progress?.cursor_created_at
  return value && Number.isFinite(Date.parse(value)) ? value : null
})
const hasCursor = computed(() => cursorTime.value || validCount(props.progress?.cursor_id) || validCount(props.progress?.batch_size))
const hasProgress = computed(() => typeof props.progress?.backlog === 'boolean' || counters.value.length > 0 || hasCursor.value)
</script>

<template>
  <div v-if="hasProgress" class="mt-3 space-y-2 text-xs text-[var(--color-text-secondary)]" data-testid="billing-progress" role="status" aria-atomic="true">
    <div class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
      <span class="font-medium">{{ t('admin.ops.monitoring.billing.progress.title') }}</span>
      <span v-if="typeof progress?.backlog === 'boolean'" :class="progress.backlog ? 'text-[var(--color-warning)]' : ''">
        {{ t(`admin.ops.monitoring.billing.progress.${progress.backlog ? 'backlog' : 'caughtUp'}`) }}
      </span>
      <span v-for="counter in counters" :key="counter.key">
        {{ t(`admin.ops.monitoring.billing.progress.${counter.key}`) }}:
        <strong class="font-mono font-medium tabular-nums text-[var(--color-text-primary)]">{{ counter.value }}</strong>
      </span>
    </div>
    <details v-if="hasCursor">
      <summary class="w-fit cursor-pointer rounded py-1 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--color-primary)]">{{ t('admin.ops.monitoring.billing.progress.cursor') }}</summary>
      <div class="mt-1 flex min-w-0 flex-wrap gap-x-4 gap-y-2">
        <time v-if="cursorTime" :datetime="cursorTime">{{ new Date(cursorTime).toLocaleString(locale) }}</time>
        <span v-if="validCount(progress?.cursor_id)">ID: <span class="font-mono tabular-nums">{{ progress?.cursor_id }}</span></span>
        <span v-if="validCount(progress?.batch_size)">{{ t('admin.ops.monitoring.billing.progress.batchSize') }}: <span class="font-mono tabular-nums">{{ progress?.batch_size }}</span></span>
      </div>
    </details>
  </div>
</template>
