<template>
  <section class="plaza-filters" :aria-label="t('modelPlaza.filters.title')">
    <div class="plaza-filter-fields">
      <div class="plaza-filter-search">
        <label :for="searchId" class="input-label">{{ t('modelPlaza.filters.modelLabel') }}</label>
        <div class="plaza-search-field">
          <Icon name="search" size="sm" class="plaza-search-icon" aria-hidden="true" />
          <input
            :id="searchId"
            :value="search"
            type="search"
            :placeholder="t('modelPlaza.filters.searchPlaceholder')"
            class="input"
            @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
          />
          <button
            v-if="search"
            type="button"
            class="plaza-search-clear"
            :aria-label="t('modelPlaza.filters.clearSearch')"
            @click="$emit('update:search', '')"
          >
            <Icon name="x" size="sm" aria-hidden="true" />
          </button>
        </div>
      </div>
      <Select
        :model-value="groupId"
        :options="groupOptions"
        :label="t('modelPlaza.filters.groupLabel')"
        @update:model-value="selectGroup"
      />
      <Select
        :model-value="rate"
        :options="rateOptions"
        :label="t('modelPlaza.filters.rateLabel')"
        :searchable="false"
        @update:model-value="selectRate"
      />
    </div>

    <div class="plaza-filter-bottom">
      <div class="plaza-platform-filter" role="group" :aria-label="t('modelPlaza.filters.platformLabel')">
        <span class="plaza-platform-label">{{ t('modelPlaza.filters.platformLabel') }}</span>
        <div class="plaza-platform-options">
          <button
            v-for="p in ['all', ...platforms]"
            :key="`platform-${p}`"
            type="button"
            class="plaza-platform-chip"
            :class="{ 'is-active': platform === p }"
            :aria-pressed="platform === p"
            :disabled="p !== 'all' && !platformEnabled(p)"
            @click="$emit('update:platform', p)"
          >
            <PlatformIcon v-if="p !== 'all'" :platform="p as GroupPlatform" size="xs" aria-hidden="true" />
            {{ p === 'all' ? t('modelPlaza.filters.all') : platformLabel(p) }}
          </button>
        </div>
      </div>
      <button type="button" class="btn btn-ghost btn-sm plaza-filter-reset" :disabled="!hasFilters" @click="resetFilters">
        {{ t('modelPlaza.filters.reset') }}
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { platformLabel } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'

const props = defineProps<{
  platforms: string[]
  groups: Array<{ id: number; name: string; platform: string; rate: number }>
  rates: number[]
  platform: string
  groupId: number | 'all'
  rate: number | 'all'
  search: string
}>()

const emit = defineEmits<{
  'update:platform': [value: string]
  'update:groupId': [value: number | 'all']
  'update:rate': [value: number | 'all']
  'update:search': [value: string]
}>()

const { t } = useI18n()
const searchId = `plaza-search-${useId()}`
const hasFilters = computed(() => props.platform !== 'all' || props.groupId !== 'all' || props.rate !== 'all' || props.search !== '')
const groupOptions = computed(() => [
  { value: 'all', label: t('modelPlaza.filters.all') },
  ...props.groups.map(group => ({ value: group.id, label: group.name, disabled: !groupEnabled(group) })),
])
const rateOptions = computed(() => [
  { value: 'all', label: t('modelPlaza.filters.all') },
  ...props.rates.map(value => ({ value, label: `${value}x`, disabled: !rateEnabled(value) })),
])

// Each facet keeps the constraints of the other two; All always releases a constraint.
function platformEnabled(p: string): boolean {
  return props.groups.some(
    (g) => g.platform === p &&
      (props.groupId === 'all' || g.id === props.groupId) &&
      (props.rate === 'all' || g.rate === props.rate)
  )
}

function groupEnabled(g: { platform: string; rate: number }): boolean {
  return (props.platform === 'all' || g.platform === props.platform) &&
    (props.rate === 'all' || g.rate === props.rate)
}

function rateEnabled(r: number): boolean {
  return props.groups.some(
    (g) => g.rate === r &&
      (props.platform === 'all' || g.platform === props.platform) &&
      (props.groupId === 'all' || g.id === props.groupId)
  )
}

