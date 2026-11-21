<template>
  <AppLayout>
    <main class="console-data-page console-admin-page console-admin-activity w-full min-w-0 space-y-5">
      <header class="console-data-heading console-admin-heading">
        <div class="min-w-0">
          <h1 class="console-data-title text-2xl font-semibold text-gray-900 dark:text-white">{{ t('admin.activities.title') }}</h1>
          <p class="console-data-description mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.activities.description') }}</p>
        </div>
        <button v-if="activeTab === 'config'" type="button" class="btn btn-secondary activity-admin-refresh" :disabled="loading || savingCenter || hasActivitySave" @click="load">
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
          {{ t('activityCenter.refresh') }}
        </button>
      </header>

      <div role="tablist" :aria-label="t('admin.activities.title')" class="activity-admin-tabs" @keydown="onTabKeydown">
        <button v-for="tab in adminTabs" :id="`activity-admin-tab-${tab.value}`" :key="tab.value" :data-testid="`activity-admin-tab-${tab.value}`" type="button" role="tab" :aria-selected="activeTab === tab.value" :aria-controls="`activity-admin-panel-${tab.value}`" :tabindex="activeTab === tab.value ? 0 : -1" @click="activeTab = tab.value">{{ tab.label }}</button>
      </div>

      <div v-show="activeTab === 'config'" id="activity-admin-panel-config" role="tabpanel" aria-labelledby="activity-admin-tab-config" class="space-y-5">
      <section class="activity-admin-center" :aria-label="t('admin.activities.globalSwitch')" :aria-busy="savingCenter">
        <div class="min-w-0">
          <div class="activity-admin-center-heading">
            <h2>{{ t('admin.activities.globalSwitch') }}</h2>
            <span class="badge" :class="centerEnabled ? 'badge-success' : 'badge-gray'">
              {{ centerEnabled ? t('admin.activities.centerEnabled') : t('admin.activities.centerDisabled') }}
            </span>
          </div>
          <p class="activity-admin-hint">{{ t('admin.activities.globalSwitchHint') }}</p>
        </div>
        <label class="activity-admin-switch">
          <input v-model="centerEnabled" type="checkbox" class="peer sr-only" :disabled="loading || savingCenter" :aria-label="t('admin.activities.globalSwitch')" @change="saveCenter" />
          <span class="activity-admin-switch-track" aria-hidden="true" />
          <span class="activity-admin-switch-state">{{ centerEnabled ? t('common.enabled') : t('common.disabled') }}</span>
        </label>
      </section>

      <div v-if="loading" class="space-y-4" aria-busy="true">
        <div v-for="index in 2" :key="index" class="h-80 animate-pulse rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800" />
      </div>

      <section v-for="activity in activities" v-else :key="activity.slug" class="activity-admin-card" :aria-label="activity.title" :aria-busy="Boolean(saving[activity.slug])">
        <div class="activity-admin-header">
          <div class="activity-admin-identity">
            <span class="activity-admin-icon">
              <Icon :name="activity.type === 'recharge_lottery' ? 'trophy' : 'gift'" size="md" aria-hidden="true" />
            </span>
            <div class="min-w-0">
              <h2 class="activity-admin-name">{{ activity.title }}</h2>
              <p class="activity-admin-slug font-mono">{{ activity.slug }}</p>
            </div>
          </div>
          <div class="activity-admin-header-actions">
            <span class="activity-admin-version">
              {{ t('admin.activities.currentVersion', { version: activity.current_config_version }) }}
            </span>
            <label
              class="activity-admin-switch"
              :class="saving[activity.slug] ? 'cursor-wait opacity-70' : 'cursor-pointer'"
            >
              <span class="activity-admin-switch-label">{{ t('admin.activities.activitySwitch') }}</span>
              <input
                type="checkbox"
                class="peer sr-only"
                :checked="activityEnabled(activity)"
                :disabled="!editors[activity.slug] || Boolean(saving[activity.slug])"
                :aria-label="t('admin.activities.activitySwitchLabel', { title: activity.title })"
                :data-testid="`activity-enabled-toggle-${activity.slug}`"
                @change="saveActivityEnabled(activity, $event)"
              />
              <span class="activity-admin-switch-track" aria-hidden="true" />
              <span class="activity-admin-switch-state">
                {{ activityEnabled(activity) ? t('admin.activities.activityEnabled') : t('admin.activities.activityDisabled') }}
              </span>
            </label>
          </div>
        </div>

        <div v-if="editors[activity.slug]" class="activity-admin-editor">
          <form class="activity-admin-base" @submit.prevent="saveBase(activity)">
            <h3 class="activity-admin-section-title">{{ t('admin.activities.baseSettings') }}</h3>
            <div class="activity-admin-base-body">
            <div class="activity-admin-base-grid">
              <label class="activity-admin-field activity-admin-base-title">
                <span class="input-label">{{ t('admin.activities.titleLabel') }}</span>
                <input v-model.trim="editors[activity.slug].base.title" type="text" maxlength="120" required class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.statusLabel') }}</span>
                <Select
                  v-model="editors[activity.slug].base.status"
                  class="mt-1 w-full"
                  :aria-label="t('admin.activities.statusLabel')"
                  :options="[
                    { value: 'draft', label: (t('admin.activities.status.draft')) },
                    { value: 'published', label: (t('admin.activities.status.published')) },
                    { value: 'archived', label: (t('admin.activities.status.archived')) }
                  ]"
                />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.sortOrder') }}</span>
                <input v-model.number="editors[activity.slug].base.sort_order" type="number" step="1" class="form-input mt-1 w-full" />
              </label>
            </div>
            <label class="activity-admin-field activity-admin-description">
              <span class="input-label">{{ t('admin.activities.descriptionLabel') }}</span>
              <textarea v-model.trim="editors[activity.slug].base.description" rows="2" maxlength="1000" class="form-input mt-1 w-full resize-y" />
            </label>
            </div>
            <div class="activity-admin-actions">
              <button type="submit" class="btn btn-primary" :disabled="Boolean(saving[activity.slug])">
                {{ saving[activity.slug] === 'base' ? t('common.saving') : t('admin.activities.saveBase') }}
              </button>
            </div>
          </form>

          <form v-if="activity.type === 'recharge_lottery' && editors[activity.slug].lottery" class="activity-admin-config activity-admin-config--lottery" @submit.prevent="publishLottery(activity)">
            <div>
              <h3 class="activity-admin-section-title">{{ t('admin.activities.lotteryConfig') }}</h3>
              <p class="activity-admin-hint">{{ t('admin.activities.prizeMinimum') }}</p>
            </div>

            <div v-if="errors[activity.slug]" ref="errorSummaries" :data-activity-slug="activity.slug" role="alert" tabindex="-1" class="activity-admin-error">
              {{ errors[activity.slug] }}
            </div>

            <fieldset class="activity-admin-fieldset activity-admin-fieldset--eligibility">
              <legend>{{ t('admin.activities.eligibilitySettings') }}</legend>
              <div class="activity-admin-field-grid">
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.currency') }}</span>
                <input value="$" disabled class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.threshold') }}</span>
                <input v-model="editors[activity.slug].lottery!.recharge_threshold" type="number" min="0.00000001" max="1000000" step="0.00000001" required class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.drawsPerThreshold') }}</span>
                <input v-model.number="editors[activity.slug].lottery!.draws_per_threshold" type="number" min="1" max="1000000" step="1" required class="form-input mt-1 w-full" />
              </label>
              </div>
            </fieldset>
            <fieldset class="activity-admin-fieldset activity-admin-fieldset--limits">
              <legend>{{ t('admin.activities.limitSettings') }}</legend>
              <div class="activity-admin-field-grid">
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.maxPerOrder') }}</span>
                <input v-model.number="editors[activity.slug].lottery!.max_chances_per_order" type="number" min="0" max="1000000" step="1" class="form-input mt-1 w-full" />
                <span class="input-hint">{{ t('admin.activities.noLimitHint') }}</span>
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.perUserDrawLimit') }}</span>
                <input v-model.number="editors[activity.slug].lottery!.per_user_draw_limit" type="number" min="0" max="1000000" step="1" class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.dailyDrawLimit') }}</span>
                <input v-model.number="editors[activity.slug].lottery!.daily_draw_limit" type="number" min="0" max="1000000" step="1" class="form-input mt-1 w-full" />
              </label>
              </div>
            </fieldset>
            <fieldset class="activity-admin-fieldset activity-admin-fieldset--schedule">
              <legend>{{ t('admin.activities.scheduleSettings') }}</legend>
              <div class="activity-admin-field-grid activity-admin-schedule-grid">
              <label class="activity-admin-field activity-admin-timezone">
                <span class="input-label">{{ t('admin.activities.timezone') }}</span>
                <input v-model.trim="editors[activity.slug].lottery!.daily_limit_timezone" type="text" required class="form-input mt-1 w-full font-mono" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.startsAt') }}</span>
                <input v-model="editors[activity.slug].lottery!.starts_at" type="datetime-local" class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.endsAt') }}</span>
                <input v-model="editors[activity.slug].lottery!.ends_at" type="datetime-local" class="form-input mt-1 w-full" />
              </label>
              </div>
            </fieldset>

            <div class="activity-admin-prizes">
              <div class="activity-admin-prize-header">
                <h4 class="activity-admin-section-title">{{ t('admin.activities.prizeList') }}</h4>
                <div class="activity-admin-prize-actions">
                  <span class="activity-admin-probability-total" :class="probabilityTotal(activity.slug) === 100 ? 'activity-admin-probability-total--valid' : 'activity-admin-probability-total--invalid'" aria-live="polite">
                    {{ t('admin.activities.probabilityTotal', { value: formatPercent(probabilityTotal(activity.slug)) }) }}
                  </span>
                  <button type="button" class="btn btn-secondary activity-admin-add-prize" :disabled="editors[activity.slug].lottery!.prizes.length >= 12 || Boolean(saving[activity.slug])" @click="addPrize(activity.slug)">
                    <Icon name="plus" size="sm" aria-hidden="true" />{{ t('admin.activities.addPrize') }}
                  </button>
                </div>
              </div>
              <div class="activity-admin-prize-scroll overflow-x-auto" tabindex="0" :aria-label="t('admin.activities.prizeList')">
                <table class="activity-admin-prize-table w-full min-w-[680px] text-left text-sm">
                  <colgroup><col class="activity-admin-prize-name-column" /><col class="activity-admin-prize-amount-column" /><col class="activity-admin-prize-probability-column" /><col class="activity-admin-prize-action-column" /></colgroup>
                  <thead class="text-xs text-gray-500 dark:text-gray-400">
                    <tr class="border-b border-gray-100 dark:border-dark-700">
                      <th scope="col" class="font-medium">{{ t('admin.activities.prizeName') }}</th>
                      <th scope="col" class="font-medium">{{ t('admin.activities.prizeAmount') }}</th>
                      <th scope="col" class="font-medium">{{ t('admin.activities.probability') }}</th>
                      <th scope="col" :aria-label="t('common.actions')"></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(prize, index) in editors[activity.slug].lottery!.prizes" :key="prize.key" class="border-b border-gray-100 last:border-b-0 dark:border-dark-700">
                      <td><input v-model.trim="prize.name" type="text" maxlength="120" required class="form-input w-full" :aria-label="`${t('admin.activities.prizeName')} ${index + 1}`" /></td>
                      <td><input v-model="prize.amount" type="number" min="0" max="1000000" step="0.00000001" required class="form-input w-full tabular-nums" :aria-label="`${t('admin.activities.prizeAmount')} ${index + 1}`" /></td>
                      <td><input v-model.number="prize.probability" type="number" min="0.0001" max="100" step="0.0001" required class="form-input w-full tabular-nums" :aria-label="`${t('admin.activities.probability')} ${index + 1}`" /></td>
                      <td class="text-right">
                        <button type="button" class="activity-admin-remove-prize" :title="t('admin.activities.removePrize')" :aria-label="t('admin.activities.removePrize')" :disabled="editors[activity.slug].lottery!.prizes.length <= 2 || Boolean(saving[activity.slug])" @click="removePrize(activity.slug, index)">
                          <Icon name="trash" size="sm" aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
            <div class="activity-admin-actions activity-admin-publish-actions">
              <button type="submit" class="btn btn-primary" :disabled="Boolean(saving[activity.slug])">
                {{ saving[activity.slug] === 'config' ? t('common.saving') : t('admin.activities.publishLottery') }}
              </button>
            </div>
          </form>

          <form v-else-if="activity.type === 'limited_time_benefit' && editors[activity.slug].benefit" class="activity-admin-config activity-admin-config--benefit" @submit.prevent="publishBenefit(activity)">
            <div class="activity-admin-config-heading">
              <h3 class="activity-admin-section-title">{{ t('admin.activities.benefitConfig') }}</h3>
              <span class="activity-admin-meta">{{ t('admin.activities.claimedCount', { count: activity.benefit?.claimed_count || 0 }) }}</span>
            </div>
            <div v-if="errors[activity.slug]" ref="errorSummaries" :data-activity-slug="activity.slug" role="alert" tabindex="-1" class="activity-admin-error">
              {{ errors[activity.slug] }}
            </div>
            <fieldset class="activity-admin-fieldset">
              <legend>{{ t('admin.activities.rewardSettings') }}</legend>
              <div class="activity-admin-field-grid">
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.currency') }}</span>
                <input value="$" disabled class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.rewardAmount') }}</span>
                <input
                  v-model="editors[activity.slug].benefit!.reward_amount"
                  type="number"
                  min="0"
                  max="1000000"
                  step="0.00000001"
                  required
                  class="form-input mt-1 w-full"
                  :data-testid="`benefit-reward-amount-${activity.slug}`"
                />
                <span class="input-hint">{{ t('admin.activities.rewardModeHint') }}</span>
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.totalStock') }}</span>
                <input v-model.number="editors[activity.slug].benefit!.total_stock" type="number" min="1" max="1000000" step="1" required class="form-input mt-1 w-full" />
              </label>
              </div>
              <div v-if="isRandomBenefit(activity.slug)" class="activity-admin-field-grid activity-admin-random-grid">
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.randomMinAmount') }}</span>
                <input
                  v-model="editors[activity.slug].benefit!.random_min_amount"
                  type="number"
                  min="0.01"
                  max="1000000"
                  step="0.01"
                  required
                  class="form-input mt-1 w-full"
                  :data-testid="`benefit-random-min-${activity.slug}`"
                />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.randomMaxAmount') }}</span>
                <input
                  v-model="editors[activity.slug].benefit!.random_max_amount"
                  type="number"
                  min="0.01"
                  max="1000000"
                  step="0.01"
                  required
                  class="form-input mt-1 w-full"
                  :data-testid="`benefit-random-max-${activity.slug}`"
                />
              </label>
              </div>
              <div class="activity-admin-rule">
                <span class="input-label">{{ t('admin.activities.claimRule') }}</span>
                <p data-testid="benefit-daily-claim-rule">
                  {{ t('admin.activities.dailyBenefitRule') }}
                </p>
              </div>
            </fieldset>
            <fieldset class="activity-admin-fieldset">
              <legend>{{ t('admin.activities.scheduleSettings') }}</legend>
              <div class="activity-admin-field-grid activity-admin-benefit-schedule">
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.startsAt') }}</span>
                <input v-model="editors[activity.slug].benefit!.starts_at" type="datetime-local" class="form-input mt-1 w-full" />
              </label>
              <label class="activity-admin-field">
                <span class="input-label">{{ t('admin.activities.endsAt') }}</span>
                <input v-model="editors[activity.slug].benefit!.ends_at" type="datetime-local" class="form-input mt-1 w-full" />
              </label>
              </div>
            </fieldset>
            <p class="activity-admin-budget" aria-live="polite">
              {{ t('admin.activities.maximumBudget', { amount: benefitMaximumBudget(activity.slug) }) }}
            </p>
            <div class="activity-admin-actions activity-admin-publish-actions">
              <button type="submit" class="btn btn-primary" :disabled="Boolean(saving[activity.slug])">
                {{ saving[activity.slug] === 'config' ? t('common.saving') : t('admin.activities.publishBenefit') }}
              </button>
            </div>
          </form>
        </div>
      </section>
      </div>
      <div v-if="activeTab !== 'config'" :id="`activity-admin-panel-${activeTab}`" role="tabpanel" :aria-labelledby="`activity-admin-tab-${activeTab}`">
        <ActivityRecordsPanel :key="activeTab" :kind="activeTab" :activities="activities" />
      </div>
    </main>
    <TotpStepUpDialog :controller="activityStepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import ActivityRecordsPanel from '@/components/admin/activity/ActivityRecordsPanel.vue'
