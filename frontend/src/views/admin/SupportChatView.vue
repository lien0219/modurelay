<template>
  <AppLayout :enable-onboarding="false">
    <div class="support-chat-desk">
      <h1 class="support-chat-desk__mobile-title">{{ t('supportChat.title') }}</h1>
      <div class="support-chat-desk__layout" :class="{ 'has-selection': selected !== null }">
        <aside class="support-chat-desk__inbox" :aria-label="t('supportChat.inbox')">
          <header class="support-chat-desk__inbox-head">
            <div class="support-chat-desk__inbox-title">
              <h2 ref="inboxHeading" tabindex="-1"><Icon name="inbox" size="sm" aria-hidden="true" />{{ t('supportChat.inbox') }}</h2>
              <button
                type="button"
                class="btn support-chat-desk__acceptance-toggle"
                :class="wantingToAccept ? 'btn-secondary' : 'btn-primary'"
                :aria-describedby="acceptanceStatusId"
                data-testid="support-chat-acceptance-toggle"
                @click="toggleAcceptance"
              >{{ t(wantingToAccept ? 'supportChat.staff.stop' : 'supportChat.staff.start') }}</button>
            </div>
            <p :id="acceptanceStatusId" class="support-chat-desk__staff" :data-state="acceptanceState" role="status" aria-atomic="true" data-testid="support-chat-acceptance-status">
              <span class="support-chat-desk__staff-dot" aria-hidden="true"></span>
              <span class="sr-only">{{ t('supportChat.staff.title') }}: </span>
              {{ t(`supportChat.staff.${acceptanceState}`) }}
            </p>
            <div class="support-chat-desk__filters" role="group" :aria-label="t('supportChat.filter')">
              <button v-for="choice in filters" :key="choice" type="button" :aria-pressed="filter === choice" :disabled="busy" @click="setFilter(choice)">
                {{ t(`supportChat.filters.${choice}`) }}
              </button>
            </div>
          </header>
          <div class="support-chat-desk__list">
            <p v-if="listFailed" class="support-chat-desk__notice is-error" role="alert">{{ t('supportChat.syncFailed') }}</p>
            <p v-else-if="listLoading" class="support-chat-desk__notice text-center" role="status">{{ t('common.loading') }}</p>
            <div v-else-if="!items.length" class="support-chat-desk__list-empty">
              <Icon name="inbox" size="lg" aria-hidden="true" />
              <p class="support-chat-desk__notice">{{ t('supportChat.emptyInbox') }}</p>
            </div>
            <ul v-if="items.length">
              <li v-for="item in items" :key="item.id">
                <button
                  class="support-chat-desk__item"
                  type="button"
                  :aria-pressed="selected === item.id"
                  :disabled="busy"
                  :data-testid="`support-chat-conversation-${item.id}`"
                  @click="select(item.id)"
                >
                  <span class="support-chat-desk__avatar" aria-hidden="true"><Icon name="user" size="sm" /></span>
                  <span class="support-chat-desk__item-main">
                    <span class="support-chat-desk__item-title">
                      <strong>{{ customerName(item) }}</strong>
                      <time v-if="inboxActivity.has(item.id)" class="support-chat-desk__item-time" :datetime="item.updated_at" :title="t('supportChat.lastActivity')">
                        {{ inboxActivity.get(item.id) }}
                      </time>
                    </span>
                    <span v-if="item.latest_message || item.unread" class="support-chat-desk__item-preview">
                      <span v-if="item.latest_message" class="support-chat-desk__preview">{{ item.latest_message }}</span>
                      <span v-if="item.unread" class="support-chat-desk__unread">{{ t('supportChat.unread') }}</span>
                    </span>
                    <span v-if="filter !== 'closed' || item.assignee" class="support-chat-desk__item-meta">
                      <span v-if="filter !== 'closed'" class="support-chat-desk__list-status" :data-state="item.status">{{ t(`supportChat.status.${item.status}`) }}</span>
                      <bdi v-if="item.assignee || item.status !== 'closed'" class="support-chat-desk__assignee">{{ assignmentLabel(item) }}</bdi>
                    </span>
                  </span>
                </button>
              </li>
            </ul>
          </div>
          <div v-if="page > 1 || hasMore" class="support-chat-desk__pagination">
            <button class="btn btn-secondary" type="button" :disabled="page <= 1 || busy" @click="changePage(-1)">{{ t('supportChat.previous') }}</button>
            <span>{{ page }}</span>
            <button class="btn btn-secondary" type="button" :disabled="!hasMore || busy" @click="changePage(1)">{{ t('supportChat.next') }}</button>
          </div>
        </aside>
        <section class="support-chat-desk__detail" :class="{ 'is-archived': isArchived }" :aria-label="t('supportChat.history')">
          <template v-if="selected !== null">
            <header class="support-chat-desk__detail-head">
              <div class="support-chat-desk__detail-toolbar">
                <button class="btn btn-ghost support-chat-desk__back" type="button" :disabled="busy" :aria-label="t('supportChat.inbox')" @click="select(null)">
                  <Icon name="chevronLeft" size="sm" aria-hidden="true" />
                </button>
                <div class="support-chat-desk__identity">
                  <span class="support-chat-desk__avatar" aria-hidden="true"><Icon name="user" size="md" /></span>
                  <div class="support-chat-desk__identity-text">
                    <h2 ref="detailHeading" tabindex="-1">
                      <bdi v-if="selectedAccount?.username">{{ selectedAccount.username }}</bdi>
                      <span :class="{ 'support-chat-desk__customer-id': selectedAccount?.username }">{{ selectedCustomer }}</span>
                    </h2>
                    <p v-if="selectedAccountID" class="support-chat-desk__header-email">
                      <Icon name="mail" size="sm" aria-hidden="true" />
                      <span class="sr-only">{{ t('supportChat.loginEmail') }}: </span>
                      <bdi class="support-chat-desk__email-value" :aria-busy="accountLoading" data-testid="support-chat-account-email">{{ selectedAccount?.email || t(accountLoading ? 'common.loading' : selectedAccount ? 'supportChat.loginEmailNotSet' : 'supportChat.accountProfileUnavailable') }}</bdi>
                    </p>
                    <div v-if="currentConversation" class="support-chat-desk__detail-meta">
                      <div v-if="isArchived" class="support-chat-desk__archive-state" role="status" data-testid="support-chat-read-only">
                        <span class="support-chat-desk__archive-label"><Icon name="lock" size="sm" aria-hidden="true" />{{ t('supportChat.status.closed') }}</span>
                        <span>{{ t('supportChat.closedReadOnly') }}</span>
                      </div>
                      <SupportChatStatus v-else :status="currentConversation.status" />
                      <bdi v-if="currentConversation.assignee || currentConversation.status !== 'closed'" class="support-chat-desk__assignee" data-testid="support-chat-assignee">
                        {{ assignmentLabel(currentConversation) }}
                      </bdi>
                    </div>
                  </div>
                </div>
                <div class="support-chat-desk__header-actions">
                  <span v-if="currentConversation?.participant_type === 'account'" class="support-chat-desk__thread-ref">{{ t('supportChat.threadNumber', { id: selected }) }}</span>
                  <button
                    class="btn btn-secondary support-chat-desk__details-toggle"
                    type="button"
                    aria-haspopup="dialog"
                    :aria-expanded="showDetails"
                    :aria-controls="showDetails ? sessionDetailsId : undefined"
                    :aria-label="t('supportChat.sessionDetails')"
                    data-testid="support-chat-details-toggle"
                    @click="showDetails = true"
                  >
                    <Icon name="infoCircle" size="sm" aria-hidden="true" />
                    <span>{{ t('supportChat.sessionDetails') }}</span>
                  </button>
                </div>
              </div>
              <div v-if="!isArchived" class="support-chat-desk__context">
                <p v-if="errorKey || readFailed || readReceiptFailed" class="support-chat-desk__notice is-error" role="alert">{{ t(errorKey || 'supportChat.syncFailed') }}</p>
                <div v-if="canManage && confirmation" class="support-chat-desk__confirmation">
                  <div v-if="confirmation === 'transfer'" class="support-chat-desk__transfer-field">
                    <label :for="transferTargetId">{{ t('supportChat.assignment.transferTo') }}</label>
                    <select :id="transferTargetId" v-model="transferTarget" class="input" :disabled="busy || transferLoading || !transferOptions.length" data-testid="support-chat-transfer-target">
                      <option :value="null" disabled>{{ t('supportChat.assignment.selectTarget') }}</option>
                      <option v-for="staff in transferOptions" :key="staff.id" :value="staff.id">{{ staffLabel(staff) }}</option>
                    </select>
                    <p v-if="transferLoading" class="support-chat-desk__notice" role="status">{{ t('common.loading') }}</p>
                    <p v-else-if="transferFailed" class="support-chat-desk__notice is-error" role="alert">{{ t('supportChat.assignment.loadFailed') }}</p>
                    <p v-else-if="!transferOptions.length" class="support-chat-desk__notice">{{ t('supportChat.assignment.noTargets') }}</p>
                  </div>
                  <p v-else>{{ t(confirmation === 'close' ? 'supportChat.endConfirm' : 'supportChat.assignment.releaseConfirm') }}</p>
                  <div class="support-chat-desk__confirmation-actions">
                    <button class="btn btn-secondary" type="button" :disabled="busy" @click="confirmation = null">{{ t('common.cancel') }}</button>
                    <button v-if="confirmation === 'close'" class="btn btn-danger" type="button" :disabled="busy" data-testid="support-chat-confirm-end" @click="endConversation">{{ t('supportChat.end') }}</button>
                    <button v-else-if="confirmation === 'release'" class="btn btn-primary" type="button" :disabled="busy" data-testid="support-chat-confirm-release" @click="assign({ action: 'release' })">{{ t('supportChat.assignment.release') }}</button>
                    <button v-else class="btn btn-primary" type="button" :disabled="busy || transferTarget === null" data-testid="support-chat-confirm-transfer" @click="transferConversation">{{ t('supportChat.assignment.transfer') }}</button>
                  </div>
                </div>
                <div v-else-if="currentConversation && !canManage" class="support-chat-desk__read-only" data-testid="support-chat-assignment-read-only">
                  <p class="support-chat-desk__read-only-copy" role="status">
                    <Icon name="lock" size="sm" aria-hidden="true" />
                    <span>{{ t(recipientUnavailable ? recipientUnavailableKey : currentConversation.assignee ? 'supportChat.assignment.assignedHint' : 'supportChat.assignment.unassignedHint') }}</span>
                  </p>
                  <button v-if="canClaim" class="btn btn-primary support-chat-desk__claim" type="button" :disabled="busy" data-testid="support-chat-claim" @click="assign({ action: 'claim' })">
                    {{ t('supportChat.assignment.claim') }}
                  </button>
                </div>
                <template v-else>
                  <div class="support-chat-desk__reply-bar">
                    <p v-if="recipientUnavailable" class="support-chat-desk__notice" role="status">{{ t(recipientUnavailableKey) }}</p>
                    <p v-else :id="replyTargetId" class="support-chat-desk__reply-target" data-testid="support-chat-reply-target">
                      <Icon name="chat" size="sm" aria-hidden="true" />{{ t('supportChat.replyTarget', { recipient: replyRecipient }) }}
                    </p>
                    <div v-if="canManage" class="support-chat-desk__assignment-actions">
                      <button class="btn btn-ghost" type="button" :disabled="busy" data-testid="support-chat-transfer" @click="openConfirmation('transfer')">{{ t('supportChat.assignment.transfer') }}</button>
                      <button class="btn btn-ghost" type="button" :disabled="busy" data-testid="support-chat-release" @click="openConfirmation('release')">{{ t('supportChat.assignment.release') }}</button>
                      <button class="btn btn-secondary" type="button" :disabled="busy" data-testid="support-chat-end" @click="openConfirmation('close')">{{ t('supportChat.end') }}</button>
                    </div>
                  </div>

                </template>
              </div>
            </header>
            <p v-if="isArchived && (errorKey || readFailed)" class="support-chat-desk__archive-alert support-chat-desk__notice is-error" role="alert">{{ t(errorKey || 'supportChat.syncFailed') }}</p>
            <SupportChatTranscript :key="selected" ref="transcript" class="support-chat-desk__history" :class="{ 'is-loading': loading && messages.length === 0 }" :aria-busy="loading && messages.length === 0" self="admin" conversation-layout keep-latest-on-resize :messages="messages" :customer-label="currentConversation ? selectedCustomer : undefined" :has-older="hasOlder" :loading-older="loadingOlder" @older="loadOlder" @read-through="markVisibleRead" @pending="newMessages = $event">
              <p v-if="loading && messages.length === 0" class="support-chat-desk__notice support-chat-desk__loading" role="status">{{ t('common.loading') }}</p>
            </SupportChatTranscript>
            <div v-if="newMessages" class="support-chat-desk__new-messages">
              <button class="btn btn-secondary" type="button" data-testid="support-chat-new-messages" @click="transcript?.scrollToLatest()">
                <Icon name="arrowDown" size="sm" aria-hidden="true" />{{ t('supportChat.newMessages') }}
              </button>
            </div>
            <div v-if="!isArchived && !recipientUnavailable && !confirmation && (!currentConversation || canManage)" class="support-chat-desk__composer">
              <div class="support-chat-desk__column support-chat-desk__composer-inner">
                <SupportChatComposer v-model="draft" conversation-layout :busy="busy" :cooldown-seconds="sendSeconds" :disabled="!canManage" :description-id="replyTargetId" @send="reply" />
              </div>
            </div>
          </template>
          <div v-else class="support-chat-desk__empty">
            <span class="support-chat-desk__empty-icon" aria-hidden="true"><Icon name="chatBubble" size="lg" /></span>
            <p>{{ t('supportChat.selectConversation') }}</p>
          </div>
        </section>
      </div>
      <BaseDialog v-if="selected !== null" :show="showDetails" :title="t('supportChat.sessionDetails')" width="narrow" @close="showDetails = false">
        <div :id="sessionDetailsId" class="support-chat-desk__session-details" data-testid="support-chat-session-details">
          <dl>
            <div><dt>{{ t('supportChat.conversationNumber') }}</dt><dd>#{{ selected }}</dd></div>
            <div><dt>{{ t('supportChat.sessionType') }}</dt><dd>{{ t(selectedSummary?.participant_type === 'account' ? 'supportChat.accountSession' : selectedSummary ? 'supportChat.anonymousSession' : 'common.loading') }}</dd></div>
            <div v-if="selectedAccount?.email"><dt>{{ t('supportChat.loginEmail') }}</dt><dd><bdi>{{ selectedAccount.email }}</bdi></dd></div>
            <div v-if="latestReply">
              <dt>{{ t('supportChat.latestReplyAuthor') }}</dt>
              <dd class="support-chat-desk__reply-author" data-testid="support-chat-latest-reply-author">
                <bdi>{{ latestReply.admin_sender ? staffLabel(latestReply.admin_sender) : t('supportChat.authorNotRecorded') }}</bdi>
                <bdi v-if="latestReply.admin_sender?.email">{{ latestReply.admin_sender.email }}</bdi>
              </dd>
            </div>
            <div v-if="currentConversation && lastActivity"><dt>{{ t('supportChat.lastActivity') }}</dt><dd><time :datetime="currentConversation.updated_at">{{ lastActivity }}</time></dd></div>
          </dl>
          <p class="support-chat-desk__context-note">
            <Icon name="infoCircle" size="sm" aria-hidden="true" />{{ t('supportChat.sessionHint') }}
          </p>
        </div>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, reactive, ref, shallowRef, useId, watch } from 'vue'
