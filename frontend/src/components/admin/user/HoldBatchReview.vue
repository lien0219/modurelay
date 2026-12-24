<template>
  <section class="space-y-3 text-sm tabular-nums [overflow-wrap:anywhere]">
    <nav class="flex flex-wrap items-center gap-2" :aria-label="label('batchTitle')">
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('back')">{{ label('back') }}</button>
      <button type="button" class="btn" :class="view === 'scan' ? 'btn-primary' : 'btn-secondary'" :disabled="saving || loading || !!selected.length"
        @click="scanPage(0)">{{ label('batchScan') }}</button>
      <button type="button" class="btn" data-testid="hold-history" :class="view === 'history' || view === 'detail' ? 'btn-primary' : 'btn-secondary'"
        :disabled="saving || loading" @click="historyPage(1)">{{ label('batchHistory') }}</button>
      <button type="button" class="btn" data-testid="hold-late" :class="view === 'late' ? 'btn-primary' : 'btn-secondary'"
        :disabled="saving || loading || !!selected.length" @click="latePage(1)">{{ label('lateTitle') }}</button>
    </nav>
    <p v-if="!canWrite" role="status" class="text-xs text-[var(--color-text-secondary)]">{{ label('batchViewOnly') }}</p>
    <p v-if="failure" role="alert" class="text-[var(--color-danger)]">{{ failure }}</p>
    <p v-if="loading" role="status">{{ label('loading') }}</p>
    <template v-else-if="view === 'late'">
      <p class="text-xs text-[var(--color-text-secondary)]">{{ label('lateNote') }}</p>
      <p v-if="!late.length && !failure" role="status" class="py-6 text-center text-[var(--color-text-secondary)]">{{ label('lateEmpty') }}</p>
      <ul class="divide-y divide-[var(--color-border-subtle)]">
        <li v-for="entry in late" :key="`${entry.user_id}:${entry.reservation_id}`" class="space-y-1 py-3">
          <div class="flex flex-wrap items-center justify-between gap-2 font-semibold">
            <span>#{{ entry.user_id }} · {{ label(`late_${entry.source}`) }}</span>
            <span>{{ label('formerHold') }} · ${{ entry.released_hold_usd }}</span>
          </div>
          <p class="text-xs">{{ label('id') }} · <code>{{ entry.reservation_id }}</code></p>
          <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-[var(--color-text-secondary)]">
            <span>{{ label('releasedAt') }} · {{ formatDateTime(entry.released_at) }}</span>
            <span>{{ label('detectedAt') }} · {{ formatDateTime(entry.detected_at) }}</span>
          </div>
          <p v-for="(attempt, index) in entry.billed_attempts" :key="index" class="text-xs">
            {{ label('account') }} #{{ attempt.account_id }} · {{ label('upstream') }} <code>{{ attempt.upstream_request_id }}</code>
            · {{ label('statementRef') }} <code>{{ attempt.evidence_ref }}</code>
          </p>
        </li>
      </ul>
      <div v-if="more || page > 1" class="flex items-center justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="latePage(page - 1)">{{ t('pagination.previous') }}</button>
        <span>{{ page }}</span>
        <button type="button" class="btn btn-secondary" :disabled="!more" @click="latePage(page + 1)">{{ t('pagination.next') }}</button>
      </div>
    </template>
    <template v-else-if="view === 'history'">
      <p v-if="!history.length && !failure" role="status" class="py-6 text-center text-[var(--color-text-secondary)]">{{ label('batchEmpty') }}</p>
      <ul class="divide-y divide-[var(--color-border-subtle)]">
        <li v-for="entry in history" :key="entry.id">
          <button type="button" data-testid="hold-open" class="w-full space-y-1 rounded-lg py-3 text-left hover:bg-[var(--color-surface-soft)]" @click="openBatch(entry.id)">
            <span class="flex flex-wrap items-center justify-between gap-2 font-semibold"><span>{{ status(entry) }}</span><span>{{ summary(entry) }}</span></span>
            <span class="block text-xs text-[var(--color-text-secondary)]">{{ label('batchSubmitter') }} #{{ entry.prepared_by }} · {{ formatDateTime(entry.created_at) }} · {{ entry.id }}</span>
          </button>
        </li>
      </ul>
      <div class="flex items-center justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="historyPage(page - 1)">{{ t('pagination.previous') }}</button>
        <span>{{ page }}</span>
        <button type="button" class="btn btn-secondary" :disabled="!more" @click="historyPage(page + 1)">{{ t('pagination.next') }}</button>
      </div>
    </template>
    <template v-else-if="scan || batch">
      <div v-if="batch" class="space-y-1 rounded-lg bg-[var(--color-surface-soft)] p-3">
        <div class="flex flex-wrap justify-between gap-2 font-semibold" role="status">
          <span>{{ status(batch) }}</span><span>{{ summary(batch) }}</span>
        </div>
        <p class="text-xs">{{ label('batchID') }} · <code>{{ batch.id }}</code></p>
        <p>{{ label('batchSubmitter') }} #{{ batch.prepared_by }} · {{ formatDateTime(batch.created_at) }}</p>
        <p v-if="batch.applied_at">{{ label('batchApprover') }} #{{ batch.applied_by }} · {{ formatDateTime(batch.applied_at) }}</p>
        <p v-else>{{ label('expires') }} · {{ formatDateTime(batch.expires_at) }}</p>
        <p v-if="canWrite && !batch.can_apply && !batch.applied_at && !batch.expired && !failure">{{ label('batchReadOnly') }}</p>
      </div>
      <template v-else-if="scan?.items.length">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p>{{ label('batchPage') }} · {{ scan.items.length }}</p>
          <label class="flex items-center gap-2"><input v-model="onlyReviewable" type="checkbox" :disabled="saving" />{{ label('batchFilters') }}</label>
        </div>
        <div v-if="canPrepare" class="space-y-1 text-xs text-[var(--color-text-secondary)]">
          <p>{{ label('batchHint') }}</p>
          <p>{{ label('format') }}</p>
        </div>
      </template>
      <p v-if="!groups.length" role="status" class="py-6 text-center text-[var(--color-text-secondary)]">{{ label('empty') }}</p>
      <div v-else class="max-h-[44vh] space-y-4 overflow-y-auto overscroll-contain rounded-lg" tabindex="0" :aria-label="label('details')">
        <section v-for="group in groups" :key="group.uid" class="space-y-2">
          <h4 class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--color-surface-soft)] px-3 py-2 font-semibold">
            <span>#{{ group.uid }} · {{ label('batchCount') }} {{ group.total }} · {{ group.amount }}</span>
            <span v-if="scan" class="text-xs font-normal">{{ label('batchCandidates') }} {{ group.candidates.length }} · {{ amount(group.candidates) }} / {{ label('batchBlocked') }} {{ group.blocked.length }} · {{ amount(group.blocked) }}</span>
            <span v-else class="text-xs font-normal">{{ label('batchAvailable') }} {{ group.available }}</span>
          </h4>
          <ul class="divide-y divide-[var(--color-border-subtle)] px-1">
            <li v-for="row in group.rows" :key="row.reservation_id" class="space-y-1 py-2">
              <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                <strong>#{{ row.user_id }} · ${{ row.amount_usd }}</strong>
                <span>{{ label(row.disposition) }}</span>
                <span v-if="row.created_at" class="text-xs">{{ formatDateTime(row.created_at) }}</span>
              </div>
              <div class="space-y-0.5 text-xs text-[var(--color-text-secondary)]">
                <p>{{ label('id') }} · <code>{{ row.reservation_id }}</code></p>
                <p>{{ label('request') }} · <code>{{ row.gateway_request_id || '—' }}</code></p>
                <p v-if="row.error_id">#{{ row.error_id }} · {{ row.path }} · HTTP {{ row.status }} · API Key #{{ row.api_key_id }}</p>
                <p v-if="row.conflict_reason" class="font-medium text-[var(--color-danger)]">{{ label('conflictCause') }} · {{ label(row.conflict_reason) }}</p>
                <p v-if="row.provider_check && row.provider_check !== row.disposition && row.provider_check !== row.conflict_reason">{{ label(row.provider_check) }}</p>
                <p v-for="(attempt, i) in row.attempts" :key="i">{{ label('account') }} #{{ attempt.account_id || '—' }} · {{ attempt.status || '—' }} · {{ label('upstream') }} <code>{{ attempt.request_id || '—' }}</code>
                  <span v-if="attempt.provider_status"> · {{ label(`statement_${attempt.provider_status}`) }} · <code>{{ attempt.provider_ref }}</code></span>
                </p>
              </div>
              <p v-if="batch" class="font-medium">{{ label('evidence') }} · <code>{{ row.reference }}</code></p>
              <label v-else-if="canPrepare && row.reviewable && row.snapshot" class="flex flex-wrap items-center gap-2 pt-1">
                <span>{{ label('evidence') }}<span class="sr-only"> · {{ row.reservation_id }}</span></span>
                <input v-model.trim="refs[row.reservation_id]" class="input min-w-0 flex-1 basis-48" maxlength="128" autocomplete="off"
                  data-testid="hold-reference" :disabled="saving" @input="verified = false" />
              </label>
            </li>
          </ul>
        </section>
      </div>
      <template v-if="scan && (scan.items.length || page > 1)">
        <div class="flex flex-wrap items-center gap-2" :class="canPrepare ? 'justify-between' : 'justify-end'">
          <strong v-if="canPrepare" role="status">{{ label('batchSelected') }} · {{ label('batchUsers') }} {{ userCount }} · {{ label('batchCount') }} {{ selected.length }} · {{ amount(selected) }}</strong>
          <button v-if="selected.length" type="button" class="btn btn-secondary" :disabled="saving" @click="resetSelection">{{ label('batchClear') }}</button>
          <div v-else class="flex items-center gap-3">
            <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="scanPage(page - 2)">{{ t('pagination.previous') }}</button>
            <span>{{ page }}</span>
            <button type="button" data-testid="hold-next" class="btn btn-secondary" :disabled="!scan.next" @click="scanPage(page)">{{ t('pagination.next') }}</button>
          </div>
        </div>
        <p v-if="selected.length && !valid" role="alert" class="text-[var(--color-danger)]">{{ label('batchInvalid') }}</p>
      </template>
      <div v-if="(canPrepare || canApply) && !uncertain" class="space-y-2">
        <label class="flex items-start gap-2"><input v-model="verified" data-testid="hold-verified" type="checkbox" class="mt-1" :disabled="saving" />{{ label('batchCheck') }}</label>
        <label v-if="batch" class="flex items-start gap-2"><input v-model="drained" data-testid="hold-drained" type="checkbox" class="mt-1" :disabled="saving" />{{ label('batchDrain') }}</label>
        <div class="flex justify-end">
          <button v-if="scan" type="button" data-testid="hold-prepare" class="btn btn-primary" :disabled="saving || !verified || !valid" @click="prepare">{{ label('batchPreview') }}</button>
          <button v-else type="button" data-testid="hold-apply" class="btn btn-danger" :disabled="saving || !verified || !drained" @click="apply">{{ label('batchRelease') }} · ${{ batch?.amount_usd }}</button>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { HoldBatch, HoldBatchRow, HoldBatchSummary, HoldCursor, HoldScan, LateHoldCharge } from '@/api/admin/users'
