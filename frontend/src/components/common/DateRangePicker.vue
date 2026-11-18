<template>
  <div class="relative" ref="containerRef">
    <button
      type="button"
      @click="toggle"
      :class="['date-picker-trigger', isOpen && 'date-picker-trigger-open']"
    >
      <span class="date-picker-icon">
        <Icon name="calendar" size="sm" />
      </span>
      <span class="date-picker-value">
        {{ displayValue }}
      </span>
      <span class="date-picker-chevron">
        <Icon
          name="chevronDown"
          size="sm"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </span>
    </button>

    <Transition name="date-picker-dropdown">
      <div v-if="isOpen" ref="dropdownRef" class="date-picker-dropdown" :style="dropdownStyle">
        <!-- Quick presets -->
        <div class="date-picker-presets">
          <button
            v-for="preset in presets"
            :key="preset.value"
            @click="selectPreset(preset)"
            :class="['date-picker-preset', isPresetActive(preset) && 'date-picker-preset-active']"
          >
            {{ t(preset.labelKey) }}
          </button>
        </div>

        <div class="date-picker-divider"></div>

        <!-- Custom date range inputs -->
        <div class="date-picker-custom">
          <div class="date-picker-field">
            <label class="date-picker-label">{{ t('dates.startDate') }}</label>
            <input
              type="date"
              v-model="localStartDate"
              :max="localEndDate || tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
          <div class="date-picker-separator">
            <Icon name="arrowRight" size="sm" class="text-gray-400" />
          </div>
          <div class="date-picker-field">
            <label class="date-picker-label">{{ t('dates.endDate') }}</label>
            <input
              type="date"
              v-model="localEndDate"
              :min="localStartDate"
              :max="tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
        </div>

        <!-- Apply button -->
        <div class="date-picker-actions">
          <button @click="apply" class="date-picker-apply">
            {{ t('dates.apply') }}
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getVisibleViewport } from '@/utils/viewport'

interface DatePreset {
  labelKey: string
  value: string
  getRange: () => { start: string; end: string }
}

interface Props {
  startDate: string
  endDate: string
}

interface Emits {
  (e: 'update:startDate', value: string): void
  (e: 'update:endDate', value: string): void
  (e: 'change', range: { startDate: string; endDate: string; preset: string | null }): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t, locale } = useI18n()

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const dropdownStyle = ref<Record<string, string>>({})
let positionFrame: number | undefined
let resizeObserver: ResizeObserver | undefined
let listenedViewport: VisualViewport | null = null
let listening = false
const localStartDate = ref(props.startDate)
const localEndDate = ref(props.endDate)
const activePreset = ref<string | null>('last24Hours')

const today = () => formatDateToString(new Date())

// Tomorrow's date - used for max date to handle timezone differences
// When user is in a timezone behind the server, "today" on server might be "tomorrow" locally
const tomorrow = () => {
  const d = new Date()
  d.setDate(d.getDate() + 1)
  return formatDateToString(d)
}

// Helper function to format date to YYYY-MM-DD using local timezone
const formatDateToString = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const presets: DatePreset[] = [
  {
    labelKey: 'dates.today',
    value: 'today',
    getRange: () => {
      const t = today()
      return { start: t, end: t }
    }
  },
  {
    labelKey: 'dates.yesterday',
    value: 'yesterday',
    getRange: () => {
      const d = new Date()
      d.setDate(d.getDate() - 1)
      const yesterday = formatDateToString(d)
      return { start: yesterday, end: yesterday }
    }
  },
  {
    labelKey: 'dates.last24Hours',
    value: 'last24Hours',
    getRange: () => {
      const end = new Date()
      const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
      return {
        start: formatDateToString(start),
        end: formatDateToString(end)
      }
    }
  },
  {
    labelKey: 'dates.last7Days',
    value: '7days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 6)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last14Days',
    value: '14days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 13)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last30Days',
    value: '30days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 29)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.thisMonth',
    value: 'thisMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 1))
      return { start, end: today() }
    }
  },
  {
    labelKey: 'dates.lastMonth',
    value: 'lastMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth() - 1, 1))
      const end = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 0))
      return { start, end }
    }
  }
]