import { useSupportChatSendCooldown } from '@/components/support/useSupportChatSendCooldown'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getById as getAdminUserById } from '@/api/admin/users'
import Icon from '@/components/icons/Icon.vue'
import SupportChatComposer from '@/components/support/SupportChatComposer.vue'
import SupportChatTranscript from '@/components/support/SupportChatTranscript.vue'
import SupportChatStatus from '@/components/support/SupportChatStatus.vue'
import { useSupportChatPolling, useSupportChatThread } from '@/components/support/useSupportChatThread'
import { useSupportChatAcceptance } from '@/components/support/useSupportChatAvailability'
import { adminSupportChatAPI, newSupportChatMessage, supportChatErrorKey, type SupportChatAssignee, type SupportChatAssignment, type SupportChatConversation, type SupportChatFilter, type SupportChatInput } from '@/api/supportChat'
import { useAuthStore } from '@/stores/auth'

const { t, locale } = useI18n()
const acceptanceStatusId = `support-chat-acceptance-${useId()}`
const sessionDetailsId = `support-chat-session-details-${useId()}`
const replyTargetId = `support-chat-reply-target-${useId()}`
const transferTargetId = `support-chat-transfer-target-${useId()}`
const auth = useAuthStore()
const staffID = computed(() => auth.user?.id ?? null)
const { wantingToAccept, acceptanceState, toggleAcceptance } = useSupportChatAcceptance()
const items = shallowRef<SupportChatConversation[]>([])
const filters = ['unassigned', 'mine', 'open', 'closed'] as const
const filter = ref<SupportChatFilter>('open')
const page = ref(1)
const hasMore = ref(false)
const listLoading = ref(true)
const listFailed = ref(false)
const selected = ref<number | null>(null)
const showDetails = ref(false)
const selectedListItem = shallowRef<SupportChatConversation | null>(null)
const busy = ref(false)
const draft = ref('')
type Confirmation = 'close' | 'release' | 'transfer'
const confirmation = ref<Confirmation | null>(null)
const transferTarget = ref<number | null>(null)
const transferOptions = shallowRef<SupportChatAssignee[]>([])
const transferLoading = ref(false)
const transferFailed = ref(false)
const transferOptionsRefresh = ref(0)
const errorKey = ref('')
const inboxHeading = ref<HTMLElement | null>(null)
const detailHeading = ref<HTMLElement | null>(null)
let retry: SupportChatInput | undefined
const drafts = new Map<number, { text: string; retry?: SupportChatInput }>()
let identityVersion = 0
const sendCooldown = reactive({ sendRetryNotBefore: 0 })
const { seconds: sendSeconds, defer: deferSend, blocked: sendBlocked } = useSupportChatSendCooldown(sendCooldown)
let listSnapshot = ''

