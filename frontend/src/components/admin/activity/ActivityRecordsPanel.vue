<template>
  <section class="activity-records" :aria-label="title">
    <header class="records-heading">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
        <p>{{ t('admin.activities.records.description') }}</p>
      </div>
      <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadRecords">
        <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
        {{ t('activityCenter.refresh') }}
      </button>
    </header>

    <form class="records-filters glass-panel" @submit.prevent="applyFilters">
      <div class="records-filter-grid">
        <label class="records-field records-search"><span class="input-label">{{ t('admin.activities.records.search') }}</span><input v-model="draft.search" data-testid="record-search" type="search" maxlength="200" class="form-input" :placeholder="t('admin.activities.records.searchPlaceholder')" /></label>
        <div class="records-field">
          <label :for="`${instanceId}-source`" class="input-label">{{ t('admin.activities.records.rechargeSource') }}</label>
          <Select :id="`${instanceId}-source`" v-model="draft.recharge_source" data-testid="record-recharge-source" :options="rechargeSourceOptions" :aria-label="t('admin.activities.records.rechargeSource')" :aria-describedby="`${instanceId}-source-hint`" :searchable="false" />
        </div>
        <div class="records-field">
          <label :for="`${instanceId}-status`" class="input-label">{{ t('admin.activities.records.statusFilter') }}</label>
          <Select :id="`${instanceId}-status`" v-model="draft.user_status" data-testid="record-user-status" :options="userStatusOptions" :aria-label="t('admin.activities.records.statusFilter')" :searchable="false" />
        </div>
        <label class="records-field"><span class="input-label">{{ t('admin.activities.startsAt') }}</span><input v-model="draft.start_time" data-testid="record-start" class="form-input" type="datetime-local" step="1" /></label>
        <label class="records-field"><span class="input-label">{{ t('admin.activities.endsAt') }}</span><input v-model="draft.end_time" data-testid="record-end" class="form-input" type="datetime-local" step="1" /></label>
        <div v-if="kind === 'lottery'" class="records-field">
          <label :for="`${instanceId}-result`" class="input-label">{{ t('admin.activities.records.rewardResult') }}</label>
          <Select :id="`${instanceId}-result`" v-model="draft.reward_result" data-testid="record-reward-result" :options="rewardResultOptions" :aria-label="t('admin.activities.records.rewardResult')" :searchable="false" />
        </div>
        <div class="records-filter-actions" :class="{ 'records-filter-actions-wide': kind === 'benefit' }">
          <button type="button" class="btn btn-secondary" data-testid="record-reset" @click="resetFilters">{{ t('common.reset') }}</button>
          <button type="submit" class="btn btn-primary" data-testid="record-submit">{{ t('common.search') }}</button>
        </div>
      </div>
      <div class="records-filter-tools">
        <div class="records-presets" role="group" :aria-label="t('admin.activities.records.timePresets')">
          <span>{{ t('admin.activities.records.timePresets') }}</span>
          <button v-for="preset in timePresets" :key="preset.hours" type="button" class="records-preset" :aria-pressed="selectedPreset === preset.hours" @click="applyTimePreset(preset.hours)">{{ t(`admin.activities.records.${preset.label}`) }}</button>
        </div>
        <button type="button" class="btn btn-ghost btn-sm records-advanced-toggle" data-testid="record-advanced-toggle" :aria-expanded="advancedOpen" :aria-controls="`${instanceId}-advanced`" @click="advancedOpen = !advancedOpen">
          {{ t('admin.activities.records.advancedFilters') }}<Icon name="chevronDown" size="sm" :class="{ 'records-chevron-open': advancedOpen }" aria-hidden="true" />
        </button>
      </div>
      <Transition name="records-disclosure">
        <div v-show="advancedOpen" :id="`${instanceId}-advanced`" class="records-filter-grid records-advanced">
          <label class="records-field"><span class="input-label">{{ t('admin.activities.records.minAmount') }}</span><input v-model="draft.min_amount" data-testid="record-min" class="form-input" type="text" inputmode="decimal" maxlength="30" /></label>
          <label class="records-field"><span class="input-label">{{ t('admin.activities.records.maxAmount') }}</span><input v-model="draft.max_amount" data-testid="record-max" class="form-input" type="text" inputmode="decimal" maxlength="30" /></label>
          <label class="records-field"><span class="input-label">{{ t('admin.activities.records.minTotalRecharged') }}</span><input v-model="draft.min_total_recharged" data-testid="record-total-min" class="form-input" type="text" inputmode="decimal" maxlength="30" /></label>
          <label class="records-field"><span class="input-label">{{ t('admin.activities.records.maxTotalRecharged') }}</span><input v-model="draft.max_total_recharged" data-testid="record-total-max" class="form-input" type="text" inputmode="decimal" maxlength="30" /></label>
        </div>
      </Transition>
      <div class="records-filter-hints"><p>{{ t('admin.activities.records.timeHint') }}</p><p :id="`${instanceId}-source-hint`">{{ t('admin.activities.records.rechargeSourceHint') }}</p></div>
    </form>

    <div v-if="filterError" role="alert" class="records-error">{{ filterError }}</div>
    <div v-if="loadError" role="alert" class="records-error records-error-actions">
      <span>{{ t('admin.activities.records.loadFailed') }}</span>
      <button type="button" class="btn btn-secondary btn-sm" data-testid="record-retry" @click="loadRecords">{{ t('common.retry') }}</button>
    </div>

    <div class="records-table-panel" :aria-busy="loading">
      <p class="records-stat-hint">{{ t('admin.activities.records.statisticsHint') }}</p>
      <div class="records-scroll" tabindex="0" :aria-label="title">
        <table class="records-table">
          <thead><tr>
            <th scope="col" :aria-sort="ariaSort('user_id')"><button type="button" class="records-sort" data-testid="record-sort-user_id" :aria-label="sortLabel('userId')" @click="changeSort('user_id')">{{ t('admin.activities.records.user') }}<span aria-hidden="true">{{ sortIcon('user_id') }}</span></button></th>
            <th scope="col">{{ t('admin.activities.records.activity') }}</th>
            <th scope="col" :aria-sort="ariaSort('created_at')"><button type="button" class="records-sort" data-testid="record-sort-created_at" :aria-label="sortLabel('createdAt')" @click="changeSort('created_at')">{{ t('admin.activities.records.createdAt') }}<span aria-hidden="true">{{ sortIcon('created_at') }}</span></button></th>
            <th v-for="column in columns" :key="column.field" scope="col" :aria-sort="ariaSort(column.field)">
              <button v-if="isSortable(column.field)" type="button" class="records-sort" :data-testid="`record-sort-${column.field}`" :aria-label="t('admin.activities.records.sortBy', { field: column.label })" @click="changeSort(column.field)">{{ column.label }}<span aria-hidden="true">{{ sortIcon(column.field) }}</span></button>
              <template v-else>{{ column.label }}</template>
            </th>
            <th scope="col" class="records-action-column">{{ t('common.actions') }}</th>
          </tr></thead>
          <tbody>
            <tr v-if="loading"><td :colspan="columns.length + 4" class="records-empty" role="status">{{ t('common.loading') }}</td></tr>
            <tr v-else-if="!records.length && !loadError"><td :colspan="columns.length + 4" class="records-empty">{{ t('admin.activities.records.empty') }}</td></tr>
            <tr v-for="record in records" v-else :key="record.id">
              <td><div class="records-user"><strong>{{ userName(record) }}</strong><span>{{ record.user_email || '—' }}</span><small>ID {{ record.user_id }} · {{ userStatus(record.user_status) }}</small></div></td>
              <td><div class="records-activity"><strong>{{ record.activity_title }}</strong><span>v{{ record.config_version }} · #{{ record.id }}</span></div></td>
              <td class="records-time">{{ dateTime(record.created_at) }}</td>
              <td v-for="column in columns" :key="column.field" :data-field="column.field" class="tabular-nums" :class="{ 'records-reward': column.field === 'reward_amount' }">
                <div v-if="column.source" class="records-recharge-preview">
                  <ul v-if="rechargePreview(record, column.source).length"><li v-for="entry in rechargePreview(record, column.source)" :key="entry.id"><strong>{{ money(entry.amount) }}</strong><time :datetime="entry.credited_at || undefined">{{ entry.credited_at ? dateTime(entry.credited_at) : '—' }}</time></li></ul>
                  <span v-else>—</span>
                  <button v-if="rechargeCount(record, column.source) > 0" type="button" class="records-link" :data-testid="`record-recharges-${column.source}-${record.id}`" @click="openDetail(record, $event, column.source)">{{ t('admin.activities.records.viewRecharges', { count: rechargeCount(record, column.source) }) }}</button>
                </div>
                <template v-else>{{ fieldValue(record, column) }}</template>
              </td>
              <td class="records-action-column"><button type="button" class="btn btn-ghost btn-sm" :data-testid="`record-detail-${record.id}`" @click="openDetail(record, $event)">{{ t('admin.activities.records.viewDetail') }}</button></td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pagination v-if="total > 0" :page="page" :page-size="pageSize" :page-size-options="pageSizeOptions" :total="total" @update:page="changePage" @update:page-size="changePageSize" />
    </div>

    <BaseDialog :show="detailOpen" :title="t('admin.activities.records.detailTitle')" width="extra-wide" @close="closeDetail">
      <div v-if="detailLoading" class="records-detail-loading" role="status">{{ t('common.loading') }}</div>
      <div v-else-if="detailError" class="records-error records-error-actions" role="alert">
        <span>{{ t('admin.activities.records.detailFailed') }}</span>
        <button type="button" class="btn btn-secondary" @click="loadDetail">{{ t('common.retry') }}</button>
      </div>
      <div v-else-if="detail" class="records-detail">
        <section v-for="group in detailGroups" :key="group.title" class="records-detail-section">
          <h4>{{ group.title }}</h4>
          <dl><div v-for="field in group.fields" :key="field.field"><dt>{{ field.label }}</dt><dd :class="{ 'font-mono': field.field === 'request_id' || field.field === 'activity_slug' }">{{ fieldValue(detail, field) }}</dd></div></dl>
        </section>
        <section class="records-detail-section records-recharge-history" data-testid="record-recharge-history">
          <h4>{{ t('admin.activities.records.rechargeHistory') }}</h4>
          <p class="records-detail-hint">{{ t('admin.activities.records.rechargeSourceHint') }}</p>
          <div class="records-recharge-tabs" role="tablist" :aria-label="t('admin.activities.records.rechargeHistory')">
            <button v-for="source in rechargeSources" :id="`${instanceId}-tab-${source}`" :key="source" type="button" role="tab" :data-testid="`record-recharge-tab-${source}`" :aria-selected="rechargeSource === source" :aria-controls="`${instanceId}-recharges`" :tabindex="rechargeSource === source ? 0 : -1" @click="changeRechargeSource(source)" @keydown="rechargeTabKeydown($event)">{{ t(`admin.activities.records.${source === 'platform' ? 'platformHistory' : 'redeemHistory'}`) }}<span>{{ rechargeCount(detail, source) }}</span></button>
          </div>
          <div :id="`${instanceId}-recharges`" role="tabpanel" :aria-labelledby="`${instanceId}-tab-${rechargeSource}`" :aria-busy="rechargeLoading" class="records-recharge-content">
            <div v-if="rechargeError" class="records-error records-error-actions" role="alert" data-testid="record-recharge-error"><span>{{ t('admin.activities.records.rechargeFailed') }}</span><button type="button" class="btn btn-secondary btn-sm" data-testid="record-recharge-retry" @click="loadRecharges">{{ t('common.retry') }}</button></div>
            <div v-else class="records-scroll" tabindex="0" :aria-label="t('admin.activities.records.rechargeHistory')">
              <table class="records-table records-recharge-table">
                <thead><tr><th scope="col">{{ t('admin.activities.records.rechargeAmount') }}</th><th scope="col">{{ t('admin.activities.records.creditedAt') }}</th><th v-if="rechargeSource === 'platform'" scope="col">{{ t('admin.activities.records.paymentType') }}</th><th v-if="rechargeSource === 'platform'" scope="col">{{ t('admin.activities.records.orderReference') }}</th></tr></thead>
                <tbody>
                  <tr v-if="rechargeLoading"><td :colspan="rechargeSource === 'platform' ? 4 : 2" class="records-empty" role="status">{{ t('common.loading') }}</td></tr>
                  <tr v-else-if="!recharges.length"><td :colspan="rechargeSource === 'platform' ? 4 : 2" class="records-empty">{{ t('admin.activities.records.noRechargeEntries') }}</td></tr>
                  <tr v-for="entry in recharges" v-else :key="entry.id"><td class="records-reward tabular-nums">{{ money(entry.amount) }}</td><td class="records-time">{{ entry.credited_at ? dateTime(entry.credited_at) : '—' }}</td><td v-if="rechargeSource === 'platform'">{{ entry.payment_type ? t(`payment.methods.${entry.payment_type}`, entry.payment_type) : '—' }}</td><td v-if="rechargeSource === 'platform'" class="font-mono">{{ entry.order_no || '—' }}</td></tr>
                </tbody>
              </table>
            </div>
            <Pagination v-if="rechargeTotal > 0" data-testid="record-recharge-pagination" :page="rechargePage" :page-size="rechargePageSize" :page-size-options="pageSizeOptions" :total="rechargeTotal" @update:page="changeRechargePage" @update:page-size="changeRechargePageSize" />
          </div>
        </section>
        <p v-if="detail.balance_before == null || detail.balance_after == null" class="records-detail-hint">{{ t('admin.activities.records.snapshotUnavailable') }}</p>
        <p class="records-detail-hint">{{ t('admin.activities.records.previewHint') }}</p>
        <p class="records-detail-hint">{{ t('admin.activities.records.rechargeHint') }}</p>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import activityAdminAPI, { type ActivityAdminRecord, type ActivityRechargeEntry, type ActivityRechargeSource, type ActivityRecordKind, type ActivityRecordQuery, type ActivityRecordSortKey } from '@/api/admin/activity'
