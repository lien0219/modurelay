<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ code?: string | null }>()
const { t } = useI18n()
const knownCodes = new Set([
  'settlement_failed', 'settlement_not_committed', 'database_timeout',
  'observation_unavailable', 'reconciliation_backlog', 'evidence_missing', 'manual_review_required',
])
const message = computed(() => props.code && knownCodes.has(props.code)
  ? t(`admin.ops.monitoring.billing.errorCodes.${props.code}`) : '')
</script>

<template>
  <span class="block min-w-0 break-words">
    <template v-if="message">{{ message }}<code class="mt-1 block break-all text-xs text-[var(--color-text-secondary)]">{{ code }}</code></template>
    <code v-else class="break-all">{{ code || '—' }}</code>
  </span>
</template>