const refreshList = useSupportChatPolling(() => true, async (signal) => {
  try {
    const result = await adminSupportChatAPI.list(filter.value, page.value, signal, staffID.value)
    if (signal.aborted) return
    const snapshot = JSON.stringify([filter.value, page.value, result])
    const idle = snapshot === listSnapshot
    listSnapshot = snapshot
    items.value = result.items
    hasMore.value = result.has_more
    listFailed.value = false
    return { idle }
  } catch (error) {
    if (!signal.aborted) listFailed.value = true
    throw error
  } finally {
    if (!signal.aborted) listLoading.value = false
  }
})

const { conversation, latestAdminReply, messages, hasOlder, loadingOlder, loading, readFailed, loadOlder, refresh, reset, acceptSent } = useSupportChatThread(
  () => selected.value !== null && !busy.value,
  async (cursor, signal) => {
    const id = selected.value
    if (id === null) return null
    const detail = await adminSupportChatAPI.get(id, cursor, signal, staffID.value)
    if (signal.aborted || selected.value !== id) return null
    if (detail.conversation.id !== id) throw new Error('Unexpected support conversation')
    return detail
  }
)
const currentConversation = computed(() => conversation.value?.id === selected.value ? conversation.value : null)
const latestReply = computed(() => currentConversation.value ? latestAdminReply.value ?? messages.value.filter(message => message.sender === 'admin').at(-1) : undefined)
const isArchived = computed(() => currentConversation.value?.status === 'closed')
const selectedSummary = computed(() => currentConversation.value ?? selectedListItem.value)
const canManage = computed(() => currentConversation.value !== null && currentConversation.value.status !== 'closed' &&
  staffID.value !== null && currentConversation.value.assignee?.id === staffID.value)