const displayValue = computed(() => {
  if (activePreset.value) {
    const preset = presets.find((p) => p.value === activePreset.value)
    if (preset) return t(preset.labelKey)
  }

  if (localStartDate.value && localEndDate.value) {
    if (localStartDate.value === localEndDate.value) {
      return formatDate(localStartDate.value)
    }
    return `${formatDate(localStartDate.value)} - ${formatDate(localEndDate.value)}`
  }

  return t('dates.selectDateRange')
})

const formatDate = (dateStr: string): string => {
  const date = new Date(dateStr + 'T00:00:00')
  const dateLocale = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return date.toLocaleDateString(dateLocale, { month: 'short', day: 'numeric' })
}

const isPresetActive = (preset: DatePreset): boolean => {
  return activePreset.value === preset.value
}

const selectPreset = (preset: DatePreset) => {
  const range = preset.getRange()
  localStartDate.value = range.start
  localEndDate.value = range.end
  activePreset.value = preset.value
}

const onDateChange = () => {
  // Check if current dates match any preset
  activePreset.value = null
  for (const preset of presets) {
    const range = preset.getRange()
    if (range.start === localStartDate.value && range.end === localEndDate.value) {
      activePreset.value = preset.value
      break
    }
  }
}

const toggle = () => {
  isOpen.value = !isOpen.value
}

const apply = () => {
  emit('update:startDate', localStartDate.value)
  emit('update:endDate', localEndDate.value)
  emit('change', {
    startDate: localStartDate.value,
    endDate: localEndDate.value,
    preset: activePreset.value
  })
  isOpen.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  if (containerRef.value && !containerRef.value.contains(event.target as Node)) {
    isOpen.value = false
  }
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && isOpen.value) {
    isOpen.value = false
  }
}

// Keep the existing local dropdown while constraining it to the visible window.
function updatePosition() {
  const container = containerRef.value
  const dropdown = dropdownRef.value
  if (!container || !dropdown) return
  const rect = container.getBoundingClientRect()
  const viewport = getVisibleViewport()
  const padding = 8
  const maxWidth = Math.max(0, viewport.width - padding * 2)
  const minWidth = Math.min(320, maxWidth)
  const width = Math.min(Math.max(dropdown.offsetWidth, minWidth), maxWidth)
  const originLeft = rect.left + container.clientLeft - container.scrollLeft
  const left = Math.max(viewport.left + padding, Math.min(originLeft, viewport.right - padding - width))
  dropdownStyle.value = {
    left: `${left - originLeft}px`,
    minWidth: `${minWidth}px`,
    maxWidth: `${maxWidth}px`,
  }
}

function onViewportChange(event?: Event) {
  if (!isOpen.value || (event?.target instanceof Node && dropdownRef.value?.contains(event.target))) return
  if (positionFrame !== undefined) return
  positionFrame = window.requestAnimationFrame(() => {
    positionFrame = undefined
    if (isOpen.value) updatePosition()
  })
}

function startPositionListeners() {
  if (listening) return
  listening = true
  window.addEventListener('resize', onViewportChange, { passive: true })
  window.addEventListener('scroll', onViewportChange, { capture: true, passive: true })
  listenedViewport = window.visualViewport
  listenedViewport?.addEventListener('resize', onViewportChange, { passive: true })
  listenedViewport?.addEventListener('scroll', onViewportChange, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => onViewportChange())
    if (containerRef.value) resizeObserver.observe(containerRef.value)
    if (dropdownRef.value) resizeObserver.observe(dropdownRef.value)
  }
}

function stopPositionListeners() {
  if (positionFrame !== undefined) window.cancelAnimationFrame(positionFrame)
  positionFrame = undefined
  resizeObserver?.disconnect()
  resizeObserver = undefined
  if (!listening) return
  listening = false
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
  listenedViewport?.removeEventListener('resize', onViewportChange)
  listenedViewport?.removeEventListener('scroll', onViewportChange)
  listenedViewport = null
}

watch(isOpen, (open) => {
  if (open) {
    startPositionListeners()
    updatePosition()
  } else stopPositionListeners()
}, { flush: 'post' })

// Restore the applied range after dismissal, including parent updates from Apply.
watch(isOpen, (open) => {
  if (open) return
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  onDateChange()
}, { flush: 'post' })

// Sync local state with props
watch(
  () => props.startDate,
  (val) => {
    localStartDate.value = val
    onDateChange()
  }
)

