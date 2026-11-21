<template>
  <AppLayout :enable-onboarding="false">
    <main class="activity-page activity-campaign-page console-content-page console-activity-page" :class="{ 'activity-motion-active': ambienceActive }">
      <div class="activity-shell">
        <div v-if="loading" class="activity-loading" aria-busy="true" :aria-label="t('common.loading')">
          <span class="activity-loading__hero"></span>
          <span class="activity-loading__tabs"></span>
          <span class="activity-loading__content"></span>
        </div>

        <template v-else>
          <section class="activity-hero" aria-labelledby="activity-center-title">
            <div class="activity-hero__copy">
              <p class="activity-eyebrow"><Icon name="sparkles" size="sm" aria-hidden="true" />{{ t('activityCenter.heroEyebrow') }}</p>
              <h1 id="activity-center-title">{{ t('activityCenter.heroTitle') }}</h1>
              <p class="activity-hero__description">{{ t('activityCenter.heroDescription') }}</p>
              <div class="activity-hero__highlights">
                <div class="activity-highlight"><Icon name="gift" size="sm" aria-hidden="true" /><span><strong>{{ t('activityCenter.heroHighlightRewards') }}</strong><small>{{ t('activityCenter.heroHighlightRewardsDesc') }}</small></span></div>
                <div class="activity-highlight"><Icon name="sparkles" size="sm" aria-hidden="true" /><span><strong>{{ t('activityCenter.heroHighlightEasy') }}</strong><small>{{ t('activityCenter.heroHighlightEasyDesc') }}</small></span></div>
                <div class="activity-highlight"><Icon name="trophy" size="sm" aria-hidden="true" /><span><strong>{{ t('activityCenter.heroHighlightFresh') }}</strong><small>{{ t('activityCenter.heroHighlightFreshDesc') }}</small></span></div>
              </div>
            </div>
            <div class="activity-hero__visual" aria-hidden="true">
              <img :src="benefitGiftImage" alt="" width="160" height="160" class="activity-hero__gift" decoding="async" />
              <span class="activity-hero__note">{{ t('activityCenter.heroNote') }}</span>
            </div>
          </section>

          <section v-if="activities.length" class="activity-tabs">
            <nav class="activity-switcher" :aria-label="t('activityCenter.activityList')">
              <button v-for="activity in activities" :key="activity.id" type="button"
                class="activity-switch" :class="activitySwitchClass(activity)"
                :aria-disabled="activity.availability !== 'active'" :aria-pressed="selectedSlug === activity.slug"
                @click="selectActivity(activity)">
                <span class="activity-switch__icon"><Icon :name="activity.type === 'recharge_lottery' ? 'trophy' : 'gift'" size="md" aria-hidden="true" /></span>
                <span class="activity-switch__copy"><strong>{{ getActivityDisplayTitle(activity, t) }}</strong><small class="activity-switch__status">{{ t('activityCenter.status.' + activity.availability) }}</small></span>
                <Icon v-if="selectedSlug === activity.slug" name="checkCircle" size="sm" aria-hidden="true" />
              </button>
            </nav>
            <span class="activity-tabs__hint">{{ t('activityCenter.currentActivityHint') }}</span>
          </section>

          <section v-if="!activities.length" class="activity-empty">
            <span class="activity-empty__icon"><Icon name="gift" size="xl" aria-hidden="true" /></span>
            <strong>{{ t('activityCenter.empty') }}</strong>
            <button type="button" class="campaign-secondary-button" @click="loadAll"><Icon name="refresh" size="sm" aria-hidden="true" />{{ t('activityCenter.refresh') }}</button>
          </section>

          <section v-if="selectedActivity?.type === 'recharge_lottery' && selectedActivity.lottery" ref="campaignStage" class="lottery-stage" aria-labelledby="lottery-title">
            <div class="wheel-panel">
              <div class="activity-section-heading">
                <div>
                  <p class="activity-section-kicker">{{ t('activityCenter.lottery.sectionEyebrow') }}</p>
                  <h2 id="lottery-title">{{ getActivityDisplayTitle(selectedActivity, t) }}</h2>
                  <p>{{ t('activityCenter.lottery.rechargeRuleImmediate', { threshold: money(selectedActivity.lottery.recharge_threshold), draws: selectedActivity.lottery.draws_per_threshold }) }}</p>
                </div>
                <span class="activity-status-pill"><span></span>{{ t('activityCenter.status.active') }}</span>
              </div>
              <p v-if="activityPeriod" class="campaign-period"><Icon name="calendar" size="sm" aria-hidden="true" />{{ activityPeriod }}</p>
              <div class="wheel-stage">
                <div class="wheel-frame" :class="{ 'wheel-frame--spinning': wheelLightSlug === selectedSlug }">
                  <div class="wheel-lights" aria-hidden="true">
                    <span v-for="index in 36" :key="index" :style="{ '--light-angle': (index * 10) + 'deg', '--light-delay': ((index - 36) * 0.05) + 's' }"><i></i></span>
                  </div>
                  <div class="wheel-pointer" aria-hidden="true"></div>
                  <div ref="wheelDisc" class="wheel-disc" :class="{ 'wheel-disc--spinning': spinning }"
                    :style="{ background: wheelBackground }" :aria-label="prizeSummary" role="img">
                    <span v-for="(prize, index) in selectedActivity.lottery.prizes" :key="prize.id" class="wheel-prize-label"
                      :class="{ 'wheel-prize-label--dense': selectedActivity.lottery.prizes.length > 8 }"
                      :style="wheelPrizeStyle(index, selectedActivity.lottery.prizes.length)" aria-hidden="true">
                      <span class="wheel-prize-anchor"><span class="wheel-prize-text">{{ prize.name }}</span></span>
                    </span>
                  </div>
                  <span class="wheel-center" aria-hidden="true"><Icon name="gift" size="lg" /><small>{{ t('activityCenter.lottery.hubLabel') }}</small></span>
                </div>
                <button type="button" class="wheel-action" :disabled="spinning || !(selectedActivity.participation?.available_draws || 0)"
                  :aria-busy="spinning" @click="spinLottery">
                  <span v-if="spinning" class="wheel-action__spinner"></span><Icon v-else name="sparkles" size="md" aria-hidden="true" />
                  <span>{{ spinning ? t('activityCenter.lottery.spinning') : spinButtonLabel }}</span>
                  <small v-if="!spinning">{{ t('activityCenter.lottery.remainingDraws', { count: selectedActivity.participation?.available_draws || 0 }) }}</small>
                </button>
              </div>
            </div>

            <aside class="lottery-console" :aria-label="t('activityCenter.lottery.summary')">
              <section class="lottery-console__metrics">
                <div class="lottery-console__heading"><h2>{{ t('activityCenter.lottery.summary') }}</h2><Icon name="trophy" size="md" aria-hidden="true" /></div>
                <dl class="lottery-metrics">
                  <div class="summary-row summary-row--primary"><dt>{{ t('activityCenter.lottery.available') }}</dt><dd>{{ selectedActivity.participation?.available_draws || 0 }}</dd></div>
                  <div class="summary-row"><dt>{{ t('activityCenter.lottery.totalDraws') }}</dt><dd>{{ selectedActivity.participation?.used_draws || 0 }}<small>{{ t('activityCenter.lottery.times') }}</small></dd></div>
                  <div class="summary-row summary-row--reward"><dt>{{ t('activityCenter.lottery.totalRewards') }}</dt><dd>${{ money(selectedActivity.participation?.reward_total) }}</dd></div>
                  <div v-if="selectedActivity.lottery.per_user_draw_limit > 0" class="summary-row summary-row--limit"><dt>{{ t('activityCenter.lottery.totalDrawLimit') }}</dt><dd>{{ selectedActivity.lottery.per_user_draw_limit }} {{ t('activityCenter.lottery.times') }}</dd></div>
                  <div v-if="selectedActivity.lottery.daily_draw_limit > 0" class="summary-row summary-row--limit"><dt>{{ t('activityCenter.lottery.dailyDrawLimit') }}</dt><dd>{{ selectedActivity.lottery.daily_draw_limit }} {{ t('activityCenter.lottery.times') }}</dd></div>
                </dl>
              </section>

              <section class="lottery-progress-card">
                <div class="lottery-progress-card__topline"><h3>{{ t('activityCenter.lottery.nextChance') }}</h3><strong>{{ t('activityCenter.lottery.amountRemaining', { amount: money(selectedActivity.participation?.next_draw_recharge_amount) }) }}</strong></div>
                <div class="progress-track" role="progressbar" :aria-label="t('activityCenter.lottery.rechargeProgress')" :aria-valuenow="progressPercent" aria-valuemin="0" aria-valuemax="100">
                  <span class="progress-value" :style="{ transform: 'scaleX(' + progressPercent / 100 + ')' }"></span>
                </div>
                <div class="lottery-progress-card__bottom">
                  <span>{{ t('activityCenter.lottery.progressDetail', { current: money(selectedActivity.participation?.recharge_progress_amount), threshold: money(selectedActivity.lottery.recharge_threshold) }) }}</span>
                  <RouterLink to="/recharge"><Icon name="creditCard" size="sm" aria-hidden="true" />{{ t('activityCenter.lottery.recharge') }}<Icon name="arrowRight" size="xs" aria-hidden="true" /></RouterLink>
                </div>
              </section>

              <section class="lottery-prizes">
                <div class="lottery-prizes__heading"><h3>{{ t('activityCenter.lottery.availablePrizes') }}</h3><span>{{ selectedActivity.lottery.prizes.length }}</span></div>
                <ul :aria-label="t('activityCenter.lottery.availablePrizes')">
                  <li v-for="(prize, index) in selectedActivity.lottery.prizes" :key="prize.id" class="prize-chip" :style="prizeToneStyle(index)">
                    <span class="prize-chip__icon"><Icon name="gift" size="md" aria-hidden="true" /></span>
                    <span><strong>{{ prize.name }}</strong><small>{{ t('activityCenter.lottery.prizeLabel', { index: index + 1 }) }}</small></span>
                  </li>
                </ul>
              </section>
            </aside>
          </section>

          <section v-if="selectedActivity?.type === 'limited_time_benefit' && selectedActivity.benefit" ref="campaignStage" class="benefit-stage" aria-labelledby="benefit-title">
            <div class="benefit-content">
              <div class="activity-section-heading">
                <div><p class="activity-section-kicker">{{ t('activityCenter.benefit.eyebrow') }}</p><h2 id="benefit-title">{{ getActivityDisplayTitle(selectedActivity, t) }}</h2><p>{{ getActivityDisplayDescription(selectedActivity, t) || t('activityCenter.benefit.defaultDescription') }}</p></div>
                <span class="activity-status-pill"><span></span>{{ (selectedActivity.participation?.benefit_claims_today || 0) > 0 ? t('activityCenter.benefit.claimedToday') : t('activityCenter.benefit.availableToday') }}</span>
              </div>
              <p v-if="activityPeriod" class="campaign-period"><Icon name="calendar" size="sm" aria-hidden="true" />{{ activityPeriod }}</p>
              <div class="benefit-reward-card">
                <span class="benefit-reward-card__icon"><Icon name="gift" size="lg" aria-hidden="true" /></span>
                <span><small>{{ t('activityCenter.benefit.rewardEyebrow') }}</small><strong data-testid="benefit-reward-message">{{ isRandomBenefit ? t('activityCenter.benefit.randomReveal') : t('activityCenter.benefit.fixedReveal') }}</strong><p>{{ t('activityCenter.benefit.rewardDescription') }}</p></span>
              </div>
              <div class="benefit-facts">
                <div><span class="benefit-fact__icon"><Icon name="gift" size="sm" aria-hidden="true" /></span><span><strong>{{ t('activityCenter.benefit.remaining', { count: selectedActivity.participation?.remaining_stock || 0 }) }}</strong><small>{{ t('activityCenter.benefit.remainingHint') }}</small></span></div>
                <div><span class="benefit-fact__icon"><Icon name="calendar" size="sm" aria-hidden="true" /></span><span><strong data-testid="benefit-daily-claim-rule">{{ t('activityCenter.benefit.dailyRule') }}</strong><small>{{ t('activityCenter.benefit.dailyHint') }}</small></span></div>
                <div><span class="benefit-fact__icon benefit-fact__icon--success"><Icon name="checkCircle" size="sm" aria-hidden="true" /></span><span><strong>{{ (selectedActivity.participation?.benefit_claims_today || 0) > 0 ? t('activityCenter.benefit.claimedToday') : t('activityCenter.benefit.availableToday') }}</strong><small>{{ t('activityCenter.benefit.statusHint') }}</small></span></div>
              </div>
              <div v-if="selectedBenefitClaim" class="benefit-result" role="status" data-testid="benefit-claim-result"><span><Icon name="checkCircle" size="sm" aria-hidden="true" />{{ t('activityCenter.benefit.received') }}</span><strong>+${{ money(selectedBenefitClaim.reward_amount) }}</strong></div>
              <button type="button" class="benefit-action" :disabled="claiming || !canClaimBenefit" :aria-busy="claiming" @click="claimBenefit"><span v-if="claiming" class="wheel-action__spinner"></span><Icon v-else name="gift" size="md" aria-hidden="true" />{{ benefitClaimButtonLabel }}<Icon name="arrowRight" size="sm" aria-hidden="true" /></button>
            </div>
            <figure class="benefit-visual" aria-hidden="true">
              <span class="benefit-visual__ring"></span>
              <span class="benefit-visual__spark benefit-visual__spark--one"><Icon name="sparkles" size="lg" /></span>
              <span class="benefit-visual__spark benefit-visual__spark--two"><Icon name="sparkles" size="md" /></span>
              <img :src="benefitGiftImage" alt="" width="360" height="360" class="benefit-image" data-testid="benefit-marketing-image" decoding="async" />
              <span class="benefit-visual__note"><Icon name="gift" size="sm" />{{ t('activityCenter.benefit.visualNote') }}</span>
            </figure>
          </section>

          <section v-if="selectedActivity" class="reward-history" aria-labelledby="reward-history-title">
            <header class="reward-history__header"><div><h2 id="reward-history-title">{{ t('activityCenter.rewards.title') }}</h2><p>{{ t('activityCenter.rewards.description') }}</p></div><button type="button" class="refresh-button" :disabled="loading" :title="t('activityCenter.refresh')" :aria-label="t('activityCenter.refresh')" @click="loadAll"><Icon name="refresh" size="sm" aria-hidden="true" /></button></header>
            <div v-if="selectedRewards.length" class="reward-history__list"><div v-for="reward in selectedRewards" :key="reward.id" class="reward-row"><span class="reward-row__icon"><Icon name="gift" size="md" aria-hidden="true" /></span><span class="reward-row__copy"><strong>{{ rewardActivityTitle(reward) }}</strong><small>{{ t('activityCenter.rewards.' + reward.source_type) }} · <time :datetime="reward.created_at">{{ formatDate(reward.created_at) }}</time></small></span><strong class="reward-row__amount">+${{ money(reward.amount) }}</strong></div></div>
            <div v-else class="reward-history__empty"><Icon name="gift" size="lg" aria-hidden="true" /><strong>{{ t('activityCenter.rewards.empty') }}</strong><small>{{ t('activityCenter.rewards.emptyHint') }}</small></div>
          </section>
        </template>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-content.css'