const canClaim = computed(() => currentConversation.value !== null && currentConversation.value.status !== 'closed' &&
  staffID.value !== null && !currentConversation.value.assignee)

const transcript = ref<InstanceType<typeof SupportChatTranscript> | null>(null)
const newMessages = ref(false)
const visibleThrough = ref(0)
const acknowledgedThrough = ref(0)
const readReceiptFailed = ref(false)
watch(selected, () => {
  visibleThrough.value = 0
  acknowledgedThrough.value = 0
  newMessages.value = false
  readReceiptFailed.value = false
}, { flush: 'sync' })
function markVisibleRead(through: number) {
  if (document.hidden || !currentConversation.value || !messages.value.some(message => message.sender === 'visitor' && message.id === through)) return
  visibleThrough.value = Math.max(visibleThrough.value, through)
}
useSupportChatPolling(() => canManage.value && !busy.value && visibleThrough.value >
  Math.max(acknowledgedThrough.value, currentConversation.value?.admin_read_through ?? 0), async signal => {
  const id = selected.value
  const through = visibleThrough.value
  if (!id) return
  try {
    await adminSupportChatAPI.read(id, through, signal, staffID.value)
    if (signal.aborted || selected.value !== id) return
    acknowledgedThrough.value = Math.max(acknowledgedThrough.value, through)
    readReceiptFailed.value = false
    refreshList()
  } catch (error) {
    if (!signal.aborted) readReceiptFailed.value = true
    throw error
  }
})

watch(staffID, () => {
  sendCooldown.sendRetryNotBefore = 0
  listSnapshot = ''
  identityVersion++
  drafts.clear()
  draft.value = ''
  retry = undefined
  selected.value = null
  selectedListItem.value = null
  items.value = []
  errorKey.value = ''
  confirmation.value = null
  showDetails.value = false
  busy.value = false
  reset()
  refresh()
  refreshList()
}, { flush: 'sync' })

watch(canManage, allowed => {
  if (!allowed) confirmation.value = null
}, { flush: 'sync' })

watch([confirmation, transferOptionsRefresh], async ([action], _, onCleanup) => {
  transferOptions.value = []
  transferTarget.value = null
  transferFailed.value = false
  transferLoading.value = action === 'transfer'
  if (action !== 'transfer') return

  const request = new AbortController()
  onCleanup(() => request.abort())
  try {
    const options = await adminSupportChatAPI.assignees(request.signal, staffID.value)
    if (!request.signal.aborted) transferOptions.value = options
  } catch {
    if (!request.signal.aborted) transferFailed.value = true
  } finally {
    if (!request.signal.aborted) transferLoading.value = false
  }
}, { flush: 'sync' })
const selectedAccountID = computed(() => {
  const thread = currentConversation.value
  const id = thread?.account_user_id
  return thread?.participant_type === 'account' && id && Number.isSafeInteger(id) && id > 0 ? id : null
})
const selectedAccount = shallowRef<{ username: string; email: string } | null>(null)
const accountLoading = ref(false)

