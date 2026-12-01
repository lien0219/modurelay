<template>
  <div class="console-data-toolbar">
    <form class="grid min-w-0 grid-cols-2 items-center gap-3 sm:flex sm:flex-wrap" @submit.prevent="applySearch">
      <div class="col-span-2 min-w-0 sm:w-64">
        <label class="sr-only" for="admin-chain-order-search">{{ t('payment.admin.searchOrders') }}</label>
        <input id="admin-chain-order-search" v-model.trim="search" type="search" maxlength="254" class="input"
          :placeholder="t('payment.admin.searchOrders')" :title="t('cryptoRecharge.admin.searchHint')" aria-describedby="admin-chain-search-hint" />
        <span id="admin-chain-search-hint" class="sr-only">{{ t('cryptoRecharge.admin.searchHint') }}</span>
      </div>
      <Select id="admin-chain-status" v-model="status" class="min-w-0 sm:w-36" :aria-label="t('payment.orders.status')" :options="statuses" @change="page = 1" />
      <Select id="admin-chain-network" v-model="network" class="min-w-0 sm:w-52" :aria-label="t('cryptoRecharge.chooseNetwork')" :options="networkFilters" @change="page = 1" />
      <Select id="admin-chain-provider" v-model="provider" class="min-w-0 sm:w-40" :aria-label="t('cryptoRecharge.collection')" :options="providers" @change="page = 1" />
      <button type="button" class="btn btn-secondary shrink-0 justify-self-end sm:ml-auto" :disabled="loading" @click="loadOrders" :aria-label="t('common.refresh')" :title="t('common.refresh')">
        <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" aria-hidden="true" />
      </button>
    </form>
  </div>
  <p v-if="listError" class="text-sm text-[var(--color-danger)]" role="alert">{{ listError }}</p>
  <DataTable v-else :columns="columns" :data="orders" :loading="loading" row-key="id">
    <template #cell-id="{ value }"><CopyableIdentifier :value="value" max-width="14rem" /></template>
    <template #cell-user_email="{ row }"><span class="text-sm [overflow-wrap:anywhere]">{{ row.user_email || `#${row.user_id}` }}</span></template>
    <template #cell-network="{ value, row }">
      <div class="text-sm font-medium">{{ chainNetworkLabel(value) }}</div>
      <div class="text-xs text-[var(--color-text-secondary)]">{{ providerLabel(row.provider) }}</div>
    </template>
    <template #cell-pay_usdt="{ value, row }">
      <div class="text-sm tabular-nums">{{ value ? `${value} USDT` : '—' }}</div>
      <div class="text-xs tabular-nums text-[var(--color-text-secondary)]">{{ formatChainMoney(row.payable_cny, locale, 'CNY') }}</div>
    </template>
    <template #cell-credit="{ value, row }">
      <span class="text-sm tabular-nums">{{ formatChainMoney(value, locale, 'USD') }}</span>
      <span v-if="row.status !== 'completed'" class="ml-1 text-xs text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.expectedCredit') }}</span>
    </template>
    <template #cell-status="{ row }">
      <span class="badge" :class="orderBadge(row)">{{ t(`cryptoRecharge.statuses.${row.status}`) }}</span>
    </template>
    <template #cell-created_at="{ value }"><span class="text-xs text-[var(--color-text-secondary)]">{{ formatDateTime(value) }}</span></template>
    <template #cell-actions="{ row }">
      <button type="button" class="btn btn-secondary btn-sm" @click="openDetail(row.id)">{{ t('cryptoRecharge.viewDetails') }}</button>
    </template>
  </DataTable>
  <Pagination v-if="total > 0" class="console-data-pagination" v-model:page="page" v-model:page-size="pageSize" :total="total" @update:page-size="page = 1" />

  <BaseDialog :show="!!selectedID" :title="t('cryptoRecharge.orderDetails')" width="wide" @close="closeDetail">
    <div v-if="detail" class="space-y-4">
      <dl class="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2">
        <div v-for="field in detailFields" :key="field.label" class="min-w-0 [overflow-wrap:anywhere]">
          <dt class="text-xs text-[var(--color-text-secondary)]">{{ field.label }}</dt>
          <dd class="mt-1">
            <CopyableIdentifier v-if="field.copy" :value="field.value" max-width="min(100%, 19rem)" />
            <span v-else>{{ field.value }}</span>
          </dd>
        </div>
      </dl>
      <div v-if="detail.review_reason" class="rounded-lg bg-[var(--color-warning-soft)] p-3 text-sm" role="status">
        <p class="font-medium">{{ t('cryptoRecharge.admin.reviewReason') }}</p>
        <p class="mt-1 break-all">{{ reviewReason(detail.review_reason) }}</p>
      </div>
      <div v-if="detail.events?.length" class="border-t border-[var(--color-border)] pt-3">
        <h3 class="text-sm font-semibold">{{ t('payment.admin.auditLogs') }}</h3>
        <p v-for="(event, index) in detail.events" :key="index" class="mt-2 text-sm text-[var(--color-text-secondary)]">
          {{ formatDateTime(event.created_at) }} · #{{ event.actor_id }} · {{ t('cryptoRecharge.admin.reconcileRequested') }}
        </p>
      </div>
    </div>
    <p v-if="detailError" class="text-sm text-[var(--color-danger)]" role="alert">{{ detailError }}</p>
    <p v-if="detailLoading && !detail" class="text-sm text-[var(--color-text-secondary)]" role="status">{{ t('common.loading') }}</p>
    <p v-if="scheduled" class="mt-3 text-sm text-[var(--color-text-secondary)]" role="status">{{ t('cryptoRecharge.admin.reconcileRequested') }}</p>
    <template #footer>
      <button v-if="detail?.can_reconcile" type="button" class="btn btn-primary" :disabled="scheduling || scheduled || !!detailError" @click="schedule">{{ t('cryptoRecharge.admin.reconcile') }}</button>
      <button type="button" class="btn btn-secondary" :disabled="detailLoading || scheduling" @click="loadDetail">{{ t('common.refresh') }}</button>
      <button type="button" class="btn btn-secondary" @click="closeDetail">{{ t('common.close') }}</button>
    </template>
  </BaseDialog>
  <TotpStepUpDialog :controller="stepUp" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { chainRechargeAdminAPI, type ChainAdminOrder, type ChainProvider } from '@/api/admin/chainRecharge'
