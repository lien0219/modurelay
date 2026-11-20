<template>
  <div ref="rootRef" class="key-group-select" :class="{ 'key-group-select-compact': compact }">
    <button
      :id="id"
      ref="triggerRef"
      type="button"
      class="key-group-trigger"
      :disabled="disabled"
      aria-haspopup="dialog"
      :aria-expanded="isOpen"
      :aria-controls="isOpen ? popupId : undefined"
      :aria-label="ariaLabel || t('keys.groupLabel')"
      :title="triggerTitle || selectedOption?.disabledReason || selectedOption?.label"
      @click="isOpen = !isOpen"
      @keydown.down.prevent="isOpen = true"
      @keydown.up.prevent="isOpen = true"
    >
      <span class="key-group-value">
        <slot name="selected" :option="selectedOption">
          <GroupBadge v-if="selectedOption" v-bind="badgeProps(selectedOption)" full-name-title />
          <span v-else class="text-gray-400">{{ placeholder || t('keys.selectGroup') }}</span>
        </slot>
      </span>
      <Icon name="chevronDown" size="sm" class="shrink-0 text-gray-400 transition-transform duration-150" :class="{ 'rotate-180': isOpen }" />
    </button>

    <Teleport to="body">
      <Transition name="key-group-popup">
        <div
          v-if="isOpen"
          :id="popupId"
          ref="popupRef"
          class="key-group-popup glass-popover scrollable-popover"
          :style="popupStyle"
          role="dialog"
          :aria-label="t('keys.groupLabel')"
          @click.stop
          @mousedown.stop
          @keydown="onKeydown"
          @focusout="onFocusOut"
        >
          <div class="key-group-search">
            <Icon name="search" size="sm" class="shrink-0 text-gray-400" />
            <input
              ref="searchRef"
              v-model="searchQuery"
              type="search"
              :placeholder="t('keys.searchGroup')"
              :aria-label="t('keys.searchGroup')"
              autocomplete="off"
            />
          </div>
          <div ref="optionsRef" class="key-group-options">
            <section v-for="section in filteredSections" :key="section.key" :data-group-category="section.key">
              <button
                type="button"
                class="key-group-heading"
                :aria-expanded="!isCollapsed(section.key)"
                :aria-controls="`${popupId}-${section.key}`"
                @click="toggleSection(section.key)"
                @keydown.enter.stop.prevent="toggleSection(section.key)"
                @keydown.space.stop.prevent="toggleSection(section.key)"
              >
                <Icon :name="section.key === 'regular' ? 'users' : 'group'" size="sm" />
                <span class="min-w-0 flex-1 truncate text-left">{{ t(`keys.groupCategories.${section.key}`) }}</span>
                <span class="text-xs font-normal tabular-nums">{{ section.options.length }}</span>
                <Icon name="chevronDown" size="sm" :class="{ '-rotate-90': isCollapsed(section.key) }" />
              </button>
              <div
                v-if="!isCollapsed(section.key)"
                :id="`${popupId}-${section.key}`"
                role="listbox"
                :aria-label="t(`keys.groupCategories.${section.key}`)"
              >
                <button
                  v-for="option in section.options"
                  :id="`${popupId}-option-${option.value}`"
                  :key="option.value"
                  type="button"
                  role="option"
                  tabindex="-1"
                  class="key-group-option"
                  :class="{
                    'key-group-option-selected': modelValue === option.value,
                    'key-group-option-unauthorized': option.disabled
                  }"
                  :data-group-id="option.value"
                  :aria-selected="modelValue === option.value"
                  :aria-disabled="option.disabled"
                  :title="option.disabledReason ? `${option.label}\n${option.disabledReason}` : option.label"
                  :aria-description="option.disabledReason"
                  @click="choose(option)"
                  @focus="focusedId = option.value"
                >
                  <GroupOptionItem
                    v-bind="badgeProps(option)"
                    :description="option.description"
                    :selected="modelValue === option.value"
                    full-name-title
                  />
                </button>
              </div>
            </section>
            <p v-if="filteredSections.length === 0" class="key-group-empty">
              {{ options.length === 0 ? t('common.noGroupsAvailable') : t('keys.noGroupFound') }}
            </p>
          </div>
          <p v-if="disabledReason" role="status" class="key-group-denial">{{ disabledReason }}</p>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import { buildKeyGroupSections, type KeyGroupCategory, type KeyGroupOption } from '@/utils/key-group-options'