import { isStepUpBlocked, isStepUpCancelled, type StepUpController } from '@/composables/useStepUp'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ stepUp: StepUpController; canWrite: boolean; openLate?: boolean }>()
const emit = defineEmits<{ back: []; submitting: [boolean]; changed: [] }>()
const { t } = useI18n()
const label = (key: string) => t(`admin.users.holds.${key}`)
const status = (b: HoldBatchSummary) => label(b.applied_at ? 'batchApplied' : b.expired ? 'batchExpired' : 'batchPending')
const summary = (b: HoldBatchSummary) => `${label('batchUsers')} ${b.users} · ${label('batchCount')} ${b.count} · $${b.amount_usd}`
const view = ref<'scan' | 'history' | 'detail' | 'late'>('scan')
const scan = ref<HoldScan>()
const batch = ref<HoldBatch>()
const history = ref<HoldBatchSummary[]>([])
const late = ref<LateHoldCharge[]>([])
const cursors: (HoldCursor | undefined)[] = [undefined]
const page = ref(1)
const more = ref(false)
const onlyReviewable = ref(false)
const loading = ref(false)
const saving = ref(false)
const failure = ref('')
const uncertain = ref(false)
const refs = ref<Record<string, string>>({})
const verified = ref(false)
const drained = ref(false)
let version = 0