import type { Activity } from '@/types'
import { formatDateTime } from '@/utils/format'
import { DEFAULT_TABLE_PAGE_SIZE_OPTIONS, getConfiguredTablePageSizeOptions } from '@/utils/tablePreferences'

const props = defineProps<{ kind: ActivityRecordKind; activities: Array<Pick<Activity, 'id' | 'type' | 'title'>> }>()
const instanceId = `activity-records-${useId()}`
const recordsMaxPageSize = 100
const configuredPageSizeOptions = getConfiguredTablePageSizeOptions().filter(size => size <= recordsMaxPageSize)
const pageSizeOptions = configuredPageSizeOptions.length ? configuredPageSizeOptions : [...DEFAULT_TABLE_PAGE_SIZE_OPTIONS]
const { t } = useI18n()
const title = computed(() => t(`admin.activities.records.${props.kind === 'lottery' ? 'lotteryTab' : 'benefitTab'}`))
const blankFilters = () => ({
  search: '', start_time: '', end_time: '', min_amount: '', max_amount: '', min_total_recharged: '', max_total_recharged: '',
  recharge_source: '' as NonNullable<ActivityRecordQuery['recharge_source']>,
  user_status: '' as NonNullable<ActivityRecordQuery['user_status']>,
  reward_result: '' as NonNullable<ActivityRecordQuery['reward_result']>,
})
const draft = reactive(blankFilters())
let activeFilters: Partial<ActivityRecordQuery> = {}
const advancedOpen = ref(false)
const sortBy = ref<ActivityRecordSortKey>('created_at')
const sortOrder = ref<'asc' | 'desc'>('desc')
const sortableFields: ActivityRecordSortKey[] = ['created_at', 'reward_amount', 'balance_before', 'balance_after', 'user_total_recharged', 'current_balance', 'user_id']
const timePresets = [{ hours: 24, label: 'lastDay' }, { hours: 168, label: 'lastWeek' }, { hours: 720, label: 'lastMonth' }]
const presetRange = ref<{ hours: number; start: string; end: string; startISO: string; endISO: string } | null>(null)
const selectedPreset = computed(() => presetRange.value?.start === draft.start_time && presetRange.value?.end === draft.end_time ? presetRange.value?.hours : null)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const records = ref<ActivityAdminRecord[]>([])
const loading = ref(false)
const loadError = ref(false)
const filterError = ref('')
let listGeneration = 0
let detailGeneration = 0
let rechargeGeneration = 0
const detailOpen = ref(false)
const detailLoading = ref(false)
const detailError = ref(false)
const detail = ref<ActivityAdminRecord | null>(null)
let selectedRecord: { kind: ActivityRecordKind; id: number } | null = null
const rechargeSources: ActivityRechargeSource[] = ['platform', 'redeem']
const rechargeSource = ref<ActivityRechargeSource>('platform')
const rechargePage = ref(1)
const rechargePageSize = ref(10)
const rechargeTotal = ref(0)
const recharges = ref<ActivityRechargeEntry[]>([])
const rechargeLoading = ref(false)
const rechargeError = ref(false)

