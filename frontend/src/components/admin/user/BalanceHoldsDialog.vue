<template>
  <BaseDialog :show="true" :title="batchMode ? label('batchTitle') : target ? `${label('details')} · #${target}` : label('alerts')" width="wide"
    :z-index="zIndex" :close-on-escape="!submitting" :show-close-button="!submitting" @close="close">
    <HoldBatchReview v-if="batchMode && !readOnly && !userId" :step-up="stepUp" :can-write="canWriteBatches" :open-late="openLate" @back="leaveBatch"
      @submitting="submitting = $event" @changed="emit('changed')" />
    <div v-else class="space-y-3 text-sm">
      <div class="flex flex-wrap items-center justify-end gap-2">
        <button v-if="target && !userId" type="button" class="btn btn-secondary" :disabled="submitting" @click="back">{{ label('back') }}</button>
        <span class="min-w-0 flex-1 text-xs text-[var(--color-text-secondary)]" :class="{ 'basis-full sm:basis-0': !target }">{{ label(!target ? 'aged' : mode === 'redis' ? 'readonly' : mode) }}</span>
        <button v-if="!target && !userId && !readOnly" type="button" data-testid="open-hold-batches" class="btn btn-secondary"
          :disabled="busy || submitting" @click="openBatch(false)">{{ label('batchTitle') }}</button>
        <button type="button" class="btn btn-secondary" :disabled="busy || submitting" @click="load(page)">{{ t('common.refresh') }}</button>
      </div>
      <div v-if="!target && patrol && (patrol.late_charges_24h || patrol.aged || patrol.pending || patrol.blocked_users || patrol.conflicts || patrol.elevated_users || patrol.critical_users)" role="status"
        class="space-y-1 rounded-lg bg-[var(--color-surface-soft)] px-3 py-2 text-xs tabular-nums [overflow-wrap:anywhere]">
        <div class="flex flex-wrap justify-between gap-2">
          <strong>{{ label('patrol') }} · {{ patrol.aged }} · {{ usd(patrol.aged_usd) }}</strong>
          <span class="text-[var(--color-text-secondary)]">{{ formatDateTime(new Date(patrol.sampled_at * 1000).toISOString()) }}</span>
        </div>
        <div class="flex flex-wrap gap-x-4 gap-y-1">
          <span>{{ label('missing') }} {{ patrol.missing_proof }} · {{ usd(patrol.missing_usd) }}</span>
          <span>{{ label('pending') }} {{ patrol.pending }}</span>
          <span>{{ label('repeated') }} {{ patrol.repeated }}</span>
          <span>{{ label('blockedWallets') }} {{ patrol.blocked_users }}</span>
        </div>
        <div v-if="patrol.conflicts || patrol.elevated_users || patrol.critical_users" class="flex flex-wrap gap-x-4 gap-y-1 font-medium">
          <span v-if="patrol.conflicts" class="text-[var(--color-danger)]">{{ label('isolated') }} {{ patrol.conflicts }} · {{ patrol.conflict_usd ? usd(patrol.conflict_usd) : '—' }}</span>
          <span v-if="patrol.critical_users" class="text-[var(--color-danger)]">{{ label('criticalPressure') }} {{ patrol.critical_users }}</span>
          <span v-if="patrol.elevated_users">{{ label('elevatedPressure') }} {{ patrol.elevated_users }}</span>
        </div>
        <button v-if="patrol.late_charges_24h && !readOnly && !userId" type="button" data-testid="open-late-charges"
          class="btn btn-secondary max-w-full flex-wrap text-xs" @click="openBatch(true)">
          {{ label('lateRecent') }} · {{ patrol.late_charges_24h }}
        </button>
        <div v-if="patrol.attention_users?.length" class="flex flex-wrap items-center gap-2">
          <span>{{ label('priorityUsers') }}</span>
          <button v-for="uid in patrol.attention_users" :key="uid" type="button" class="btn btn-secondary text-xs"
            :aria-label="`${label('details')} #${uid}`" @click="inspect(uid)">#{{ uid }}</button>
        </div>
      </div>
      <p v-if="notice" role="status" class="text-[var(--color-success)]">{{ notice }}</p>
      <p v-if="failure" role="alert" class="text-[var(--color-danger)]">{{ failure }}</p>
      <p v-if="busy" role="status">{{ label('loading') }}</p>
      <p v-else-if="!failure && !alerts.length && !rows.length" class="py-6 text-center text-[var(--color-text-secondary)]">{{ label(!target && (patrol?.attention_users?.length || patrol?.late_charges_24h) ? 'noAged' : 'empty') }}</p>
      <ul v-else class="divide-y divide-[var(--color-border-subtle)]">
        <li v-for="a in alerts" :key="a.user_id">
          <button type="button" class="grid w-full grid-cols-2 items-center gap-2 rounded-lg py-3 text-left tabular-nums hover:bg-[var(--color-surface-soft)] sm:grid-cols-4" @click="inspect(a.user_id)">
            <span class="font-semibold text-[var(--color-primary)]">#{{ a.user_id }} · {{ label('details') }}</span>
            <span class="min-w-0 break-all"><small>{{ label('amount') }} ({{ a.count }})</small><br>{{ usd(a.amount) }}</span>
            <span class="min-w-0 break-all"><small>{{ t('admin.users.availableBalance') }}</small><br>{{ usd(a.available) }}</span>
            <span><small>{{ label('oldest') }}</small><br>{{ formatDateTime(a.oldest) }}</span>
          </button>
        </li>
        <li v-for="row in rows" :key="row.reservation_id" class="space-y-2 py-3 [overflow-wrap:anywhere]">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <strong class="tabular-nums">{{ usd(row.amount_usd) }}</strong>
            <span class="text-xs font-medium">{{ label(row.disposition) }}</span>
            <span class="text-xs text-[var(--color-text-secondary)]">{{ label(row.expires_at ? 'expires' : 'created') }} · {{ formatDateTime(row.expires_at || row.created_at || '') }}</span>
          </div>
          <div class="space-y-1 text-xs text-[var(--color-text-secondary)]">
            <p>{{ label('id') }} · <code>{{ row.reservation_id }}</code></p>
            <p v-if="row.gateway_request_id">{{ label('request') }} · <code>{{ row.gateway_request_id }}</code></p>
            <p v-if="row.error_id">#{{ row.error_id }} · {{ row.path }} · HTTP {{ row.status }}</p>
            <p v-if="row.conflict_reason" class="font-medium text-[var(--color-danger)]">{{ label('conflictCause') }} · {{ label(row.conflict_reason) }}</p>
            <p v-if="row.provider_check && row.provider_check !== row.disposition && row.provider_check !== row.conflict_reason">{{ label(row.provider_check) }}</p>
            <p v-for="(a, i) in row.attempts" :key="i">{{ label('account') }} #{{ a.account_id || '—' }} · {{ a.status || '—' }} · {{ label('upstream') }} <code>{{ a.request_id || '—' }}</code>
              <span v-if="a.provider_status"> · {{ label(`statement_${a.provider_status}`) }} · <code>{{ a.provider_ref }}</code></span>
            </p>
          </div>
          <template v-if="!readOnly && mode === 'postgres' && row.reviewable && row.review_snapshot && !row.conflict_reason">
            <button v-if="selected !== row.reservation_id" type="button" class="btn btn-secondary" :disabled="submitting" @click="select(row.reservation_id)">{{ label('review') }}</button>
            <form v-else class="space-y-3 rounded-lg bg-[var(--color-surface-soft)] p-3" @submit.prevent="approve(row)">
              <p class="text-[var(--color-warning)]">{{ label(row.disposition === 'local_review' ? 'notSent' : 'unbilled') }}</p>
              <label class="block">{{ label('evidence') }}
                <input v-model.trim="reference" class="input mt-1" required maxlength="128" :disabled="submitting" autocomplete="off" />
                <span class="text-xs text-[var(--color-text-secondary)]">{{ label('format') }}</span>
              </label>
              <label class="flex items-start gap-2"><input v-model="confirmed" type="checkbox" required class="mt-1" :disabled="submitting" />{{ label('confirm') }}</label>
              <div class="flex flex-wrap justify-end gap-2">
                <button type="button" class="btn btn-secondary" :disabled="submitting" @click="select('')">{{ t('common.cancel') }}</button>
                <button type="submit" class="btn btn-danger" :disabled="!ready">{{ label('release') }}</button>
              </div>
            </form>
          </template>
        </li>
      </ul>
    </div>
    <template v-if="!batchMode" #footer>
      <div class="flex w-full items-center justify-end gap-3">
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
import HoldBatchReview from './HoldBatchReview.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { isStepUpBlocked, isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { formatDateTime } from '@/utils/format'

const props = withDefaults(defineProps<{ userId?: number; readOnly?: boolean; zIndex?: number }>(), { zIndex: 50 })
const emit = defineEmits(['close', 'changed'])
const { t } = useI18n()
const label = (key: string) => t(`admin.users.holds.${key}`)
const usd = (value: string) => value.startsWith('-') ? `-$${value.slice(1)}` : `$${value}`
const stepUp = useStepUp()
const target = ref<number>()
const canWriteBatches = ref(false)
const batchMode = ref(false)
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
    } else {
      const data = await adminAPI.users.holdAlerts(next)
      if (generation !== version) return
      canWriteBatches.value = data.batches_enabled === true
      patrol.value = data.patrol
      alerts.value = data.items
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
    notice.value = label('released')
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
  void load(1)
}, { immediate: true })
onBeforeUnmount(() => {
  version++
  stepUp.onCancel()
})
</script>
