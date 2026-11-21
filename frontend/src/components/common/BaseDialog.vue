<template>
  <Teleport :to="teleportTarget">
    <AnimatePresence>
      <motion.div
        v-if="show"
        :key="dialogId"
        :class="['modal-overlay', 'viewport-scrim', overlayClass]"
        :style="zIndexStyle"
        :aria-labelledby="dialogId"
        role="dialog"
        aria-modal="true"
        :initial="overlayInitial"
        :animate="overlayAnimate"
        :exit="overlayExit"
        :transition="overlayTransition"
        @click.self="handleClose"
      >
        <motion.div
          ref="dialogRef"
          tabindex="-1"
          :class="['modal-content', 'base-dialog-panel', widthClasses, { 'base-dialog-panel-compact': width === 'narrow' }]"
          :initial="panelInitial"
          :animate="panelAnimate"
          :exit="panelExit"
          :transition="panelTransition"
          @click.stop
        >
          <!-- Header -->
          <div class="modal-header">
            <slot name="header" :title-id="dialogId">
              <h3 :id="dialogId" class="modal-title">
                {{ title }}
              </h3>
              <button
                v-if="showCloseButton"
                @click="emit('close')"
                class="base-dialog-close -mr-2 rounded-xl p-2 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/30 focus-visible:ring-offset-2 dark:text-dark-500 dark:hover:bg-dark-700 dark:hover:text-dark-300 dark:focus-visible:ring-offset-dark-900"
                :aria-label="closeLabel"
              >
                <Icon name="x" size="md" />
              </button>
            </slot>
          </div>

          <!-- Body -->
          <div ref="modalBodyRef" class="modal-body">
            <slot></slot>
          </div>

          <!-- Footer -->
          <div v-if="$slots.footer" class="modal-footer">
            <slot name="footer"></slot>
          </div>
        </motion.div>
      </motion.div>
    </AnimatePresence>
  </Teleport>
</template>

<script lang="ts">
let dialogIdCounter = 0
const openDialogs = new Set<string>()
</script>

<script setup lang="ts">
import { computed, watch, onMounted, onBeforeUnmount, onUnmounted, ref, nextTick, getCurrentInstance } from 'vue'
import { AnimatePresence, motion } from 'motion-v'
import Icon from '@/components/icons/Icon.vue'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'
import { setModalScrollLock } from '@/composables/modalScrollLock'

// 生成唯一ID以避免多个对话框时ID冲突
const dialogId = `modal-title-${++dialogIdCounter}`
const scrollLockOwner = Symbol('BaseDialog')
const instance = getCurrentInstance()
const closeLabel = computed(() => {
  const translate = instance?.appContext.config.globalProperties.$t
  return typeof translate === 'function' ? translate('common.close') : 'Close modal'
})

// 焦点管理
const dialogRef = ref<HTMLElement | null>(null)
const modalBodyRef = ref<HTMLElement | null>(null)
let previousActiveElement: HTMLElement | null = null
const portalTabOwners = new WeakMap<KeyboardEvent, HTMLElement>()
let focusGeneration = 0
let mounted = false
let disposed = false
let pendingFocusReturn: {
  target: HTMLElement | null
  panel: HTMLElement | null
  focused: Element | null
  ownedFocus: boolean
} | null = null

type DialogWidth = 'narrow' | 'normal' | 'wide' | 'extra-wide' | 'full'

interface Props {
  show: boolean
  title: string
  width?: DialogWidth
  closeOnEscape?: boolean
  closeOnClickOutside?: boolean
  showCloseButton?: boolean
  zIndex?: number
  teleportTarget?: string | HTMLElement
  overlayClass?: string
}

interface Emits {
  (e: 'close'): void
}

const props = withDefaults(defineProps<Props>(), {
  width: 'normal',
  closeOnEscape: true,
  closeOnClickOutside: false,
  showCloseButton: true,
  zIndex: 50,
  teleportTarget: 'body',
  overlayClass: ''
})

const emit = defineEmits<Emits>()
const prefersReducedMotion = usePrefersReducedMotion()

const overlayInitial = computed(() => ({ opacity: 0 }))
const overlayAnimate = computed(() => ({ opacity: 1 }))
const overlayExit = computed(() => ({ opacity: 0 }))
const overlayTransition = computed(() => ({
  duration: prefersReducedMotion.value ? 0.01 : 0.2,
  ease: 'easeOut'
}))

const panelInitial = computed(() =>
  prefersReducedMotion.value
    ? { opacity: 0 }
    : { opacity: 0, scale: 0.97, y: 6 }
)
const panelAnimate = computed(() =>
  prefersReducedMotion.value
    ? { opacity: 1 }
    : { opacity: 1, scale: 1, y: 0 }
)
const panelExit = computed(() =>
  prefersReducedMotion.value
    ? { opacity: 0 }
    : { opacity: 0, scale: 0.97, y: 6 }
)
const panelTransition = computed(() => ({
  duration: prefersReducedMotion.value ? 0.01 : 0.22,
  ease: 'easeOut'
}))

