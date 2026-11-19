<template>
  <div class="relative" ref="containerRef">
    <label v-if="label" :for="triggerId" class="input-label mb-1.5 block" :class="labelStateClass">
      {{ label }}
      <span v-if="required" class="text-red-500" aria-hidden="true">*</span>
    </label>
    <button
      :id="triggerId"
      ref="triggerRef"
      type="button"
      @click="toggle"
      :disabled="disabled"
      :aria-expanded="isOpen"
      :aria-controls="isOpen ? instanceId : undefined"
      aria-haspopup="listbox"
      :aria-invalid="!!error || undefined"
      :aria-required="required || undefined"
      :aria-describedby="ariaDescriptionId"
      :aria-label="ariaLabelText"
      :title="selectedOption ? getDisabledReason(selectedOption) || selectedLabel : undefined"
      :aria-description="selectedOption ? getDisabledReason(selectedOption) : undefined"
      :class="[
        'select-trigger',
        isOpen && 'select-trigger-open',
        error && 'select-trigger-error',
        success && !error && 'select-trigger-success',
        disabled && 'select-trigger-disabled'
      ]"
      @keydown.down.prevent="onTriggerKeyDown"
      @keydown.up.prevent="onTriggerKeyDown"
    >
      <span class="select-value">
        <slot name="selected" :option="selectedOption">
          {{ selectedLabel }}
          <span v-if="selectedOption?.disabled && selectedOption.disabledLabel" class="ml-1 text-xs text-gray-500 dark:text-gray-400">
            {{ selectedOption.disabledLabel }}
          </span>
        </slot>
      </span>
      <span
        v-if="clearable && hasValue && !disabled"
        class="select-clear"
        role="button"
        tabindex="-1"
        :aria-label="t('common.clear')"
        @click.stop="clearSelection"
        @mousedown.stop
        @keydown.enter.stop.prevent="clearSelection"
      >
        <Icon name="x" size="sm" />
      </span>
      <span class="select-icon">
        <Icon
          name="chevronDown"
          size="md"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </span>
    </button>

    <!-- Teleport dropdown to body to escape stacking context -->
    <Teleport to="body">
      <Transition name="select-dropdown">
        <div
          v-if="isOpen"
          :id="instanceId"
          ref="dropdownRef"
          class="select-dropdown-portal glass-popover scrollable-popover"
          :class="[instanceId]"
          :style="dropdownStyle"
          role="listbox"
          tabindex="-1"
          @click.stop
          @mousedown.stop
          @keydown="onDropdownKeyDown"
        >
          <!-- Search input -->
          <div v-if="isSearchable" class="select-search">
            <Icon name="search" size="sm" class="select-search-icon text-gray-400" />
            <input
              ref="searchInputRef"
              v-model="searchQuery"
              type="text"
              :placeholder="searchPlaceholderText"
              :aria-label="searchPlaceholderText"
              class="select-search-input"
              @click.stop
            />
          </div>

          <!-- Options list -->
          <div class="select-options" ref="optionsListRef">
            <div
              v-for="(option, index) in filteredOptions"
              :key="`${typeof getOptionValue(option)}:${String(getOptionValue(option) ?? '')}`"
              role="option"
              :aria-selected="isSelected(option)"
              :aria-disabled="isOptionDisabled(option)"
              :title="getDisabledReason(option) || getOptionLabel(option)"
              :aria-description="getDisabledReason(option)"
              @click.stop="handleOptionClick(option)"
              @mouseenter="handleOptionMouseEnter(option, index)"
              :class="[
                'select-option',
                isGroupHeaderOption(option) && 'select-option-group',
                isSelected(option) && 'select-option-selected',
                isOptionDisabled(option) && !isGroupHeaderOption(option) && 'select-option-disabled',
                focusedIndex === index && !isGroupHeaderOption(option) && 'select-option-focused'
              ]"
            >
              <slot name="option" :option="option" :selected="isSelected(option)">
                <Icon
                  v-if="option._creatable"
                  name="search"
                  size="sm"
                  class="select-search-icon flex-shrink-0 text-gray-400"
                />
                <span class="select-option-label" :class="option._creatable && 'select-option-creatable italic text-gray-500 dark:text-dark-300'">{{ getOptionLabel(option) }}</span>
                <span v-if="option.disabled && option.disabledLabel" class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap text-xs">
                  <Icon name="lock" size="xs" aria-hidden="true" />
                  {{ option.disabledLabel }}
                </span>
                <Icon
                  v-if="isSelected(option)"
                  name="check"
                  size="sm"
                  class="select-option-check text-primary-500"
                  :stroke-width="2"
                />
              </slot>
            </div>

            <!-- Empty state -->
            <div v-if="filteredOptions.length === 0" class="select-empty">
              {{ props.loading ? t('common.loading') : emptyTextDisplay }}
            </div>

            <div
              v-if="hasMore && !props.loading"
              class="select-load-more"
              role="option"
              aria-selected="false"
              tabindex="0"
              @click.stop="emit('loadMore')"
              @keydown.enter.stop.prevent="emit('loadMore')"
              @keydown.space.stop.prevent="emit('loadMore')"
            >
              {{ loadMoreText || t('common.loadMore') }}
            </div>
          </div>
          <p v-if="disabledOptionReason" role="status" class="select-disabled-reason border-t border-gray-100 px-3 py-2 text-xs text-gray-600 dark:border-dark-700 dark:text-gray-300">
            {{ disabledOptionReason }}
          </p>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted, nextTick, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getVisibleViewport } from '@/utils/viewport'

