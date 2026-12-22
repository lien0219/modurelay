<template>
  <div
    class="pagination-panel flex items-center justify-between border-t border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800 sm:px-6"
  >
    <div class="pagination-mobile flex flex-1 items-center justify-between sm:hidden">
      <!-- Mobile pagination -->
      <button
        @click="goToPage(page - 1)"
        :disabled="page === 1"
        class="relative inline-flex items-center rounded-md border border-gray-300 bg-white px-4 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200 dark:hover:bg-dark-600"
      >
        {{ t('pagination.previous') }}
      </button>
      <span class="text-sm text-gray-700 dark:text-gray-300">
        {{ totalIsLowerBound
          ? t('pagination.pageOfAtLeast', { page, total: totalPages })
          : t('pagination.pageOf', { page, total: totalPages }) }}
      </span>
      <button
        @click="goToPage(page + 1)"
        :disabled="page === totalPages"
        class="relative ml-3 inline-flex items-center rounded-md border border-gray-300 bg-white px-4 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200 dark:hover:bg-dark-600"
      >
        {{ t('pagination.next') }}
      </button>
    </div>

    <div class="pagination-desktop hidden sm:flex sm:flex-1 sm:items-center sm:justify-between">
      <!-- Desktop pagination info -->
      <div class="pagination-controls flex items-center space-x-4">
        <p class="pagination-summary text-sm text-gray-700 dark:text-gray-300">
          {{ t('pagination.showing') }}
          <span class="font-medium">{{ fromItem }}</span>
          {{ t('pagination.to') }}
          <span class="font-medium">{{ toItem }}</span>
          {{ totalIsLowerBound ? t('pagination.ofAtLeast') : t('pagination.of') }}
          <span class="font-medium">{{ total }}</span>
          {{ t('pagination.results') }}
        </p>

        <!-- Page size selector -->
        <div v-if="showPageSizeSelector" class="pagination-size flex items-center space-x-2">
          <span class="text-sm text-gray-700 dark:text-gray-300"
            >{{ t('pagination.perPage') }}:</span
          >
          <div class="page-size-select w-20">
            <Select
              :model-value="pageSize"
              :options="pageSizeSelectOptions"
              :aria-label="t('pagination.perPage')"
              @update:model-value="handlePageSizeChange"
            />
          </div>
        </div>

        <div v-if="showJump" class="pagination-jump flex items-center space-x-2">
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ t('pagination.jumpTo') }}</span>
          <input
            v-model="jumpPage"
            type="number"
            min="1"
            :max="totalPages"
            class="input w-20 text-sm"
            :placeholder="t('pagination.jumpPlaceholder')"
            :aria-label="t('pagination.jumpTo')"
            @keyup.enter="submitJump"
          />
          <button type="button" class="btn btn-ghost btn-sm" @click="submitJump">
            {{ t('pagination.jumpAction') }}
          </button>
        </div>
      </div>

      <!-- Desktop pagination buttons -->
      <nav
        class="pagination-pages relative z-0 inline-flex -space-x-px rounded-md shadow-sm"
        :aria-label="t('pagination.pageOf', { page, total: totalPages })"
      >
        <!-- Previous button -->
        <button
          @click="goToPage(page - 1)"
          :disabled="page === 1"
          class="relative inline-flex items-center rounded-l-md border border-gray-300 bg-white px-2 py-2 text-sm font-medium text-gray-500 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600"
          :aria-label="t('pagination.previous')"
        >
          <Icon name="chevronLeft" size="md" />
        </button>

        <!-- Page numbers -->
        <button
          v-for="(pageNum, index) in visiblePages"
          :key="`${pageNum}-${index}`"
          @click="typeof pageNum === 'number' && goToPage(pageNum)"
          :disabled="typeof pageNum !== 'number'"
          :class="[
            'relative inline-flex items-center border px-4 py-2 text-sm font-medium',
            pageNum === page
              ? 'z-10 border-primary-500 bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400'
              : 'border-gray-300 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600',
            typeof pageNum !== 'number' && 'pagination-ellipsis cursor-default'
          ]"
          :aria-label="
            typeof pageNum === 'number' ? t('pagination.goToPage', { page: pageNum }) : undefined
          "
          :aria-current="pageNum === page ? 'page' : undefined"
        >
          {{ pageNum }}
        </button>

        <!-- Next button -->
        <button
          @click="goToPage(page + 1)"
          :disabled="page === totalPages"
          class="relative inline-flex items-center rounded-r-md border border-gray-300 bg-white px-2 py-2 text-sm font-medium text-gray-500 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600"
          :aria-label="t('pagination.next')"
        >
          <Icon name="chevronRight" size="md" />
        </button>
      </nav>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select from './Select.vue'
