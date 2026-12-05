<template>
  <section class="card space-y-5 p-6" :aria-label="t('siteConcurrency.title')" :aria-busy="loading">
    <div class="flex items-center justify-between gap-4">
      <h2 class="text-lg font-semibold">{{ t('siteConcurrency.title') }}</h2>
      <Toggle v-model="draft.enabled" :label="t('siteConcurrency.enabled')" :disabled="!loaded || saving" />
    </div>
    <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('siteConcurrency.description') }}</p>
    <p v-if="loading" role="status">{{ t('siteConcurrency.loading') }}</p>
    <p v-if="loadError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('siteConcurrency.loadError') }}</p>
    <button v-if="loadError" type="button" class="btn btn-secondary" @click="load">{{ t('siteConcurrency.retry') }}</button>
    <fieldset :disabled="!loaded || saving" class="grid min-w-0 gap-5 sm:grid-cols-2">
      <div v-for="field in quantityFields" :key="field">
        <label :for="`site-concurrency-${field}`" class="input-label">{{ t(`siteConcurrency.${field}`) }}</label>
        <input :id="`site-concurrency-${field}`" v-model.number="draft[field]" :data-test="field" form="site-concurrency-independent" type="number" min="0" max="1000000000" step="1" class="input" :aria-invalid="!!errors[field]" :aria-describedby="errors[field] ? `site-concurrency-${field}-error` : undefined" />
        <p v-if="errors[field]" :id="`site-concurrency-${field}-error`" class="mt-1 text-sm text-red-600 dark:text-red-400">{{ t(errors[field]!) }}</p>
      </div>
      <div v-for="field in timeFields" :key="field">
        <label :for="`site-concurrency-${field}`" class="input-label">{{ t(`siteConcurrency.${field}`) }}</label>
        <input :id="`site-concurrency-${field}`" v-model="draft[field]" :data-test="field" form="site-concurrency-independent" type="time" class="input" :aria-invalid="!!errors[field]" :aria-describedby="errors[field] ? `site-concurrency-${field}-error` : 'site-concurrency-window-hint'" />
        <p v-if="errors[field]" :id="`site-concurrency-${field}-error`" class="mt-1 text-sm text-red-600 dark:text-red-400">{{ t(errors[field]!) }}</p>
      </div>
      <p id="site-concurrency-window-hint" class="text-sm text-gray-500 dark:text-gray-400 sm:col-span-2">{{ t('siteConcurrency.windowHint', { timezone }) }}</p>
      <div>
        <label for="site-concurrency-interval" class="input-label">{{ t('siteConcurrency.refresh_interval_seconds') }}</label>
        <input id="site-concurrency-interval" v-model.number="draft.refresh_interval_seconds" data-test="refresh_interval_seconds" form="site-concurrency-independent" type="number" min="1" max="300" step="1" class="input" :aria-invalid="!!errors.refresh_interval_seconds" :aria-describedby="errors.refresh_interval_seconds ? 'site-concurrency-interval-error' : undefined" />
        <p v-if="errors.refresh_interval_seconds" id="site-concurrency-interval-error" class="mt-1 text-sm text-red-600 dark:text-red-400">{{ t(errors.refresh_interval_seconds) }}</p>
      </div>
    </fieldset>
    <p v-if="invalid" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('siteConcurrency.validationError') }}</p>
    <p v-if="saveError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('siteConcurrency.saveError') }}</p>
    <p v-if="saved" role="status" class="text-sm text-green-600 dark:text-green-400">{{ t('siteConcurrency.saved') }}</p>
    <div class="flex flex-wrap items-center gap-3">
      <button type="button" data-test="save-concurrency" class="btn btn-primary relative" :disabled="!loaded || saving" :aria-busy="saving" @click="save">
        <span :class="{ invisible: saving }">{{ t('siteConcurrency.save') }}</span>
        <span v-if="saving" class="absolute inset-0 flex items-center justify-center">{{ t('siteConcurrency.saving') }}</span>
      </button>
      <button type="button" data-test="preview-concurrency" class="btn btn-secondary" :disabled="!loaded || invalid || saving || busy" @click="refresh">{{ t('siteConcurrency.preview') }}</button>
      <span v-if="dirty" class="text-sm text-gray-500 dark:text-gray-400">{{ t('siteConcurrency.unsaved') }}</span>
    </div>
    <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
      <h3 class="text-sm font-medium">{{ t('siteConcurrency.previewTitle') }}</h3>
      <dl class="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div v-for="field in previewFields" :key="field">
          <dt class="text-sm text-gray-500 dark:text-gray-400">{{ t(`siteConcurrency.${field}`) }}</dt>
          <dd class="mt-1 font-mono text-lg font-semibold tabular-nums">{{ preview?.[field] ?? '—' }}</dd>
        </div>
      </dl>
      <p v-if="preview" class="mt-3 text-sm text-gray-500 dark:text-gray-400">{{ t(preview.peak ? 'siteConcurrency.peak' : 'siteConcurrency.offPeak') }}</p>
      <p v-if="preview" class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('siteConcurrency.previewRange', { min: preview.peak ? draft.peak_min : draft.off_peak_min, max: preview.peak ? draft.peak_max : draft.off_peak_max }) }}</p>
      <p v-if="preview" class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('siteConcurrency.updatedAt', { time: previewTime, timezone: preview.timezone }) }}</p>
      <p v-if="previewError" role="status" class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ t('siteConcurrency.previewError') }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { getSiteConcurrencySettings, saveSiteConcurrencySettings, previewSiteConcurrency, type SiteConcurrencyConfig, type SiteConcurrencyPreview } from '@/api/siteConcurrency'