const props = withDefaults(defineProps<{
  modelValue: number | null
  options: KeyGroupOption[]
  id?: string
  ariaLabel?: string
  placeholder?: string
  triggerTitle?: string
  disabled?: boolean
  compact?: boolean
}>(), { disabled: false, compact: false })
const emit = defineEmits<{
  'update:modelValue': [value: number]
  denied: [reason: string]
}>()
const { t } = useI18n()
const popupId = `key-groups-${Math.random().toString(36).slice(2, 10)}`
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const popupRef = ref<HTMLElement | null>(null)
const searchRef = ref<HTMLInputElement | null>(null)
const optionsRef = ref<HTMLElement | null>(null)
const isOpen = ref(false)
const searchQuery = ref('')
const disabledReason = ref('')
const focusedId = ref<number | null>(null)
const collapsed = ref(new Set<KeyGroupCategory>())
const searchCollapsed = ref(new Set<KeyGroupCategory>())
const popupStyle = ref<Record<string, string>>({})
const selectedOption = computed(() => props.options.find((option) => option.value === props.modelValue))
// Sorting is cached independently of query/collapse/focus changes. Closed table
// selectors do not evaluate this computed value or render any list entries.
const sortedSections = computed(() => buildKeyGroupSections(props.options).map((section) => ({
  ...section,
  searchEntries: section.options.map((option) => ({ option, text: `${option.label}\n${option.description || ''}`.toLowerCase() }))
})))
const query = computed(() => searchQuery.value.trim().toLowerCase())
const filteredSections = computed(() => sortedSections.value.map((section) => ({
  key: section.key,
  options: query.value
    ? section.searchEntries.filter((entry) => entry.text.includes(query.value)).map((entry) => entry.option)
    : section.options
})).filter((section) => section.options.length > 0))
const isCollapsed = (key: KeyGroupCategory) => (query.value ? searchCollapsed.value : collapsed.value).has(key)
const enabledOptions = computed(() => filteredSections.value.flatMap((section) =>
  isCollapsed(section.key) ? [] : section.options.filter((option) => !option.disabled)
))

const badgeProps = (option: KeyGroupOption) => ({
  name: option.label,
  userWhitelistAllowed: option.userWhitelistAllowed,
  platform: option.platform,
  subscriptionType: option.subscriptionType,
  rateMultiplier: option.rate,
  userRateMultiplier: option.userRate,
  peakRateEnabled: option.peakRateEnabled,
  peakStart: option.peakStart,
  peakEnd: option.peakEnd,
  peakRateMultiplier: option.peakRateMultiplier
})

const toggleSection = (key: KeyGroupCategory) => {
  const state = query.value ? searchCollapsed.value : collapsed.value
  if (state.has(key)) state.delete(key)
  else state.add(key)
}

const close = (restoreFocus = false) => {
  isOpen.value = false
  if (restoreFocus) triggerRef.value?.focus()
}

const choose = (option: KeyGroupOption) => {
  // Re-read current props to cover a policy refresh between render and click.
  const current = props.options.find((item) => item.value === option.value)
  if (!current || props.disabled) return
  if (current.disabled) {
    disabledReason.value = current.disabledReason || t('common.groupUnauthorizedHint')
    emit('denied', disabledReason.value)
    return
  }
  emit('update:modelValue', current.value)
  close(true)
}

const focusOption = async (index: number) => {
  const option = enabledOptions.value[index]
  if (!option) return
  focusedId.value = option.value
  await nextTick()
  const element = document.getElementById(`${popupId}-option-${option.value}`)
  element?.focus({ preventScroll: true })
  element?.scrollIntoView?.({ block: 'nearest' })
}

