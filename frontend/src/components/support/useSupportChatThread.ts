import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import type { SupportChatConversation, SupportChatCursor, SupportChatDetail, SupportChatMessage, SupportChatSendResult } from '@/api/supportChat'
import { supportChatRetryDelay } from '@/api/supportChat'

const POLL_DELAY = 3_000
const READ_TIMEOUT = 12_000

// Schedule after a response, not on a fixed interval: no overlapping reads,
// no background transcript traffic, and no late responses applied after changing views.
export interface SupportChatCooldown { retryNotBefore?: number }

export function useSupportChatPolling(enabled: () => boolean, read: (signal: AbortSignal) => Promise<void | { idle: boolean }>, delay = POLL_DELAY, keepAliveWhileHidden = false, cooldown: SupportChatCooldown = {}) {
  let mounted = false
  let pending: AbortController | undefined
  let timer: number | undefined
  let generation = 0
  let failures = 0
  let idleReads = 0

  function stop() {
    generation++
    window.clearTimeout(timer)
    pending?.abort()
  }

  function restart() {
    stop()
    idleReads = 0
    if (mounted && enabled() && (keepAliveWhileHidden || !document.hidden)) {
      const run = generation
      const remaining = (cooldown.retryNotBefore ?? 0) - Date.now()
      if (remaining > 0) timer = window.setTimeout(() => void tick(run), remaining)
      else void tick(run)
    }
  }

  async function tick(run: number) {
    if (run !== generation) return
    const remaining = (cooldown.retryNotBefore ?? 0) - Date.now()
    if (remaining > 0) {
      timer = window.setTimeout(() => void tick(run), remaining)
      return
    }
    const request = new AbortController()
    pending = request
    let nextDelay = delay
    const timeout = window.setTimeout(() => request.abort(), READ_TIMEOUT)
    try {
      const outcome = await read(request.signal)
      if (run !== generation || request.signal.aborted) return
      failures = 0
      if ((cooldown.retryNotBefore ?? 0) <= Date.now()) cooldown.retryNotBefore = 0
      idleReads = outcome?.idle ? idleReads + 1 : 0
      nextDelay = Math.min(Math.max(delay, 15_000), delay * 2 ** Math.max(0, Math.min(idleReads - 2, 5)))
    } catch (error) {
      if (run !== generation) return
      failures = Math.min(failures + 1, 6)
      idleReads = 0
      nextDelay = Math.max(Math.min(60_000, delay * 2 ** failures), supportChatRetryDelay(error))
      cooldown.retryNotBefore = Math.max(cooldown.retryNotBefore ?? 0, Date.now() + nextDelay)
    } finally {
      window.clearTimeout(timeout)
      if (run === generation) {
        pending = undefined
        timer = window.setTimeout(() => void tick(run), nextDelay)
      }
    }
  }

  function onVisibilityChange() {
    if (!keepAliveWhileHidden || !document.hidden) restart()
  }

  watch(enabled, restart, { flush: 'sync' })
  onMounted(() => {
    mounted = true
    document.addEventListener('visibilitychange', onVisibilityChange)
    restart()
  })
  onBeforeUnmount(() => {
    mounted = false
    stop()
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })
  return restart
}