// Only the verified account ID of the selected thread can trigger a lookup.
// Unrelated polling, anonymous visitors, and replies do not depend on it.
watch(selectedAccountID, async (id, _, onCleanup) => {
  selectedAccount.value = null
  accountLoading.value = id !== null
  if (id === null) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  try {
    const profile = await getAdminUserById(id, false, request.signal)
    if (request.signal.aborted || profile?.id !== id || profile.deleted_at) return
    const email = profile.email?.trim() ?? ''
    selectedAccount.value = {
      username: profile.username?.trim() ?? '',
      // OAuth-only accounts can have an internal, non-login placeholder.
      email: email.toLowerCase().endsWith('.invalid') ? '' : email
    }
  } catch {
    // The chat and its verified user number remain available independently.
  } finally {
    if (!request.signal.aborted) accountLoading.value = false
  }
}, { flush: 'sync' })
const selectedCustomer = computed(() => selectedSummary.value ? customerName(selectedSummary.value) :
  selected.value === null ? '' : t('supportChat.threadNumber', { id: selected.value }))
const replyRecipient = computed(() => selectedSummary.value?.participant_type === 'account' ?
  t('supportChat.accountReplyTarget', { customer: selectedCustomer.value, id: selected.value }) : selectedCustomer.value)
const accountUnavailable = computed(() => currentConversation.value?.account_unavailable || (currentConversation.value?.participant_type === 'account' && !currentConversation.value.account_user_id))
const recipientUnavailable = computed(() => accountUnavailable.value || currentConversation.value?.visitor_expired)
const recipientUnavailableKey = computed(() => accountUnavailable.value ? 'supportChat.accountUnavailable' : 'supportChat.visitorExpired')

function staffLabel(staff: SupportChatAssignee) {
  const name = staff.username?.trim()
  return name ? t('supportChat.assignment.namedAdministrator', { id: staff.id, name }) : t('supportChat.assignment.administrator', { id: staff.id })
}

function assignmentLabel(thread: SupportChatConversation) {
  if (!thread.assignee) return t('supportChat.filters.unassigned')
  const name = thread.assignee.id === staffID.value ? t('supportChat.assignment.self') : staffLabel(thread.assignee)
  return t('supportChat.assignment.assignee', { name })
}

function customerName(item: SupportChatConversation) {
  if (item.participant_type === 'account') {
    return item.account_user_id ? t('supportChat.userNumber', { id: item.account_user_id }) : t('supportChat.deletedAccount')
  }
  return t('supportChat.visitorNumber', { id: item.id })
}
const lastActivity = computed(() => {
  const value = currentConversation.value?.updated_at
  const timestamp = value ? Date.parse(value) : NaN
  return Number.isNaN(timestamp) ? '' : new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(timestamp)
})
const inboxActivity = computed(() => {
  const format = new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
  const activity = new Map<number, string>()
  for (const item of items.value) {
    const timestamp = Date.parse(item.updated_at)
    if (!Number.isNaN(timestamp)) activity.set(item.id, format.format(timestamp))
  }
  return activity
})

function changePage(delta: number) {
  page.value += delta
  listLoading.value = true
  refreshList()
}

function setFilter(value: SupportChatFilter) {
  if (value === filter.value) return
  filter.value = value
  page.value = 1
  items.value = []
  hasMore.value = false
  listLoading.value = true
  refreshList()
}

async function select(id: number | null) {
  if (busy.value || id === selected.value) return
  if (selected.value !== null) drafts.set(selected.value, { text: draft.value, retry })
  showDetails.value = false
  reset()
  const saved = id === null ? undefined : drafts.get(id)
  draft.value = saved?.text ?? ''
  retry = saved?.retry
  errorKey.value = ''
  confirmation.value = null
  selectedListItem.value = items.value.find(item => item.id === id) ?? null
  selected.value = id
  refresh()
  await nextTick()
  const heading = id === null ? inboxHeading.value : detailHeading.value
  heading?.focus({ preventScroll: true })
}

async function reply(content: string) {
  const id = selected.value
  if (!id || !canManage.value || recipientUnavailable.value || busy.value || sendBlocked()) return
  const version = identityVersion
  busy.value = true
  errorKey.value = ''
  try {
    if (retry?.content !== content) retry = newSupportChatMessage(content)
    const sent = await adminSupportChatAPI.send(id, retry, staffID.value)
    if (version !== identityVersion) return
    if (sent && selected.value === id) acceptSent(sent)
    draft.value = ''
    retry = undefined
    refreshList()
  } catch (error) {
    if (version === identityVersion) { deferSend(error); errorKey.value = supportChatErrorKey(error) }
  } finally {
    if (version === identityVersion) busy.value = false
  }
}

async function endConversation() {
  const id = selected.value
  if (!id || !canManage.value || busy.value) return
  const version = identityVersion
  busy.value = true
  errorKey.value = ''
  try {
    await adminSupportChatAPI.close(id, staffID.value)
    if (version !== identityVersion) return
    if (currentConversation.value?.id === id) conversation.value = { ...currentConversation.value, status: 'closed' }
    confirmation.value = null
    refreshList()
  } catch (error) {
    if (version === identityVersion) errorKey.value = supportChatErrorKey(error)
  } finally {
    if (version === identityVersion) busy.value = false
  }
}

