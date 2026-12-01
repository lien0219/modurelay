<template>
  <AppLayout>
    <div class="console-data-page crypto-recharge">
      <header class="console-data-heading">
        <h1 class="console-data-title">{{ t('cryptoRecharge.title') }}</h1>
        <div class="console-data-actions">
          <RouterLink to="/orders?type=chain" class="btn btn-secondary">
            <Icon name="clock" size="md" aria-hidden="true" />{{ t('nav.myOrders') }}
          </RouterLink>
        </div>
      </header>

      <section v-if="selectedOrder" ref="orderPanel" class="card crypto-panel crypto-order" aria-labelledby="crypto-order-title">
        <header class="crypto-panel-heading">
          <h2 id="crypto-order-title" class="crypto-section-title" tabindex="-1">{{ t('cryptoRecharge.orderDetails') }}</h2>
          <button class="btn btn-secondary" type="button" @click="closeOrder">{{ t('cryptoRecharge.closeDetails') }}</button>
        </header>
        <ChainRechargeOrderDetails :order="selectedOrder" :now="now" :lookup-failed="ordersError" />
      </section>

      <form v-if="checkoutOpen" class="crypto-grid" @submit.prevent="placeOrder">
        <section class="card crypto-panel" aria-labelledby="crypto-amount-title">
          <header class="crypto-panel-heading">
            <h2 id="crypto-amount-title" class="crypto-section-title">{{ t('cryptoRecharge.chooseAmount') }}</h2>
            <span class="badge badge-gray">CNY</span>
          </header>
          <div class="crypto-presets" role="group" aria-labelledby="crypto-amount-title">
            <button
              v-for="preset in presets" :key="preset" type="button" class="crypto-option"
              :aria-pressed="numericAmount === preset" :disabled="submitting || !!retryRequest"
              @click="amount = String(preset)"
            >
              <span>{{ preset.toLocaleString(locale) }}</span>
              <Icon v-if="numericAmount === preset" name="check" size="sm" aria-hidden="true" class="crypto-selected" />
            </button>
          </div>
          <div class="crypto-custom console-data-field">
            <label class="input-label" for="crypto-recharge-amount">{{ t('cryptoRecharge.customAmount') }}</label>
            <div class="crypto-input-wrap">
              <span aria-hidden="true">$</span>
              <input
                id="crypto-recharge-amount" ref="amountInput" v-model.trim="amount" class="input" type="text" inputmode="decimal"
                autocomplete="off" maxlength="8" aria-describedby="crypto-amount-note" :aria-invalid="!!amount && !normalizedAmount"
                :disabled="submitting || !!retryRequest"
              />
            </div>
            <p id="crypto-amount-note" class="crypto-note">{{ t('cryptoRecharge.amountHint') }}</p>
          </div>

          <div class="crypto-network" aria-labelledby="crypto-network-title">
            <h3 id="crypto-network-title" class="crypto-section-title">{{ t('cryptoRecharge.chooseNetwork') }}</h3>
            <div class="crypto-network-options" role="radiogroup"
              aria-labelledby="crypto-network-title" aria-describedby="crypto-network-hint"
            >
              <label v-for="option in networkOptions" :key="option.value" class="crypto-network-option"
                :class="{ 'is-selected': network === option.value, 'is-disabled': networkSelectionLocked }"
              >
                <span class="crypto-network-icon" aria-hidden="true"><Icon name="link" size="sm" /></span>
                <span class="crypto-network-copy">
                  <span class="crypto-network-name">{{ option.label }}</span>
                  <span class="crypto-note">USDT</span>
                </span>
                <input v-model="network" type="radio" name="crypto-recharge-network" class="crypto-network-radio"
                  :value="option.value" :disabled="networkSelectionLocked" />
              </label>
            </div>
            <p id="crypto-network-hint" class="crypto-note">{{ t('cryptoRecharge.networkHint') }}</p>
            <p v-if="availability?.minimum_usdt" class="crypto-note">
              {{ t('cryptoRecharge.minDeposit', { amount: availability.minimum_usdt }) }}
            </p>
          </div>
        </section>

        <section class="card crypto-panel crypto-summary" aria-labelledby="crypto-summary-title">
          <header class="crypto-panel-heading">
            <h2 id="crypto-summary-title" class="crypto-section-title">{{ t('cryptoRecharge.summary') }}</h2>
            <span v-if="quoteLoading || rateText" class="badge badge-gray" role="status">
              {{ quoteLoading ? t('cryptoRecharge.updating') : t('cryptoRecharge.autoRefresh') }}
            </span>
          </header>
          <dl class="crypto-breakdown">
            <div class="crypto-detail-row"><dt>{{ t('cryptoRecharge.orderAmount') }}</dt><dd>{{ numericAmount === null ? '—' : cny(numericAmount) }}</dd></div>
            <div v-if="activeQuote && activeQuote.payable_cny !== activeQuote.amount_cny" class="crypto-detail-row">
              <dt>{{ t('cryptoRecharge.payableCNY') }}</dt><dd>{{ cny(Number(activeQuote.payable_cny)) }}</dd>
            </div>
            <div v-if="provider" class="crypto-detail-row"><dt>{{ t('cryptoRecharge.collection') }}</dt><dd>{{ collectionName(provider) }}</dd></div>
            <div class="crypto-detail-row"><dt>{{ t('cryptoRecharge.chooseNetwork') }}</dt><dd>{{ selectedNetworkAvailable ? chainNetworkLabel(network) : '—' }}</dd></div>
            <div class="crypto-detail-row"><dt>{{ t('cryptoRecharge.exchangeRate') }}</dt><dd>{{ rateText || '—' }}</dd></div>
            <div class="crypto-payable">
              <dt>{{ t(activeQuote?.estimated ? 'cryptoRecharge.estimatedPayAmount' : 'cryptoRecharge.payAmount') }}</dt>
              <dd>{{ quoteLoadValue }} <small>USDT</small></dd>
            </div>
            <div class="crypto-detail-row crypto-credit">
              <dt>{{ t('cryptoRecharge.credit') }}</dt><dd>{{ activeQuote ? usd(activeQuote.credit) : '—' }}</dd>
            </div>
          </dl>
          <p v-if="notice" class="crypto-notice" role="status">{{ notice }}</p>
          <button v-if="activeOrder && selectedID !== activeOrder.id" ref="openOrderButton" type="button" class="btn btn-secondary crypto-submit" @click="showOrder(activeOrder.id)">
            {{ t('cryptoRecharge.refreshOrder') }}
          </button>
          <button type="submit" class="btn btn-primary crypto-submit" :disabled="submitting || (!retryRequest && !canCreate)" :aria-busy="submitting">
            <span>{{ t(submitting ? 'cryptoRecharge.submitting' : retryRequest ? 'cryptoRecharge.retryOrder' : 'cryptoRecharge.create') }}</span>
            <Icon name="arrowRight" size="sm" aria-hidden="true" />
          </button>
          <p class="crypto-note">{{ t(activeQuote?.estimated ? 'cryptoRecharge.estimatedHint' : 'cryptoRecharge.orderHint') }}</p>
          <div class="crypto-summary-foot">
            <div class="crypto-current">
              <dl class="crypto-detail-row"><dt>{{ t('cryptoRecharge.currentBalance') }}</dt><dd>{{ balanceText }}</dd></dl>
              <p class="crypto-note">{{ t('cryptoRecharge.balanceHint') }}</p>
            </div>
            <p v-if="sourceTime" class="crypto-note">{{ t('cryptoRecharge.priceSource', { source: activeQuote?.source || availability?.source, time: formatDateTime(sourceTime) }) }}</p>
            <details class="crypto-rate-note">
              <summary>{{ t('cryptoRecharge.priceDetails') }}</summary>
              <p class="crypto-note">{{ t('cryptoRecharge.priceExplanation') }}</p>
            </details>
          </div>
        </section>
      </form>

      <section v-else class="card crypto-panel crypto-checkout-state" aria-labelledby="crypto-checkout-state-title">
        <span class="crypto-checkout-state-icon" aria-hidden="true"><Icon name="infoCircle" size="lg" /></span>
        <div role="status">
          <h2 id="crypto-checkout-state-title" ref="checkoutStateTitle" tabindex="-1" class="crypto-section-title">{{ checkoutStatusTitle }}</h2>
          <p v-if="!availabilityLoading" class="crypto-checkout-state-note">{{ t('cryptoRecharge.checkoutHistoryHint') }}</p>
        </div>
        <button v-if="activeOrder && selectedID !== activeOrder.id" ref="openOrderButton" type="button" class="btn btn-secondary" @click="showOrder(activeOrder.id)">
          {{ t('cryptoRecharge.refreshOrder') }}
        </button>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import ChainRechargeOrderDetails from '@/components/payment/ChainRechargeOrderDetails.vue'
