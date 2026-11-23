<template>
  <section
    v-if="tickerItems.length"
    class="announcement-broadcast"
    :class="{ 'is-paused': isPaused }"
    data-testid="announcement-broadcast"
    role="region"
    :aria-label="t('announcements.broadcastRegion')"
    @mouseenter="pointerPaused = true"
    @mouseleave="pointerPaused = false"
    @focusin="focusWithin = true"
    @focusout="handleFocusOut"
  >
    <span class="announcement-broadcast__label">
      <Icon name="megaphone" size="sm" aria-hidden="true" />
      <span>{{ t('announcements.broadcastLabel') }}</span>
    </span>

    <button
      v-if="currentAnnouncement"
      type="button"
      class="announcement-broadcast__item"
      :data-testid="`announcement-broadcast-item-${currentAnnouncement.id}`"
      :aria-label="`${currentAnnouncement.title}: ${currentMessage}`"
      aria-live="off"
      @click="openDetails(currentAnnouncement)"
    >
      <span
        ref="messageViewport"
        class="announcement-broadcast__message"
        data-testid="announcement-broadcast-message"
      >
        <span
          class="announcement-broadcast__track"
          :class="{ 'is-scrolling': shouldScrollMessage }"
          :style="{
            '--announcement-scroll-duration': messageScrollDuration,
            '--announcement-scroll-distance': messageScrollDistance,
          }"
          data-testid="announcement-broadcast-track"
        >
          <span
            ref="messageCopy"
            class="announcement-broadcast__copy"
            data-testid="announcement-broadcast-message-copy"
          >
            <strong>{{ currentAnnouncement.title }}</strong>
            <span>{{ currentMessage }}</span>
          </span>
          <span
            v-for="copyIndex in duplicateCopyCount"
            :key="copyIndex"
            class="announcement-broadcast__copy"
            data-testid="announcement-broadcast-message-copy-duplicate"
            aria-hidden="true"
          >
            <strong>{{ currentAnnouncement.title }}</strong>
            <span>{{ currentMessage }}</span>
          </span>
        </span>
      </span>
    </button>

    <div
      class="announcement-broadcast__pager"
      role="group"
      :aria-label="t('announcements.broadcastNavigation')"
    >
      <button
        type="button"
        class="announcement-broadcast__control"
        data-testid="announcement-broadcast-previous"
        :aria-label="t('announcements.previousBroadcast')"
        :title="t('announcements.previousBroadcast')"
        :disabled="currentIndex <= 0"
        @click="showPrevious"
      >
        <Icon name="chevronLeft" size="sm" aria-hidden="true" />
      </button>
      <span
        class="announcement-broadcast__position"
        data-testid="announcement-broadcast-position"
        :aria-label="t('announcements.broadcastPosition', { current: currentIndex + 1, total: tickerItems.length })"
      >{{ currentIndex + 1 }} / {{ tickerItems.length }}</span>
      <button
        type="button"
        class="announcement-broadcast__control"
        data-testid="announcement-broadcast-next"
        :aria-label="t('announcements.nextBroadcast')"
        :title="t('announcements.nextBroadcast')"
        :disabled="currentIndex < 0 || currentIndex >= tickerItems.length - 1"
        @click="showNext"
      >
        <Icon name="chevronRight" size="sm" aria-hidden="true" />
      </button>
      <span class="announcement-broadcast__separator" aria-hidden="true"></span>
      <button
        type="button"
        class="announcement-broadcast__view"
        data-testid="announcement-broadcast-view"
        :aria-label="t('announcements.viewBroadcast')"
        :title="t('announcements.viewBroadcast')"
        @click="openCurrentDetails"
      >
        <span>{{ t('announcements.viewBroadcast') }}</span>
        <Icon name="arrowRight" size="sm" aria-hidden="true" />
      </button>
    </div>

    <button
      type="button"
      class="announcement-broadcast__dismiss"
      data-testid="announcement-broadcast-dismiss"
      :aria-label="t('announcements.dismissBroadcast')"
      :title="t('announcements.dismissBroadcast')"
      @click="dismissCurrent"
    >
      <Icon name="x" size="sm" aria-hidden="true" />
    </button>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAnnouncementStore } from '@/stores/announcements'
import type { UserAnnouncement } from '@/types'

const AUTO_ADVANCE_MS = 8000

const { t } = useI18n()
const announcementStore = useAnnouncementStore()
const currentAnnouncementId = ref<number | null>(null)
const pointerPaused = ref(false)
const focusWithin = ref(false)
const reducedMotion = ref(false)
const pageHidden = ref(false)
const messageViewport = ref<HTMLElement | null>(null)
const messageCopy = ref<HTMLElement | null>(null)
const messageViewportWidth = ref(0)
const messageScrollWidth = ref(0)
const MESSAGE_COPY_GAP = 24