// Custom z-index style (overrides the default z-50 from CSS)
const zIndexStyle = computed(() => {
  return props.zIndex !== 50 ? { zIndex: props.zIndex } : undefined
})

const widthClasses = computed(() => {
  // Width guidance: narrow=confirm/short prompts, normal=standard forms,
  // wide=multi-section forms or rich content, extra-wide=analytics/tables,
  // full=full-screen or very dense layouts.
  const widths: Record<DialogWidth, string> = {
    narrow: 'max-w-md',
    normal: 'max-w-lg',
    wide: 'w-full sm:max-w-2xl md:max-w-3xl lg:max-w-4xl',
    'extra-wide': 'w-full sm:max-w-3xl md:max-w-4xl lg:max-w-5xl xl:max-w-6xl',
    full: 'w-full sm:max-w-4xl md:max-w-5xl lg:max-w-6xl xl:max-w-7xl'
  }
  return widths[props.width]
})

const resolveDialogEl = (): HTMLElement | null => {
  const value = dialogRef.value as unknown
  if (!value) return null
  if (value instanceof HTMLElement) return value
  const maybeEl = (value as { $el?: unknown }).$el
  return maybeEl instanceof HTMLElement ? maybeEl : null
}

const focusableControls = (element: HTMLElement): HTMLElement[] => Array.from(element.querySelectorAll<HTMLElement>(
  'a[href], button:not(:disabled), input:not(:disabled):not([type="hidden"]), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])'
)).filter((control) => {
  if (control.tabIndex < 0 || control.closest('[hidden], [inert], [aria-hidden="true"]')) return false
  for (let current: HTMLElement | null = control; current && current !== element; current = current.parentElement) {
    const style = window.getComputedStyle(current)
    if (style.display === 'none' || style.visibility === 'hidden' || style.visibility === 'collapse') return false
  }
  return true
})

const focusControl = (element: HTMLElement) => {
  try { element.focus({ preventScroll: true }) } catch { element.focus() }
}

// A trusted key event can flush a closing Select's Vue update between its
// listener and document bubbling, so retain ownership before that update.
const capturePortalTabOwner = (event: KeyboardEvent) => {
  if (!props.show || event.key !== 'Tab' || event.isComposing || event.keyCode === 229) return
  if ([...openDialogs].pop() !== dialogId) return
  const dialogEl = resolveDialogEl()
  const target = event.target
  if (!dialogEl || !(target instanceof Node) || dialogEl.contains(target)) return
  const owner = focusableControls(dialogEl).find((control) => control.getAttribute('aria-controls')?.split(/\s+/)
    .some((id) => document.getElementById(id)?.contains(target)))
  if (owner) portalTabOwners.set(event, owner)
}

// Bubble after each control's own keyboard handler, including body-mounted menus.
const handleTab = (event: KeyboardEvent) => {
  if (!props.show || event.key !== 'Tab' || event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if ([...openDialogs].pop() !== dialogId) return
  const dialogEl = resolveDialogEl()
  const target = event.target
  if (!dialogEl || !(target instanceof Node)) return
  const controls = focusableControls(dialogEl)
  const first = controls[0]
  const last = controls[controls.length - 1]
  if (!dialogEl.contains(target)) {
    // A Select closes its portal before this bubbles. Use its ARIA ownership
    // to continue in the modal's tab order instead of the body portal order.
    const owner = portalTabOwners.get(event)
    const ownerIndex = owner ? controls.indexOf(owner) : -1
    if (ownerIndex < 0) return
    event.preventDefault()
    focusControl(controls[(ownerIndex + (event.shiftKey ? -1 : 1) + controls.length) % controls.length])
  } else if (!first) {
    event.preventDefault()
    focusControl(dialogEl)
  } else if (document.activeElement === dialogEl) {
    event.preventDefault()
    focusControl(event.shiftKey ? last : first)
  } else if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    focusControl(last)
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    focusControl(first)
  }
}

const handleClose = () => {
  if (props.closeOnClickOutside) {
    emit('close')
  }
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.isComposing || event.keyCode === 229) return
  if (props.show && props.closeOnEscape && event.key === 'Escape' && [...openDialogs].pop() === dialogId) {
    emit('close')
  }
}

const updateScrollLock = (isOpen: boolean) => {
  if (isOpen) openDialogs.add(dialogId)
  else openDialogs.delete(dialogId)
  setModalScrollLock(scrollLockOwner, isOpen)
}