import activityAdminAPI, { type BenefitConfigPayload, type LotteryConfigPayload } from '@/api/admin/activity'
import { isStepUpBlocked, isStepUpCancelled, stepUpBlockReason, useStepUp } from '@/composables/useStepUp'
import { ACTIVITY_PROBABILITY_SCALE, isActivityLimit, isActivityMoney, probabilityToPPM, probabilityTotalPPM } from '@/features/activity/validation'
import { useAppStore } from '@/stores/app'
import type { Activity, ActivityStatus } from '@/types'

interface PrizeEditor {
  key: string
  name: string
  amount: string
  probability: number
}

interface ActivityEditor {
  base: {
    title: string
    description: string
    status: ActivityStatus
    enabled: boolean
    sort_order: number
  }
  lottery?: {
    recharge_threshold: string
    draws_per_threshold: number
    max_chances_per_order: number
    per_user_draw_limit: number
    daily_draw_limit: number
    daily_limit_timezone: string
    starts_at: string
    ends_at: string
    prizes: PrizeEditor[]
  }
  benefit?: {
    reward_amount: string
    random_min_amount: string
    random_max_amount: string
    total_stock: number
    starts_at: string
    ends_at: string
  }
}

const { t } = useI18n()
const appStore = useAppStore()
const activityStepUp = useStepUp()
type AdminTab = 'config' | 'lottery' | 'benefit'
const activeTab = ref<AdminTab>('config')
const adminTabs = computed(() => [
  { value: 'config' as const, label: t('admin.activities.records.configTab') },
  { value: 'lottery' as const, label: t('admin.activities.records.lotteryTab') },
  { value: 'benefit' as const, label: t('admin.activities.records.benefitTab') },
])
function onTabKeydown(event: KeyboardEvent): void {
  const index = adminTabs.value.findIndex(tab => tab.value === activeTab.value)
  let next = index
  if (event.key === 'ArrowRight') next = (index + 1) % adminTabs.value.length
  else if (event.key === 'ArrowLeft') next = (index + adminTabs.value.length - 1) % adminTabs.value.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = adminTabs.value.length - 1
  else return
  event.preventDefault()
  activeTab.value = adminTabs.value[next]!.value
  void nextTick(() => document.getElementById(`activity-admin-tab-${activeTab.value}`)?.focus())
}
const loading = ref(true)
const centerEnabled = ref(false)
const savingCenter = ref(false)
const activities = ref<Activity[]>([])
const editors = reactive<Record<string, ActivityEditor>>({})
const saving = reactive<Record<string, 'base' | 'config' | 'enabled' | undefined>>({})
const hasActivitySave = computed(() => Object.values(saving).some(Boolean))
const errors = reactive<Record<string, string>>({})
const errorSummaries = ref<HTMLElement[]>([])

