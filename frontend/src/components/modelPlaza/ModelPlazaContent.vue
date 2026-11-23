<template>
  <div class="plaza-catalog">
    <!-- 页头(独立形态下展示标题;后台形态 AppHeader 已有页面标题) -->
    <div v-if="!embedded" class="plaza-page-heading">
      <h1>{{ t('modelPlaza.title') }}</h1>
      <p>{{ t('modelPlaza.description') }}</p>
    </div>

    <!-- 全局价格说明(管理员配置,Markdown) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description"
      v-html="descriptionHtml"
    ></div>

    <!-- 未登录提示 -->
    <p
      v-if="!isAuthenticated"
      class="plaza-anonymous-hint"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="plaza-loading" role="status" aria-live="polite" aria-busy="true">
      <span class="sr-only">{{ t('modelPlaza.loading') }}</span>
      <div v-for="item in 3" :key="item" class="plaza-loading-row animate-pulse motion-reduce:animate-none" aria-hidden="true">
        <span></span><span></span><span></span>
      </div>
    </div>
    <div
      v-else-if="error"
      role="alert"
      class="plaza-feedback plaza-feedback--error"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <!-- 筛选区:平台 → 分组 → 倍率 -->
      <PlazaFilterBar
        :platforms="platforms"
        :groups="groupOptions"
        :rates="rates"
        :platform="selectedPlatform"
        :group-id="selectedGroupId"
        :rate="selectedRate"
        :search="searchQuery"
        @update:platform="selectedPlatform = $event"
        @update:group-id="selectedGroupId = $event"
        @update:rate="selectedRate = $event"
        @update:search="searchQuery = $event"
      />

      <div class="plaza-results-heading">
        <div class="plaza-results-summary" role="status" aria-live="polite" aria-atomic="true">
          <h2>{{ t('modelPlaza.catalog.title') }}</h2>
          <span>{{ t('modelPlaza.catalog.summary', { groups: filteredGroups.length, models: visibleModelCount }) }}</span>
        </div>
        <div class="plaza-results-meta">
          <span class="plaza-sort-hint">{{ t('modelPlaza.catalog.sortHint') }}</span>
          <span class="plaza-scroll-hint"><span aria-hidden="true">↔</span> {{ t('modelPlaza.catalog.scrollHint') }}</span>
        </div>
      </div>

      <!-- 分组分节的模型清单(默认按生效倍率升序) -->
      <template v-if="filteredGroups.length > 0">
        <div id="model-plaza-group-list" class="plaza-group-list">
          <PlazaGroupSection v-for="g in visibleGroups" :key="g.id" :group="g" />
        </div>
        <div v-if="hasMoreGroups" class="plaza-load-more">
          <button
            type="button"
            class="btn btn-ghost plaza-load-more-button"
            aria-controls="model-plaza-group-list"
            @click="loadMoreGroups"
          >
            {{ t('common.loadMore') }}
          </button>
        </div>
      </template>
      <div
        v-else
        class="plaza-feedback"
        role="status"
      >
        {{ searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaGroupSection from './PlazaGroupSection.vue'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const searchQuery = ref('')
const INITIAL_VISIBLE_GROUPS = 12
const visibleGroupLimit = ref(INITIAL_VISIBLE_GROUPS)

const searchActive = computed(() => searchQuery.value.trim() !== '')

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).map((g) => g.platform).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    rate: effectiveRate(g)
  }))
)

/** 全量生效倍率;当前组合下不可用的项由 FilterBar 置灰而非隐藏。 */
const rates = computed(() =>
  [...new Set((props.response?.groups ?? []).map(effectiveRate))].sort((a, b) => a - b)
)

/** 数据刷新后选中的倍率可能不复存在,重置为全部。 */
watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedPlatform.value !== 'all') {
    groups = groups.filter((g) => g.platform === selectedPlatform.value)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => m.name.toLowerCase().includes(q)) }))
      .filter((g) => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})

const visibleGroups = computed(() => filteredGroups.value.slice(0, visibleGroupLimit.value))
const hasMoreGroups = computed(() => visibleGroupLimit.value < filteredGroups.value.length)