const tickerItems = computed(() => [...announcementStore.broadcastAnnouncements].sort((a, b) => {
  const aCreatedAt = Date.parse(a.created_at)
  const bCreatedAt = Date.parse(b.created_at)
  const aTime = Number.isFinite(aCreatedAt) ? aCreatedAt : 0
  const bTime = Number.isFinite(bCreatedAt) ? bCreatedAt : 0
  return bTime - aTime || b.id - a.id
}))
const currentIndex = computed(() => tickerItems.value.findIndex(
  (announcement) => announcement.id === currentAnnouncementId.value
))
const currentAnnouncement = computed(() => (
  currentIndex.value < 0 ? null : tickerItems.value[currentIndex.value]
))
const currentMessage = computed(() => currentAnnouncement.value
  ? markdownText(currentAnnouncement.value.content)
  : '')
const isPaused = computed(() => (
  pointerPaused.value ||
  focusWithin.value ||
  reducedMotion.value ||
  pageHidden.value ||
  !!announcementStore.currentDetailAnnouncement
))
const shouldScrollMessage = computed(() => (
  !reducedMotion.value && messageViewportWidth.value > 0 && messageScrollWidth.value > 0
))
const messageCycleWidth = computed(() => messageScrollWidth.value + MESSAGE_COPY_GAP)
const duplicateCopyCount = computed(() => (
  shouldScrollMessage.value
    ? Math.max(1, Math.ceil((messageViewportWidth.value + MESSAGE_COPY_GAP) / messageCycleWidth.value))
    : 0
))
const messageScrollDistance = computed(() => `-${messageCycleWidth.value}px`)
const messageScrollDuration = computed(() => (
  `${Math.max(8, Math.min(60, messageCycleWidth.value / 35))}s`
))

let rotationTimer: number | null = null
let motionQuery: MediaQueryList | null = null
let messageResizeObserver: ResizeObserver | null = null

function markdownText(content: string) {
  if (!content) return ''
  const html = DOMPurify.sanitize(marked.parse(content, { breaks: true, gfm: true }) as string)
  return new DOMParser().parseFromString(html, 'text/html').body.textContent?.replace(/\s+/g, ' ').trim() ?? ''
}

function openDetails(announcement: UserAnnouncement) {
  announcementStore.openAnnouncementDetails(announcement)
}

function openCurrentDetails() {
  if (currentAnnouncement.value) openDetails(currentAnnouncement.value)
}

function showPrevious() {
  if (currentIndex.value > 0) {
    currentAnnouncementId.value = tickerItems.value[currentIndex.value - 1].id
  }
}

function showNext() {
  if (currentIndex.value >= 0 && currentIndex.value < tickerItems.value.length - 1) {
    currentAnnouncementId.value = tickerItems.value[currentIndex.value + 1].id
  }
}

function dismissCurrent() {
  const current = currentAnnouncement.value
  if (!current) return

  const next = tickerItems.value[currentIndex.value + 1] ?? tickerItems.value[currentIndex.value - 1] ?? null
  announcementStore.dismissBroadcast(current.id)
  currentAnnouncementId.value = next?.id ?? null
}

function handleFocusOut(event: FocusEvent) {
  const nextTarget = event.relatedTarget
  const currentTarget = event.currentTarget
  if (!(currentTarget instanceof HTMLElement) || !(nextTarget instanceof Node) || !currentTarget.contains(nextTarget)) {
    focusWithin.value = false
  }
}

function updateReducedMotion(event?: MediaQueryListEvent) {
  reducedMotion.value = event?.matches ?? motionQuery?.matches ?? false
}

function measureMessageSize() {
  const viewport = messageViewport.value
  const content = messageCopy.value
  if (!viewport || !content) {
    messageViewportWidth.value = 0
    messageScrollWidth.value = 0
    return
  }

  messageViewportWidth.value = viewport.clientWidth
  messageScrollWidth.value = content.scrollWidth
}

function observeMessageElements() {
  if (!messageResizeObserver) return
  messageResizeObserver.disconnect()
  if (messageViewport.value) messageResizeObserver.observe(messageViewport.value)
  if (messageCopy.value) messageResizeObserver.observe(messageCopy.value)
}

function clearRotationTimer() {
  if (rotationTimer === null) return
  window.clearTimeout(rotationTimer)
  rotationTimer = null
}

function scheduleRotation() {
  clearRotationTimer()
  if (
    typeof window === 'undefined' ||
    typeof document === 'undefined' ||
    isPaused.value ||
    tickerItems.value.length < 2 ||
    document.visibilityState === 'hidden'
  ) return

  rotationTimer = window.setTimeout(() => {
    rotationTimer = null
    const nextIndex = currentIndex.value >= tickerItems.value.length - 1 ? 0 : currentIndex.value + 1
    currentAnnouncementId.value = tickerItems.value[nextIndex]?.id ?? null
  }, AUTO_ADVANCE_MS)
}

function handleVisibilityChange() {
  pageHidden.value = document.visibilityState === 'hidden'
  scheduleRotation()
}

watch([currentAnnouncementId, currentMessage], measureMessageSize, { flush: 'post' })
watch([messageViewport, messageCopy], () => {
  observeMessageElements()
  measureMessageSize()
}, { flush: 'post' })