function apiMessage(error: unknown): string {
  const details = error as { code?: string; reason?: string }
  const code = String(details?.reason || details?.code || '')
  if (code === 'ACTIVITY_CONFIG_INVALID') return t('admin.activities.configRequired')
  return String((error as { message?: string })?.message || t('common.unknownError'))
}

function handleStepUpError(error: unknown): boolean {
  if (isStepUpCancelled(error)) return true
  if (!isStepUpBlocked(error)) return false
  const key = stepUpBlockReason(error) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
    ? 'stepUp.adminApiKeyForbidden'
    : 'stepUp.notEnabled'
  appStore.showError(t(key))
  return true
}

function toLocalInput(value?: string | null): string {
  if (!value) return ''
  const date = new Date(value)
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 16)
}

function toISO(value: string): string | null {
  return value ? new Date(value).toISOString() : null
}

function compactMoney(value: string): string {
  const normalized = String(value).trim()
  const [whole, fraction] = normalized.split('.')
  if (!fraction || !/^\d+$/.test(whole) || !/^\d+$/.test(fraction)) return normalized
  const compactFraction = fraction.replace(/0+$/, '')
  return compactFraction ? `${whole}.${compactFraction}` : whole
}

function editorFromActivity(activity: Activity): ActivityEditor {
  const editor: ActivityEditor = {
    base: {
      title: activity.title,
      description: activity.description,
      status: activity.status,
      enabled: activity.enabled,
      sort_order: activity.sort_order,
    },
  }
  if (activity.lottery) {
    editor.lottery = {
      recharge_threshold: activity.lottery.recharge_threshold,
      draws_per_threshold: activity.lottery.draws_per_threshold,
      max_chances_per_order: activity.lottery.max_chances_per_order,
      per_user_draw_limit: activity.lottery.per_user_draw_limit,
      daily_draw_limit: activity.lottery.daily_draw_limit,
      daily_limit_timezone: activity.lottery.daily_limit_timezone || 'Asia/Shanghai',
      starts_at: toLocalInput(activity.lottery.starts_at),
      ends_at: toLocalInput(activity.lottery.ends_at),
      prizes: activity.lottery.prizes.map(prize => ({
        key: `prize-${prize.id}`,
        name: prize.name,
        amount: prize.amount,
        probability: (prize.probability_ppm ?? 0) / 10_000,
      })),
    }
  }
  if (activity.benefit) {
    const isRandom = Number(activity.benefit.reward_amount) === 0
    editor.benefit = {
      reward_amount: compactMoney(activity.benefit.reward_amount),
      random_min_amount: isRandom && Number(activity.benefit.random_min_amount) <= 0
        ? '0.01'
        : compactMoney(activity.benefit.random_min_amount),
      random_max_amount: isRandom && Number(activity.benefit.random_max_amount) <= 0
        ? '1.00'
        : compactMoney(activity.benefit.random_max_amount),
      total_stock: activity.benefit.total_stock,
      starts_at: toLocalInput(activity.benefit.starts_at),
      ends_at: toLocalInput(activity.benefit.ends_at),
    }
  }
  return editor
}