const rechargeSourceOptions = computed(() => [
  { value: '', label: t('admin.activities.records.allRechargeSources') },
  { value: 'platform', label: t('admin.activities.records.hasPlatform') },
  { value: 'redeem', label: t('admin.activities.records.hasRedeem') },
  { value: 'both', label: t('admin.activities.records.hasBoth') },
  { value: 'none', label: t('admin.activities.records.noRecharge') },
])
const userStatusOptions = computed(() => [
  { value: '', label: t('admin.activities.records.allStatuses') },
  { value: 'active', label: t('admin.activities.records.active') },
  { value: 'disabled', label: t('admin.activities.records.disabled') },
])
const rewardResultOptions = computed(() => [
  { value: '', label: t('admin.activities.records.allResults') },
  { value: 'won', label: t('admin.activities.records.wonResult') },
  { value: 'zero', label: t('admin.activities.records.zeroResult') },
])

interface Field {
  field: keyof ActivityAdminRecord
  label: string
  format?: 'money' | 'date' | 'status'
  source?: ActivityRechargeSource
}
function column(field: keyof ActivityAdminRecord, label: string, format?: Field['format']): Field {
  return { field, label: t(`admin.activities.records.${label}`), format }
}
const eventFields = computed(() => [
  column('balance_before', 'balanceBefore', 'money'),
  column('reward_amount', 'rewardAmount', 'money'),
  ...(props.kind === 'lottery' ? [column('prize_name', 'prizeName')] : [column('claim_day', 'claimDay')]),
  column('balance_after', 'balanceAfter', 'money'),
])
const activityFields = computed(() => props.kind === 'lottery' ? [
  column('lottery_granted_draws', 'grantedDraws'), column('lottery_used_draws', 'usedDraws'),
  column('lottery_available_draws', 'availableDraws'), column('lottery_reward_total', 'totalRewards', 'money'),
] : [column('benefit_claim_count', 'claimCount'), column('benefit_claim_days', 'claimDays'), column('benefit_reward_total', 'totalRewards', 'money')])
const rechargeFields = computed(() => [
  column('user_total_recharged', 'totalRecharged', 'money'), column('current_balance', 'currentBalance', 'money'),
  column('platform_recharge_count', 'platformCount'), column('platform_recharge_amount', 'platformAmount', 'money'),
  { ...column('platform_recharge_preview', 'platformEntries'), source: 'platform' as const },
  column('redeem_recharge_count', 'redeemCount'), column('redeem_recharge_amount', 'redeemAmount', 'money'),
  { ...column('redeem_recharge_preview', 'redeemEntries'), source: 'redeem' as const },
])
const columns = computed(() => [...eventFields.value, ...activityFields.value, ...rechargeFields.value])
const detailGroups = computed(() => [
  { title: t('admin.activities.records.eventGroup'), fields: [column('id', 'recordId'), column('created_at', 'createdAt', 'date'), column('request_id', 'requestId'), column('activity_title', 'activity'), column('activity_slug', 'activitySlug'), column('config_version', 'configVersion'), ...eventFields.value] },
  { title: t('admin.activities.records.userGroup'), fields: [column('user_id', 'userId'), column('user_name', 'userName'), column('user_email', 'userEmail'), column('user_status', 'userStatus', 'status')] },
  { title: t('admin.activities.records.activityGroup'), fields: activityFields.value },
  { title: t('admin.activities.records.rechargeGroup'), fields: rechargeFields.value.filter(field => !('source' in field)) },
])