watch(
  [() => props.response, selectedPlatform, selectedGroupId, selectedRate, searchQuery],
  () => {
    visibleGroupLimit.value = INITIAL_VISIBLE_GROUPS
  }
)

function loadMoreGroups() {
  visibleGroupLimit.value = Math.min(
    visibleGroupLimit.value + INITIAL_VISIBLE_GROUPS,
    filteredGroups.value.length
  )
}

// Count model identities, not repeated quotes across groups or time periods.
const visibleModelCount = computed(() => new Set(
  filteredGroups.value.flatMap(group => group.models.map(model => `${model.platform}:${model.name}`))
).size)
</script>

<style scoped>
.plaza-catalog { display: flex; min-width: 0; flex-direction: column; gap: 20px; }
.plaza-catalog > * { min-width: 0; }
.plaza-page-heading h1 { margin: 0; color: var(--color-text-primary); font-size: 24px; font-weight: 650; line-height: 1.4; }
.plaza-page-heading p { margin-top: 6px; color: var(--color-text-secondary); font-size: 14px; }
.plaza-anonymous-hint { display: flex; align-items: flex-start; gap: 6px; color: var(--color-text-secondary); font-size: 13px; }
.plaza-anonymous-hint :deep(svg) { flex-shrink: 0; margin-top: 2px; }
.plaza-group-list { display: flex; min-width: 0; flex-direction: column; gap: 20px; }
.plaza-load-more { display: flex; justify-content: center; }
.plaza-load-more-button { min-height: 40px; padding-inline: 20px; }
.plaza-results-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.plaza-results-summary { display: flex; min-width: 0; flex-wrap: wrap; align-items: baseline; gap: 6px 12px; }
.plaza-results-summary h2 { color: var(--color-text-primary); font-size: 16px; font-weight: 650; }
.plaza-results-summary > span, .plaza-sort-hint { color: var(--color-text-secondary); font-size: 12px; }
.plaza-results-meta { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px 16px; }
.plaza-scroll-hint { display: none; color: var(--color-text-secondary); font-size: 12px; }
.plaza-feedback { padding: 48px 20px; border: 1px dashed var(--color-border-strong); border-radius: 16px; color: var(--color-text-secondary); background: var(--color-surface); font-size: 14px; text-align: center; }
.plaza-feedback--error { border-style: solid; border-color: var(--color-danger-border); color: var(--color-danger); background: var(--color-danger-soft); }
.plaza-loading { display: flex; min-width: 0; flex-direction: column; gap: 12px; padding: 20px; border: 1px solid var(--color-border); border-radius: 16px; background: var(--color-surface); }
.plaza-loading-row { display: grid; grid-template-columns: 1.2fr 1fr 1fr; gap: 24px; align-items: center; min-height: 64px; }
.plaza-loading-row span { height: 14px; border-radius: 6px; background: var(--color-surface-soft); }
.plaza-loading-row span:first-child { width: 65%; height: 20px; }

.plaza-description {
  padding: 16px 20px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  color: var(--color-text-secondary);
  background: var(--color-surface);
  font-size: 14px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold first:mt-0;
  color: var(--color-text-primary);
}

.plaza-description :deep(p) {
  @apply mb-2 last:mb-0;
  color: var(--color-text-secondary);
}

.plaza-description :deep(a) {
  @apply underline underline-offset-4;
  color: var(--color-primary);
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5;
}

.plaza-description :deep(code) {
  @apply rounded px-1.5 py-0.5 font-mono text-xs;
  background: var(--color-surface-soft);
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-2 pl-3;
  border-color: var(--color-primary-border);
  color: var(--color-text-secondary);
}

@media (max-width: 1535px) {
  .plaza-scroll-hint { display: inline-flex; gap: 6px; }
}

@media (max-width: 639px) {
  .plaza-catalog, .plaza-group-list { gap: 16px; }
  .plaza-results-heading { flex-wrap: wrap; }
  .plaza-results-summary { flex-basis: 100%; }
  .plaza-results-meta { justify-content: flex-start; }
}

@media (pointer: coarse) {
  .plaza-load-more-button { min-height: 44px; }
}
</style>