function setActivities(items: Activity[]): void {
  activities.value = items
  for (const activity of items) editors[activity.slug] = editorFromActivity(activity)
}

async function load(): Promise<void> {
  if (savingCenter.value || hasActivitySave.value) return
  loading.value = true
  try {
    const data = await activityAdminAPI.getActivityCenter()
    centerEnabled.value = data.enabled
    setActivities(data.activities)
  } catch (error) {
    appStore.showError(apiMessage(error) || t('admin.activities.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function saveCenter(): Promise<void> {
  if (loading.value || savingCenter.value) return
  const enabled = centerEnabled.value
  savingCenter.value = true
  try {
    const data = await activityStepUp.run(() => activityAdminAPI.updateCenterSettings(enabled))
    centerEnabled.value = data.enabled
    await appStore.fetchPublicSettings(true)
    appStore.showSuccess(t('admin.activities.saved'))
  } catch (error) {
    centerEnabled.value = !enabled
    if (!handleStepUpError(error)) appStore.showError(apiMessage(error))
  } finally {
    savingCenter.value = false
  }
}

function replaceActivity(updated: Activity, section: keyof ActivityEditor, submittedState: string): void {
  const index = activities.value.findIndex(item => item.slug === updated.slug)
  if (index >= 0) activities.value[index] = updated
  const current = editors[updated.slug]
  const saved = editorFromActivity(updated)
  // A response only refreshes its submitted section; retain other drafts and edits made while saving.
  if (!current) editors[updated.slug] = saved
  else if (JSON.stringify(current[section]) === submittedState) {
    editors[updated.slug] = { ...current, [section]: saved[section] }
  }
}

function activityEnabled(activity: Activity): boolean {
  return editors[activity.slug]?.base.enabled ?? activity.enabled
}

async function saveActivityEnabled(activity: Activity, event: Event): Promise<void> {
  const editor = editors[activity.slug]
  if (!editor || loading.value || saving[activity.slug]) return
  const enabled = (event.currentTarget as HTMLInputElement).checked
  const previous = activity.enabled
  editor.base.enabled = enabled
  saving[activity.slug] = 'enabled'
  try {
    const updated = await activityStepUp.run(() => activityAdminAPI.updateActivity(activity.slug, { enabled }))
    const index = activities.value.findIndex(item => item.slug === updated.slug)
    if (index >= 0) activities.value[index] = updated
    editor.base.enabled = updated.enabled
    appStore.showSuccess(t('admin.activities.saved'))
  } catch (error) {
    editor.base.enabled = previous
    if (!handleStepUpError(error)) appStore.showError(apiMessage(error))
  } finally {
    saving[activity.slug] = undefined
  }
}

async function saveBase(activity: Activity): Promise<void> {
  const editor = editors[activity.slug]
  if (!editor || loading.value || saving[activity.slug]) return
  const payload = { ...editor.base }
  const submittedState = JSON.stringify(payload)
  errors[activity.slug] = ''
  saving[activity.slug] = 'base'
  try {
    const updated = await activityStepUp.run(() => activityAdminAPI.updateActivity(activity.slug, payload))
    replaceActivity(updated, 'base', submittedState)
    appStore.showSuccess(t('admin.activities.saved'))
  } catch (error) {
    if (handleStepUpError(error)) return
    errors[activity.slug] = apiMessage(error)
    appStore.showError(errors[activity.slug])
  } finally {
    saving[activity.slug] = undefined
  }
}

function probabilityTotal(slug: string): number {
  const total = probabilityTotalPPM(editors[slug]?.lottery?.prizes || [])
  return total === null ? Number.NaN : total / 10_000
}

function formatPercent(value: number): string {
  return Number.isFinite(value) ? value.toFixed(4).replace(/\.?0+$/, '') : '--'
}

function addPrize(slug: string): void {
  editors[slug].lottery?.prizes.push({ key: `new-${Date.now()}-${Math.random()}`, name: '', amount: '0', probability: 0.0001 })
}

function removePrize(slug: string, index: number): void {
  editors[slug].lottery?.prizes.splice(index, 1)
}

function validWindow(startsAt: string, endsAt: string): boolean {
  return !startsAt || !endsAt || new Date(startsAt).getTime() < new Date(endsAt).getTime()
}

function isRandomBenefit(slug: string): boolean {
  return Number(editors[slug]?.benefit?.reward_amount) === 0
}

function isCentMoney(value: string): boolean {
  return /^\d+(?:\.\d{1,2})?$/.test(String(value).trim()) && isActivityMoney(value, false)
}

function benefitMaximumBudget(slug: string): string {
  const editor = editors[slug]?.benefit
  if (!editor) return '--'
  const unitAmount = isRandomBenefit(slug)
    ? Number(editor.random_max_amount)
    : Number(editor.reward_amount)
  const amount = unitAmount * Number(editor.total_stock)
  if (!Number.isFinite(amount) || amount < 0) return '--'
  return amount.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

async function focusError(slug: string): Promise<void> {
  await nextTick()
  errorSummaries.value.find(element => element.dataset.activitySlug === slug)?.focus()
}

async function publishLottery(activity: Activity): Promise<void> {
  const editor = editors[activity.slug]?.lottery
  if (!editor || loading.value || saving[activity.slug]) return
  errors[activity.slug] = ''
  if (probabilityTotalPPM(editor.prizes) !== ACTIVITY_PROBABILITY_SCALE) {
    errors[activity.slug] = t('admin.activities.probabilityInvalid')
    await focusError(activity.slug)
    return
  }
  if (editor.prizes.length < 2 || !editor.prizes.some(prize => Number(prize.amount) > 0)) {
    errors[activity.slug] = t('admin.activities.prizeMinimum')
    await focusError(activity.slug)
    return
  }
  if (!isActivityMoney(editor.recharge_threshold, false) ||
      !isActivityLimit(Number(editor.draws_per_threshold), false) ||
      !isActivityLimit(Number(editor.max_chances_per_order), true) ||
      !isActivityLimit(Number(editor.per_user_draw_limit), true) ||
      !isActivityLimit(Number(editor.daily_draw_limit), true) ||
      !editor.daily_limit_timezone.trim() ||
      editor.prizes.some(prize => !prize.name.trim() || !isActivityMoney(prize.amount, true) || probabilityToPPM(Number(prize.probability)) === null)) {
    errors[activity.slug] = t('admin.activities.invalidNumber')
    await focusError(activity.slug)
    return
  }
  if (!validWindow(editor.starts_at, editor.ends_at)) {
    errors[activity.slug] = t('admin.activities.invalidWindow')
    await focusError(activity.slug)
    return
  }
  const payload: LotteryConfigPayload = {
    currency: 'USD',
    recharge_threshold: String(editor.recharge_threshold),
    draws_per_threshold: Number(editor.draws_per_threshold),
    max_chances_per_order: Number(editor.max_chances_per_order),
    per_user_draw_limit: Number(editor.per_user_draw_limit),
    daily_draw_limit: Number(editor.daily_draw_limit),
    daily_limit_timezone: editor.daily_limit_timezone,
    starts_at: toISO(editor.starts_at),
    ends_at: toISO(editor.ends_at),
    prizes: editor.prizes.map((prize, index) => ({
      name: prize.name.trim(),
      amount: String(prize.amount),
      probability_ppm: probabilityToPPM(Number(prize.probability))!,
      sort_order: (index + 1) * 10,
    })),
  }
  const submittedState = JSON.stringify(editor)
  saving[activity.slug] = 'config'
  try {
    replaceActivity(await activityStepUp.run(() => activityAdminAPI.publishLotteryConfig(activity.slug, payload)), 'lottery', submittedState)
    appStore.showSuccess(t('admin.activities.published'))
  } catch (error) {
    if (handleStepUpError(error)) return
    errors[activity.slug] = apiMessage(error)
    appStore.showError(errors[activity.slug])
    await focusError(activity.slug)
  } finally {
    saving[activity.slug] = undefined
  }
}

async function publishBenefit(activity: Activity): Promise<void> {
  const editor = editors[activity.slug]?.benefit
  if (!editor || loading.value || saving[activity.slug]) return
  errors[activity.slug] = ''
  const randomMode = isRandomBenefit(activity.slug)
  if (!isActivityMoney(editor.reward_amount, true) ||
      !isActivityLimit(Number(editor.total_stock), false)) {
    errors[activity.slug] = t('admin.activities.invalidNumber')
    await focusError(activity.slug)
    return
  }
  if (randomMode && (!isCentMoney(editor.random_min_amount) ||
      !isCentMoney(editor.random_max_amount) ||
      Number(editor.random_min_amount) > Number(editor.random_max_amount))) {
    errors[activity.slug] = t('admin.activities.invalidRandomRange')
    await focusError(activity.slug)
    return
  }
  if (!validWindow(editor.starts_at, editor.ends_at)) {
    errors[activity.slug] = t('admin.activities.invalidWindow')
    await focusError(activity.slug)
    return
  }
  const payload: BenefitConfigPayload = {
    currency: 'USD',
    reward_amount: String(editor.reward_amount),
    random_min_amount: randomMode ? String(editor.random_min_amount) : '0',
    random_max_amount: randomMode ? String(editor.random_max_amount) : '0',
    total_stock: Number(editor.total_stock),
    per_user_limit: 1,
    starts_at: toISO(editor.starts_at),
    ends_at: toISO(editor.ends_at),
  }
  const submittedState = JSON.stringify(editor)
  saving[activity.slug] = 'config'
  try {
    replaceActivity(await activityStepUp.run(() => activityAdminAPI.publishBenefitConfig(activity.slug, payload)), 'benefit', submittedState)
    appStore.showSuccess(t('admin.activities.published'))
  } catch (error) {
    if (handleStepUpError(error)) return
    errors[activity.slug] = apiMessage(error)
    appStore.showError(errors[activity.slug])
    await focusError(activity.slug)
  } finally {
    saving[activity.slug] = undefined
  }
}

onMounted(() => { void load() })
</script>

<style scoped>
.console-admin-activity { max-width: none; }
.activity-admin-tabs { display: flex; gap: 4px; max-width: 100%; overflow-x: auto; padding: 5px; border: 1px solid var(--glass-border); border-radius: 12px; background: var(--color-surface-soft); }
.activity-admin-tabs > button { flex: 0 0 auto; min-height: 38px; padding: 8px 16px; border-radius: 8px; color: var(--color-text-secondary); font-size: 14px; transition: background-color 180ms ease, color 180ms ease; }
.activity-admin-tabs > button[aria-selected='true'] { background: var(--color-surface); color: var(--color-primary); box-shadow: var(--shadow-xs); font-weight: 600; }
.activity-admin-tabs > button:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
@media (prefers-reduced-motion: reduce) { .activity-admin-tabs > button { transition: none; } }
@media (max-width: 639px) { .activity-admin-tabs > button { min-height: 44px; flex: 1 0 auto; padding-inline: 12px; } }
.activity-admin-refresh { display: inline-flex; min-height: 42px; align-items: center; gap: 8px; white-space: nowrap; }
.activity-admin-center { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 16px 24px; padding: 18px 20px; border: 1px solid var(--glass-border); border-radius: 16px; background: var(--color-surface); box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs); }
.activity-admin-center-heading { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.activity-admin-center-heading h2 { margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 600; line-height: 1.5; }
.activity-admin-hint { max-width: 70ch; margin: 6px 0 0; color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
.activity-admin-switch { display: inline-flex; min-height: 44px; flex: 0 0 auto; align-items: center; flex-wrap: wrap; gap: 10px; cursor: pointer; }
.activity-admin-switch-label { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-admin-switch-state { min-width: 3em; color: var(--color-text-primary); font-size: 14px; font-weight: 500; white-space: nowrap; }
.activity-admin-switch-track { position: relative; display: block; width: 44px; height: 24px; flex: 0 0 44px; border: 1px solid var(--color-border-strong); border-radius: 999px; background: var(--color-surface-soft); transition: background-color 180ms ease, border-color 180ms ease; }
.activity-admin-switch-track::after { position: absolute; top: 2px; left: 2px; width: 18px; height: 18px; border-radius: 50%; background: var(--color-text-secondary); box-shadow: var(--shadow-xs); transition: transform 180ms ease, background-color 180ms ease; content: ''; }
.activity-admin-switch input:checked ~ .activity-admin-switch-track { border-color: var(--color-action); background: var(--color-action); }
.activity-admin-switch input:checked ~ .activity-admin-switch-track::after { transform: translateX(20px); background: var(--color-on-action); }
.activity-admin-switch input:disabled ~ .activity-admin-switch-track { opacity: 0.6; }
.activity-admin-switch input:focus-visible ~ .activity-admin-switch-track { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.activity-admin-card { min-width: 0; overflow: hidden; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.activity-admin-header { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 16px 24px; padding: 18px 20px; border-bottom: 1px solid var(--color-border-subtle); }
.activity-admin-identity { display: flex; min-width: 0; align-items: center; gap: 12px; }
.activity-admin-icon { display: inline-flex; width: 40px; height: 40px; flex: 0 0 40px; align-items: center; justify-content: center; border: 1px solid var(--color-primary-border); border-radius: 12px; color: var(--color-primary); background: var(--color-primary-soft); }
.activity-admin-name { margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.activity-admin-slug { margin: 3px 0 0; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.activity-admin-header-actions { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 10px 20px; }
.activity-admin-version { display: inline-flex; padding: 4px 9px; border: 1px solid var(--color-border-subtle); border-radius: 8px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 12px; font-variant-numeric: tabular-nums; white-space: nowrap; }
.activity-admin-base,
.activity-admin-config { display: grid; min-width: 0; gap: 20px; padding: 20px; }
.activity-admin-config { border-top: 1px solid var(--color-border-subtle); }
.activity-admin-section-title { margin: 0; color: var(--color-text-primary); font-size: 14px; font-weight: 600; line-height: 1.5; }
.activity-admin-base-body { display: grid; min-width: 0; gap: 16px 24px; }
.activity-admin-base-grid { display: grid; min-width: 0; grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr); gap: 16px; align-content: start; }
.activity-admin-base-title { grid-column: 1 / -1; }
.activity-admin-field { display: block; min-width: 0; }
.activity-admin-field .input-label,
.activity-admin-rule > .input-label { display: block; margin: 0; color: var(--color-text-secondary); font-size: 12px; font-weight: 500; line-height: 1.5; }
.activity-admin-field .form-input,
.activity-admin-prize-table .form-input { width: 100%; min-width: 0; max-width: 100%; height: 42px; min-height: 42px; }
.activity-admin-field > .form-input,
.activity-admin-field > :deep(.relative) { margin-top: 6px; }
.activity-admin-field :deep(.select-trigger) { height: 42px; min-height: 42px; }
.activity-admin-field .input-hint { display: block; margin-top: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.activity-admin-description textarea.form-input { min-height: 108px; height: 108px; }
.activity-admin-fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
.activity-admin-fieldset legend { display: block; width: 100%; margin-bottom: 14px; padding: 0; color: var(--color-text-primary); font-size: 13px; font-weight: 600; line-height: 1.5; }
.activity-admin-field-grid { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr); gap: 16px; align-items: start; }
.activity-admin-random-grid { margin-top: 16px; }
.activity-admin-config-heading { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; }
.activity-admin-meta { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-admin-rule { margin-top: 18px; }
.activity-admin-rule p { margin: 6px 0 0; padding: 10px 12px; border: 1px solid var(--color-border-subtle); border-radius: 10px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.activity-admin-budget { margin: 0; padding: 12px 14px; border: 1px solid var(--color-border-subtle); border-radius: 10px; color: var(--color-text-primary); background: var(--color-surface-soft); font-size: 14px; font-variant-numeric: tabular-nums; line-height: 1.5; overflow-wrap: anywhere; }
.activity-admin-actions { display: flex; min-width: 0; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: 8px; }
.activity-admin-actions .btn { min-width: 160px; min-height: 42px; white-space: normal; }
.activity-admin-publish-actions { padding-top: 16px; border-top: 1px solid var(--color-border-subtle); }
.activity-admin-publish-actions .btn { min-width: 192px; }
.activity-admin-error { padding: 12px 14px; border: 1px solid var(--color-danger-border); border-radius: 10px; color: var(--color-danger); background: var(--color-danger-soft); font-size: 14px; line-height: 1.6; overflow-wrap: anywhere; }
.activity-admin-prizes { min-width: 0; overflow: hidden; border: 1px solid var(--color-border); border-radius: 12px; }
.activity-admin-prize-header { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 12px 20px; padding: 14px 16px; border-bottom: 1px solid var(--color-border-subtle); background: var(--color-surface-soft); }
.activity-admin-prize-actions { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 10px 16px; }
.activity-admin-probability-total { font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums; line-height: 1.5; }
.activity-admin-probability-total--valid { color: var(--color-success); }
.activity-admin-probability-total--invalid { color: var(--color-danger); }
.activity-admin-add-prize { display: inline-flex; min-height: 36px; align-items: center; gap: 6px; padding-inline: 12px; white-space: nowrap; }
.activity-admin-prize-scroll { max-width: 100%; overscroll-behavior-x: contain; }
.activity-admin-prize-table { table-layout: fixed; }
.activity-admin-prize-name-column { width: 38%; }
.activity-admin-prize-amount-column { width: 26%; }
.activity-admin-prize-probability-column { width: 26%; }
.activity-admin-prize-action-column { width: 10%; }
.activity-admin-prize-table :is(th, td) { padding: 12px; vertical-align: middle; }
.activity-admin-prize-table th { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-admin-prize-table .form-input { font-size: 14px; }
.activity-admin-remove-prize { display: inline-flex; width: 36px; height: 36px; align-items: center; justify-content: center; border: 1px solid transparent; border-radius: 10px; color: var(--color-text-secondary); background: transparent; transition: color 140ms ease, background-color 140ms ease, border-color 140ms ease; }
.activity-admin-remove-prize:hover:not(:disabled) { color: var(--color-danger); border-color: var(--color-danger-border); background: var(--color-danger-soft); }
.activity-admin-remove-prize:disabled { color: var(--color-text-disabled); cursor: not-allowed; }
.console-admin-activity :is(button, input, textarea, [tabindex='0']):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .activity-admin-center { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(14px) saturate(1.08); backdrop-filter: blur(14px) saturate(1.08); }
}

@media (min-width: 640px) {
  .activity-admin-field-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .activity-admin-schedule-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .activity-admin-timezone { grid-column: 1 / -1; }
  .activity-admin-random-grid,
  .activity-admin-benefit-schedule { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (min-width: 1024px) {
  .activity-admin-base-body { grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr); }
  .activity-admin-description textarea.form-input { height: 126px; min-height: 126px; }
}

@media (min-width: 1280px) {
  .activity-admin-schedule-grid { grid-template-columns: minmax(0, 0.85fr) repeat(2, minmax(0, 1fr)); }
  .activity-admin-timezone { grid-column: auto; }
  .activity-admin-config--benefit { grid-template-columns: minmax(0, 1.5fr) minmax(280px, 1fr); column-gap: 28px; }
  .activity-admin-config--benefit > :not(fieldset) { grid-column: 1 / -1; }
  .activity-admin-benefit-schedule { grid-template-columns: minmax(0, 1fr); }
}

@media (min-width: 1440px) {
  .activity-admin-config--lottery { grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 28px; }
  .activity-admin-config--lottery > * { grid-column: 1 / -1; }
  .activity-admin-config--lottery > :is(.activity-admin-fieldset--eligibility, .activity-admin-fieldset--limits) { grid-column: auto; }
  .activity-admin-fieldset--limits { padding-left: 28px; border-left: 1px solid var(--color-border-subtle); }
}

@media (max-width: 639px) {
  .activity-admin-center,
  .activity-admin-header,
  .activity-admin-base,
  .activity-admin-config { padding: 16px; }
  .activity-admin-center { gap: 10px 16px; }
  .activity-admin-center > .activity-admin-switch { width: 100%; justify-content: flex-end; }
  .activity-admin-header-actions { width: 100%; justify-content: space-between; gap: 8px 12px; }
  .activity-admin-header-actions .activity-admin-switch { gap: 8px; }
  .activity-admin-actions .btn { width: 100%; min-width: 0; }
  .activity-admin-prize-header { align-items: flex-start; padding: 14px 12px; }
  .activity-admin-prize-actions { width: 100%; justify-content: space-between; }
  .activity-admin-probability-total { max-width: 100%; overflow-wrap: anywhere; }
}

@media (pointer: coarse) {
  .activity-admin-field .form-input,
  .activity-admin-prize-table .form-input,
  .activity-admin-field :deep(.select-trigger) { height: 44px; min-height: 44px; }
  .activity-admin-refresh,
  .activity-admin-actions .btn,
  .activity-admin-add-prize { min-height: 44px; }
  .activity-admin-remove-prize { width: 44px; height: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .activity-admin-switch-track,
  .activity-admin-switch-track::after,
  .activity-admin-remove-prize { transition: none; }
  .console-admin-activity :is(.animate-spin, .animate-pulse) { animation: none; }
}

@media (prefers-reduced-transparency: reduce) {
  .activity-admin-center { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}

@media (forced-colors: active) {
  .activity-admin-center,
  .activity-admin-card { border-color: CanvasText; box-shadow: none; -webkit-backdrop-filter: none; backdrop-filter: none; }
  .activity-admin-switch-track { border-color: ButtonText; background: ButtonFace; }
  .activity-admin-switch-track::after { background: ButtonText; }
  .activity-admin-switch input:checked ~ .activity-admin-switch-track { border-color: Highlight; background: Highlight; }
  .activity-admin-switch input:checked ~ .activity-admin-switch-track::after { background: HighlightText; }
}
</style>
