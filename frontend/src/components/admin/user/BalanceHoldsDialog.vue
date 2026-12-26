<template>
  <BaseDialog :show="true" :title="batchMode ? label('batchTitle') : target ? `${label('details')} · #${target}` : label('alerts')" width="wide"
    :z-index="zIndex" :close-on-escape="!submitting" :show-close-button="!submitting" @close="close">
    <HoldBatchReview v-if="batchMode && !readOnly && !userId" class="hold-controls" :step-up="stepUp" :can-write="canWriteBatches" :open-late="openLate" @back="leaveBatch" @inspect="inspectFromBatch"
      @submitting="submitting = $event" @changed="emit('changed')" />
    <HoldWaiver v-else-if="waiverView && target && !readOnly" class="hold-controls" :key="target" :user-id="target"
      :exception="waiverView === 'exception'" :operation-id="waiverID" :single="waiverRow" :history="waiverView === 'history'" :step-up="stepUp"
      @submitting="submitting = $event" @back="leaveWaiver" @released="onWaived" />
    <div v-else class="hold-controls space-y-4 text-sm tabular-nums [overflow-wrap:anywhere]">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <form v-if="!target" class="flex w-full min-w-0 flex-wrap items-center gap-2 sm:w-auto" @submit.prevent="searchWallet">
          <Select
            v-model="scope"
            class="w-full min-w-0 sm:w-[200px]"
            data-testid="hold-scope"
            :aria-label="label('scope')"
            :options="scopeOptions"
            :disabled="busy"
            @change="load(1)"
          />
          <div class="flex min-w-0 flex-1 items-center gap-2 sm:flex-none">
            <input v-model.trim="walletQuery" class="input min-w-0 flex-1 sm:w-28 sm:flex-none lg:w-36" type="search" inputmode="numeric" pattern="[1-9][0-9]*" maxlength="16"
              :placeholder="label('walletID')" :aria-label="label('walletID')" data-testid="hold-user-id" :disabled="busy" @search="searchWallet" />
            <button type="submit" class="btn btn-secondary shrink-0" data-testid="hold-search" :disabled="busy">
              <Icon name="search" size="md" aria-hidden="true" />{{ t('common.search') }}
            </button>
            <button v-if="walletFilter" type="button" class="btn btn-ghost shrink-0" :disabled="busy" @click="clearWallet">{{ t('common.clear') }}</button>
          </div>
        </form>
        <div v-else class="flex min-w-0 flex-wrap items-center gap-2 text-xs text-[var(--color-text-secondary)]">
          <button v-if="!userId" type="button" class="btn btn-ghost" :disabled="submitting" @click="back">
            <Icon name="arrowLeft" size="md" aria-hidden="true" />{{ label('back') }}
          </button>
          <span v-if="!busy && !failure">{{ label(mode === 'redis' ? 'readonly' : mode) }}</span>
        </div>
        <div class="ml-auto flex flex-wrap items-center justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="busy || submitting" @click="load(page)">
            <Icon name="refresh" size="md" aria-hidden="true" />{{ t('common.refresh') }}
          </button>
          <button v-if="target && !readOnly && hasWaiverHistory" type="button" class="btn btn-secondary" data-testid="waiver-history"
            :disabled="busy || submitting" @click="waiverView = 'history'">{{ label('waiverHistory') }}</button>
          <button v-if="target && !readOnly && waiverID" type="button" class="btn btn-secondary" data-testid="exception-bulk"
            :disabled="busy || submitting" @click="openWaiver(undefined, true)">{{ label('exceptionTitle') }}</button>
          <button v-if="target && !readOnly && waiverID" type="button" class="btn btn-primary" data-testid="waiver-bulk"
            :disabled="busy || submitting" @click="openWaiver()">{{ label('waiverBulk') }}</button>
          <button v-if="!target && !userId && !readOnly" type="button" data-testid="open-hold-batches" class="btn btn-primary"
            :disabled="busy || submitting" @click="openBatch(false)">{{ label('batchTitle') }}</button>
        </div>
      </div>
      <div v-if="!target && !walletFilter && patrol && (patrol.late_charges_24h || patrol.aged || patrol.pending || patrol.blocked_users || patrol.conflicts || patrol.elevated_users || patrol.critical_users)"
        role="status" class="space-y-3 rounded-xl bg-[var(--color-surface-soft)] p-4 text-xs">
        <dl class="patrol-grid">
          <div>
            <dt>{{ label('patrol') }}</dt>
            <dd>{{ patrol.aged }}</dd>
            <dd>{{ usd(patrol.aged_usd) }}</dd>
          </div>
          <div>
            <dt>{{ label('missing') }}</dt>
            <dd>{{ patrol.missing_proof }}</dd>
            <dd>{{ usd(patrol.missing_usd) }}</dd>
          </div>
          <div>
            <dt>{{ label('pending') }}</dt>
            <dd>{{ patrol.pending }}</dd>
            <dd>{{ label('repeated') }} {{ patrol.repeated }}</dd>
          </div>
          <div>
            <dt>{{ label('blockedWallets') }}</dt>
            <dd :class="{ blocked: patrol.blocked_users }">{{ patrol.blocked_users }}</dd>
          </div>
        </dl>
        <div v-if="patrol.marked_review || patrol.unresolved_day" class="flex flex-wrap gap-x-4 gap-y-1 text-[var(--color-warning)]">
          <span v-if="patrol.marked_review">{{ label('markedReview') }} · {{ patrol.marked_review }}</span>
          <span v-if="patrol.unresolved_day">{{ label('unresolvedDay') }} · {{ patrol.unresolved_day }}</span>
        </div>
        <div v-if="patrol.conflicts || patrol.elevated_users || patrol.critical_users || patrol.attention_users?.length || patrol.late_charges_24h"
          class="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--color-border)] pt-3">
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <span v-if="patrol.conflicts" class="font-medium text-[var(--color-danger)]">{{ label('isolated') }} {{ patrol.conflicts }} · {{ patrol.conflict_usd ? usd(patrol.conflict_usd) : '—' }}</span>
            <span v-if="patrol.critical_users" class="font-medium text-[var(--color-danger)]">{{ label('criticalPressure') }} {{ patrol.critical_users }}</span>
            <span v-if="patrol.elevated_users">{{ label('elevatedPressure') }} {{ patrol.elevated_users }}</span>
          </div>
          <div class="ml-auto flex flex-wrap items-center justify-end gap-2">
            <button v-if="patrol.late_charges_24h && !readOnly && !userId" type="button" data-testid="open-late-charges"
              class="btn btn-secondary" @click="openBatch(true)">{{ label('lateRecent') }} · {{ patrol.late_charges_24h }}</button>
            <span v-if="patrol.attention_users?.length">{{ label('priorityUsers') }}</span>
            <button v-for="uid in patrol.attention_users" :key="uid" type="button" class="btn btn-secondary"
              :aria-label="`${label('details')} #${uid}`" @click="inspect(uid)">#{{ uid }}</button>
          </div>
        </div>
      </div>
      <div v-if="!target && !busy && !failure" class="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--color-text-secondary)]">
        <span v-if="totalUsers != null">{{ label('batchUsers') }} · {{ totalUsers }}<span v-if="walletFilter"> · #{{ walletFilter }}</span></span>
        <span v-if="patrol" class="ml-auto">{{ label('sampled') }} {{ formatDateTime(new Date(patrol.sampled_at * 1000).toISOString()) }}</span>
      </div>
      <p v-if="notice" role="status" class="text-[var(--color-success)]">{{ notice }}</p>
      <p v-if="failure" role="alert" class="text-[var(--color-danger)]">{{ failure }}</p>
      <p v-if="busy" role="status" class="py-6 text-center">{{ label('loading') }}</p>
      <HoldEmpty v-else-if="!failure && !alerts.length && !rows.length">
        {{ label(!target && scope === 'aged' ? 'noAged' : 'empty') }}
      </HoldEmpty>
      <div v-else-if="alerts.length">
        <div class="wallet-grid wallet-heading" aria-hidden="true">
          <span>{{ t('admin.users.columns.user') }}</span><span>{{ label('batchCount') }}</span>
          <span>{{ label('amount') }}</span><span>{{ t('admin.users.availableBalance') }}</span><span>{{ label('oldest') }}</span>
        </div>
        <ul class="divide-y divide-[var(--color-border-subtle)]">
          <li v-for="a in alerts" :key="a.user_id">
            <button type="button" class="wallet-grid wallet-row" @click="inspect(a.user_id)">
              <span class="font-semibold text-[var(--color-primary)]"><span class="sr-only">{{ label('details') }}</span>#{{ a.user_id }}</span>
              <span class="wallet-count">
                <span class="mr-1 sm:sr-only">{{ label('batchCount') }}</span>{{ a.count }}
                <span v-if="a.inconsistent" class="block text-xs text-[var(--color-danger)]">{{ label('inconsistent_total') }}</span>
                <span v-else-if="scope === 'all' && a.aged_count != null" class="block text-xs text-[var(--color-text-secondary)]">
                  {{ a.aged_count ? `${label('agedCount')} ${a.aged_count}` : label('recent') }}
                </span>
              </span>
              <span class="wallet-amount"><span class="wallet-label sm:sr-only">{{ label('amount') }}</span>{{ usd(a.amount) }}</span>
              <span class="wallet-available" :class="{ 'font-semibold text-[var(--color-danger)]': Number(a.available) <= 0 }">
                <span class="wallet-label sm:sr-only">{{ t('admin.users.availableBalance') }}</span>{{ usd(a.available) }}
              </span>
              <span class="wallet-date"><span class="mr-1 sm:sr-only">{{ label('oldest') }} </span>{{ a.oldest ? formatDateTime(a.oldest) : '—' }}</span>
              <Icon name="chevronRight" size="sm" class="wallet-arrow" aria-hidden="true" />
            </button>
          </li>
        </ul>
      </div>
      <ul v-else class="divide-y divide-[var(--color-border-subtle)] border-t border-[var(--color-border-subtle)]">
        <HoldRecord v-for="row in rows" :key="row.reservation_id" :row="row">
          <template #actions>
            <button v-if="!readOnly && waiverID && exceptionSnapshot(row)" type="button" data-testid="exception-single"
              class="btn btn-secondary" :disabled="submitting" @click="openWaiver(row, true)">{{ label('exceptionSingle') }}</button>
            <div v-else-if="(canReview(row) || (waiverID && waiverSnapshot(row))) && selected !== row.reservation_id" class="ml-auto flex flex-wrap justify-end gap-2">
              <button v-if="canReview(row)" type="button" class="btn btn-secondary" :disabled="submitting" @click="select(row.reservation_id)">{{ label('review') }}</button>
              <button v-if="waiverID && waiverSnapshot(row)" type="button" class="btn btn-secondary" data-testid="waiver-single" :disabled="submitting" @click="openWaiver(row)">{{ label('waiverSingle') }}</button>
            </div>
          </template>
          <form v-if="selected === row.reservation_id && canReview(row)" class="space-y-3 rounded-xl bg-[var(--color-surface-soft)] p-4" @submit.prevent="approve(row)">
            <div class="flex flex-wrap items-center justify-between gap-2 tabular-nums">
              <strong>#{{ target }} · {{ label('amount') }} {{ usd(row.amount_usd) }}</strong>
              <p v-if="row.available">{{ label('batchAvailable') }} {{ amount([row], row.available) }}</p>
            </div>
            <p class="text-xs text-[var(--color-warning)]">{{ label(row.disposition === 'local_review' ? 'notSent' : 'unbilled') }}</p>
            <label class="block">{{ label('evidence') }}
              <input v-model.trim="reference" class="input mt-1" required maxlength="128" :disabled="submitting" autocomplete="off" />
              <span class="mt-1 block text-xs text-[var(--color-text-secondary)]">{{ label('format') }}</span>
            </label>
            <label class="flex items-start gap-2"><input v-model="confirmed" type="checkbox" required class="mt-1" :disabled="submitting" />{{ label('confirm') }}</label>
            <div class="flex flex-wrap justify-end gap-2">
              <button type="button" class="btn btn-secondary" :disabled="submitting" @click="select('')">{{ t('common.cancel') }}</button>
              <button type="submit" class="btn btn-danger" :disabled="!ready">{{ label('release') }}</button>
            </div>
          </form>
        </HoldRecord>
      </ul>
    </div>
    <template v-if="!batchMode && !waiverView && (more || page > 1)" #footer>
      <div class="hold-controls flex w-full items-center justify-end gap-3 text-sm tabular-nums">
        <button type="button" class="btn btn-secondary" :disabled="page <= 1 || busy || submitting" @click="load(page - 1)">{{ t('pagination.previous') }}</button>
        <span>{{ page }}</span>
        <button type="button" class="btn btn-secondary" :disabled="!more || busy || submitting" @click="load(page + 1)">{{ t('pagination.next') }}</button>
      </div>
    </template>
    <TotpStepUpDialog :controller="stepUp" />
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { BalanceHold, BalanceHoldApproval, HoldAlert, HoldMode, HoldPatrol } from '@/api/admin/users'
import HoldWaiver from './HoldWaiver.vue'
import Icon from '@/components/icons/Icon.vue'
import HoldEmpty from './HoldEmpty.vue'
import HoldRecord from './HoldRecord.vue'
import { waiverSnapshot, exceptionSnapshot } from './holdWaiver'
import { amount, usd } from './holdAmount'
import HoldBatchReview from './HoldBatchReview.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { isStepUpBlocked, isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { formatDateTime } from '@/utils/format'