import type { ChainNetwork, CryptoRechargeStatus } from '@/api/cryptoRecharge'
import BaseDialog from '@/components/common/BaseDialog.vue'
import CopyableIdentifier from '@/components/common/CopyableIdentifier.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { chainNetworkLabel, chainNetworkOptions, chainOrderStatuses, chainStatusBadge, formatChainMoney } from '@/components/payment/chainRechargeDisplay'
import { formatDateTime } from '@/utils/format'

const { t, te, locale } = useI18n()
const route = useRoute()
const stepUp = useStepUp()
const page = ref(1), pageSize = ref(getPersistedPageSize()), total = ref(0)
const search = ref(''), query = ref(''), listError = ref('')
const status = ref<CryptoRechargeStatus | ''>('')
const network = ref<ChainNetwork | ''>('')
const provider = ref<ChainProvider | ''>('')
const orders = ref<ChainAdminOrder[]>([])
const loading = ref(true)
const selectedID = ref(''), detailError = ref('')
const detail = ref<ChainAdminOrder | null>(null)
const detailLoading = ref(false), scheduled = ref(false), scheduling = ref(false)
let searchTimer: ReturnType<typeof setTimeout> | undefined
let listRequest: AbortController | undefined
let detailRequest: AbortController | undefined
let disposed = false

const statuses = computed(() => [{ value: '', label: t('payment.admin.allStatuses') }, ...chainOrderStatuses.map(value => ({ value, label: t(`cryptoRecharge.statuses.${value}`) }))])
const networkFilters = computed(() => [{ value: '', label: t('cryptoRecharge.admin.allNetworks') }, ...chainNetworkOptions])
const providers = computed(() => [{ value: '', label: t('cryptoRecharge.admin.allProviders') }, { value: 'coinpayments', label: 'CoinPayments' }, { value: 'okx', label: t('cryptoRecharge.okx') }])
const columns = computed<Column[]>(() => [
  { key: 'id', label: t('payment.orders.orderId') },
  { key: 'user_email', label: t('payment.admin.colUser') },
  { key: 'network', label: t('cryptoRecharge.chooseNetwork') },
  { key: 'pay_usdt', label: t('cryptoRecharge.payAmount') },
  { key: 'credit', label: t('cryptoRecharge.orderCredit') },
  { key: 'status', label: t('payment.orders.status') },
  { key: 'created_at', label: t('payment.orders.createdAt') },
  { key: 'actions', label: t('common.actions') },
])

