<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsBillingHealth, type OpsBillingUnknownReason } from '@/api/admin/ops'
import Icon from '@/components/icons/Icon.vue'
import BillingReconciliationProgress from './BillingReconciliationProgress.vue'
import BillingErrorCode from './BillingErrorCode.vue'
import './ops-monitoring.css'
const props = defineProps<{ refreshToken?: number }>()
const { t, locale } = useI18n()
const data = ref<OpsBillingHealth | null>(null)
const loading = ref(false)
const error = ref(false)
const pendingRecheck = ref<number | null>(null)
const notes = ref<Record<number, string>>({})
const gapNotes = ref<Record<string, string>>({})
const pendingAcknowledgment = ref<string | null>(null)
const readClock = () => ({ wall: Date.now(), monotonic: performance.now() })
const clock = ref(readClock())
let receivedAt = readClock()
let requestDuration = 0
let serverTime = Number.NaN
let clockTimer: ReturnType<typeof setInterval> | undefined
function updateClock() { clock.value = readClock() }
function groupStatus(state: string | undefined, checkedAt: string | null | undefined, reason?: OpsBillingUnknownReason) {
  if (state !== 'Available') return { state: 'Unknown', reason: reason ?? 'not_started' }
  const checked = Date.parse(checkedAt ?? '')
  if (!Number.isFinite(checked) || !Number.isFinite(serverTime)) return { state: 'Unknown', reason: 'not_started' }
  if (checked > serverTime + 5000) return { state: 'Unknown', reason: 'clock_skew' }
  // Server timestamps avoid client-clock skew. Elapsed wall and monotonic time
  // cover sleeping tabs and backwards clock changes; transport time is bounded
  // conservatively by the request's full duration.
  const elapsed = Math.max(0, clock.value.wall - receivedAt.wall, clock.value.monotonic - receivedAt.monotonic)
  const seconds = data.value?.stale_after_seconds
  const ttl = typeof seconds === 'number' && Number.isFinite(seconds) && seconds > 0 ? Math.min(seconds, 180) * 1000 : 180_000
  if (Math.max(0, serverTime - checked) + elapsed + requestDuration >= ttl) return { state: 'Unknown', reason: 'stale' }
  return { state: 'Available', reason: '' }
}
const reconciliationStatus = computed(() => groupStatus(data.value?.state, data.value?.checked_at, data.value?.state_reason))
const operationalStatus = computed(() => groupStatus(data.value?.operational_state, data.value?.operational_checked_at, data.value?.operational_state_reason))
function formatTimestamp(value: string) {
  return Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString(locale.value) : t('admin.ops.monitoring.states.Unknown')
}
const reconciliationCounters = computed(() => [
  { label: t('admin.ops.monitoring.billing.missingUsage'), value: reconciliationStatus.value.state === 'Available' ? data.value?.missing_usage_logs : null },
  { label: t('admin.ops.monitoring.billing.mismatches'), value: reconciliationStatus.value.state === 'Available' ? data.value?.amount_mismatches : null }
])
const operationCounters = computed(() => (['failed_settlements', 'compensation_backlog', 'ledger_mismatches'] as const).map(key => ({
  label: t(`admin.ops.monitoring.metrics.billing_${key}`),
  value: operationalStatus.value.state === 'Available' ? data.value?.[key] : null
})))
async function acknowledgeGap(instanceId: string) {
  const note = gapNotes.value[instanceId]?.trim()
  if (!note || pendingAcknowledgment.value != null) return
  pendingAcknowledgment.value = instanceId
  error.value = false
  try { await opsAPI.acknowledgeBillingRecordingGap(instanceId, note); await load() }
  catch { error.value = true }
  finally { pendingAcknowledgment.value = null }
}
async function recheck(id: number) {
  const note = notes.value[id]?.trim()
  if (!note || pendingRecheck.value != null) return
  pendingRecheck.value = id
  error.value = false
  try { await opsAPI.recheckBillingOperation(id, note); await load() }
  catch { error.value = true }
  finally { pendingRecheck.value = null }
}
let controller: AbortController | null = null
async function load() {
  controller?.abort()
  const active = new AbortController()
  const startedAt = readClock()
  controller = active
  loading.value = true
  error.value = false
  try {
    const response = await opsAPI.getBillingHealth({ signal: active.signal })
    if (!active.signal.aborted) {
      receivedAt = readClock()
      requestDuration = Math.max(0, receivedAt.wall - startedAt.wall, receivedAt.monotonic - startedAt.monotonic)
      serverTime = response.server_time == null ? receivedAt.wall : Date.parse(response.server_time)
      data.value = response
      updateClock()
    }
  }
  catch { if (!active.signal.aborted) { data.value = null; error.value = true } }
  finally { if (!active.signal.aborted) loading.value = false }
}
function resume() {
  updateClock()
  if (document.visibilityState !== 'hidden') void load()
}
watch(() => props.refreshToken, () => { void load() })
onMounted(() => {
  clockTimer = setInterval(updateClock, 1000)
  document.addEventListener('visibilitychange', resume)
  void load()
})
onBeforeUnmount(() => {
  controller?.abort()
  clearInterval(clockTimer)
  document.removeEventListener('visibilitychange', resume)
})
</script>
<template>
  <section class="ops-monitor-subsection ops-billing" aria-labelledby="billing-monitor-title">
    <div class="ops-monitor-row">
      <div class="ops-monitor-heading">
        <span class="ops-monitor-icon" aria-hidden="true"><Icon name="shield" size="md" /></span>
        <h3 id="billing-monitor-title" class="ops-monitor-title">{{ t('admin.ops.monitoring.billing.title') }}</h3>
      </div>
      <button class="btn btn-sm btn-secondary" :disabled="loading" @click="load"><Icon name="refresh" size="sm" aria-hidden="true" />{{ t('common.refresh') }}</button>
    </div>
    <p class="ops-monitor-description ops-monitor-section-description">{{ t('admin.ops.monitoring.billing.description') }}</p>
    <p class="ops-monitor-status" role="status" aria-atomic="true"><span class="ops-monitor-meta">{{ t('admin.ops.monitoring.billing.integrity') }}</span><span class="ops-monitor-state" :data-state="loading ? 'Unknown' : reconciliationStatus.state">{{ loading ? t('common.loading') : t(`admin.ops.monitoring.states.${reconciliationStatus.state}`) }}</span><time v-if="data?.checked_at" :datetime="data.checked_at" class="ops-monitor-meta">{{ formatTimestamp(data.checked_at) }}</time><span v-if="!loading && data && reconciliationStatus.reason" class="ops-monitor-meta">{{ t(`admin.ops.monitoring.billing.reasons.${reconciliationStatus.reason}`) }}</span></p>
    <div v-if="data" class="ops-billing-coverage" data-testid="billing-coverage">
      <span><span class="ops-monitor-meta">{{ t('admin.ops.monitoring.billing.scanWindow') }}</span> <template v-if="data.window_start && data.window_end"><time :datetime="data.window_start">{{ formatTimestamp(data.window_start) }}</time> – <time :datetime="data.window_end">{{ formatTimestamp(data.window_end) }}</time></template><template v-else>{{ t('admin.ops.monitoring.states.Unknown') }}</template></span>
      <span><span class="ops-monitor-meta">{{ t('admin.ops.monitoring.billing.incrementalScanned') }}</span> <strong>{{ data.scanned ?? t('admin.ops.monitoring.states.Unknown') }}</strong></span>
    </div>
    <BillingReconciliationProgress :progress="data" />
    <p class="ops-monitor-description mt-2">{{ t('admin.ops.monitoring.billing.coverageHint') }}</p>
    <p v-if="error" role="alert" class="mt-2 text-sm text-[var(--color-danger)]">{{ t('admin.ops.monitoring.queryFailed') }}</p>
    <dl class="ops-billing-counters"><div v-for="counter in reconciliationCounters" :key="counter.label" class="ops-billing-counter" :data-quality="counter.value == null ? 'unknown' : counter.value === 0 ? 'clear' : 'issue'"><dt>{{ counter.label }}</dt><dd>{{ counter.value ?? t('admin.ops.monitoring.states.Unknown') }}</dd></div></dl>
    <template v-if="data?.operational_state">
      <div class="ops-monitor-row mt-5"><h4 class="text-sm font-semibold">{{ t('admin.ops.monitoring.billing.operations') }}</h4><p class="ops-monitor-status mt-0" role="status" aria-atomic="true"><span class="ops-monitor-state" :data-state="operationalStatus.state">{{ t(`admin.ops.monitoring.states.${operationalStatus.state}`) }}</span><time v-if="data.operational_checked_at" class="ops-monitor-meta" :datetime="data.operational_checked_at">{{ formatTimestamp(data.operational_checked_at) }}</time><span v-if="operationalStatus.reason" class="ops-monitor-meta">{{ t(`admin.ops.monitoring.billing.reasons.${operationalStatus.reason}`) }}</span></p></div>
      <p class="ops-monitor-description mt-2">{{ t('admin.ops.monitoring.billing.ledgerHint') }}</p>
      <dl class="ops-billing-counters ops-billing-counters--three"><div v-for="counter in operationCounters" :key="counter.label" class="ops-billing-counter" :data-quality="counter.value == null ? 'unknown' : counter.value === 0 ? 'clear' : 'issue'"><dt>{{ counter.label }}</dt><dd>{{ counter.value ?? t('admin.ops.monitoring.states.Unknown') }}</dd></div></dl>
    </template>
    <p v-if="data?.observation_unpersisted" role="alert" class="mt-3 text-sm text-[var(--color-warning)]">{{ t('admin.ops.monitoring.billing.unpersisted', { count: data.observation_unpersisted }) }}</p>
    <details class="mt-4 rounded-xl border border-[var(--color-border)] p-3">
      <summary class="cursor-pointer text-sm font-medium">{{ t('admin.ops.monitoring.billing.history') }}</summary>
    <div v-if="data?.recording_gaps?.length" class="ops-monitor-table-wrap"><table class="ops-monitor-table">
      <caption class="pb-2 text-left">{{ t('admin.ops.monitoring.billing.gapHint') }}</caption>
      <thead><tr><th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.instance') }}</th><th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.missed') }}</th><th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.acknowledged') }}</th><th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.acknowledge') }}</th></tr></thead>
      <tbody><tr v-for="gap in data.recording_gaps" :key="gap.instance_id" class="border-t border-[var(--color-border)]">
        <td class="max-w-64 break-words p-2 text-xs">
          <span class="break-all font-mono">{{ gap.instance_id }}</span>
          <time v-if="gap.missed_count > 0" class="mt-1 block" :datetime="gap.last_missed_at">{{ new Date(gap.last_missed_at).toLocaleString(locale) }}</time>
          <p v-if="gap.coverage_unknown" class="mt-2 font-medium text-[var(--color-warning)]">{{ t('admin.ops.monitoring.billing.coverageUnknown') }}</p>
          <p v-if="gap.coverage_unknown" class="mt-1 text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.billing.coverageUnknownHint') }}</p>
        </td>
        <td class="p-2 font-mono">{{ gap.missed_count }}</td><td class="p-2 font-mono">{{ gap.acknowledged_count }}</td>
        <td class="min-w-64 p-2"><form v-if="gap.missed_count > gap.acknowledged_count || gap.coverage_unknown" class="flex flex-col gap-2" data-testid="recording-gap-form" @submit.prevent="acknowledgeGap(gap.instance_id)"><label class="text-xs">{{ t('admin.ops.monitoring.billing.note') }}<input v-model="gapNotes[gap.instance_id]" class="input mt-1" maxlength="1000" required /></label><button class="btn btn-sm btn-secondary" type="submit" :disabled="pendingAcknowledgment != null || !gapNotes[gap.instance_id]?.trim()">{{ t('admin.ops.monitoring.billing.acknowledge') }}</button></form><span v-else>{{ t('admin.ops.monitoring.billing.acknowledged') }}</span></td>
      </tr></tbody>
    </table></div>
    <div v-if="data?.operations?.length" class="ops-monitor-table-wrap"><table class="ops-monitor-table">
      <caption class="pb-2 text-left">{{ t('admin.ops.monitoring.billing.recheckHint') }}</caption>
      <thead><tr><th class="p-2">Request ID</th><th class="p-2">{{ t('admin.ops.monitoring.billing.operation') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.status') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.errorCode') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.recheck') }}</th></tr></thead>
      <tbody><tr v-for="operation in data.operations" :key="operation.id" class="border-t border-[var(--color-border)]"><td class="max-w-64 break-all p-2 font-mono text-xs">{{ operation.request_id }}</td><td class="p-2 font-mono">{{ operation.operation }}</td><td class="p-2">{{ t(`admin.ops.monitoring.billing.operationStates.${operation.state}`) }}</td><td class="p-2"><BillingErrorCode :code="operation.error_code" /></td><td class="min-w-64 p-2"><form v-if="operation.state === 'manual_required'" class="flex flex-col gap-2" @submit.prevent="recheck(operation.id)"><label class="text-xs">{{ t('admin.ops.monitoring.billing.note') }}<input v-model="notes[operation.id]" class="input mt-1" maxlength="1000" required /></label><button class="btn btn-sm btn-secondary" type="submit" :disabled="pendingRecheck != null || !notes[operation.id]?.trim()">{{ t('admin.ops.monitoring.billing.recheck') }}</button></form><span v-else>—</span></td></tr></tbody>
    </table></div>
    <div v-if="data?.ledger_findings?.length" class="ops-monitor-table-wrap"><table class="ops-monitor-table">
      <caption class="pb-2 text-left">{{ t('admin.ops.monitoring.billing.ledger') }}</caption>
      <thead><tr><th class="p-2">{{ t('admin.ops.monitoring.billing.account') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.opening') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.expectedBalance') }}</th><th class="p-2">{{ t('admin.ops.monitoring.billing.actualBalance') }}</th></tr></thead>
      <tbody><tr v-for="finding in data.ledger_findings" :key="`${finding.account_type}/${finding.account_id}/${finding.field}`" class="border-t border-[var(--color-border)]"><td class="p-2 font-mono">{{ finding.account_type }} / {{ finding.account_id }} / {{ finding.field }}</td><td class="p-2 font-mono">{{ finding.opening_amount }}</td><td class="p-2 font-mono">{{ finding.expected_amount }}</td><td class="p-2 font-mono">{{ finding.actual_amount ?? t('admin.ops.monitoring.states.Unknown') }}</td></tr></tbody>
    </table></div>
    <p v-if="data?.truncated" class="mt-3 text-sm text-[var(--color-warning)]">{{ t('admin.ops.monitoring.billing.truncated') }}</p>
    <div v-if="data?.findings.length" class="ops-monitor-table-wrap">
      <table class="ops-monitor-table">
        <caption class="pb-2 text-left text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.billing.history') }}</caption>
        <thead><tr>
          <th scope="col" class="p-2">Request ID</th>
          <th scope="col" class="p-2">Settlement ID</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.status') }}</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.kind') }}</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.expected') }}</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.actual') }}</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.lastChecked') }}</th>
          <th scope="col" class="p-2">{{ t('admin.ops.monitoring.billing.resolvedAt') }}</th>
        </tr></thead>
        <tbody><tr v-for="finding in data.findings" :key="finding.id" class="border-t border-[var(--color-border)]">
          <td class="break-all p-2 font-mono">{{ finding.request_id }}</td>
          <td class="break-all p-2 font-mono">{{ finding.settlement_id }}</td>
          <td class="whitespace-nowrap p-2" :class="finding.resolved_at ? 'text-[var(--color-text-secondary)]' : 'text-[var(--color-warning)]'">
            {{ t(`admin.ops.monitoring.billing.${finding.resolved_at ? 'resolved' : 'active'}`) }}
          </td>
          <td class="p-2">{{ finding.kind }}</td>
          <td class="p-2 font-mono">{{ finding.expected_cost }}</td>
          <td class="p-2 font-mono">{{ finding.actual_cost ?? t('admin.ops.monitoring.states.Unknown') }}</td>
          <td class="whitespace-nowrap p-2"><time :datetime="finding.last_seen_at">{{ new Date(finding.last_seen_at).toLocaleString(locale) }}</time></td>
          <td class="whitespace-nowrap p-2"><time v-if="finding.resolved_at" :datetime="finding.resolved_at">{{ new Date(finding.resolved_at).toLocaleString(locale) }}</time><span v-else>—</span></td>
        </tr></tbody>
      </table>
    </div>
    </details>
  </section>
</template>
