<template>
  <div
    ref="root"
    class="plaza-discount"
    :class="{ 'plaza-discount--compact': compact, 'plaza-discount--running': animationRunning }"
    :data-discount-ratio="offer.ratio"
    :data-discount-starting-at="offer.isStartingAt"
    :data-discount-partial="offer.isPartial ?? false"
    :title="hint ?? t(offer.isPartial ? 'modelPlaza.promotion.partialComparisonHint' : 'modelPlaza.promotion.comparisonHint')"
  >
    <div v-if="!compact" class="plaza-discount__intro">
      <span class="plaza-discount__icon" aria-hidden="true"><Icon name="sparkles" size="lg" /></span>
      <div>
        <p class="plaza-discount__heading">{{ t('modelPlaza.promotion.title') }}</p>
        <p class="plaza-discount__scope">{{ t('modelPlaza.promotion.scope') }}</p>
      </div>
    </div>
    <div class="plaza-discount__benefit">
      <span class="plaza-discount__price">
        <span class="plaza-discount__prefix">{{ t(offer.isPartial
          ? 'modelPlaza.promotion.comparableStartingAt'
          : offer.isStartingAt ? 'modelPlaza.promotion.startingAt' : 'modelPlaza.promotion.official') }}</span>
        <strong class="plaza-discount__number">{{ discountNumber }}</strong>
        <span class="plaza-discount__unit">{{ t('modelPlaza.promotion.discountUnit') }}</span>
      </span>
      <span class="plaza-discount__saving">{{ t(offer.isStartingAt ? 'modelPlaza.promotion.saveUpTo' : 'modelPlaza.promotion.save', { percent: savingsNumber }) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  offer: { ratio: number; isStartingAt: boolean; isPartial?: boolean }
  compact?: boolean
  hint?: string
}>(), { compact: false })

const { t, locale } = useI18n()
const root = ref<HTMLElement | null>(null)
const visible = ref(false)
const documentVisible = ref(true)
const motionAllowed = ref(false)
let observer: IntersectionObserver | null = null
let motionQuery: MediaQueryList | null = null

// Round toward a higher price / lower saving so display precision never exaggerates an offer.
const discountNumber = computed(() => {
  const scale = locale.value.startsWith('zh') ? 10 : 100
  return String(Math.ceil((props.offer.ratio * scale - 1e-9) * 100) / 100)
})
const savingsNumber = computed(() =>
  String(Math.floor(((1 - props.offer.ratio) * 100 + 1e-9) * 100) / 100)
)
const animationRunning = computed(() =>
  !props.compact && motionAllowed.value && visible.value && documentVisible.value
)

function updateDocumentVisibility(): void {
  documentVisible.value = document.visibilityState !== 'hidden'
}

function updateMotionPreference(): void {
  motionAllowed.value = motionQuery?.matches === false
}

onMounted(() => {
  // Table row badges stay static; summary accents only animate while visible.
  if (props.compact) return
  updateDocumentVisibility()
  document.addEventListener('visibilitychange', updateDocumentVisibility)
  if (typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    updateMotionPreference()
    if (motionQuery.addEventListener) motionQuery.addEventListener('change', updateMotionPreference)
    else motionQuery.addListener(updateMotionPreference)
  }
  if (typeof IntersectionObserver !== 'undefined' && root.value) {
    observer = new IntersectionObserver(([entry]) => { visible.value = entry?.isIntersecting ?? false })
    observer.observe(root.value)
  } else {
    visible.value = true
  }
})

onUnmounted(() => {
  observer?.disconnect()
  if (props.compact) return
  document.removeEventListener('visibilitychange', updateDocumentVisibility)
  if (motionQuery?.removeEventListener) motionQuery.removeEventListener('change', updateMotionPreference)
  else motionQuery?.removeListener(updateMotionPreference)
})
</script>

<style scoped>
.plaza-discount {
  position: relative;
  isolation: isolate;
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 28px;
  overflow: hidden;
  padding: 16px 20px;
  border-bottom: 1px solid var(--mr-promo-border);
  background: var(--mr-promo-surface);
  background: linear-gradient(110deg, var(--mr-promo-soft), var(--mr-promo-surface) 55%, var(--mr-promo-soft));
  box-shadow: inset 0 1px 0 var(--glass-highlight);
  color: var(--mr-promo-ink);
}

.plaza-discount:not(.plaza-discount--compact)::before {
  position: absolute;
  inset: 12px auto 12px 0;
  width: 3px;
  border-radius: 0 3px 3px 0;
  background: var(--mr-promo-number);
  content: '';
  pointer-events: none;
}

