<template>
  <AppLayout>
    <div class="console-data-page console-admin-page console-admin-payment-dashboard space-y-6">
      <ChainRechargeOverview v-if="showChainOrders">
        <template #navigation>
          <ChainOrderTypeSwitch v-if="paymentEnabled" path="/admin/orders/dashboard" active />
        </template>
      </ChainRechargeOverview>
      <template v-else>
        <PaymentOverviewHeader v-model:days="days" :loading="loading" @refresh="loadDashboard" />
        <ChainOrderTypeSwitch v-if="paymentEnabled" path="/admin/orders/dashboard" :active="false" />
        <!-- Dashboard Content -->
        <div v-if="loading" class="flex items-center justify-center py-12">
          <LoadingSpinner />
        </div>
        <template v-else-if="stats">
          <OrderStatsCards :stats="stats" />
          <DailyRevenueChart :data="stats.daily_series || []" :loading="loading" />
          <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
            <PaymentMethodChart :methods="stats.payment_methods || []" />
            <div class="card p-4">
              <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">{{ t('payment.admin.topUsers') }}</h3>
              <div v-if="!hasTopUsers(stats.top_users)" class="flex h-32 items-center justify-center text-sm text-gray-500 dark:text-gray-400">{{ t('payment.admin.noData') }}</div>
              <div v-else class="space-y-2">
                <div v-for="[currency, users] in sortedTopUsers(stats.top_users)" :key="currency" class="space-y-2">
                  <p class="text-xs font-semibold text-gray-500 dark:text-gray-400">{{ currency }}</p>
                  <div v-for="(user, idx) in users" :key="user.user_id" class="flex items-center justify-between rounded-lg px-3 py-2 hover:bg-gray-50 dark:hover:bg-dark-700">
                    <div class="flex items-center gap-3">
                      <span :class="['flex h-6 w-6 items-center justify-center rounded-full text-xs font-bold', rankClass(idx)]">{{ idx + 1 }}</span>
                      <span class="text-sm text-gray-700 dark:text-gray-300">{{ user.email }}</span>
                    </div>
                    <span class="text-sm font-medium text-gray-900 dark:text-white">{{ formatMoney(currency, user.amount) }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import ChainRechargeOverview from '@/components/admin/payment/ChainRechargeOverview.vue'
import ChainOrderTypeSwitch from '@/components/payment/ChainOrderTypeSwitch.vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI } from '@/api/admin/payment'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { DashboardStats, TopUserPaymentStats } from '@/types/payment'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import PaymentOverviewHeader from '@/components/admin/payment/PaymentOverviewHeader.vue'
import OrderStatsCards from '@/components/admin/payment/OrderStatsCards.vue'
import DailyRevenueChart from '@/components/admin/payment/DailyRevenueChart.vue'
import PaymentMethodChart from '@/components/admin/payment/PaymentMethodChart.vue'

const { t } = useI18n()
const appStore = useAppStore()
const route = useRoute()
const paymentEnabled = computed(() => appStore.cachedPublicSettings?.payment_enabled !== false)
const showChainOrders = computed(() => !paymentEnabled.value || route.query.type === 'chain')

const days = ref<number>(30)
const loading = ref(false)
const stats = ref<DashboardStats | null>(null)

function rankClass(idx: number): string {
  if (idx === 0) return 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-400'
  if (idx === 1) return 'bg-gray-200 text-gray-600 dark:bg-gray-700 dark:text-gray-300'
  if (idx === 2) return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
}

function sortedTopUsers(usersByCurrency: Record<string, TopUserPaymentStats[]>): [string, TopUserPaymentStats[]][] {
  return Object.entries(usersByCurrency).sort(([left], [right]) => left.localeCompare(right))
}

function hasTopUsers(usersByCurrency: Record<string, TopUserPaymentStats[]>): boolean {
  return Object.values(usersByCurrency).some(users => users.length > 0)
}

function formatMoney(currency: string, amount: number): string {
  return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(amount)
}

async function loadDashboard() {
  if (showChainOrders.value) return
  loading.value = true
  try {
    const res = await adminPaymentAPI.getDashboard(days.value)
    stats.value = res.data
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    loading.value = false
  }
}

watch([days, showChainOrders], () => loadDashboard())
onMounted(() => loadDashboard())
</script>
