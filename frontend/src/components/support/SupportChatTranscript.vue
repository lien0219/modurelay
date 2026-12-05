<template>
  <div ref="scroller" class="support-chat-transcript" :class="{ 'is-conversation': conversationLayout }" :aria-label="t('supportChat.history')" tabindex="0" @scroll.passive="reportVisible" @wheel.passive="cancelLatestScroll" @touchstart.passive="cancelLatestScroll" @keydown="cancelLatestScroll">
    <div class="support-chat-transcript__column">
      <button v-if="hasOlder" class="btn btn-secondary support-chat-transcript__older" type="button" :disabled="loadingOlder" @click="$emit('older')">
        {{ t('supportChat.loadOlder') }}
      </button>
      <slot v-if="!messages.length" />
      <div ref="messageLog" role="log" :aria-live="virtualized ? 'off' : 'polite'" :aria-label="t('supportChat.messages')" class="support-chat-messages">
        <div v-if="paddingTop > 0" :style="{ height: `${paddingTop}px` }" aria-hidden="true" />
        <div v-for="({ message, continued, showTime, index }) in visibleMessages" :key="message.id" :ref="measureRow" :data-index="index" :data-message-id="message.id" class="support-chat-row" :class="{ 'has-previous': index > 0, 'is-continuation': continued, 'has-time': conversationLayout && showTime }">
          <div v-if="conversationLayout && showTime" class="support-chat-messages__time" aria-hidden="true">
            <time :datetime="message.created_at">{{ formatTime(message.created_at) }}</time>
          </div>
          <article
            class="support-chat-message"
            :class="{ 'is-own': message.sender === self, 'is-continuation': continued }"
          >
            <span v-if="conversationLayout && !continued" class="support-chat-message__avatar" aria-hidden="true">
              <Icon :name="message.sender === 'admin' ? 'chat' : 'user'" size="md" />
            </span>
            <header class="support-chat-message__meta" :class="{ 'sr-only': continued && !showsAdminAuthor(message) }">
              <span>{{ senderLabel(message) }}</span>
              <time :datetime="message.created_at" :class="{ 'sr-only': conversationLayout }">{{ formatTime(message.created_at) }}</time>
            </header>
            <p class="support-chat-message__bubble">{{ message.content }}</p>
          </article>
        </div>
        <div v-if="paddingBottom > 0" :style="{ height: `${paddingBottom}px` }" aria-hidden="true" />
      </div>
      <p v-if="virtualized" class="sr-only" role="status" aria-live="polite">{{ messages.at(-1)?.content }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useVirtualizer, observeElementRect } from '@tanstack/vue-virtual'
import type { ComponentPublicInstance } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import type { SupportChatMessage, SupportChatSender } from '@/api/supportChat'

