<template>
  <AppLayout>
    <main class="email-page console-data-page console-user-operations console-email-page">
      <div class="email-shell">
        <header class="email-hero">
          <div class="email-hero__copy">
            <p class="email-eyebrow">MODURELAY</p>
            <h1>{{ t('nav.emailService') }}</h1>
            <p class="email-hero__description">{{ t('email.user.heroDescription') }}</p>

            <div class="email-hero__highlights">
              <div>
                <span class="email-highlight__icon"><Icon name="bolt" size="md" /></span>
                <span><strong>{{ t('email.user.heroSupportTitle') }}</strong><small>{{ t('email.user.heroSupportDesc') }}</small></span>
              </div>
              <div>
                <span class="email-highlight__icon"><Icon name="users" size="md" /></span>
                <span><strong>{{ t('email.user.heroModeTitle') }}</strong><small>{{ t('email.user.heroModeDesc') }}</small></span>
              </div>
              <div>
                <span class="email-highlight__icon"><Icon name="mail" size="md" /></span>
                <span><strong>{{ t('email.user.heroContentTitle') }}</strong><small>{{ t('email.user.heroContentDesc') }}</small></span>
              </div>
            </div>
          </div>

          <p class="email-hero__slogan"><Icon name="mail" size="sm" aria-hidden="true" />{{ t('email.user.heroSlogan') }}</p>
        </header>

        <nav class="email-tabs console-operation-tabs" role="tablist" :aria-label="t('nav.emailService')">
          <button
            type="button"
            :class="{ 'is-active': activeTab === 'public' }"
            role="tab"
            :aria-selected="activeTab === 'public'"
            @click="switchMode('public')"
          >
            {{ t('email.user.publicInbox') }}
          </button>
          <button
            type="button"
            :class="{ 'is-active': activeTab === 'private' }"
            role="tab"
            :aria-selected="activeTab === 'private'"
            @click="switchMode('private')"
          >
            {{ t('email.user.privateInbox') }}
          </button>
          <button
            type="button"
            :class="{ 'is-active': activeTab === 'orders' }"
            role="tab"
            :aria-selected="activeTab === 'orders'"
            @click="openOrders"
          >
            {{ t('email.user.orders') }}
          </button>

          <button
            type="button"
            class="email-tabs__refresh"
            :disabled="loading"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            @click="loadAll"
          >
            <Icon name="refresh" size="sm" :class="{ 'is-spinning': loading }" />
          </button>
        </nav>

        <template v-if="activeTab !== 'orders'">
          <section class="email-config">
            <header class="email-config__header">
              <div>
                <h2>{{ t('email.user.setupTitle') }}</h2>
                <p>{{ t('email.user.setupDescription') }}</p>
              </div>
              <span class="email-guide-chip"><Icon name="book" size="sm" />{{ t('email.user.guide') }}</span>
            </header>

            <div class="email-config__grid">
              <div class="email-config__selection">
              <section class="email-step">
                <header class="email-step__header">
                  <span class="email-step__number">1</span>
                  <div>
                    <h3>{{ t('email.user.stepChannelTitle') }}</h3>
                    <p>{{ t('email.user.stepChannelDesc') }}</p>
                  </div>
                </header>

                <button
                  type="button"
                  class="email-channel-card"
                  :class="{ 'is-selected': activeTab === 'public' }"
                  :aria-pressed="activeTab === 'public'"
                  @click="switchMode('public')"
                >
                  <span class="email-channel-card__radio"></span>
                  <span class="email-channel-card__icon"><Icon name="database" size="md" /></span>
                  <span class="email-channel-card__copy">
                    <strong>{{ t('email.user.channel1') }}</strong>
                    <small>{{ t('email.user.freePublicChannel') }}</small>
                  </span>
                  <span class="email-channel-card__badge email-channel-card__badge--free">{{ t('email.user.free') }}</span>
                </button>

                <button
                  type="button"
                  class="email-channel-card"
                  :class="{ 'is-selected': activeTab === 'private' }"
                  :aria-pressed="activeTab === 'private'"
                  @click="switchMode('private')"
                >
                  <span class="email-channel-card__radio"></span>
                  <span class="email-channel-card__icon"><Icon name="database" size="md" /></span>
                  <span class="email-channel-card__copy">
                    <strong>{{ t('email.user.channel2') }}</strong>
                    <small>{{ t('email.user.paidPrivateChannel') }}</small>
                  </span>
                  <span class="email-channel-card__badge">{{ t('email.user.private') }}</span>
                </button>
              </section>

              <section class="email-step">
                <header class="email-step__header">
                  <span class="email-step__number">2</span>
                  <div>
                    <h3>{{ t('email.user.stepTypeTitle') }}</h3>
                    <p>{{ t('email.user.stepTypeDesc') }}</p>
                  </div>
                </header>

                <div class="email-type-select">
                  <span class="email-type-select__icon"><Icon name="mail" size="md" /></span>
                  <Select v-model="addressType" :options="addressTypeOptions" :aria-label="t('email.user.addressType')" />
                </div>

                <div class="email-type-note">
                  <span><Icon name="infoCircle" size="sm" /></span>
                  <div>
                    <strong>{{ t('email.user.typeHintTitle') }}</strong>
                    <p>{{ t('email.user.typeHintDesc') }}</p>
                  </div>
                </div>
              </section>
              </div>

              <section class="email-step email-step--confirm">
                <header class="email-step__header">
                  <span class="email-step__number">3</span>
                  <div>
                    <h3>{{ t('email.user.stepConfirmTitle') }}</h3>
                    <p>{{ t('email.user.stepConfirmDesc') }}</p>
                  </div>
                </header>

                <div class="email-confirm-card">
                  <dl>
                    <div><dt>{{ t('email.user.channel') }}</dt><dd>{{ activeTab === 'public' ? t('email.user.channel1') : t('email.user.channel2') }}</dd></div>
                    <div><dt>{{ t('email.user.addressType') }}</dt><dd>{{ addressTypeLabel(addressType) }}</dd></div>
                    <div><dt>{{ t('email.user.privacy') }}</dt><dd>{{ activeTab === 'public' ? t('email.user.public') : t('email.user.private') }}</dd></div>
                    <div v-if="selectedQuote" class="email-confirm-card__price"><dt>{{ t('email.user.price') }}</dt><dd>{{ priceLabel(selectedQuote.sale_price) }}</dd></div>
                  </dl>

                  <button type="button" class="email-primary-action" :class="{ 'email-primary-action--quote-ready': selectedQuote }" :disabled="quoting" @click="loadQuotes">
                    <span v-if="quoting" class="email-spinner"></span>
                    <Icon v-else name="bolt" size="sm" />
                    {{ quoting ? t('email.user.checking') : t('email.user.getQuote') }}
                  </button>

                  <button
                    v-if="selectedQuote"
                    type="button"
                    class="email-primary-action email-primary-action--secondary"
                    :disabled="purchasing"
                    @click="purchase(selectedQuote)"
                  >
                    <span v-if="purchasing" class="email-spinner"></span>
                    <Icon v-else name="mail" size="sm" />
                    {{ purchasing ? t('email.user.processing') : (selectedQuote.sale_price === 0 ? t('email.user.generateFree') : t('email.user.purchasePrivate')) }}
                  </button>
                </div>
              </section>
            </div>
          </section>

          <section v-if="quotes.length > 1" class="email-quotes">
            <button
              v-for="quote in quotes"
              :key="quote.quote_id"
              type="button"
              class="email-quote-card"
              :class="{ 'is-selected': selectedQuote?.quote_id === quote.quote_id }"
              :aria-pressed="selectedQuote?.quote_id === quote.quote_id"
              @click="selectedQuoteId = quote.quote_id"
            >
              <span class="email-quote-card__icon"><Icon name="mail" size="md" /></span>
              <span>
                <strong>{{ emailChannelLabel(quote.channel_code) }}</strong>
                <small>{{ privacyLabel(quote.privacy_level) }} · {{ t('email.user.eta') }} {{ quote.estimated_delivery_seconds }}{{ t('email.user.seconds') }}</small>
              </span>
              <strong>{{ priceLabel(quote.sale_price) }}</strong>
            </button>
          </section>

          <section v-if="!quoting && quoteLoaded && !quotes.length" class="email-empty-inline">
            <Icon name="inbox" size="lg" />
            <span>{{ t('email.user.noChannel') }}</span>
          </section>

          <section v-if="currentOrder" class="email-live-order">
            <header class="email-live-order__header">
              <div>
                <p class="email-section-kicker">{{ t('email.user.activeInboxEyebrow') }}</p>
                <h2>{{ t('email.user.activeInbox') }}</h2>
              </div>
              <div class="email-live-order__actions">
                <span class="email-status" :class="statusClass(currentOrder.status)">{{ statusLabel(currentOrder.status) }}</span>
                <button
                  v-if="canCancel(currentOrder)"
                  type="button"
                  class="email-secondary-button"
                  :disabled="actionId === currentOrder.id"
                  @click="cancelOrder(currentOrder)"
                >
                  {{ t('email.user.cancel') }}
                </button>
                <button
                  type="button"
                  class="email-icon-button"
                  :disabled="refreshingId === currentOrder.id"
                  :title="t('common.refresh')"
                  :aria-label="t('common.refresh')"
                  @click="refreshCurrentOrder(true, true)"
                >
                  <Icon name="refresh" size="sm" :class="{ 'is-spinning': refreshingId === currentOrder.id }" />
                </button>
              </div>
            </header>

            <div class="email-live-order__summary">
              <div>
                <span>{{ t('email.user.emailAddress') }}</span>
                <strong>{{ currentOrder.email_address || '...' }}</strong>
                <CopyButton v-if="currentOrder.email_address" :text="currentOrder.email_address" />
              </div>
              <div>
                <span>{{ t('email.user.validFor') }}</span>
                <strong>{{ isTerminal(currentOrder) ? t('email.user.windowEnded') : remainingTime }}</strong>
              </div>
              <div>
                <span>{{ t('email.user.latestCode') }}</span>
                <template v-if="latestVerificationCode">
                  <strong class="email-live-order__code">{{ latestVerificationCode }}</strong>
                  <CopyButton :text="latestVerificationCode" />
                </template>
                <small v-else>{{ t('email.user.waiting') }}</small>
              </div>
            </div>

            <div class="email-inbox">
              <header>
                <div>
                  <h3>{{ t('email.user.inbox') }}</h3>
                  <span>{{ t('email.user.messageCount', { count: currentOrder.messages?.length || 0 }) }}</span>
                </div>
                <small v-if="!isTerminal(currentOrder)">{{ t('email.user.inboxReceiving') }}</small>
              </header>

              <div v-if="!currentOrder.messages?.length" class="email-inbox__empty">
                <Icon name="inbox" size="lg" />
                <span>{{ t('email.user.inboxEmpty') }}</span>
              </div>

              <div v-else class="email-message-list">
                <article v-for="message in currentOrder.messages" :key="message.id" class="email-message">
                  <header>
                    <div>
                      <strong>{{ message.from_name || message.from_address }}</strong>
                      <small>{{ message.from_address }}</small>
                    </div>
                    <time>{{ new Date(message.received_at).toLocaleString(locale) }}</time>
                  </header>
                  <p>{{ message.subject }}</p>
                  <div v-if="message.verification_code" class="email-message__code">
                    <span>{{ t('email.user.code') }}</span>
                    <code>{{ message.verification_code }}</code>
                    <CopyButton :text="message.verification_code" />
                  </div>
                  <details>
                    <summary>{{ t('email.user.viewMessage') }}</summary>
                    <pre>{{ message.text_body }}</pre>
                  </details>
                </article>
              </div>
            </div>
          </section>

          <section class="email-recent">
            <header class="email-recent__header">
              <div>
                <p class="email-section-kicker">{{ t('email.user.recentEyebrow') }}</p>
                <h2>{{ t('email.user.recentTitle') }}</h2>
                <p>{{ t('email.user.recentDescription') }}</p>
              </div>
              <div>
                <button type="button" class="email-icon-button" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="loadAll">
                  <Icon name="refresh" size="sm" />
                </button>
                <button type="button" class="email-text-button" @click="openOrders">
                  {{ t('email.user.viewAll') }} <Icon name="arrowRight" size="sm" />
                </button>
              </div>
            </header>

            <div v-if="recentOrders.length" class="email-records" role="region" tabindex="0" :aria-label="t('email.user.recentTitle')">
              <table class="email-records__table">
                <thead class="email-records__head">
                  <tr>
                    <th scope="col">{{ t('email.user.orderNo') }}</th>
                    <th scope="col">{{ t('email.user.channel') }}</th>
                    <th scope="col">{{ t('email.user.emailAddress') }}</th>
                    <th scope="col">{{ t('email.user.addressType') }}</th>
                    <th scope="col">{{ t('email.user.status') }}</th>
                    <th scope="col">{{ t('email.user.code') }}</th>
                    <th scope="col">{{ t('email.user.price') }}</th>
                    <th scope="col">{{ t('email.user.action') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="order in recentOrders" :key="order.id" class="email-record-row">
                    <td><CopyableIdentifier :value="order.id" max-width="16rem" /></td>
                    <td>{{ emailChannelLabel(order.channel_code) }}</td>
                    <td><span class="email-record-row__address"><code>{{ order.email_address || '-' }}</code><CopyButton v-if="order.email_address" :text="order.email_address" /></span></td>
                    <td>{{ addressTypeLabel(order.address_type) }}</td>
                    <td><span class="email-status" :class="statusClass(order.status)">{{ statusLabel(order.status) }}</span></td>
                    <td><code v-if="firstCode(order)">{{ firstCode(order) }}</code><span v-else>-</span></td>
                    <td class="email-record-row__price">{{ priceLabel(order.price) }}</td>
                    <td><button type="button" class="email-row-action" @click="openOrder(order)">{{ t('common.view') }}</button></td>
                  </tr>
                </tbody>
              </table>
            </div>

            <div v-else class="email-recent__empty">
              <Icon name="inbox" size="lg" />
              <span>{{ t('email.user.noOrders') }}</span>
            </div>
          </section>
        </template>

        <section v-else class="email-orders">
          <form class="email-orders__filters" @submit.prevent="applyOrderFilters">
            <label>
              <span>{{ t('verificationRecords.filters.keyword') }}</span>
              <div class="email-filter-input">
                <Icon name="search" size="sm" />
                <input v-model.trim="orderDraft.keyword" :placeholder="t('verificationRecords.filters.keywordPlaceholder')" />
              </div>
            </label>

            <div class="email-filter-status">
              <Select
                v-model="orderDraft.status"
                :label="t('verificationRecords.filters.outcome')"
                :options="orderStatusOptions"
                :placeholder="t('verificationRecords.filters.allOutcomes')"
                clearable
                searchable
              />
            </div>

            <button type="submit" class="email-primary-action email-orders__search" :disabled="ordersLoading">
              <Icon name="search" size="sm" />{{ t('common.search') }}
            </button>
            <button type="button" class="email-secondary-button email-orders__reset" :disabled="ordersLoading" @click="resetOrderFilters">
              <Icon name="eraser" size="sm" />{{ t('common.reset') }}
            </button>
          </form>

          <div v-if="ordersLoading" class="email-orders__state">{{ t('email.user.loading') }}</div>
          <div v-else-if="!orders.length" class="email-orders__state">
            <Icon name="inbox" size="lg" />
            <span>{{ t('email.user.noOrders') }}</span>
          </div>

          <section v-else class="email-orders__table" role="region" tabindex="0" :aria-label="t('email.user.orders')">
            <table class="email-records__table">
              <thead class="email-records__head">
                <tr>
                  <th scope="col">{{ t('email.user.orderNo') }}</th>
                  <th scope="col">{{ t('email.user.channel') }}</th>
                  <th scope="col">{{ t('email.user.emailAddress') }}</th>
                  <th scope="col">{{ t('email.user.addressType') }}</th>
                  <th scope="col">{{ t('email.user.status') }}</th>
                  <th scope="col">{{ t('email.user.code') }}</th>
                  <th scope="col">{{ t('email.user.price') }}</th>
                  <th scope="col">{{ t('email.user.action') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="order in orders" :key="order.id" class="email-record-row">
                  <td><CopyableIdentifier :value="order.id" max-width="16rem" /></td>
                  <td>{{ emailChannelLabel(order.channel_code) }}</td>
                  <td><span class="email-record-row__address"><code>{{ order.email_address || '-' }}</code><CopyButton v-if="order.email_address" :text="order.email_address" /></span></td>
                  <td>{{ addressTypeLabel(order.address_type) }}</td>
                  <td><span class="email-status" :class="statusClass(order.status)">{{ statusLabel(order.status) }}</span></td>
                  <td><code v-if="firstCode(order)">{{ firstCode(order) }}</code><span v-else>-</span></td>
                  <td class="email-record-row__price">{{ priceLabel(order.price) }}</td>
                  <td><button type="button" class="email-row-action" @click="openOrder(order)">{{ t('common.view') }}</button></td>
                </tr>
              </tbody>
            </table>
          </section>

          <div v-if="orderPagination.total > 0" class="email-orders__pagination">
            <Pagination
              :page="orderPagination.page"
              :total="orderPagination.total"
              :page-size="orderPagination.pageSize"
              @update:page="changeOrderPage"
              @update:page-size="changeOrderPageSize"
            />
          </div>
        </section>

        <ConfirmDialog
          :show="confirmState.show"
          :title="confirmState.title"
          :message="confirmState.message"
          :confirm-text="confirmState.confirmText"
          :cancel-text="confirmState.cancelText"
          :danger="confirmState.danger"
          :confirming="confirmingAction"
          @confirm="runConfirmedAction"
          @cancel="closeConfirm"
        />
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-operations.css'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import CopyableIdentifier from '@/components/common/CopyableIdentifier.vue'
import { emailAPI, type EmailMessage, type EmailOrder, type EmailOrderPage, type EmailQuote } from '@/api/email'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores'

const { t, locale } = useI18n()
const appStore = useAppStore()

const activeTab = ref<'public' | 'private' | 'orders'>('public')
const quotes = ref<EmailQuote[]>([])
const orders = ref<EmailOrder[]>([])
const addressType = ref('gmail')
const selectedQuoteId = ref('')
const currentOrder = ref<EmailOrder | null>(null)
const loading = ref(false)
const quoting = ref(false)
const quoteLoaded = ref(false)
const ordersLoading = ref(false)
const ordersRefreshing = ref(false)
const purchasing = ref(false)
const refreshingId = ref('')
const actionId = ref('')
const confirmingAction = ref(false)
const confirmState = reactive({
  show: false,
  title: '',
  message: '',
  confirmText: '',
  cancelText: '',
  danger: false,
  action: null as null | (() => Promise<void>),
})
const now = ref(Date.now())
const ORDER_LIST_POLL_INTERVAL_MS = 15_000
const ACTIVE_ORDER_POLL_INTERVAL_MS = 3_000

let activeOrderTimer: number | undefined
let ordersTimer: number | undefined
let clockTimer: number | undefined

const orderPagination = reactive({ page: 1, pageSize: getPersistedPageSize(20), total: 0 })
const orderDraft = reactive({ keyword: '', status: '' })
const orderFilters = reactive({ keyword: '', status: '' })

const addressTypeOptions = computed(() => activeTab.value === 'private'
  ? [
      { value: 'gmail_real', label: t('email.user.gmailReal') },
      { value: 'gmail_alias', label: t('email.user.gmailAlias') },
      { value: 'outlook_real', label: t('email.user.outlookReal') },
      { value: 'outlook_alias', label: t('email.user.outlookAlias') },
    ]
  : [
      { value: 'gmail', label: t('email.user.gmail') },
      { value: 'outlook', label: t('email.user.outlook') },
      { value: 'hotmail', label: t('email.user.hotmail') },
    ])

const selectedQuote = computed(() => quotes.value.find(item => item.quote_id === selectedQuoteId.value) || quotes.value[0])
const recentOrders = computed(() => {
  const merged = currentOrder.value
    ? [currentOrder.value, ...orders.value.filter(order => order.id !== currentOrder.value?.id)]
    : orders.value
  return merged.slice(0, 3)
})
const latestVerificationCode = computed(() => currentOrder.value ? firstCode(currentOrder.value) : '')
const remainingSeconds = computed(() => {
  if (!currentOrder.value?.expires_at || isTerminal(currentOrder.value)) return 0
  return Math.max(0, Math.floor((new Date(currentOrder.value.expires_at).getTime() - now.value) / 1000))
})
const remainingTime = computed(() => {
  const seconds = remainingSeconds.value
  const minutes = Math.floor(seconds / 60)
  return `${minutes}:${String(seconds % 60).padStart(2, '0')}`
})
const emailStatuses = ['reserved', 'generating_inbox', 'waiting_email', 'email_received', 'verification_extracted', 'completed', 'reconciling', 'expired', 'refunded', 'failed', 'cancelled']
const orderStatusOptions = computed(() => emailStatuses.map(value => ({ value, label: statusLabel(value) })))

function statusLabel(status: string) { return t(`email.user.statuses.${status}`, status) }
function statusClass(status: string) { return ['completed', 'refunded'].includes(status) ? 'badge-success' : status === 'failed' ? 'badge-danger' : ['expired', 'cancelled'].includes(status) ? 'badge-warning' : 'badge-info' }
function addressTypeLabel(value: string) {
  const key: Record<string, string> = {
    gmail: 'gmail', outlook: 'outlook', hotmail: 'hotmail',
    gmail_real: 'gmailReal', gmail_alias: 'gmailAlias',
    outlook_real: 'outlookReal', outlook_alias: 'outlookAlias',
  }
  return t(`email.user.${key[value] || 'gmail'}`)
}
function emailChannelLabel(code: string) {
  const normalized = String(code || '').trim().toLowerCase()
  if (normalized === 'email_channel_1') return t('email.user.channel1')
  if (normalized === 'email_channel_2') return t('email.user.channel2')
  return t('email.user.channel')
}
function privacyLabel(value: string) { return value === 'private_api' ? t('email.user.private') : t('email.user.public') }
function priceLabel(value: number) { return Number(value) === 0 ? t('email.user.free') : `${Number(value).toFixed(4)}` }
function latestCodeFromMessages(messages?: EmailMessage[]) {
  const coded = (messages || []).filter(item => item.verification_code?.trim())
  if (!coded.length) return ''

  let latest = coded[0]
  let latestAt = Date.parse(latest.received_at)
  for (const message of coded.slice(1)) {
    const receivedAt = Date.parse(message.received_at)
    if (Number.isFinite(receivedAt) && (!Number.isFinite(latestAt) || receivedAt > latestAt)) {
      latest = message
      latestAt = receivedAt
    }
  }
  return latest.verification_code?.trim() || ''
}
function firstCode(order: EmailOrder) {
  return order.latest_verification_code?.trim() || latestCodeFromMessages(order.messages)
}
function canCancel(order: EmailOrder) { return ['reserved', 'generating_inbox', 'reconciling', 'waiting_email', 'email_received', 'verification_extracted'].includes(order.status) }

function resetSelection() {
  quotes.value = []
  selectedQuoteId.value = ''
  quoteLoaded.value = false
}

function switchMode(mode: 'public' | 'private') {
  activeTab.value = mode
  stopOrdersPolling()
  addressType.value = mode === 'public' ? 'gmail' : 'gmail_real'
  now.value = Date.now()
  if (currentOrder.value && !isTerminal(currentOrder.value)) startActiveOrderPolling()
  resetSelection()
}

watch(addressType, () => resetSelection())

async function loadAll() {
  loading.value = true
  try {
    if (activeTab.value === 'orders') await loadOrders()
  } catch (error) {
    appStore.showError(errorMessage(error, t('email.user.errors.unavailable')))
  } finally {
    loading.value = false
  }
}

async function loadQuotes() {
  if (activeTab.value === 'orders') return
  quoting.value = true
  quoteLoaded.value = false
  try {
    const result = await emailAPI.quotes({ address_type: addressType.value })
    const wantedChannel = activeTab.value === 'public' ? 'email_channel_1' : 'email_channel_2'
    quotes.value = result.filter(item => item.channel_code === wantedChannel)
    selectedQuoteId.value = quotes.value[0]?.quote_id || ''
    quoteLoaded.value = true
  } catch (error) {
    quotes.value = []
    quoteLoaded.value = true
    appStore.showError(errorMessage(error, t('email.user.errors.quote')))
  } finally {
    quoting.value = false
  }
}

async function purchase(quote: EmailQuote) {
  purchasing.value = true
  try {
    const order = await emailAPI.purchase({
      channel_code: quote.channel_code,
      address_type: addressType.value,
      expected_price: quote.sale_price,
      quote_id: quote.quote_id,
    }, `email-${quote.quote_id}-${Date.now()}`)
    currentOrder.value = order
    appStore.showSuccess(quote.sale_price === 0 ? t('email.user.freeGenerated') : t('email.user.purchaseSuccess'))
    startActiveOrderPolling()
    resetSelection()
  } catch (error) {
    appStore.showError(errorMessage(error, t('email.user.errors.purchase')))
  } finally {
    purchasing.value = false
  }
}

function isTerminal(order: EmailOrder) {
  return ['completed', 'expired', 'refunded', 'failed', 'cancelled'].includes(order.status)
}

function pageIsVisible() {
  return typeof document === 'undefined' || document.visibilityState === 'visible'
}

function hasActiveOrders() {
  return orders.value.some(order => !isTerminal(order))
}

function stopOrdersPolling() {
  if (ordersTimer) window.clearTimeout(ordersTimer)
  ordersTimer = undefined
}

function scheduleOrdersPolling() {
  stopOrdersPolling()
  if (activeTab.value !== 'orders' || !pageIsVisible() || !hasActiveOrders()) return

  ordersTimer = window.setTimeout(() => {
    ordersTimer = undefined
    void loadOrders({ silent: true })
  }, ORDER_LIST_POLL_INTERVAL_MS)
}

function stopActiveOrderPolling() {
  if (activeOrderTimer) window.clearTimeout(activeOrderTimer)
  activeOrderTimer = undefined
}

function startActiveOrderPolling() {
  stopActiveOrderPolling()
  if (
    !currentOrder.value
    || isTerminal(currentOrder.value)
    || activeTab.value === 'orders'
    || !pageIsVisible()
  ) return

  activeOrderTimer = window.setTimeout(async () => {
    activeOrderTimer = undefined
    await refreshCurrentOrder(false)
    startActiveOrderPolling()
  }, ACTIVE_ORDER_POLL_INTERVAL_MS)
}

async function refreshCurrentOrder(showError = true, syncProvider = false) {
  if (!currentOrder.value) return
  const id = currentOrder.value.id
  refreshingId.value = id
  try {
		if (syncProvider) {
			currentOrder.value = await emailAPI.sync(id)
		} else {
			currentOrder.value = await emailAPI.order(id)
		}
    if (currentOrder.value && isTerminal(currentOrder.value)) stopActiveOrderPolling()
  } catch (error) {
    if (showError) appStore.showError(errorMessage(error, t('email.user.errors.orders')))
  } finally {
    refreshingId.value = ''
  }
}

function askConfirm(options: { title: string; message: string; confirmText?: string; danger?: boolean; action: () => Promise<void> }) {
  confirmState.title = options.title
  confirmState.message = options.message
  confirmState.confirmText = options.confirmText || t('common.confirm')
  confirmState.cancelText = t('common.cancel')
  confirmState.danger = options.danger ?? false
  confirmState.action = options.action
  confirmState.show = true
}

function closeConfirm() {
  if (confirmingAction.value) return
  confirmState.show = false
  confirmState.action = null
}

async function runConfirmedAction() {
  if (!confirmState.action || confirmingAction.value) return
  confirmingAction.value = true
  try {
    await confirmState.action()
    confirmState.show = false
    confirmState.action = null
  } finally {
    confirmingAction.value = false
  }
}

function cancelOrder(order: EmailOrder) {
  askConfirm({
    title: t('email.user.cancelConfirmTitle'),
    message: t('email.user.cancelConfirm'),
    confirmText: t('email.user.cancel'),
    danger: true,
    action: async () => {
      actionId.value = order.id
      try {
        await emailAPI.cancel(order.id)
        if (currentOrder.value?.id === order.id) await refreshCurrentOrder(false)
        await loadOrders().catch(() => undefined)
      } catch (error) {
        appStore.showError(errorMessage(error, t('email.user.errors.cancel')))
      } finally {
        actionId.value = ''
      }
    },
  })
}

function openOrders() {
  activeTab.value = 'orders'
  stopActiveOrderPolling()
  stopOrdersPolling()
  void loadOrders()
}

async function openOrder(order: EmailOrder) {
  stopActiveOrderPolling()
  currentOrder.value = order
  activeTab.value = order.channel_code === 'email_channel_1' ? 'public' : 'private'
  const id = order.id
  refreshingId.value = id
  try {
    const detail = await emailAPI.order(id)
    if (currentOrder.value?.id === id) currentOrder.value = detail
  } catch (error) {
    appStore.showError(errorMessage(error, t('email.user.errors.orders')))
  } finally {
    if (refreshingId.value === id) refreshingId.value = ''
  }
  if (currentOrder.value?.id === id && !isTerminal(currentOrder.value)) startActiveOrderPolling()
}

async function loadOrders(options: { silent?: boolean } = {}) {
  const silent = options.silent === true && orders.value.length > 0
  if (ordersLoading.value || ordersRefreshing.value) return

  if (silent) ordersRefreshing.value = true
  else ordersLoading.value = true

  try {
    const result = await emailAPI.orders({ page: orderPagination.page, page_size: orderPagination.pageSize, ...orderFilters }) as EmailOrderPage | EmailOrder[]
    if (Array.isArray(result)) {
      orders.value = result
      orderPagination.total = result.length
    } else {
      orders.value = result.items
      orderPagination.total = result.total
      orderPagination.page = result.page
      orderPagination.pageSize = result.page_size
    }
  } catch (error) {
    // Background polling must never replace the current table with an error or
    // cause layout movement. Keep the last successful snapshot until the next
    // poll; explicit user actions still surface failures.
    if (!silent) appStore.showError(errorMessage(error, t('email.user.errors.orders')))
  } finally {
    if (silent) ordersRefreshing.value = false
    else ordersLoading.value = false
    scheduleOrdersPolling()
  }
}

function applyOrderFilters() { Object.assign(orderFilters, orderDraft); orderPagination.page = 1; void loadOrders() }
function resetOrderFilters() { Object.assign(orderDraft, { keyword: '', status: '' }); Object.assign(orderFilters, orderDraft); orderPagination.page = 1; void loadOrders() }
function changeOrderPage(page: number) { orderPagination.page = page; void loadOrders() }
function changeOrderPageSize(pageSize: number) { orderPagination.pageSize = pageSize; orderPagination.page = 1; void loadOrders() }

function handleVisibilityChange() {
  if (!pageIsVisible()) {
    stopOrdersPolling()
    stopActiveOrderPolling()
    return
  }

  now.value = Date.now()
  if (activeTab.value === 'orders') {
    stopOrdersPolling()
    void loadOrders({ silent: orders.value.length > 0 })
    return
  }

  if (currentOrder.value && !isTerminal(currentOrder.value)) {
    void refreshCurrentOrder(false).finally(() => startActiveOrderPolling())
  }
}

function errorMessage(error: unknown, fallback: string) {
  return (error as { message?: string })?.message || fallback
}

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
  void loadAll()
  clockTimer = window.setInterval(() => {
    if (activeTab.value !== 'orders' && currentOrder.value && !isTerminal(currentOrder.value)) {
      now.value = Date.now()
    }
  }, 1000)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  stopOrdersPolling()
  stopActiveOrderPolling()
  if (clockTimer) window.clearInterval(clockTimer)
})
</script>

<style scoped>
.email-page {
  min-width: 0;
  min-height: calc(100vh - 4rem);
  min-height: calc(100dvh - 4rem);
  color: var(--color-text-primary);
}

.email-shell { width: 100%; min-width: 0; margin-inline: auto; padding-bottom: 24px; }
.email-hero { display: flex; min-width: 0; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 16px 24px; }
.email-hero__copy { flex: 1; min-width: min(100%, 420px); }
.email-eyebrow, .email-section-kicker { margin: 0; color: var(--color-primary); font-size: 12px; font-weight: 600; line-height: 1.5; }
.email-hero h1 { margin: 6px 0 0; color: var(--color-text-primary); font-size: 24px; font-weight: 650; line-height: 1.35; }
.email-hero__description { max-width: 44rem; margin: 6px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.65; }
.email-hero__slogan { display: inline-flex; min-width: 0; align-items: center; gap: 6px; margin: 5px 0 0; color: var(--color-primary); font-size: 12px; font-weight: 600; line-height: 1.5; }
.email-hero__slogan :deep(svg) { flex: none; }
.email-hero__highlights { display: flex; min-width: 0; flex-wrap: wrap; gap: 16px 28px; margin-top: 18px; }
.email-hero__highlights > div { display: flex; min-width: 0; align-items: center; gap: 9px; }
.email-highlight__icon { display: grid; width: 32px; height: 32px; flex: none; place-items: center; border-radius: 9px; background: var(--color-primary-soft); color: var(--color-primary); }
.email-hero__highlights > div > span:last-child { display: grid; min-width: 0; gap: 2px; }
.email-hero__highlights strong { font-size: 13px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-hero__highlights small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }

.email-tabs__refresh { display: grid; width: 36px; height: 36px; flex: none; margin-left: auto; place-items: center; border: 0; border-radius: 9px; background: transparent; color: var(--color-text-secondary); cursor: pointer; }
.email-tabs button { cursor: pointer; }
.email-tabs button:disabled, .email-icon-button:disabled, .email-secondary-button:disabled { cursor: not-allowed; opacity: .55; }
.email-config { min-width: 0; }
.email-config__header, .email-live-order__header, .email-recent__header { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 20px; }
.email-config__header { margin-bottom: 14px; }
.email-config__header > div, .email-live-order__header > div, .email-recent__header > div { min-width: 0; }
.email-config__header h2, .email-live-order__header h2, .email-recent__header h2 { margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-config__header p, .email-recent__header p { margin: 3px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.email-guide-chip { display: inline-flex; flex: none; align-items: center; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.email-config__grid { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr) minmax(300px, 340px); align-items: start; gap: 20px; }
.email-config__selection { display: grid; min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.email-step { min-width: 0; padding: 20px; }
.email-config__selection > .email-step + .email-step { align-self: stretch; border-left: 1px solid var(--color-border-subtle); }
.email-step--confirm { position: sticky; top: var(--console-sticky-page-top, 88px); border: 1px solid var(--color-border); border-radius: 16px; background: var(--glass-fallback-strong); box-shadow: var(--shadow-xs); }
.email-step__header { display: flex; min-width: 0; align-items: flex-start; gap: 10px; margin-bottom: 18px; }
.email-config__selection .email-step__header { min-height: 68px; }
.email-step__header > div { min-width: 0; }
.email-step__number { display: grid; width: 30px; height: 30px; flex: none; place-items: center; border-radius: 9px; background: var(--color-primary-soft); color: var(--color-primary); font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums; }
.email-step__header h3 { margin: 1px 0 0; color: var(--color-text-primary); font-size: 15px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-step__header p { margin: 4px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.email-channel-card { display: grid; width: 100%; min-width: 0; min-height: 76px; grid-template-columns: 16px 32px minmax(0, 1fr) auto; align-items: center; gap: 9px; padding: 12px; border: 1px solid var(--color-border); border-radius: 10px; background: var(--color-surface); color: var(--color-text-primary); cursor: pointer; text-align: left; transition: border-color var(--motion-fast) var(--ease-standard), background-color var(--motion-fast) var(--ease-standard); }
.email-channel-card + .email-channel-card { margin-top: 10px; }
.email-channel-card.is-selected { border-color: var(--color-primary); background: var(--color-primary-soft); }
.email-channel-card__radio { width: 15px; height: 15px; border: 1.5px solid var(--color-border-strong); border-radius: 50%; }
.email-channel-card.is-selected .email-channel-card__radio { border: 4px solid var(--color-primary); background: var(--color-surface); }
.email-channel-card__icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 9px; background: var(--color-surface-soft); color: var(--color-primary); }
.email-channel-card__copy { display: grid; min-width: 0; gap: 3px; }
.email-channel-card__copy strong { font-size: 14px; font-weight: 600; line-height: 1.5; }
.email-channel-card__copy small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.email-channel-card__badge { display: inline-flex; flex: none; min-height: 24px; align-items: center; padding: 2px 7px; border-radius: 6px; background: var(--color-surface-soft); color: var(--color-primary); font-size: 12px; font-weight: 600; white-space: nowrap; }
.email-channel-card__badge--free { background: var(--color-success-soft); color: var(--color-success); }
.email-type-select { position: relative; min-width: 0; }
.email-type-select__icon { position: absolute; z-index: 2; top: 50%; left: 12px; display: grid; place-items: center; color: var(--color-primary); transform: translateY(-50%); pointer-events: none; }
.email-type-select :deep(.select-trigger) { padding-left: 40px; }
.email-type-note { display: flex; min-width: 0; align-items: flex-start; gap: 8px; margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--color-border-subtle); }
.email-type-note > span { display: inline-flex; flex: none; margin-top: 2px; color: var(--color-primary); }
.email-type-note > div { min-width: 0; }
.email-type-note strong { color: var(--color-text-primary); font-size: 12px; font-weight: 600; line-height: 1.5; }
.email-type-note p { margin: 5px 0 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.email-confirm-card { min-width: 0; }
.email-confirm-card dl { margin: 0 0 16px; }
.email-confirm-card dl > div { display: flex; min-width: 0; min-height: 40px; align-items: baseline; justify-content: space-between; gap: 12px; padding: 8px 0; }
.email-confirm-card dl > div + div { border-top: 1px solid var(--color-border-subtle); }
.email-confirm-card dt { flex: none; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.email-confirm-card dd { min-width: 0; margin: 0; color: var(--color-text-primary); font-size: 14px; font-weight: 600; line-height: 1.5; text-align: right; overflow-wrap: anywhere; }
.email-confirm-card .email-confirm-card__price { margin-top: 8px; padding-top: 16px; }
.email-confirm-card .email-confirm-card__price dd { color: var(--color-primary); font-size: 24px; font-variant-numeric: tabular-nums; line-height: 1.2; }
.email-primary-action, .email-secondary-button, .email-text-button, .email-row-action, .email-icon-button { font: inherit; transition: color var(--motion-fast) var(--ease-standard), background-color var(--motion-fast) var(--ease-standard), border-color var(--motion-fast) var(--ease-standard); }
.email-primary-action { display: inline-flex; width: 100%; min-height: 40px; align-items: center; justify-content: center; gap: 8px; padding: 8px 12px; border: 1px solid var(--color-action); border-radius: 9px; background: var(--color-action); color: var(--color-on-action); cursor: pointer; font-size: 14px; font-weight: 600; line-height: 1.5; }
.email-primary-action--secondary { margin-top: 10px; }
html.mr-console-theme .email-page .email-primary-action.email-primary-action--quote-ready { border-color: var(--color-border); background: var(--color-surface); color: var(--color-text-secondary); }
.email-primary-action:disabled { cursor: not-allowed; opacity: .55; }
.email-spinner { width: 14px; height: 14px; flex: none; border: 2px solid currentColor; border-right-color: transparent; border-radius: 50%; animation: email-spin .75s linear infinite; }
.email-quotes { display: grid; min-width: 0; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 12px; margin-top: 20px; }
.email-quote-card { display: grid; min-width: 0; min-height: 76px; grid-template-columns: 32px minmax(0, 1fr) auto; align-items: center; gap: 10px; padding: 14px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface); color: var(--color-text-primary); cursor: pointer; text-align: left; transition: border-color var(--motion-fast) var(--ease-standard), background-color var(--motion-fast) var(--ease-standard); }
.email-quote-card.is-selected { border-color: var(--color-primary); background: var(--color-primary-soft); }
.email-quote-card__icon { display: grid; width: 32px; height: 32px; place-items: center; border-radius: 9px; background: var(--color-surface-soft); color: var(--color-primary); }
.email-quote-card > span:nth-child(2) { display: grid; min-width: 0; gap: 4px; }
.email-quote-card strong { font-size: 14px; font-weight: 600; line-height: 1.5; }
.email-quote-card small { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.email-empty-inline { display: flex; min-height: 96px; align-items: center; justify-content: center; gap: 10px; margin-top: 20px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface); color: var(--color-text-secondary); font-size: 14px; }

.email-live-order, .email-recent, .email-orders { min-width: 0; margin-top: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.email-live-order { padding: 20px; }
.email-live-order__actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.email-status { display: inline-flex; min-height: 25px; align-items: center; padding: 3px 8px; border-radius: 6px; font-size: 12px; font-weight: 600; line-height: 1.5; white-space: nowrap; }
.email-status.badge-success { background: var(--color-success-soft); color: var(--color-success); }
.email-status.badge-danger { background: var(--color-danger-soft); color: var(--color-danger); }
.email-status.badge-warning { background: var(--color-warning-soft); color: var(--color-warning); }
.email-status.badge-info { background: var(--color-info-soft); color: var(--color-info); }
.email-secondary-button { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 6px; padding: 7px 11px; border: 1px solid var(--color-border); border-radius: 9px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; font-size: 14px; font-weight: 550; line-height: 1.5; }
.email-icon-button { display: grid; width: 36px; height: 36px; flex: none; place-items: center; border: 1px solid var(--color-border); border-radius: 9px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; }
.email-live-order__summary { display: grid; min-width: 0; grid-template-columns: minmax(0, 1fr) minmax(110px, .32fr) minmax(170px, .45fr); gap: 0; margin-top: 20px; padding-block: 18px; border-block: 1px solid var(--color-border-subtle); }
.email-live-order__summary > div { display: flex; min-width: 0; flex-wrap: wrap; align-content: start; align-items: center; gap: 7px 9px; padding-inline: 20px; }
.email-live-order__summary > div:first-child { padding-left: 0; }
.email-live-order__summary > div:last-child { padding-right: 0; }
.email-live-order__summary > div + div { border-left: 1px solid var(--color-border-subtle); }
.email-live-order__summary > div > span:first-child { width: 100%; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.email-live-order__summary strong { min-width: 0; color: var(--color-text-primary); font-family: var(--font-mono, ui-monospace, monospace); font-size: 16px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-live-order__summary small { color: var(--color-text-secondary); font-size: 13px; }
.email-live-order__summary .email-live-order__code { color: var(--color-primary); font-size: 24px; font-weight: 650; font-variant-numeric: tabular-nums; letter-spacing: .025em; line-height: 1.2; }
.email-inbox { min-width: 0; margin-top: 18px; }
.email-inbox > header { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; }
.email-inbox > header > div { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.email-inbox h3 { margin: 0; color: var(--color-text-primary); font-size: 15px; font-weight: 600; line-height: 1.5; }
.email-inbox > header span { display: inline-flex; min-height: 24px; align-items: center; padding: 2px 7px; border-radius: 6px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 12px; }
.email-inbox > header small { color: var(--color-text-secondary); font-size: 12px; }
.email-inbox__empty { display: flex; min-height: 108px; align-items: center; justify-content: center; gap: 10px; color: var(--color-text-secondary); font-size: 14px; }
.email-message-list { display: grid; min-width: 0; gap: 0; margin-top: 10px; }
.email-message { min-width: 0; padding: 16px 0; }
.email-message + .email-message { border-top: 1px solid var(--color-border-subtle); }
.email-message > header { display: flex; min-width: 0; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 8px 16px; }
.email-message > header > div { display: grid; min-width: 0; gap: 3px; }
.email-message strong { color: var(--color-text-primary); font-size: 14px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-message small, .email-message time { color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.email-message > p { margin: 9px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.6; overflow-wrap: anywhere; }
.email-message__code { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 12px; }
.email-message__code > span { color: var(--color-text-secondary); font-size: 12px; }
.email-message__code code { max-width: 100%; padding: 4px 8px; border-radius: 7px; background: var(--color-primary-soft); color: var(--color-primary); font-size: 18px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.email-message details { margin-top: 12px; }
.email-message summary { width: fit-content; color: var(--color-primary); cursor: pointer; font-size: 13px; font-weight: 550; line-height: 1.6; }
.email-message pre { max-width: 100%; margin: 12px 0 0; padding: 14px; border-radius: 10px; background: var(--color-surface-soft); color: var(--color-text-secondary); white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; font-size: 14px; line-height: 1.65; }

.email-recent, .email-orders { overflow: hidden; }
.email-recent__header { padding: 18px 20px; }
.email-recent__header > div:last-child { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.email-text-button { display: inline-flex; min-height: 36px; align-items: center; gap: 6px; padding: 7px 8px; border: 0; background: transparent; color: var(--color-primary); cursor: pointer; font-size: 14px; font-weight: 550; line-height: 1.5; }
.email-records, .email-orders__table { max-width: 100%; min-width: 0; overflow-x: auto; overscroll-behavior-x: contain; }
.email-records__table { width: 100%; min-width: 1120px; border-collapse: collapse; text-align: left; }
.email-records__head { background: var(--color-surface-soft); color: var(--color-text-secondary); }
.email-records__head th { padding: 12px 16px; font-size: 12px; font-weight: 600; line-height: 1.5; white-space: nowrap; }
.email-records__head th:first-child, .email-record-row > td:first-child { padding-left: 20px; }
.email-records__head th:last-child, .email-record-row > td:last-child { padding-right: 20px; }
.email-record-row { color: var(--color-text-secondary); }
.email-record-row + .email-record-row { border-top: 1px solid var(--color-border-subtle); }
.email-record-row > td { padding: 12px 16px; font-size: 14px; line-height: 1.5; vertical-align: middle; white-space: nowrap; }
.email-record-row > td:first-child { width: 252px; min-width: 220px; }
.email-record-row__address { display: inline-flex; min-width: 260px; max-width: 400px; align-items: center; gap: 8px; }
.email-record-row__address code { min-width: 0; color: var(--color-text-primary); overflow-wrap: anywhere; white-space: normal; }
.email-record-row code { font-family: var(--font-mono, ui-monospace, monospace); font-size: 13px; }
.email-record-row__price { font-variant-numeric: tabular-nums; }
.email-row-action { display: inline-flex; min-height: 32px; align-items: center; justify-content: center; padding: 5px 10px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; font-size: 13px; font-weight: 550; line-height: 1.5; }
.email-recent__empty, .email-orders__state { display: flex; min-height: 116px; align-items: center; justify-content: center; gap: 10px; color: var(--color-text-secondary); font-size: 14px; }
.email-orders__filters { display: grid; min-width: 0; grid-template-columns: minmax(200px, 1fr) minmax(170px, 240px) auto auto; align-items: end; gap: 12px; padding: 20px; }
.email-orders__filters > label { display: grid; min-width: 0; gap: 6px; color: var(--color-text-secondary); font-size: 12px; font-weight: 550; line-height: 1.5; }
.email-filter-status { min-width: 0; }
.email-filter-input { position: relative; min-width: 0; }
.email-filter-input :deep(svg) { position: absolute; top: 50%; left: 11px; color: var(--color-text-muted); transform: translateY(-50%); pointer-events: none; }
.email-filter-input input { width: 100%; min-width: 0; min-height: 36px; padding: 7px 11px 7px 36px; border: 1px solid var(--color-border); border-radius: 9px; background: var(--color-surface); color: var(--color-text-primary); font: inherit; font-size: 14px; line-height: 1.5; }
.email-filter-input input::placeholder { color: var(--color-text-muted); }
.email-filter-input input:focus-visible { border-color: var(--color-primary); outline: 2px solid var(--color-primary); outline-offset: 2px; }
.email-orders__search { width: auto; min-width: 82px; min-height: 36px; }
.email-orders__reset { min-height: 36px; }
.email-orders__pagination { padding: 0 4px; }
.email-page :is(button, input, summary, [tabindex]):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.email-page :is(.email-records, .email-orders__table):focus-visible { outline-offset: -3px; }
.is-spinning { animation: email-spin .8s linear infinite; }
@keyframes email-spin { to { transform: rotate(360deg); } }

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .email-step--confirm { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(var(--glass-blur)); backdrop-filter: blur(var(--glass-blur)); }
}
@media (hover: hover) and (pointer: fine) {
  .email-channel-card:hover, .email-quote-card:hover { border-color: var(--color-primary-border); background: var(--color-surface-soft); }
  .email-channel-card.is-selected:hover, .email-quote-card.is-selected:hover { background: var(--color-primary-soft); }
  html.mr-console-theme .email-page .email-primary-action.email-primary-action--quote-ready:hover { border-color: var(--color-border-strong); background: var(--color-surface-soft); }
  .email-secondary-button:hover, .email-icon-button:hover, .email-row-action:hover { border-color: var(--color-primary-border); background: var(--color-surface-soft); color: var(--color-primary); }
  .email-text-button:hover { background: var(--color-primary-soft); }
  .email-record-row:hover { background: var(--color-surface-soft); }
}
@media (max-width: 1399px) {
  .email-config__selection { grid-template-columns: minmax(0, 1fr); }
  .email-config__selection .email-step__header { min-height: 0; }
  .email-config__selection > .email-step + .email-step { border-top: 1px solid var(--color-border-subtle); border-left: 0; }
}
@media (max-width: 1199px) {
  .email-config__grid { grid-template-columns: minmax(0, 1fr); }
  .email-step--confirm { position: static; }
  .email-config__selection { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .email-config__selection > .email-step + .email-step { border-top: 0; border-left: 1px solid var(--color-border-subtle); }
  .email-config__selection .email-step__header { min-height: 68px; }
  .email-orders__filters { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .email-orders__search, .email-orders__reset { width: 100%; }
  .email-live-order__summary { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 16px 0; }
  .email-live-order__summary > div:first-child { grid-column: 1 / -1; padding: 0 0 16px; border-bottom: 1px solid var(--color-border-subtle); }
  .email-live-order__summary > div:nth-child(2) { padding-left: 0; border-left: 0; }
}
@media (max-width: 639px) {
  .email-hero__copy { min-width: 0; flex-basis: 100%; }
  .email-hero__highlights { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .email-hero__slogan { margin-top: 0; }
  .email-config__selection { grid-template-columns: minmax(0, 1fr); }
  .email-config__selection > .email-step + .email-step { border-top: 1px solid var(--color-border-subtle); border-left: 0; }
  .email-config__selection .email-step__header { min-height: 0; }
  .email-step { padding: 16px; }
  .email-config__grid { gap: 16px; }
  .email-channel-card { grid-template-columns: 15px 28px minmax(0, 1fr) auto; gap: 8px; padding: 10px; }
  .email-channel-card__icon { width: 28px; height: 28px; }
  .email-live-order { padding: 16px; }
  .email-live-order__summary > div { padding-inline: 12px; }
  .email-live-order__summary strong { font-size: 14px; }
  .email-live-order__summary .email-live-order__code { font-size: 22px; }
  .email-live-order__actions { width: 100%; }
  .email-recent__header { padding: 16px; }
  .email-recent__header > div:last-child { width: 100%; justify-content: space-between; }
  .email-orders__filters { gap: 12px; padding: 16px; }
  .email-orders__filters > label, .email-filter-status { grid-column: 1 / -1; }
  .email-tabs__refresh { margin-left: 0; }
  .email-inbox > header > small { flex-basis: 100%; }
}
@media (pointer: coarse) {
  .email-tabs__refresh, .email-icon-button { width: 40px; height: 40px; }
  .email-secondary-button, .email-row-action, .email-text-button, .email-filter-input input, .email-orders__search, .email-orders__reset { min-height: 40px; }
}
@media (prefers-reduced-motion: reduce) {
  .email-page :deep(*) { transition: none; }
  .email-spinner, .is-spinning { animation: none; }
}
@media (prefers-reduced-transparency: reduce) {
  .email-step--confirm { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}
@media (forced-colors: active) {
  .email-config__selection, .email-step--confirm, .email-live-order, .email-recent, .email-orders, .email-channel-card, .email-quote-card { border-color: CanvasText; background: Canvas; color: CanvasText; box-shadow: none; -webkit-backdrop-filter: none; backdrop-filter: none; }
  .email-channel-card.is-selected, .email-quote-card.is-selected { border-color: Highlight; }
  .email-primary-action { border-color: ButtonText; background: ButtonFace; color: ButtonText; }
  .email-page :is(button, input, summary, [tabindex]):focus-visible { outline-color: Highlight; }
}
</style>
