<template>
  <div
    class="public-support"
    :class="{
      'gateway-public prism-surface': mode !== 'console',
      'public-support--interactive': mode !== 'auth',
      'public-support--console': mode === 'console',
      'public-support--quiet': quietMode
    }"
    @keydown.esc="handleEscape"
  >
    <div ref="dock" class="public-support__dock">
      <button
        ref="trigger"
        class="public-support__trigger"
        :class="{ 'is-dragging': dragging, 'is-patrolling': patrolling, 'is-patrol-paused': paused }"
        :style="triggerStyle"
        type="button"
        :aria-label="t('publicSupport.title')"
        :aria-describedby="hasUnreadSupportReply ? replyNoticeId : undefined"
        :aria-expanded="isOpen"
        :aria-controls="isOpen ? panelId : undefined"
        aria-haspopup="dialog"
        data-testid="public-support-trigger"
        @click="togglePanel"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerEnd"
        @pointercancel="onPointerEnd"
        @lostpointercapture="onPointerEnd"
        @pointerleave="onPointerLeave"
      >
        <SupportMascot class="public-support__mascot" data-testid="public-support-mascot" />
        <span class="public-support__trigger-label">{{ t('publicSupport.title') }}</span>
        <span v-if="showReplyBadge" class="public-support__reply-dot" data-testid="public-support-reply-dot" aria-hidden="true" />
        <span
          v-if="showReplyBubble"
          class="public-support__reply-notice"
          :class="{ 'is-aligned-end': replyNoticeAlignEnd }"
          data-testid="public-support-reply-notice"
          aria-hidden="true"
        >{{ t('publicSupport.replyNotification') }}</span>
        <span
          v-else-if="speech && !hasUnreadSupportReply"
          class="public-support__speech"
          :class="{ 'is-below': speech.below, 'is-aligned-end': speech.alignEnd }"
          data-testid="public-support-speech"
          aria-hidden="true"
        >{{ speechText }}</span>
      </button>
      <span v-if="hasUnreadSupportReply" :id="replyNoticeId" class="sr-only" role="status" aria-live="polite" aria-atomic="true" data-testid="public-support-reply-status">{{ t('publicSupport.replyNotification') }}</span>
    </div>

    <section
      v-if="isOpen"
      :id="panelId"
      class="public-support__panel"
      :class="{ 'public-support__panel--chat': activeView === 'chat', 'public-support__panel--chat-ended': activeView === 'chat' && chatEnded }"
      :style="panelStyle"
      role="dialog"
      :aria-labelledby="titleId"
      data-testid="public-support-panel"
    >
      <div class="public-support__chrome">
        <header class="public-support__header">
          <span class="public-support__mark" aria-hidden="true">
            <SupportMascot />
          </span>
          <div>
            <div class="public-support__identity-line">
              <h2 :id="titleId" ref="heading" tabindex="-1">{{ t('publicSupport.title') }}</h2>
              <SupportChatAvailabilityBadge v-if="activeView === 'chat'" :availability="availability" />
            </div>
            <p>{{ t(descriptionKey) }}</p>
          </div>
          <button class="public-support__close" type="button" :aria-label="t('common.close')" @click="closePanel()">
            <Icon name="x" size="md" aria-hidden="true" />
          </button>
        </header>
        <div v-if="chatEnabled" class="public-support__views" role="group" :aria-label="t('publicSupport.title')">
          <button type="button" :aria-pressed="activeView === 'chat'" data-testid="public-support-chat-view" @click="view = 'chat'">
            <Icon name="chat" size="sm" aria-hidden="true" />{{ t('supportChat.title') }}
            <span v-if="hasUnreadSupportReply && activeView === 'faq'" class="public-support__view-unread" data-testid="public-support-chat-unread" aria-hidden="true" />
          </button>
          <button type="button" :aria-pressed="activeView === 'faq'" data-testid="public-support-faq-view" @click="view = 'faq'">
            <Icon name="book" size="sm" aria-hidden="true" />{{ t('publicSupport.faqTitle') }}
          </button>
        </div>
      </div>
      <SupportLiveChat
        v-if="activeView === 'chat'"
        :key="chatAccountId ?? 'guest'"
        :account-id="chatAccountId"
        :access-token="authStore.token ?? undefined"
        :state="chatDraft"
        @closed-state-change="chatEnded = $event"
        @latest-reply-visible="recordVisibleReply"
      />
      <div v-else class="public-support__content">
        <div class="public-support__search">
          <label :for="searchId" class="sr-only">{{ t('publicSupport.search') }}</label>
          <Icon name="search" size="sm" aria-hidden="true" />
          <input
            :id="searchId"
            v-model="query"
            type="search"
            autocomplete="off"
            maxlength="120"
            :placeholder="t('publicSupport.search')"
          />
        </div>
        <div v-if="docUrl || showModelPlaza" class="public-support__links">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">
            <Icon name="book" size="sm" aria-hidden="true" />{{ t('publicSupport.documentation') }}
          </a>
          <RouterLink v-if="showModelPlaza" to="/model-plaza" @click="closePanel()">
            <Icon name="grid" size="sm" aria-hidden="true" />{{ t('publicSupport.modelPlaza') }}
          </RouterLink>
        </div>
        <h3>{{ t('publicSupport.faqTitle') }}</h3>
        <p class="public-support__result" role="status">{{ searchStatus }}</p>
        <div v-if="matchingFaqs.length" class="public-support__faqs">
          <details v-for="faq in matchingFaqs" :key="faq.id">
            <summary>
              {{ faq.question }}
              <Icon name="chevronDown" size="sm" aria-hidden="true" />
            </summary>
            <p>{{ faq.answer }}</p>
            <p v-if="faq.id === 'baseUrl' && openAiBase" class="public-support__endpoint">
              {{ t('publicSupport.openAiBase') }}
              <code>{{ openAiBase }}</code>
            </p>
          </details>
        </div>
        <div class="public-support__contact">
          <h3>{{ t('publicSupport.contactTitle') }}</h3>
          <p v-if="contactInfo" class="public-support__contact-text">{{ contactInfo }}</p>
          <div v-if="telegramUrl" class="public-support__links">
            <a :href="telegramUrl" target="_blank" rel="noopener noreferrer">
              <Icon name="externalLink" size="sm" aria-hidden="true" />{{ t('publicSupport.telegram') }}
            </a>
          </div>
          <p v-if="!contactInfo && !telegramUrl">{{ t('publicSupport.noContact') }}</p>
        </div>
      </div>
      <footer class="public-support__footer">
        <div class="public-support__utilities">
          <div v-if="showQuietMode" class="public-support__quiet">
            <Toggle
              class="public-support__quiet-switch"
              size="sm"
              :model-value="quietMode"
              :label="t('publicSupport.quietMode')"
              :aria-describedby="quietHintId"
              @update:model-value="setQuietMode"
            />
            <span class="public-support__quiet-title">{{ t('publicSupport.quietMode') }}</span>
          </div>
          <RouterLink class="public-support__ticket" :to="ticketRoute" @click="closePanel()">
            {{ authStore.isAuthenticated ? t('publicSupport.ticket') : t('publicSupport.loginForTicket') }}
            <Icon name="arrowRight" size="sm" aria-hidden="true" />
          </RouterLink>
        </div>
        <p v-if="showQuietMode" :id="quietHintId" class="public-support__quiet-hint">{{ t('publicSupport.quietModeHint') }}</p>
      </footer>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { buildTelegramSupportUrl } from '@/utils/telegramSupport'