const props = defineProps<{ messages: SupportChatMessage[]; self: SupportChatSender; customerLabel?: string; conversationLayout?: boolean; keepLatestOnResize?: boolean; hasOlder: boolean; loadingOlder: boolean }>()
const emit = defineEmits<{ older: []; readThrough: [id: number]; pending: [value: boolean] }>()
const { t, locale } = useI18n()
const scroller = ref<HTMLElement | null>(null)
const messageLog = ref<HTMLElement | null>(null)
const scrollMargin = ref(0)
const virtualized = computed(() => props.messages.length > 200)
const virtualizer = useVirtualizer(computed(() => ({
  count: virtualized.value ? props.messages.length : 0,
  getScrollElement: () => scroller.value,
  getItemKey: (index: number) => props.messages[index]?.id ?? index,
  estimateSize: () => 100,
  measureElement: (element: Element) => element.getBoundingClientRect().height || 100,
  overscan: 8,
  initialRect: { width: 0, height: 500 },
  scrollMargin: scrollMargin.value,
  observeElementRect: (instance: Parameters<typeof observeElementRect<HTMLElement>>[0], callback: Parameters<typeof observeElementRect<HTMLElement>>[1]) =>
    observeElementRect(instance, rect => { if (rect.height > 0) callback(rect) }),
})))
const virtualItems = computed(() => virtualizer.value.getVirtualItems())
const paddingTop = computed(() => virtualized.value ? Math.max(0, (virtualItems.value[0]?.start ?? 0) - scrollMargin.value) : 0)
const paddingBottom = computed(() => virtualized.value ? Math.max(0, virtualizer.value.getTotalSize() - ((virtualItems.value.at(-1)?.end ?? 0) - scrollMargin.value)) : 0)
function measureRow(el: Element | ComponentPublicInstance | null) {
  if (virtualized.value && el instanceof HTMLElement) virtualizer.value.measureElement(el)
  else if (el === null) void nextTick(() => virtualizer.value.measureElement(null))
}
function measureOffset() {
  if (scroller.value && messageLog.value) scrollMargin.value = messageLog.value.getBoundingClientRect().top - scroller.value.getBoundingClientRect().top + scroller.value.scrollTop
}
let lastSeenMessageID = 0
const timeFormat = computed(() => new Intl.DateTimeFormat(locale.value, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }))
const visibleMessages = computed(() => (virtualized.value ? virtualItems.value.map(row => row.index) : props.messages.map((_, index) => index)).map(index => {
  const message = props.messages[index]
  const previous = props.messages[index - 1]
  // Two administrators can reply in the same minute around a handoff.
  const sameAuthor = !showsAdminAuthor(message) || (message.admin_sender?.id != null && message.admin_sender.id === previous?.admin_sender?.id)
  const continued = previous?.sender === message.sender &&
    sameAuthor &&
    Math.floor(Date.parse(previous.created_at) / 60_000) === Math.floor(Date.parse(message.created_at) / 60_000)
  const showTime = !previous || Date.parse(message.created_at) - Date.parse(previous.created_at) >= 5 * 60_000 ||
    new Date(message.created_at).toDateString() !== new Date(previous.created_at).toDateString()
  return { message, continued, showTime, index }
}))
function lastMatchingID(match: (message: SupportChatMessage) => boolean) {
  for (let index = props.messages.length - 1; index >= 0; index--) {
    if (match(props.messages[index])) return props.messages[index].id
  }
  return 0
}
const latestIncoming = computed(() => lastMatchingID(message => message.sender !== props.self))
const latestVisitor = computed(() => lastMatchingID(message => message.sender === 'visitor'))

function showsAdminAuthor(message: SupportChatMessage) {
  return props.self === 'admin' && message.sender === 'admin'
}

function senderLabel(message: SupportChatMessage) {
  if (showsAdminAuthor(message)) {
    const author = message.admin_sender
    if (!author) return t('supportChat.authorNotRecorded')
    const name = [author.username?.trim(), author.email?.trim()].filter(Boolean).join(' · ')
    const administrator = name
      ? t('supportChat.assignment.namedAdministrator', { name, id: author.id })
      : t('supportChat.assignment.administrator', { id: author.id })
    return t('supportChat.replyAuthor', { administrator })
  }
  return message.sender === 'visitor' && props.customerLabel ? props.customerLabel : t(`supportChat.sender.${message.sender}`)
}

function formatTime(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : timeFormat.value.format(date)
}

let latestScrollFrame: number | undefined
function cancelLatestScroll() {
  if (latestScrollFrame !== undefined) cancelAnimationFrame(latestScrollFrame)
  latestScrollFrame = undefined
}
function scrollToLatest() {
  cancelLatestScroll()
  if (virtualized.value) {
    // The first render and variable-height measurements settle after mount.
    let remaining = 5
    const settle = () => {
      if (!scroller.value) return
      scroller.value.scrollTop = scroller.value.scrollHeight
      reportVisible()
      latestScrollFrame = --remaining > 0 ? requestAnimationFrame(settle) : undefined
    }
    latestScrollFrame = requestAnimationFrame(settle)
    return
  }
  if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
  reportVisible()
}

// A downloaded message is not a read message. Only acknowledge the latest
// customer message after the operator reaches the bottom in a visible tab.
function reportVisible() {
  const el = scroller.value
  if (!el || document.hidden || el.clientHeight <= 0) return
  const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight <= 1 &&
    (!virtualized.value || virtualItems.value.at(-1)?.index === props.messages.length - 1)
  const incoming = latestIncoming.value
  emit('pending', !atBottom && incoming > lastSeenMessageID)
  if (atBottom) {
    lastSeenMessageID = props.messages.at(-1)?.id ?? 0
    const through = latestVisitor.value
    if (through) emit('readThrough', through)
  }
}