const { t } = useI18n()

// Instance ID for unique click-outside detection
const instanceId = `select-${useId()}`

export interface SelectOption {
  value: string | number | boolean | null
  label: string
  disabled?: boolean
  disabledReason?: string
  disabledLabel?: string
  [key: string]: unknown
}

interface Props {
  modelValue: string | number | boolean | null | undefined
  options: SelectOption[] | Array<Record<string, unknown>>
  placeholder?: string
  disabled?: boolean
  error?: boolean
  /** Opt-in success highlight when validation already passed */
  success?: boolean
  label?: string
  required?: boolean
  describedBy?: string
  searchable?: boolean | 'auto'
  searchPlaceholder?: string
  emptyText?: string
  valueKey?: string
  labelKey?: string
  creatable?: boolean
  creatablePrefix?: string
  clearable?: boolean
  id?: string
  ariaLabel?: string
  ariaDescribedby?: string
  /** 远程搜索模式：输入不在本地过滤 options，而是防抖后 emit('search', query)，由父组件请求数据更新 options */
  remote?: boolean
  /** 远程搜索模式下的加载态：options 为空时下拉显示 loading 文案 */
  loading?: boolean
  hasMore?: boolean
  loadMoreText?: string
}

interface Emits {
  (e: 'update:modelValue', value: string | number | boolean | null): void
  (e: 'change', value: string | number | boolean | null, option: SelectOption | null): void
  (e: 'openChange', open: boolean): void
  (e: 'search', query: string): void
  (e: 'loadMore'): void
}

const props = withDefaults(defineProps<Props>(), {
  disabled: false,
  error: false,
  success: false,
  required: false,
  searchable: 'auto',
  creatable: false,
  creatablePrefix: '',
  clearable: false,
  valueKey: 'value',
  labelKey: 'label',
  remote: false,
  loading: false,
  hasMore: false
})

const emit = defineEmits<Emits>()

const triggerId = computed(() => props.id || `${instanceId}-trigger`)

const labelStateClass = computed(() => {
  if (props.error) return 'text-red-600 dark:text-red-400'
  if (props.success) return 'text-emerald-700 dark:text-emerald-400'
  return ''
})
const ariaLabelText = computed(() => props.ariaLabel ?? props.label)
const ariaDescriptionId = computed(() => props.ariaDescribedby ?? props.describedBy)

const isOpen = ref(false)
const searchQuery = ref('')
const focusedIndex = ref(-1)
const containerRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const optionsListRef = ref<HTMLElement | null>(null)
const dropdownPosition = ref<'bottom' | 'top'>('bottom')
const triggerRect = ref<DOMRect | null>(null)
const viewportHeight = ref(0)
const visibleViewport = ref(getVisibleViewport())
const dropdownViewportPadding = 8
const dropdownMinimumWidth = 200
let positionFrame: number | undefined