watch(tickerItems, (items) => {
  if (!items.length) {
    currentAnnouncementId.value = null
  } else if (!items.some((item) => item.id === currentAnnouncementId.value)) {
    currentAnnouncementId.value = items[0].id
  }
}, { immediate: true })

watch(
  [currentAnnouncementId, isPaused, () => tickerItems.value.length],
  scheduleRotation,
  { immediate: true }
)

onMounted(() => {
  motionQuery = window.matchMedia?.('(prefers-reduced-motion: reduce)') ?? null
  updateReducedMotion()
  motionQuery?.addEventListener('change', updateReducedMotion)
  document.addEventListener('visibilitychange', handleVisibilityChange)
  window.addEventListener('resize', measureMessageSize)
  pageHidden.value = document.visibilityState === 'hidden'
  if (typeof ResizeObserver !== 'undefined') {
    messageResizeObserver = new ResizeObserver(measureMessageSize)
    observeMessageElements()
  }
  measureMessageSize()
  scheduleRotation()
})

onBeforeUnmount(() => {
  clearRotationTimer()
  motionQuery?.removeEventListener('change', updateReducedMotion)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  window.removeEventListener('resize', measureMessageSize)
  messageResizeObserver?.disconnect()
})
</script>

<style scoped>
.announcement-broadcast {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  min-height: 44px;
  padding: 4px 12px;
  border-bottom: 1px solid var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger);
}

html.dark .announcement-broadcast {
  border-bottom-color: var(--color-danger-emphasis);
  background: var(--color-danger-emphasis);
  color: var(--color-on-danger-emphasis);
}

.announcement-broadcast__label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  padding-right: 8px;
  font-size: 13px;
  font-weight: 650;
  white-space: nowrap;
}

.announcement-broadcast__item {
  display: flex;
  min-width: 0;
  min-height: 36px;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: 13px;
  line-height: 1.35;
  text-align: left;
}

.announcement-broadcast__message {
  display: block;
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
}

.announcement-broadcast__track {
  display: flex;
  width: max-content;
  align-items: center;
  gap: 24px;
}

.announcement-broadcast__track.is-scrolling {
  animation: announcement-broadcast-scroll var(--announcement-scroll-duration) linear infinite;
}

.announcement-broadcast__copy {
  display: inline-flex;
  width: max-content;
  flex: none;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
}

.announcement-broadcast__copy strong {
  flex: none;
  font-weight: 650;
}

.announcement-broadcast__copy > span {
  white-space: nowrap;
}

.announcement-broadcast.is-paused .announcement-broadcast__track.is-scrolling {
  animation-play-state: paused;
}

@keyframes announcement-broadcast-scroll {
  to {
    transform: translateX(var(--announcement-scroll-distance));
  }
}

@media (prefers-reduced-motion: reduce) {
  .announcement-broadcast__track.is-scrolling {
    animation: none;
  }
}

.announcement-broadcast__pager {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}

.announcement-broadcast__control,
.announcement-broadcast__view,
.announcement-broadcast__dismiss {
  display: inline-flex;
  min-width: 36px;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
}

.announcement-broadcast__control:disabled {
  cursor: default;
  opacity: 0.48;
}

.announcement-broadcast__position {
  min-width: 42px;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.announcement-broadcast__separator {
  width: 1px;
  height: 18px;
  margin-inline: 3px;
  background: currentColor;
  opacity: 0.28;
}

.announcement-broadcast__view {
  padding-inline: 6px;
}

.announcement-broadcast__dismiss {
  width: 36px;
}

.announcement-broadcast :is(button:not(:disabled)):hover {
  background: color-mix(in srgb, var(--color-danger) 10%, transparent);
}

.announcement-broadcast :is(button):focus-visible {
  outline: 2px solid var(--color-primary-ring);
  outline-offset: 2px;
}

@media (max-width: 640px) {
  .announcement-broadcast {
    grid-template-columns: auto minmax(0, 1fr) 44px;
    grid-template-rows: 40px 40px;
    gap: 0 4px;
    min-height: 84px;
    padding: 2px 8px;
  }

  .announcement-broadcast__label {
    grid-column: 1;
    grid-row: 1;
    gap: 4px;
    padding-right: 4px;
    font-size: 12px;
  }

  .announcement-broadcast__item {
    grid-column: 2;
    grid-row: 1;
    gap: 5px;
    font-size: 12px;
  }

  .announcement-broadcast__pager {
    grid-column: 1 / -1;
    grid-row: 2;
    justify-self: center;
    gap: 6px;
  }

  .announcement-broadcast__control,
  .announcement-broadcast__view {
    min-width: 40px;
    min-height: 40px;
  }

  .announcement-broadcast__view {
    width: 40px;
    padding: 0;
  }

  .announcement-broadcast__view span {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
  }

  .announcement-broadcast__dismiss {
    grid-column: 3;
    grid-row: 1;
    width: 40px;
    min-height: 40px;
  }

  .announcement-broadcast__separator {
    height: 16px;
  }
}
</style>
