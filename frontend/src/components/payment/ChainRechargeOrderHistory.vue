<template>
  <div class="console-data-toolbar orders-toolbar">
    <div class="console-data-field orders-status-filter">
      <label for="user-chain-order-status" class="input-label">{{ t('payment.orders.status') }}</label>
      <Select id="user-chain-order-status" v-model="filter" :aria-label="t('payment.orders.status')" :options="statusFilters" @change="page = 1" />
    </div>
    <div class="console-data-field orders-status-filter">
      <label for="user-chain-order-network" class="input-label">{{ t('cryptoRecharge.chooseNetwork') }}</label>
      <Select id="user-chain-order-network" v-model="network" :options="networkFilters" @change="page = 1" />
    </div>
    <div class="console-data-actions ml-auto">
      <button type="button" class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" @click="loadOrders">
        <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" aria-hidden="true" />
        {{ t('common.refresh') }}
      </button>
    </div>
  </div>
  <p v-if="listError" class="text-sm text-[var(--color-danger)]" role="alert">{{ t('cryptoRecharge.historyError') }}</p>
  <div v-if="!listError || orders.length" class="console-data-records orders-records">
    <DataTable :columns="columns" :data="orders" :loading="loading" row-key="id">
      <template #cell-id="{ value }"><CopyableIdentifier :value="value" max-width="14rem" /></template>
      <template #cell-amount_cny="{ value, row }">
        <div class="text-sm font-medium tabular-nums">{{ formatChainMoney(value, locale, 'CNY') }}</div>
        <div v-if="row.payable_cny !== value" class="text-xs text-[var(--color-text-secondary)] tabular-nums">
          {{ t('cryptoRecharge.payableCNY') }} {{ formatChainMoney(row.payable_cny, locale, 'CNY') }}
        </div>
      </template>
      <template #cell-pay_usdt="{ value }"><span class="text-sm font-medium tabular-nums">{{ value ? `${value} USDT` : '—' }}</span></template>
      <template #cell-credit="{ value, row }">
        <span class="text-sm tabular-nums">{{ formatChainMoney(value, locale, 'USD') }}</span>
        <span v-if="row.status !== 'completed'" class="ml-1 text-xs text-[var(--color-text-secondary)]">{{ t('cryptoRecharge.expectedCredit') }}</span>
      </template>
      <template #cell-network="{ value }"><span class="text-sm">{{ chainNetworkLabel(value) }}</span></template>
      <template #cell-status="{ row }">
        <span class="badge whitespace-nowrap" :class="chainStatusBadge[displayStatus(row)]" :data-status="displayStatus(row)">
          {{ t(`cryptoRecharge.statuses.${displayStatus(row)}`) }}
        </span>
      </template>
      <template #cell-created_at="{ value }"><span class="text-xs text-[var(--color-text-secondary)]">{{ formatDateTime(value) }}</span></template>
      <template #cell-actions="{ row }">
        <button type="button" class="btn btn-secondary btn-sm" @click="openDetails(row.id)">
          {{ t(displayStatus(row) === 'pending' && !!row.pay_usdt && !row.review_reason ? 'cryptoRecharge.continuePayment' : 'cryptoRecharge.viewDetails') }}
        </button>
      </template>
      <template v-if="!filter && !network" #empty><EmptyState :title="t('cryptoRecharge.noOrders')" :description="t('cryptoRecharge.noOrdersHint')" /></template>
    </DataTable>
  </div>
  <Pagination
    v-if="total > 0" class="console-data-pagination" v-model:page="page"
    :total="total" :page-size="pageSize" @update:page-size="changePageSize"
  />

  <BaseDialog :show="!!selectedID" :title="t('cryptoRecharge.orderDetails')" @close="closeDetails">
    <ChainRechargeOrderDetails v-if="orderDetail" class="crypto-order" :order="orderDetail" :now="now" :lookup-failed="detailError" />
    <p v-else-if="detailError" class="text-sm text-[var(--color-danger)]" role="alert">{{ t('cryptoRecharge.progressError') }}</p>
    <p v-else class="text-sm text-[var(--color-text-secondary)]" role="status">{{ t('common.loading') }}</p>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="detailLoading" @click="refreshDetails">{{ t('common.refresh') }}</button>
      <button type="button" class="btn btn-secondary" @click="closeDetails">{{ t('common.close') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { cryptoRechargeAPI, type ChainNetwork, type CryptoRechargeOrder, type CryptoRechargeStatus } from '@/api/cryptoRecharge'
import BaseDialog from '@/components/common/BaseDialog.vue'
import CopyableIdentifier from '@/components/common/CopyableIdentifier.vue'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import ChainRechargeOrderDetails from './ChainRechargeOrderDetails.vue'
import { chainNetworkLabel, chainNetworkOptions, chainOrderStatus, chainOrderStatuses, chainStatusBadge, formatChainMoney } from './chainRechargeDisplay'

const { t, locale } = useI18n()
const auth = useAuthStore()
const orders = ref<CryptoRechargeOrder[]>([])
const loading = ref(true)
const listError = ref(false)
const filter = ref<CryptoRechargeStatus | ''>('')
const network = ref<ChainNetwork | ''>('')
const total = ref(0)
const page = ref(1)
const pageSize = ref(getPersistedPageSize())
const now = ref(Date.now())
const selectedID = ref<string | null>(null)
const orderDetail = ref<CryptoRechargeOrder | null>(null)
const detailError = ref(false)
const detailLoading = ref(false)
const lifespan = new AbortController()
let detailRequest: AbortController | undefined
let listRequest: AbortController | undefined
let clockTimer: ReturnType<typeof setInterval> | undefined
let refreshTimer: ReturnType<typeof setInterval> | undefined

const statusFilters = computed(() => [
  { value: '', label: t('common.all') },
  ...chainOrderStatuses.map(value => ({ value, label: t(`cryptoRecharge.statuses.${value}`) })),
])
const networkFilters = computed(() => [{ value: '', label: t('common.all') }, ...chainNetworkOptions])
const columns = computed<Column[]>(() => [
  { key: 'id', label: t('payment.orders.orderId') },
  { key: 'amount_cny', label: t('cryptoRecharge.orderAmount') },
  { key: 'pay_usdt', label: t('cryptoRecharge.payAmount') },
  { key: 'network', label: t('cryptoRecharge.chooseNetwork') },
  { key: 'credit', label: t('cryptoRecharge.orderCredit') },
  { key: 'status', label: t('payment.orders.status') },
  { key: 'created_at', label: t('payment.orders.createdAt') },
  { key: 'actions', label: t('common.actions') },
])
function displayStatus(order: CryptoRechargeOrder) { return chainOrderStatus(order, now.value) }
function changePageSize(size: number) {
  pageSize.value = size
  page.value = 1
}

async function loadOrders() {
  if (lifespan.signal.aborted) return
  listRequest?.abort()
  const request = new AbortController()
  listRequest = request
  loading.value = true
  listError.value = false
  try {
    const result = await cryptoRechargeAPI.history({ page: page.value, page_size: pageSize.value,
      status: filter.value || undefined, network: network.value || undefined }, request.signal)
    if (request.signal.aborted) return
    total.value = result.total
    orders.value = result.items
    if (page.value > result.pages) page.value = result.pages
  } catch {
    if (!request.signal.aborted) {
      orders.value = []
      total.value = 0
      listError.value = true
    }
  } finally {
    if (listRequest === request) loading.value = false
  }
}
watch([page, pageSize, filter, network], () => { void loadOrders() })

function closeDetails() {
  detailRequest?.abort()
  detailRequest = undefined
  selectedID.value = null
  orderDetail.value = null
  detailLoading.value = false
  detailError.value = false
}

function openDetails(id: string) {
  closeDetails()
  selectedID.value = id
  void refreshDetails()
}

async function refreshDetails() {
  const id = selectedID.value
  if (!id || detailRequest || lifespan.signal.aborted) return
  const request = new AbortController()
  detailRequest = request
  detailLoading.value = true
  try {
    const detail = await cryptoRechargeAPI.getOrder(id, request.signal)
    if (request.signal.aborted) return
    if (detail.id !== id) {
      detailError.value = true
      return
    }
    const previous = orderDetail.value ?? orders.value.find(order => order.id === id)
    now.value = Date.now()
    orderDetail.value = detail
    if (previous?.status !== detail.status) void loadOrders()
    detailError.value = false
    if (previous && previous.status !== 'completed' && detail.status === 'completed') {
      void auth.refreshUser().catch(() => { /* Keep the confirmed server status if the balance refresh fails. */ })
    }
  } catch {
    if (!request.signal.aborted) detailError.value = true
  } finally {
    if (detailRequest === request) {
      detailRequest = undefined
      detailLoading.value = false
    }
  }
}

function refreshVisibleDetails() {
  now.value = Date.now()
  if (document.visibilityState !== 'hidden' && orderDetail.value?.status !== 'completed') void refreshDetails()
}

onMounted(() => {
  void loadOrders()
  document.addEventListener('visibilitychange', refreshVisibleDetails)
  refreshTimer = setInterval(refreshVisibleDetails, 15000)
  clockTimer = setInterval(() => { now.value = Date.now() }, 1000)
})
onUnmounted(() => {
  lifespan.abort()
  listRequest?.abort()
  closeDetails()
  document.removeEventListener('visibilitychange', refreshVisibleDetails)
  clearInterval(refreshTimer)
  clearInterval(clockTimer)
})
</script>
