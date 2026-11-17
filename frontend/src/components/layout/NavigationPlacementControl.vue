<template>
  <div ref="rootRef" class="console-navigation-control" @focusout="handleFocusOut">
    <button
      :id="triggerId"
      ref="triggerRef"
      type="button"
      class="console-navigation-trigger app-header-action"
      :aria-label="`${t('nav.navigationPlacement')}: ${t(`nav.navigationPlacement${placementTitle}`)}`"
      :title="t('nav.navigationPlacement')"
      aria-haspopup="menu"
      :aria-expanded="open"
      :aria-controls="menuId"
      @click="toggleMenu"
      @keydown.down.prevent="openMenu()"
      @keydown.up.prevent="openMenu(true)"
    >
      <svg class="console-navigation-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <rect x="3.5" y="4.5" width="17" height="15" rx="3" />
        <path v-if="appStore.navigationPlacement === 'bottom'" d="M4 14.5h16" />
        <path v-else :d="appStore.navigationPlacement === 'right' ? 'M15 5v14' : 'M9 5v14'" />
      </svg>
    </button>

    <Transition name="console-navigation-menu">
      <div
        v-if="open"
        :id="menuId"
        ref="menuRef"
        class="console-navigation-menu glass-popover"
        role="menu"
        :aria-labelledby="triggerId"
        @keydown="handleMenuKeydown"
      >
        <p class="console-navigation-menu-heading" aria-hidden="true">{{ t('nav.navigationPlacement') }}</p>
        <button
          v-for="placement in placements"
          :key="placement.value"
          type="button"
          class="console-navigation-option"
          role="menuitemradio"
          :aria-checked="appStore.navigationPlacement === placement.value"
          tabindex="-1"
          @click="selectPlacement(placement.value)"
        >
          <svg class="console-navigation-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
            <rect x="3.5" y="4.5" width="17" height="15" rx="3" />
            <path :d="placement.path" />
          </svg>
          <span>{{ t(placement.label) }}</span>
          <Icon v-if="appStore.navigationPlacement === placement.value" class="console-navigation-check" name="check" size="sm" aria-hidden="true" />
        </button>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import type { NavigationPlacement } from '@/stores/app'

const { t } = useI18n()
const appStore = useAppStore()
const instanceId = useId()
const triggerId = `navigation-placement-trigger-${instanceId}`
const menuId = `navigation-placement-menu-${instanceId}`
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)
const open = ref(false)
const placements = [
  { value: 'left', label: 'nav.navigationPlacementLeft', path: 'M9 5v14' },
  { value: 'right', label: 'nav.navigationPlacementRight', path: 'M15 5v14' },
  { value: 'bottom', label: 'nav.navigationPlacementBottom', path: 'M4 14.5h16' }
] as const
const placementTitle = computed(() => appStore.navigationPlacement.charAt(0).toUpperCase() + appStore.navigationPlacement.slice(1))

function getMenuItems(): HTMLButtonElement[] {
  return [...(menuRef.value?.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]') ?? [])]
}

async function openMenu(last = false) {
  open.value = true
  await nextTick()
  const items = getMenuItems()
  const selected = placements.findIndex(placement => placement.value === appStore.navigationPlacement)
  items[last ? items.length - 1 : selected]?.focus()
}

function toggleMenu() {
  if (open.value) open.value = false
  else void openMenu()
}

function closeAndRestoreFocus() {
  open.value = false
  triggerRef.value?.focus()
}

function selectPlacement(placement: NavigationPlacement) {
  appStore.setNavigationPlacement(placement)
  closeAndRestoreFocus()
}

function handleMenuKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeAndRestoreFocus()
    return
  }
  if (event.key === 'Tab') {
    // Move from the trigger in native DOM order; menu items stay out of the tab order.
    triggerRef.value?.focus()
    open.value = false
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const items = getMenuItems()
  const current = items.indexOf(document.activeElement as HTMLButtonElement)
  const index = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1
    : (current + (event.key === 'ArrowUp' ? -1 : 1) + items.length) % items.length
  items[index]?.focus()
}

function handleFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !rootRef.value?.contains(event.relatedTarget)) open.value = false
}

function handleOutsidePointer(event: PointerEvent) {
  if (event.target instanceof Node && !rootRef.value?.contains(event.target)) open.value = false
}

watch(open, value => {
  if (value) document.addEventListener('pointerdown', handleOutsidePointer)
  else document.removeEventListener('pointerdown', handleOutsidePointer)
})

onBeforeUnmount(() => document.removeEventListener('pointerdown', handleOutsidePointer))
</script>