function userName(record: ActivityAdminRecord): string {
  return record.user_name?.trim() || record.user_email?.split('@')[0]?.trim() || `#${record.user_id}`
}
function userStatus(status: string): string {
  if (status === 'active') return t('admin.activities.records.active')
  if (status === 'disabled') return t('admin.activities.records.disabled')
  return status || '—'
}
function money(value: unknown): string {
  if (value === null || value === undefined || value === '') return '—'
  const text = String(value)
  if (!/^-?\d+(\.\d+)?$/.test(text)) return '—'
  const [whole, fraction = ''] = text.split('.')
  const significant = fraction.replace(/0+$/, '')
  return `$${whole}.${significant.padEnd(2, '0')}`
}
function dateTime(value: string): string { return formatDateTime(value) }
function fieldValue(record: ActivityAdminRecord, field: Field): string {
  if (field.field === 'user_name') return userName(record)
  const value = record[field.field]
  if (field.format === 'money') return money(value)
  if (field.format === 'date') return dateTime(String(value))
  if (field.format === 'status') return userStatus(String(value))
  return value === null || value === undefined || value === '' ? '—' : String(value)
}

function rechargePreview(record: ActivityAdminRecord, source: ActivityRechargeSource): ActivityRechargeEntry[] {
  return (source === 'platform' ? record.platform_recharge_preview : record.redeem_recharge_preview)?.slice(0, 3) ?? []
}
function rechargeCount(record: ActivityAdminRecord, source: ActivityRechargeSource): number {
  return source === 'platform' ? record.platform_recharge_count : record.redeem_recharge_count
}
function isSortable(field: keyof ActivityAdminRecord): field is ActivityRecordSortKey { return sortableFields.includes(field as ActivityRecordSortKey) }
function ariaSort(field: keyof ActivityAdminRecord): 'none' | 'ascending' | 'descending' | undefined {
  if (!isSortable(field)) return undefined
  return field === sortBy.value ? (sortOrder.value === 'asc' ? 'ascending' : 'descending') : 'none'
}
function sortIcon(field: keyof ActivityAdminRecord): string { return field === sortBy.value ? (sortOrder.value === 'asc' ? '↑' : '↓') : '↕' }
function sortLabel(label: string): string { return t('admin.activities.records.sortBy', { field: t(`admin.activities.records.${label}`) }) }
function changeSort(field: keyof ActivityAdminRecord): void {
  if (!isSortable(field)) return
  sortOrder.value = sortBy.value === field ? (sortOrder.value === 'asc' ? 'desc' : 'asc') : (field === 'user_id' ? 'asc' : 'desc')
  sortBy.value = field
  page.value = 1
  void loadRecords()
}

