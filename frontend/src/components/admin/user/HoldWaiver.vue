<template>
  <section class="space-y-3 text-sm tabular-nums [overflow-wrap:anywhere]">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 ref="heading" tabindex="-1" class="font-semibold">
        {{ label(history ? 'waiverHistory' : exception ? 'exceptionTitle' : single ? 'waiverSingle' : 'waiverBulk') }} · #{{ userId }}
      </h3>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('back')">{{ label('waiverBack') }}</button>
    </div>
    <p v-if="loading" role="status">{{ label('loading') }}</p>
    <p v-else-if="failure" role="alert" class="text-[var(--color-danger)]">{{ failure }}</p>
    <template v-else-if="history">
      <HoldEmpty v-if="!receipts.length">{{ label('waiverEmpty') }}</HoldEmpty>
      <details v-for="entry in receipts" :key="entry.id" class="group border-b border-[var(--color-border-subtle)] pb-3">
        <summary class="flex cursor-pointer list-none items-center gap-3 rounded-md py-1">
          <div class="min-w-0 flex-1 space-y-1.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <strong>${{ entry.amount_usd }} · {{ label('batchCount') }} {{ entry.reservation_ids.length }}</strong>
              <span class="text-xs text-[var(--color-text-secondary)]">{{ formatDateTime(entry.created_at) }}</span>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-1 text-xs">
              <span>{{ label(entry.reason) }} · {{ label('waiverActor') }} #{{ entry.actor_id }} <span v-if="entry.actor_id === entry.user_id">({{ label('ownWallet') }})</span></span>
              <span v-if="entry.risk_reference">{{ label('riskReference') }} · <code>{{ entry.risk_reference }}</code></span>
              <code class="text-[var(--color-text-secondary)]">{{ entry.id }}</code>
            </div>
          </div>
          <Icon name="chevronRight" size="sm" class="shrink-0 group-open:rotate-90" aria-hidden="true" />
        </summary>
        <div class="mt-2 space-y-1 rounded-lg bg-[var(--color-surface-soft)] p-3 text-xs">
          <p v-for="id in entry.reservation_ids" :key="id">{{ label('id') }} · <code>{{ id }}</code></p>
        </div>
      </details>
    </template>
    <template v-else>
      <p v-if="exception" class="rounded-lg bg-[var(--color-warning-soft)] p-3 text-xs text-[var(--color-warning)]" role="status">{{ label('exceptionWarning') }}</p>
      <template v-if="!single">
        <Select v-if="exception && riskOptions.length" v-model="riskKind" data-testid="exception-kind" :disabled="saving"
          :label="label('exceptionCategory')" :options="riskOptions" />
        <p class="text-xs text-[var(--color-text-secondary)]">{{ label('waiverScope') }}</p>
        <fieldset class="grid min-w-0 grid-cols-2 items-end gap-3 sm:grid-cols-3" :disabled="saving">
          <Select v-model="account" class="min-w-0" data-testid="waiver-account"
            :label="label('account')" :options="accountOptions" :disabled="saving" />
          <Select v-model="status" class="min-w-0" data-testid="waiver-status"
            :label="label('waiverStatus')" :options="statusOptions" :disabled="saving" />
          <label class="col-span-2 min-w-0 sm:col-span-1">
            <span class="input-label">{{ label('waiverBefore') }}</span>
            <input v-model="before" type="datetime-local" class="input min-w-0 w-full" />
          </label>
        </fieldset>
        <label class="flex items-center gap-2">
          <input type="checkbox" data-testid="waiver-all" :checked="!!visible.length && selected.length === visible.length"
            :indeterminate="!!selected.length && selected.length < visible.length" :disabled="saving || !visible.length" @change="toggleAll" />
          {{ label('waiverSelect') }} ({{ visible.length }})
        </label>
      </template>
      <ul v-if="visible.length" class="divide-y divide-[var(--color-border-subtle)] border-y border-[var(--color-border-subtle)]" :class="{ 'max-h-[32vh] overflow-y-auto overscroll-contain': !single }">
        <HoldRecord v-for="row in visible" :key="row.reservation_id" :row="row">
          <template v-if="!single" #amount>
            <label class="flex cursor-pointer items-center gap-2">
              <input v-model="picked" :value="row.reservation_id" :disabled="saving" type="checkbox" class="shrink-0" data-testid="waiver-pick" />
              <strong>${{ row.amount_usd }}</strong>
              <span class="sr-only">{{ label('id') }} {{ row.reservation_id }}</span>
            </label>
          </template>
        </HoldRecord>
      </ul>
      <HoldEmpty v-else>{{ label(exception ? 'exceptionNone' : 'waiverNone') }}</HoldEmpty>
      <div v-if="selected.length" class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--color-surface-soft)] px-4 py-3" role="status">
        <strong>{{ label('batchSelected') }} · {{ label('batchCount') }} {{ selected.length }} · {{ total }}</strong>
        <p class="ml-auto text-right text-xs">{{ label('batchAvailable') }} · {{ available }}</p>
      </div>
      <form v-if="selected.length" class="space-y-3" @submit.prevent="submit">
        <p v-if="selected.some(row => row.waiver_snapshot)" role="status" class="rounded-lg bg-[var(--color-warning-soft)] p-3 text-xs text-[var(--color-warning)]">
          {{ label('waiverOnlyWarning') }}
        </p>
        <template v-if="exception">
          <label class="block">
            <span class="input-label">{{ label('riskReference') }}</span>
            <input v-model.trim="riskRef" class="input w-full" required maxlength="128" autocomplete="off" data-testid="exception-reference"
              :disabled="saving" :placeholder="label('format')" />
          </label>
          <label class="flex items-start gap-2 text-xs leading-5">
            <input v-model="verified" data-testid="exception-attest" type="checkbox" class="mt-1" required :disabled="saving" />{{ label('exceptionAttest') }}
          </label>
        </template>
        <Select v-else v-model="reason" data-testid="waiver-reason" required :disabled="saving"
          :label="label('waiverReason')" :placeholder="label('waiverChoose')" :options="reasonOptions" />
        <label class="flex items-start gap-2 text-xs leading-5"><input v-model="drained" type="checkbox" class="mt-1" required :disabled="saving" />{{ label('waiverDrained') }}</label>
        <label class="flex items-start gap-2 text-xs leading-5 text-[var(--color-warning)]"><input v-model="accepted" type="checkbox" class="mt-1" required :disabled="saving" />{{ label('waiverRisk') }}</label>
        <div class="flex flex-wrap justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('back')">{{ t('common.cancel') }}</button>
          <button type="submit" data-testid="waiver-confirm" class="btn btn-danger" :disabled="!ready">{{ label(exception ? 'exceptionConfirm' : 'waiverConfirm') }} · {{ total }}</button>
        </div>
      </form>
    </template>
    <div v-if="!failure && !loading && !picked.length && (page > 1 || more)" class="flex items-center justify-end gap-3">
      <button type="button" class="btn btn-secondary" :disabled="saving || page <= 1" @click="load(page - 1)">{{ t('pagination.previous') }}</button>
      <span>{{ page }}</span>
      <button type="button" class="btn btn-secondary" :disabled="saving || !more" @click="load(page + 1)">{{ t('pagination.next') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { BalanceHold, HoldException, HoldCursor, HoldWaiverReceipt, HoldWaiverRequest, WaiverReason } from '@/api/admin/users'
import { isStepUpBlocked, isStepUpCancelled, type StepUpController } from '@/composables/useStepUp'
import { formatDateTime } from '@/utils/format'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import HoldEmpty from './HoldEmpty.vue'
import HoldRecord from './HoldRecord.vue'
import { exceptionSnapshot, waiverSnapshot } from './holdWaiver'
import { amount } from './holdAmount'

const props = defineProps<{
  userId: number; exception?: boolean; operationId: string; single?: BalanceHold; history: boolean; stepUp: StepUpController
}>()
const emit = defineEmits<{ back: []; submitting: [boolean]; released: [string] }>()
const { t } = useI18n()
const label = (key: string) => t(`admin.users.holds.${key}`)
const heading = ref<HTMLElement>()
const reasons: WaiverReason[] = ['upstream_failure', 'no_statement', 'legacy_holds', 'goodwill']
const reasonOptions = computed(() => reasons.map(value => ({ value, label: label(value) })))
const reason = ref<WaiverReason | ''>('')
const accepted = ref(false)
const drained = ref(false)
const failure = ref('')
const loading = ref(false)
const saving = ref(false)
const receipts = ref<HoldWaiverReceipt[]>([])
const rows = ref<BalanceHold[]>([])
const account = ref('')
const status = ref('')
const before = ref('')
const picked = ref<string[]>([])
const page = ref(1)
const more = ref(false)
const cursors: (HoldCursor | undefined)[] = [undefined]
const operation = ref(props.operationId)
const riskKind = ref<HoldException>()
const riskRef = ref('')
const verified = ref(false)
const riskOptions = computed(() => [...new Set(rows.value.map(r => r.exception_kind).filter((v): v is HoldException => !!v))]
  .map(value => ({ value, label: `${label(value)} (${rows.value.filter(r => r.exception_kind === value).length})` })))
const snapshot = (row: BalanceHold) => props.exception ? exceptionSnapshot(row) : waiverSnapshot(row)
const attempts = computed(() => rows.value.flatMap(row => row.attempts ?? []))
function filterOptions(field: 'account_id' | 'status', prefix: string) {
  const values = new Set(attempts.value.map(a => a[field]).filter((value): value is string => !!value))
  return [
    { value: '', label: label('waiverAny') },
    ...Array.from(values, value => ({ value, label: `${prefix}${value}` }))
  ]
}
const accountOptions = computed(() => filterOptions('account_id', '#'))
const statusOptions = computed(() => filterOptions('status', 'HTTP '))
const visible = computed(() => rows.value.filter(row =>
  (!props.exception || row.exception_kind === riskKind.value) &&
  (!before.value || (row.created_at && Date.parse(row.created_at) < Date.parse(before.value))) &&
  ((!account.value && !status.value) || row.attempts?.some(a =>
    (!account.value || a.account_id === account.value) && (!status.value || a.status === status.value)))
))
const selected = computed(() => visible.value.filter(row => props.single || picked.value.includes(row.reservation_id)))
const total = computed(() => amount(selected.value))
const available = computed(() => amount(selected.value, selected.value[0]?.available ?? ''))
const ready = computed(() => !saving.value && !failure.value && !props.history && operation.value && reason.value &&
  (!props.exception || (riskKind.value && verified.value && /^[A-Za-z0-9][A-Za-z0-9_.:-]{2,127}$/.test(riskRef.value))) &&
  selected.value.length > 0 && selected.value.length <= 100 && total.value.startsWith('$') && available.value !== '—' && drained.value && accepted.value)
watch([account, status, before, riskKind], () => { picked.value = [] })
watch([picked, reason, riskRef], () => { verified.value = accepted.value = drained.value = false }, { deep: true })
function toggleAll() {
  picked.value = selected.value.length === visible.value.length ? [] : visible.value.map(r => r.reservation_id)
}
async function load(index: number) {
  if (loading.value || saving.value) return
  loading.value = true
  account.value = status.value = before.value = riskRef.value = ''
  reason.value = props.exception ? 'legacy_holds' : ''
  picked.value = []
  try {
    if (props.history) {
      const result = await adminAPI.users.listHoldWaivers(props.userId, index)
      receipts.value = result.items
      more.value = result.more
    } else if (props.single) {
      rows.value = snapshot(props.single) ? [props.single] : []
    } else {
      const result = await adminAPI.users.scanHoldBatch({ ...cursors[index - 1], user_id: props.userId })
      operation.value = result.id
      rows.value = result.items.filter(r => r.user_id === props.userId).map(r => ({ ...r, review_snapshot: r.snapshot })).filter(snapshot)
      more.value = !!result.next
      cursors.splice(index, cursors.length, result.next)
    }
    riskKind.value = riskOptions.value[0]?.value
    page.value = index
  } catch {
    failure.value = label('failed')
  } finally {
    loading.value = false
  }
}
async function submit() {
  if (!ready.value || !reason.value) return
  const body: HoldWaiverRequest = {
    id: operation.value, reason: reason.value, expected_usd: total.value.slice(1),
    confirm_drained: drained.value, accept_cost: accepted.value,
    ...(props.exception ? { exception_kind: riskKind.value, risk_reference: riskRef.value, accept_unverified: verified.value } : {}),
    items: selected.value.map(r => ({ reservation_id: r.reservation_id, error_id: r.error_id, snapshot: snapshot(r) ?? '' }))
  }
  saving.value = true
  emit('submitting', true)
  try {
    const receipt = await props.stepUp.run(() => adminAPI.users.waiveBalanceHolds(props.userId, body))
    if (receipt.id !== body.id || receipt.user_id !== props.userId || receipt.amount_usd !== body.expected_usd ||
        receipt.reason !== body.reason || receipt.risk_reference !== body.risk_reference || receipt.reservation_ids.length !== body.items.length ||
        !body.items.every(item => receipt.reservation_ids.includes(item.reservation_id))) throw new Error('Unconfirmed waiver')
    emit('released', receipt.id)
  } catch (err) {
    if (isStepUpCancelled(err)) return
    const code = (err as { reason?: string } | null)?.reason
    if (isStepUpBlocked(err)) failure.value = t('stepUp.notEnabled')
    else if (code === 'HOLD_ACTIVITY_BUSY') failure.value = label('activityBusy')
    else if (code === 'HOLD_ACTIVITY_UNAVAILABLE') failure.value = label('activityUnavailable')
    else failure.value = `${label('waiverUnknown')} · ${body.id}`
  } finally {
    saving.value = false
    emit('submitting', false)
  }
}
onMounted(() => { heading.value?.focus(); void load(1) })
onBeforeUnmount(() => props.stepUp.onCancel())
</script>