import { computed, onMounted, onUnmounted, ref, watch, type CSSProperties } from 'vue'
import { gsap } from 'gsap'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import activityAPI from '@/api/activity'
import benefitGiftImage from '@/assets/activity/limited-benefit-gift.jpg'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { Activity, ActivityReward, BenefitClaimResult } from '@/types'
import { useActivityAmbience } from '@/features/activity/useActivityAmbience'
import { getActivityDisplayDescription, getActivityDisplayTitle } from '@/features/activity/presentation'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const loading = ref(true)
const spinning = ref(false)
const wheelLightSlug = ref('')
const claiming = ref(false)
const lastBenefitClaim = ref<(BenefitClaimResult & { activity_id: number }) | null>(null)
const activities = ref<Activity[]>([])
const rewards = ref<ActivityReward[]>([])
const selectedSlug = ref('')
const campaignStage = ref<HTMLElement | null>(null)
const { ambienceActive } = useActivityAmbience(campaignStage)
const wheelDisc = ref<HTMLElement | null>(null)
const wheelRotation = ref(0)
const reduceWheelMotion = ref(false)
const pendingRequestIDs = new Map<string, string>()
const activityReadVersions = new Map<string, number>()
const pendingActivityActions = new Set<string>()
let activityReadSequence = 0
let listReadSequence = 0
let rewardReadSequence = 0
const WHEEL_TONE_COUNT = 12
const WHEEL_BASE_TONE_COUNT = 6
const WHEEL_FULL_TURNS = 5
const WHEEL_ACCELERATION_DURATION = 1
const WHEEL_CRUISE_DURATION = 0.45
const WHEEL_DECELERATION_DURATION = 3.35
let wheelTimeline: gsap.core.Timeline | null = null
let wheelAnimationResolve: (() => void) | null = null
let wheelMotionMedia: ReturnType<typeof gsap.matchMedia> | null = null

const selectedActivity = computed(() => activities.value.find(item => item.slug === selectedSlug.value) || null)
const selectedRewards = computed(() => rewards.value.filter(reward => reward.activity_id === selectedActivity.value?.id))
const isRandomBenefit = computed(() => Number(selectedActivity.value?.benefit?.reward_amount) === 0)
const selectedBenefitClaim = computed(() => lastBenefitClaim.value?.activity_id === selectedActivity.value?.id
  ? lastBenefitClaim.value
  : null)
