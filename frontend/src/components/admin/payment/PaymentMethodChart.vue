<template>
  <div ref="chartRoot" class="payment-method-chart card min-w-0 p-4" :data-animate="animateBars" :data-paused="!isVisible || !isDocumentVisible">
    <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">
      {{ t('payment.admin.paymentDistribution') }}
    </h3>
    <div
      v-if="!methods?.length"
      class="flex h-32 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
    >
      {{ t('payment.admin.noData') }}
    </div>
    <div v-else class="space-y-3">
      <div v-for="method in methods" :key="method.type" class="payment-method-row space-y-2" :style="{ color: colorMap[method.type] || 'var(--chart-series-10, var(--color-text-muted))' }">
        <div class="flex items-start justify-between gap-3">
          <div class="flex min-w-0 items-center gap-2">
            <span class="payment-method-marker inline-block h-3 w-3 shrink-0 rounded-full" aria-hidden="true"></span>
            <span class="min-w-0 break-words text-sm text-gray-700 dark:text-gray-300">
              {{ t('payment.methods.' + method.type, method.type) }}
            </span>
          </div>
          <div class="shrink-0 space-y-1 text-right tabular-nums">
            <span v-for="[currency, amount] in sortedAmounts(method.amount)" :key="currency" class="block text-sm font-medium text-gray-900 dark:text-white">
              {{ formatMoney(currency, amount) }}
            </span>
            <span class="ml-2 text-xs text-gray-500 dark:text-gray-400">
              ({{ method.count }})
            </span>
          </div>
        </div>
        <div v-for="[currency, amount] in sortedAmounts(method.amount)" :key="currency" class="flex items-center gap-2">
          <span class="w-10 shrink-0 text-xs text-gray-500 dark:text-gray-400">{{ currency }}</span>
          <div class="payment-method-track h-2.5 min-w-0 flex-1 overflow-hidden rounded-full" aria-hidden="true">
            <div
              class="payment-method-bar h-full rounded-full"
              :style="{ width: barWidth(currency, amount) + '%' }"
            ></div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'
import type { CurrencyAmounts, PaymentMethodStats } from '@/types/payment'

const { t } = useI18n()

const props = defineProps<{
  methods: PaymentMethodStats[]
}>()

const colorMap: Record<string, string> = {
  alipay: 'var(--chart-series-5, var(--color-info))',
  wxpay: 'var(--chart-series-1, var(--color-primary))',
  alipay_direct: 'var(--chart-series-5, var(--color-info))',
  wxpay_direct: 'var(--chart-series-3, var(--color-success))',
  stripe: 'var(--chart-series-2, var(--color-accent))',
}

const chartRoot = ref<HTMLElement | null>(null)
const prefersReducedMotion = usePrefersReducedMotion()
const mounted = ref(false)
const isVisible = ref(false)
const isDocumentVisible = ref(true)
const animateBars = computed(() => mounted.value && !prefersReducedMotion.value)
let observer: IntersectionObserver | undefined
const updateVisibility = () => { isDocumentVisible.value = !document.hidden }

onMounted(() => {
  updateVisibility()
  if (typeof IntersectionObserver === 'function' && chartRoot.value) {
    observer = new IntersectionObserver(entries => {
      isVisible.value = entries.some(entry => entry.isIntersecting)
    })
    observer.observe(chartRoot.value)
  } else {
    isVisible.value = true
  }
  mounted.value = true
  document.addEventListener('visibilitychange', updateVisibility)
})

onUnmounted(() => {
  observer?.disconnect()
  document.removeEventListener('visibilitychange', updateVisibility)
})

const maxAmounts = computed<CurrencyAmounts>(() => {
  return props.methods.reduce<CurrencyAmounts>((maximums, method) => {
    for (const [currency, amount] of Object.entries(method.amount)) {
      maximums[currency] = Math.max(maximums[currency] || 0, amount)
    }
    return maximums
  }, {})
})

function sortedAmounts(amounts: CurrencyAmounts): [string, number][] {
  return Object.entries(amounts).sort(([left], [right]) => left.localeCompare(right))
}

function barWidth(currency: string, amount: number): number {
  return Math.min((amount / (maxAmounts.value[currency] || 1)) * 100, 100)
}

function formatMoney(currency: string, amount: number): string {
  return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(amount)
}
</script>

<style scoped>
.payment-method-marker,
.payment-method-bar {
  background-color: currentColor;
  background-image: linear-gradient(180deg, var(--glass-highlight), transparent 58%);
  box-shadow: inset 0 1px 0 var(--glass-highlight), inset 0 -1px 0 var(--color-border-subtle);
}

.payment-method-track {
  background: var(--color-surface-soft);
  box-shadow: inset 0 1px 2px var(--color-border-subtle);
}

.payment-method-bar {
  position: relative;
  transform-origin: left center;
}

@supports (color: color-mix(in srgb, currentColor, transparent)) {
  .payment-method-bar {
    background-image:
      linear-gradient(180deg, var(--glass-highlight), transparent 38%),
      linear-gradient(90deg,
        color-mix(in srgb, currentColor 54%, var(--color-surface)),
        color-mix(in srgb, currentColor 82%, var(--color-surface)) 68%,
        currentColor);
  }
}

.payment-method-bar::after {
  position: absolute;
  inset: 0;
  border: 1px solid currentColor;
  border-radius: inherit;
  content: '';
  opacity: 0.35;
  transition: opacity 180ms var(--ease-standard);
}

.payment-method-chart[data-animate='true'] .payment-method-bar {
  animation: payment-bar-enter 520ms var(--ease-enter) both;
}

.payment-method-chart[data-paused='true'] .payment-method-bar {
  animation-play-state: paused;
}

@keyframes payment-bar-enter {
  from { transform: scaleX(0); }
  to { transform: scaleX(1); }
}

@media (hover: hover) and (pointer: fine) {
  .payment-method-row:hover .payment-method-bar::after { opacity: 0.7; }
}

@media (prefers-reduced-motion: reduce) {
  .payment-method-chart[data-animate='true'] .payment-method-bar { animation: none; }
  .payment-method-bar::after { transition: none; }
}

@media (forced-colors: active) {
  .payment-method-track { border: 1px solid CanvasText; }
  .payment-method-marker,
  .payment-method-bar { background: CanvasText; }
}
</style>
