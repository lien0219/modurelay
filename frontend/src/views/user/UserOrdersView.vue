<template>
  <AppLayout>
    <div class="console-data-page console-orders-page">
      <header class="console-data-heading">
        <div>
          <h1 class="console-data-title">{{ t('nav.myOrders') }}</h1>
        </div>
        <div class="console-data-actions">
          <button v-if="!showChainOrders" class="btn btn-primary" @click="router.push('/purchase')">{{ t('payment.result.backToRecharge') }}</button>
          <RouterLink v-else-if="chainEntryEnabled" to="/crypto-recharge" class="btn btn-primary">{{ t('cryptoRecharge.goToRecharge') }}</RouterLink>
        </div>
      </header>
      <ChainOrderTypeSwitch v-if="paymentEnabled" path="/orders" :active="showChainOrders" />
      <ChainRechargeOrderHistory v-if="showChainOrders" />
      <template v-else>
        <!-- Filters -->
        <div class="console-data-toolbar orders-toolbar">
          <div class="console-data-field orders-status-filter">
            <label for="user-order-status" class="input-label">{{ t('payment.orders.status') }}</label>
            <Select id="user-order-status" v-model="currentFilter" :aria-label="t('payment.orders.status')" :options="statusFilters" @change="handlePageChange(1)" />
          </div>
          <div class="console-data-actions">
            <button @click="fetchOrders" :disabled="loading" class="btn btn-secondary" :title="t('common.refresh')" :aria-label="t('common.refresh')">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
              <span>{{ t('common.refresh') }}</span>
            </button>
          </div>
        </div>

        <!-- Table -->
        <div class="console-data-records orders-records">
          <OrderTable :orders="orders" :loading="loading">
            <template #actions="{ row }">
              <div class="orders-row-actions flex items-center gap-2">
                <button v-if="row.status === 'PENDING'" @click="handleCancel(row.id)" class="orders-cancel-action inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-yellow-600 hover:bg-yellow-50 dark:text-yellow-400 dark:hover:bg-yellow-900/20">
                  <Icon name="x" size="sm" />
                  <span>{{ t('payment.orders.cancel') }}</span>
                </button>
                <button v-if="canRequestRefund(row)" @click="openRefundDialog(row)" class="orders-refund-action inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium">
                  <Icon name="dollar" size="sm" />
                  <span>{{ t('payment.orders.requestRefund') }}</span>
                </button>
              </div>
            </template>
          </OrderTable>
        </div>

        <!-- Pagination -->
        <Pagination
          class="console-data-pagination"
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </div>

    <!-- Cancel Confirm Dialog -->
    <BaseDialog :show="!!cancelTargetId" :title="t('payment.orders.cancel')" width="narrow" @close="cancelTargetId = null">
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.confirmCancel') }}</p>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" @click="cancelTargetId = null">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" :disabled="actionLoading" @click="confirmCancel">{{ actionLoading ? t('common.processing') : t('payment.orders.cancel') }}</button>
        </div>
      </template>
    </BaseDialog>

    <!-- Refund Dialog -->
    <BaseDialog :show="!!refundTarget" :title="t('payment.orders.requestRefund')" @close="refundTarget = null">
      <div v-if="refundTarget" class="orders-refund-form space-y-4">
        <div class="orders-refund-summary rounded-xl bg-gray-50 p-4 dark:bg-dark-800">
          <div class="flex justify-between text-sm">
            <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</span>
            <CopyableIdentifier :value="refundTarget.id" prefix="#" max-width="14rem" />
          </div>
          <div class="mt-2 flex justify-between text-sm">
            <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.amount') }}</span>
            <span class="text-gray-900 dark:text-white">${{ refundTarget.amount.toFixed(2) }}</span>
          </div>
        </div>
        <div>
          <label for="order-refund-reason" class="input-label">{{ t('payment.refundReason') }}</label>
          <textarea id="order-refund-reason" v-model="refundReason" rows="3" class="input mt-1 w-full" :placeholder="t('payment.refundReasonPlaceholder')" />
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" @click="refundTarget = null">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" :disabled="actionLoading || !refundReason.trim()" @click="confirmRefund">{{ actionLoading ? t('common.processing') : t('payment.orders.requestRefund') }}</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { PaymentOrder } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import OrderTable from '@/components/payment/OrderTable.vue'
import ChainOrderTypeSwitch from '@/components/payment/ChainOrderTypeSwitch.vue'
import ChainRechargeOrderHistory from '@/components/payment/ChainRechargeOrderHistory.vue'
import CopyableIdentifier from '@/components/common/CopyableIdentifier.vue'
import '@/styles/console-data-pages.css'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const appStore = useAppStore()
const paymentEnabled = computed(() => appStore.cachedPublicSettings?.payment_enabled !== false)
const chainEntryEnabled = computed(() => appStore.cachedPublicSettings?.crypto_recharge_enabled === true)
const showChainOrders = computed(() => !paymentEnabled.value || route.query.type === 'chain')