const wheelToneAssignments = computed(() => wheelTones(selectedActivity.value, selectedActivity.value?.lottery?.prizes.length || 1))
const activityPeriod = computed(() => {
  const config = selectedActivity.value?.lottery || selectedActivity.value?.benefit
  const start = config?.starts_at && Number.isFinite(Date.parse(config.starts_at)) ? formatDate(config.starts_at) : ''
  const end = config?.ends_at && Number.isFinite(Date.parse(config.ends_at)) ? formatDate(config.ends_at) : ''
  if (start && end) return t('activityCenter.period.range', { start, end })
  if (start) return t('activityCenter.period.from', { start })
  if (end) return t('activityCenter.period.until', { end })
  return ''
})
const wheelBackground = computed(() => {
  const count = Math.max(1, selectedActivity.value?.lottery?.prizes.length || 1)
  const colors = wheelToneAssignments.value.map(tone => `var(--wheel-tone-${tone})`)
  const slices = colors.flatMap((color, index) => {
    const start = (index / count) * 360
    const end = ((index + 1) / count) * 360
    const dividerStart = Math.max(start, end - 0.8)
    return [
      `${color} ${start}deg ${dividerStart}deg`,
      `var(--wheel-divider) ${dividerStart}deg ${end}deg`,
    ]
  })
  return `conic-gradient(${slices.join(', ')})`
})
const progressPercent = computed(() => {
  const activity = selectedActivity.value
  const threshold = Number(activity?.lottery?.recharge_threshold || 0)
  const progress = Number(activity?.participation?.recharge_progress_amount || 0)
  if (!Number.isFinite(threshold) || threshold <= 0 || !Number.isFinite(progress)) return 0
  return Math.min(100, Math.max(0, Math.round((progress / threshold) * 100)))
})
const prizeSummary = computed(() => t('activityCenter.lottery.wheelAria', {
  prizes: selectedActivity.value?.lottery?.prizes.map(prize => prize.name).join('、') || '',
}))
const spinButtonLabel = computed(() => (selectedActivity.value?.participation?.available_draws || 0) > 0
  ? t('activityCenter.lottery.spin')
  : t('activityCenter.lottery.noChanceShort'))
const canClaimBenefit = computed(() => {
  const activity = selectedActivity.value
  if (!activity?.benefit || activity.availability !== 'active') return false
  const claimsToday = activity.participation?.benefit_claims_today || 0
  const remaining = activity.participation?.remaining_stock || 0
  return claimsToday < activity.benefit.daily_claim_limit && remaining > 0
})
const benefitClaimButtonLabel = computed(() => {
  if (claiming.value) return t('activityCenter.benefit.claiming')
  if ((selectedActivity.value?.participation?.benefit_claims_today || 0) > 0) return t('activityCenter.benefit.claimedToday')
  return t('activityCenter.benefit.claim')
})

function wheelHash(value: string): number {
  let hash = 2166136261
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index)
    hash = Math.imul(hash, 16777619)
  }
  return hash >>> 0
}

function wheelTones(activity: Activity | null, count: number): number[] {
  const configSeed = activity?.lottery
    ? `${activity.slug}:${activity.lottery.version}:${activity.lottery.prizes.map(prize => prize.id).join(',')}`
    : 'empty-wheel'

  const baseTones = Array.from({ length: WHEEL_BASE_TONE_COUNT }, (_, index) => index + 1)
    .sort((left, right) => wheelHash(`${configSeed}:${left}`) - wheelHash(`${configSeed}:${right}`) || left - right)
  if (count <= WHEEL_BASE_TONE_COUNT) return baseTones.slice(0, count)

  // Offset related hues across the two palette groups so neighbors remain distinct.
  const variantOffset = count === WHEEL_TONE_COUNT ? 2 : 1
  const variantTones = baseTones.map((_, index) => baseTones[(index + variantOffset) % WHEEL_BASE_TONE_COUNT] + WHEEL_BASE_TONE_COUNT)
  return [...baseTones, ...variantTones].slice(0, count)
}

function cancelWheelAnimation(): void {
  const resolve = wheelAnimationResolve
  wheelAnimationResolve = null
  wheelTimeline?.kill()
  wheelTimeline = null
  resolve?.()
}

function nextWheelRotation(target: number): number {
  const current = wheelRotation.value
  const normalizedCurrent = ((current % 360) + 360) % 360
  const normalizedTarget = ((target % 360) + 360) % 360
  const landingDelta = (normalizedTarget - normalizedCurrent + 360) % 360
  return current + WHEEL_FULL_TURNS * 360 + landingDelta
}

function setWheelRotation(element: HTMLElement, rotation: number): void {
  gsap.set(element, { rotation, force3D: true })
  gsap.set(element.querySelectorAll('.wheel-prize-text'), {
    rotation: -rotation,
    force3D: true,
  })
}

function animateWheel(endRotation: number): Promise<void> {
  const element = wheelDisc.value
  const startRotation = wheelRotation.value
  cancelWheelAnimation()
  wheelRotation.value = endRotation

  if (!element || reduceWheelMotion.value) {
    if (element) setWheelRotation(element, endRotation)
    return Promise.resolve()
  }

  const prizeTexts = element.querySelectorAll('.wheel-prize-text')
  const rotationDelta = endRotation - startRotation
  const weightedDuration = WHEEL_ACCELERATION_DURATION / 2
    + WHEEL_CRUISE_DURATION
    + WHEEL_DECELERATION_DURATION / 2
  const peakVelocity = rotationDelta / weightedDuration
  const accelerationEnd = startRotation + peakVelocity * WHEEL_ACCELERATION_DURATION / 2
  const cruiseEnd = accelerationEnd + peakVelocity * WHEEL_CRUISE_DURATION

  return new Promise((resolve) => {
    wheelAnimationResolve = resolve
    const timeline = gsap.timeline({
      onComplete: () => {
        if (wheelTimeline !== timeline) return
        wheelTimeline = null
        wheelAnimationResolve = null
        setWheelRotation(element, endRotation)
        resolve()
      },
    })
    wheelTimeline = timeline
    timeline
      .to(element, {
        rotation: accelerationEnd,
        duration: WHEEL_ACCELERATION_DURATION,
        ease: 'power1.in',
        force3D: true,
        overwrite: 'auto',
      })
      .to(prizeTexts, {
        rotation: -accelerationEnd,
        duration: WHEEL_ACCELERATION_DURATION,
        ease: 'power1.in',
        force3D: true,
        overwrite: 'auto',
      }, '<')
      .to(element, {
        rotation: cruiseEnd,
        duration: WHEEL_CRUISE_DURATION,
        ease: 'none',
        force3D: true,
      })
      .to(prizeTexts, {
        rotation: -cruiseEnd,
        duration: WHEEL_CRUISE_DURATION,
        ease: 'none',
        force3D: true,
      }, '<')
      .to(element, {
        rotation: endRotation,
        duration: WHEEL_DECELERATION_DURATION,
        ease: 'power1.out',
        force3D: true,
      })
      .to(prizeTexts, {
        rotation: -endRotation,
        duration: WHEEL_DECELERATION_DURATION,
        ease: 'power1.out',
        force3D: true,
      }, '<')
  })
}

function activitySwitchClass(activity: Activity): string[] {
  return [
    ...(activity.availability !== 'active' ? ['is-unavailable', 'cursor-not-allowed'] : []),
    ...(selectedSlug.value === activity.slug ? ['is-selected'] : []),
  ]
}

function rewardActivityTitle(reward: ActivityReward): string {
  const activity = activities.value.find(item => item.id === reward.activity_id)
  return activity
    ? getActivityDisplayTitle({ ...activity, title: reward.activity_title }, t)
    : reward.activity_title
}

function prizeToneStyle(index: number): CSSProperties {
  return { '--prize-color': `var(--wheel-tone-${wheelToneAssignments.value[index] || 1})` } as CSSProperties
}

function selectActivity(activity: Activity): void {
  if (activity.availability !== 'active') {
    const key = activity.closed_reason && ['disabled', 'not_started', 'ended', 'configuration_required', 'unpublished'].includes(activity.closed_reason)
      ? activity.closed_reason
      : 'fallback'
    appStore.showWarning(t(`activityCenter.closedReason.${key}`))
    return
  }
  selectedSlug.value = activity.slug
}

function wheelPrizeStyle(index: number, count: number): CSSProperties {
  const angle = (index + 0.5) * (360 / Math.max(1, count))
  return { '--prize-angle': `${angle}deg` } as CSSProperties
}

