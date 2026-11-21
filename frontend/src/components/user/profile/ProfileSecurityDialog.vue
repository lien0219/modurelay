<template>
  <div ref="overlay" class="profile-security-modal fixed inset-0 z-50 overflow-y-auto" @click.self="emit('close')">
    <slot />
  </div>
</template>

<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { setModalScrollLock } from '@/composables/modalScrollLock'

const emit = defineEmits<{ close: [] }>()
const overlay = ref<HTMLElement | null>(null)
const scrollLockOwner = Symbol('ProfileSecurityDialog')
let previousActiveElement: HTMLElement | null = null
let observer: MutationObserver | null = null
let disposed = false

const panel = () => overlay.value?.querySelector<HTMLElement>('[role="dialog"]') ?? null
const focusableElements = (element: HTMLElement) => Array.from(element.querySelectorAll<HTMLElement>(
  'a[href], button:not(:disabled), input:not(:disabled):not([type="hidden"]), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])'
)).filter((item) => !item.closest('[hidden], [aria-hidden="true"]') && item.tabIndex >= 0)

function focusElement(element: HTMLElement): void {
  try { element.focus({ preventScroll: true }) } catch { element.focus() }
}

function topmostDialog(): HTMLElement | undefined {
  const dialogs = Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"]'))
    .filter((item) => !item.closest('[hidden], [aria-hidden="true"]'))
  return dialogs[dialogs.length - 1]
}

function focusInside(): void {
  const element = panel()
  if (!element || disposed || topmostDialog() !== element) return
  if (document.activeElement !== element && element.contains(document.activeElement)) return
  const controls = focusableElements(element)
  const target = controls.find((item) => item.hasAttribute('autofocus'))
    ?? controls.find((item) => item instanceof HTMLInputElement)
    ?? controls[0]
    ?? element
  focusElement(target)
}

function handleKeydown(event: KeyboardEvent): void {
  const element = panel()
  if (!element || topmostDialog() !== element || event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopImmediatePropagation()
    emit('close')
    return
  }
  if (event.key !== 'Tab') return
  const controls = focusableElements(element)
  const first = controls[0]
  const last = controls[controls.length - 1]
  if (!first) {
    event.preventDefault()
    focusElement(element)
  } else if (!element.contains(document.activeElement) || document.activeElement === element) {
    event.preventDefault()
    focusElement(event.shiftKey ? last : first)
  } else if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    focusElement(last)
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    focusElement(first)
  }
}

onMounted(async () => {
  previousActiveElement = document.activeElement instanceof HTMLElement ? document.activeElement : null
  setModalScrollLock(scrollLockOwner, true)
  document.addEventListener('keydown', handleKeydown, true)
  await nextTick()
  if (disposed) return
  const element = panel()
  if (element) element.tabIndex = -1
  focusInside()
  if (element) {
    observer = new MutationObserver(focusInside)
    observer.observe(element, { childList: true, subtree: true, attributes: true, attributeFilter: ['disabled'] })
  }
})

onUnmounted(() => {
  disposed = true
  observer?.disconnect()
  document.removeEventListener('keydown', handleKeydown, true)
  setModalScrollLock(scrollLockOwner, false)
  const remainingDialog = topmostDialog()
  if (remainingDialog) {
    if (!remainingDialog.contains(document.activeElement)) {
      const target = previousActiveElement?.isConnected && remainingDialog.contains(previousActiveElement)
        ? previousActiveElement
        : focusableElements(remainingDialog)[0] ?? remainingDialog
      if (target === remainingDialog && !target.hasAttribute('tabindex')) target.tabIndex = -1
      focusElement(target)
    }
  } else if (previousActiveElement?.isConnected) {
    focusElement(previousActiveElement)
  }
})
</script>