import { chainNetworkLabel, chainNetworkOptions, chainOrderStatus, formatChainMoney } from '@/components/payment/chainRechargeDisplay'
import '@/styles/console-data-pages.css'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import {
  cryptoRechargeAPI,
  type ChainNetwork,
  type CryptoRechargeAvailability,
  type CryptoRechargeOrder,
  type CryptoRechargeProvider,
  type CryptoRechargeQuote,
} from '@/api/cryptoRecharge'

const { t, locale, te } = useI18n()
const auth = useAuthStore()
const presets = [10, 20, 50, 100, 200, 500, 1000, 2000, 5000]
const amount = ref('50')
const network = ref<ChainNetwork>('trc20')
const now = ref(Date.now())
const availability = ref<CryptoRechargeAvailability | null>(null)
const availabilityLoading = ref(true)
const quote = ref<CryptoRechargeQuote | null>(null)
const quoteLoading = ref(true)
const quoteRevision = ref(0)
const quoteError = ref('')
const orderError = ref('')
const orders = ref<CryptoRechargeOrder[]>([])
const ordersLoading = ref(false)
const ordersError = ref(false)
const submitting = ref(false)
const selectedID = ref<string | null>(null)
const orderPanel = ref<HTMLElement | null>(null)
const checkoutStateTitle = ref<HTMLElement | null>(null)
const openOrderButton = ref<HTMLButtonElement | null>(null)
const amountInput = ref<HTMLInputElement | null>(null)
const balanceRefreshed = new Set<string>()
let balanceRefreshing = false
const lifespan = new AbortController()
let refreshTimer: ReturnType<typeof setInterval> | undefined
let clockTimer: ReturnType<typeof setInterval> | undefined
let checkingAvailability = false
let orderReadVersion = 0