const props = withDefaults(defineProps<{ userId?: number; readOnly?: boolean; zIndex?: number }>(), { zIndex: 50 })
const emit = defineEmits(['close', 'changed'])
const { t } = useI18n()
const label = (key: string) => t(`admin.users.holds.${key}`)
const stepUp = useStepUp()
const target = ref<number>()
const canWriteBatches = ref(false)
const batchMode = ref(false)
const waiverID = ref('')
const hasWaiverHistory = ref(false)
const waiverView = ref<'release' | 'history' | 'exception'>()
const waiverRow = ref<BalanceHold>()
function openWaiver(row?: BalanceHold, exception = false) {
  select('')
  waiverRow.value = row
  waiverView.value = exception ? 'exception' : 'release'
}
function leaveWaiver() {
  waiverView.value = undefined
  void load(page.value)
}
function onWaived(id: string) {
  waiverView.value = undefined
  notice.value = `${label('waiverDone')} · ${id}`
  emit('changed')
  void load(1, true)
}
const openLate = ref(false)
function openBatch(late: boolean) {
  openLate.value = late
  batchMode.value = true
}
function leaveBatch() {
  batchMode.value = false
  void load(page.value)
}
const rows = ref<BalanceHold[]>([])
const patrol = ref<HoldPatrol>()
const alerts = ref<HoldAlert[]>([])
const scope = ref<'all' | 'aged'>('all')
const scopeOptions = computed(() => [
  { value: 'all', label: label('allHolds') },
  { value: 'aged', label: label('aged') }
])
const walletQuery = ref('')
const walletFilter = ref<number>()
const totalUsers = ref<number>()
const mode = ref<HoldMode>('postgres')
const page = ref(1)
const more = ref(false)
const busy = ref(false)
const submitting = ref(false)
const selected = ref('')
const confirmed = ref(false)
const reference = ref('')
const failure = ref('')
const notice = ref('')
const ready = computed(() => !submitting.value && confirmed.value && /^[A-Za-z0-9][A-Za-z0-9_.:-]{2,127}$/.test(reference.value))
let version = 0
let alertPage = 1