async function loadRecords(): Promise<void> {
  const generation = ++listGeneration
  loading.value = true
  loadError.value = false
  records.value = []
  total.value = 0
  try {
    const result = await activityAdminAPI.listRecords({ ...activeFilters, kind: props.kind, page: page.value, page_size: pageSize.value, sort_by: sortBy.value, sort_order: sortOrder.value })
    if (generation !== listGeneration) return
    records.value = result.items
    total.value = result.total
  } catch {
    if (generation === listGeneration) loadError.value = true
  } finally {
    if (generation === listGeneration) loading.value = false
  }
}

function filterAmount(value: string): bigint | null {
  if (!/^\d+(\.\d{1,8})?$/.test(value)) return null
  const [whole, fraction = ''] = value.split('.')
  const amount = BigInt(whole) * 100000000n + BigInt(fraction.padEnd(8, '0'))
  return amount <= 100000000000000000000n ? amount : null
}

function applyFilters(): void {
  filterError.value = ''
  const ranges = [[draft.min_amount, draft.max_amount], [draft.min_total_recharged, draft.max_total_recharged]]
  if (ranges.some(([min, max]) => {
    const minimum = min === '' ? null : filterAmount(min)
    const maximum = max === '' ? null : filterAmount(max)
    return (min !== '' && minimum === null) || (max !== '' && maximum === null) || (minimum !== null && maximum !== null && minimum > maximum)
  })) {
    filterError.value = t('admin.activities.records.invalidAmount')
    advancedOpen.value = true
    return
  }
  const preset = selectedPreset.value ? presetRange.value : null
  const start = draft.start_time ? new Date(preset?.startISO ?? draft.start_time) : null
  const end = draft.end_time ? new Date(preset?.endISO ?? draft.end_time) : null
  if ((start && !Number.isFinite(start.getTime())) || (end && !Number.isFinite(end.getTime())) || (start && end && end <= start)) {
    filterError.value = t('admin.activities.invalidWindow')
    return
  }
  activeFilters = {
    ...(draft.search.trim() ? { search: draft.search.trim() } : {}),
    ...(draft.recharge_source ? { recharge_source: draft.recharge_source } : {}),
    ...(draft.user_status ? { user_status: draft.user_status } : {}),
    ...(props.kind === 'lottery' && draft.reward_result ? { reward_result: draft.reward_result } : {}),
    ...(start ? { start_time: start.toISOString() } : {}),
    ...(end ? { end_time: end.toISOString() } : {}),
    ...(draft.min_amount !== '' ? { min_amount: draft.min_amount } : {}),
    ...(draft.max_amount !== '' ? { max_amount: draft.max_amount } : {}),
    ...(draft.min_total_recharged !== '' ? { min_total_recharged: draft.min_total_recharged } : {}),
    ...(draft.max_total_recharged !== '' ? { max_total_recharged: draft.max_total_recharged } : {}),
  }
  page.value = 1
  void loadRecords()
}
function resetFilters(): void {
  Object.assign(draft, blankFilters())
  activeFilters = {}
  filterError.value = ''
  advancedOpen.value = false
  presetRange.value = null
  sortBy.value = 'created_at'
  sortOrder.value = 'desc'
  page.value = 1
  void loadRecords()
}
function applyTimePreset(hours: number): void {
  const end = new Date()
  const start = new Date(end.getTime() - hours * 3600000)
  const localInput = (value: Date) => new Date(value.getTime() - value.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
  draft.start_time = localInput(start)
  draft.end_time = localInput(end)
  // Keep the click instant; native datetime controls can omit milliseconds from their display.
  presetRange.value = { hours, start: draft.start_time, end: draft.end_time, startISO: start.toISOString(), endISO: end.toISOString() }
  applyFilters()
}
function changePage(value: number): void { page.value = value; void loadRecords() }
function changePageSize(value: number): void {
  if (!Number.isInteger(value) || value < 1 || value > recordsMaxPageSize) return
  pageSize.value = value
  page.value = 1
  void loadRecords()
}

function openDetail(record: ActivityAdminRecord, event: MouseEvent, source: ActivityRechargeSource = 'platform'): void {
  // WebKit does not focus buttons on pointer click; set the dialog's return target explicitly.
  if (event.currentTarget instanceof HTMLElement) event.currentTarget.focus({ preventScroll: true })
  selectedRecord = { kind: record.kind, id: record.id }
  rechargeSource.value = source
  rechargePage.value = 1
  rechargePageSize.value = 10
  detailOpen.value = true
  void loadDetail()
  void loadRecharges()
}
async function loadDetail(): Promise<void> {
  if (!selectedRecord) return
  const generation = ++detailGeneration
  detail.value = null
  detailLoading.value = true
  detailError.value = false
  try {
    const result = await activityAdminAPI.getRecord(selectedRecord.kind, selectedRecord.id)
    if (generation === detailGeneration) detail.value = result
  } catch {
    if (generation === detailGeneration) detailError.value = true
  } finally {
    if (generation === detailGeneration) detailLoading.value = false
  }
}
async function loadRecharges(): Promise<void> {
  if (!selectedRecord) return
  const generation = ++rechargeGeneration
  rechargeLoading.value = true
  rechargeError.value = false
  recharges.value = []
  rechargeTotal.value = 0
  try {
    const result = await activityAdminAPI.getRecordRecharges(selectedRecord.kind, selectedRecord.id, { source: rechargeSource.value, page: rechargePage.value, page_size: rechargePageSize.value })
    if (generation !== rechargeGeneration) return
    recharges.value = result.items
    rechargeTotal.value = result.total
  } catch {
    if (generation === rechargeGeneration) rechargeError.value = true
  } finally {
    if (generation === rechargeGeneration) rechargeLoading.value = false
  }
}
function changeRechargeSource(source: ActivityRechargeSource): void {
  if (rechargeSource.value === source) return
  rechargeSource.value = source
  rechargePage.value = 1
  void loadRecharges()
}
function rechargeTabKeydown(event: KeyboardEvent): void {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const source = event.key === 'Home' ? 'platform' : event.key === 'End' ? 'redeem' : rechargeSource.value === 'platform' ? 'redeem' : 'platform'
  changeRechargeSource(source)
  void nextTick(() => document.getElementById(`${instanceId}-tab-${source}`)?.focus())
}
function changeRechargePage(value: number): void {
  if (!Number.isInteger(value) || value < 1) return
  rechargePage.value = value
  void loadRecharges()
}
function changeRechargePageSize(value: number): void {
  if (!Number.isInteger(value) || value < 1 || value > recordsMaxPageSize) return
  rechargePageSize.value = value
  rechargePage.value = 1
  void loadRecharges()
}
function closeDetail(): void {
  ++detailGeneration
  ++rechargeGeneration
  detailOpen.value = false
  detail.value = null
  selectedRecord = null
  recharges.value = []
  rechargeTotal.value = 0
}
watch(() => props.kind, () => { closeDetail(); resetFilters() }, { immediate: true })
onBeforeUnmount(() => { ++listGeneration; ++detailGeneration; ++rechargeGeneration })
</script>

<style scoped>
.activity-records { min-width: 0; display: grid; gap: 16px; color: var(--color-text-primary); }
.records-heading { display: flex; justify-content: space-between; align-items: center; gap: 16px; }
.records-heading h2 { font-size: 18px; font-weight: 600; }
.records-heading p, .records-filter-hints, .records-stat-hint, .records-detail-hint { color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; }
.records-heading p { margin-top: 4px; font-size: 14px; }
.records-heading > button { flex-shrink: 0; }
.records-filters { display: grid; gap: 14px; padding: 18px; border-radius: 14px; }
.records-filter-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; align-items: end; }
.records-field { display: grid; grid-template-rows: auto 36px; gap: 6px; min-width: 0; }
.records-field > .input-label { display: block; min-height: 20px; margin: 0; font-size: 12px; line-height: 20px; }
.records-field .form-input, .records-field :deep(.select-trigger) { width: 100%; min-width: 0; height: 36px; min-height: 36px; padding-block: 6px; font-size: 13px; }
.records-search { grid-column: span 2; }
.records-filter-actions { display: flex; justify-content: flex-end; align-items: flex-end; gap: 8px; }
.records-filter-actions > .btn { min-height: 36px; height: 36px; }
.records-filter-actions-wide { grid-column: span 2; }
.records-filter-tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; }
.records-presets { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 12px; color: var(--color-text-secondary); }
.records-presets > span { margin-right: 4px; }
.records-preset { min-height: 32px; padding: 4px 10px; border: 1px solid var(--color-border-subtle); border-radius: 8px; color: var(--color-text-secondary); background: var(--color-surface); transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease; }
.records-preset:hover, .records-preset[aria-pressed="true"] { color: var(--color-primary-hover); background: var(--color-primary-soft); border-color: var(--color-primary-border); }
.records-advanced-toggle { margin-left: auto; }
.records-advanced-toggle :deep(svg) { transition: transform 160ms ease; }
.records-chevron-open { transform: rotate(180deg); }
.records-advanced { padding-top: 14px; border-top: 1px solid var(--color-border-subtle); }
.records-filter-hints { display: grid; gap: 2px; }
.records-error { padding: 12px 16px; border: 1px solid var(--color-danger-border); border-radius: 10px; background: var(--color-danger-soft); color: var(--color-danger); font-size: 14px; }
.records-error-actions { display: flex; gap: 12px; align-items: center; justify-content: space-between; }
.records-table-panel { min-width: 0; max-width: 100%; overflow: hidden; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); }
.records-stat-hint { padding: 12px 16px; border-bottom: 1px solid var(--color-border-subtle); }
.records-scroll { max-width: 100%; overflow-x: auto; overscroll-behavior-x: contain; }
.records-scroll:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
.records-table { width: 100%; border-collapse: collapse; font-size: 14px; white-space: nowrap; text-align: left; }
.records-table th, .records-table td { padding: 12px 16px; vertical-align: middle; }
.records-table th { font-size: 12px; font-weight: 600; color: var(--color-text-secondary); background: var(--color-surface-soft); }
.records-sort { display: inline-flex; align-items: center; gap: 8px; min-height: 28px; color: inherit; font: inherit; text-align: left; border-radius: 5px; transition: color 160ms ease; }
.records-sort:hover, [aria-sort="ascending"] .records-sort, [aria-sort="descending"] .records-sort { color: var(--color-primary-hover); }
.records-sort > span { font-size: 14px; }
.records-sort:focus-visible, .records-preset:focus-visible, .records-link:focus-visible, .records-recharge-tabs button:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.records-table tbody tr { border-top: 1px solid var(--color-border-subtle); }
.records-table tbody tr:hover { background: var(--color-surface-soft); }
.records-user, .records-activity { display: grid; gap: 3px; min-width: 150px; max-width: 280px; white-space: normal; overflow-wrap: anywhere; }
.records-user strong, .records-activity strong { font-weight: 600; }
.records-user span, .records-user small, .records-activity span, .records-time { font-size: 12px; color: var(--color-text-secondary); }
.records-reward { color: var(--color-primary); font-weight: 600; }
.records-recharge-preview { display: grid; gap: 8px; min-width: 260px; }
.records-recharge-preview ul { display: grid; gap: 7px; }
.records-recharge-preview li { display: flex; align-items: baseline; justify-content: space-between; gap: 16px; font-size: 12px; }
.records-recharge-preview strong { font-weight: 500; }
.records-recharge-preview time { color: var(--color-text-secondary); font-size: 12px; }
.records-link { justify-self: start; color: var(--color-primary-hover); font-size: 12px; border-radius: 4px; text-align: left; text-underline-offset: 3px; }
.records-link:hover { text-decoration: underline; }
.records-table .records-empty { padding: 48px 16px; text-align: center; color: var(--color-text-secondary); }
.records-action-column { position: sticky; right: 0; background: var(--color-surface); box-shadow: -1px 0 0 var(--color-border-subtle); }
.records-table th.records-action-column { background: var(--color-surface-soft); }
.records-table tbody tr:hover .records-action-column { background: var(--color-surface-soft); }
.records-detail { display: grid; gap: 20px; }
.records-detail-section h4 { margin-bottom: 12px; font-size: 16px; font-weight: 600; color: var(--color-text-primary); }
.records-detail-section { border-bottom: 1px solid var(--color-border-subtle); padding-bottom: 18px; }
.records-detail-section dl { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 24px; }
.records-detail-section dl > div { min-width: 0; }
.records-detail-section dt { font-size: 12px; color: var(--color-text-secondary); margin-bottom: 5px; }
.records-detail-section dd { font-size: 14px; color: var(--color-text-primary); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.records-detail-loading { padding: 36px 16px; text-align: center; color: var(--color-text-secondary); }
.records-recharge-history > .records-detail-hint { margin-top: -6px; margin-bottom: 12px; }
.records-recharge-tabs { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px; }
.records-recharge-tabs button { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 6px 12px; border: 1px solid var(--color-border-subtle); border-radius: 10px; color: var(--color-text-secondary); background: var(--color-surface); font-size: 13px; transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease; }
.records-recharge-tabs button[aria-selected="true"] { color: var(--color-primary-hover); background: var(--color-primary-soft); border-color: var(--color-primary-border); }
.records-recharge-tabs button > span { min-width: 20px; padding: 0 5px; border-radius: 6px; background: var(--color-surface-soft); text-align: center; font-size: 12px; font-variant-numeric: tabular-nums; }
.records-recharge-content { min-width: 0; overflow: hidden; border: 1px solid var(--color-border-subtle); border-radius: 12px; background: var(--color-surface); }
.records-recharge-content > .records-error { margin: 12px; }
.records-disclosure-enter-active, .records-disclosure-leave-active { transition: opacity 160ms ease, transform 160ms ease; }
.records-disclosure-enter-from, .records-disclosure-leave-to { opacity: 0; transform: translateY(-4px); }
@media (max-width: 1023px) { .records-filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 639px) { .records-heading { align-items: flex-start; } .records-filters { padding: 14px; } .records-filter-grid { grid-template-columns: minmax(0, 1fr); } .records-search, .records-filter-actions { grid-column: auto; } .records-filter-actions > button { flex: 1; } .records-detail-section dl { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; } .records-action-column { position: static; box-shadow: none; } .records-presets > span { flex-basis: 100%; } }
@media (pointer: coarse) { .records-field { grid-template-rows: auto 44px; } .records-field .form-input, .records-field :deep(.select-trigger), .records-filter-actions > .btn { height: 44px; min-height: 44px; } .records-preset, .records-recharge-tabs button, .records-link, .records-sort { min-height: 44px; } .records-link { display: inline-flex; align-items: center; } }
@media (prefers-reduced-motion: reduce) { .records-disclosure-enter-active, .records-disclosure-leave-active, .records-preset, .records-sort, .records-recharge-tabs button, .records-advanced-toggle :deep(svg) { transition-duration: 0.01ms; } .records-disclosure-enter-from, .records-disclosure-leave-to { transform: none; } }
@media (forced-colors: active) { .records-preset[aria-pressed="true"], .records-recharge-tabs button[aria-selected="true"] { border-color: Highlight; color: Highlight; } }
</style>
