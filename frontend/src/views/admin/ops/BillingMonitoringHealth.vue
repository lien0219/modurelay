<template>
  <section class="space-y-4" :aria-label="t('billingCenter.health')">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <span class="inline-flex items-center rounded-full px-3 py-1 text-xs font-medium" :class="status?.state === 'Available' && status?.operational_state === 'Available' ? 'bg-green-50 text-green-700 dark:bg-green-900/20 dark:text-green-300' : 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'">
          {{ status?.state === 'Available' && status?.operational_state === 'Available' ? t('billingCenter.available') : t('billingCenter.unknown') }}
        </span>
        <span v-if="status?.checked_at" class="text-xs text-[var(--color-text-secondary)]">{{ formatTime(status.checked_at) }}</span>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load">{{ t('billingCenter.refresh') }}</button>
    </div>
    <div v-if="status" class="space-y-1 text-xs text-[var(--color-text-secondary)]" role="status" aria-atomic="true">
      <p v-if="status.state === 'Unknown' && integrityReason">{{ t('admin.ops.monitoring.billing.integrity') }}: {{ t(`admin.ops.monitoring.billing.reasons.${integrityReason}`) }}</p>
      <p v-if="status.operational_state === 'Unknown' && operationReason">{{ t('admin.ops.monitoring.billing.operations') }}: {{ t(`admin.ops.monitoring.billing.reasons.${operationReason}`) }}</p>
    </div>
    <BillingReconciliationProgress :progress="status" />
    <p v-if="error" class="text-sm text-[var(--color-danger)]" role="alert">{{ t('billingCenter.failed') }}</p>
    <div class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4">
      <div v-for="item in counters" :key="item.label" class="rounded-xl border border-[var(--color-border)] p-4">
        <div class="text-xs text-[var(--color-text-secondary)]">{{ item.label }}</div>
        <div class="mt-2 text-xl font-semibold tabular-nums">{{ item.value }}</div>
      </div>
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border)] pb-2">
      <div class="flex items-center gap-2">
        <button type="button" class="rounded-lg px-3 py-2 text-sm" :class="mode==='ledger' ? 'bg-primary-50 font-semibold text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'text-[var(--color-text-secondary)]'" @click="changeMode('ledger')">
          {{ t('billingCenter.ledgerDifferences') }} ({{ ledger.total }})
        </button>
        <button type="button" class="rounded-lg px-3 py-2 text-sm" :class="mode==='gaps' ? 'bg-primary-50 font-semibold text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'text-[var(--color-text-secondary)]'" @click="changeMode('gaps')">
          {{ t('billingCenter.recordingGaps') }} ({{ gaps.total }})
        </button>
      </div>
      <span class="text-xs text-[var(--color-text-secondary)]">{{ t('billingCenter.monitoringScope') }}</span>
    </div>
    <div class="min-w-0 overflow-x-auto" :aria-busy="loading">
      <table v-if="mode==='ledger'" class="w-full min-w-[740px] text-left text-sm">
        <thead class="bg-[var(--color-surface-soft)] text-xs text-[var(--color-text-secondary)]">
          <tr><th class="p-3">{{ t('billingCenter.account') }}</th><th class="p-3">{{ t('billingCenter.ledgerField') }}</th><th class="p-3 text-right">{{ t('billingCenter.openingBalance') }}</th><th class="p-3 text-right">{{ t('billingCenter.expectedBalance') }}</th><th class="p-3 text-right">{{ t('billingCenter.actualBalance') }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="item in ledger.items" :key="item.account_type+'/'+item.account_id+'/'+item.field" class="border-b border-[var(--color-border)]">
            <td class="p-3 font-mono text-xs">{{ item.account_type }} / {{ item.account_id }}</td><td class="p-3">{{ item.field }}</td>
            <td class="p-3 text-right font-mono">{{ item.opening_amount }}</td><td class="p-3 text-right font-mono">{{ item.expected_amount }}</td><td class="p-3 text-right font-mono">{{ item.actual_amount ?? '—' }}</td>
          </tr>
          <tr v-if="!loading && ledger.items.length===0"><td colspan="5" class="p-8 text-center text-[var(--color-text-secondary)]">{{ t('billingCenter.noData') }}</td></tr>
        </tbody>
      </table>
      <table v-else class="w-full min-w-[760px] text-left text-sm">
        <thead class="bg-[var(--color-surface-soft)] text-xs text-[var(--color-text-secondary)]">
          <tr><th class="p-3">{{ t('billingCenter.instance') }}</th><th class="p-3 text-right">{{ t('billingCenter.missed') }}</th><th class="p-3 text-right">{{ t('billingCenter.acknowledged') }}</th><th class="p-3">{{ t('billingCenter.checked') }}</th><th class="p-3">{{ t('billingCenter.recheck') }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="item in gaps.items" :key="item.instance_id" class="border-b border-[var(--color-border)]">
            <td class="max-w-64 break-words p-3 text-xs">
              <span class="break-all font-mono">{{ item.instance_id }}</span>
              <p v-if="item.coverage_unknown" class="mt-2 font-medium text-[var(--color-warning)]">{{ t('admin.ops.monitoring.billing.coverageUnknown') }}</p>
              <p v-if="item.coverage_unknown" class="mt-1 text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.billing.coverageUnknownHint') }}</p>
            </td>
            <td class="p-3 text-right tabular-nums">{{ item.missed_count }}</td><td class="p-3 text-right tabular-nums">{{ item.acknowledged_count }}</td>
            <td class="p-3 whitespace-nowrap text-xs">{{ item.missed_count > 0 ? formatTime(item.last_missed_at) : item.coverage_unknown ? t('billingCenter.unknown') : '—' }}</td>
            <td class="p-3">
              <form v-if="item.missed_count>item.acknowledged_count || item.coverage_unknown" class="flex min-w-52 flex-wrap gap-2" @submit.prevent="acknowledge(item.instance_id)">
                <input v-model.trim="notes[item.instance_id]" required maxlength="1000" class="input min-w-36 flex-1 text-xs" :placeholder="t('billingCenter.recheckNote')" />
                <button type="submit" class="btn btn-secondary btn-sm" :disabled="pending!==null || !notes[item.instance_id]?.trim()">{{ t('billingCenter.acknowledge') }}</button>
              </form>
              <span v-else class="text-xs text-[var(--color-text-secondary)]">{{ t('billingCenter.resolved') }}</span>
            </td>
          </tr>
          <tr v-if="!loading && gaps.items.length===0"><td colspan="5" class="p-8 text-center text-[var(--color-text-secondary)]">{{ t('billingCenter.noData') }}</td></tr>
        </tbody>
      </table>
    </div>
    <Pagination :page-size-options="[10, 20, 50, 100]" :total="mode==='ledger'?ledger.total:gaps.total" :page="page" :page-size="pageSize" @update:page="changePage" @update:pageSize="changeSize" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Pagination from '@/components/common/Pagination.vue'
import BillingReconciliationProgress from './components/BillingReconciliationProgress.vue'
import { billingHealthAPI, opsAPI, type BillingCenterPage, type BillingHealthStatus, type BillingLedgerFinding, type BillingRecordingGap, type OpsBillingUnknownReason } from '@/api/admin/ops'

const props = defineProps<{ refreshToken?: number }>()
const { t, locale } = useI18n()
const knownReasons: readonly OpsBillingUnknownReason[] = ['not_started', 'stale', 'clock_skew', 'incomplete_scan', 'query_failed', 'runtime_unavailable', 'recording_gap', 'coverage_incomplete']
function knownReason(reason?: string) {
  return knownReasons.includes(reason as OpsBillingUnknownReason) ? reason : undefined
}
const status = ref<BillingHealthStatus | null>(null)
const integrityReason = computed(() => knownReason(status.value?.state_reason))
const operationReason = computed(() => knownReason(status.value?.operational_state_reason))
const ledger = ref<BillingCenterPage<BillingLedgerFinding>>({ items: [], total: 0, page: 1, page_size: 20 })
const gaps = ref<BillingCenterPage<BillingRecordingGap>>({ items: [], total: 0, page: 1, page_size: 20 })
const mode = ref<'ledger' | 'gaps'>('ledger')
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const error = ref(false)
const pending = ref<string | null>(null)
const notes = reactive<Record<string, string>>({})
let controller: AbortController | null = null
let requestSerial = 0
const formatTime = (at?: string | null) => at ? new Date(at).toLocaleString(locale.value) : '—'
const showValue = (value?: number | null) => value == null ? '—' : value
const counters = computed(() => [
  { label: t('billingCenter.missingLog'), value: status.value?.state==='Available' ? showValue(status.value.missing_usage_logs) : '—' },
  { label: t('billingCenter.amountMismatch'), value: status.value?.state==='Available' ? showValue(status.value.amount_mismatches) : '—' },
  { label: t('billingCenter.failedSettlements'), value: status.value?.operational_state==='Available' ? showValue(status.value.failed_settlements) : '—' },
  { label: t('billingCenter.pendingOperations'), value: status.value?.operational_state==='Available' ? showValue(status.value.compensation_backlog) : '—' },
  { label: t('billingCenter.ledgerDifferences'), value: status.value?.operational_state==='Available' ? showValue(status.value.ledger_mismatches) : '—' },
  { label: t('billingCenter.recordingGaps'), value: showValue(status.value?.unacknowledged_gap_count) },
  { label: t('billingCenter.scanned'), value: showValue(status.value?.scanned) },
  { label: t('billingCenter.scanWindow'), value: status.value?.window_start && status.value?.window_end ? formatTime(status.value.window_start) + ' — ' + formatTime(status.value.window_end) : '—' },
])
async function load() {
  const serial = ++requestSerial
  controller?.abort()
  controller = new AbortController()
  const signal = controller.signal
  loading.value = true
  error.value = false
  try {
    const [nextStatus, entries] = await Promise.all([
      billingHealthAPI.summary(signal),
      mode.value==='ledger' ? billingHealthAPI.ledger(page.value,pageSize.value,signal) : billingHealthAPI.gaps(page.value,pageSize.value,signal)
    ])
    if (serial!==requestSerial || signal.aborted) return
    status.value = nextStatus
    if (mode.value==='ledger') ledger.value = entries as BillingCenterPage<BillingLedgerFinding>
    else gaps.value = entries as BillingCenterPage<BillingRecordingGap>
  } catch {
    if (serial===requestSerial && !signal.aborted) error.value=true
  } finally {
    if (serial===requestSerial) loading.value=false
  }
}
async function acknowledge(instanceId: string) {
  if (pending.value!==null || !notes[instanceId]?.trim()) return
  pending.value=instanceId
  try {
    await opsAPI.acknowledgeBillingRecordingGap(instanceId, notes[instanceId])
    delete notes[instanceId]
    await load()
  } catch { error.value=true }
  finally { pending.value=null }
}
function changeMode(value: 'ledger'|'gaps') { mode.value=value; page.value=1; void load() }
function changePage(value: number) { page.value=value; void load() }
function changeSize(value: number) { pageSize.value=value; page.value=1; void load() }
watch(() => props.refreshToken, () => { void load() })
onMounted(() => { void load() })
onBeforeUnmount(() => { requestSerial++; controller?.abort() })
</script>