// Display arithmetic only. The server independently calculates every preview and receipt.
function money(units: bigint) {
  const digits = (units < 0 ? -units : units).toString().padStart(9, '0')
  return `${units < 0 ? '-' : ''}$${digits.slice(0, -8)}.${digits.slice(-8)}`
}
function amount(rows: HoldBatchRow[], opening?: string) {
  let units = BigInt(0)
  for (const row of rows) {
    if (!/^\d+\.\d{8}$/.test(row.amount_usd)) return '—'
    units += BigInt(row.amount_usd.replace('.', ''))
  }
  if (opening == null) return money(units)
  if (!/^-?\d+\.\d{8}$/.test(opening)) return '—'
  const before = BigInt(opening.replace('.', ''))
  return `${money(before)} → ${money(before + units)}`
}
const groups = computed(() => {
  const wallets = new Map<number, HoldBatchRow[]>()
  for (const row of batch.value?.items ?? scan.value?.items ?? []) {
    const rows = wallets.get(row.user_id) ?? []
    rows.push(row)
    wallets.set(row.user_id, rows)
  }
  return [...wallets].map(([uid, rows]) => {
    const candidates = rows.filter(r => r.reviewable)
    return {
      uid, total: rows.length, amount: amount(rows), candidates,
      blocked: rows.filter(r => !r.reviewable), available: amount(rows, rows[0].available),
      rows: scan.value && onlyReviewable.value ? candidates : rows
    }
  }).filter(group => group.rows.length)
})
const canPrepare = computed(() => props.canWrite && scan.value?.items.some(row => row.reviewable && row.snapshot))
const canApply = computed(() => props.canWrite && batch.value?.can_apply && !batch.value.expired && !batch.value.applied_at)
const selected = computed(() => scan.value?.items.filter(row => row.reviewable && row.snapshot && refs.value[row.reservation_id]) ?? [])
const userCount = computed(() => new Set(selected.value.map(r => r.user_id)).size)
const valid = computed(() => {
  const values = selected.value.map(row => refs.value[row.reservation_id])
  return values.length > 0 && values.length <= 100 && userCount.value <= 20 && new Set(values).size === values.length &&
    values.every(value => /^[A-Za-z0-9][A-Za-z0-9_.:-]{2,127}$/.test(value))
})
function resetSelection() {
  refs.value = {}
  verified.value = false
  drained.value = false
}
async function load(next: typeof view.value, request: () => Promise<() => void>) {
  if (saving.value) return
  const generation = ++version
  resetSelection()
  view.value = next
  scan.value = undefined
  batch.value = undefined
  history.value = []
  late.value = []
  failure.value = ''
  uncertain.value = false
  more.value = false
  loading.value = true
  try {
    const render = await request()
    if (generation === version) render()
  } catch (err) {
    if (generation === version) failure.value = label((err as { status?: number })?.status === 429 ? 'scanBusy' : 'failed')
  } finally {
    if (generation === version) loading.value = false
  }
}
function scanPage(index: number) {
  void load('scan', async () => {
    const data = await adminAPI.users.scanHoldBatch(cursors[index])
    return () => {
      page.value = index + 1
      cursors.splice(page.value, cursors.length, data.next)
      scan.value = data
    }
  })
}
function latePage(index: number) {
  void load('late', async () => {
    const result = await adminAPI.users.listLateHoldCharges(index)
    return () => {
      page.value = index
      late.value = result.items
      more.value = result.more
    }
  })
}
function historyPage(index: number) {
  void load('history', async () => {
    const result = await adminAPI.users.listHoldBatches(index)
    return () => {
      page.value = index
      history.value = result.items
      more.value = result.more
    }
  })
}
function openBatch(id: string) {
  void load('detail', async () => {
    const data = await adminAPI.users.getHoldBatch(id)
    return () => { batch.value = data }
  })
}
async function submit(action: () => Promise<HoldBatch>, id: string, digest?: string) {
  if (!props.canWrite || saving.value || uncertain.value) return
  const generation = ++version
  saving.value = true
  emit('submitting', true)
  failure.value = ''
  try {
    const result = await props.stepUp.run(action)
    if (generation !== version) return
    if (result.id !== id || !result.items?.length || (digest && (!result.applied_at || result.digest !== digest))) throw new Error('Unconfirmed batch')
    resetSelection()
    view.value = 'detail'
    scan.value = undefined
    batch.value = result
    if (digest) emit('changed')
  } catch (err) {
    if (generation !== version || isStepUpCancelled(err)) return
    uncertain.value = !isStepUpBlocked(err)
    failure.value = uncertain.value ? label('batchFailed') : t('stepUp.notEnabled')
    verified.value = drained.value = false
  } finally {
    saving.value = false
    emit('submitting', false)
  }
}
function prepare() {
  const id = scan.value?.id
  if (!canPrepare.value || !id || !valid.value || !verified.value) return
  const items = selected.value.map(({ user_id, reservation_id, snapshot }) => ({
    user_id, reservation_id, snapshot, reference: refs.value[reservation_id]
  }))
  void submit(() => adminAPI.users.prepareHoldBatch({ id, items, verified: true }), id)
}
function apply() {
  const b = batch.value
  if (!canApply.value || !b || !verified.value || !drained.value) return
  void submit(() => adminAPI.users.applyHoldBatch(b.id, { digest: b.digest, verified: true, confirm_drained: true }), b.id, b.digest)
}
onMounted(() => props.openLate ? latePage(1) : scanPage(0))
onBeforeUnmount(() => {
  version++
  props.stepUp.onCancel()
})
</script>