import { useVisibilityPolling } from '@/composables/useVisibilityPolling'

const props = defineProps<{ active: boolean }>()
const { t, locale } = useI18n()
const draft = reactive<SiteConcurrencyConfig>({ enabled: false, off_peak_min: 0, off_peak_max: 0, peak_min: 0, peak_max: 0, peak_start: '18:00', peak_end: '02:00', refresh_interval_seconds: 5 })
const quantityFields = ['off_peak_min', 'off_peak_max', 'peak_min', 'peak_max'] as const
const timeFields = ['peak_start', 'peak_end'] as const
const previewFields = ['base', 'actual', 'value'] as const
const loaded = ref(false)
const loading = ref(false)
const saving = ref(false)
const saved = ref(false)
const loadError = ref(false)
const saveError = ref(false)
const previewError = ref(false)
const timezone = ref('—')
const preview = ref<SiteConcurrencyPreview | null>(null)
const previewTime = computed(() => {
  if (!preview.value) return ''
  try {
    return new Intl.DateTimeFormat(locale.value, { dateStyle: 'short', timeStyle: 'medium', timeZone: preview.value.timezone }).format(new Date(preview.value.updated_at))
  } catch { return preview.value.updated_at }
})
const serialized = computed(() => JSON.stringify(draft))
const persisted = ref('')
const dirty = computed(() => loaded.value && serialized.value !== persisted.value)
const errors = computed(() => {
  const result: Partial<Record<keyof SiteConcurrencyConfig, string>> = {}
  for (const field of quantityFields) {
    if (!Number.isInteger(draft[field]) || draft[field] < 0 || draft[field] > 1_000_000_000) result[field] = 'siteConcurrency.quantityError'
  }
  for (const [min, max] of [['off_peak_min', 'off_peak_max'], ['peak_min', 'peak_max']] as const) {
    if (!result[min] && !result[max] && draft[min] > draft[max]) result[max] = 'siteConcurrency.rangeError'
  }
  for (const field of timeFields) if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(draft[field])) result[field] = 'siteConcurrency.timeError'
  if (draft.peak_start === draft.peak_end) result.peak_end = 'siteConcurrency.windowError'
  if (!Number.isInteger(draft.refresh_interval_seconds) || draft.refresh_interval_seconds < 1 || draft.refresh_interval_seconds > 300) result.refresh_interval_seconds = 'siteConcurrency.intervalError'
  return result
})
const invalid = computed(() => Object.keys(errors.value).length > 0)
let disposed = false
let controller: AbortController | undefined
let previewExpiry: ReturnType<typeof setTimeout> | undefined
function clearPreview() { clearTimeout(previewExpiry); preview.value = null; previewError.value = false }
watch(serialized, () => { saved.value = false; clearPreview() }, { flush: 'sync' })
function config(): SiteConcurrencyConfig { return { ...draft } }
function applyConfig(result: SiteConcurrencyConfig & { timezone: string }) {
  const { timezone: zone, ...settings } = result
  Object.assign(draft, settings)
  timezone.value = zone
  persisted.value = JSON.stringify(draft)
}
async function load() {
  if (loading.value || loaded.value || disposed) return
  controller = new AbortController()
  loading.value = true; loadError.value = false
  try {
    const result = await getSiteConcurrencySettings(controller.signal)
    if (disposed) return
    applyConfig(result); loaded.value = true
  } catch { if (!disposed) loadError.value = true }
  finally { if (!disposed) loading.value = false }
}
watch(() => props.active, active => { if (active) void load() }, { immediate: true })
const { refresh, busy } = useVisibilityPolling({
  active: () => props.active && loaded.value && !invalid.value && !saving.value,
  interval: () => draft.refresh_interval_seconds,
  resetKey: serialized,
  request: signal => previewSiteConcurrency({ config: config(), ...(preview.value ? { previous_base: preview.value.base, previous_at: preview.value.updated_at } : {}) }, signal),
  receive(result) {
    clearTimeout(previewExpiry)
    preview.value = result
    previewError.value = !result.available
    previewExpiry = setTimeout(() => { preview.value = null }, Math.max(15, 3 * draft.refresh_interval_seconds) * 1000)
  },
  failed() { previewError.value = true },
})
async function save() {
  if (!loaded.value || invalid.value || saving.value) return
  saving.value = true; saveError.value = false; saved.value = false
  controller = new AbortController()
  try {
    const result = await saveSiteConcurrencySettings(config(), controller.signal)
    if (disposed) return
    applyConfig(result); saved.value = true
  } catch { if (!disposed) saveError.value = true }
  finally { if (!disposed) saving.value = false }
}
onBeforeUnmount(() => { disposed = true; controller?.abort(); clearTimeout(previewExpiry) })
</script>