import { getConfiguredTablePageSizeOptions, normalizeTablePageSize } from '@/utils/tablePreferences'
import { setPersistedPageSize } from '@/composables/usePersistedPageSize'

const { t } = useI18n()

interface Props {
  total: number
  totalIsLowerBound?: boolean
  page: number
  pageSize: number
  pageSizeOptions?: number[]
  showPageSizeSelector?: boolean
  showJump?: boolean
}

interface Emits {
  (e: 'update:page', page: number): void
  (e: 'update:pageSize', pageSize: number): void
}

const props = withDefaults(defineProps<Props>(), {
  totalIsLowerBound: false,
  pageSizeOptions: () => getConfiguredTablePageSizeOptions(),
  showPageSizeSelector: true,
  showJump: false
})

const emit = defineEmits<Emits>()

const totalPages = computed(() => Math.ceil(props.total / props.pageSize))

const fromItem = computed(() => {
  if (props.total === 0) return 0
  return (props.page - 1) * props.pageSize + 1
})

const toItem = computed(() => {
  const to = props.page * props.pageSize
  return to > props.total ? props.total : to
})

const pageSizeSelectOptions = computed(() => {
  const options = Array.from(
    new Set([
      ...props.pageSizeOptions,
      props.pageSize
    ])
  ).sort((a, b) => a - b)

  return options.map((size) => ({
    value: size,
    label: String(size)
  }))
})

const jumpPage = ref('')

const visiblePages = computed(() => {
  const pages: (number | string)[] = []
  const maxVisible = 7
  const total = totalPages.value

  if (total <= maxVisible) {
    // Show all pages if total is small
    for (let i = 1; i <= total; i++) {
      pages.push(i)
    }
  } else {
    // Always show first page
    pages.push(1)

    const start = Math.max(2, props.page - 2)
    const end = Math.min(total - 1, props.page + 2)

    // Add ellipsis before if needed
    if (start > 2) {
      pages.push('...')
    }

    // Add middle pages
    for (let i = start; i <= end; i++) {
      pages.push(i)
    }

    // Add ellipsis after if needed
    if (end < total - 1) {
      pages.push('...')
    }

    // Always show last page
    pages.push(total)
  }

  return pages
})

const goToPage = (newPage: number) => {
  if (newPage >= 1 && newPage <= totalPages.value && newPage !== props.page) {
    emit('update:page', newPage)
  }
}

const handlePageSizeChange = (value: string | number | boolean | null) => {
  if (value === null || typeof value === 'boolean') return
  const parsed = typeof value === 'string' ? Number.parseInt(value, 10) : value
  const available = pageSizeSelectOptions.value.map(option => Number(option.value))
  const newPageSize = available.includes(parsed) ? parsed : normalizeTablePageSize(parsed)
  setPersistedPageSize(newPageSize)
  emit('update:pageSize', newPageSize)
}

const submitJump = () => {
  const value = String(jumpPage.value).trim()
  if (!value) return
  const pageNum = Number.parseInt(value, 10)
  if (Number.isNaN(pageNum)) return
  const nextPage = Math.min(Math.max(pageNum, 1), totalPages.value)
  jumpPage.value = ''
  goToPage(nextPage)
}
</script>

<style scoped>
.page-size-select :deep(.select-trigger) {
  @apply px-3 py-1.5 text-sm;
}

</style>