type OrderRequest = { amount: string; quoteID: string; key: string; network: ChainNetwork }
const retryRequest = ref<OrderRequest | null>(null)

const networkOptions = computed(() => {
  // Older accepting backends may omit networks and only support TRC20.
  const allowed = availability.value?.networks ?? (availability.value?.accepting_orders ? ['trc20'] : [])
  return chainNetworkOptions.filter(option => allowed.includes(option.value))
})
const selectedNetworkAvailable = computed(() => networkOptions.value.some(option => option.value === network.value))
const checkoutOpen = computed(() => availability.value?.accepting_orders === true && networkOptions.value.length > 0)
const checkoutStatusTitle = computed(() => {
  if (availabilityLoading.value) return t('cryptoRecharge.checkoutChecking')
  const reason = availability.value?.reason
  if (availability.value?.accepting_orders !== true && (!reason || ['paused', 'pilot_only', 'crypto_disabled'].includes(reason))) {
    return t('cryptoRecharge.checkoutClosed')
  }
  return t('cryptoRecharge.checkoutUnavailable')
})
const normalizedAmount = computed(() => {
  if (!/^[0-9]{1,5}(?:\.[0-9]{1,2})?$/.test(amount.value)) return ''
  const n = Number(amount.value)
  return n > 0 && n <= 10000 ? n.toFixed(2) : ''
})
const numericAmount = computed(() => normalizedAmount.value ? Number(normalizedAmount.value) : null)
const activeQuote = computed(() => {
  const current = quote.value
  return current?.amount_cny === normalizedAmount.value && (current.network ?? 'trc20') === network.value && Date.parse(current.valid_until) > now.value ? current : null
})
const freshAvailability = computed(() => {
  const current = availability.value
  return current?.rate && Date.parse(current.rate_valid_until || '') > now.value ? current : null
})
const rateText = computed(() => {
  const rate = activeQuote.value?.rate || freshAvailability.value?.rate
  return rate ? exchangeRateText(rate) : ''
})
const sourceTime = computed(() => activeQuote.value?.rate_updated_at || freshAvailability.value?.rate_updated_at)
const balanceText = computed(() => auth.user == null ? '—' : usd(auth.user.balance, 6))
const quoteLoadValue = computed(() => activeQuote.value?.pay_usdt || '—')
const provider = computed(() => activeQuote.value?.provider || availability.value?.provider)
function collectionName(value: CryptoRechargeProvider) { return value === 'coinpayments' ? 'CoinPayments' : t('cryptoRecharge.okx') }
const selectedOrder = computed(() => orders.value.find(order => order.id === selectedID.value))
const activeOrder = computed(() => orders.value.find(order => {
  const status = chainOrderStatus(order, now.value)
  return status === 'pending' || status === 'confirming' || status === 'preparing'
}))
const networkSelectionLocked = computed(() => submitting.value || !!retryRequest.value || !!activeOrder.value || !checkoutOpen.value)
const canCreate = computed(() => checkoutOpen.value && !!activeQuote.value && !quoteLoading.value &&
  !activeOrder.value && !ordersError.value && !ordersLoading.value && selectedNetworkAvailable.value)
