<template>
  <section class="space-y-4 text-sm tabular-nums [overflow-wrap:anywhere]">
    <nav class="flex flex-wrap items-center justify-between gap-2" :aria-label="label('batchTitle')">
      <button type="button" class="btn btn-ghost" :disabled="saving" @click="emit('back')">
        <Icon name="arrowLeft" size="md" aria-hidden="true" />{{ label('back') }}
      </button>
      <div class="batch-switch">
        <button type="button" :aria-pressed="view === 'scan'" :disabled="saving || loading || !!selected.length" @click="scanPage(0)">
          {{ label('batchScan') }}
        </button>
        <button type="button" data-testid="hold-history" :aria-pressed="view === 'history' || view === 'detail'"
          :disabled="saving || loading" @click="historyPage(1)">{{ label('batchHistory') }}</button>
        <button type="button" data-testid="hold-late" :aria-pressed="view === 'late'"
          :disabled="saving || loading || !!selected.length" @click="latePage(1)">{{ label('lateTitle') }}</button>
      </div>
    </nav>
    <p v-if="!canWrite" role="status" class="text-xs text-[var(--color-text-secondary)]">{{ label('batchViewOnly') }}</p>
    <p v-if="failure" role="alert" class="text-[var(--color-danger)]">{{ failure }}</p>
    <p v-if="loading" role="status" class="py-6 text-center">{{ label('loading') }}</p>
    <template v-else-if="view === 'late' || view === 'history'">
      <template v-if="view === 'late' && late.length">
        <p class="rounded-lg bg-[var(--color-surface-soft)] px-3 py-2 text-xs">{{ label('lateNote') }}</p>
        <ul class="divide-y divide-[var(--color-border-subtle)]">
          <li v-for="entry in late" :key="`${entry.user_id}:${entry.reservation_id}`" class="space-y-2 py-3">
            <div class="flex flex-wrap items-center justify-between gap-2 font-semibold">
              <span>#{{ entry.user_id }} · {{ label(`late_${entry.source}`) }}</span>
              <span>{{ label('formerHold') }} · ${{ entry.released_hold_usd }}</span>
            </div>
            <div class="flex flex-wrap justify-between gap-2 text-xs text-[var(--color-text-secondary)]">
              <span>{{ label('releasedAt') }} {{ formatDateTime(entry.released_at) }}</span>
              <span>{{ label('detectedAt') }} {{ formatDateTime(entry.detected_at) }}</span>
            </div>
            <details class="text-xs">
              <summary class="cursor-pointer py-1 font-medium text-[var(--color-primary)]">{{ label('requestDetails') }} · {{ label('upstream') }} × {{ entry.billed_attempts?.length ?? 0 }}</summary>
              <div class="mt-2 space-y-2 rounded-lg bg-[var(--color-surface-soft)] p-3">
                <p>{{ label('id') }} · <code>{{ entry.reservation_id }}</code></p>
                <p v-for="(attempt, index) in entry.billed_attempts" :key="index" class="border-t border-[var(--color-border)] pt-2">
                  {{ label('account') }} #{{ attempt.account_id }} · {{ label('upstream') }} <code>{{ attempt.upstream_request_id }}</code>
                  <span class="mt-1 block">{{ label('statementRef') }} · <code>{{ attempt.evidence_ref }}</code></span>
                </p>
              </div>
            </details>
          </li>
        </ul>
      </template>
      <ul v-else-if="view === 'history' && history.length" class="divide-y divide-[var(--color-border-subtle)]">
        <li v-for="entry in history" :key="entry.id">
          <button type="button" data-testid="hold-open" class="flex w-full items-center gap-3 rounded-lg px-2 py-3 text-left hover:bg-[var(--color-surface-soft)]" @click="openBatch(entry.id)">
            <span class="min-w-0 flex-1 space-y-2">
              <span class="flex flex-wrap items-center justify-between gap-2 font-semibold"><span>{{ status(entry) }}</span><span>{{ summary(entry) }}</span></span>
              <span class="flex flex-wrap justify-between gap-1 text-xs text-[var(--color-text-secondary)]">
                <code>{{ entry.id }}</code><span>{{ label('batchSubmitter') }} #{{ entry.prepared_by }} · {{ formatDateTime(entry.created_at) }}</span>
              </span>
            </span>
            <Icon name="chevronRight" size="sm" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <HoldEmpty v-else-if="!failure">{{ label(view === 'late' ? 'lateEmpty' : 'batchEmpty') }}</HoldEmpty>
      <div v-if="!failure && (more || page > 1)" class="flex items-center justify-end gap-3 border-t border-[var(--color-border-subtle)] pt-3">
        <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="changePage(page - 1)">{{ t('pagination.previous') }}</button>
        <span>{{ page }}</span>
        <button type="button" class="btn btn-secondary" :disabled="!more" @click="changePage(page + 1)">{{ t('pagination.next') }}</button>
      </div>
    </template>
    <template v-else-if="scan || batch">
      <div v-if="batch" class="space-y-2 rounded-xl bg-[var(--color-surface-soft)] p-4">
        <div class="flex flex-wrap justify-between gap-2 font-semibold" role="status">
          <span>{{ status(batch) }}</span><span>{{ summary(batch) }}</span>
        </div>
        <div class="flex flex-wrap justify-between gap-2 text-xs text-[var(--color-text-secondary)]">
          <span>{{ label('batchSubmitter') }} #{{ batch.prepared_by }} · {{ formatDateTime(batch.created_at) }}</span>
          <span v-if="batch.applied_at">{{ label('batchApprover') }} #{{ batch.applied_by }} · {{ formatDateTime(batch.applied_at) }}</span>
          <span v-else>{{ label('expires') }} · {{ formatDateTime(batch.expires_at) }}</span>
        </div>
        <p class="text-xs">{{ label('batchID') }} · <code>{{ batch.id }}</code></p>
        <p v-if="canWrite && !batch.can_apply && !batch.applied_at && !batch.expired && !failure">{{ label('batchReadOnly') }}</p>
      </div>
      <div v-else-if="scan?.items.length" class="space-y-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="font-medium">{{ label('batchPage') }} · {{ scan.items.length }}</p>
          <label class="ml-auto flex cursor-pointer items-center gap-2 text-xs"><input v-model="onlyReviewable" type="checkbox" :disabled="saving" />{{ label('batchFilters') }}</label>
        </div>
        <p v-if="canPrepare" class="text-xs leading-5 text-[var(--color-text-secondary)]">{{ label('batchHint') }}</p>
      </div>
      <HoldEmpty v-if="!groups.length">{{ label('empty') }}</HoldEmpty>
      <div v-else class="max-h-[46vh] space-y-3 overflow-y-auto overscroll-contain rounded-lg" tabindex="0" :aria-label="label('details')">
        <section v-for="group in groups" :key="group.uid">
          <h4 class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--color-surface-soft)] px-3 py-2.5 text-xs">
            <span class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <strong class="text-sm">#{{ group.uid }}</strong>
              <span>{{ label('batchCount') }} {{ group.total }}</span><strong>{{ group.amount }}</strong>
            </span>
            <span v-if="scan" class="ml-auto flex flex-wrap justify-end gap-x-4 gap-y-1 text-right text-[var(--color-text-secondary)]">
              <span v-if="group.candidates.length" class="font-medium text-[var(--color-primary)]">{{ label('batchCandidates') }} {{ group.candidates.length }} · {{ amount(group.candidates) }}</span>
              <button v-if="canWrite && group.exceptions.length" type="button" class="font-semibold text-[var(--color-warning)] underline underline-offset-2 disabled:opacity-60"
                :disabled="saving || !!selected.length" data-testid="hold-exception-wallet" @click="emit('inspect', group.uid)">
                {{ label('exceptionTitle') }} {{ group.exceptions.length }} · {{ amount(group.exceptions) }}
              </button>
              <button v-if="canWrite && group.waiverOnly.length" type="button" class="font-semibold text-[var(--color-warning)] underline underline-offset-2 disabled:opacity-60"
                :disabled="saving || !!selected.length" data-testid="hold-waiver-wallet" @click="emit('inspect', group.uid)">
                {{ label('waiverOnly') }} {{ group.waiverOnly.length }} · {{ amount(group.waiverOnly) }}
              </button>
              <span v-if="group.blocked.length">{{ label('batchBlocked') }} {{ group.blocked.length }} · {{ amount(group.blocked) }}</span>
            </span>
            <span v-else class="ml-auto text-right">{{ label('batchAvailable') }} {{ group.available }}</span>
          </h4>
          <ul class="divide-y divide-[var(--color-border-subtle)] px-3">
            <HoldRecord v-for="row in group.rows" :key="row.reservation_id" :row="row" :api-key-id="row.api_key_id">
              <template #actions>
                <p v-if="batch" class="ml-auto text-right text-xs">{{ label('evidence') }} · <code>{{ row.reference }}</code></p>
                <label v-else-if="canPrepare && row.reviewable && row.snapshot" class="ml-auto flex min-w-0 max-w-full items-center justify-end gap-2 text-xs">
                  <span>{{ label('evidence') }}<span class="sr-only"> · {{ row.reservation_id }}</span></span>
                  <input v-model.trim="refs[row.reservation_id]" class="input min-w-0 flex-1 sm:max-w-48" maxlength="128" autocomplete="off"
                    data-testid="hold-reference" :disabled="saving" :title="label('format')" @input="verified = false" />
                </label>
              </template>
            </HoldRecord>
          </ul>
        </section>
      </div>
      <div v-if="(scan && (selected.length || page > 1 || scan.next || canPrepare)) || canApply"
        class="space-y-3 border-t border-[var(--color-border-subtle)] pt-3">
        <div v-if="selected.length" class="flex flex-wrap items-center justify-end gap-2">
          <strong class="mr-auto" role="status">{{ label('batchSelected') }} · {{ label('batchUsers') }} {{ userCount }} · {{ label('batchCount') }} {{ selected.length }} · {{ amount(selected) }}</strong>
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="resetSelection">{{ label('batchClear') }}</button>
        </div>
        <p v-if="selected.length && !valid" role="alert" class="text-xs text-[var(--color-danger)]">{{ label('batchInvalid') }} {{ label('format') }}</p>
        <div class="flex flex-wrap items-center justify-end gap-3">
          <div v-if="scan && !selected.length && (page > 1 || scan.next)" class="flex items-center gap-3">
            <button type="button" class="btn btn-secondary" :disabled="page <= 1" @click="scanPage(page - 2)">{{ t('pagination.previous') }}</button>
            <span>{{ page }}</span>
            <button type="button" data-testid="hold-next" class="btn btn-secondary" :disabled="!scan.next" @click="scanPage(page)">{{ t('pagination.next') }}</button>
          </div>
          <template v-if="(canPrepare || canApply) && !uncertain">
            <div v-if="selected.length || batch" class="mr-auto min-w-0 flex-1 basis-96 space-y-2 text-xs leading-5">
              <label class="flex items-start gap-2"><input v-model="verified" data-testid="hold-verified" type="checkbox" class="mt-1" :disabled="saving" />{{ label('batchCheck') }}</label>
              <label v-if="batch" class="flex items-start gap-2"><input v-model="drained" data-testid="hold-drained" type="checkbox" class="mt-1" :disabled="saving" />{{ label('batchDrain') }}</label>
            </div>
            <button v-if="scan" type="button" data-testid="hold-prepare" class="btn btn-primary" :disabled="saving || !verified || !valid" @click="prepare">{{ label('batchPreview') }}</button>
            <button v-else type="button" data-testid="hold-apply" class="btn btn-danger" :disabled="saving || !verified || !drained" @click="apply">{{ label('batchRelease') }} · ${{ batch?.amount_usd }}</button>
          </template>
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
import Icon from '@/components/icons/Icon.vue'
import HoldEmpty from './HoldEmpty.vue'
import HoldRecord from './HoldRecord.vue'
import { amount } from './holdAmount'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ stepUp: StepUpController; canWrite: boolean; openLate?: boolean }>()
const emit = defineEmits<{ back: []; inspect: [number]; submitting: [boolean]; changed: [] }>()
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
      waiverOnly: rows.filter(r => !r.reviewable && r.waiver_snapshot),
      exceptions: rows.filter(r => r.exception_snapshot),
      blocked: rows.filter(r => !r.reviewable && !r.waiver_snapshot && !r.exception_snapshot), available: amount(rows, rows[0].available),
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
function changePage(index: number) {
  if (view.value === 'late') latePage(index)
  else historyPage(index)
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

<style scoped>
.batch-switch {
  display: flex;
  align-items: stretch;
  margin-left: auto;
  padding: 4px;
  gap: 4px;
  border-radius: 12px;
  background: var(--color-surface-soft);
}
.batch-switch button {
  min-height: calc(var(--hold-control-height, 42px) - 8px);
  padding: 6px 14px;
  border-radius: 9px;
  font-size: 14px;
  font-weight: 500;
  color: var(--color-text-secondary);
}
.batch-switch button[aria-pressed="true"] {
  color: var(--color-on-action);
  background: var(--color-action);
  font-weight: 600;
}
.batch-switch button:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.batch-switch button:disabled { opacity: .6; cursor: not-allowed; }
.batch-switch button[aria-pressed="false"]:enabled:hover { background: var(--color-surface); }
@media (max-width: 639px) {
  .batch-switch { width: 100%; }
  .batch-switch button { min-height: 40px; flex: 1; padding-inline: 4px; }
}
@media (forced-colors: active) {
  .batch-switch button[aria-pressed="true"] { border: 2px solid ButtonText; }
}
</style>