defineExpose({ scrollToLatest })

let viewportObserver: ResizeObserver | undefined
onMounted(() => {
  document.addEventListener('visibilitychange', reportVisible)
  const el = scroller.value
  measureOffset()
  scrollToLatest()
  if (!el || typeof ResizeObserver === 'undefined') return
  let previousHeight = el.clientHeight
  let previousWidth = el.clientWidth
  viewportObserver = new ResizeObserver(() => {
    const height = el.clientHeight
    if (el.clientWidth !== previousWidth) {
      previousWidth = el.clientWidth
      virtualizer.value.measure()
    }
    measureOffset()
    // A taller account header can shrink the message viewport. Follow the
    // last message only if the operator was already at the bottom.
    if (props.keepLatestOnResize && height < previousHeight && el.scrollHeight - el.scrollTop - previousHeight <= 1) scrollToLatest()
    previousHeight = height
    reportVisible()
  })
  viewportObserver.observe(el)
})
onBeforeUnmount(() => {
  cancelLatestScroll()
  viewportObserver?.disconnect()
  document.removeEventListener('visibilitychange', reportVisible)
})
watch(() => props.messages, async (messages, previous) => {
  const el = scroller.value
  if (!el) return
  const height = el.scrollHeight
  const atEnd = height - el.scrollTop - el.clientHeight <= 48
  const prepended = previous.length && messages.length > previous.length && messages[0]?.id < previous[0]?.id
  const anchor = prepended ? Array.from(el.querySelectorAll<HTMLElement>('[data-message-id]')).find(row => row.getBoundingClientRect().bottom > el.getBoundingClientRect().top) : undefined
  const anchorID = anchor?.dataset.messageId
  const anchorTop = anchor?.getBoundingClientRect().top
  await nextTick()
  if (scroller.value !== el) return
  if (prepended && virtualized.value && anchorID && anchorTop !== undefined) {
    cancelLatestScroll()
    const index = messages.findIndex(message => String(message.id) === anchorID)
    const target = virtualizer.value.getOffsetForIndex(index, 'start')
    if (target) el.scrollTop = target[0]
    let remaining = 5
    const restore = () => {
      if (scroller.value !== el) return
      const row = el.querySelector<HTMLElement>(`[data-message-id="${anchorID}"]`)
      if (row) el.scrollTop += row.getBoundingClientRect().top - anchorTop
      latestScrollFrame = --remaining > 0 ? requestAnimationFrame(restore) : undefined
    }
    latestScrollFrame = requestAnimationFrame(restore)
  } else if (prepended) el.scrollTop += el.scrollHeight - height
  else if (atEnd || !previous.length || messages.at(-1)?.sender === props.self) scrollToLatest()
  reportVisible()
}, { flush: 'sync' })
watch(() => props.hasOlder, async () => { await nextTick(); measureOffset() })
</script>