function selectGroup(value: string | number | boolean | null) {
  if (value === 'all' || typeof value === 'number') emit('update:groupId', value)
}

function selectRate(value: string | number | boolean | null) {
  if (value === 'all' || typeof value === 'number') emit('update:rate', value)
}

function resetFilters() {
  emit('update:platform', 'all')
  emit('update:groupId', 'all')
  emit('update:rate', 'all')
  emit('update:search', '')
}
</script>

<style scoped>
.plaza-filters {
  min-width: 0;
  padding: 18px 20px 14px;
  border: 1px solid var(--glass-border);
  border-radius: 16px;
  background: var(--glass-fallback-strong);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
}

.plaza-filter-fields {
  display: grid;
  grid-template-columns: minmax(200px, 1fr) minmax(180px, 280px) minmax(120px, 180px);
  gap: 16px;
  align-items: end;
}

.plaza-filter-fields > * { min-width: 0; }
.plaza-filter-search > label { display: block; margin-bottom: 6px; }
.plaza-search-field { position: relative; }
.plaza-search-field .input { width: 100%; padding-inline: 38px; }
.plaza-search-field .input::-webkit-search-cancel-button { -webkit-appearance: none; }
.plaza-search-icon { position: absolute; top: 50%; left: 12px; color: var(--color-text-muted); transform: translateY(-50%); pointer-events: none; }
.plaza-search-clear { position: absolute; inset: 0 2px 0 auto; display: grid; width: 34px; place-items: center; border-radius: 8px; color: var(--color-text-muted); }
.plaza-search-clear:hover { color: var(--color-text-primary); background: var(--color-surface-soft); }
.plaza-filter-bottom { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--color-border-subtle); }
.plaza-platform-filter { display: flex; min-width: 0; align-items: flex-start; gap: 14px; }
.plaza-platform-label { flex-shrink: 0; padding-top: 8px; color: var(--color-text-secondary); font-size: 12px; font-weight: 550; }
.plaza-platform-options { display: flex; min-width: 0; flex-wrap: wrap; gap: 6px; }
.plaza-platform-chip { display: inline-flex; min-height: 34px; max-width: 100%; align-items: center; justify-content: center; gap: 7px; padding: 6px 12px; border: 1px solid transparent; border-radius: 9px; color: var(--color-text-secondary); font-size: 13px; font-weight: 550; overflow-wrap: anywhere; transition: color 140ms ease, background-color 140ms ease, border-color 140ms ease; }
.plaza-platform-chip:not(:disabled):hover { color: var(--color-text-primary); background: var(--color-surface-soft); }
.plaza-platform-chip.is-active { color: var(--color-primary); border-color: var(--color-primary-border); background: var(--color-primary-soft); box-shadow: inset 0 1px 0 var(--glass-highlight); }
.plaza-platform-chip:disabled { cursor: not-allowed; color: var(--color-text-disabled); opacity: .6; }
.plaza-filter-reset { flex-shrink: 0; }
.plaza-filters :is(button, input):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }

@supports ((-webkit-backdrop-filter: blur(1px)) or (backdrop-filter: blur(1px))) {
  .plaza-filters { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(14px); backdrop-filter: blur(14px); }
}

@media (max-width: 767px) {
  .plaza-filters { padding: 16px; }
  .plaza-filter-fields { grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); gap: 12px; }
  .plaza-filter-search { grid-column: 1 / -1; }
  .plaza-filter-bottom { flex-wrap: wrap; }
  .plaza-filter-reset { margin-left: auto; }
  .plaza-platform-filter { gap: 10px; }
}

@media (pointer: coarse) {
  .plaza-platform-chip, .plaza-search-clear { min-height: 44px; }
  .plaza-search-field .input { min-height: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .plaza-platform-chip { transition: none; }
}

@media (prefers-reduced-transparency: reduce) {
  .plaza-filters { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}

@media (forced-colors: active) {
  .plaza-platform-chip.is-active { border-color: Highlight; outline: 1px solid Highlight; }
}
</style>