import { sanitizeUrl } from '@/utils/url'
import SupportMascot from './SupportMascot.vue'
import SupportLiveChat from './SupportLiveChat.vue'
import { createSupportChatDraft } from './supportChatDraft'
import SupportChatAvailabilityBadge from './SupportChatAvailabilityBadge.vue'
import { useVisitorSupportAvailability } from './useSupportChatAvailability'
import { useSupportChatPolling } from './useSupportChatThread'
import { accountSupportChatAPI, visitorSupportChatAPI, type SupportChatDetail } from '@/api/supportChat'
import { useSupportLauncher, type SupportLauncherMode } from './useSupportLauncher'
import '@/styles/public-gateway.css'

const props = defineProps<{ mode: SupportLauncherMode }>()

const FAQ_IDS = ['apiKey', 'baseUrl', 'pricing', 'access', 'payment'] as const
const id = useId()
const panelId = `public-support-panel-${id}`
const replyNoticeId = `public-support-reply-notice-${id}`
const titleId = `public-support-title-${id}`
const searchId = `public-support-search-${id}`
const quietHintId = `public-support-quiet-hint-${id}`
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const settings = computed(() => appStore.cachedPublicSettings)
const docUrl = computed(() => sanitizeUrl(settings.value?.doc_url ?? ''))
const telegramUrl = computed(() => buildTelegramSupportUrl(settings.value?.telegram_support_username))
const contactInfo = computed(() => settings.value?.contact_info?.trim() ?? '')
const showModelPlaza = computed(() => settings.value?.model_plaza_enabled === true &&
  (authStore.isAuthenticated || settings.value.model_plaza_require_auth !== true))