watch(
  () => props.endDate,
  (val) => {
    localEndDate.value = val
    onDateChange()
  }
)

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
  // Initialize active preset detection
  onDateChange()
})

onUnmounted(() => {
  stopPositionListeners()
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<style scoped>
.date-picker-trigger {
  @apply flex items-center gap-2;
  @apply rounded-lg px-3 py-2 text-sm;
  color: var(--color-text-secondary);
  background-color: var(--color-surface);
  border: 1px solid var(--color-border);
  transition: border-color 180ms ease, box-shadow 180ms ease, background-color 180ms ease;
  @apply focus:outline-none;
  @apply cursor-pointer;
}

.date-picker-trigger:hover {
  color: var(--color-text-primary);
  background-color: var(--color-bg-subtle);
  border-color: var(--color-border-strong);
}

.date-picker-trigger:focus-visible {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.date-picker-trigger-open {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 3px var(--color-primary-ring);
}

.date-picker-icon {
  @apply text-gray-400 dark:text-dark-400;
}

.date-picker-value {
  @apply font-medium;
}

.date-picker-chevron {
  @apply text-gray-400 dark:text-dark-400;
}

.date-picker-dropdown {
  @apply absolute left-0 z-[100] mt-2;
  background-color: var(--color-surface-overlay);
  border: 1px solid var(--color-border);
  border-radius: 12px;
  box-shadow: var(--shadow-overlay);
  @apply overflow-hidden;
  @apply min-w-[320px];
}

.date-picker-presets {
  @apply grid grid-cols-2 gap-1 p-2;
}

.date-picker-preset {
  @apply rounded-md px-3 py-1.5 text-xs font-medium;
  color: var(--color-text-secondary);
  transition: color 150ms ease, background-color 150ms ease;
}

.date-picker-preset:hover {
  color: var(--color-text-primary);
  background-color: var(--color-bg-subtle);
}

.date-picker-preset-active {
  color: var(--color-primary);
  background-color: var(--color-primary-soft);
}

.date-picker-divider {
  @apply border-t border-gray-100 dark:border-dark-700;
}

.date-picker-custom {
  @apply flex items-end gap-2 p-3;
}

.date-picker-field {
  @apply flex-1;
  min-width: 0;
}

.date-picker-label {
  @apply mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400;
}

.date-picker-input {
  min-width: 0;
  max-width: 100%;
  @apply w-full rounded-md px-2 py-1.5 text-sm;
  @apply bg-gray-50 dark:bg-dark-700;
  @apply border border-gray-200 dark:border-dark-600;
  @apply text-gray-900 dark:text-gray-100;
  @apply focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
}

.date-picker-input::-webkit-calendar-picker-indicator {
  @apply cursor-pointer opacity-60 hover:opacity-100;
  filter: invert(0.5);
}

.dark .date-picker-input::-webkit-calendar-picker-indicator {
  filter: none;
}

.date-picker-separator {
  @apply flex items-center justify-center pb-1;
}

.date-picker-actions {
  @apply flex justify-end p-2 pt-0;
}

.date-picker-apply {
  @apply rounded-lg px-4 py-1.5 text-sm font-medium;
  color: #fff;
  background-color: var(--color-primary);
  transition: background-color 150ms ease;
}

.date-picker-apply:hover {
  background-color: var(--color-primary-hover);
}

/* Dropdown animation */
.date-picker-dropdown-enter-active,
.date-picker-dropdown-leave-active {
  transition: opacity 180ms var(--ease-standard), transform 180ms var(--ease-standard);
}

.date-picker-dropdown-enter-from,
.date-picker-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}

html.mr-console-theme .date-picker-trigger {
  max-width: 100%;
  min-height: 2.25rem;
  border-color: var(--glass-border);
  background-color: var(--color-surface-soft);
  box-shadow: inset 0 1px 0 var(--glass-highlight), inset 0 -1px 0 var(--color-border-subtle);
}

html.mr-console-theme .date-picker-trigger:hover {
  border-color: var(--color-border-strong);
  background-color: var(--color-surface-raised);
}

html.mr-console-theme .date-picker-trigger:focus-visible,
html.mr-console-theme .date-picker-trigger-open {
  border-color: var(--color-action);
  box-shadow: inset 0 1px 0 var(--glass-highlight), 0 0 0 3px var(--color-primary-ring);
}

html.mr-console-theme .date-picker-icon,
html.mr-console-theme .date-picker-chevron {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

html.mr-console-theme .date-picker-value {
  min-width: 0;
  overflow-wrap: anywhere;
}

html.mr-console-theme .date-picker-dropdown {
  min-width: min(20rem, calc(100vw - 2rem));
  max-width: calc(100vw - 2rem);
  border-color: var(--glass-border);
  border-radius: 14px;
  background-color: var(--color-surface-overlay);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-overlay);
}

html.mr-console-theme .date-picker-preset {
  min-height: 2rem;
  border: 1px solid transparent;
  border-radius: 8px;
}

html.mr-console-theme .date-picker-preset:hover {
  color: var(--color-text-primary);
  border-color: var(--color-border-subtle);
  background-color: var(--color-surface-soft);
}

html.mr-console-theme .date-picker-preset-active,
html.mr-console-theme .date-picker-preset-active:hover {
  color: var(--color-primary);
  border-color: var(--color-primary-border);
  background-color: var(--color-primary-soft);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

html.mr-console-theme .date-picker-preset:focus-visible,
html.mr-console-theme .date-picker-apply:focus-visible {
  outline: 2px solid var(--color-action);
  outline-offset: 1px;
}

html.mr-console-theme .date-picker-divider {
  border-color: var(--color-border-subtle);
}

html.mr-console-theme .date-picker-field {
  min-width: 0;
}

html.mr-console-theme .date-picker-label {
  color: var(--color-text-secondary);
}

html.mr-console-theme .date-picker-input {
  min-width: 0;
  max-width: 100%;
  min-height: 2.25rem;
  color: var(--color-text-primary);
  border-color: var(--color-border);
  border-radius: 8px;
  background-color: var(--color-surface-soft);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
  font-variant-numeric: tabular-nums;
  transition: border-color 150ms ease, box-shadow 150ms ease, background-color 150ms ease;
}

html.mr-console-theme .date-picker-input:focus-visible {
  border-color: var(--color-action);
  outline: none;
  box-shadow: inset 0 1px 0 var(--glass-highlight), 0 0 0 3px var(--color-primary-ring);
}

html.mr-console-theme .date-picker-apply {
  min-height: 2.25rem;
  color: var(--color-on-action);
  border: 1px solid var(--color-action);
  background-color: var(--color-action);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
  transition: background-color 150ms ease, border-color 150ms ease, transform 150ms ease;
}

html.mr-console-theme .date-picker-apply:hover {
  border-color: var(--color-action-hover);
  background-color: var(--color-action-hover);
}

html.mr-console-theme .date-picker-apply:active {
  transform: translateY(1px);
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  html.mr-console-theme .date-picker-dropdown {
    background-color: var(--glass-bg-strong);
    -webkit-backdrop-filter: blur(var(--glass-blur, 12px));
    backdrop-filter: blur(var(--glass-blur, 12px));
  }
}

@media (pointer: coarse) {
  html.mr-console-theme .date-picker-trigger,
  html.mr-console-theme .date-picker-preset,
  html.mr-console-theme .date-picker-input,
  html.mr-console-theme .date-picker-apply {
    min-height: 2.5rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  html.mr-console-theme .date-picker-trigger,
  html.mr-console-theme .date-picker-preset,
  html.mr-console-theme .date-picker-input,
  html.mr-console-theme .date-picker-apply,
  html.mr-console-theme .date-picker-dropdown-enter-active,
  html.mr-console-theme .date-picker-dropdown-leave-active {
    transition: none;
  }

  html.mr-console-theme .date-picker-apply:active,
  html.mr-console-theme .date-picker-dropdown-enter-from,
  html.mr-console-theme .date-picker-dropdown-leave-to {
    transform: none;
  }
}

@media (forced-colors: active) {
  html.mr-console-theme .date-picker-trigger,
  html.mr-console-theme .date-picker-dropdown,
  html.mr-console-theme .date-picker-input,
  html.mr-console-theme .date-picker-apply {
    border-color: ButtonText;
    box-shadow: none;
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }

  html.mr-console-theme .date-picker-trigger:focus-visible,
  html.mr-console-theme .date-picker-preset:focus-visible,
  html.mr-console-theme .date-picker-input:focus-visible,
  html.mr-console-theme .date-picker-apply:focus-visible {
    outline: 2px solid Highlight;
    outline-offset: 2px;
  }
}
</style>