const notice = computed(() => {
  if (orderError.value) return errorText(orderError.value)
  if (activeOrder.value) return errorText('active_order')
  if (ordersError.value) return t('cryptoRecharge.orderCheckError')
  if (quoteError.value && !availabilityLoading.value) return errorText(quoteError.value)
  if (availability.value?.reason) return errorText(availability.value.reason)
  if (!availabilityLoading.value && !freshAvailability.value) return errorText('rate_unavailable')
  if (amount.value && !normalizedAmount.value) return errorText('invalid_amount')
  return ''
})

function cny(value: number, digits = 2) { return formatChainMoney(value, locale.value, 'CNY', digits) }
function usd(value: number | string, maxDigits = 2) { return formatChainMoney(value, locale.value, 'USD', 2, maxDigits) }

function exchangeRateText(rate: string) { return `1 USDT ≈ ${cny(Number(rate), 4)}` }

function reasonOf(error: unknown): string {
  return typeof error === 'object' && error && 'reason' in error && typeof error.reason === 'string'
    ? error.reason : 'request_failed'
}

function isDefinitiveRequestError(error: unknown) {
  if (typeof error !== 'object' || !error || !('status' in error)) return false
  const status = Number(error.status)
  return status >= 400 && status < 500 && status !== 408
}

function errorText(reason: string) {
  const key = `cryptoRecharge.errors.${reason}`
  return t(te(key) ? key : 'cryptoRecharge.errors.request_failed')
}

async function refreshQuoteAndAvailability() {
  if (checkingAvailability || lifespan.signal.aborted) return
  checkingAvailability = true
  try {
    const current = await cryptoRechargeAPI.availability(lifespan.signal)
    if (lifespan.signal.aborted) return
    availability.value = current
    const firstNetwork = networkOptions.value[0]
    if (!retryRequest.value && !selectedNetworkAvailable.value && firstNetwork) network.value = firstNetwork.value
  } catch (error) {
    if (!lifespan.signal.aborted) availability.value = { accepting_orders: false, source: '', reason: reasonOf(error) }
  } finally {
    checkingAvailability = false
    availabilityLoading.value = false
    if (!lifespan.signal.aborted) quoteRevision.value++
  }
}

watch([normalizedAmount, network, quoteRevision], ([value, selectedNetwork], previous, cleanup) => {
  if (value !== previous?.[0] || selectedNetwork !== previous?.[1]) {
    quote.value = null
    if (!retryRequest.value) orderError.value = ''
  }
  quoteError.value = ''
  if (!checkoutOpen.value || !selectedNetworkAvailable.value) quote.value = null
  if (!value || !checkoutOpen.value || !selectedNetworkAvailable.value || retryRequest.value || lifespan.signal.aborted) {
    quoteLoading.value = false
    return
  }
  const controller = new AbortController()
  quoteLoading.value = true
  const timeout = setTimeout(async () => {
    try {
      const data = await cryptoRechargeAPI.quote(value, controller.signal, selectedNetwork)
      if (!controller.signal.aborted) quote.value = data
    } catch (error) {
      if (!controller.signal.aborted) {
        quote.value = null
        quoteError.value = reasonOf(error)
      }
    } finally {
      if (!controller.signal.aborted) quoteLoading.value = false
    }
  }, 180)
  cleanup(() => { clearTimeout(timeout); controller.abort() })
})

async function refreshBalanceIfNeeded() {
  const completed = orders.value.filter(order => order.status === 'completed' && !balanceRefreshed.has(order.id))
  if (!completed.length || balanceRefreshing) return
  balanceRefreshing = true
  try {
    await auth.refreshUser()
    for (const order of completed) balanceRefreshed.add(order.id)
  } catch {
    // The order keeps its server status. Retry refreshing the balance later.
  } finally { balanceRefreshing = false }
}

