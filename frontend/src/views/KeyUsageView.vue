<template>
  <div class="gateway-public prism-surface gateway-usage">
    <PublicGatewayHeader
      :site-name="siteName"
      :site-logo="siteLogo || brand.logo"
      :is-dark="isDark"
      :docs-url="docUrl"
      @toggle-theme="toggleTheme"
    />

    <main class="usage-main">
      <section class="usage-query" aria-labelledby="usage-title">
        <div class="usage-intro">
          <span class="usage-intro-icon" aria-hidden="true"><Icon name="chartBar" size="lg" /></span>
          <h1 id="usage-title">{{ t('keyUsage.title') }}</h1>
          <p>{{ t('keyUsage.subtitle') }}</p>
        </div>

        <div class="usage-query-panel prism-glass">
          <label class="usage-key-label" for="usage-api-key">API Key</label>
          <div class="usage-query-controls">
            <div class="usage-key-field">
              <Icon name="key" size="md" class="usage-key-icon" aria-hidden="true" />
              <input
                id="usage-api-key"
                v-model="apiKey"
                :type="keyVisible ? 'text' : 'password'"
                :placeholder="t('keyUsage.placeholder')"
                aria-describedby="usage-privacy-note"
                class="usage-input usage-key-input"
                @keydown.enter="queryKey"
              />
              <button
                type="button"
                class="usage-visibility"
                :aria-label="keyVisible ? t('common.hidePassword') : t('common.showPassword')"
                :aria-pressed="keyVisible"
                aria-controls="usage-api-key"
                @click="keyVisible = !keyVisible"
              >
                <Icon :name="keyVisible ? 'eye' : 'eyeOff'" size="md" aria-hidden="true" />
              </button>
            </div>
            <button
              type="button"
              :disabled="isQuerying"
              :aria-busy="isQuerying"
              class="prism-button usage-query-button"
              @click="queryKey"
            >
              <svg v-if="isQuerying" class="w-4 h-4 animate-spin" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="3" opacity="0.25" />
                <path d="M12 2a10 10 0 0 1 10 10" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
              </svg>
              <Icon v-else name="search" size="sm" aria-hidden="true" />
              {{ isQuerying ? t('keyUsage.querying') : t('keyUsage.query') }}
            </button>
          </div>
          <p id="usage-privacy-note" class="usage-privacy">
            <Icon name="shield" size="sm" aria-hidden="true" />
            {{ t('keyUsage.privacyNote') }}
          </p>
        </div>
      </section>

      <div v-if="!showResults" class="usage-welcome">
        <section class="usage-welcome-item">
          <span class="usage-welcome-icon" aria-hidden="true"><Icon name="key" size="md" /></span>
          <div>
            <h2>{{ t('keyUsage.detailInfo') }}</h2>
            <p>{{ t('keyUsage.walletBalance') }} · {{ t('keyUsage.remainingQuota') }}</p>
          </div>
        </section>
        <section class="usage-welcome-item">
          <span class="usage-welcome-icon" aria-hidden="true"><Icon name="chartBar" size="md" /></span>
          <div>
            <h2>{{ t('keyUsage.tokenStats') }}</h2>
            <p>{{ t('keyUsage.requests') }} · {{ t('keyUsage.totalTokens') }}</p>
          </div>
        </section>
        <section class="usage-welcome-item">
          <span class="usage-welcome-icon" aria-hidden="true"><Icon name="clock" size="md" /></span>
          <div>
            <h2>{{ t('keyUsage.dailyDetail') }}</h2>
            <p>{{ t('keyUsage.date') }} · {{ t('keyUsage.modelStats') }}</p>
          </div>
        </section>
      </div>

      <section v-if="showDatePicker" class="usage-date-toolbar" :aria-label="t('keyUsage.dateRange')">
        <span class="usage-toolbar-label">{{ t('keyUsage.dateRange') }}</span>
        <div class="usage-range-options">
          <button
            v-for="range in dateRanges"
            :key="range.key"
            type="button"
            class="usage-range-button"
            :class="{ 'is-selected': currentRange === range.key }"
            :aria-pressed="currentRange === range.key"
            @click="setDateRange(range.key)"
          >{{ range.label }}</button>
        </div>
        <div v-if="currentRange === 'custom'" class="usage-custom-dates">
          <input
            v-model="customStartDate"
            type="date"
            :aria-label="t('dates.startDate')"
            class="usage-input usage-date-input"
          />
          <span aria-hidden="true">-</span>
          <input
            v-model="customEndDate"
            type="date"
            :aria-label="t('dates.endDate')"
            class="usage-input usage-date-input"
          />
          <button type="button" class="usage-apply-button" @click="queryKey">{{ t('keyUsage.apply') }}</button>
        </div>
      </section>

      <!-- Results Container -->
      <div v-if="showResults">
        <!-- Loading Skeleton -->
        <div v-if="showLoading" class="usage-results-stack">
          <div class="usage-ring-grid usage-ring-grid-two">
            <div class="usage-data-panel usage-loading-panel">
              <div class="skeleton h-5 w-24 mb-6"></div>
              <div class="flex justify-center"><div class="skeleton w-44 h-44 rounded-full"></div></div>
            </div>
            <div class="usage-data-panel usage-loading-panel">
              <div class="skeleton h-5 w-24 mb-6"></div>
              <div class="flex justify-center"><div class="skeleton w-44 h-44 rounded-full"></div></div>
            </div>
          </div>
          <div class="usage-data-panel usage-loading-panel">
            <div class="skeleton h-5 w-32 mb-6"></div>
            <div class="space-y-4">
              <div class="skeleton h-4 w-full"></div>
              <div class="skeleton h-4 w-3/4"></div>
              <div class="skeleton h-4 w-5/6"></div>
              <div class="skeleton h-4 w-2/3"></div>
            </div>
          </div>
        </div>

        <!-- Result Content -->
        <div v-else-if="resultData" class="usage-results-stack">
          <!-- Status Badge -->
          <div v-if="statusInfo" class="usage-status usage-reveal">
            <div class="usage-status-pill">
              <span
                class="usage-status-dot"
                :class="statusInfo.isActive ? 'bg-emerald-500' : 'bg-rose-500'"
              ></span>
              <span class="usage-status-label">{{ statusInfo.label }}</span>
              <span class="usage-muted">|</span>
              <span class="usage-muted">{{ statusInfo.statusText }}</span>
            </div>
          </div>

          <div class="usage-overview" :class="{ 'usage-overview-single': ringItems.length === 1 && detailRows.length > 0 }">
            <!-- Ring Cards Grid -->
            <div v-if="ringItems.length > 0" :class="ringGridClass">
              <div
                v-for="(ring, i) in ringItems"
                :key="i"
                class="usage-data-panel usage-ring-card usage-reveal"
              >
                <div class="usage-ring-heading">
                  <h2 class="usage-panel-title">
                    {{ ring.title }}
                  </h2>
                  <!-- Clock icon -->
                  <svg v-if="ring.iconType === 'clock'" class="usage-ring-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>
                  </svg>
                  <!-- Calendar icon -->
                  <svg v-else-if="ring.iconType === 'calendar'" class="usage-ring-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="3" y="4" width="18" height="18" rx="2" ry="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/>
                  </svg>
                  <!-- Dollar icon -->
                  <svg v-else class="usage-ring-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <line x1="12" y1="1" x2="12" y2="23"/><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>
                  </svg>
                </div>
                <div class="flex justify-center">
                  <div class="relative">
                    <svg class="w-44 h-44" viewBox="0 0 160 160">
                      <circle cx="80" cy="80" r="68" fill="none" :stroke="ringTrackColor" stroke-width="10"/>
                      <circle
                        class="progress-ring"
                        cx="80" cy="80" r="68" fill="none"
                        :stroke="`url(#ring-grad-${i})`"
                        stroke-width="10" stroke-linecap="round"
                        :stroke-dasharray="CIRCUMFERENCE.toFixed(2)"
                        :stroke-dashoffset="getRingOffset(ring)"
                      />
                      <defs>
                        <linearGradient :id="`ring-grad-${i}`" x1="0%" y1="0%" x2="100%" y2="100%">
                          <stop offset="0%" :stop-color="RING_GRADIENTS[i % 4].from"/>
                          <stop offset="100%" :stop-color="RING_GRADIENTS[i % 4].to"/>
                        </linearGradient>
                      </defs>
                    </svg>
                    <div class="absolute inset-0 flex flex-col items-center justify-center">
                      <template v-if="ring.isBalance">
                        <span class="usage-ring-balance tabular-nums" :style="{ color: RING_GRADIENTS[i % 4].from }">
                          {{ ring.amount }}
                        </span>
                      </template>
                      <template v-else>
                        <span class="usage-ring-percent tabular-nums">
                          {{ displayPcts[i] ?? 0 }}%
                        </span>
                        <span class="usage-ring-caption">{{ t('keyUsage.used') }}</span>
                        <span
                          class="usage-ring-amount tabular-nums"
                          :style="{ color: RING_GRADIENTS[i % 4].from }"
                        >{{ ring.amount }}</span>
                        <p v-if="ring.resetAt && formatResetTime(ring.resetAt)" class="usage-ring-caption tabular-nums">
                          ⟳ {{ formatResetTime(ring.resetAt) }}
                        </p>
                      </template>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <!-- Detail Card -->
            <div
              v-if="detailRows.length > 0"
              class="usage-data-panel usage-reveal"
            >
              <div class="usage-panel-heading">
                <h2 class="usage-panel-title">{{ t('keyUsage.detailInfo') }}</h2>
              </div>
              <div class="usage-detail-list">
                <div
                  v-for="(row, i) in detailRows"
                  :key="i"
                  class="usage-detail-row"
                >
                  <div class="usage-detail-label">
                    <div class="w-8 h-8 rounded-lg flex items-center justify-center" :class="row.iconBg">
                      <svg
                        class="w-4 h-4"
                        :class="row.iconColor"
                        viewBox="0 0 24 24" fill="none" stroke="currentColor"
                        stroke-width="2" stroke-linecap="round" stroke-linejoin="round"
                        v-html="row.iconSvg"
                      ></svg>
                    </div>
                    <span class="usage-label">{{ row.label }}</span>
                  </div>
                  <span class="usage-detail-value tabular-nums" :class="row.valueClass || 'usage-value'">
                    {{ row.value }}
                  </span>
                </div>
              </div>
            </div>

          </div>

          <!-- Usage Stats Card -->
          <div
            v-if="usageStatCells.length > 0"
            class="usage-data-panel usage-reveal"
          >
            <div class="usage-panel-heading">
              <h2 class="usage-panel-title">{{ t('keyUsage.tokenStats') }}</h2>
            </div>
            <div class="usage-stat-grid">
              <div
                v-for="(cell, i) in usageStatCells"
                :key="i"
                class="usage-stat-cell"
              >
                <div class="usage-stat-label">{{ cell.label }}</div>
                <div class="usage-stat-value tabular-nums">{{ cell.value }}</div>
              </div>
            </div>
          </div>

          <!-- Daily Usage Table -->
          <div
            v-if="showDailyUsage"
            class="usage-data-panel usage-reveal"
          >
            <div class="usage-panel-heading usage-table-heading">
              <h2 class="usage-panel-title">{{ t('keyUsage.dailyDetail') }}</h2>
              <div class="usage-daily-options">
                <button
                  v-for="option in dailyUsageOptions"
                  :key="option.value"
                  @click="setDailyUsageDays(option.value)"
                  class="usage-range-button"
                  :class="{ 'is-selected': dailyUsageDays === option.value }"
                  :aria-pressed="dailyUsageDays === option.value"
                >
                  {{ option.label }}
                </button>
              </div>
            </div>
            <div v-if="dailyUsageRows.length > 0" class="usage-table-scroll">
              <table class="usage-table">
                <thead>
                  <tr class="usage-table-head">
                    <th scope="col">{{ t('keyUsage.date') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.requests') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.inputTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.outputTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cacheReadTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cacheWriteTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cost') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="row in dailyUsageRows"
                    :key="row.date"
                    class="usage-table-row"
                  >
                    <td class="usage-table-identifier">{{ row.date }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(row.requests) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(row.input_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(row.output_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(row.cache_read_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(row.cache_write_tokens) }}</td>
                    <td class="usage-align-right usage-table-cost tabular-nums">{{ usd(row.actual_cost != null ? row.actual_cost : row.cost) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="usage-table-empty">
              {{ t('keyUsage.noDailyUsage') }}
            </div>
          </div>

          <!-- Model Stats Table -->
          <div
            v-if="modelStats.length > 0"
            class="usage-data-panel usage-reveal"
          >
            <div class="usage-panel-heading">
              <h2 class="usage-panel-title">{{ t('keyUsage.modelStats') }}</h2>
            </div>
            <div class="usage-table-scroll">
              <table class="usage-table">
                <thead>
                  <tr class="usage-table-head">
                    <th scope="col">{{ t('keyUsage.model') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.requests') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.inputTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.outputTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cacheCreationTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cacheReadTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.totalTokens') }}</th>
                    <th class="usage-align-right" scope="col">{{ t('keyUsage.cost') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="(m, i) in modelStats"
                    :key="i"
                    class="usage-table-row"
                  >
                    <td class="usage-table-identifier usage-model-name">{{ m.model || '-' }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.requests) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.input_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.output_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.cache_creation_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.cache_read_tokens) }}</td>
                    <td class="usage-align-right tabular-nums">{{ fmtNum(m.total_tokens) }}</td>
                    <td class="usage-align-right usage-table-cost tabular-nums">{{ usd(m.actual_cost != null ? m.actual_cost : m.cost) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </main>

    <!-- Footer (same pattern as HomeView) -->
    <footer class="usage-footer">
      <div class="usage-footer-inner">
        <p class="usage-footer-copy">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex items-center gap-4">
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="usage-footer-link"
          >{{ t('home.docs') }}</a>
          <a
            :href="githubUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="usage-footer-link"
          >GitHub</a>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import { useAppStore } from '@/stores'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import PublicGatewayHeader from '@/components/layout/PublicGatewayHeader.vue'
import '@/styles/prism.css'
import '@/styles/public-gateway.css'
import Icon from '@/components/icons/Icon.vue'
import { buildGatewayUrl } from '@/api/client'
import { formatDateLocalInput } from '@/utils/format'
import { sanitizeUrl } from '@/utils/url'
import { toggleThemeWithTransition } from '@/utils/themeTransition'

const { t, locale } = useI18n()
const appStore = useAppStore()
const subscriptionFeatureEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))

// ==================== Site Settings (same as HomeView) ====================

const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || brand.name)
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const githubUrl = brand.repository

// ==================== Theme (same as HomeView) ====================

const isDark = ref(document.documentElement.classList.contains('dark'))

function toggleTheme(event?: MouseEvent) {
  isDark.value = toggleThemeWithTransition(isDark.value, event)
}

const currentYear = computed(() => new Date().getFullYear())

// ==================== Key Query State ====================

const apiKey = ref('')
const keyVisible = ref(false)
const isQuerying = ref(false)
const showResults = ref(false)
const showLoading = ref(false)
const showDatePicker = ref(false)
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const resultData = ref<any>(null)
const now = ref(new Date())
let resetTimer: ReturnType<typeof setInterval> | null = null

// ==================== Date Range State ====================

type DateRangeKey = 'today' | '7d' | '30d' | 'custom'
const currentRange = ref<DateRangeKey>('today')
const customStartDate = ref('')
const customEndDate = ref('')
const dailyUsageDays = ref<7 | 30 | 90>(30)

const dateRanges = computed(() => [
  { key: 'today' as const, label: t('keyUsage.dateRangeToday') },
  { key: '7d' as const, label: t('keyUsage.dateRange7d') },
  { key: '30d' as const, label: t('keyUsage.dateRange30d') },
  { key: 'custom' as const, label: t('keyUsage.dateRangeCustom') },
])

const dailyUsageOptions = computed(() => [
  { value: 7 as const, label: t('keyUsage.dateRange7d') },
  { value: 30 as const, label: t('keyUsage.dateRange30d') },
  { value: 90 as const, label: t('keyUsage.dateRange90d') },
])

function setDateRange(key: DateRangeKey) {
  currentRange.value = key
  if (key !== 'custom') {
    queryKey()
  }
}

function getDateParams(): string {
  const now = new Date()
  const params = new URLSearchParams()

  if (currentRange.value === 'custom') {
    if (customStartDate.value && customEndDate.value) {
      params.set('start_date', customStartDate.value)
      params.set('end_date', customEndDate.value)
    }
  } else {
    const end = formatDateLocalInput(now)
    let start: string
    switch (currentRange.value) {
      case 'today': start = end; break
      case '7d': start = formatDateLocalInput(new Date(now.getTime() - 7 * 86400000)); break
      case '30d': start = formatDateLocalInput(new Date(now.getTime() - 30 * 86400000)); break
      default: start = formatDateLocalInput(new Date(now.getTime() - 30 * 86400000))
    }
    params.set('start_date', start)
    params.set('end_date', end)
  }
  params.set('days', String(dailyUsageDays.value))
  params.set('timezone', getBrowserTimezone())
  return params.toString()
}

function setDailyUsageDays(days: 7 | 30 | 90) {
  if (dailyUsageDays.value === days) return
  dailyUsageDays.value = days
  if (resultData.value && apiKey.value.trim()) {
    queryKey()
  }
}

// ==================== Ring Animation ====================

const CIRCUMFERENCE = 2 * Math.PI * 68
const RING_GRADIENTS = [
  { from: 'var(--gateway-ring-primary)', to: 'var(--gateway-ring-secondary)' },
  { from: 'var(--gateway-ring-secondary)', to: 'var(--gateway-ring-primary)' },
  { from: 'var(--gateway-ring-primary)', to: 'var(--prism-mint)' },
  { from: 'var(--gateway-ring-secondary)', to: 'var(--prism-mint)' },
]

const ringAnimated = ref(false)
const displayPcts = ref<number[]>([])
let ringAnimationFrame: number | null = null
let ringAnimationTimer: ReturnType<typeof setTimeout> | null = null
let ringAnimationVersion = 0
let ringAnimationDisposed = false

const ringTrackColor = 'var(--gateway-ring-track)'

interface RingItem {
  title: string
  pct: number
  amount: string
  isBalance?: boolean
  iconType: 'clock' | 'calendar' | 'dollar'
  resetAt?: string | null
}

function getRingOffset(ring: RingItem): number {
  if (!ringAnimated.value) return CIRCUMFERENCE
  if (ring.isBalance) return 0
  return CIRCUMFERENCE - (Math.min(ring.pct, 100) / 100) * CIRCUMFERENCE
}

function stopRingAnimation() {
  ringAnimationVersion += 1
  if (ringAnimationFrame !== null) {
    cancelAnimationFrame(ringAnimationFrame)
    ringAnimationFrame = null
  }
  if (ringAnimationTimer !== null) {
    clearTimeout(ringAnimationTimer)
    ringAnimationTimer = null
  }
}

function triggerRingAnimation(items: RingItem[]) {
  if (ringAnimationDisposed) return
  stopRingAnimation()
  const animationVersion = ringAnimationVersion
  const targets = items.map(item => item.isBalance ? 0 : item.pct)
  ringAnimated.value = false
  displayPcts.value = items.map(() => 0)

  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    ringAnimated.value = true
    displayPcts.value = targets
    return
  }

  nextTick(() => {
    if (animationVersion !== ringAnimationVersion) return
    ringAnimationFrame = requestAnimationFrame(() => {
      ringAnimationFrame = null
      if (animationVersion !== ringAnimationVersion) return
      ringAnimationTimer = setTimeout(() => {
        ringAnimationTimer = null
        if (animationVersion !== ringAnimationVersion) return
        ringAnimated.value = true

        // Animate percentage numbers
        const duration = 1000
        const startTime = performance.now()

        function tick() {
          ringAnimationFrame = null
          if (animationVersion !== ringAnimationVersion) return
          const elapsed = performance.now() - startTime
          const p = Math.min(elapsed / duration, 1)
          const ease = 1 - Math.pow(1 - p, 3)
          displayPcts.value = targets.map(target => Math.round(ease * target))
          if (p < 1) ringAnimationFrame = requestAnimationFrame(tick)
        }
        ringAnimationFrame = requestAnimationFrame(tick)
      }, 50)
    })
  })
}

// ==================== Computed Data ====================

const statusInfo = computed(() => {
  const data = resultData.value
  if (!data) return null

  if (data.mode === 'quota_limited') {
    const isValid = data.isValid !== false
    const statusMap: Record<string, string> = {
      active: 'Active',
      quota_exhausted: 'Quota Exhausted',
      expired: 'Expired',
    }
    return {
      label: t('keyUsage.quotaMode'),
      statusText: statusMap[data.status] || data.status || 'Unknown',
      isActive: isValid && data.status === 'active',
    }
  }

  return {
    label: data.planName || t('keyUsage.walletBalance'),
    statusText: 'Active',
    isActive: true,
  }
})

const ringItems = computed<RingItem[]>(() => {
  const data = resultData.value
  if (!data) return []

  const items: RingItem[] = []

  if (data.mode === 'quota_limited') {
    if (data.quota) {
      const pct = data.quota.limit > 0 ? Math.min(Math.round((data.quota.used / data.quota.limit) * 100), 100) : 0
      items.push({ title: t('keyUsage.totalQuota'), pct, amount: `${usd(data.quota.used)} / ${usd(data.quota.limit)}`, iconType: 'dollar' })
    }
    if (data.rate_limits) {
      const windowLabels: Record<string, string> = { '5h': t('keyUsage.limit5h'), '1d': t('keyUsage.limitDaily'), '7d': t('keyUsage.limit7d') }
      const windowIcons: Record<string, 'clock' | 'calendar'> = { '5h': 'clock', '1d': 'calendar', '7d': 'calendar' }
      for (const rl of data.rate_limits) {
        const pct = rl.limit > 0 ? Math.min(Math.round((rl.used / rl.limit) * 100), 100) : 0
        items.push({
          title: windowLabels[rl.window] || rl.window,
          pct,
          amount: `${usd(rl.used)} / ${usd(rl.limit)}`,
          iconType: windowIcons[rl.window] || 'clock',
          resetAt: rl.reset_at,
        })
      }
    }
  } else {
    if (data.subscription) {
      const sub = data.subscription
      const limits = [
        { label: t('keyUsage.limitDaily'), usage: sub.daily_usage_usd, limit: sub.daily_limit_usd },
        { label: t('keyUsage.limitWeekly'), usage: sub.weekly_usage_usd, limit: sub.weekly_limit_usd },
        { label: t('keyUsage.limitMonthly'), usage: sub.monthly_usage_usd, limit: sub.monthly_limit_usd },
      ]
      for (const l of limits) {
        if (l.limit != null && l.limit > 0) {
          const pct = Math.min(Math.round((l.usage / l.limit) * 100), 100)
          items.push({ title: l.label, pct, amount: `${usd(l.usage)} / ${usd(l.limit)}`, iconType: 'calendar' })
        }
      }
    }
    if (!data.subscription && data.balance != null) {
      items.push({ title: t('keyUsage.walletBalance'), pct: 0, amount: usd(data.balance), isBalance: true, iconType: 'dollar' })
    }
  }

  return items
})

const ringGridClass = computed(() => {
  const len = ringItems.value.length
  if (len === 1) return 'usage-ring-grid usage-ring-grid-single'
  if (len === 2) return 'usage-ring-grid usage-ring-grid-two'
  if (len === 4) return 'usage-ring-grid usage-ring-grid-four'
  return 'usage-ring-grid'
})

interface DetailRow {
  iconBg: string
  iconColor: string
  iconSvg: string
  label: string
  value: string
  valueClass: string
}

function getUsageColor(pct: number): string {
  if (pct > 90) return 'text-rose-500'
  if (pct > 70) return 'text-amber-500'
  return 'text-emerald-500'
}

const detailRows = computed<DetailRow[]>(() => {
  const data = resultData.value
  if (!data) return []

  const rows: DetailRow[] = []
  const ICON_SHIELD = '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>'
  const ICON_CALENDAR = '<rect x="3" y="4" width="18" height="18" rx="2" ry="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/>'
  const ICON_DOLLAR = '<line x1="12" y1="1" x2="12" y2="23"/><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>'
  const ICON_CHECK = '<polyline points="20 6 9 17 4 12"/>'

  if (data.mode === 'quota_limited') {
    if (data.quota) {
      const remainColor = data.quota.remaining <= 0 ? 'text-rose-500'
        : data.quota.remaining < data.quota.limit * 0.1 ? 'text-amber-500'
        : 'text-emerald-500'
      rows.push({
        iconBg: 'bg-emerald-500/10', iconColor: 'text-emerald-500', iconSvg: ICON_SHIELD,
        label: t('keyUsage.remainingQuota'), value: usd(data.quota.remaining), valueClass: remainColor,
      })
    }
    if (data.expires_at) {
      const daysLeft = data.days_until_expiry
      let expiryStr = formatDate(data.expires_at)
      if (daysLeft != null) {
        expiryStr += daysLeft > 0 ? ` ${t('keyUsage.daysLeft', { days: daysLeft })}` : daysLeft === 0 ? ` ${t('keyUsage.todayExpires')}` : ''
      }
      rows.push({
        iconBg: 'bg-amber-500/10', iconColor: 'text-amber-500', iconSvg: ICON_CALENDAR,
        label: t('keyUsage.expiresAt'), value: expiryStr, valueClass: '',
      })
    }
    if (data.rate_limits) {
      const windowMap: Record<string, string> = { '5h': '5H', '1d': locale.value === 'zh' ? '日' : 'D', '7d': '7D' }
      for (const rl of data.rate_limits) {
        const pct = rl.limit > 0 ? (rl.used / rl.limit) * 100 : 0
        let valueStr = `${usd(rl.used)} / ${usd(rl.limit)}`
        const resetStr = formatResetTime(rl.reset_at)
        if (resetStr) {
          valueStr += ` (⟳ ${resetStr})`
        }
        rows.push({
          iconBg: 'bg-primary-500/10', iconColor: 'text-primary-500', iconSvg: ICON_DOLLAR,
          label: `${t('keyUsage.usedQuota')} (${windowMap[rl.window] || rl.window})`,
          value: valueStr,
          valueClass: getUsageColor(pct),
        })
      }
    }
  } else {
    rows.push({
      iconBg: 'bg-emerald-500/10', iconColor: 'text-emerald-500', iconSvg: ICON_CHECK,
      // 订阅功能关闭后这一行只会是「钱包余额」，标签改用不带「订阅」字样的「计费方式」。
      label: subscriptionFeatureEnabled.value ? t('keyUsage.subscriptionType') : t('keyUsage.billingType'),
      value: data.planName || t('keyUsage.walletBalance'), valueClass: '',
    })

    if (data.subscription) {
      const sub = data.subscription
      if (sub.daily_limit_usd > 0) {
        const pct = (sub.daily_usage_usd / sub.daily_limit_usd) * 100
        rows.push({
          iconBg: 'bg-primary-500/10', iconColor: 'text-primary-500', iconSvg: ICON_DOLLAR,
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '日' : 'D'})`, value: `${usd(sub.daily_usage_usd)} / ${usd(sub.daily_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.weekly_limit_usd > 0) {
        const pct = (sub.weekly_usage_usd / sub.weekly_limit_usd) * 100
        rows.push({
          iconBg: 'bg-indigo-500/10', iconColor: 'text-indigo-500', iconSvg: ICON_DOLLAR,
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '周' : 'W'})`, value: `${usd(sub.weekly_usage_usd)} / ${usd(sub.weekly_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.monthly_limit_usd > 0) {
        const pct = (sub.monthly_usage_usd / sub.monthly_limit_usd) * 100
        rows.push({
          iconBg: 'bg-emerald-500/10', iconColor: 'text-emerald-500', iconSvg: ICON_DOLLAR,
          label: `${t('keyUsage.usedQuota')} (${locale.value === 'zh' ? '月' : 'M'})`, value: `${usd(sub.monthly_usage_usd)} / ${usd(sub.monthly_limit_usd)}`, valueClass: getUsageColor(pct),
        })
      }
      if (sub.expires_at) {
        rows.push({
          iconBg: 'bg-amber-500/10', iconColor: 'text-amber-500', iconSvg: ICON_CALENDAR,
          label: t('keyUsage.subscriptionExpires'), value: formatDate(sub.expires_at), valueClass: '',
        })
      }
    }

    const remainColor = data.remaining != null
      ? (data.remaining <= 0 ? 'text-rose-500' : data.remaining < 10 ? 'text-amber-500' : 'text-emerald-500')
      : ''
    rows.push({
      iconBg: 'bg-emerald-500/10', iconColor: 'text-emerald-500', iconSvg: ICON_SHIELD,
      label: t('keyUsage.remainingQuota'), value: data.remaining != null ? usd(data.remaining) : '-', valueClass: remainColor,
    })
  }

  return rows
})

interface StatCell {
  label: string
  value: string
}

const usageStatCells = computed<StatCell[]>(() => {
  const usage = resultData.value?.usage
  if (!usage) return []

  const today = usage.today || {}
  const total = usage.total || {}

  return [
    { label: t('keyUsage.todayRequests'), value: fmtNum(today.requests) },
    { label: t('keyUsage.todayInputTokens'), value: fmtNum(today.input_tokens) },
    { label: t('keyUsage.todayOutputTokens'), value: fmtNum(today.output_tokens) },
    { label: t('keyUsage.todayTokens'), value: fmtNum(today.total_tokens) },
    { label: t('keyUsage.todayCacheCreation'), value: fmtNum(today.cache_creation_tokens) },
    { label: t('keyUsage.todayCacheRead'), value: fmtNum(today.cache_read_tokens) },
    { label: t('keyUsage.todayCost'), value: usd(today.actual_cost) },
    { label: t('keyUsage.rpmTpm'), value: `${usage.rpm || 0} / ${usage.tpm || 0}` },
    { label: t('keyUsage.totalRequests'), value: fmtNum(total.requests) },
    { label: t('keyUsage.totalInputTokens'), value: fmtNum(total.input_tokens) },
    { label: t('keyUsage.totalOutputTokens'), value: fmtNum(total.output_tokens) },
    { label: t('keyUsage.totalTokensLabel'), value: fmtNum(total.total_tokens) },
    { label: t('keyUsage.totalCacheCreation'), value: fmtNum(total.cache_creation_tokens) },
    { label: t('keyUsage.totalCacheRead'), value: fmtNum(total.cache_read_tokens) },
    { label: t('keyUsage.totalCost'), value: usd(total.actual_cost) },
    { label: t('keyUsage.avgDuration'), value: usage.average_duration_ms ? `${Math.round(usage.average_duration_ms)} ms` : '-' },
  ]
})

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const modelStats = computed<any[]>(() => resultData.value?.model_stats || [])

interface DailyUsageRow {
  date: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  cost: number
  actual_cost?: number
}

const dailyUsageRows = computed<DailyUsageRow[]>(() => {
  const rows = resultData.value?.daily_usage
  return Array.isArray(rows) ? rows : []
})

const showDailyUsage = computed(() => Boolean(resultData.value && Array.isArray(resultData.value.daily_usage)))

// ==================== Utility Functions ====================

function usd(value: number | null | undefined): string {
  if (value == null || value < 0) return '-'
  return '$' + Number(value).toFixed(2)
}

function fmtNum(val: number | null | undefined): string {
  if (val == null) return '-'
  return val.toLocaleString()
}

function formatDate(iso: string | null | undefined): string {
  if (!iso) return '-'
  const d = new Date(iso)
  const loc = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return d.toLocaleDateString(loc, { year: 'numeric', month: 'long', day: 'numeric' })
}

function getBrowserTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

// ==================== API Query ====================

async function fetchUsage(key: string) {
  const dateParams = getDateParams()
  const url = buildGatewayUrl('/v1/usage') + (dateParams ? '?' + dateParams : '')
  const res = await fetch(url, {
    headers: { 'Authorization': 'Bearer ' + key },
  })
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    const msg = body?.error?.message || body?.message || `${t('keyUsage.queryFailed')} (${res.status})`
    throw new Error(msg)
  }
  return await res.json()
}

async function queryKey() {
  if (isQuerying.value) return
  const key = apiKey.value.trim()
  if (!key) {
    appStore.showInfo(t('keyUsage.enterApiKey'))
    return
  }

  isQuerying.value = true
  showResults.value = true
  showLoading.value = true
  resultData.value = null

  try {
    const data = await fetchUsage(key)
    resultData.value = data
    showLoading.value = false
    showDatePicker.value = true

    // Trigger ring animations after DOM update
    nextTick(() => {
      if (!ringAnimationDisposed) triggerRingAnimation(ringItems.value)
    })

    appStore.showSuccess(t('keyUsage.querySuccess'))
  } catch (err) {
    showResults.value = false
    showLoading.value = false
    appStore.showError((err as Error).message || t('keyUsage.queryFailedRetry'))
  } finally {
    isQuerying.value = false
  }
}

// ==================== Lifecycle ====================

function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (savedTheme !== 'light') {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

function formatResetTime(resetAt: string | null | undefined): string {
  if (!resetAt) return ''
  const diff = new Date(resetAt).getTime() - now.value.getTime()
  if (diff <= 0) return t('keyUsage.resetNow')
  const days = Math.floor(diff / 86400000)
  const hours = Math.floor((diff % 86400000) / 3600000)
  const mins = Math.floor((diff % 3600000) / 60000)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

onMounted(() => {
  initTheme()
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
  resetTimer = setInterval(() => { now.value = new Date() }, 60000)
})

onUnmounted(() => {
  ringAnimationDisposed = true
  stopRingAnimation()
  if (resetTimer) clearInterval(resetTimer)
})
</script>

<style scoped>
.gateway-usage {
  display: flex;
  min-height: 100svh;
  flex-direction: column;
  padding-top: 20px;
}
.gateway-usage :deep(.gateway-header) {
  width: min(1320px, calc(100% - 40px));
}
.usage-main {
  width: min(1180px, calc(100% - 64px));
  flex: 1;
  margin: 0 auto;
  padding: clamp(48px, 6vw, 80px) 0 72px;
}
.usage-query {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
  align-items: center;
  gap: 48px;
  margin-bottom: 32px;
}
.usage-intro,
.usage-query-panel,
.usage-key-field,
.usage-welcome-item > div {
  min-width: 0;
}
.usage-intro-icon,
.usage-welcome-icon {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  color: var(--prism-link);
  background: color-mix(in srgb, var(--prism-primary) 10%, var(--prism-panel));
}
.usage-intro-icon {
  width: 48px;
  height: 48px;
  margin-bottom: 18px;
  border: 1px solid color-mix(in srgb, var(--prism-primary) 20%, var(--prism-border));
  border-radius: 16px;
  box-shadow: inset 0 1px 0 var(--prism-highlight);
}
.usage-intro h1 {
  margin: 0;
  color: var(--prism-text);
  font-size: clamp(28px, 3vw, 38px);
  font-weight: 700;
  line-height: 1.25;
  letter-spacing: -0.04em;
  overflow-wrap: anywhere;
}
.usage-intro p {
  max-width: 430px;
  margin: 14px 0 0;
  color: var(--prism-body);
  font-size: 15px;
  line-height: 1.8;
}
.usage-query-panel {
  padding: 28px;
  border-radius: 24px;
}
.usage-key-label {
  display: block;
  margin-bottom: 12px;
  color: var(--prism-text);
  font-size: 14px;
  font-weight: 650;
}
.usage-query-controls {
  display: flex;
  align-items: stretch;
  gap: 10px;
}
.usage-key-field {
  position: relative;
  flex: 1;
}
.usage-key-icon {
  position: absolute;
  top: 50%;
  left: 15px;
  color: var(--prism-muted);
  pointer-events: none;
  transform: translateY(-50%);
}
.usage-input {
  width: 100%;
  min-width: 0;
  min-height: 48px;
  border: 1px solid var(--prism-border);
  border-radius: 12px;
  color: var(--prism-text);
  background: var(--prism-panel);
  font-size: 14px;
  transition: border-color 180ms ease, box-shadow 180ms ease;
}
.usage-input::placeholder {
  color: var(--prism-muted);
}
.usage-input:focus {
  border-color: var(--prism-primary);
  outline: none;
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--prism-primary) 18%, transparent);
}
.usage-key-input {
  height: 52px;
  padding: 12px 48px 12px 44px;
  font-family: var(--font-mono, ui-monospace, monospace);
}
.usage-visibility {
  position: absolute;
  top: 4px;
  right: 3px;
  display: inline-flex;
  width: 44px;
  height: 44px;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  color: var(--prism-muted);
  transition: color 180ms ease, background-color 180ms ease;
}
.usage-visibility:hover {
  color: var(--prism-link);
  background: var(--prism-soft);
}
.gateway-usage button:focus-visible,
.usage-footer-link:focus-visible {
  outline: 2px solid var(--prism-primary);
  outline-offset: 3px;
}
.usage-query-button {
  min-width: 108px;
  flex-shrink: 0;
  padding: 12px 20px;
  border-radius: 12px;
}
.usage-query-button:disabled {
  opacity: 0.65;
  cursor: wait;
  transform: none;
}
.usage-privacy {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin: 14px 0 0;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.65;
}
.usage-privacy svg {
  flex-shrink: 0;
  margin-top: 2px;
}
.usage-welcome {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 28px;
  margin-top: 40px;
  padding: 32px 0;
  border-top: 1px solid var(--prism-border);
}
.usage-welcome-item {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 13px;
}
.usage-welcome-icon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
}
.usage-welcome h2 {
  margin: 1px 0 7px;
  color: var(--prism-text);
  font-size: 14px;
  font-weight: 650;
}
.usage-welcome p {
  margin: 0;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}
.usage-date-toolbar {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin: 0 0 24px;
  padding: 12px 16px;
  border: 1px solid var(--prism-border);
  border-radius: 16px;
  background: var(--prism-soft);
}
.usage-toolbar-label {
  color: var(--prism-body);
  font-size: 13px;
  font-weight: 600;
}
.usage-range-options,
.usage-daily-options {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: 4px;
}
.usage-range-button,
.usage-apply-button {
  min-height: 44px;
  padding: 10px 14px;
  border: 1px solid transparent;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
  transition: color 180ms ease, border-color 180ms ease, background-color 180ms ease;
}
.usage-range-button {
  color: var(--prism-body);
}
.usage-range-button:hover {
  color: var(--prism-text);
  border-color: var(--prism-border);
  background: var(--prism-panel);
}
.usage-range-button.is-selected,
.usage-apply-button {
  color: var(--prism-on-primary);
  background: var(--prism-action);
}
.usage-custom-dates {
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  color: var(--prism-muted);
}
.usage-date-input {
  min-height: 44px;
  padding: 8px 10px;
  font-size: 12px;
}
.usage-results-stack {
  display: grid;
  min-width: 0;
  gap: 20px;
}
.usage-status {
  display: flex;
  justify-content: flex-start;
}
.usage-status-pill {
  display: inline-flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 9px;
  padding: 9px 14px;
  border: 1px solid var(--prism-border);
  border-radius: 20px;
  background: var(--prism-panel);
}
.usage-status-dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 50%;
}
.usage-status-label {
  color: var(--prism-text);
  font-size: 13px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.usage-muted {
  color: var(--prism-muted);
  font-size: 12px;
}
.usage-overview {
  display: grid;
  min-width: 0;
  gap: 20px;
}
.usage-overview-single {
  grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr);
}
.usage-ring-grid {
  display: grid;
  min-width: 0;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px;
}
.usage-ring-grid-single {
  grid-template-columns: minmax(0, 1fr);
}
.usage-ring-grid-two {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.usage-ring-grid-four {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
.usage-data-panel {
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--prism-border);
  border-radius: 20px;
  background: var(--prism-panel);
  box-shadow: 0 5px 18px -16px var(--prism-shadow-color);
}
.usage-ring-card,
.usage-loading-panel {
  padding: 24px;
}
.usage-ring-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 20px;
}
.usage-panel-title {
  margin: 0;
  color: var(--prism-text);
  font-size: 14px;
  font-weight: 650;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.usage-ring-icon {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  color: var(--prism-muted);
}
.usage-ring-percent {
  color: var(--prism-text);
  font-size: 30px;
  font-weight: 700;
}
.usage-ring-balance,
.usage-ring-amount {
  max-width: 140px;
  font-weight: 650;
  line-height: 1.25;
  text-align: center;
  overflow-wrap: anywhere;
}
.usage-ring-balance {
  font-size: 24px;
}
.usage-ring-amount {
  margin-top: 4px;
  font-size: 14px;
}
.usage-ring-caption {
  max-width: 140px;
  margin-top: 2px;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.5;
  text-align: center;
}
.progress-ring {
  transform: rotate(-90deg);
  transform-origin: 50% 50%;
  transition: stroke-dashoffset 1s cubic-bezier(0.4, 0, 0.2, 1);
}
.usage-panel-heading {
  padding: 18px 22px;
  border-bottom: 1px solid var(--prism-border);
}
.usage-detail-row {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 22px;
}
.usage-detail-row + .usage-detail-row {
  border-top: 1px solid var(--prism-border);
}
.usage-detail-label {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}
.usage-detail-label > div {
  flex-shrink: 0;
}
.usage-label {
  color: var(--prism-body);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.usage-detail-value {
  min-width: 0;
  font-size: 13px;
  font-weight: 600;
  text-align: right;
  overflow-wrap: anywhere;
}
.usage-value {
  color: var(--prism-text);
}
.usage-stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  background: var(--prism-border);
}
.usage-stat-cell {
  min-width: 0;
  padding: 20px 22px;
  background: var(--prism-panel);
}
.usage-stat-label {
  margin-bottom: 8px;
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.usage-stat-value {
  color: var(--prism-text);
  font-size: 17px;
  font-weight: 650;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.usage-table-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.usage-daily-options {
  padding: 3px;
  border: 1px solid var(--prism-border);
  border-radius: 12px;
  background: var(--prism-soft);
}
.usage-table-scroll {
  width: 100%;
  max-width: 100%;
  overflow-x: auto;
  overscroll-behavior-x: contain;
}
.usage-table {
  width: 100%;
  min-width: 860px;
  border-collapse: collapse;
  text-align: left;
}
.usage-table th,
.usage-table td {
  padding: 15px 18px;
  color: var(--prism-body);
  white-space: nowrap;
}
.usage-table th {
  color: var(--prism-muted);
  background: var(--prism-soft);
  font-size: 12px;
  font-weight: 600;
}
.usage-table td {
  border-top: 1px solid var(--prism-border);
  font-size: 13px;
}
.usage-table .usage-align-right {
  text-align: right;
}
.usage-table .usage-table-identifier,
.usage-table .usage-table-cost {
  color: var(--prism-text);
  font-weight: 600;
}
.usage-table-identifier {
  font-family: var(--font-mono, ui-monospace, monospace);
}
.usage-table .usage-model-name {
  width: 280px;
  max-width: 320px;
  white-space: normal;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.usage-table-empty {
  padding: 40px 22px;
  color: var(--prism-muted);
  font-size: 14px;
  text-align: center;
}
.usage-footer {
  border-top: 1px solid var(--prism-border);
  padding: 24px 32px;
}
.usage-footer-inner {
  display: flex;
  width: min(1180px, 100%);
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  margin: 0 auto;
}
.usage-footer-copy,
.usage-footer-link {
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.7;
}
.usage-footer-copy {
  margin: 0;
  overflow-wrap: anywhere;
}
.usage-footer-link {
  transition: color 180ms ease;
}
.usage-footer-link:hover {
  color: var(--prism-link);
}
.skeleton {
  border-radius: 8px;
  background: var(--prism-soft);
  animation: usage-loading-pulse 1.6s ease-in-out infinite;
}
.usage-reveal {
  animation: usage-reveal 220ms ease-out both;
}
.tabular-nums {
  font-variant-numeric: tabular-nums;
}
@keyframes usage-loading-pulse {
  50% { opacity: 0.45; }
}
@keyframes usage-reveal {
  from { opacity: 0; transform: translateY(6px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (max-width: 1100px) {
  .usage-ring-grid-four {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 900px) {
  .usage-query {
    grid-template-columns: minmax(0, 1fr);
    gap: 24px;
  }
  .usage-intro p {
    max-width: 620px;
  }
  .usage-intro-icon {
    margin-bottom: 14px;
  }
  .usage-welcome {
    gap: 20px;
  }
  .usage-welcome-item {
    flex-direction: column;
  }
  .usage-ring-grid:not(.usage-ring-grid-single) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .usage-overview-single {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
@media (max-width: 600px) {
  .gateway-usage {
    padding-top: 12px;
  }
  .gateway-usage :deep(.gateway-header) {
    width: calc(100% - 24px);
  }
  .usage-main {
    width: calc(100% - 32px);
    padding: 36px 0 48px;
  }
  .usage-query-panel {
    padding: 20px;
    border-radius: 20px;
  }
  .usage-query-controls {
    flex-direction: column;
  }
  .usage-query-button {
    width: 100%;
  }
  .usage-welcome {
    grid-template-columns: minmax(0, 1fr);
    gap: 24px;
    margin-top: 28px;
    padding-top: 28px;
  }
  .usage-welcome-item {
    flex-direction: row;
    gap: 14px;
  }
  .usage-date-toolbar {
    gap: 8px;
    padding: 12px;
  }
  .usage-range-options {
    width: 100%;
    gap: 4px;
  }
  .usage-range-options .usage-range-button {
    flex: 1;
    padding-right: 8px;
    padding-left: 8px;
  }
  .usage-custom-dates {
    width: 100%;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  }
  .usage-apply-button {
    grid-column: 1 / -1;
  }
  .usage-overview-single,
  .usage-ring-grid:not(.usage-ring-grid-single) {
    grid-template-columns: minmax(0, 1fr);
  }
  .usage-stat-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .usage-panel-heading,
  .usage-stat-cell,
  .usage-detail-row {
    padding: 16px;
  }
  .usage-detail-row {
    gap: 12px;
  }
  .usage-detail-label {
    flex: 1;
    gap: 8px;
  }
  .usage-detail-value {
    max-width: 52%;
  }
  .usage-daily-options {
    width: 100%;
  }
  .usage-daily-options .usage-range-button {
    flex: 1;
  }
  .usage-footer {
    padding: 22px 16px;
  }
  .usage-footer-inner {
    flex-direction: column;
    gap: 12px;
    text-align: center;
  }
}
@media (prefers-reduced-motion: reduce) {
  .usage-reveal,
  .skeleton,
  .animate-spin {
    animation: none;
  }
  .progress-ring,
  .usage-input,
  .usage-visibility,
  .usage-range-button,
  .usage-apply-button,
  .usage-footer-link {
    transition: none;
  }
}
</style>