// i18n placeholders
const placeholderText = computed(() => props.placeholder ?? t('common.selectOption'))
const searchPlaceholderText = computed(() => props.searchPlaceholder ?? t('common.searchPlaceholder'))
const emptyTextDisplay = computed(() => props.emptyText ?? t('common.noOptionsFound'))

// 远程搜索的防抖间隔（对齐 OpenAIFastPolicyUserSelector 的 300ms 惯例）。
const REMOTE_SEARCH_DEBOUNCE_MS = 300
let remoteSearchTimer: ReturnType<typeof setTimeout> | null = null

const isSearchable = computed(() => {
  // 远程搜索模式始终显示搜索框（选项只是服务端结果的一页）。
  if (props.remote) return true
  if (props.searchable === 'auto') return props.options.length > 5
  return props.searchable
})

// Computed style for teleported dropdown
const dropdownStyle = computed(() => {
  if (!triggerRect.value) return {}

  const rect = triggerRect.value
  const viewport = visibleViewport.value
  const viewportLeft = viewport.left + dropdownViewportPadding
  const viewportRight = Math.max(viewportLeft, viewport.right - dropdownViewportPadding)
  const left = Math.min(
    Math.max(viewportLeft, rect.left),
    viewportRight
  )
  const availableWidth = Math.max(0, viewportRight - left)
  const preferredMinWidth = Math.max(dropdownMinimumWidth, rect.width)
  const minWidth = Math.min(preferredMinWidth, availableWidth)
  const style: Record<string, string> = {
    position: 'fixed',
    left: `${left}px`,
    minWidth: `${minWidth}px`,
    maxWidth: `${availableWidth}px`,
    zIndex: '100000020'
  }

  if (dropdownPosition.value === 'top') {
    const bottom = Math.min(viewport.bottom - dropdownViewportPadding,
      Math.max(viewport.top + dropdownViewportPadding, rect.top - 4))
    style.bottom = `${viewportHeight.value - bottom}px`
    style.maxHeight = `${Math.max(0, bottom - viewport.top - dropdownViewportPadding)}px`
  } else {
    const top = Math.min(viewport.bottom - dropdownViewportPadding,
      Math.max(viewport.top + dropdownViewportPadding, rect.bottom + 4))
    style.top = `${top}px`
    style.maxHeight = `${Math.max(0, viewport.bottom - top - dropdownViewportPadding)}px`
  }

  return style
})

const getOptionValue = (option: any): any => {
  if (typeof option === 'object' && option !== null) {
    return option[props.valueKey]
  }
  return option
}

const getOptionLabel = (option: any): string => {
  if (typeof option === 'object' && option !== null) {
    return String(option[props.labelKey] ?? '')
  }
  return String(option ?? '')
}

const isOptionDisabled = (option: any): boolean => {
  if (typeof option === 'object' && option !== null) {
    return !!option.disabled
  }
  return false
}

const disabledOptionReason = ref('')
const getDisabledReason = (option: any): string | undefined =>
  isOptionDisabled(option) && typeof option.disabledReason === 'string' ? option.disabledReason : undefined

const handleOptionClick = (option: any) => {
  if (isOptionDisabled(option)) {
    disabledOptionReason.value = getDisabledReason(option) ?? ''
    return
  }
  selectOption(option)
}

const isGroupHeaderOption = (option: any): boolean => {
  if (typeof option === 'object' && option !== null) {
    return option.kind === 'group'
  }
  return false
}

const selectedOption = computed(() => {
  return props.options.find((opt) => getOptionValue(opt) === props.modelValue) || null
})

const selectedLabel = computed(() => {
  if (selectedOption.value) {
    return getOptionLabel(selectedOption.value)
  }
  // In creatable mode, show the raw value if no matching option
  if (props.creatable && props.modelValue) {
    return String(props.modelValue)
  }
  return placeholderText.value
})