const onKeydown = (event: KeyboardEvent) => {
  if (event.isComposing) return
  // Escape must close this popup without also closing its parent key dialog.
  event.stopPropagation()
  const count = enabledOptions.value.length
  const index = enabledOptions.value.findIndex((option) => option.value === focusedId.value)
  if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) {
    event.preventDefault()
    if (!count) return
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? count - 1
      : event.key === 'ArrowDown' ? (index + 1) % count : (index < 0 ? count - 1 : (index - 1 + count) % count)
    void focusOption(next)
  } else if (event.key === 'Enter') {
    event.preventDefault()
    const targetId = (event.target as HTMLElement).closest<HTMLElement>('[data-group-id]')?.dataset.groupId
    const option = targetId === undefined
      ? enabledOptions.value[index < 0 ? 0 : index]
      : props.options.find((item) => item.value === Number(targetId))
    if (option) choose(option)
  } else if (event.key === 'Escape') {
    event.preventDefault()
    close(true)
  } else if (event.key === 'Tab') {
    const headings = popupRef.value?.querySelectorAll<HTMLButtonElement>('.key-group-heading')
    const lastHeading = headings?.[headings.length - 1]
    const lastSection = lastHeading?.closest('section')
    if ((event.shiftKey && event.target === searchRef.value) || (!event.shiftKey && lastSection?.contains(event.target as Node))) {
      // Restore the trigger before the browser advances to the adjacent form control.
      close(true)
    }
  }
}

const updatePosition = () => {
  const trigger = triggerRef.value
  if (!trigger || !isOpen.value) return
  const rect = trigger.getBoundingClientRect()
  const viewport = window.visualViewport
  const leftEdge = (viewport?.offsetLeft ?? 0) + 8
  const topEdge = (viewport?.offsetTop ?? 0) + 8
  const rightEdge = leftEdge + (viewport?.width ?? window.innerWidth) - 16
  const bottomEdge = topEdge + (viewport?.height ?? window.innerHeight) - 16
  const width = Math.max(0, Math.min(Math.max(420, rect.width), rightEdge - leftEdge))
  const anchorTop = Math.max(topEdge, Math.min(rect.top, bottomEdge))
  const anchorBottom = Math.max(topEdge, Math.min(rect.bottom, bottomEdge))
  const below = Math.max(0, bottomEdge - anchorBottom - 4)
  const above = Math.max(0, anchorTop - topEdge - 4)
  const onTop = below < 400 && above > below
  const position: Record<string, string> = {
    width: `${width}px`,
    left: `${Math.max(leftEdge, Math.min(rect.left, rightEdge - width))}px`,
    maxHeight: `${Math.min(400, onTop ? above : below)}px`
  }
  if (onTop) position.bottom = `${window.innerHeight - anchorTop + 4}px`
  else position.top = `${anchorBottom + 4}px`
  popupStyle.value = position
}

const onOutsideClick = (event: MouseEvent) => {
  const target = event.target as Node
  if (!rootRef.value?.contains(target) && !popupRef.value?.contains(target)) close()
}
const onScroll = (event: Event) => {
  if (!popupRef.value?.contains(event.target as Node)) updatePosition()
}
const onFocusOut = async (event: FocusEvent) => {
  // A browser may dispatch focusout before the mousedown default action moves
  // focus into the clicked option. RelatedTarget is authoritative in that
  // interval; avoid closing the popup before the option can receive focus.
  const nextTarget = event.relatedTarget as Node | null
  if (nextTarget && (rootRef.value?.contains(nextTarget) || popupRef.value?.contains(nextTarget))) return
  await nextTick()
  if (!rootRef.value?.contains(document.activeElement) && !popupRef.value?.contains(document.activeElement)) close()
}
const removeListeners = () => {
  document.removeEventListener('click', onOutsideClick)
  window.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', updatePosition)
  window.visualViewport?.removeEventListener('resize', updatePosition)
  window.visualViewport?.removeEventListener('scroll', updatePosition)
}
watch(isOpen, async (open) => {
  disabledReason.value = ''
  if (!open) { removeListeners(); return }
  if (props.disabled) { close(); return }
  searchQuery.value = ''
  focusedId.value = null
  updatePosition()
  document.addEventListener('click', onOutsideClick)
  window.addEventListener('scroll', onScroll, { capture: true, passive: true })
  window.addEventListener('resize', updatePosition)
  window.visualViewport?.addEventListener('resize', updatePosition)
  window.visualViewport?.addEventListener('scroll', updatePosition)
  await nextTick()
  if (isOpen.value) searchRef.value?.focus()
})
watch(query, () => {
  searchCollapsed.value.clear()
  focusedId.value = null
  disabledReason.value = ''
  if (optionsRef.value) optionsRef.value.scrollTop = 0
})
watch(() => props.disabled, (disabled) => { if (disabled) close() })
onUnmounted(removeListeners)
</script>

