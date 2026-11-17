<template>
  <AppLayout>
    <div class="user-dashboard relative min-h-[12rem]">
      <header class="dashboard-intro">
        <div class="dashboard-intro__copy">
          <h1>{{ t('dashboard.title') }}</h1>
          <p>{{ t('dashboard.welcomeMessage') }}</p>
        </div>
        <span class="dashboard-intro__mark" aria-hidden="true">
          <svg viewBox="0 0 36 36" fill="none">
            <path d="M7 25V17M18 25V10M29 25V6" stroke="currentColor" stroke-width="4" stroke-linecap="round" />
            <path d="M4 31H32" stroke="currentColor" stroke-opacity=".25" stroke-width="2" stroke-linecap="round" />
          </svg>
        </span>
      </header>
      <AnimatePresence mode="wait">
        <motion.div
          v-if="loading && !stats"
          key="dashboard-loading"
          class="flex items-center justify-center py-12"
          :initial="fadeInitial"
          :animate="fadeAnimate"
          :exit="fadeExit"
          :transition="fadeTransition"
        >
          <LoadingSpinner />
        </motion.div>

        <motion.div
          v-else-if="stats"
          :key="'dashboard-content'"
          class="dashboard-content"
          :initial="contentInitial"
          :animate="fadeAnimate"
          :exit="fadeExit"
          :transition="fadeTransition"
        >
          <div
            ref="contentRoot"
            class="dashboard-content"
            :class="{ 'dashboard-reveal-pending': revealPending }"
          >
            <UserDashboardStats
              :stats="stats"
              :balance="user?.balance || 0"
              :is-simple="authStore.isSimpleMode"
              :platform-quotas="platformQuotas"
            />
            <div data-reveal class="dashboard-analytics">
              <UserDashboardCharts
                v-model:startDate="startDate"
                v-model:endDate="endDate"
                v-model:granularity="granularity"
                :loading="loadingCharts"
                :trend="trendData"
                :models="modelStats"
                @dateRangeChange="loadCharts"
                @granularityChange="loadCharts"
                @refresh="refreshAll"
              />
            </div>
            <div class="dashboard-activity-grid">
              <div data-reveal class="dashboard-activity">
                <UserDashboardRecentUsage :data="recentUsage" :loading="loadingUsage" />
              </div>
              <div data-reveal class="dashboard-actions">
                <UserDashboardQuickActions />
              </div>
            </div>
          </div>
        </motion.div>
      </AnimatePresence>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { AnimatePresence, motion } from 'motion-v'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'
import { useDashboardReveal } from '@/composables/useDashboardReveal'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const authStore = useAuthStore()
const { t } = useI18n()
const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingUsage = ref(false)
const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref('day')

const contentRoot = ref<HTMLElement | null>(null)
const prefersReducedMotion = usePrefersReducedMotion()
const { isPending: revealPending } = useDashboardReveal(contentRoot, {
  scopeKey: 'user-dashboard'
})

const fadeInitial = computed(() =>
  prefersReducedMotion.value ? { opacity: 1 } : { opacity: 0 }
)
/** Content enter is owned by GSAP reveal — avoid double opacity fade */
const contentInitial = { opacity: 1 }
const fadeAnimate = computed(() => ({ opacity: 1 }))
const fadeExit = computed(() => ({ opacity: 0 }))
const fadeTransition = computed(() => ({
  duration: prefersReducedMotion.value ? 0.01 : 0.18
}))

const loadStats = async () => {
  // Keep existing content visible on refresh to avoid full re-entrance flash
  if (!stats.value) loading.value = true
  try {
    await authStore.refreshUser()
    stats.value = await usageAPI.getDashboardStats()
  } catch (error) {
    console.error('Failed to load dashboard stats:', error)
  } finally {
    loading.value = false
  }
}
const loadCharts = async () => {
  loadingCharts.value = true
  try {
    const res = await Promise.all([
      usageAPI.getDashboardTrend({
        start_date: startDate.value,
        end_date: endDate.value,
        granularity: granularity.value as any
      }),
      usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })
    ])
    trendData.value = res[0].trend || []
    modelStats.value = res[1].models || []
  } catch (error) {
    console.error('Failed to load charts:', error)
  } finally {
    loadingCharts.value = false
  }
}
const loadRecent = async () => {
  loadingUsage.value = true
  try {
    const res = await usageAPI.getByDateRange(startDate.value, endDate.value)
    recentUsage.value = res.items.slice(0, 5)
  } catch (error) {
    console.error('Failed to load recent usage:', error)
  } finally {
    loadingUsage.value = false
  }
}
const loadPlatformQuotas = async () => {
  try {
    const data = await getMyPlatformQuotas()
    platformQuotas.value = data.platform_quotas ?? []
  } catch (error) {
    console.warn('Failed to load platform quotas:', error)
    platformQuotas.value = []
  }
}
const refreshAll = () => {
  loadStats()
  loadCharts()
  loadRecent()
  loadPlatformQuotas()
}

onMounted(() => {
  refreshAll()
})
</script>

<style scoped>
.user-dashboard {
  width: 100%;
  min-width: 0;
  color: var(--color-text-primary);
}

.dashboard-intro {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 28px;
}

.dashboard-intro__copy {
  min-width: 0;
}

.dashboard-intro h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 650;
  line-height: 1.4;
  letter-spacing: -0.035em;
}

.dashboard-intro p {
  margin-top: 7px;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.65;
}

.dashboard-intro__mark {
  display: grid;
  width: 52px;
  height: 52px;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 16px;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

.dashboard-intro__mark svg {
  width: 30px;
  height: 30px;
}

.dashboard-content {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 22px;
}

.dashboard-analytics,
.dashboard-activity,
.dashboard-actions {
  min-width: 0;
}

.dashboard-activity-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.8fr) minmax(260px, 1fr);
  align-items: start;
  gap: 22px;
  min-width: 0;
}

@media (max-width: 1199px) {
  .dashboard-activity-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 599px) {
  .dashboard-intro {
    gap: 16px;
    margin-bottom: 22px;
  }

  .dashboard-intro h1 {
    font-size: 24px;
  }

  .dashboard-intro__mark {
    width: 44px;
    height: 44px;
    border-radius: 13px;
  }

  .dashboard-content,
  .dashboard-activity-grid {
    gap: 18px;
  }
}
</style>