const openAiBase = computed(() => {
  const configured = settings.value?.api_base_url?.trim()
  const address = sanitizeUrl(configured || window.location.origin)
  if (!address) return ''
  const url = new URL(address)
  if (url.username || url.password || url.search || url.hash) return ''
  const path = url.pathname.replace(/\/+$/, '')
  return `${url.origin}${/\/v1$/i.test(path) ? path : `${path}/v1`}`
})
const ticketRoute = computed(() => authStore.isAuthenticated
  ? '/tickets'
  : { path: '/login', query: { redirect: '/tickets' } })

const isOpen = ref(false)
const view = ref<'chat' | 'faq'>('chat')
const chatEnabled = computed(() => !appStore.backendModeEnabled)
const activeView = computed(() => chatEnabled.value ? view.value : 'faq')
const chatAccountId = computed(() => authStore.isAuthenticated ? authStore.user?.id : undefined)
const chatDraft = ref(createSupportChatDraft())
const chatEnded = ref(false)
const unreadSupportReply = ref<{ conversationID: number; messageID: number } | null>(null)
let visibleConversationID: number | null = null
let lastVisibleAdminReplyID = 0
watch(chatAccountId, () => {
  chatDraft.value = createSupportChatDraft()
  unreadSupportReply.value = null
  visibleConversationID = null
  lastVisibleAdminReplyID = 0
}, { flush: 'sync' })
const availability = useVisitorSupportAvailability(() => isOpen.value && activeView.value === 'chat')
const descriptionKey = computed(() => activeView.value === 'faq' ? 'publicSupport.description' :
  availability.value === 'offline' ? 'supportChat.offlineDescription' : 'supportChat.visitorDescription')
const query = ref('')
const trigger = ref<HTMLButtonElement | null>(null)
const heading = ref<HTMLHeadingElement | null>(null)
const dock = ref<HTMLElement | null>(null)
const {
  dragging, patrolling, paused, triggerStyle, panelStyle, speech, onPointerDown, onPointerMove,
  onPointerEnd, onPointerLeave, acceptsClick, showQuietMode, quietMode, setQuietMode
} = useSupportLauncher(dock, trigger, isOpen, props.mode, () => void closePanel(false))
const replyNoticeAlignEnd = ref(false)
const hasUnreadSupportReply = computed(() => unreadSupportReply.value !== null && !(isOpen.value && activeView.value === 'chat'))
const showReplyBadge = computed(() => hasUnreadSupportReply.value && !isOpen.value)
const showReplyBubble = computed(() => showReplyBadge.value && !quietMode.value)

function alignReplyNotice() {
  const rect = trigger.value?.getBoundingClientRect()
  const viewportWidth = window.visualViewport?.width ?? window.innerWidth
  if (rect) replyNoticeAlignEnd.value = rect.left + rect.width / 2 > viewportWidth / 2
}

watch(triggerStyle, () => { void nextTick(alignReplyNotice) }, { flush: 'post' })

function recordVisibleReply(cursor: { conversationID: number | null; messageID: number | null }) {
  if (cursor.conversationID === null) return
  if (visibleConversationID !== cursor.conversationID) {
    visibleConversationID = cursor.conversationID
    lastVisibleAdminReplyID = cursor.messageID ?? 0
    unreadSupportReply.value = null
    return
  }
  if (cursor.messageID !== null) {
    lastVisibleAdminReplyID = Math.max(lastVisibleAdminReplyID, cursor.messageID)
    if (unreadSupportReply.value?.conversationID === cursor.conversationID && unreadSupportReply.value.messageID <= lastVisibleAdminReplyID) {
      unreadSupportReply.value = null
    }
  }
}