function requestID(): string {
  return globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}-activity`
}

function requestStorageKey(action: 'draw' | 'claim', slug: string): string {
  return `modurelay:activity:${action}:${slug}:request-id`
}

function pendingRequestID(action: 'draw' | 'claim', slug: string): string {
  const key = requestStorageKey(action, slug)
  const inMemory = pendingRequestIDs.get(key)
  if (inMemory) return inMemory
  try {
    const stored = globalThis.sessionStorage?.getItem(key)
    if (stored) {
      pendingRequestIDs.set(key, stored)
      return stored
    }
  } catch {
    // In-memory idempotency still protects retries when session storage is unavailable.
  }
  const created = requestID()
  pendingRequestIDs.set(key, created)
  try {
    globalThis.sessionStorage?.setItem(key, created)
  } catch {
    // Ignore storage restrictions and retain the in-memory key.
  }
  return created
}

function clearPendingRequest(action: 'draw' | 'claim', slug: string): void {
  const key = requestStorageKey(action, slug)
  pendingRequestIDs.delete(key)
  try {
    globalThis.sessionStorage?.removeItem(key)
  } catch {
    // Nothing else is required when storage is unavailable.
  }
}

function isTerminalActionError(error: unknown): boolean {
  const status = Number((error as { status?: number })?.status || 0)
  return status >= 400 && status < 500
}

function money(value?: string | null): string {
  const amount = Number(value || 0)
  return Number.isFinite(amount)
    ? new Intl.NumberFormat(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 8 }).format(amount)
    : '0.00'
}

function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

function errorCode(error: unknown): string {
  return String((error as { code?: string })?.code || '')
}

function errorMessage(error: unknown): string {
  return String((error as { message?: string })?.message || t('common.unknownError'))
}

function isCurrentChinaDay(createdAt: string): boolean {
  const timestamp = Date.parse(createdAt)
  if (!Number.isFinite(timestamp)) return false
  const day = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
  })
  return day.format(timestamp) === day.format(Date.now())
}

async function loadAll(): Promise<void> {
  const listRequest = ++listReadSequence
  const activityRequest = ++activityReadSequence
  const rewardRequest = ++rewardReadSequence
  loading.value = true
  try {
    const [activityItems, rewardItems] = await Promise.all([activityAPI.listActivities(), activityAPI.listRewards()])
    if (listRequest !== listReadSequence) return
    const current = new Map(activities.value.map(item => [item.slug, item]))
    const protectedSlugs = new Set(activities.value
      .filter(item => pendingActivityActions.has(item.slug) || (activityReadVersions.get(item.slug) || 0) > activityRequest)
      .map(item => item.slug))
    const merged = activityItems.map(item => {
      if (protectedSlugs.has(item.slug)) return current.get(item.slug)!
      activityReadVersions.set(item.slug, activityRequest)
      return item
    })
    for (const slug of protectedSlugs) {
      if (!merged.some(item => item.slug === slug)) merged.push(current.get(slug)!)
    }
    activities.value = merged
    if (rewardRequest === rewardReadSequence) rewards.value = rewardItems
    if (!selectedSlug.value || !merged.some(item => item.slug === selectedSlug.value && item.availability === 'active')) {
      selectedSlug.value = merged.find(item => item.availability === 'active')?.slug || ''
    }
  } catch (error) {
    if (listRequest === listReadSequence) appStore.showError(errorMessage(error) || t('activityCenter.loadFailed'))
  } finally {
    if (listRequest === listReadSequence) loading.value = false
  }
}

function invalidateActivityReads(slug: string): void {
  activityReadVersions.set(slug, ++activityReadSequence)
  rewardReadSequence += 1
}

async function refreshSelected(slug: string): Promise<void> {
  const activityRequest = ++activityReadSequence
  const rewardRequest = ++rewardReadSequence
  activityReadVersions.set(slug, activityRequest)
  const results = await Promise.allSettled([
    activityAPI.getActivity(slug).then(activity => {
      if (activityReadVersions.get(slug) !== activityRequest || activity.slug !== slug) return
      const index = activities.value.findIndex(item => item.slug === slug)
      if (index >= 0) activities.value[index] = activity
    }),
    activityAPI.listRewards().then(items => {
      if (rewardRequest === rewardReadSequence) rewards.value = items
    }),
  ])
  const failed = results.find(result => result.status === 'rejected')
  if (failed?.status === 'rejected') throw failed.reason
}

async function refreshAfterAction(slug: string, action: 'lottery' | 'benefit', refreshBalance: boolean): Promise<void> {
  const results = await Promise.allSettled([
    refreshSelected(slug),
    ...(refreshBalance ? [authStore.refreshUser()] : []),
  ])
  if (results.some(result => result.status === 'rejected')) {
    appStore.showWarning(t(`activityCenter.${action}.refreshFailed`))
  }
}

async function spinLottery(): Promise<void> {
  const activity = selectedActivity.value
  if (!activity?.lottery || spinning.value) return
  if (!(activity.participation?.available_draws || 0)) {
    appStore.showWarning(t('activityCenter.lottery.noChance'))
    return
  }
  spinning.value = true
  wheelLightSlug.value = activity.slug
  pendingActivityActions.add(activity.slug)
  invalidateActivityReads(activity.slug)
  const idempotencyKey = pendingRequestID('draw', activity.slug)
  try {
    const result = await activityAPI.drawLottery(activity.slug, idempotencyKey)
    clearPendingRequest('draw', activity.slug)
    invalidateActivityReads(activity.slug)
    pendingActivityActions.delete(activity.slug)
    const index = activities.value.findIndex(item => item.slug === activity.slug)
    if (index >= 0) {
      const current = activities.value[index]!
      activities.value[index] = {
        ...current,
        participation: { ...current.participation, available_draws: result.available_draws },
      }
    }
    const prizeIndex = Math.max(0, activity.lottery.prizes.findIndex(prize => prize.id === result.prize_id))
    const segment = 360 / Math.max(1, activity.lottery.prizes.length)
    const target = 360 - (prizeIndex + 0.5) * segment
    if (selectedSlug.value === activity.slug) await animateWheel(nextWheelRotation(target))
    wheelLightSlug.value = ''
    if (Number(result.reward_amount) > 0) {
      appStore.showSuccess(t('activityCenter.lottery.won', { name: result.prize_name, amount: money(result.reward_amount) }))
    } else {
      appStore.showInfo(t('activityCenter.lottery.noReward', { name: result.prize_name }))
    }
    await refreshAfterAction(activity.slug, 'lottery', Number(result.reward_amount) > 0)
  } catch (error) {
    if (isTerminalActionError(error)) clearPendingRequest('draw', activity.slug)
    const code = errorCode(error)
    appStore.showError(code === 'LOTTERY_NO_CHANCE' ? t('activityCenter.lottery.noChance') : errorMessage(error))
  } finally {
    pendingActivityActions.delete(activity.slug)
    wheelLightSlug.value = ''
    spinning.value = false
  }
}

async function claimBenefit(): Promise<void> {
  const activity = selectedActivity.value
  if (!activity?.benefit || claiming.value || !canClaimBenefit.value) return
  claiming.value = true
  pendingActivityActions.add(activity.slug)
  invalidateActivityReads(activity.slug)
  const idempotencyKey = pendingRequestID('claim', activity.slug)
  try {
    const result = await activityAPI.claimBenefit(activity.slug, idempotencyKey)
    clearPendingRequest('claim', activity.slug)
    invalidateActivityReads(activity.slug)
    pendingActivityActions.delete(activity.slug)
    const index = activities.value.findIndex(item => item.slug === activity.slug)
    if (index >= 0) {
      const current = activities.value[index]!
      activities.value[index] = {
        ...current,
        participation: {
          ...current.participation,
          remaining_stock: result.remaining_stock,
          ...(isCurrentChinaDay(result.created_at) ? {
            benefit_claims_today: Math.max(current.participation?.benefit_claims_today || 0, current.benefit?.daily_claim_limit || 1),
          } : {}),
        },
      }
    }
    lastBenefitClaim.value = { ...result, activity_id: activity.id }
    appStore.showSuccess(t('activityCenter.benefit.success', { amount: money(result.reward_amount), balance: money(result.balance_after) }))
    await refreshAfterAction(activity.slug, 'benefit', true)
  } catch (error) {
    if (isTerminalActionError(error)) clearPendingRequest('claim', activity.slug)
    const code = errorCode(error)
    if (code === 'BENEFIT_LIMIT_REACHED') appStore.showWarning(t('activityCenter.benefit.limitReached'))
    else if (code === 'BENEFIT_EXHAUSTED') appStore.showWarning(t('activityCenter.benefit.exhausted'))
    else appStore.showError(errorMessage(error))
  } finally {
    pendingActivityActions.delete(activity.slug)
    claiming.value = false
  }
}

watch(wheelDisc, (element, previousElement) => {
  if (!element && previousElement) {
    cancelWheelAnimation()
    return
  }
  if (element) setWheelRotation(element, wheelRotation.value)
})

onMounted(() => {
  const motionQuery = globalThis.matchMedia?.('(prefers-reduced-motion: reduce)')
  if (motionQuery?.matches || typeof motionQuery?.addEventListener !== 'function') {
    reduceWheelMotion.value = Boolean(motionQuery?.matches)
  } else {
    wheelMotionMedia = gsap.matchMedia()
    wheelMotionMedia.add('(prefers-reduced-motion: reduce)', () => {
      reduceWheelMotion.value = true
      cancelWheelAnimation()
      if (wheelDisc.value) setWheelRotation(wheelDisc.value, wheelRotation.value)
      return () => { reduceWheelMotion.value = false }
    })
  }
  void loadAll()
})

onUnmounted(() => {
  cancelWheelAnimation()
  wheelMotionMedia?.revert()
  wheelMotionMedia = null
})
</script>

<style scoped>
/* Campaign art is intentionally independent of brand/status colors. */
.activity-page.activity-campaign-page {
  --campaign-accent: #ad2750;
  --campaign-soft: #fff0f3;
  --campaign-border: #edced8;
  --campaign-secondary: #6850b4;
  --campaign-secondary-soft: #f3f0fc;
  --campaign-warm: #fff5e7;
  --campaign-action: #ad2750;
  --campaign-on-action: #ffffff;
  --wheel-tone-1: #ba315d;
  --wheel-tone-2: #985014;
  --wheel-tone-3: #577615;
  --wheel-tone-4: #147665;
  --wheel-tone-5: #2764bc;
  --wheel-tone-6: #7841b6;
  --wheel-tone-7: #bd412b;
  --wheel-tone-8: #83700b;
  --wheel-tone-9: #237d3e;
  --wheel-tone-10: #087789;
  --wheel-tone-11: #5756bb;
  --wheel-tone-12: #a03593;
  --wheel-divider: #ffffff70;
  min-width: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}
:global(html.dark .activity-page.activity-campaign-page) {
  --campaign-accent: #ffa5c0;
  --campaign-soft: #30202b;
  --campaign-border: #5f364c;
  --campaign-secondary: #b7a6ff;
  --campaign-secondary-soft: #252238;
  --campaign-warm: #2c271d;
  --campaign-action: #ffb3ca;
  --campaign-on-action: #411026;
}
.activity-page.activity-campaign-page .activity-shell { display: grid; width: 100%; max-width: none; gap: 20px; padding: 0 0 20px; margin: 0; }
.activity-page.activity-campaign-page :is(h1, h2, h3, p, figure, dl, dd, ul) { margin: 0; }
.activity-page.activity-campaign-page :is(button, a):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 4px; }
.activity-page.activity-campaign-page :is(button, a) { -webkit-tap-highlight-color: transparent; }
.activity-page.activity-campaign-page svg { flex-shrink: 0; }
.activity-page.activity-campaign-page .activity-loading { display: grid; gap: 16px; }
.activity-page.activity-campaign-page .activity-loading > span { display: block; border-radius: 16px; background: var(--color-surface-soft); }
.activity-page.activity-campaign-page .activity-loading__hero { height: 200px; }
.activity-page.activity-campaign-page .activity-loading__tabs { height: 80px; }
.activity-page.activity-campaign-page .activity-loading__content { height: 540px; }
.activity-page.activity-campaign-page .activity-hero { display: grid; grid-template-columns: minmax(0, 1fr) 220px; min-height: 0; gap: 20px; align-items: center; padding: 24px 28px; border: 1px solid var(--campaign-border); border-radius: 18px; background: var(--color-surface); background: linear-gradient(110deg, var(--campaign-soft), var(--color-surface) 65%, var(--campaign-warm)); box-shadow: none; }
.activity-page.activity-campaign-page .activity-hero__copy { min-width: 0; padding: 0; }
.activity-page.activity-campaign-page .activity-eyebrow { display: flex; align-items: center; gap: 6px; color: var(--campaign-accent); font-size: 12px; font-weight: 650; letter-spacing: normal; }
.activity-page.activity-campaign-page .activity-hero h1 { margin-top: 8px; font-size: clamp(24px, 2vw, 30px); font-weight: 700; line-height: 1.4; letter-spacing: normal; }
.activity-page.activity-campaign-page .activity-hero__description { max-width: 66ch; margin-top: 6px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.65; }
.activity-page.activity-campaign-page .activity-hero__highlights { display: flex; flex-wrap: wrap; gap: 12px 28px; margin-top: 20px; }
.activity-page.activity-campaign-page .activity-highlight { display: flex; min-width: 0; align-items: flex-start; gap: 8px; }
.activity-page.activity-campaign-page .activity-highlight > svg { margin-top: 2px; color: var(--campaign-accent); }
.activity-page.activity-campaign-page .activity-highlight > span { display: grid; min-width: 0; gap: 2px; }
.activity-page.activity-campaign-page .activity-highlight strong { font-size: 13px; font-weight: 600; line-height: 1.5; }
.activity-page.activity-campaign-page .activity-highlight small { overflow: visible; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; white-space: normal; }
.activity-page.activity-campaign-page .activity-hero__visual { display: flex; min-width: 0; min-height: 0; flex-direction: column; align-items: center; gap: 8px; padding: 0; border: 0; border-radius: 0; background: transparent; }
.activity-page.activity-campaign-page .activity-hero__gift { position: static; width: 112px; height: 112px; max-height: none; object-fit: cover; border-radius: 24px; box-shadow: var(--shadow-xs); transform: rotate(5deg); }
.activity-page.activity-campaign-page .activity-hero__note { position: static; padding: 0; color: var(--campaign-accent); background: transparent; border: 0; box-shadow: none; font-size: 12px; line-height: 1.6; text-align: center; }
.activity-page.activity-campaign-page .activity-tabs { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 16px 24px; padding: 0; margin: 0; border: 0; background: transparent; }
.activity-page.activity-campaign-page .activity-switcher { display: flex; min-width: 0; flex-wrap: wrap; align-items: stretch; gap: 10px; overflow: visible; }
.activity-page.activity-campaign-page .activity-switch { display: inline-flex; min-width: 180px; max-width: 100%; min-height: 68px; flex-wrap: nowrap; align-items: center; gap: 12px; padding: 12px 16px; border: 1px solid var(--color-border); border-radius: 12px; color: var(--color-text-secondary); background: var(--color-surface); font: inherit; font-size: 14px; text-align: start; white-space: normal; transition: border-color 160ms ease, background-color 160ms ease, transform 160ms ease; }
.activity-page.activity-campaign-page .activity-switch.is-selected { border-color: var(--campaign-border); color: var(--campaign-accent); background: var(--campaign-soft); }
.activity-page.activity-campaign-page .activity-switch__icon { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; border-radius: 10px; color: var(--campaign-secondary); background: var(--campaign-secondary-soft); }
.activity-page.activity-campaign-page .activity-switch.is-selected .activity-switch__icon { color: var(--campaign-accent); background: var(--color-surface); }
.activity-page.activity-campaign-page .activity-switch__copy { display: grid; min-width: 0; flex: 1; align-self: stretch; grid-template-rows: 1fr auto; gap: 3px; }
.activity-page.activity-campaign-page .activity-switch__copy strong { font-size: 14px; font-weight: 650; line-height: 1.45; }
.activity-page.activity-campaign-page .activity-switch__status { color: var(--color-text-secondary); font-size: 12px; font-weight: 400; }
.activity-page.activity-campaign-page .activity-switch.is-unavailable { color: var(--color-text-muted); background: var(--color-surface-soft); }
.activity-page.activity-campaign-page .activity-tabs__hint { max-width: 44ch; flex: 0 1 40%; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; text-align: end; }
.activity-page.activity-campaign-page .activity-empty { display: grid; min-height: 260px; align-content: center; justify-items: center; gap: 16px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); }
.activity-page.activity-campaign-page .activity-empty__icon { display: grid; width: 56px; height: 56px; place-items: center; border-radius: 16px; color: var(--campaign-accent); background: var(--campaign-soft); }
.activity-page.activity-campaign-page .campaign-secondary-button { display: inline-flex; min-height: 40px; align-items: center; gap: 8px; padding: 8px 14px; border: 1px solid var(--color-border); border-radius: 10px; color: var(--color-text-primary); background: var(--color-surface); font-size: 14px; }
.activity-page.activity-campaign-page .lottery-stage { display: grid; min-width: 0; grid-template-columns: minmax(0, 1.08fr) minmax(0, .92fr); gap: 20px; margin: 0; align-items: stretch; }
.activity-page.activity-campaign-page .wheel-panel { min-width: 0; padding: 24px; overflow: hidden; border: 1px solid var(--campaign-border); border-radius: 18px; background: var(--color-surface); background: radial-gradient(ellipse at 50% 55%, var(--campaign-secondary-soft), transparent 70%), var(--color-surface); }
.activity-page.activity-campaign-page .activity-section-heading { display: flex; min-width: 0; align-items: flex-start; justify-content: space-between; gap: 16px; padding: 0; }
.activity-page.activity-campaign-page .activity-section-heading > div { min-width: 0; }
.activity-page.activity-campaign-page .activity-section-kicker { color: var(--campaign-accent); font-size: 12px; font-weight: 650; line-height: 1.5; letter-spacing: normal; }
.activity-page.activity-campaign-page .activity-section-heading h2 { margin-top: 6px; color: var(--color-text-primary); font-size: 20px; font-weight: 700; line-height: 1.45; }
.activity-page.activity-campaign-page .activity-section-heading p:not(.activity-section-kicker) { max-width: 62ch; margin-top: 6px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.7; }
.activity-page.activity-campaign-page .activity-status-pill { display: inline-flex; flex: 0 0 auto; min-height: 28px; align-items: center; gap: 6px; padding: 4px 9px; border: 1px solid var(--color-success-border); border-radius: 999px; color: var(--color-success); background: var(--color-success-soft); font-size: 12px; font-weight: 600; line-height: 1.5; }
.activity-page.activity-campaign-page .activity-status-pill > span { width: 5px; height: 5px; border-radius: 50%; background: currentColor; }
.activity-page.activity-campaign-page .campaign-period { display: flex; align-items: flex-start; gap: 6px; margin-top: 10px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.activity-page.activity-campaign-page .campaign-period svg { margin-top: 2px; }
.activity-page.activity-campaign-page .wheel-stage { display: grid; min-width: 0; justify-items: center; gap: 24px; padding: 24px 8px 4px; }
.activity-page.activity-campaign-page .wheel-frame { position: relative; width: min(100%, 440px); aspect-ratio: 1; isolation: isolate; border: 1px solid #8d779d; border-radius: 50%; background: #28213d; background: linear-gradient(145deg, #6e466d, #22243e 45%, #57578e); box-shadow: 0 12px 32px #29203d24; }
.activity-page.activity-campaign-page .wheel-frame::before { position: absolute; z-index: 0; inset: 11px; border-radius: 50%; background: #11162a; content: ''; pointer-events: none; }
.activity-page.activity-campaign-page .wheel-frame::after { position: absolute; z-index: -1; inset: -14px; border-radius: 50%; background: radial-gradient(circle, transparent 65%, #c369d622 70%, transparent 74%); content: ''; pointer-events: none; }
.activity-page.activity-campaign-page .wheel-lights { position: absolute; z-index: 4; inset: 0; border-radius: 50%; pointer-events: none; }
.activity-page.activity-campaign-page .wheel-lights > span { position: absolute; inset: 0; transform: rotate(var(--light-angle)); }
.activity-page.activity-campaign-page .wheel-lights i { position: absolute; top: 7px; left: 50%; width: 6px; height: 6px; margin-left: -3px; border-radius: 50%; background: #ffe5ac; box-shadow: 0 0 4px #ffd590, 0 0 10px #ffd590aa; opacity: .75; }
.activity-page.activity-campaign-page .wheel-lights > span:nth-child(3n + 1) i { background: #ffb5db; box-shadow: 0 0 4px #fc79c5, 0 0 10px #fc79c5aa; }
.activity-page.activity-campaign-page .wheel-lights > span:nth-child(3n + 2) i { background: #a4f5fc; box-shadow: 0 0 4px #60dcec, 0 0 10px #60dcecaa; }
.activity-page.activity-campaign-page .wheel-frame--spinning .wheel-lights i { animation: campaign-light-chase 1.8s linear infinite; animation-delay: var(--light-delay); animation-play-state: paused; }
.activity-page.activity-campaign-page.activity-motion-active .wheel-frame--spinning .wheel-lights i { animation-play-state: running; }
.activity-page.activity-campaign-page .wheel-disc { position: absolute; z-index: 1; inset: 21px; overflow: hidden; border: 0; border-radius: 50%; background: var(--wheel-tone-1); transform-origin: 50% 50%; }
.activity-page.activity-campaign-page .wheel-disc::after { position: absolute; inset: 0; border-radius: inherit; background: radial-gradient(circle at 32% 15%, #ffffff08, transparent 50%, #13112330 100%); content: ''; pointer-events: none; }
.activity-page.activity-campaign-page .wheel-disc--spinning { will-change: transform; }
.activity-page.activity-campaign-page .wheel-pointer { position: absolute; z-index: 8; top: -7px; left: 50%; width: 30px; height: 43px; transform: translateX(-50%); background: #ffe6a0; clip-path: polygon(10% 0, 90% 0, 100% 26%, 50% 100%, 0 26%); }
.activity-page.activity-campaign-page .wheel-pointer::after { position: absolute; top: 6px; left: 50%; width: 7px; height: 7px; margin-left: -3.5px; border-radius: 50%; background: #78481c; content: ''; }
.activity-page.activity-campaign-page .wheel-prize-label { position: absolute; z-index: 2; inset: 0; transform: rotate(var(--prize-angle)); pointer-events: none; }
.activity-page.activity-campaign-page .wheel-prize-anchor { position: absolute; top: 16%; left: 50%; transform: translateX(-50%) rotate(calc(-1 * var(--prize-angle))); }
.activity-page.activity-campaign-page .wheel-prize-text { display: block; max-width: 92px; overflow: hidden; color: #ffffff; font-size: clamp(13px, 1.2vw, 18px); font-weight: 700; line-height: 1.35; text-align: center; text-overflow: ellipsis; text-shadow: 0 1px 2px #00000038; white-space: nowrap; }
.activity-page.activity-campaign-page .wheel-prize-label--dense .wheel-prize-text { max-width: 60px; font-size: 13px; }
.activity-page.activity-campaign-page .wheel-center { position: absolute; z-index: 5; top: 50%; left: 50%; display: flex; width: 80px; height: 80px; flex-direction: column; align-items: center; justify-content: center; gap: 5px; border: 1px solid #f8d59c; border-radius: 50%; color: #633615; background: #ffedc5; background: linear-gradient(145deg, #fff8e7, #f7cf87); box-shadow: 0 4px 16px #17112340; transform: translate(-50%, -50%); }
.activity-page.activity-campaign-page .wheel-center small { max-width: calc(100% - 8px); font-size: 11px; font-weight: 650; line-height: 1.2; text-align: center; overflow-wrap: normal; word-break: normal; }
.activity-page.activity-campaign-page .wheel-action, .activity-page.activity-campaign-page .benefit-action { position: relative; display: inline-flex; min-height: 48px; max-width: 100%; align-items: center; justify-content: center; flex-wrap: wrap; gap: 8px; padding: 12px 24px; margin: 0; overflow: hidden; border: 0; border-radius: 12px; color: var(--campaign-on-action); background: var(--campaign-action); font: inherit; font-size: 15px; font-weight: 700; line-height: 1.5; cursor: pointer; box-shadow: var(--shadow-xs); transition: transform 160ms ease, opacity 160ms ease; }
.activity-page.activity-campaign-page .wheel-action { min-width: min(100%, 260px); }
.activity-page.activity-campaign-page .wheel-action::after, .activity-page.activity-campaign-page .benefit-action::after { position: absolute; inset: 0; background: linear-gradient(110deg, transparent 25%, #ffffff26 50%, transparent 75%); content: ''; pointer-events: none; transform: translateX(-120%); animation: campaign-sheen 6s ease-in-out infinite; animation-play-state: paused; }
.activity-page.activity-campaign-page .wheel-action small { padding-inline-start: 10px; border-inline-start: 1px solid currentColor; color: inherit; font-size: 12px; font-weight: 500; line-height: 1.5; }
.activity-page.activity-campaign-page .wheel-action:disabled, .activity-page.activity-campaign-page .benefit-action:disabled { opacity: .55; cursor: not-allowed; }
.activity-page.activity-campaign-page .wheel-action:disabled::after, .activity-page.activity-campaign-page .benefit-action:disabled::after { animation: none; }
.activity-page.activity-campaign-page .wheel-action__spinner { width: 16px; height: 16px; border: 2px solid currentColor; border-right-color: transparent; border-radius: 50%; animation: campaign-spin 850ms linear infinite; }
.activity-page.activity-campaign-page .lottery-console { display: grid; min-width: 0; align-content: start; gap: 20px; padding: 0; border: 0; background: transparent; box-shadow: none; }
.activity-page.activity-campaign-page .lottery-console__metrics, .activity-page.activity-campaign-page .lottery-progress-card, .activity-page.activity-campaign-page .lottery-prizes { min-width: 0; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: none; }
.activity-page.activity-campaign-page .lottery-console__heading, .activity-page.activity-campaign-page .lottery-progress-card__topline, .activity-page.activity-campaign-page .lottery-prizes__heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.activity-page.activity-campaign-page .lottery-console__heading > svg { color: var(--campaign-accent); }
.activity-page.activity-campaign-page .lottery-console__heading h2, .activity-page.activity-campaign-page .lottery-progress-card__topline h3, .activity-page.activity-campaign-page .lottery-prizes__heading h3 { color: var(--color-text-primary); font-size: 16px; font-weight: 650; line-height: 1.5; }
.activity-page.activity-campaign-page .lottery-metrics { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 20px; margin-top: 16px; }
.activity-page.activity-campaign-page .summary-row { display: grid; min-width: 0; align-content: start; gap: 6px; }
.activity-page.activity-campaign-page .summary-row dt { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-page.activity-campaign-page .summary-row dd { color: var(--color-text-primary); font-size: 22px; font-weight: 650; line-height: 1.3; font-variant-numeric: tabular-nums; }
.activity-page.activity-campaign-page .summary-row dd small { margin-inline-start: 5px; color: var(--color-text-secondary); font-size: 12px; font-weight: 500; }
.activity-page.activity-campaign-page .summary-row--primary dd { color: var(--campaign-accent); font-size: 40px; line-height: 1.1; }
.activity-page.activity-campaign-page .summary-row--reward { grid-column: 1 / -1; padding-top: 14px; border-top: 1px solid var(--color-border); }
.activity-page.activity-campaign-page .summary-row--reward dd { color: var(--campaign-accent); }
.activity-page.activity-campaign-page .summary-row--limit { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 4px 8px; }
.activity-page.activity-campaign-page .summary-row--limit dd { font-size: 13px; }
.activity-page.activity-campaign-page .lottery-progress-card__topline { flex-wrap: wrap; }
.activity-page.activity-campaign-page .lottery-progress-card__topline > strong { color: var(--campaign-secondary); font-size: 13px; line-height: 1.5; }
.activity-page.activity-campaign-page .progress-track { height: 8px; overflow: hidden; margin-top: 16px; border-radius: 999px; background: var(--color-surface-soft); }
.activity-page.activity-campaign-page .progress-value { display: block; width: 100%; height: 100%; border-radius: inherit; background: var(--campaign-secondary); background: linear-gradient(90deg, var(--campaign-secondary), var(--campaign-accent)); transform-origin: left; transition: transform 200ms ease; }
.activity-page.activity-campaign-page .lottery-progress-card__bottom { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; margin-top: 12px; }
.activity-page.activity-campaign-page .lottery-progress-card__bottom > span { color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.activity-page.activity-campaign-page .lottery-progress-card__bottom > a { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 6px; padding: 8px 12px; border: 1px solid var(--color-border); border-radius: 9px; color: var(--color-text-primary); background: var(--color-surface-soft); font-size: 13px; font-weight: 600; line-height: 1.5; }
.activity-page.activity-campaign-page .lottery-prizes__heading > span { color: var(--color-text-secondary); font-size: 12px; font-variant-numeric: tabular-nums; }
.activity-page.activity-campaign-page .lottery-prizes ul { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 16px; padding: 0; margin-top: 8px; list-style: none; }
.activity-page.activity-campaign-page .prize-chip { display: flex; min-width: 0; align-items: center; gap: 10px; padding: 12px 0; border-bottom: 1px solid var(--color-border-subtle); }
.activity-page.activity-campaign-page .prize-chip__icon { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; border-radius: 10px; color: #ffffff; background: var(--prize-color); }
.activity-page.activity-campaign-page .prize-chip > span:last-child { display: grid; min-width: 0; gap: 2px; }
.activity-page.activity-campaign-page .prize-chip strong { color: var(--color-text-primary); font-size: 14px; font-weight: 650; line-height: 1.5; overflow-wrap: anywhere; }
.activity-page.activity-campaign-page .prize-chip small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-page.activity-campaign-page .benefit-stage { display: grid; min-width: 0; grid-template-columns: minmax(0, 1.1fr) minmax(0, .9fr); margin: 0; overflow: hidden; border: 1px solid var(--campaign-border); border-radius: 18px; background: var(--color-surface); box-shadow: none; }
.activity-page.activity-campaign-page .benefit-content { min-width: 0; align-self: center; padding: 28px; }
.activity-page.activity-campaign-page .benefit-reward-card { display: flex; min-width: 0; align-items: center; gap: 14px; margin-top: 24px; padding: 20px; border: 0; border-radius: 14px; color: var(--campaign-accent); background: var(--campaign-soft); }
.activity-page.activity-campaign-page .benefit-reward-card__icon { display: grid; width: 48px; height: 48px; flex: 0 0 auto; place-items: center; border-radius: 14px; background: var(--color-surface); }
.activity-page.activity-campaign-page .benefit-reward-card > span:last-child { min-width: 0; }
.activity-page.activity-campaign-page .benefit-reward-card small { display: block; color: var(--campaign-accent); font-size: 12px; font-weight: 600; line-height: 1.5; }
.activity-page.activity-campaign-page .benefit-reward-card strong { display: block; margin-top: 5px; color: var(--color-text-primary); font-size: 20px; font-weight: 700; line-height: 1.5; }
.activity-page.activity-campaign-page .benefit-reward-card p { margin-top: 6px; color: var(--color-text-secondary); font-size: 13px; line-height: 1.65; }
.activity-page.activity-campaign-page .benefit-facts { display: grid; gap: 0; margin-top: 12px; }
.activity-page.activity-campaign-page .benefit-facts > div { display: flex; min-width: 0; align-items: flex-start; gap: 10px; padding: 14px 0; border-bottom: 1px solid var(--color-border-subtle); }
.activity-page.activity-campaign-page .benefit-fact__icon { display: grid; width: 28px; height: 28px; flex: 0 0 auto; place-items: center; color: var(--campaign-secondary); }
.activity-page.activity-campaign-page .benefit-fact__icon--success { color: var(--color-success); }
.activity-page.activity-campaign-page .benefit-facts > div > span:last-child { display: grid; min-width: 0; gap: 3px; }
.activity-page.activity-campaign-page .benefit-facts strong { color: var(--color-text-primary); font-size: 13px; font-weight: 600; line-height: 1.6; }
.activity-page.activity-campaign-page .benefit-facts small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.activity-page.activity-campaign-page .benefit-result { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin-top: 18px; padding: 14px 16px; border-radius: 10px; color: var(--color-success); background: var(--color-success-soft); }
.activity-page.activity-campaign-page .benefit-result span { display: inline-flex; align-items: center; gap: 7px; font-size: 13px; line-height: 1.5; }
.activity-page.activity-campaign-page .benefit-result strong { font-size: 22px; font-weight: 700; font-variant-numeric: tabular-nums; }
.activity-page.activity-campaign-page .benefit-action { min-width: min(100%, 200px); margin-top: 20px; }
.activity-page.activity-campaign-page .benefit-visual { position: relative; display: flex; min-width: 0; min-height: 420px; flex-direction: column; align-items: center; justify-content: center; gap: 24px; padding: 32px; overflow: hidden; border: 0; background: var(--campaign-secondary-soft); background: radial-gradient(ellipse at 45% 35%, var(--campaign-warm), transparent 70%), var(--campaign-secondary-soft); }
.activity-page.activity-campaign-page .benefit-visual__ring { position: absolute; width: min(80%, 380px); aspect-ratio: 1; border: 1px dashed var(--campaign-border); border-radius: 50%; transform: rotate(-20deg); }
.activity-page.activity-campaign-page .benefit-image { position: relative; z-index: 1; display: block; width: min(100%, 280px); height: auto; aspect-ratio: 1; max-height: none; object-fit: cover; border-radius: 28px; box-shadow: var(--shadow-md); transform: rotate(-5deg); filter: saturate(1.05); animation: campaign-float 7s ease-in-out infinite; animation-play-state: paused; }
:global(html.dark .activity-page .benefit-image) { filter: brightness(.8) saturate(1.05); }
.activity-page.activity-campaign-page .benefit-visual__note { position: relative; z-index: 1; display: inline-flex; max-width: 30ch; align-items: flex-start; justify-content: center; gap: 8px; padding: 10px 14px; border: 1px solid var(--glass-border); border-radius: 10px; color: var(--campaign-secondary); background: var(--glass-bg-strong); font-size: 12px; font-weight: 600; line-height: 1.6; }
.activity-page.activity-campaign-page .benefit-visual__note svg { margin-top: 2px; }
.activity-page.activity-campaign-page .benefit-visual__spark { position: absolute; color: var(--campaign-secondary); }
.activity-page.activity-campaign-page .benefit-visual__spark--one { top: 12%; right: 12%; transform: rotate(12deg); }
.activity-page.activity-campaign-page .benefit-visual__spark--two { bottom: 20%; left: 10%; color: var(--campaign-accent); }
.activity-page.activity-campaign-page .reward-history { min-width: 0; overflow: hidden; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: none; }
.activity-page.activity-campaign-page .reward-history__header { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 16px; padding: 18px 20px; border-bottom: 1px solid var(--color-border); }
.activity-page.activity-campaign-page .reward-history__header h2 { color: var(--color-text-primary); font-size: 16px; font-weight: 650; line-height: 1.5; }
.activity-page.activity-campaign-page .reward-history__header p { margin-top: 4px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.activity-page.activity-campaign-page .refresh-button { display: grid; width: 36px; height: 36px; flex: 0 0 auto; place-items: center; border: 1px solid var(--color-border); border-radius: 9px; color: var(--color-text-secondary); background: var(--color-surface); }
.activity-page.activity-campaign-page .reward-history__list { display: grid; }
.activity-page.activity-campaign-page .reward-row { display: grid; min-width: 0; grid-template-columns: 36px minmax(0, 1fr) auto; align-items: center; gap: 12px; padding: 16px 20px; }
.activity-page.activity-campaign-page .reward-row + .reward-row { border-top: 1px solid var(--color-border-subtle); }
.activity-page.activity-campaign-page .reward-row__icon { display: grid; width: 36px; height: 36px; place-items: center; border-radius: 10px; color: var(--campaign-accent); background: var(--campaign-soft); }
.activity-page.activity-campaign-page .reward-row__copy { display: grid; min-width: 0; gap: 4px; }
.activity-page.activity-campaign-page .reward-row__copy strong { font-size: 14px; font-weight: 600; line-height: 1.5; }
.activity-page.activity-campaign-page .reward-row__copy small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.activity-page.activity-campaign-page .reward-row__amount { max-width: 24ch; color: var(--campaign-accent); font-size: 16px; font-weight: 650; line-height: 1.5; text-align: end; font-variant-numeric: tabular-nums; }
.activity-page.activity-campaign-page .reward-history__empty { display: flex; min-height: 150px; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 24px; color: var(--color-text-secondary); text-align: center; }
.activity-page.activity-campaign-page .reward-history__empty > svg { color: var(--campaign-accent); }
.activity-page.activity-campaign-page .reward-history__empty strong { color: var(--color-text-primary); font-size: 14px; font-weight: 500; }
.activity-page.activity-campaign-page .reward-history__empty small { font-size: 12px; line-height: 1.6; }
.activity-page.activity-campaign-page.activity-motion-active .wheel-action::after, .activity-page.activity-campaign-page.activity-motion-active .benefit-action::after, .activity-page.activity-campaign-page.activity-motion-active .benefit-image { animation-play-state: running; }
@keyframes campaign-light-chase {
  0%, 50%, 100% { opacity: .25; transform: scale(.85); }
  12%, 22% { opacity: 1; transform: scale(1.55); }
}
@keyframes campaign-sheen {
  0%, 60% { transform: translateX(-120%); }
  90%, 100% { transform: translateX(120%); }
}
@keyframes campaign-float {
  0%, 100% { transform: translateY(0) rotate(-5deg); }
  50% { transform: translateY(-8px) rotate(-3deg); }
}
@keyframes campaign-spin {
  to { transform: rotate(360deg); }
}
@media (min-width: 1900px) {
.activity-page.activity-campaign-page .wheel-panel { display: grid; grid-template-columns: minmax(0, .65fr) minmax(0, 1fr); align-items: center; gap: 16px 24px; }
.activity-page.activity-campaign-page .wheel-panel > .activity-section-heading { grid-column: 1; flex-direction: column; }
.activity-page.activity-campaign-page .wheel-panel > .campaign-period { grid-column: 1; }
.activity-page.activity-campaign-page .wheel-stage { grid-column: 2; grid-row: 1 / 3; padding-block: 16px; }
}
@media (max-width: 1200px) {
.activity-page.activity-campaign-page .lottery-stage { grid-template-columns: minmax(0, 1fr); }
.activity-page.activity-campaign-page .lottery-console { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }
.activity-page.activity-campaign-page .lottery-prizes { grid-column: 1 / -1; }
.activity-page.activity-campaign-page .lottery-prizes ul { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.activity-page.activity-campaign-page .benefit-stage { grid-template-columns: minmax(0, 1.25fr) minmax(0, .75fr); }
.activity-page.activity-campaign-page .benefit-visual { padding: 24px; }
}
@media (max-width: 900px) {
.activity-page.activity-campaign-page .activity-hero { grid-template-columns: minmax(0, 1fr) 140px; padding: 20px; }
.activity-page.activity-campaign-page .activity-hero__highlights { gap: 12px 20px; }
.activity-page.activity-campaign-page .activity-tabs { align-items: flex-start; flex-direction: column; gap: 10px; }
.activity-page.activity-campaign-page .activity-tabs__hint { max-width: none; flex: auto; text-align: start; }
.activity-page.activity-campaign-page .benefit-stage { grid-template-columns: minmax(0, 1fr); }
.activity-page.activity-campaign-page .benefit-visual { min-height: 300px; padding: 28px; }
.activity-page.activity-campaign-page .benefit-image { width: 180px; }
.activity-page.activity-campaign-page .benefit-visual__ring { width: 260px; }
}
@media (max-width: 640px) {
.activity-page.activity-campaign-page .activity-shell { gap: 16px; }
.activity-page.activity-campaign-page .activity-hero { grid-template-columns: minmax(0, 1fr); gap: 16px; padding: 20px 16px; }
.activity-page.activity-campaign-page .activity-hero h1 { font-size: 24px; }
.activity-page.activity-campaign-page .activity-hero__visual { flex-direction: row; justify-content: flex-start; gap: 12px; }
.activity-page.activity-campaign-page .activity-hero__gift { width: 48px; height: 48px; border-radius: 12px; transform: rotate(5deg); }
.activity-page.activity-campaign-page .activity-hero__note { text-align: start; }
.activity-page.activity-campaign-page .activity-hero__highlights { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; margin-top: 16px; }
.activity-page.activity-campaign-page .activity-highlight > span { display: flex; flex-wrap: wrap; align-items: baseline; gap: 3px 8px; }
.activity-page.activity-campaign-page .activity-switcher { width: 100%; gap: 8px; }
.activity-page.activity-campaign-page .activity-switch { min-width: 0; flex: 1 1 140px; gap: 8px; padding: 12px; }
.activity-page.activity-campaign-page .activity-switch__icon { width: 30px; height: 30px; }
.activity-page.activity-campaign-page .activity-switch__copy strong { font-size: 13px; }
.activity-page.activity-campaign-page .wheel-panel { padding: 20px 16px; }
.activity-page.activity-campaign-page .activity-section-heading { flex-wrap: wrap; }
.activity-page.activity-campaign-page .activity-section-heading h2 { font-size: 18px; }
.activity-page.activity-campaign-page .wheel-stage { gap: 20px; padding: 24px 0 0; }
.activity-page.activity-campaign-page .wheel-frame { width: min(100%, 360px); }
.activity-page.activity-campaign-page .wheel-disc { inset: 18px; }
.activity-page.activity-campaign-page .wheel-prize-text { max-width: 60px; font-size: 14px; }
.activity-page.activity-campaign-page .wheel-prize-label--dense .wheel-prize-text { max-width: 44px; font-size: 12px; }
.activity-page.activity-campaign-page .wheel-center { width: 64px; height: 64px; }
.activity-page.activity-campaign-page .wheel-center small { font-size: 10px; }
.activity-page.activity-campaign-page .wheel-lights i { top: 6px; width: 5px; height: 5px; margin-left: -2.5px; }
.activity-page.activity-campaign-page .wheel-action { width: 100%; padding-inline: 14px; }
.activity-page.activity-campaign-page .lottery-console { grid-template-columns: minmax(0, 1fr); gap: 16px; }
.activity-page.activity-campaign-page .lottery-console__metrics, .activity-page.activity-campaign-page .lottery-progress-card, .activity-page.activity-campaign-page .lottery-prizes { padding: 18px 16px; }
.activity-page.activity-campaign-page .lottery-prizes { grid-column: auto; }
.activity-page.activity-campaign-page .lottery-prizes ul { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.activity-page.activity-campaign-page .benefit-content { padding: 20px 16px; }
.activity-page.activity-campaign-page .benefit-reward-card { gap: 10px; padding: 16px 12px; }
.activity-page.activity-campaign-page .benefit-reward-card__icon { width: 40px; height: 40px; }
.activity-page.activity-campaign-page .benefit-reward-card strong { font-size: 18px; }
.activity-page.activity-campaign-page .benefit-action { width: 100%; }
.activity-page.activity-campaign-page .reward-history__header { padding: 16px; }
.activity-page.activity-campaign-page .reward-row { grid-template-columns: 32px minmax(0, 1fr); gap: 8px 10px; padding: 16px; }
.activity-page.activity-campaign-page .reward-row__icon { width: 32px; height: 32px; }
.activity-page.activity-campaign-page .reward-row__amount { grid-column: 2; text-align: start; }
.activity-page.activity-campaign-page .refresh-button { width: 44px; height: 44px; }
}
@media (pointer: coarse) {
.activity-page.activity-campaign-page :is(.activity-switch, .refresh-button, .campaign-secondary-button, .lottery-progress-card__bottom > a) { min-height: 44px; }
}
@media (hover: hover) and (pointer: fine) {
.activity-page.activity-campaign-page .activity-switch:hover:not([aria-disabled="true"]) { border-color: var(--campaign-border); transform: translateY(-1px); }
.activity-page.activity-campaign-page :is(.wheel-action, .benefit-action):hover:not(:disabled) { transform: translateY(-1px); }
.activity-page.activity-campaign-page :is(.refresh-button, .campaign-secondary-button):hover { color: var(--color-primary); background: var(--color-primary-soft); }
}
@media (prefers-reduced-motion: reduce) {
.activity-page.activity-campaign-page *, .activity-page.activity-campaign-page *::before, .activity-page.activity-campaign-page *::after { animation: none !important; transition: none !important; }
.activity-page.activity-campaign-page :is(.activity-switch, .wheel-action, .benefit-action):hover { transform: none; }
}
@media (forced-colors: active) {
.activity-page.activity-campaign-page .activity-hero, .activity-page.activity-campaign-page .wheel-panel, .activity-page.activity-campaign-page .benefit-stage { border-color: CanvasText; }
.activity-page.activity-campaign-page .activity-switch.is-selected { border-color: Highlight; outline: 1px solid Highlight; outline-offset: -1px; }
.activity-page.activity-campaign-page :is(.wheel-action, .benefit-action, .wheel-center, .prize-chip__icon) { border: 1px solid ButtonText; }
.activity-page.activity-campaign-page .wheel-disc { forced-color-adjust: none; }
.activity-page.activity-campaign-page .wheel-prize-text { forced-color-adjust: none; color: #ffffff; }
.activity-page.activity-campaign-page .wheel-lights { display: none; }
.activity-page.activity-campaign-page .progress-value { background: Highlight; }
}
</style>