function openConfirmation(action: Confirmation) {
  if (!canManage.value || busy.value) return
  errorKey.value = ''
  confirmation.value = action
}

function transferConversation() {
  const target = transferTarget.value
  if (target !== null && transferOptions.value.some(staff => staff.id === target)) void assign({ action: 'transfer', admin_id: target })
}

async function assign(input: SupportChatAssignment) {
  const id = currentConversation.value?.id
  if (!id || busy.value || !(input.action === 'claim' ? canClaim.value : canManage.value)) return
  const version = identityVersion
  busy.value = true
  errorKey.value = ''
  try {
    const result = await adminSupportChatAPI.assign(id, input, staffID.value)
    if (version !== identityVersion) return
    if (currentConversation.value?.id === id) conversation.value = { ...currentConversation.value, assignee: result.assignee ?? undefined }
    confirmation.value = null
    await nextTick()
    detailHeading.value?.focus({ preventScroll: true })
  } catch (error) {
    if (version !== identityVersion) return
    const key = supportChatErrorKey(error)
    errorKey.value = key === 'supportChat.closedDuringSend' ? 'supportChat.status.closed' : key
    if (key === 'supportChat.assignment.targetUnavailable') transferOptionsRefresh.value++
  } finally {
    if (version === identityVersion) {
      busy.value = false
      refreshList()
    }
  }
}
</script>

<style scoped>
.support-chat-desk {
  /* The inbox and transcript scroll inside a frame that stays put when switching threads. */
  --support-desk-available: calc(100dvh - var(--console-header-height, 4rem) - var(--console-shell-edge, 0px) - var(--console-dock-clearance, 0px) - var(--console-content-padding, 1.5rem) * 2);
  container: support-chat-workspace / inline-size;
  display: flex;
  min-width: 0;
  min-height: 22rem;
  height: var(--support-desk-available);
  flex-direction: column;
  gap: 0.5rem;
}
.support-chat-desk__mobile-title { display: none; font-size: 1.125rem; font-weight: 700; line-height: 1.35; }
.support-chat-desk__layout {
  display: grid;
  min-height: 0;
  flex: 1;
  grid-template-columns: clamp(17rem, 27%, 21rem) minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 1rem;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}