async function pollForSupportReply(signal: AbortSignal) {
  const accountId = chatAccountId.value
  let detail: SupportChatDetail | null
  if (accountId) {
    const token = authStore.token
    if (!token) return { idle: true }
    detail = await accountSupportChatAPI.get(token, {}, signal)
    if (signal.aborted) return
    if (detail && (detail.conversation.participant_type !== 'account' || detail.conversation.account_user_id !== accountId)) return { idle: true }
  } else {
    detail = await visitorSupportChatAPI.get({}, signal)
    if (signal.aborted) return
  }

  if (!detail) {
    chatDraft.value.conversationID = null
    visibleConversationID = null
    lastVisibleAdminReplyID = 0
    unreadSupportReply.value = null
    return { idle: true }
  }

  const conversationID = detail.conversation.id
  if (chatDraft.value.conversationID !== conversationID) chatDraft.value.conversationID = conversationID
  const latestAdminReply = detail.messages.slice().reverse().find(message => message.sender === 'admin')
  if (visibleConversationID !== conversationID) {
    visibleConversationID = conversationID
    lastVisibleAdminReplyID = latestAdminReply?.id ?? 0
    unreadSupportReply.value = null
    return { idle: false }
  }
  if (latestAdminReply && latestAdminReply.id > lastVisibleAdminReplyID) {
    unreadSupportReply.value = { conversationID, messageID: latestAdminReply.id }
    void nextTick(alignReplyNotice)
  }
  return { idle: false }
}

useSupportChatPolling(
  () => chatDraft.value.conversationID !== null && chatEnabled.value && (!isOpen.value || activeView.value !== 'chat'),
  pollForSupportReply,
  15_000
)

const speechText = computed(() => {
  if (!speech.value) return ''
  const lines = [
    t('publicSupport.mascotSpeech.stretch'),
    t('publicSupport.mascotSpeech.view'),
    t('publicSupport.mascotSpeech.back'),
    t('publicSupport.mascotSpeech.rest')
  ]
  return lines[speech.value.line % lines.length]
})

function normalize(text: string) {
  return text.normalize('NFKC').toLowerCase()
}

const matchingFaqs = computed(() => {
  const terms = normalize(query.value).trim().split(/\s+/u).filter(Boolean)
  return FAQ_IDS.map((id) => {
    const question = t(`publicSupport.faq.${id}.question`)
    const answer = id === 'pricing' && !showModelPlaza.value
      ? t('publicSupport.pricingUnavailable')
      : t(`publicSupport.faq.${id}.answer`)
    const searchText = normalize(`${question} ${answer} ${t(`publicSupport.faq.${id}.keywords`)}`)
    return { id, question, answer, searchText }
  }).filter(({ searchText }) => terms.every((term) => searchText.includes(term)))
})

const searchStatus = computed(() => {
  if (!query.value.trim()) return ''
  return matchingFaqs.value.length
    ? t('publicSupport.matches', matchingFaqs.value.length)
    : t('publicSupport.noMatches')
})

async function closePanel(restoreFocus = true) {
  isOpen.value = false
  query.value = ''
  await nextTick()
  if (restoreFocus && !isOpen.value) trigger.value?.focus({ preventScroll: true })
}

async function togglePanel(event: MouseEvent) {
  if (!acceptsClick(event)) return
  if (isOpen.value) return closePanel()
  isOpen.value = true
  await nextTick()
  heading.value?.focus({ preventScroll: true })
}

function handleEscape(event: KeyboardEvent) {
  if (!isOpen.value || event.isComposing || event.keyCode === 229) return
  event.stopPropagation()
  event.preventDefault()
  void closePanel()
}
</script>

<style scoped>
.public-support {
  --support-edge: max(1rem, env(safe-area-inset-right));
  --support-bottom: max(1rem, env(safe-area-inset-bottom));
  /* Same launcher size on home, sign-in and all enabled console routes. */
  --support-mascot-size: 4.625rem;
  --support-label-height: 1.4rem;
  position: fixed;
  right: var(--support-edge);
  bottom: var(--support-bottom);
  z-index: 45;
  background: transparent;
  pointer-events: none;
  color: var(--color-text-primary);
  font-size: 0.875rem;
  line-height: 1.5;
}

.public-support--console {
  --support-edge: max(1rem, env(safe-area-inset-right), calc(var(--console-main-inset-right, 0px) + var(--console-shell-edge, 0px)));
  --support-bottom: calc(var(--console-dock-clearance, 0px) + max(1rem, var(--console-fixed-actions-gap, 0px)));
  --prism-panel: var(--color-surface-raised);
  --prism-link: var(--color-primary);
  --prism-action: var(--color-action);
  --prism-primary-hover: var(--color-action-hover);
  --prism-on-primary: var(--color-on-action);
  --prism-mint: var(--color-primary);
  --prism-shadow-color: color-mix(in srgb, var(--color-text-primary) 16%, transparent);
}

