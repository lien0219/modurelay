<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { getVisibleViewport } from '@/utils/viewport'

const props = withDefaults(defineProps<{
  content?: string
  trigger?: 'hover' | 'click'
  widthClass?: string
}>(), {
  trigger: 'hover',
  widthClass: 'w-64',
})

const show = ref(false)
const triggerRef = useTemplateRef<HTMLElement>('trigger')
const tooltipRef = useTemplateRef<HTMLElement>('tooltip')
const tooltipContentRef = useTemplateRef<HTMLElement>('tooltipContent')
const tooltipStyle = ref<Record<string, string>>({ top: '0px', left: '0px' })
const tooltipPlacement = ref<'top' | 'bottom'>('top')
const tooltipArrowLeft = ref('50%')
let positionFrame: number | undefined
let resizeObserver: ResizeObserver | undefined
let listenedViewport: VisualViewport | null = null
let listening = false

function openTooltip() {
  show.value = true
}

function closeTooltip() {
  show.value = false
}

function onEnter() {
  if (props.trigger !== 'hover') return
  openTooltip()
}

function isInside(container: HTMLElement | null, target: EventTarget | null): boolean {
  return target instanceof Node && !!container?.contains(target)
}

// 悬停模式下指针在触发图标与提示框之间往返时保持打开，便于选中提示里的文字。
function onLeave(event: MouseEvent) {
  if (props.trigger !== 'hover') return
  if (isInside(tooltipRef.value, event.relatedTarget)) return
  closeTooltip()
}

function onTooltipLeave(event: MouseEvent) {
  if (props.trigger !== 'hover') return
  if (isInside(triggerRef.value, event.relatedTarget)) return
  closeTooltip()
}

function onFocusIn() {
  if (props.trigger !== 'hover') return
  openTooltip()
}

function onFocusOut() {
  if (props.trigger !== 'hover') return
  closeTooltip()
}

function onClick(event: MouseEvent) {
  if (props.trigger !== 'click') return
  event.stopPropagation()
  if (show.value) {
    closeTooltip()
    return
  }
  openTooltip()
}

function onDocumentClick(event: MouseEvent) {
  if (props.trigger !== 'click' || !show.value) return
  const target = event.target as Node | null
  if (!target) return
  if (triggerRef.value?.contains(target) || tooltipRef.value?.contains(target)) return
  closeTooltip()
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (props.trigger !== 'click') return
  if (event.key === 'Escape') {
    closeTooltip()
  }
}

function onViewportChange(event?: Event) {
  if (!show.value || (event?.target instanceof Node && tooltipRef.value?.contains(event.target))) return
  if (positionFrame !== undefined) return
  positionFrame = window.requestAnimationFrame(() => {
    positionFrame = undefined
    if (show.value) updatePosition()
  })
}

function updatePosition() {
  const el = triggerRef.value
  const tooltip = tooltipRef.value
  if (!el || !tooltip) return
  const rect = el.getBoundingClientRect()
  const viewport = getVisibleViewport()
  const padding = 8
  const gap = 8
  const maxWidth = Math.max(0, viewport.width - padding * 2)
  const width = Math.min(tooltip.offsetWidth || 256, maxWidth)
  const anchorTop = Math.max(viewport.top + padding, Math.min(rect.top, viewport.bottom - padding))
  const anchorBottom = Math.max(viewport.top + padding, Math.min(rect.bottom, viewport.bottom - padding))
  const above = Math.max(0, anchorTop - viewport.top - padding - gap)
  const below = Math.max(0, viewport.bottom - padding - anchorBottom - gap)
  const contentHeight = tooltipContentRef.value?.scrollHeight ?? 0
  const style = window.getComputedStyle(tooltip)
  const insets = [style.paddingTop, style.paddingBottom, style.borderTopWidth, style.borderBottomWidth]
    .reduce((total, value) => total + (Number.parseFloat(value) || 0), 0)
  const preferredHeight = contentHeight > 0 ? contentHeight + insets : tooltip.scrollHeight || tooltip.offsetHeight
  const openAbove = above >= preferredHeight || above >= below
  const maxHeight = openAbove ? above : below
  const height = Math.min(preferredHeight, maxHeight)
  const center = rect.left + rect.width / 2
  const left = Math.max(viewport.left + padding, Math.min(center - width / 2, viewport.right - padding - width))
  tooltipPlacement.value = openAbove ? 'top' : 'bottom'
  tooltipArrowLeft.value = `${Math.max(8, Math.min(center - left, width - 8))}px`
  tooltipStyle.value = {
    top: `${openAbove ? anchorTop - gap - height : anchorBottom + gap}px`,
    left: `${left}px`,
    maxWidth: `${maxWidth}px`,
    maxHeight: `${maxHeight}px`,
    '--help-tooltip-content-height': `${Math.max(0, maxHeight - insets)}px`,
  }
}

function startListeners() {
  if (listening) return
  listening = true
  document.addEventListener('click', onDocumentClick, true)
  document.addEventListener('keydown', onDocumentKeydown)
  window.addEventListener('resize', onViewportChange, { passive: true })
  window.addEventListener('scroll', onViewportChange, { capture: true, passive: true })
  listenedViewport = window.visualViewport
  listenedViewport?.addEventListener('resize', onViewportChange, { passive: true })
  listenedViewport?.addEventListener('scroll', onViewportChange, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => onViewportChange())
    if (tooltipRef.value) resizeObserver.observe(tooltipRef.value)
    if (triggerRef.value) resizeObserver.observe(triggerRef.value)
  }
}

