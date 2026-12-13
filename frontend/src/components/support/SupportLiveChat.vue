<template>
  <div class="support-live-chat" :class="{ 'is-closed': conversation?.status === 'closed' }" data-testid="support-live-chat">
    <div v-if="conversation" class="support-live-chat__status" role="status">
      <SupportChatStatus :status="conversation.status" />
    </div>
    <SupportChatTranscript class="support-live-chat__history" :messages="sessionRejected ? [] : messages" self="visitor" :customer-label="accountId ? t('supportChat.sender.self') : undefined" :has-older="hasOlder && !sessionRejected" :loading-older="loadingOlder" @older="loadOlder">
      <div v-if="loading" class="support-live-chat__intro" role="status">{{ t('common.loading') }}</div>
      <div v-else-if="!readFailed" class="support-live-chat__intro">
        <span class="support-live-chat__intro-mark" aria-hidden="true"><Icon name="chatBubble" size="md" /></span>
        <strong>{{ t('supportChat.welcome') }}</strong>
        <p>{{ t('supportChat.welcomeHint') }}</p>
      </div>
    </SupportChatTranscript>
    <div class="support-live-chat__actions">
      <p v-if="errorKey || readFailed || sessionRejected" class="support-live-chat__error" role="alert">{{ t(sessionRejected ? 'supportChat.accountSessionExpired' : errorKey || 'supportChat.syncFailed') }}</p>
      <button v-if="conversation?.status === 'closed'" class="btn btn-secondary support-live-chat__new" type="button" :disabled="busy || sessionRejected || sendSeconds > 0" @click="startNew">
        {{ sendSeconds > 0 ? t('supportChat.sendCooldown', { seconds: sendSeconds }) : t('supportChat.startNew') }}
      </button>
      <SupportChatComposer v-else v-model="draft" :busy="busy" :cooldown-seconds="sendSeconds" :disabled="sessionRejected || loading || (readFailed && !conversation)" @send="send" />
      <p v-if="conversation?.status !== 'closed'" class="support-live-chat__privacy">{{ t('supportChat.privacy') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, reactive, ref, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { accountSupportChatAPI, newSupportChatMessage, supportChatErrorKey, supportChatErrorStatus, visitorSupportChatAPI, type SupportChatConversation } from '@/api/supportChat'
import { createSupportChatDraft, type SupportChatDraft } from './supportChatDraft'
import Icon from '@/components/icons/Icon.vue'
import SupportChatStatus from './SupportChatStatus.vue'
import SupportChatComposer from './SupportChatComposer.vue'
import SupportChatTranscript from './SupportChatTranscript.vue'
import { useSupportChatThread } from './useSupportChatThread'
import { useSupportChatSendCooldown } from './useSupportChatSendCooldown'

const props = defineProps<{ accountId?: number; accessToken?: string; state?: SupportChatDraft }>()
const emit = defineEmits<{ 'closed-state-change': [isClosed: boolean]; 'latest-reply-visible': [cursor: { conversationID: number | null; messageID: number | null }] }>()
const { t } = useI18n()
const sessionRejected = ref(false)
const state = props.state ?? reactive(createSupportChatDraft())
const { seconds: sendSeconds, defer: deferSend, blocked: sendBlocked } = useSupportChatSendCooldown(state)
const draft = toRef(state, 'draft')
const busy = ref(false)
const errorKey = ref('')
let sessionReady = false
const writeLifetime = new AbortController()
onBeforeUnmount(() => writeLifetime.abort())

function accountToken() {
  if (!props.accessToken) throw Object.assign(new Error('Support account session unavailable'), { status: 401 })
  return props.accessToken
}

function verifyAccount(thread: SupportChatConversation) {
  if (thread.participant_type !== 'account' || thread.account_user_id !== props.accountId || !Number.isSafeInteger(thread.id) || thread.id <= 0) {
    throw Object.assign(new Error('Unexpected support account conversation'), { status: 401 })
  }
}

const { conversation, messages, hasOlder, loadingOlder, loading, readFailed, loadOlder, reset, acceptSent } = useSupportChatThread(
  () => !busy.value,
  async (cursor, signal) => {
    if (!props.accountId) return visitorSupportChatAPI.get(cursor, signal)
    try {
      const detail = await accountSupportChatAPI.get(accountToken(), cursor, signal)
      if (detail) verifyAccount(detail.conversation)
      if (!signal.aborted) sessionRejected.value = false
      return detail
    } catch (error) {
      if (!signal.aborted && supportChatErrorStatus(error) === 401) sessionRejected.value = true
      throw error
    }
  },
  async (detail) => {
    const id = detail.conversation.id
    if (state.conversationID !== null && state.conversationID !== id) {
      draft.value = ''
      state.retry = undefined
    }
    state.conversationID = id
  },
  state
)

watch(() => conversation.value?.status === 'closed', isClosed => emit('closed-state-change', isClosed), { immediate: true })
watch(
  [
    () => conversation.value?.id ?? null,
    () => messages.value.slice().reverse().find(message => message.sender === 'admin')?.id ?? null
  ],
  ([conversationID, messageID]) => emit('latest-reply-visible', { conversationID, messageID }),
  { immediate: true }
)

async function send(content: string) {
  if (busy.value || sendBlocked() || loading.value || sessionRejected.value || conversation.value?.status === 'closed') return
  busy.value = true
  errorKey.value = ''
  const { signal } = writeLifetime
  try {
    let id = conversation.value?.id ?? 0
    // Keep the same explicit account credential for every step of this send.
    // A keyed remount aborts the in-flight operation when the account changes.
    const token = props.accountId ? accountToken() : undefined
    if (!id && token) {
      const thread = await accountSupportChatAPI.start(token, 0, signal)
      if (signal.aborted) return
      verifyAccount(thread)
      conversation.value = thread
      state.conversationID = thread.id
      if (thread.status === 'closed') {
        errorKey.value = 'supportChat.closedDuringSend'
        return
      }
      id = thread.id
    } else if (!id && !sessionReady) {
      await visitorSupportChatAPI.start(signal)
      if (signal.aborted) return
      sessionReady = true
    }
    if (!state.retry || state.retry.content !== content || (state.retry.conversation_id && state.retry.conversation_id !== id)) {
      state.retry = { ...newSupportChatMessage(content), conversation_id: id }
    }
    const sent = token ? await accountSupportChatAPI.send(token, state.retry, signal) : await visitorSupportChatAPI.send(state.retry, signal)
    if (signal.aborted) return
    if (sent) {
      if (props.accountId) verifyAccount(sent.conversation)
      acceptSent(sent)
      state.conversationID = sent.conversation.id
    }
    state.retry = undefined
    draft.value = ''
  } catch (error) {
    if (!signal.aborted) showWriteError(error)
  } finally {
    busy.value = false
  }
}

function showWriteError(error: unknown) {
  deferSend(error)
  errorKey.value = supportChatErrorKey(error)
  if (supportChatErrorStatus(error) === 401) {
    sessionRejected.value = Boolean(props.accountId)
    sessionReady = false
    reset()
  }
}

async function startNew() {
  if (busy.value || sendBlocked() || sessionRejected.value || conversation.value?.status !== 'closed') return
  busy.value = true
  errorKey.value = ''
  const { signal } = writeLifetime
  try {
    if (props.accountId) {
      const thread = await accountSupportChatAPI.start(accountToken(), conversation.value.id, signal)
      if (signal.aborted) return
      verifyAccount(thread)
      reset()
      conversation.value = thread
    } else {
      await visitorSupportChatAPI.start(signal)
      if (signal.aborted) return
      sessionReady = true
      reset()
    }
    state.retry = undefined
    state.conversationID = conversation.value?.id ?? null
    draft.value = ''
  } catch (error) {
    if (!signal.aborted) showWriteError(error)
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.support-live-chat {
  --support-chat-vertical-gutter: 0.5rem;
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  background: var(--color-bg-subtle);
}
.support-live-chat__status {
  display: flex;
  flex-shrink: 0;
  justify-content: center;
  padding: 0.5rem var(--support-chat-gutter, 1rem) 0.25rem;
}
.support-live-chat__history { flex: 1; }
.support-live-chat.is-closed { flex: 0 1 auto; }
.support-live-chat.is-closed .support-live-chat__history { flex: 0 1 auto; max-height: 20rem; }
.support-live-chat__intro {
  display: grid;
  max-width: 18rem;
  justify-items: center;
  gap: 0.375rem;
  margin: 1rem auto;
  color: var(--color-text-secondary);
  text-align: center;
}
.support-live-chat__intro-mark {
  display: grid;
  width: 2.5rem;
  height: 2.5rem;
  place-items: center;
  margin-bottom: 0.125rem;
  border-radius: 0.75rem;
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
}
.support-live-chat__intro strong { color: var(--color-text-primary); font-size: 0.9375rem; }
.support-live-chat__actions {
  display: grid;
  flex-shrink: 0;
  gap: 0.375rem;
  padding: 0.625rem var(--support-chat-gutter, 1rem);
  border-top: 1px solid var(--color-border);
  background: var(--color-surface-overlay);
}
.support-live-chat__privacy { color: var(--color-text-secondary); font-size: 0.75rem; }
.support-live-chat__error { color: var(--color-danger); font-size: 0.8125rem; }
.support-live-chat__new { justify-self: center; min-height: 2.75rem; }
</style>