function searchWallet() {
  if (busy.value) return
  const id = Number(walletQuery.value)
  if (walletQuery.value && (!Number.isSafeInteger(id) || id <= 0)) return
  walletFilter.value = id || undefined
  void load(1)
}
function clearWallet() {
  walletQuery.value = ''
  searchWallet()
}
function inspectFromBatch(id: number) {
  batchMode.value = false
  inspect(id)
}
function canReview(row: BalanceHold) {
  return !props.readOnly && mode.value === 'postgres' && row.reviewable && row.review_snapshot && !row.conflict_reason
}
function select(id: string) {
  selected.value = id
  confirmed.value = false
  reference.value = ''
}
async function load(next: number, preserveNotice = false) {
  const generation = ++version
  select('')
  failure.value = ''
  if (!preserveNotice) notice.value = ''
  busy.value = true
  canWriteBatches.value = false
  more.value = false
  waiverRow.value = undefined
  hasWaiverHistory.value = false
  waiverID.value = ''
  rows.value = []
  patrol.value = undefined
  alerts.value = []
  page.value = next
  try {
    if (target.value) {
      const data = await adminAPI.users.holdDetails(target.value, next, !props.userId)
      if (generation !== version) return
      rows.value = data.items
      more.value = data.more
      mode.value = data.mode
      if (data.mode === 'postgres' && !props.readOnly) {
        hasWaiverHistory.value = data.waiver_history === true || !!data.waiver_id
        waiverID.value = data.waiver_id ?? ''
      }
    } else {
      const data = await adminAPI.users.holdAlerts(next, scope.value, walletFilter.value)
      if (generation !== version) return
      canWriteBatches.value = data.batches_enabled === true
      patrol.value = data.patrol
      alerts.value = data.items
      totalUsers.value = data.total_users
      more.value = data.more
    }
  } catch (err) {
    if (generation === version) failure.value = label((err as { status?: number })?.status === 429 ? 'scanBusy' : 'failed')
  } finally {
    if (generation === version) busy.value = false
  }
}
function inspect(id: number) {
  alertPage = page.value
  target.value = id
  void load(1)
}
function back() {
  target.value = undefined
  void load(alertPage)
}
function close() {
  if (!submitting.value) emit('close')
}
async function approve(row: BalanceHold) {
  const uid = target.value
  if (!uid || !ready.value || selected.value !== row.reservation_id || props.readOnly || !row.reviewable || !row.review_snapshot || row.conflict_reason) return
  const generation = version
  const proof: BalanceHoldApproval = {
    gateway_request_id: row.gateway_request_id, error_id: row.error_id, amount_usd: row.amount_usd,
    kind: row.disposition === 'local_review' ? 'confirmed_not_sent' : 'provider_confirmed_unbilled',
    reference: reference.value, confirm_drained: true, snapshot: row.review_snapshot
  }
  submitting.value = true
  failure.value = ''
  try {
    const receipt = await stepUp.run(() => adminAPI.users.approveHold(uid, row.reservation_id, proof))
    if (generation !== version) return
    if (!receipt.released || receipt.reservation_id !== row.reservation_id) throw new Error('Unconfirmed release')
    notice.value = `${label('released')} · ${usd(row.amount_usd)} · ${proof.reference}`
    emit('changed')
    await load(page.value, true)
  } catch (err) {
    if (generation !== version || isStepUpCancelled(err)) return
    failure.value = isStepUpBlocked(err) ? t('stepUp.notEnabled') : label('releaseFailed')
    select('')
  } finally {
    submitting.value = false
  }
}
watch(() => props.userId, (id) => {
  stepUp.onCancel()
  batchMode.value = false
  target.value = id
  waiverView.value = undefined
  void load(1)
}, { immediate: true })
onBeforeUnmount(() => {
  version++
  stepUp.onCancel()
})
</script>