const hasValue = computed(
  () => props.modelValue !== null && props.modelValue !== undefined && props.modelValue !== ''
)

const filteredOptions = computed(() => {
  let opts = props.options as any[]
  // 远程搜索模式不在本地过滤（选项即服务端搜索结果的一页）。
  if (isSearchable.value && searchQuery.value && !props.remote) {
    const query = searchQuery.value.toLowerCase()
    opts = opts.filter((opt) => {
      // Match label
      if (getOptionLabel(opt).toLowerCase().includes(query)) return true
      // Also match description if present
      if (opt.description && String(opt.description).toLowerCase().includes(query)) return true
      return false
    })
    // In creatable mode, always prepend a fuzzy search option
    if (props.creatable && searchQuery.value.trim()) {
      const trimmed = searchQuery.value.trim()
      const prefix = props.creatablePrefix || t('common.search')
      opts = [{ [props.valueKey]: trimmed, [props.labelKey]: `${prefix} "${trimmed}"`, _creatable: true }, ...opts]
    }
  }
  return opts
})

const isSelected = (option: any): boolean => {
  return getOptionValue(option) === props.modelValue
}

const findNextEnabledIndex = (startIndex: number): number => {
  const opts = filteredOptions.value
  if (opts.length === 0) return -1
  for (let offset = 0; offset < opts.length; offset++) {
    const idx = (startIndex + offset) % opts.length
    if (!isOptionDisabled(opts[idx])) return idx
  }
  return -1
}

const findPrevEnabledIndex = (startIndex: number): number => {
  const opts = filteredOptions.value
  if (opts.length === 0) return -1
  for (let offset = 0; offset < opts.length; offset++) {
    const idx = (startIndex - offset + opts.length) % opts.length
    if (!isOptionDisabled(opts[idx])) return idx
  }
  return -1
}

watch(filteredOptions, () => {
  if (!isOpen.value) return
  calculateDropdownPosition()
  focusedIndex.value = findNextEnabledIndex(0)
  if (focusedIndex.value >= 0) scrollToFocused()
})

const handleOptionMouseEnter = (option: any, index: number) => {
  if (isOptionDisabled(option) || isGroupHeaderOption(option)) return
  focusedIndex.value = index
}

// Update trigger rect periodically while open to follow scroll/resize
const updateTriggerRect = () => {
  viewportHeight.value = window.innerHeight
  visibleViewport.value = getVisibleViewport()
  if (triggerRef.value) {
    triggerRect.value = triggerRef.value.getBoundingClientRect()
  }
}

const calculateDropdownPosition = () => {
  if (!containerRef.value) return
  updateTriggerRect()

  nextTick(() => {
    if (!dropdownRef.value || !triggerRect.value) return
    const list = optionsListRef.value
    const listMaxHeight = list ? Number.parseFloat(getComputedStyle(list).maxHeight) || 320 : 320
    // Recover the preferred list height even when the current side has already
    // constrained it. Search and other fixed menu content remain in the frame.
    const clippedListHeight = list
      ? Math.max(0, Math.min(list.scrollHeight, listMaxHeight) - list.offsetHeight)
      : 0
    const dropdownHeight = (dropdownRef.value.offsetHeight || 240) + clippedListHeight
    const spaceBelow = visibleViewport.value.bottom - triggerRect.value.bottom - 4 - dropdownViewportPadding
    const spaceAbove = triggerRect.value.top - visibleViewport.value.top - 4 - dropdownViewportPadding

    if (spaceBelow < dropdownHeight && spaceAbove > spaceBelow) {
      dropdownPosition.value = 'top'
    } else {
      dropdownPosition.value = 'bottom'
    }
    // Wait for the chosen side's height constraint before revealing the item.
    // This also keeps it visible when resize reduces the available list space.
    if (focusedIndex.value >= 0) scrollToFocused()
  })
}

const handleScroll = (event: Event) => {
  if (event.target instanceof Node && dropdownRef.value?.contains(event.target)) return
  if (positionFrame !== undefined) return
  positionFrame = window.requestAnimationFrame(() => {
    positionFrame = undefined
    if (isOpen.value) calculateDropdownPosition()
  })
}