const loading = ref(false)
const actionLoading = ref(false)
const orders = ref<PaymentOrder[]>([])
const refundEligibleProviders = ref<Set<string>>(new Set())
const currentFilter = ref('')
const cancelTargetId = ref<number | null>(null)
const refundTarget = ref<PaymentOrder | null>(null)
const refundReason = ref('')
const pagination = reactive({ page: 1, page_size: 20, total: 0 })

const statusFilters = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'PENDING', label: t('payment.status.pending') },
  { value: 'COMPLETED', label: t('payment.status.completed') },
  { value: 'FAILED', label: t('payment.status.failed') },
  { value: 'REFUNDED', label: t('payment.status.refunded') },
])

async function fetchOrders() {
  if (showChainOrders.value) return
  loading.value = true
  try {
    const res = await paymentAPI.getMyOrders({
      page: pagination.page,
      page_size: pagination.page_size,
      status: currentFilter.value || undefined,
    })
    orders.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    loading.value = false
  }
}

function handlePageChange(page: number) { pagination.page = page; fetchOrders() }
function handlePageSizeChange(size: number) { pagination.page_size = size; pagination.page = 1; fetchOrders() }

function handleCancel(orderId: number) { cancelTargetId.value = orderId }

async function confirmCancel() {
  if (!cancelTargetId.value) return
  actionLoading.value = true
  try {
    await paymentAPI.cancelOrder(cancelTargetId.value)
    appStore.showSuccess(t('common.success'))
    cancelTargetId.value = null
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

function openRefundDialog(order: PaymentOrder) { refundTarget.value = order; refundReason.value = '' }

async function confirmRefund() {
  if (!refundTarget.value || !refundReason.value.trim()) return
  actionLoading.value = true
  try {
    await paymentAPI.requestRefund(refundTarget.value.id, { reason: refundReason.value.trim() })
    appStore.showSuccess(t('common.success'))
    refundTarget.value = null
    refundReason.value = ''
    await fetchOrders()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    actionLoading.value = false
  }
}

function canRequestRefund(order: PaymentOrder): boolean {
  if (order.status !== 'COMPLETED') return false
  if (!order.provider_instance_id) return false
  return refundEligibleProviders.value.has(order.provider_instance_id)
}

async function loadRefundEligibility() {
  try {
    const res = await paymentAPI.getRefundEligibleProviders()
    refundEligibleProviders.value = new Set(res.data.provider_instance_ids || [])
  } catch { /* ignore — default to hiding refund button */ }
}

function loadRegularOrders() {
  if (showChainOrders.value) return
  void fetchOrders()
  void loadRefundEligibility()
}

watch(showChainOrders, isChain => {
  if (isChain) {
    cancelTargetId.value = null
    refundTarget.value = null
  } else {
    loadRegularOrders()
  }
})
onMounted(loadRegularOrders)
</script>

<style scoped>
.console-orders-page { display: flex; min-width: 0; flex-direction: column; gap: 20px; }
.console-orders-page :deep(.orders-toolbar) { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 14px 20px; }
.console-orders-page :deep(.orders-status-filter) { width: 240px; max-width: 100%; }
.console-orders-page :deep(.orders-records) { min-width: 0; overflow: hidden; }
.orders-row-actions { flex-wrap: wrap; }
.orders-row-actions button { min-height: 34px; border: 1px solid var(--color-border); padding: 6px 10px; border-radius: 9px; white-space: nowrap; transition: color var(--motion-fast) ease, background-color var(--motion-fast) ease, border-color var(--motion-fast) ease; }
.orders-refund-action { color: var(--color-primary-hover); background: var(--color-primary-soft); }
.orders-refund-action:hover { border-color: var(--color-primary-border); background: var(--color-surface-soft); }
html.mr-console-theme .orders-refund-summary { border: 1px solid var(--color-border); background: var(--color-surface-soft); }
.orders-refund-summary > div { min-width: 0; gap: 16px; flex-wrap: wrap; }
.orders-refund-summary > div > span { min-width: 0; overflow-wrap: anywhere; }
@media (max-width: 639px) {
  .console-orders-page { gap: 18px; }
  .console-orders-page :deep(.orders-status-filter) { flex: 1 1 180px; }
  .console-orders-page :deep(.orders-records) { border: 0; background: transparent; box-shadow: none; overflow: visible; }
}
@media (pointer: coarse) { .orders-row-actions button { min-height: 44px; } }
@media (forced-colors: active) {
  .orders-row-actions button { border-color: ButtonText; }
}
</style>