async function loadOrders() {
  if (ordersLoading.value || lifespan.signal.aborted) return
  const version = ++orderReadVersion
  ordersLoading.value = true
  try {
    const list = await cryptoRechargeAPI.checkoutOrders(selectedID.value, lifespan.signal)
    if (version !== orderReadVersion || lifespan.signal.aborted) return
    orders.value = list
    ordersError.value = false
    void refreshBalanceIfNeeded()
  } catch {
    if (!lifespan.signal.aborted && version === orderReadVersion) ordersError.value = true
  } finally { ordersLoading.value = false }
}

async function showOrder(id: string) {
  now.value = Date.now()
  selectedID.value = id
  orderReadVersion++
  await nextTick()
  orderPanel.value?.querySelector('h2')?.focus()
}

async function closeOrder() {
  selectedID.value = null
  await nextTick()
  const target = openOrderButton.value ?? amountInput.value ?? checkoutStateTitle.value
  target?.focus()
}

async function placeOrder() {
  if (!checkoutOpen.value || submitting.value) return
  now.value = Date.now()
  let request = retryRequest.value
  if (!request) {
    if (!canCreate.value || !activeQuote.value) return
    if (typeof globalThis.crypto?.randomUUID !== 'function') {
      orderError.value = 'secure_context'
      return
    }
    request = { amount: normalizedAmount.value, quoteID: activeQuote.value.id, key: globalThis.crypto.randomUUID(), network: network.value }
  }
  submitting.value = true
  orderError.value = ''
  try {
    const order = await cryptoRechargeAPI.createOrder(request.amount, request.quoteID, request.key, lifespan.signal, request.network)
    if (lifespan.signal.aborted) return
    orderReadVersion++
    orders.value = [order, ...orders.value.filter(old => old.id !== order.id)]
    retryRequest.value = null
    ordersError.value = false
    await showOrder(order.id)
    void refreshBalanceIfNeeded()
    void refreshQuoteAndAvailability()
  } catch (error) {
    if (lifespan.signal.aborted) return
    const reason = reasonOf(error)
    orderError.value = reason
    // Only ambiguous transport/server failures retain the exact request ID.
    // A changed quote always needs fresh user confirmation.
    retryRequest.value = reason === 'request_failed' && !isDefinitiveRequestError(error) ? request : null
    if (reason === 'quote_changed' || reason === 'rate_unavailable') quote.value = null
    void refreshQuoteAndAvailability()
    void loadOrders()
  } finally { submitting.value = false }
}

function refreshVisible() {
  now.value = Date.now()
  if (document.visibilityState === 'hidden') return
  void loadOrders()
  void refreshQuoteAndAvailability()
}

onMounted(() => {
  refreshVisible()
  document.addEventListener('visibilitychange', refreshVisible)
  refreshTimer = setInterval(refreshVisible, 15000)
  clockTimer = setInterval(() => { now.value = Date.now() }, 1000)
})

onUnmounted(() => {
  lifespan.abort()
  clearInterval(refreshTimer)
  clearInterval(clockTimer)
  document.removeEventListener('visibilitychange', refreshVisible)
})
</script>