<style scoped>
.support-chat-transcript {
  min-height: 0;
  min-width: 0;
  overflow: auto;
  overflow-anchor: none;
  overscroll-behavior: contain;
  scroll-padding-block: 0.75rem;
  padding: var(--support-chat-vertical-gutter, 1rem) var(--support-chat-gutter, 1rem);
  background: var(--color-bg-subtle);
}
.support-chat-transcript:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
.support-chat-transcript__column { width: min(100%, var(--support-chat-column-width, 100%)); margin-inline: auto; }
.support-chat-transcript__older { display: flex; min-height: 2.5rem; margin: 0 auto 1rem; }
.support-chat-messages { display: flex; flex-direction: column; }
.support-chat-row { display: flex; flex-direction: column; flex-shrink: 0; min-width: 0; }
.support-chat-row.has-previous { padding-block-start: 0.875rem; }
.support-chat-row.has-previous.is-continuation { padding-block-start: 0.25rem; }
.is-conversation .support-chat-row.has-previous { padding-block-start: 1.25rem; }
.is-conversation .support-chat-row.has-previous.is-continuation { padding-block-start: 0.5rem; }
.is-conversation .support-chat-row.has-time { padding-block-start: 0; }
.is-conversation .support-chat-row.has-previous.has-time { padding-block-start: 1.25rem; }
.support-chat-message {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  align-self: flex-start;
  max-width: min(88%, 36rem);
  min-width: 0;
}
.support-chat-message + .support-chat-message { margin-block-start: 0.875rem; }
.support-chat-message.is-continuation { margin-block-start: 0.25rem; }
.support-chat-message.is-own { align-items: flex-end; align-self: flex-end; }
.support-chat-message__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 0.5rem;
  margin: 0 0.1875rem 0.3125rem;
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  font-weight: 600;
}
.support-chat-message.is-own .support-chat-message__meta { justify-content: flex-end; }
.support-chat-message__meta > span { min-width: 0; overflow-wrap: anywhere; }
.support-chat-message__meta time { font-weight: 400; font-variant-numeric: tabular-nums; }
.support-chat-message__bubble {
  max-width: 100%;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--color-border);
  border-radius: 0.75rem 0.75rem 0.75rem 0.3125rem;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 0.875rem;
  font-weight: 400;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.support-chat-message.is-own .support-chat-message__bubble {
  border-color: var(--color-primary-border);
  border-radius: 0.75rem 0.75rem 0.3125rem 0.75rem;
  background: var(--color-primary-soft);
}
.is-conversation .support-chat-messages__time {
  align-self: center;
  margin-block: 0.25rem 1.5rem;
  color: var(--color-text-secondary);
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}
.is-conversation .support-chat-message + .support-chat-messages__time { margin-block-start: 1.5rem; }
.is-conversation .support-chat-message {
  max-width: min(82%, 42rem);
  padding-inline-start: 3.25rem;
}
.is-conversation .support-chat-message.is-own { padding-inline: 0 3.25rem; }
.is-conversation .support-chat-message + .support-chat-message { margin-block-start: 1.25rem; }
.is-conversation .support-chat-message.is-continuation { margin-block-start: 0.5rem; }
.support-chat-message__avatar {
  position: absolute;
  inset-inline-start: 0;
  inset-block-start: 0;
  display: grid;
  width: 2.5rem;
  height: 2.5rem;
  place-items: center;
  border: 1px solid var(--color-border);
  border-radius: 0.75rem;
  background: var(--color-surface);
  color: var(--color-text-secondary);
}
.is-own .support-chat-message__avatar {
  inset-inline: auto 0;
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary);
}
.is-conversation .support-chat-message__meta { margin: 0 0 0.375rem; font-weight: 400; }
.is-conversation .support-chat-message__bubble {
  position: relative;
  padding: 0.625rem 0.875rem;
  border-radius: 0.625rem;
  box-shadow: var(--shadow-xs);
  line-height: 1.65;
}
.is-conversation .support-chat-message__bubble::before {
  position: absolute;
  inset-inline-start: -0.3125rem;
  inset-block-start: 0.875rem;
  width: 0.5rem;
  height: 0.5rem;
  border-inline-start: 1px solid var(--color-border);
  border-block-end: 1px solid var(--color-border);
  background: inherit;
  transform: rotate(45deg);
  content: '';
}
.is-conversation .is-own .support-chat-message__bubble {
  background: color-mix(in srgb, var(--color-primary) 18%, var(--color-surface));
}
.is-conversation .is-own .support-chat-message__bubble::before {
  inset-inline: auto -0.3125rem;
  border-color: var(--color-primary-border);
  transform: rotate(225deg);
}
.is-conversation .is-continuation .support-chat-message__bubble::before { display: none; }
@media (max-width: 639px) {
  .is-conversation .support-chat-message { max-width: 92%; padding-inline-start: 2.75rem; }
  .is-conversation .support-chat-message.is-own { padding-inline: 0 2.75rem; }
  .is-conversation .support-chat-message__avatar { width: 2.125rem; height: 2.125rem; border-radius: 0.625rem; }
}
</style>