<style>
html.mr-console-theme .pagination-panel {
  min-width: 0;
  width: 100%;
  padding: 14px 16px;
  border-color: var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
}

html.mr-console-theme .pagination-desktop {
  min-width: 0;
  flex-wrap: wrap;
  gap: 14px 20px;
}

html.mr-console-theme .pagination-controls {
  min-width: 0;
  flex-wrap: wrap;
  gap: 12px 20px;
}

html.mr-console-theme .pagination-controls > *,
html.mr-console-theme .pagination-controls > :not([hidden]) ~ :not([hidden]),
html.mr-console-theme .pagination-pages > :not([hidden]) ~ :not([hidden]) {
  margin-inline: 0;
}

html.mr-console-theme .pagination-panel :is(p, span) {
  color: inherit;
}

html.mr-console-theme .pagination-summary {
  line-height: 1.7;
}

html.mr-console-theme .pagination-summary .font-medium {
  color: var(--color-text-primary);
  font-weight: 600;
}

html.mr-console-theme :is(.pagination-size, .pagination-jump) {
  flex-shrink: 0;
  white-space: nowrap;
}

html.mr-console-theme .pagination-pages {
  flex-wrap: wrap;
  gap: 5px;
  margin-left: auto;
  border-radius: 0;
  box-shadow: none;
}

html.mr-console-theme :is(.pagination-pages, .pagination-mobile) > button {
  display: inline-flex;
  min-width: 36px;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  margin: 0;
  padding: 6px 10px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  color: var(--color-text-secondary);
  background: var(--color-surface-raised);
  box-shadow: inset 0 1px 0 var(--control-highlight);
  transition: color var(--motion-fast) var(--ease-standard),
    background-color var(--motion-fast) var(--ease-standard),
    border-color var(--motion-fast) var(--ease-standard);
}

html.mr-console-theme :is(.pagination-pages, .pagination-mobile) > button:hover:not(:disabled) {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
}

html.mr-console-theme .pagination-pages > button[aria-current='page'] {
  border-color: var(--color-primary-border);
  color: var(--color-primary-hover);
  background: var(--color-primary-soft);
  font-weight: 650;
}

html.mr-console-theme :is(.pagination-pages, .pagination-mobile) > button:disabled {
  color: var(--color-text-disabled);
  background: var(--color-surface-soft);
  box-shadow: none;
  opacity: .65;
}

html.mr-console-theme .pagination-pages > button.pagination-ellipsis {
  min-width: 24px;
  padding-inline: 2px;
  border-color: transparent;
  background: transparent;
  opacity: 1;
}

html.mr-console-theme .pagination-panel :is(button, input):focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}

html.mr-console-theme .pagination-mobile {
  min-width: 0;
  gap: 8px;
}

html.mr-console-theme .pagination-mobile > span {
  min-width: 0;
  overflow-wrap: anywhere;
  text-align: center;
}

@media (max-width: 639px) {
  html.mr-console-theme .pagination-mobile {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr) minmax(0, 1fr);
    width: 100%;
  }

  html.mr-console-theme .pagination-mobile > button {
    min-width: 0;
    padding-inline: 6px;
    overflow-wrap: anywhere;
  }
}

@media (max-width: 639px), (pointer: coarse) {
  html.mr-console-theme .pagination-panel {
    padding: 12px;
  }
  html.mr-console-theme :is(.pagination-pages, .pagination-mobile) > button {
    min-width: 44px;
    min-height: 44px;
  }
}

@media (prefers-reduced-motion: reduce) {
  html.mr-console-theme .pagination-panel button {
    transition-duration: .01ms;
  }
}

@media (forced-colors: active) {
  html.mr-console-theme :is(.pagination-pages, .pagination-mobile) > button {
    color: ButtonText;
    border-color: ButtonText;
    background: ButtonFace;
    box-shadow: none;
  }
  html.mr-console-theme .pagination-pages > button[aria-current='page'] {
    color: HighlightText;
    border-color: Highlight;
    background: Highlight;
    forced-color-adjust: none;
  }
}
</style>