function providerLabel(value: ChainProvider) { return value === 'okx' ? t('cryptoRecharge.okx') : 'CoinPayments' }
function orderBadge(order: ChainAdminOrder) { return chainStatusBadge[order.status] }
function reviewReason(reason: string) {
  const key = `cryptoRecharge.admin.reviewReasons.${reason}`
  return te(key) ? t(key) : reason
}
function errorText(error: unknown) {
  const reason = (error as { reason?: string })?.reason
  const key = `cryptoRecharge.admin.errors.${reason}`
  return reason && te(key) ? t(key) : t('cryptoRecharge.errors.request_failed')
}
const detailFields = computed(() => {
  const row = detail.value
  if (!row) return []
  return [
    { label: t('cryptoRecharge.orderNumber'), value: row.id, copy: true },
    { label: t('payment.admin.colUser'), value: row.user_email ? `${row.user_email} (#${row.user_id})` : `#${row.user_id}` },
    { label: t('payment.orders.status'), value: t(`cryptoRecharge.statuses.${row.status}`) },
    { label: t('cryptoRecharge.chooseNetwork'), value: chainNetworkLabel(row.network) },
    { label: t('cryptoRecharge.collection'), value: providerLabel(row.provider) },
    { label: t('cryptoRecharge.admin.profileRevision'), value: row.profile_id, copy: true },
    { label: t('cryptoRecharge.admin.profileName'), value: row.profile_name },
    { label: t('cryptoRecharge.admin.invoiceID'), value: row.invoice_id, copy: true },
    { label: t('cryptoRecharge.orderAmount'), value: formatChainMoney(row.amount_cny, locale.value, 'CNY') },
    { label: t('cryptoRecharge.payAmount'), value: row.pay_usdt && `${row.pay_usdt} USDT` },
    { label: t('cryptoRecharge.orderCredit'), value: row.status === 'completed' ? formatChainMoney(row.credit, locale.value, 'USD') : `${formatChainMoney(row.credit, locale.value, 'USD')} · ${t('cryptoRecharge.expectedCredit')}` },
    { label: t('cryptoRecharge.admin.receivedUSDT'), value: row.received_usdt && `${row.received_usdt} USDT` },
    { label: t('cryptoRecharge.admin.netUSDT'), value: row.net_usdt && `${row.net_usdt} USDT` },
    { label: t('cryptoRecharge.address', { network: chainNetworkLabel(row.network) }), value: row.address, copy: true },
    { label: t('cryptoRecharge.admin.txHash'), value: row.tx_hash, copy: true },
    { label: t('payment.orders.createdAt'), value: formatDateTime(row.created_at) },
    { label: t('cryptoRecharge.expiresAt'), value: formatDateTime(row.expires_at) },
    { label: t('cryptoRecharge.admin.receivedAt'), value: row.received_at && formatDateTime(row.received_at) },
    { label: t('cryptoRecharge.admin.creditedAt'), value: row.completed_at && formatDateTime(row.completed_at) },
    { label: t('cryptoRecharge.admin.nextCheck'), value: row.next_check && formatDateTime(row.next_check) },
    { label: t('cryptoRecharge.admin.failedChecks'), value: row.failed_checks ? String(row.failed_checks) : '' },
  ].filter((field): field is { label: string; value: string; copy?: boolean } => !!field.value)
})

async function loadOrders() {
  if (disposed) return
  listRequest?.abort()
  const request = new AbortController()
  listRequest = request
  loading.value = true
  listError.value = ''
  try {
    const data = await chainRechargeAdminAPI.history({ page: page.value, page_size: pageSize.value, status: status.value || undefined,
      network: network.value || undefined, provider: provider.value || undefined, q: query.value || undefined }, request.signal)
    if (request.signal.aborted) return
    orders.value = data.items
    total.value = data.total
    if (page.value > data.pages) page.value = data.pages
  } catch (error) {
    if (!request.signal.aborted) { total.value = 0; listError.value = errorText(error) }
  } finally { if (listRequest === request) loading.value = false }
}

function applySearch() {
  clearTimeout(searchTimer)
  if (query.value === search.value && page.value === 1) void loadOrders()
  query.value = search.value
  page.value = 1
}

function closeDetail() {
  detailRequest?.abort()
  stepUp.onCancel()
  selectedID.value = ''
  detail.value = null
  detailLoading.value = scheduled.value = false
  detailError.value = ''
}

function openDetail(id: string) {
  closeDetail()
  selectedID.value = id
  void loadDetail()
}

async function loadDetail() {
  const id = selectedID.value
  if (!id || disposed) return
  detailRequest?.abort()
  const request = new AbortController()
  detailRequest = request
  detailLoading.value = true
  detailError.value = ''
  try {
    const value = await chainRechargeAdminAPI.detail(id, request.signal)
    if (!request.signal.aborted) detail.value = value
  } catch (error) {
    if (!request.signal.aborted) detailError.value = errorText(error)
  } finally { if (detailRequest === request) detailLoading.value = false }
}

async function schedule() {
  const id = selectedID.value
  if (scheduling.value || !id || !detail.value?.can_reconcile) return
  scheduling.value = true
  detailError.value = ''
  try {
    await stepUp.run(() => chainRechargeAdminAPI.scheduleReconcile(id))
    if (disposed || selectedID.value !== id) return
    scheduled.value = true
    await loadDetail()
    void loadOrders()
  } catch (error) {
    if (!disposed && selectedID.value === id && !isStepUpCancelled(error)) detailError.value = errorText(error)
  } finally { scheduling.value = false }
}

watch(() => route.query.status, value => { status.value = value === 'needs_review' ? value : ''; page.value = 1 }, { immediate: true })
watch(search, value => {
  clearTimeout(searchTimer)
  if (value !== query.value) searchTimer = setTimeout(applySearch, 300)
})
watch([page, pageSize, status, network, provider, query], () => { void loadOrders() })
onMounted(loadOrders)
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(searchTimer)
  listRequest?.abort()
  closeDetail()
})
</script>