.plaza-discount:not(.plaza-discount--compact)::after {
  position: absolute;
  z-index: -1;
  inset: 0;
  background: linear-gradient(105deg, transparent 24%, var(--mr-promo-sheen) 44%, var(--mr-promo-highlight) 50%, var(--mr-promo-sheen) 56%, transparent 76%);
  content: '';
  pointer-events: none;
  opacity: 0;
  animation: plaza-offer-sheen 4.8s ease-in-out infinite;
  animation-play-state: paused;
}

.plaza-discount.plaza-discount--running::after {
  animation-play-state: running;
}

.plaza-discount__intro {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 12px;
}

.plaza-discount__icon {
  display: grid;
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--mr-promo-border);
  border-radius: 12px;
  background: var(--mr-promo-surface);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

.plaza-discount__heading {
  color: var(--mr-promo-ink);
  font-size: 15px;
  font-weight: 650;
  line-height: 1.5;
}

.plaza-discount__scope {
  margin-top: 3px;
  color: var(--mr-promo-ink);
  font-size: 12px;
  line-height: 1.6;
}

.plaza-discount__benefit {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
}

.plaza-discount__price {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  white-space: nowrap;
}

.plaza-discount__prefix,
.plaza-discount__unit {
  font-size: 13px;
  font-weight: 550;
}

.plaza-discount__number {
  display: inline-block;
  color: var(--mr-promo-number);
  font-size: 34px;
  font-weight: 750;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.plaza-discount:not(.plaza-discount--compact) .plaza-discount__number {
  transform-origin: center bottom;
  animation: plaza-offer-emphasis 4.8s ease-in-out infinite;
  animation-play-state: paused;
}

.plaza-discount.plaza-discount--running .plaza-discount__number {
  animation-play-state: running;
}

.plaza-discount__saving {
  padding: 6px 10px;
  border-radius: 8px;
  background: var(--mr-promo-badge);
  color: var(--mr-promo-on-badge);
  font-size: 15px;
  font-weight: 650;
  line-height: 1.5;
  white-space: nowrap;
}

.plaza-discount--compact {
  display: inline-flex;
  max-width: 100%;
  margin-top: 8px;
  padding: 5px 7px;
  border: 1px solid var(--mr-promo-border);
  border-radius: 8px;
  background: var(--mr-promo-soft);
  box-shadow: none;
}

.plaza-discount--compact .plaza-discount__benefit { gap: 2px 8px; }
.plaza-discount--compact .plaza-discount__price { gap: 3px; }
.plaza-discount--compact :is(.plaza-discount__prefix, .plaza-discount__unit, .plaza-discount__saving) { font-size: 12px; }
.plaza-discount--compact .plaza-discount__number { font-size: 17px; font-weight: 700; }
.plaza-discount--compact .plaza-discount__saving { padding: 0; border-radius: 0; background: transparent; color: inherit; }

@keyframes plaza-offer-sheen {
  0% { transform: translateX(-100%); opacity: 0; }
  12% { opacity: 0.9; }
  68% { transform: translateX(100%); opacity: 0.9; }
  78%, 100% { transform: translateX(100%); opacity: 0; }
}

@keyframes plaza-offer-emphasis {
  0%, 25%, 75%, 100% { transform: translateY(0) scale(1); }
  45% { transform: translateY(-1px) scale(1.035); }
}

@media (max-width: 639px) {
  .plaza-discount:not(.plaza-discount--compact) { gap: 12px 16px; padding: 16px; }
  .plaza-discount__intro { width: 100%; }
  .plaza-discount__number { font-size: 30px; }
  .plaza-discount:not(.plaza-discount--compact) .plaza-discount__benefit { flex: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .plaza-discount::after,
  .plaza-discount .plaza-discount__number { animation: none !important; }
}

@media (forced-colors: active) {
  .plaza-discount { border-color: CanvasText; background: Canvas; color: CanvasText; box-shadow: none; }
  .plaza-discount::before,
  .plaza-discount::after { display: none; }
  .plaza-discount :is(.plaza-discount__heading, .plaza-discount__scope, .plaza-discount__number) { color: CanvasText; }
  .plaza-discount:not(.plaza-discount--compact) .plaza-discount__number { animation: none; }
  .plaza-discount__saving { border: 1px solid CanvasText; background: Canvas; color: CanvasText; }
  .plaza-discount--compact .plaza-discount__saving { border: 0; }
}
</style>