export function useSupportChatThread(
  enabled: () => boolean,
  read: (cursor: SupportChatCursor, signal: AbortSignal) => Promise<SupportChatDetail | null>,
  afterRead?: (detail: SupportChatDetail, messages: SupportChatMessage[], signal: AbortSignal) => Promise<void>,
  cooldown: SupportChatCooldown = {}
) {
  const conversation = shallowRef<SupportChatConversation | null>(null)
  const latestAdminReply = shallowRef<SupportChatMessage | undefined>()
  const messages = shallowRef<SupportChatMessage[]>([])
  const hasOlder = ref(false)
  const loadingOlder = ref(false)
  const loading = ref(true)
  const readFailed = ref(false)
  let olderRequest: AbortController | undefined
  let receivedThrough = 0
  const confirmedSends = new Map<number, SupportChatMessage>()

  function mergeMessages(...pages: SupportChatMessage[][]) {
    return [...new Map(pages.flat().map(message => [message.id, message])).values()].sort((a, b) => a.id - b.id)
  }

  function acceptSent(result: SupportChatSendResult) {
    if (conversation.value && conversation.value.id !== result.conversation.id) return
    conversation.value = result.conversation
    confirmedSends.set(result.message.id, result.message)
    messages.value = mergeMessages(messages.value, [result.message])
    if (result.message.sender === 'admin') latestAdminReply.value = result.message
    // Sending must not advance the read cursor past concurrent incoming messages.
  }

  function reset() {
    receivedThrough = 0
    confirmedSends.clear()
    olderRequest?.abort()
    olderRequest = undefined
    loadingOlder.value = false
    loading.value = true
    readFailed.value = false
    conversation.value = null
    latestAdminReply.value = undefined
    messages.value = []
    hasOlder.value = false
  }

  const refresh = useSupportChatPolling(enabled, async (signal) => {
    try {
      const last = receivedThrough
      const previous = conversation.value
      let detail = await read(last ? { after: last } : {}, signal)
      if (signal.aborted) return
      if (detail && last && conversation.value?.id !== detail.conversation.id) {
        detail = await read({}, signal)
        if (signal.aborted) return
      }
      if (!detail || conversation.value?.id !== detail.conversation.id || !last) {
        if (!detail || (conversation.value && conversation.value.id !== detail.conversation.id)) confirmedSends.clear()
        messages.value = mergeMessages(detail?.messages ?? [], [...confirmedSends.values()])
        hasOlder.value = detail?.has_older ?? false
      } else if (detail.messages.length) {
        messages.value = mergeMessages(messages.value, detail.messages)
      }
      receivedThrough = detail?.messages.at(-1)?.id ?? (detail ? last : 0)
      for (const message of detail?.messages ?? []) confirmedSends.delete(message.id)
      conversation.value = detail?.conversation ?? null
      latestAdminReply.value = detail?.latest_admin_reply
      readFailed.value = false
      if (detail && afterRead) await afterRead(detail, messages.value, signal)
      return { idle: !detail?.messages.length && previous?.id === detail?.conversation.id && previous?.status === detail?.conversation.status }
    } catch (error) {
      if (!signal.aborted) readFailed.value = true
      throw error
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }, POLL_DELAY, false, cooldown)

  async function loadOlder() {
    if ((cooldown.retryNotBefore ?? 0) > Date.now()) return
    const first = messages.value[0]
    if (!first || !hasOlder.value || loadingOlder.value) return
    const id = conversation.value?.id
    const request = new AbortController()
    olderRequest = request
    loadingOlder.value = true
    const timeout = window.setTimeout(() => request.abort(), READ_TIMEOUT)
    try {
      const detail = await read({ before: first.id }, request.signal)
      if (request.signal.aborted || !detail || detail.conversation.id !== id || conversation.value?.id !== id) return
      messages.value = mergeMessages(detail.messages, messages.value)
      hasOlder.value = detail.has_older
      readFailed.value = false
    } catch (error) {
      if (!request.signal.aborted) {
        readFailed.value = true
        cooldown.retryNotBefore = Math.max(cooldown.retryNotBefore ?? 0, Date.now() + supportChatRetryDelay(error))
      }
    } finally {
      window.clearTimeout(timeout)
      if (olderRequest === request) {
        olderRequest = undefined
        loadingOlder.value = false
      }
    }
  }

  onBeforeUnmount(() => olderRequest?.abort())
  return { conversation, latestAdminReply, messages, hasOlder, loadingOlder, loading, readFailed, loadOlder, reset, refresh, acceptSent }
}