.public-support__dock {
  width: max-content;
}

.public-support__trigger {
  position: relative;
  display: grid;
  min-width: var(--support-mascot-size);
  min-height: var(--support-mascot-size);
  justify-items: center;
  align-content: center;
  border-radius: 0.875rem;
  cursor: pointer;
  pointer-events: auto;
  user-select: none;
}

.public-support--interactive .public-support__trigger {
  touch-action: none;
}

@media (any-pointer: fine) {
  .public-support--interactive .public-support__trigger {
    cursor: grab;
  }

  .public-support--interactive .public-support__trigger.is-dragging {
    cursor: grabbing;
  }
}

.public-support__mascot {
  width: var(--support-mascot-size);
  height: var(--support-mascot-size);
  filter: drop-shadow(0 4px 5px var(--prism-shadow-color));
}

.public-support__reply-dot {
  position: absolute;
  top: 0.25rem;
  right: 0.25rem;
  width: 0.75rem;
  height: 0.75rem;
  border: 2px solid var(--prism-panel);
  border-radius: 50%;
  background: var(--color-danger);
}

.public-support__reply-notice {
  --speech-tip-edge: 1.25rem;
  position: absolute;
  bottom: calc(100% + 0.5rem);
  left: 0;
  width: max-content;
  max-width: min(16rem, calc(100vw - 2rem));
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--color-border-strong);
  border-radius: 0.625rem;
  background: var(--color-surface-overlay);
  box-shadow: var(--shadow-sm);
  color: var(--color-text-primary);
  font-size: 0.8125rem;
  font-weight: 600;
  line-height: 1.4;
  text-align: start;
  overflow-wrap: anywhere;
  pointer-events: none;
}
.public-support__reply-notice.is-aligned-end { right: 0; left: auto; }

.public-support__reply-notice::after {
  position: absolute;
  left: var(--speech-tip-edge);
  bottom: -4px;
  width: 7px;
  height: 7px;
  border-right: 1px solid var(--color-border-strong);
  border-bottom: 1px solid var(--color-border-strong);
  background: inherit;
  content: '';
  transform: rotate(45deg);
}
.public-support__reply-notice.is-aligned-end::after { right: var(--speech-tip-edge); left: auto; }