<style scoped>
/* Match the shared Select trigger without changing other console dialogs. */
.hold-controls { --hold-control-height: 42px; }
.hold-controls :deep(.btn) { min-height: var(--hold-control-height); }
.hold-controls :deep(.input),
.hold-controls :deep(.select-trigger) { height: var(--hold-control-height); }
@media (hover: none), (pointer: coarse) {
  .hold-controls { --hold-control-height: 44px; }
}
.patrol-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
  color: var(--color-text-secondary);
}
.patrol-grid dd:first-of-type {
  color: var(--color-text-primary);
  margin: 4px 0;
  font-size: 20px;
  font-weight: 600;
  line-height: 1.3;
}
.patrol-grid dd.blocked { color: var(--color-danger); }
.wallet-grid {
  display: grid;
  grid-template-columns: minmax(4rem, .75fr) minmax(5rem, .9fr) 1.55fr 1.8fr 1.65fr 16px;
  align-items: center;
  gap: 8px 12px;
  padding: 0 12px;
  text-align: right;
}
.wallet-grid > :first-child { text-align: left; }
.wallet-heading {
  min-height: 36px;
  font-size: 12px;
  color: var(--color-text-secondary);
  background: var(--color-surface-soft);
  border-radius: 8px;
}
.wallet-row { width: 100%; min-height: 48px; padding-block: 10px; }
.wallet-row:hover { background: var(--color-surface-soft); }
.wallet-row:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
.wallet-date, .wallet-arrow { color: var(--color-text-secondary); }
.wallet-date { font-size: 12px; }
.wallet-label { color: var(--color-text-secondary); font-size: 12px; font-weight: 400; }
@media (max-width: 639px) {
  .patrol-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .wallet-heading { display: none; }
  .wallet-row { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 16px; padding: 12px 0; }
  .wallet-count { font-size: 12px; }
  .wallet-arrow { grid-area: 1 / 3; }
  .wallet-amount { grid-area: 2 / 1; text-align: left; }
  .wallet-available { grid-area: 2 / 2 / 3 / 4; }
  .wallet-label { display: block; margin-bottom: 2px; }
  .wallet-date { grid-column: 1 / -1; text-align: left; }
}
</style>