const queueFocusReturn = () => {
  const panel = resolveDialogEl()
  const focused = document.activeElement
  pendingFocusReturn ??= {
    target: previousActiveElement,
    panel,
    focused,
    ownedFocus: !!panel && !!focused && (panel.contains(focused) || focusableControls(panel).some((control) =>
      control.getAttribute('aria-controls')?.split(/\s+/).some((id) => document.getElementById(id)?.contains(focused))))
  }
  const request = ++focusGeneration
  void nextTick(() => {
    if (request !== focusGeneration) return
    const snapshot = pendingFocusReturn
    pendingFocusReturn = null
    previousActiveElement = null
    if (!snapshot?.ownedFocus) return

    // Wait until the closing DOM is removed. A navigation or another control
    // may already have taken focus; closing an old dialog must not steal it.
    const active = document.activeElement
    if (active && active !== document.body && active !== document.documentElement &&
      active !== snapshot.focused && !snapshot.panel?.contains(active)) return

    const remainingId = [...openDialogs].pop()
    if (remainingId) {
      const remaining = document.getElementById(remainingId)?.closest<HTMLElement>('.base-dialog-panel')
      if (!remaining || remaining.contains(active)) return
      const target = snapshot.target?.isConnected && remaining.contains(snapshot.target)
        ? snapshot.target
        : focusableControls(remaining)[0] ?? remaining
      focusControl(target)
    } else if (snapshot.target?.isConnected) {
      focusControl(snapshot.target)
    }
  })
}

// Prevent body scroll when modal is open and manage focus
watch(
  () => props.show,
  async (isOpen) => {
    if (isOpen) {
      const request = ++focusGeneration
      const openingDuringMount = !mounted
      pendingFocusReturn = null
      // 保存当前焦点元素
      previousActiveElement = document.activeElement instanceof HTMLElement ? document.activeElement : null
      // 使用CSS类而不是直接操作style,更易于管理多个对话框
      updateScrollLock(true)

      // 等待DOM更新后设置焦点到对话框
      await nextTick()
      // An immediate setup watcher can resolve before a child's mounted hook
      // queues its close/covering-dialog render. Let that mount update settle.
      if (openingDuringMount) await nextTick()
      if (disposed || request !== focusGeneration || !props.show || [...openDialogs].pop() !== dialogId) return
      if (modalBodyRef.value) {
        modalBodyRef.value.scrollTop = 0
      }
      const dialogEl = resolveDialogEl()
      if (dialogEl) {
        focusControl(focusableControls(dialogEl)[0] ?? dialogEl)
      }
    } else {
      updateScrollLock(false)
      queueFocusReturn()
    }
  },
  { immediate: true }
)

onMounted(() => {
  mounted = true
  document.addEventListener('keydown', handleEscape)
  document.addEventListener('keydown', capturePortalTabOwner, true)
  document.addEventListener('keydown', handleTab)
})

onBeforeUnmount(() => {
  disposed = true
  updateScrollLock(false)
  // A parent v-if can remove the component without a show=false update.
  // Capture ownership before removal, then restore after the render settles.
  queueFocusReturn()
})

onUnmounted(() => {
  document.removeEventListener('keydown', handleEscape)
  document.removeEventListener('keydown', capturePortalTabOwner, true)
  document.removeEventListener('keydown', handleTab)
  // 确保组件卸载时移除滚动锁定
  updateScrollLock(false)
})
</script>

<style scoped>
/* Shared console appearance is opt-in; other surfaces retain their defaults. */
html.mr-console-theme .base-dialog-panel {
  border: 1px solid var(--color-border);
  border-radius: 22px;
  color: var(--color-text-primary);
  background-color: var(--color-surface-raised);
  box-shadow: var(--shadow-overlay), inset 0 1px 0 var(--glass-highlight);
}

html.mr-console-theme .base-dialog-panel .modal-header,
html.mr-console-theme .base-dialog-panel .modal-footer {
  border-color: var(--color-border-subtle);
}

html.mr-console-theme .base-dialog-panel .modal-header { gap: 12px; align-items: flex-start; border-radius: 22px 22px 0 0; }
html.mr-console-theme .base-dialog-panel .modal-footer { border-radius: 0 0 22px 22px; }
html.mr-console-theme .base-dialog-panel .modal-title { min-width: 0; overflow-wrap: anywhere; color: var(--color-text-primary); }

html.mr-console-theme .base-dialog-close {
  display: inline-flex;
  flex-shrink: 0;
  min-width: 36px;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  transition: color 160ms ease, background-color 160ms ease;
}

html.mr-console-theme .base-dialog-close:hover {
  color: var(--color-text-primary);
  background-color: var(--color-surface-soft);
}

html.mr-console-theme .base-dialog-close:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  html.mr-console-theme .base-dialog-panel-compact {
    border-color: var(--glass-border);
    background-color: var(--glass-bg-strong);
    -webkit-backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
    backdrop-filter: blur(var(--glass-blur-strong)) saturate(var(--glass-saturate));
  }
}

@media (pointer: coarse) {
  html.mr-console-theme .base-dialog-close { min-width: 44px; min-height: 44px; }
}

@media (forced-colors: active) {
  html.mr-console-theme .base-dialog-panel,
html.mr-console-theme .base-dialog-panel-compact {
    border-color: CanvasText;
    background: Canvas;
    color: CanvasText;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }
  html.mr-console-theme .base-dialog-close:focus-visible { outline-color: Highlight; }
}
</style>