.public-support__trigger-label {
  border: 1px solid var(--color-border);
  border-radius: 999px;
  padding: 0.125rem 0.5rem;
  background: var(--prism-panel);
  box-shadow: var(--shadow-xs);
  color: var(--color-text-primary);
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.public-support__trigger:hover .public-support__trigger-label,
.public-support__trigger[aria-expanded='true'] .public-support__trigger-label {
  border-color: var(--color-primary-border);
  color: var(--prism-link);
}

.public-support__speech {
  --speech-tip-edge: 1.25rem;
  position: absolute;
  bottom: calc(100% + 0.5rem);
  left: 0;
  width: max-content;
  max-width: 12rem;
  padding: 0.375rem 0.625rem;
  border: 1px solid var(--color-border-strong);
  border-radius: 0.625rem;
  background: var(--color-surface-overlay);
  box-shadow: var(--shadow-sm);
  color: var(--color-text-primary);
  font-size: 0.8125rem;
  font-weight: 500;
  text-align: start;
  overflow-wrap: anywhere;
  pointer-events: none;
}

.public-support__speech.is-aligned-end {
  right: 0;
  left: auto;
}

.public-support__speech.is-below {
  top: calc(100% + 0.5rem);
  bottom: auto;
}

.public-support__speech::after {
  position: absolute;
  bottom: -4px;
  left: var(--speech-tip-edge);
  width: 7px;
  height: 7px;
  border-right: 1px solid var(--color-border-strong);
  border-bottom: 1px solid var(--color-border-strong);
  background: inherit;
  content: '';
  transform: rotate(45deg);
}

.public-support__speech.is-aligned-end::after {
  right: var(--speech-tip-edge);
  left: auto;
}

.public-support__speech.is-below::after {
  top: -4px;
  bottom: auto;
  transform: rotate(225deg);
}

.public-support :is(button, a, input, summary, h2):focus-visible {
  outline: 2px solid var(--prism-link);
  outline-offset: 2px;
}

.public-support__panel {
  position: fixed;
  right: 0;
  bottom: calc(var(--support-bottom) + var(--support-mascot-size) + var(--support-label-height) + 0.625rem);
  display: flex;
  --support-chat-gutter: 1rem;
  width: min(26rem, calc(100vw - var(--support-edge) - max(1rem, env(safe-area-inset-left))));
  max-height: min(38rem, calc(100vh - var(--support-bottom) - var(--support-mascot-size) - var(--support-label-height) - 1.5rem));
  max-height: min(38rem, calc(100dvh - var(--support-bottom) - var(--support-mascot-size) - var(--support-label-height) - 1.5rem));
  flex-direction: column;
  overflow: hidden;
  pointer-events: auto;
  border: 1px solid var(--color-border-strong);
  border-radius: 1rem;
  background: var(--color-surface-overlay);
  box-shadow: var(--shadow-overlay);
}

.public-support__panel--chat {
  height: 36rem;
  overflow-y: auto;
  overscroll-behavior: contain;
}
.public-support__panel--chat-ended { height: auto; }
.public-support__panel--chat :deep(.support-live-chat) { min-height: 11rem; }
.public-support__panel--chat-ended :deep(.support-live-chat) { flex: 0 1 auto; min-height: 0; }

.public-support__chrome,
.public-support__footer { flex-shrink: 0; }

.public-support__chrome {
  padding: 0.75rem var(--support-chat-gutter);
  border-bottom: 1px solid var(--color-border);
  background: var(--color-surface-overlay);
}

.public-support__views {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.25rem;
  margin-top: 0.625rem;
  padding: 0.1875rem;
  border: 1px solid var(--color-border);
  border-radius: 0.625rem;
  background: var(--color-surface-soft);
}

.public-support__views button {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 2.25rem;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  border: 1px solid transparent;
  border-radius: 0.4375rem;
  padding: 0.25rem 0.375rem;
  color: var(--color-text-secondary);
  font-weight: 550;
  overflow-wrap: anywhere;
}
.public-support__views button > svg { flex-shrink: 0; }
.public-support__view-unread {
  position: absolute;
  top: 0.375rem;
  right: 0.5rem;
  width: 0.625rem;
  height: 0.625rem;
  border: 2px solid var(--color-surface-overlay);
  border-radius: 50%;
  background: var(--color-danger);
}
.public-support__views button:hover { color: var(--color-text-primary); }
.public-support__views button[aria-pressed='true'] {
  background: var(--color-surface-overlay);
  border-color: var(--color-border);
  box-shadow: var(--shadow-xs);
  color: var(--prism-link);
  font-weight: 650;
}

.public-support__header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.625rem;
}

.public-support__identity-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.125rem 0.5rem;
}

.public-support__mark,
.public-support__close {
  display: grid;
  width: 2.75rem;
  height: 2.75rem;
  place-items: center;
  border-radius: 0.625rem;
}

.public-support__mark {
  width: 2.25rem;
  height: 2.25rem;
  background: var(--color-primary-soft);
  color: var(--prism-link);
}

.public-support__mark svg {
  width: 1.875rem;
  height: 1.875rem;
}

.public-support__close:hover {
  background: var(--color-surface-raised);
}

.public-support h2 {
  width: fit-content;
  font-size: 1.0625rem;
  font-weight: 700;
}

.public-support h3 {
  font-size: 0.875rem;
  font-weight: 650;
}

.public-support__header p,
.public-support__result,
.public-support__faqs p,
.public-support__contact p {
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
}

.public-support__content {
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block: 0.875rem;
  padding: 0.875rem var(--support-chat-gutter);
}

.public-support__search {
  position: relative;
  margin-bottom: 0.75rem;
}

.public-support__search > svg {
  position: absolute;
  inset: 50% auto auto 0.75rem;
  transform: translateY(-50%);
  color: var(--color-text-muted);
  pointer-events: none;
}

.public-support__search input {
  width: 100%;
  min-height: 2.75rem;
  padding: 0.375rem 0.625rem 0.375rem 2.125rem;
  border: 1px solid var(--color-border-strong);
  border-radius: 0.625rem;
  background: var(--color-surface-raised);
  font-size: 1rem;
}

.public-support__search input::placeholder {
  color: var(--color-text-muted);
}

.public-support__links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.875rem;
  margin-bottom: 0.5rem;
}

