<template>
  <div v-if="active && enabled" data-test="site-concurrency" class="site-concurrency">
    <span class="text-sm">{{ t('siteConcurrency.label') }}</span>
    <span class="font-mono text-xl font-semibold tabular-nums">{{ value === null ? '—' : value.toLocaleString(locale) }}</span>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getSiteConcurrency } from '@/api/siteConcurrency'
import { useVisibilityPolling } from '@/composables/useVisibilityPolling'

const props = defineProps<{ active: boolean }>()
const { t, locale } = useI18n()
const enabled = ref(false)
const disabled = ref(false)
const value = ref<number | null>(null)
const interval = ref(5)
let expiry: ReturnType<typeof setTimeout> | undefined
watch(() => props.active, () => {
  disabled.value = false
  enabled.value = false
  value.value = null
  clearTimeout(expiry)
}, { flush: 'sync' })
useVisibilityPolling({
  active: () => props.active && !disabled.value,
  interval: () => interval.value,
  request: getSiteConcurrency,
  receive(result) {
    interval.value = Math.max(1, Math.min(300, result.refresh_interval_seconds || 5))
    enabled.value = result.enabled
    disabled.value = !result.enabled
    if (!result.enabled) { value.value = null; clearTimeout(expiry); return }
    if (result.available && result.value !== null && Number.isFinite(result.value)) {
      const lease = Math.max(15, 3 * interval.value) * 1000
      const timestamp = result.updated_at ? Date.parse(result.updated_at) : Date.now()
      const remaining = lease - Math.max(0, Date.now() - (Number.isFinite(timestamp) ? timestamp : Date.now()))
      clearTimeout(expiry)
      value.value = remaining > 0 ? result.value : null
      if (remaining > 0) expiry = setTimeout(() => { value.value = null }, remaining)
    }
  },
})
onBeforeUnmount(() => clearTimeout(expiry))
</script>

<style scoped>
.site-concurrency {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 1rem;
  border: 1px solid var(--color-border);
  border-radius: 0.75rem;
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
}
</style>