const cancelPositionFrame = () => {
  if (positionFrame !== undefined) window.cancelAnimationFrame(positionFrame)
  positionFrame = undefined
}

const toggle = () => {
  if (props.disabled) return
  isOpen.value = !isOpen.value
}

watch(() => props.disabled, (disabled) => {
  if (disabled) isOpen.value = false
})

watch(isOpen, (open) => {
  emit('openChange', open)
  disabledOptionReason.value = ''
  if (open) {
    calculateDropdownPosition()
    // Reset focused index to current selection or first item
    if (filteredOptions.value.length === 0) {
      focusedIndex.value = -1
    } else {
      const selectedIdx = filteredOptions.value.findIndex(isSelected)
      const initialIdx = selectedIdx >= 0 ? selectedIdx : 0
      focusedIndex.value = isOptionDisabled(filteredOptions.value[initialIdx])
        ? findNextEnabledIndex(initialIdx + 1)
        : initialIdx
    }

    if (isSearchable.value) {
      nextTick(() => searchInputRef.value?.focus())
    } else {
      nextTick(() => dropdownRef.value?.focus())
    }
    // Add scroll listener to update position
    window.addEventListener('scroll', handleScroll, { capture: true, passive: true })
    window.addEventListener('resize', calculateDropdownPosition)
    window.visualViewport?.addEventListener('resize', calculateDropdownPosition, { passive: true })
    window.visualViewport?.addEventListener('scroll', calculateDropdownPosition, { passive: true })
  } else {
    cancelPositionFrame()
    searchQuery.value = ''
    focusedIndex.value = -1
    // 关闭时取消仍在排队的远程搜索（避免关闭后尾随 emit 一次 search(''))。
    if (remoteSearchTimer) {
      clearTimeout(remoteSearchTimer)
      remoteSearchTimer = null
    }
    window.removeEventListener('scroll', handleScroll, { capture: true })
    window.removeEventListener('resize', calculateDropdownPosition)
    window.visualViewport?.removeEventListener('resize', calculateDropdownPosition)
    window.visualViewport?.removeEventListener('scroll', calculateDropdownPosition)
  }
})

// 远程搜索：输入防抖后交给父组件请求（!isOpen 抑制关闭重置 searchQuery 触发的空 query）。
watch(searchQuery, (query) => {
  if (!props.remote || !isOpen.value) return
  if (remoteSearchTimer) clearTimeout(remoteSearchTimer)
  remoteSearchTimer = setTimeout(() => {
    remoteSearchTimer = null
    emit('search', query.trim())
  }, REMOTE_SEARCH_DEBOUNCE_MS)
})

const selectOption = (option: any) => {
  const value = getOptionValue(option) ?? null
  emit('update:modelValue', value)
  emit('change', value, option)
  isOpen.value = false
  triggerRef.value?.focus()
}

const clearSelection = () => {
  if (props.disabled) return
  emit('update:modelValue', null)
  emit('change', null, null)
}

// Keyboards
const onTriggerKeyDown = () => {
  if (!isOpen.value) {
    isOpen.value = true
  }
}

const onDropdownKeyDown = (e: KeyboardEvent) => {
  if (e.isComposing || e.keyCode === 229) return
  switch (e.key) {
    case 'ArrowDown':
      e.preventDefault()
      focusedIndex.value = findNextEnabledIndex(focusedIndex.value + 1)
      if (focusedIndex.value >= 0) scrollToFocused()
      break
    case 'ArrowUp':
      e.preventDefault()
      focusedIndex.value = findPrevEnabledIndex(focusedIndex.value - 1)
      if (focusedIndex.value >= 0) scrollToFocused()
      break
    case 'Enter':
      e.preventDefault()
      if (focusedIndex.value >= 0 && focusedIndex.value < filteredOptions.value.length) {
        const opt = filteredOptions.value[focusedIndex.value]
        if (!isOptionDisabled(opt)) selectOption(opt)
      }
      break
    case 'Escape':
      e.preventDefault()
      e.stopPropagation()
      isOpen.value = false
      triggerRef.value?.focus()
      break
    case 'Tab':
      isOpen.value = false
      // The body-mounted menu has a different tab order. Restore the field's
      // origin before native traversal; a surrounding dialog may still own Tab.
      try { triggerRef.value?.focus({ preventScroll: true }) } catch { triggerRef.value?.focus() }
      break
  }
}