<style scoped>
.key-group-select { min-width: 0; max-width: 100%; }
.key-group-trigger {
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 36px;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  padding: 8px 12px;
  color: var(--color-text-primary);
  background: var(--color-surface);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
  font-size: 14px;
  text-align: left;
  transition: border-color 150ms ease, background-color 150ms ease, box-shadow 150ms ease;
}
.key-group-trigger:hover { border-color: var(--color-primary-border); }
.key-group-trigger[aria-expanded='true'] { border-color: var(--color-primary); box-shadow: 0 0 0 3px var(--color-primary-ring); }
.key-group-trigger:disabled { cursor: not-allowed; opacity: 0.6; }
.key-group-trigger:focus-visible,
.key-group-heading:focus-visible,
.key-group-option:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: -2px;
}
.key-group-value { display: flex; min-width: 0; flex: 1; align-items: center; gap: 8px; overflow: hidden; }
.key-group-value :deep(> span) { min-width: 0; max-width: 100%; }
.key-group-select-compact .key-group-trigger {
  width: 100%;
  max-width: 100%;
  min-height: 36px;
  border-color: transparent;
  border-radius: 8px;
  padding: 4px 8px;
  background: transparent;
  box-shadow: none;
}
.key-group-select-compact .key-group-trigger:hover { background: var(--color-surface-soft); }
.key-group-popup {
  position: fixed;
  z-index: 100000020;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  color: var(--color-text-primary);
  background: var(--color-surface-overlay);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-overlay);
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
  pointer-events: auto;
}
.key-group-search { display: flex; min-height: 44px; flex-shrink: 0; align-items: center; gap: 8px; border-bottom: 1px solid var(--color-border-subtle); padding: 10px 12px; background: var(--color-surface-soft); }
.key-group-search input {
  width: 0;
  min-width: 0;
  flex: 1;
  outline: none;
  background: transparent;
  color: var(--color-text-primary);
  font-size: 14px;
}
.key-group-search:focus-within { box-shadow: inset 0 -2px var(--color-primary); }
.key-group-options {
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 4px;
  scrollbar-width: thin;
  scrollbar-color: var(--color-border-strong) transparent;
  background: var(--color-surface-overlay);
}
.key-group-options::-webkit-scrollbar { width: 6px; }
.key-group-options::-webkit-scrollbar-thumb { border-radius: 6px; background: var(--color-border-strong); }
.key-group-heading {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  width: 100%;
  min-height: 36px;
  align-items: center;
  gap: 8px;
  border-radius: 6px;
  padding: 6px 10px;
  background: var(--color-surface-raised);
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 600;
}
.key-group-option {
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 44px;
  border-radius: 8px;
  padding: 10px;
  text-align: left;
  transition: background-color 150ms ease;
}
.key-group-option:hover { background: var(--color-surface-soft); }
.key-group-option-selected { background: var(--color-primary-soft); }
.key-group-option-unauthorized { cursor: not-allowed; color: var(--color-text-muted); }
.key-group-popup :deep(.groupOptionItemBadge) { min-width: 0; max-width: 100%; }
.key-group-popup :deep(.groupOptionItemBadge > .truncate) { overflow: visible; white-space: normal; text-overflow: clip; overflow-wrap: anywhere; }
.key-group-empty { padding: 24px 12px; text-align: center; font-size: 14px; color: var(--color-text-muted); }
.key-group-denial { flex-shrink: 0; border-top: 1px solid var(--color-border-subtle); padding: 8px 12px; font-size: 12px; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.key-group-popup-enter-active,
.key-group-popup-leave-active { transition: opacity 150ms ease; }
.key-group-popup-enter-from,
.key-group-popup-leave-to { opacity: 0; }
@media (max-width: 640px) {
  .key-group-trigger,
  .key-group-heading { min-height: 44px; }
}
@media (pointer: coarse) {
  .key-group-trigger,
  .key-group-heading,
  .key-group-select-compact .key-group-trigger { min-height: 44px; }
}
@media (forced-colors: active) {
  .key-group-trigger,
  .key-group-popup { border-color: ButtonText; box-shadow: none; }
  .key-group-option-selected { color: HighlightText; background: Highlight; }
}
@media (prefers-reduced-motion: reduce) {
  .key-group-trigger,
  .key-group-option,
  .key-group-popup-enter-active,
  .key-group-popup-leave-active { transition: none; }
}
</style>