.support-chat-desk__inbox, .support-chat-desk__detail {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex-direction: column;
}
.support-chat-desk__inbox { border-inline-end: 1px solid var(--color-border); background: var(--color-surface); }
.support-chat-desk__inbox-head {
  display: grid;
  flex-shrink: 0;
  gap: 0.75rem;
  padding: 1rem;
  border-block-end: 1px solid var(--color-border);
}
.support-chat-desk__inbox-title { display: flex; align-items: center; flex-wrap: wrap; justify-content: space-between; gap: 0.375rem; }
.support-chat-desk__inbox-head h2 {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 0.375rem;
  font-size: 1rem;
  font-weight: 650;
  line-height: 1.25;
}
.support-chat-desk__inbox-head h2 svg { flex-shrink: 0; color: var(--color-text-secondary); }
.support-chat-desk__acceptance-toggle {
  min-height: 2.25rem;
  flex-shrink: 0;
  padding: 0.25rem 0.5rem;
  font-size: 0.8125rem;
}
.support-chat-desk__staff {
  display: flex;
  align-items: baseline;
  gap: 0.375rem;
  padding-inline: 0.125rem;
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  line-height: 1.45;
}
.support-chat-desk__staff-dot { width: 0.4375rem; height: 0.4375rem; flex: 0 0 auto; align-self: flex-start; margin-block-start: 0.3125rem; border-radius: 50%; background: currentColor; }
.support-chat-desk__staff[data-state='online'] { color: var(--color-success); }
.support-chat-desk__filters {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.125rem;
  padding: 0.125rem;
  border-radius: 0.625rem;
  background: var(--color-surface-soft);
}
.support-chat-desk__filters button {
  min-width: 0;
  min-height: 2.25rem;
  padding: 0.1875rem 0.25rem;
  border: 1px solid transparent;
  border-radius: 0.5rem;
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
  font-weight: 550;
  line-height: 1.3;
  overflow-wrap: anywhere;
}
.support-chat-desk__filters button:hover:not(:disabled) { color: var(--color-text-primary); }
.support-chat-desk__filters [aria-pressed='true'] {
  border-color: var(--color-primary-border);
  background: var(--color-surface);
  color: var(--color-primary-hover);
  font-weight: 650;
}
.support-chat-desk__list { min-height: 0; flex: 1; overflow: auto; overscroll-behavior: contain; padding: 0.5rem; scrollbar-width: thin; }
.support-chat-desk__list ul { display: grid; gap: 0.25rem; }
.support-chat-desk__list-empty { display: grid; justify-items: center; gap: 0.75rem; padding: 3rem 1rem; color: var(--color-text-muted); text-align: center; }
.support-chat-desk__item {
  position: relative;
  display: grid;
  width: 100%;
  min-width: 0;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: start;
  gap: 0.75rem;
  padding: 0.875rem 0.75rem;
  border: 1px solid transparent;
  border-radius: 0.625rem;
  color: var(--color-text-primary);
  text-align: start;
}
.support-chat-desk__item:hover:not(:disabled) { background: var(--color-surface-soft); }
.support-chat-desk__item[aria-pressed='true'],
.support-chat-desk__item[aria-pressed='true']:hover { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.support-chat-desk__item[aria-pressed='true']::before {
  position: absolute;
  inset-block: 0.625rem;
  inset-inline-start: 0;
  width: 0.1875rem;
  border-radius: 0.1875rem;
  background: var(--color-primary);
  content: '';
}
.support-chat-desk__item-main { display: grid; min-width: 0; gap: 0.3125rem; }
.support-chat-desk__item-title { display: flex; min-width: 0; justify-content: space-between; align-items: baseline; gap: 0.375rem; font-size: 0.875rem; }
.support-chat-desk__item-title strong { min-width: 0; overflow-wrap: anywhere; }
.support-chat-desk__item-time { flex-shrink: 0; color: var(--color-text-secondary); font-size: 0.75rem; font-variant-numeric: tabular-nums; white-space: nowrap; }
.support-chat-desk__item-preview { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 0.375rem; }
.support-chat-desk__unread {
  flex-shrink: 0;
  margin-inline-start: auto;
  padding: 0.0625rem 0.375rem;
  border-radius: 0.375rem;
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
  font-size: 0.75rem;
  font-weight: 650;
}
.support-chat-desk__item[aria-pressed='true'] .support-chat-desk__unread { background: var(--color-surface); }
.support-chat-desk__avatar {
  display: grid;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--color-border);
  border-radius: 0.75rem;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
}
.support-chat-desk__preview { min-width: 0; overflow: hidden; color: var(--color-text-secondary); text-overflow: ellipsis; white-space: nowrap; font-size: 0.8125rem; }
.support-chat-desk__item-meta, .support-chat-desk__detail-meta { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 0.125rem 0.5rem; }
.support-chat-desk__list-status, .support-chat-desk__assignee, .support-chat-desk__notice { color: var(--color-text-secondary); font-size: 0.75rem; }
.support-chat-desk__list-status[data-state='active'] { color: var(--color-primary-hover); }
.support-chat-desk__assignee { min-width: 0; overflow-wrap: anywhere; }
.support-chat-desk__item-meta .support-chat-desk__assignee { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.support-chat-desk__list > p { padding: 0.625rem; }
.support-chat-desk__notice.is-error { color: var(--color-danger); }
.support-chat-desk__pagination {
  display: flex;
  flex-shrink: 0;
  justify-content: space-between;
  align-items: center;
  gap: 0.25rem;
  padding: 0.5rem;
  border-block-start: 1px solid var(--color-border);
  font-variant-numeric: tabular-nums;
}
.support-chat-desk__pagination button { min-height: 2.25rem; padding: 0.3125rem 0.625rem; }
.support-chat-desk__detail {
  --support-chat-column-width: 100%;
  --support-chat-gutter: clamp(1rem, 2cqi, 2rem);
  --support-chat-vertical-gutter: 1.5rem;
}
.support-chat-desk__column, .support-chat-desk__history :deep(.support-chat-transcript__column) {
  width: min(100%, var(--support-chat-column-width));
  margin-inline: 0 auto;
}
.support-chat-desk__detail-head, .support-chat-desk__composer { flex-shrink: 0; overflow: hidden; padding-inline: var(--support-chat-gutter); }
.support-chat-desk__detail-head, .support-chat-desk__history, .support-chat-desk__composer { scrollbar-width: thin; scrollbar-gutter: stable both-edges; }
.support-chat-desk__detail-head { padding-block: 1rem; border-block-end: 1px solid var(--color-border); }
.support-chat-desk__detail-toolbar, .support-chat-desk__identity { display: flex; min-width: 0; align-items: center; gap: 0.625rem; }
.support-chat-desk__identity { flex: 1; }
.support-chat-desk__identity .support-chat-desk__avatar { width: 2.5rem; height: 2.5rem; }
.support-chat-desk__identity-text { display: grid; min-width: 0; flex: 1; gap: 0.1875rem; }
.support-chat-desk__identity-text h2 { font-size: 1.0625rem; font-weight: 650; line-height: 1.3; overflow-wrap: anywhere; }
.support-chat-desk__customer-id { margin-inline-start: 0.375rem; color: var(--color-text-secondary); font-size: 0.75rem; font-weight: 500; white-space: nowrap; }
.support-chat-desk__header-email { display: flex; min-width: 0; align-items: center; gap: 0.375rem; color: var(--color-text-secondary); font-size: 0.75rem; }
.support-chat-desk__header-email svg { flex: 0 0 0.875rem; width: 0.875rem; height: 0.875rem; }
.support-chat-desk__email-value { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.support-chat-desk__header-actions { display: flex; flex-shrink: 0; align-items: center; gap: 0.75rem; }
.support-chat-desk__thread-ref { color: var(--color-text-secondary); font-size: 0.8125rem; font-variant-numeric: tabular-nums; white-space: nowrap; }
.support-chat-desk__details-toggle { min-height: 2.25rem; flex-shrink: 0; gap: 0.375rem; padding: 0.25rem 0.625rem; font-size: 0.8125rem; }
.support-chat-desk__back { display: none; }
.support-chat-desk__history, .support-chat-desk__empty { flex: 1; }
/* Short threads start naturally at the top; long threads retain their own scroll viewport. */
.support-chat-desk__history { background: var(--color-bg-subtle); }
.support-chat-desk__history.is-loading { position: relative; }
.support-chat-desk__history.is-loading :deep(.support-chat-desk__loading) {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  margin: 0;
  pointer-events: none;
  text-align: center;
}
.support-chat-desk__archive-state { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 0.125rem 0.5rem; color: var(--color-text-secondary); font-size: 0.75rem; }
.support-chat-desk__archive-label { display: inline-flex; align-items: center; gap: 0.3125rem; padding: 0.1875rem 0.5rem; border-radius: 0.5rem; background: var(--color-surface-soft); font-weight: 600; }
.support-chat-desk__archive-label svg { width: 0.875rem; height: 0.875rem; flex-shrink: 0; }
.support-chat-desk__archive-alert { padding: 0.375rem var(--support-chat-gutter); background: var(--color-danger-soft); }
.support-chat-desk__empty {
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 1rem;
  padding: 1rem;
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  text-align: center;
  font-size: 0.875rem;
}
.support-chat-desk__empty-icon {
  display: grid;
  width: 4rem;
  height: 4rem;
  place-items: center;
  border: 1px solid var(--color-border);
  border-radius: 1rem;
  background: var(--color-surface);
  color: var(--color-primary-hover);
}
.support-chat-desk__composer { padding-block: 0.625rem 0.75rem; border-block-start: 1px solid var(--color-border); background: var(--color-surface); }
.support-chat-desk__composer-inner { display: grid; gap: 0.5rem; }
.support-chat-desk__context { display: grid; gap: 0.5rem; margin-block-start: 0.75rem; padding-block-start: 0.625rem; border-block-start: 1px solid var(--color-border-subtle); }
.support-chat-desk__new-messages { display: flex; flex-shrink: 0; justify-content: flex-end; padding: 0.375rem var(--support-chat-gutter); border-block-start: 1px solid var(--color-border-subtle); background: var(--color-surface); }
.support-chat-desk__new-messages button { min-height: 2.25rem; gap: 0.375rem; font-size: 0.8125rem; }
.support-chat-desk__read-only { display: flex; min-height: 2.25rem; align-items: center; flex-wrap: wrap; gap: 0.375rem 0.75rem; color: var(--color-text-secondary); font-size: 0.8125rem; }
.support-chat-desk__read-only-copy { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 0.125rem 0.5rem; }
.support-chat-desk__read-only-copy svg { flex-shrink: 0; }
.support-chat-desk__claim { margin-inline-start: auto; min-height: 2.25rem; padding: 0.3125rem 0.75rem; }
.support-chat-desk__reply-bar, .support-chat-desk__confirmation { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 0.25rem 0.625rem; }
.support-chat-desk__reply-target { display: flex; min-width: 0; align-items: center; gap: 0.375rem; color: var(--color-text-secondary); font-size: 0.8125rem; font-weight: 600; overflow-wrap: anywhere; }
.support-chat-desk__reply-target > svg { flex-shrink: 0; color: var(--color-primary-hover); }
.support-chat-desk__session-details { display: grid; gap: 0.75rem; font-size: 0.875rem; overflow-wrap: anywhere; }
.support-chat-desk__session-details dl { display: grid; gap: 0.5rem; }
.support-chat-desk__session-details dl > div { display: grid; min-width: 0; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 0.375rem 0.75rem; padding-block: 0.375rem; border-block-end: 1px solid var(--color-border-subtle); }
.support-chat-desk__session-details dt { color: var(--color-text-secondary); }
.support-chat-desk__session-details dd { font-weight: 550; }
.support-chat-desk__reply-author { display: grid; min-width: 0; gap: 0.25rem; }
.support-chat-desk__context-note { display: flex; align-items: flex-start; gap: 0.375rem; padding: 0.5rem 0.625rem; border-radius: 0.5rem; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 0.8125rem; }
.support-chat-desk__context-note svg { flex-shrink: 0; margin-block-start: 0.125rem; }
.support-chat-desk__confirmation { gap: 0.5rem; font-size: 0.875rem; }
.support-chat-desk__confirmation-actions, .support-chat-desk__assignment-actions { display: flex; min-width: 0; flex-wrap: wrap; gap: 0.25rem; margin-inline-start: auto; }
.support-chat-desk__transfer-field { display: grid; min-width: 0; flex: 1 1 14rem; gap: 0.375rem; }
.support-chat-desk__transfer-field label { font-weight: 600; }
.support-chat-desk__transfer-field select { min-width: 0; min-height: 2.25rem; padding-block: 0.375rem; }
.support-chat-desk__assignment-actions button, .support-chat-desk__confirmation-actions button { min-height: 2.25rem; padding: 0.25rem 0.5rem; font-size: 0.8125rem; }
.support-chat-desk :is(h2, .support-chat-desk__item, .support-chat-desk__filters button):focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
@container support-chat-workspace (max-width: 52rem) {
  .support-chat-desk__thread-ref { display: none; }
}
@container support-chat-workspace (max-width: 48rem) {
  .support-chat-desk__detail { --support-chat-gutter: 0.75rem; --support-chat-vertical-gutter: 1rem; }
  .support-chat-desk__layout { grid-template-columns: minmax(0, 1fr); }
  .support-chat-desk__inbox { border-inline-end: 0; }
  .support-chat-desk__layout:not(.has-selection) .support-chat-desk__detail,
  .support-chat-desk__layout.has-selection .support-chat-desk__inbox { display: none; }
  .support-chat-desk__back { display: inline-flex; width: 2.5rem; min-height: 2.5rem; flex: 0 0 auto; padding: 0; }
  .support-chat-desk__detail-toolbar { gap: 0.375rem; }
  .support-chat-desk__detail-toolbar .support-chat-desk__avatar { display: none; }
  .support-chat-desk__details-toggle, .support-chat-desk__claim, .support-chat-desk__filters button, .support-chat-desk__acceptance-toggle,
  .support-chat-desk__assignment-actions button, .support-chat-desk__confirmation-actions button,
  .support-chat-desk__pagination button, .support-chat-desk__transfer-field select, .support-chat-desk__new-messages button { min-height: 2.5rem; }
}
@container support-chat-workspace (min-width: 22rem) and (max-width: 48rem) {
  .support-chat-desk__filters { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}
@container support-chat-workspace (max-width: 28rem) {
  .support-chat-desk__details-toggle { width: 2.5rem; padding: 0; }
  .support-chat-desk__details-toggle span { display: none; }
}
@media (max-width: 639px) {
  .support-chat-desk__mobile-title { display: block; }
}
</style>
