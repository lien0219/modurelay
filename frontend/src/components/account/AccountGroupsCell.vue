<template>
  <div v-if="groups && groups.length > 0" class="relative max-w-56">
    <!-- 限制列宽但不裁切行高，完整显示分组名称和 +N 按钮 -->
    <div class="flex flex-wrap gap-1">
      <GroupBadge
        v-for="group in displayGroups"
        :key="group.id"
        :name="group.name"
        :platform="group.platform"
        :subscription-type="group.subscription_type"
        :rate-multiplier="group.rate_multiplier"
        :show-rate="false"
        :truncate="false"
        class="min-w-0 max-w-full"
      />
      <!-- 更多数量徽章 -->
      <button
        v-if="hiddenCount > 0"
        ref="moreButtonRef"
        @click.stop="showPopover = !showPopover"
        class="inline-flex items-center gap-0.5 rounded-md px-1.5 py-0.5 text-xs font-medium bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-300 dark:hover:bg-dark-500 transition-colors cursor-pointer whitespace-nowrap"
      >
        <span>+{{ hiddenCount }}</span>
      </button>
    </div>

    <!-- Popover 显示完整列表 -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-100 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div
          v-if="showPopover"
          ref="popoverRef"
          class="account-groups-popover fixed z-50 flex min-w-48 max-w-96 flex-col rounded-lg border border-gray-200 bg-white p-3 shadow-lg dark:border-dark-600 dark:bg-dark-800"
          :style="popoverStyle"
        >
          <div ref="popoverHeaderRef" class="mb-2 flex shrink-0 items-center justify-between">
            <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.groupCountTotal', { count: groups.length }) }}
            </span>
            <button
              @click="showPopover = false"
              class="rounded p-0.5 text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
            >
              <svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
              </svg>
            </button>
          </div>
          <div ref="popoverContentRef" class="flex min-h-0 max-h-64 flex-wrap gap-1.5 overflow-y-auto">
            <GroupBadge
              v-for="group in groups"
              :key="group.id"
              :name="group.name"
              :platform="group.platform"
              :subscription-type="group.subscription_type"
              :rate-multiplier="group.rate_multiplier"
              :show-rate="false"
              :truncate="false"
              class="min-w-0 max-w-full"
            />
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 点击外部关闭 popover -->
    <div
      v-if="showPopover"
      class="fixed inset-0 z-40"
      @click="showPopover = false"
    />
  </div>
  <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
</template>

<script setup lang="ts">
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { Group } from '@/types'
import { getVisibleViewport } from '@/utils/viewport'

interface Props {
  groups: Group[] | null | undefined
  maxDisplay?: number
}

const props = withDefaults(defineProps<Props>(), {
  maxDisplay: 4
})

const { t } = useI18n()

const moreButtonRef = ref<HTMLElement | null>(null)
const popoverRef = ref<HTMLElement | null>(null)
const popoverHeaderRef = ref<HTMLElement | null>(null)
const popoverContentRef = ref<HTMLElement | null>(null)
const showPopover = ref(false)
const popoverStyle = ref<Record<string, string>>({ visibility: 'hidden' })
let positionFrame: number | undefined
let resizeObserver: ResizeObserver | undefined
let listenedViewport: VisualViewport | null = null
let listening = false

// 显示的分组（最多显示 maxDisplay 个）
const displayGroups = computed(() => {
  if (!props.groups) return []
  if (props.groups.length <= props.maxDisplay) {
    return props.groups
  }
  // 留一个位置给 +N 按钮
  return props.groups.slice(0, props.maxDisplay - 1)
})

// 隐藏的数量
const hiddenCount = computed(() => {
  if (!props.groups) return 0
  if (props.groups.length <= props.maxDisplay) return 0
  return props.groups.length - (props.maxDisplay - 1)
})

// Popover 位置样式
function updatePosition() {
  const trigger = moreButtonRef.value
  const popover = popoverRef.value
  if (!trigger || !popover) return
  const rect = trigger.getBoundingClientRect()
  const viewport = getVisibleViewport()
  const padding = 8
  const gap = 8
  const maxWidth = Math.max(0, Math.min(384, viewport.width - padding * 2))
  const width = Math.min(popover.offsetWidth || 384, maxWidth)
  const anchorTop = Math.max(viewport.top + padding, Math.min(rect.top, viewport.bottom - padding))
  const anchorBottom = Math.max(viewport.top + padding, Math.min(rect.bottom, viewport.bottom - padding))
  const above = Math.max(0, anchorTop - viewport.top - padding - gap)
  const below = Math.max(0, viewport.bottom - padding - anchorBottom - gap)
  const style = window.getComputedStyle(popover)
  const insets = [style.paddingTop, style.paddingBottom, style.borderTopWidth, style.borderBottomWidth]
    .reduce((total, value) => total + (Number.parseFloat(value) || 0), 0)
  const contentHeight = popoverContentRef.value?.scrollHeight ?? 0
  const preferredHeight = contentHeight > 0
    ? (popoverHeaderRef.value?.offsetHeight ?? 0) + 8 + Math.min(256, contentHeight) + insets
    : popover.scrollHeight || popover.offsetHeight
  const openAbove = below < preferredHeight && above > below
  const maxHeight = openAbove ? above : below
  const height = Math.min(preferredHeight, maxHeight)
  const left = Math.max(viewport.left + padding, Math.min(rect.left, viewport.right - padding - width))
  popoverStyle.value = {
    top: `${openAbove ? anchorTop - gap - height : anchorBottom + gap}px`,
    left: `${left}px`,
    minWidth: `${Math.min(192, maxWidth)}px`,
    maxWidth: `${maxWidth}px`,
    maxHeight: `${maxHeight}px`,
  }
}

function onViewportChange(event?: Event) {
  if (!showPopover.value || (event?.target instanceof Node && popoverRef.value?.contains(event.target))) return
  if (positionFrame !== undefined) return
  positionFrame = window.requestAnimationFrame(() => {
    positionFrame = undefined
    if (showPopover.value) updatePosition()
  })
}

// 关闭 popover 的键盘事件
const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape') {
    showPopover.value = false
  }
}

function startListeners() {
  if (listening) return
  listening = true
  window.addEventListener('keydown', handleKeydown)
  window.addEventListener('resize', onViewportChange, { passive: true })
  window.addEventListener('scroll', onViewportChange, { capture: true, passive: true })
  listenedViewport = window.visualViewport
  listenedViewport?.addEventListener('resize', onViewportChange, { passive: true })
  listenedViewport?.addEventListener('scroll', onViewportChange, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => onViewportChange())
    if (popoverRef.value) resizeObserver.observe(popoverRef.value)
    if (moreButtonRef.value) resizeObserver.observe(moreButtonRef.value)
    if (popoverContentRef.value) resizeObserver.observe(popoverContentRef.value)
  }
}

function stopListeners() {
  if (positionFrame !== undefined) window.cancelAnimationFrame(positionFrame)
  positionFrame = undefined
  resizeObserver?.disconnect()
  resizeObserver = undefined
  if (!listening) return
  listening = false
  window.removeEventListener('keydown', handleKeydown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
  listenedViewport?.removeEventListener('resize', onViewportChange)
  listenedViewport?.removeEventListener('scroll', onViewportChange)
  listenedViewport = null
}

watch(showPopover, (open) => {
  if (open) {
    startListeners()
    updatePosition()
  } else {
    stopListeners()
    popoverStyle.value = { visibility: 'hidden' }
  }
}, { flush: 'post' })
onBeforeUnmount(stopListeners)
</script>