const scrollToFocused = () => {
  nextTick(() => {
    const list = optionsListRef.value
    if (!list) return
    const focusedEl = list.children[focusedIndex.value] as HTMLElement
    if (!focusedEl) return

    const listRect = list.getBoundingClientRect()
    const optionRect = focusedEl.getBoundingClientRect()
    if (optionRect.top < listRect.top) {
      list.scrollTop += optionRect.top - listRect.top
    } else if (optionRect.bottom > listRect.bottom) {
      list.scrollTop += optionRect.bottom - listRect.bottom
    }
  })
}

const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  // Check if click is inside THIS specific instance's dropdown or trigger
  const isInDropdown = !!target.closest(`.${instanceId}`)
  const isInTrigger = containerRef.value?.contains(target)

  if (!isInDropdown && !isInTrigger && isOpen.value) {
    isOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  cancelPositionFrame()
  document.removeEventListener('click', handleClickOutside)
  window.removeEventListener('scroll', handleScroll, { capture: true })
  window.removeEventListener('resize', calculateDropdownPosition)
  window.visualViewport?.removeEventListener('resize', calculateDropdownPosition)
  window.visualViewport?.removeEventListener('scroll', calculateDropdownPosition)
  if (remoteSearchTimer) {
    clearTimeout(remoteSearchTimer)
    remoteSearchTimer = null
  }
})
</script>

<style scoped>
.select-trigger {
  @apply flex w-full items-center justify-between gap-2;
  @apply rounded-xl px-4 text-sm;
  height: 42px;
  color: var(--color-text-primary);
  background-color: var(--color-surface);
  border: 1px solid var(--color-border);
  transition: border-color 180ms ease, box-shadow 180ms ease, background-color 180ms ease;
  @apply focus:outline-none;
  @apply cursor-pointer;
}

.select-trigger:hover {
  border-color: var(--color-border-strong);
  background-color: var(--color-bg-subtle);
}