function stopListeners() {
  if (positionFrame !== undefined) window.cancelAnimationFrame(positionFrame)
  positionFrame = undefined
  resizeObserver?.disconnect()
  resizeObserver = undefined
  if (!listening) return
  listening = false
  document.removeEventListener('click', onDocumentClick, true)
  document.removeEventListener('keydown', onDocumentKeydown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
  listenedViewport?.removeEventListener('resize', onViewportChange)
  listenedViewport?.removeEventListener('scroll', onViewportChange)
  listenedViewport = null
}

watch(show, (open) => {
  if (open) {
    startListeners()
    updatePosition()
  } else stopListeners()
}, { flush: 'post' })
onBeforeUnmount(stopListeners)
</script>

<template>
  <div
    ref="trigger"
    class="group relative ml-1 inline-flex items-center align-middle"
    @mouseenter="onEnter"
    @mouseleave="onLeave"
    @focusin="onFocusIn"
    @focusout="onFocusOut"
    @click="onClick"
  >
    <!-- Trigger Icon -->
    <slot name="trigger">
      <button
        type="button"
        class="help-tooltip-trigger inline-flex h-4 w-4 cursor-help items-center justify-center rounded-sm text-gray-400 transition-colors hover:text-primary-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:text-gray-500 dark:hover:text-primary-400"
        :aria-label="content || undefined"
      >
        <svg
          class="h-4 w-4"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
          stroke-width="2"
          aria-hidden="true"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"
          />
        </svg>
      </button>
    </slot>

    <!-- Teleport to body to escape modal overflow clipping -->
    <Teleport to="body">
      <!-- before: 伪元素向下延伸一段透明区域，盖住提示框与触发图标之间的空隙，让指针能连续移入提示框。 -->
      <div
        ref="tooltip"
        v-show="show"
        role="tooltip"
        :class="[
          'help-tooltip-panel fixed z-[99999] rounded-lg bg-gray-900 p-3 text-xs leading-relaxed text-white shadow-xl ring-1 ring-white/10 selection:bg-primary-200 selection:text-gray-900 before:absolute before:inset-x-0 before:top-full before:h-3 dark:bg-gray-800 dark:selection:bg-primary-200 dark:selection:text-gray-900',
          props.widthClass,
          { 'help-tooltip-below': tooltipPlacement === 'bottom' },
        ]"
        :style="tooltipStyle"
        @mouseleave="onTooltipLeave"
      >
        <div ref="tooltipContent" class="help-tooltip-content">
        <button
          v-if="props.trigger === 'click'"
          type="button"
          class="help-tooltip-close absolute right-1.5 top-1.5 rounded p-1 text-gray-300 transition-colors hover:bg-white/10 hover:text-white"
          aria-label="Close"
          @click.stop="closeTooltip"
        >
          <svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
          </svg>
        </button>
        <slot>{{ content }}</slot>
        </div>
        <div class="help-tooltip-arrow absolute h-2 w-2 -translate-x-1/2 rotate-45 bg-gray-900 dark:bg-gray-800" :style="{ left: tooltipArrowLeft, top: tooltipPlacement === 'bottom' ? '-4px' : undefined, bottom: tooltipPlacement === 'top' ? '-4px' : undefined }"></div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.help-tooltip-panel {
  overflow-wrap: anywhere;
}
.help-tooltip-content {
  max-height: var(--help-tooltip-content-height, none);
  overflow-y: auto;
  overscroll-behavior: contain;
}
.help-tooltip-below::before {
  top: auto;
  bottom: 100%;
}
/* Shared console appearance is opt-in; other surfaces retain their defaults. */
html.mr-console-theme .help-tooltip-trigger {
  color: var(--color-text-muted);
  transition: color 160ms ease;
}
html.mr-console-theme .help-tooltip-trigger:hover { color: var(--color-primary); }
html.mr-console-theme .help-tooltip-trigger:focus-visible,
html.mr-console-theme .help-tooltip-close:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}
html.mr-console-theme .help-tooltip-panel {
  max-width: calc(100vw - 24px);
  border: 1px solid var(--glass-border);
  border-radius: 14px;
  color: var(--color-text-primary);
  background-color: var(--glass-fallback-strong);
  box-shadow: var(--shadow-overlay), inset 0 1px 0 var(--glass-highlight);
  overflow-wrap: anywhere;
  animation: help-tooltip-reveal 140ms var(--ease-standard);
}
html.mr-console-theme .help-tooltip-panel::selection,
html.mr-console-theme .help-tooltip-panel :deep(::selection) {
  color: var(--color-text-primary);
  background-color: var(--color-primary-soft);
}
html.mr-console-theme .help-tooltip-close {
  display: inline-flex;
  min-width: 24px;
  min-height: 24px;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  transition: color 160ms ease, background-color 160ms ease;
}
html.mr-console-theme .help-tooltip-close:hover {
  color: var(--color-text-primary);
  background-color: var(--color-surface-soft);
}
html.mr-console-theme .help-tooltip-arrow {
  border-right: 1px solid var(--glass-border);
  border-bottom: 1px solid var(--glass-border);
  background-color: var(--color-surface-raised);
}
@keyframes help-tooltip-reveal {
  from { opacity: 0; }
  to { opacity: 1; }
}
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  html.mr-console-theme .help-tooltip-panel {
    background-color: var(--glass-bg-strong);
    -webkit-backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
    backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
  }
}
@media (prefers-reduced-motion: reduce) {
  html.mr-console-theme .help-tooltip-panel { animation: none; }
}
@media (forced-colors: active) {
  html.mr-console-theme .help-tooltip-panel {
    border-color: CanvasText;
    color: CanvasText;
    background: Canvas;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }
  html.mr-console-theme .help-tooltip-arrow { border-color: CanvasText; background: Canvas; }
  html.mr-console-theme .help-tooltip-trigger:focus-visible,
html.mr-console-theme .help-tooltip-close:focus-visible { outline-color: Highlight; }
}
</style>