.public-support__links a {
  display: inline-flex;
  min-height: 2.25rem;
  align-items: center;
  gap: 0.375rem;
  color: var(--prism-link);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.public-support__links a:hover {
  text-decoration: underline;
  text-underline-offset: 0.2em;
}

.public-support__result:not(:empty) {
  margin-top: 0.375rem;
}

.public-support__faqs {
  margin-top: 0.375rem;
}

.public-support__faqs details:not(:last-child) {
  border-bottom: 1px solid var(--color-border);
}

.public-support__faqs summary {
  display: flex;
  min-height: 2.75rem;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  list-style: none;
  cursor: pointer;
}

.public-support__faqs summary::-webkit-details-marker {
  display: none;
}

.public-support__faqs summary:hover {
  color: var(--prism-link);
}

.public-support__faqs summary svg {
  flex-shrink: 0;
  color: var(--color-text-secondary);
}

.public-support__faqs details[open] summary svg {
  transform: rotate(180deg);
}

.public-support__faqs details p {
  padding-bottom: 0.625rem;
}

.public-support__endpoint {
  overflow-wrap: anywhere;
}

.public-support__endpoint code {
  display: block;
  margin-top: 0.25rem;
  color: var(--color-text-primary);
}

.public-support__contact {
  margin-top: 0.75rem;
  padding: 0.75rem;
  border-radius: 0.625rem;
  background: var(--color-surface-soft);
}

.public-support__contact p {
  margin-top: 0.25rem;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.public-support__contact .public-support__links {
  margin-bottom: 0;
}

.public-support__footer {
  padding: 0.0625rem var(--support-chat-gutter) 0.5rem;
  border-top: 1px solid var(--color-border);
  background: var(--color-surface-overlay);
}

.public-support__utilities {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  column-gap: 0.625rem;
}

.public-support__quiet {
  display: inline-flex;
  min-height: 2.25rem;
  align-items: center;
  gap: 0.4375rem;
}

.public-support__quiet-title { font-weight: 600; font-size: 0.8125rem; }
.public-support__quiet-hint { color: var(--color-text-secondary); font-size: 0.75rem; }
.public-support__quiet-switch { background-color: var(--color-border-strong); }
.public-support__quiet-switch[aria-checked='true'] { background-color: var(--prism-link); }

.public-support__ticket {
  display: inline-flex;
  min-height: 2.5rem;
  align-items: center;
  gap: 0.3125rem;
  margin-inline-start: auto;
  padding-inline: 0.25rem;
  border-radius: 0.375rem;
  color: var(--prism-link);
  font-size: 0.8125rem;
  font-weight: 650;
}
.public-support__ticket > svg { flex-shrink: 0; }
.public-support__ticket:hover { text-decoration: underline; text-underline-offset: 0.2em; }

@media (min-width: 1024px) and (any-hover: hover) and (any-pointer: fine) and (prefers-reduced-motion: no-preference) {
  .public-support--interactive:not(.public-support--quiet) .public-support__trigger:hover:not(.is-dragging) :deep(.support-mascot__eyes) {
    animation: support-mascot-blink 420ms ease both;
  }

  .public-support--interactive:not(.public-support--quiet) .public-support__trigger:hover:not(.is-dragging) :deep(.support-mascot__head) {
    animation: support-mascot-nod 420ms ease both;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .public-support__trigger.is-patrolling :deep(.support-mascot__foot) {
    animation: support-mascot-step 370ms ease-in-out 7;
  }

  .public-support__trigger.is-patrolling :deep(.support-mascot__foot--right) {
    animation-delay: 185ms;
  }

  .public-support__trigger.is-patrol-paused :deep(.support-mascot__foot) {
    animation-play-state: paused;
  }
}

@keyframes support-mascot-blink {
  0%, 20%, 64%, 100% { transform: scaleY(1); }
  43% { transform: scaleY(.1); }
}

@keyframes support-mascot-nod {
  0%, 100% { transform: rotate(0); }
  46% { transform: translateY(.8px) rotate(-5deg); }
}

@keyframes support-mascot-step {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-3.5px); }
}

@media (max-width: 520px) {
  .public-support__panel { --support-chat-gutter: 0.75rem; }
  .public-support__views button { min-height: 2.625rem; }
  .public-support {
    --support-label-height: 0rem;
    --support-mascot-size: 3.75rem;
  }

  .public-support__trigger-label {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
</style>