.select-trigger:focus-visible {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.select-trigger-open {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.select-trigger-error {
  @apply border-red-500 focus-visible:border-red-500 focus-visible:ring-red-500/30;
}

.select-trigger-success {
  @apply border-emerald-500 focus-visible:border-emerald-500 focus-visible:ring-emerald-500/30;
}

.select-trigger-disabled {
  @apply cursor-not-allowed opacity-60;
}

.select-value {
  @apply flex-1 truncate text-left;
}

.select-icon {
  @apply flex-shrink-0 text-gray-400 dark:text-dark-400;
}

.select-clear {
  @apply flex flex-shrink-0 cursor-pointer items-center justify-center;
  @apply rounded text-gray-400 transition-colors;
  @apply hover:text-gray-600 dark:hover:text-gray-200;
}
</style>

<style>
.select-dropdown-portal {
  @apply w-max min-w-[200px] overflow-hidden;
  display: flex;
  flex-direction: column;
  pointer-events: auto !important;
}

.select-dropdown-portal .select-search {
  flex-shrink: 0;
  @apply flex items-center gap-2 px-3 py-2;
  @apply border-b border-gray-100 dark:border-dark-700;
}

.select-dropdown-portal .select-search-input {
  @apply flex-1 bg-transparent text-sm;
  @apply text-gray-900 dark:text-gray-100;
  @apply placeholder:text-gray-400 dark:placeholder:text-dark-400;
  @apply focus:outline-none;
}

.select-dropdown-portal .select-options {
  min-height: 0;
  flex: 0 1 auto;
  @apply max-h-80 overflow-y-auto py-1 outline-none;
}

.select-dropdown-portal .select-option {
  @apply flex items-center justify-between gap-2;
  @apply px-4 py-2.5 text-sm;
  @apply text-gray-700 dark:text-gray-300;
  @apply cursor-pointer transition-colors duration-150;
  @apply hover:bg-gray-50 dark:hover:bg-dark-700;
  pointer-events: auto !important;
}

.select-dropdown-portal .select-option-selected {
  @apply bg-primary-50 dark:bg-primary-900/20;
  @apply text-primary-700 dark:text-primary-300;
}

.select-dropdown-portal .select-option-focused {
  @apply bg-gray-100 dark:bg-dark-700;
}

.select-dropdown-portal .select-option-disabled {
  @apply cursor-not-allowed opacity-40;
}

.select-dropdown-portal .select-option-group {
  @apply cursor-default select-none;
  @apply bg-gray-50 dark:bg-dark-900;
  @apply text-[11px] font-bold uppercase tracking-wider;
  @apply text-gray-500 dark:text-gray-400;
}

.select-dropdown-portal .select-option-group:hover {
  @apply bg-gray-50 dark:bg-dark-900;
}

.select-dropdown-portal .select-option-label {
  @apply flex-1 min-w-0 text-left;
  white-space: normal;
  overflow-wrap: anywhere;
}

.select-dropdown-portal .select-empty {
  @apply px-4 py-8 text-center text-sm;
  @apply text-gray-500 dark:text-dark-400;
}

.select-dropdown-portal .select-load-more {
  @apply cursor-pointer border-t px-4 py-2.5 text-center text-sm font-medium;
  color: var(--color-primary);
  border-color: var(--color-border-subtle);
  transition: background-color 150ms ease, color 150ms ease;
}

.select-dropdown-portal .select-load-more:hover,
.select-dropdown-portal .select-load-more:focus-visible {
  background-color: var(--color-primary-soft);
  outline: none;
}

.select-dropdown-enter-active,
.select-dropdown-leave-active {
  transition: opacity 180ms var(--ease-standard), transform 180ms var(--ease-standard);
}

.select-dropdown-enter-from,
.select-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>

<style scoped>
/* Shared console appearance is opt-in; other surfaces retain their defaults. */

html.mr-console-theme .select-trigger:disabled {
  color: var(--color-text-disabled);
  background-color: var(--color-surface-soft);
}

html.mr-console-theme .select-trigger-error {
  border-color: var(--color-danger);
}

html.mr-console-theme .select-trigger-error:focus-visible,
html.mr-console-theme .select-trigger-error.select-trigger-open {
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-danger) 20%, transparent);
}

html.mr-console-theme .select-trigger-success {
  border-color: var(--color-success);
}

html.mr-console-theme .select-trigger-success:focus-visible,
html.mr-console-theme .select-trigger-success.select-trigger-open {
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-success) 20%, transparent);
}

html.mr-console-theme .select-icon {
  @apply flex-shrink-0;
  color: var(--color-text-muted);
}

html.mr-console-theme .select-clear {
  @apply rounded;
  color: var(--color-text-muted);
  transition: color 160ms ease, background-color 160ms ease;
}

html.mr-console-theme .select-clear:hover {
  color: var(--color-text-primary);
  background-color: var(--color-surface-soft);
}

@media (pointer: coarse) {
  html.mr-console-theme .select-trigger { min-height: 44px; }
}

@media (forced-colors: active) {
  html.mr-console-theme .select-trigger:focus-visible,
html.mr-console-theme .select-trigger-open {
    outline: 2px solid Highlight;
    outline-offset: 2px;
  }
}
</style>

<style>
/* Shared console appearance is opt-in; other surfaces retain their defaults. */
html.mr-console-theme .select-dropdown-portal {
  padding: 6px;
  border: 1px solid var(--glass-border);
  border-radius: 18px;
  color: var(--color-text-primary);
  background-color: var(--glass-fallback-strong);
  box-shadow: var(--shadow-overlay), inset 0 1px 0 var(--glass-highlight);
}

html.mr-console-theme .select-dropdown-portal .select-search {
  min-height: 42px;
  margin-bottom: 4px;
  border-bottom: 1px solid var(--color-border-subtle);
  border-radius: 12px 12px 0 0;
  background-color: var(--color-surface);
}