<style scoped>
.crypto-recharge { display: flex; min-width: 0; flex-direction: column; gap: 20px; }
.crypto-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 20px; align-items: start; }
.crypto-panel { display: grid; min-width: 0; gap: 16px; padding: 16px; }
.crypto-panel-heading { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 12px; }
.crypto-section-title { margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 650; line-height: 1.4; }
.crypto-presets { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.crypto-option {
  display: flex;
  min-height: 52px;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  padding: 8px 12px;
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
  font-size: 15px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  text-align: start;
  transition: border-color var(--motion-fast) ease, background-color var(--motion-fast) ease;
}
.crypto-option > span { min-width: 0; overflow-wrap: anywhere; }
.crypto-option[aria-pressed='true'] { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.crypto-option:hover:enabled { border-color: var(--color-primary); }
.crypto-option:disabled { cursor: not-allowed; opacity: .6; }
.crypto-selected { flex: none; color: var(--color-primary); }
.crypto-custom { max-width: 26rem; }
.crypto-input-wrap { position: relative; }
.crypto-input-wrap .input { width: 100%; padding-inline-start: 32px; font-variant-numeric: tabular-nums; }
.crypto-input-wrap .input[aria-invalid='true'] { border-color: var(--color-danger); }
.crypto-input-wrap > span { position: absolute; inset-block-start: 50%; transform: translateY(-50%); color: var(--color-text-muted); font-size: 12px; pointer-events: none; }
.crypto-input-wrap > span:first-child { inset-inline-start: 12px; }
.crypto-note { color: var(--color-text-secondary); font-size: 12px; line-height: 1.55; overflow-wrap: anywhere; }
.crypto-network { display: grid; min-width: 0; gap: 12px; border-top: 1px solid var(--color-border-subtle); padding-top: 16px; }
.crypto-network-options { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; }
.crypto-network-option {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  min-height: 60px;
  min-width: 0;
  align-items: center;
  gap: 10px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  padding: 8px 12px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  cursor: pointer;
  transition: border-color var(--motion-fast) ease, background-color var(--motion-fast) ease;
}
.crypto-network-option.is-selected { border-color: var(--color-primary); background: var(--color-primary-soft); }
.crypto-network-option:hover:not(.is-disabled) { border-color: var(--color-primary); }
.crypto-network-option:focus-within { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.crypto-network-option.is-disabled { color: var(--color-text-secondary); cursor: not-allowed; }
.crypto-network-icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 50%; background: var(--color-surface-soft); color: var(--color-primary); }
.crypto-network-copy { display: grid; min-width: 0; gap: 2px; }
.crypto-network-name { font-size: 14px; font-weight: 600; line-height: 1.4; overflow-wrap: anywhere; }
.crypto-network-radio { width: 16px; height: 16px; margin: 0; accent-color: var(--color-primary); cursor: inherit; }
.crypto-checkout-state { min-height: 12rem; align-content: center; justify-items: center; gap: 12px; text-align: center; }
.crypto-checkout-state-icon { display: grid; width: 40px; height: 40px; place-items: center; border-radius: 10px; background: var(--color-surface-soft); color: var(--color-text-secondary); }
.crypto-checkout-state-note { margin-top: 4px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.55; overflow-wrap: anywhere; }
.crypto-summary { gap: 12px; }
.crypto-breakdown { display: grid; gap: 8px; }
.crypto-detail-row { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 4px 12px; font-size: 14px; }
.crypto-detail-row dt { color: var(--color-text-secondary); }
.crypto-detail-row dd { min-width: 0; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.crypto-payable { margin-top: 4px; padding-top: 12px; border-top: 1px solid var(--color-border-subtle); }
.crypto-payable dt { color: var(--color-text-secondary); font-size: 14px; }
.crypto-payable dd { color: var(--color-primary); font-size: 26px; font-weight: 700; font-variant-numeric: tabular-nums; line-height: 1.35; overflow-wrap: anywhere; }
.crypto-payable small { font-size: 14px; }
.crypto-credit { border-radius: 10px; background: var(--color-primary-soft); padding: 8px 12px; }
.crypto-notice { border-radius: 10px; background: var(--color-surface-soft); padding: 10px 12px; color: var(--color-text-secondary); font-size: 14px; line-height: 1.55; }
.crypto-submit { width: 100%; min-width: 0; gap: 8px; white-space: normal; }
.crypto-submit > svg { flex: none; }
.crypto-summary-foot { display: grid; gap: 8px; border-top: 1px solid var(--color-border-subtle); padding-top: 12px; }
.crypto-current { display: grid; gap: 2px; }
.crypto-rate-note { font-size: 12px; color: var(--color-text-secondary); }
.crypto-rate-note summary { cursor: pointer; font-weight: 600; }
.crypto-rate-note[open] p { margin-top: 4px; }
@media (min-width: 640px) {
  .crypto-panel { padding: 20px; }
  .crypto-network-options { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (min-width: 1024px) { .crypto-grid { grid-template-columns: minmax(0, 1fr) minmax(19rem, 33%); } }
@media (max-width: 639px) {
  .crypto-recharge, .crypto-grid { gap: 16px; }
  .crypto-option { padding-inline: 8px; font-size: 14px; }
}
@media (prefers-reduced-motion: reduce) { .crypto-option, .crypto-network-option { transition: none; } }
@media (forced-colors: active) {
  .crypto-option[aria-pressed='true'], .crypto-network-option.is-selected { border-color: Highlight; }
  .crypto-network-option:focus-within { outline-color: Highlight; }
}
</style>