html.mr-console-theme .select-dropdown-portal .select-search:focus-within {
  border-bottom-color: var(--color-primary);
}

html.mr-console-theme .select-dropdown-portal .select-search-icon {
  color: var(--color-text-muted);
}

html.mr-console-theme .select-dropdown-portal .select-search-input {
  @apply min-w-0 flex-1 bg-transparent text-sm;
  color: var(--color-text-primary);
}

html.mr-console-theme .select-dropdown-portal .select-search-input::placeholder {
  color: var(--color-text-muted);
}

html.mr-console-theme .select-dropdown-portal .select-options {
  @apply max-h-80 overflow-y-auto outline-none;
  padding-block: 0;
  border-radius: 11px;
  background-color: var(--color-surface-raised);
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

html.mr-console-theme .select-dropdown-portal .select-option {
  @apply px-3 py-2.5 text-sm;
  min-height: 40px;
  border: 1px solid transparent;
  border-radius: 11px;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease, border-color 150ms ease;
}

html.mr-console-theme .select-dropdown-portal .select-option + .select-option {
  margin-top: 3px;
}

html.mr-console-theme .select-dropdown-portal .select-option:hover,
html.mr-console-theme .select-dropdown-portal .select-option-focused {
  color: var(--color-text-primary);
  background-color: var(--color-surface-soft);
}

html.mr-console-theme .select-dropdown-portal .select-option-selected {
  color: var(--color-primary-hover);
  background-color: var(--color-primary-soft);
  border-color: var(--color-primary-border);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

html.mr-console-theme .select-dropdown-portal .select-option-focused {
  outline: 2px solid var(--color-primary);
  outline-offset: -3px;
}

html.mr-console-theme .select-dropdown-portal .select-option-selected:hover,
html.mr-console-theme .select-dropdown-portal .select-option-selected.select-option-focused {
  color: var(--color-primary-hover);
  background-color: var(--color-primary-soft);
}

html.mr-console-theme .select-dropdown-portal .select-option-check {
  flex-shrink: 0;
  color: var(--color-primary);
}

html.mr-console-theme .select-dropdown-portal .select-option-disabled {
  cursor: not-allowed;
  opacity: 1;
  color: var(--color-text-disabled);
  background-color: transparent;
  box-shadow: none;
}

html.mr-console-theme .select-dropdown-portal .select-option-group {
  color: var(--color-text-muted);
  background-color: var(--color-surface-soft);
  font-size: 12px;
  font-weight: 600;
}

html.mr-console-theme .select-dropdown-portal .select-option-group:hover {
  color: var(--color-text-muted);
  background-color: var(--color-surface-soft);
}

html.mr-console-theme .select-dropdown-portal .select-empty {
  color: var(--color-text-muted);
}

html.mr-console-theme .select-dropdown-portal .select-option-creatable {
  color: var(--color-text-muted);
}

html.mr-console-theme .select-dropdown-portal .select-disabled-reason {
  color: var(--color-text-secondary);
  border-color: var(--color-border-subtle);
}

html.mr-console-theme .select-dropdown-enter-from,
html.mr-console-theme .select-dropdown-leave-to {
  transform: translateY(-4px);
}

@media (pointer: coarse) {
  html.mr-console-theme .select-dropdown-portal .select-option { min-height: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  html.mr-console-theme .select-dropdown-enter-active,
html.mr-console-theme .select-dropdown-leave-active { transition-duration: 0.01ms; }
  html.mr-console-theme .select-dropdown-enter-from,
html.mr-console-theme .select-dropdown-leave-to { transform: none; }
}

@media (forced-colors: active) {
  html.mr-console-theme .select-dropdown-portal {
    border-color: CanvasText;
    background: Canvas;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }
  html.mr-console-theme .select-dropdown-portal .select-option-selected {
    color: HighlightText;
    background: Highlight;
    border-color: Highlight;
  }
  html.mr-console-theme .select-dropdown-portal .select-option-check { color: currentColor; }
  html.mr-console-theme .select-dropdown-portal .select-option-focused { outline-color: Highlight; }
}
</style>
