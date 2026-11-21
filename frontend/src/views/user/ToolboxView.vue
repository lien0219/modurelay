<template>
  <AppLayout :enable-onboarding="false">
    <main class="toolbox-page toolbox-directory console-content-page console-toolbox-page" :aria-labelledby="isHome ? 'toolbox-title' : selectedTool ? 'tool-title-' + selectedTool.id : 'toolbox-invalid-title'">
      <div class="toolbox-shell">
        <template v-if="isHome">
          <header class="toolbox-heading">
            <div class="toolbox-heading-copy">
              <p class="toolbox-eyebrow">MODURELAY / {{ t('nav.tools') }}</p>
              <h1 id="toolbox-title" class="toolbox-title">{{ t('tools.title') }}</h1>
              <p class="toolbox-description">{{ t('tools.description') }}</p>
            </div>
            <div class="toolbox-summary">
              <span><Icon name="cube" size="sm" aria-hidden="true" />{{ t('tools.catalog.totalTools', { count: TOOL_REGISTRY.length }) }}</span>
              <span><Icon name="grid" size="sm" aria-hidden="true" />{{ t('tools.catalog.totalCategories', { count: categories.length - 1 }) }}</span>
              <span><Icon name="shield" size="sm" aria-hidden="true" />{{ t('tools.heroPointLocal') }}</span>
            </div>
          </header>

          <section class="toolbox-working-toolbar" :aria-label="t('tools.catalog.controls')">
            <div class="toolbox-toolbar-row">
              <div class="toolbox-search">
                <label for="toolbox-search-input" class="sr-only">{{ t('tools.searchPlaceholder') }}</label>
                <Icon name="search" size="md" class="toolbox-search__icon" aria-hidden="true" />
                <input id="toolbox-search-input" ref="searchInputRef" v-model="search" type="search" :placeholder="t('tools.searchPlaceholder')" autocomplete="off" aria-controls="toolbox-results" />
                <button v-if="search" type="button" class="toolbox-search__clear" :aria-label="t('tools.clearSearch')" :title="t('tools.clearSearch')" @click="clearSearch"><Icon name="x" size="sm" aria-hidden="true" /></button>
                <kbd v-else class="toolbox-search__shortcut" aria-hidden="true">{{ shortcutLabel }}</kbd>
              </div>
              <div class="toolbox-view-controls">
                <div class="toolbox-sort">
                  <Select v-model="sortMode" :aria-label="t('tools.sortLabel')" :options="[{ value: 'default', label: t('tools.sortDefault') }, { value: 'name', label: t('tools.sortName') }]" />
                </div>
                <div class="toolbox-view-toggle" :aria-label="t('tools.viewMode')" role="group">
                  <button type="button" :class="{ 'is-active': viewMode === 'grid' }" :aria-pressed="viewMode === 'grid'" :title="t('tools.gridView')" @click="viewMode = 'grid'"><Icon name="grid" size="sm" aria-hidden="true" /><span class="sr-only">{{ t('tools.gridView') }}</span></button>
                  <button type="button" :class="{ 'is-active': viewMode === 'list' }" :aria-pressed="viewMode === 'list'" :title="t('tools.listView')" @click="viewMode = 'list'"><Icon name="menu" size="sm" aria-hidden="true" /><span class="sr-only">{{ t('tools.listView') }}</span></button>
                </div>
              </div>
            </div>
            <details class="toolbox-about">
              <summary><Icon name="lock" size="sm" aria-hidden="true" /><span>{{ t('tools.heroCardTitle') }}</span><Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
              <div class="toolbox-about-content">
                <p>{{ t('tools.heroCardDescription') }}</p>
                <ul><li v-for="point in ['heroPointLocal', 'heroPointUnified', 'heroPointCoverage']" :key="point"><Icon name="checkCircle" size="sm" aria-hidden="true" />{{ t('tools.' + point) }}</li></ul>
              </div>
            </details>
          </section>

          <div class="toolbox-directory-layout">
            <aside class="toolbox-categories" aria-labelledby="toolbox-categories-title">
              <h2 id="toolbox-categories-title">{{ t('tools.catalog.categoriesTitle') }}</h2>
              <div class="toolbox-filter-strip" role="group" :aria-label="t('tools.allCategories')">
                <button v-for="category in categories" :key="category" type="button" class="tool-filter" :class="{ 'tool-filter-active': selectedCategory === category }" :data-category="category" :aria-pressed="selectedCategory === category" aria-controls="toolbox-results" @click="selectedCategory = category">
                  <Icon :name="categoryIcons[category]" size="sm" aria-hidden="true" />
                  <span class="tool-filter-copy"><strong>{{ categoryLabel(category) }}</strong><small v-if="category !== 'all'">{{ t('tools.categoryDescription.' + category) }}</small><small v-else>{{ t('tools.catalog.allDescription') }}</small></span>
                  <span class="tool-filter-count">{{ categoryCounts[category] }}</span>
                </button>
              </div>
            </aside>

            <section id="toolbox-results" class="toolbox-catalog" aria-labelledby="toolbox-catalog-title">
              <header class="toolbox-catalog__header">
                <div class="toolbox-catalog-heading">
                  <div class="toolbox-catalog-title-row"><h2 id="toolbox-catalog-title">{{ selectedCategory === 'all' ? t('tools.catalog.allTools') : categoryLabel(selectedCategory) }}</h2><span class="toolbox-result-count" role="status" aria-live="polite" aria-atomic="true">{{ t('tools.catalog.resultCount', { count: displayedTools.length }) }}</span></div>
                  <p v-if="search.trim()">{{ t('tools.catalog.searchResults', { query: search.trim() }) }}</p>
                  <p v-else>{{ selectedCategory === 'all' ? t('tools.catalog.allDescription') : t('tools.categoryDescription.' + selectedCategory) }}</p>
                </div>
                <button v-if="search || selectedCategory !== 'all' || sortMode !== 'default'" type="button" class="toolbox-reset" @click="showAllTools"><Icon name="refresh" size="sm" aria-hidden="true" />{{ t('tools.catalog.resetFilters') }}</button>
              </header>

              <div v-if="displayedTools.length" class="toolbox-grid" :class="{ 'toolbox-grid--list': viewMode === 'list' }">
                <RouterLink v-for="tool in displayedTools" :key="tool.id" :to="tool.route" class="tool-card" :aria-describedby="'tool-description-' + tool.id">
                  <span class="tool-card-icon" :class="'tool-card-icon--' + tool.category" aria-hidden="true"><Icon :name="tool.icon" size="md" /></span>
                  <span class="tool-card-copy">
                    <strong>{{ t(tool.titleKey) }}</strong>
                    <span :id="'tool-description-' + tool.id" class="tool-card-description">{{ t(tool.descriptionKey) }}</span>
                    <span class="tool-card-tags" aria-hidden="true"><span>{{ t('tools.categories.' + tool.category) }}</span><span class="tool-card-tech">{{ toolTechLabel(tool.id) }}</span><span v-if="tool.category === 'security'"><Icon name="lock" size="xs" />{{ t('tools.privateTag') }}</span></span>
                  </span>
                  <span class="tool-card-arrow" aria-hidden="true"><Icon name="arrowRight" size="sm" /></span>
                </RouterLink>
              </div>

              <div v-else class="tool-empty-state" role="status">
                <span class="tool-empty-state__icon" aria-hidden="true"><Icon name="search" size="xl" /></span>
                <h3>{{ t('tools.noTools') }}</h3>
                <p>{{ t('tools.noToolsFor', { query: search || categoryLabel(selectedCategory) }) }}</p>
                <span class="tool-empty-state__label">{{ t('tools.tryKeywords') }}</span>
                <div class="tool-empty-state__suggestions"><button v-for="suggestion in searchSuggestions" :key="suggestion" type="button" @click="useSuggestion(suggestion)">{{ suggestion }}</button></div>
                <div class="tool-empty-state__actions">
                  <button type="button" class="btn btn-secondary tool-empty-action tool-empty-action--secondary" @click="clearSearch"><Icon name="x" size="sm" aria-hidden="true" />{{ t('tools.clearSearch') }}</button>
                  <button type="button" class="btn btn-primary tool-empty-action tool-empty-action--primary" @click="showAllTools"><Icon name="grid" size="sm" aria-hidden="true" />{{ t('tools.viewAllTools') }}</button>
                </div>
              </div>
            </section>
          </div>
        </template>

        <template v-else-if="selectedTool">
          <div class="tool-workspace-shell">
            <RouterLink to="/tools" class="tool-back-link"><Icon name="arrowLeft" size="sm" aria-hidden="true" />{{ t('tools.backToTools') }}</RouterLink>
            <Suspense><ToolWorkspace :tool="selectedTool.id" /><template #fallback><section class="tool-loading" aria-live="polite">{{ t('tools.loading') }}</section></template></Suspense>
          </div>
        </template>
        <template v-else>
          <section class="tool-invalid-route" role="alert"><Icon name="exclamationCircle" size="lg" aria-hidden="true" /><h1 id="toolbox-invalid-title">{{ t('tools.title') }}</h1><p>{{ t('tools.noInput') }}</p><RouterLink to="/tools" class="btn btn-primary">{{ t('tools.backToTools') }}</RouterLink></section>
        </template>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import '@/styles/console-user-content.css'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { TOOL_REGISTRY, getToolDefinition, type ToolCategory, type ToolId } from '@/features/tools/registry'

const { t } = useI18n()
const route = useRoute()
const search = ref('')
const searchInputRef = ref<HTMLInputElement | null>(null)
const selectedCategory = ref<'all' | ToolCategory>('all')
const sortMode = ref<'default' | 'name'>('default')
const viewMode = ref<'grid' | 'list'>('grid')
const categories: readonly ('all' | ToolCategory)[] = ['all', 'security', 'encoding', 'developer', 'api', 'network', 'text']
const searchSuggestions = ['API', 'JSON', 'HMAC', 'Base64', 'UUID'] as const
const shortcutLabel = ref('Ctrl K')
const categoryIcons = { all: 'grid', security: 'shield', encoding: 'swap', developer: 'terminal', api: 'server', network: 'globe', text: 'type' } as const
const categoryCounts = computed(() => Object.fromEntries(categories.map(category => [category, category === 'all' ? TOOL_REGISTRY.length : TOOL_REGISTRY.filter(tool => tool.category === category).length])) as Record<'all' | ToolCategory, number>)

function categoryLabel(category: 'all' | ToolCategory): string {
  return category === 'all' ? t('tools.allCategories') : t('tools.categories.' + category)
}

function useSuggestion(value: string): void {
  selectedCategory.value = 'all'
  search.value = value
  searchInputRef.value?.focus()
}

const toolId = computed(() => typeof route.params.toolId === 'string' ? route.params.toolId : '')
const selectedTool = computed(() => getToolDefinition(toolId.value))
const ToolWorkspace = defineAsyncComponent(() => selectedTool.value?.lazyComponent() ?? import('@/features/tools/ToolWorkspace.vue'))
const isHome = computed(() => !toolId.value)

const filteredTools = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return TOOL_REGISTRY.filter((tool) => {
    if (selectedCategory.value !== 'all' && tool.category !== selectedCategory.value) return false
    if (!query) return true
    return (tool.id + ' ' + t(tool.titleKey) + ' ' + t(tool.descriptionKey)).toLocaleLowerCase().includes(query)
  })
})

const displayedTools = computed(() => {
  const tools = [...filteredTools.value]
  if (sortMode.value === 'name') {
    tools.sort((a, b) => t(a.titleKey).localeCompare(t(b.titleKey)))
  }
  return tools
})

const techLabels: Partial<Record<ToolId, string>> = {
  totp: 'TOTP',
  password: 'CSPRNG',
  uuid: 'UUID',
  json: 'JSON',
  'json-path': 'JSONPath',
  'json-to-csv': 'CSV',
  doodle: 'Canvas',
  base64: 'Base64',
  url: 'URL',
  timestamp: 'Unix',
  jwt: 'JWT',
  hash: 'SHA',
  hmac: 'HMAC',
  regex: 'RegExp',
  'http-status': 'HTTP',
  'user-agent': 'UA',
  'ip-cidr': 'CIDR',
  'api-builder': 'API',
  'curl-converter': 'cURL',
  'json-to-struct': 'Struct',
  cron: 'Cron',
  diff: 'Diff',
  markdown: 'Markdown',
  qrcode: 'QR',
}

function toolTechLabel(id: ToolId): string {
  return techLabels[id] || t('tools.localTag')
}

function clearSearch(): void {
  search.value = ''
  searchInputRef.value?.focus()
}

function showAllTools(): void {
  search.value = ''
  selectedCategory.value = 'all'
  sortMode.value = 'default'
  searchInputRef.value?.focus()
}

function handleShortcut(event: KeyboardEvent): void {
  if (isHome.value && !event.defaultPrevented && (event.ctrlKey || event.metaKey) && event.key.toLocaleLowerCase() === 'k') {
    event.preventDefault()
    searchInputRef.value?.focus()
  }
}

onMounted(() => {
  shortcutLabel.value = /Mac|iPhone|iPad/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K'
  window.addEventListener('keydown', handleShortcut)
})
onBeforeUnmount(() => window.removeEventListener('keydown', handleShortcut))
</script>

<style scoped>

.toolbox-page.toolbox-directory { color: var(--color-text-primary); }
.toolbox-page.toolbox-directory .toolbox-shell { width: 100%; max-width: none; margin: 0; padding: 0 0 20px; }
.toolbox-page.toolbox-directory .toolbox-heading { display: flex; min-width: 0; align-items: flex-start; justify-content: space-between; gap: 20px; margin-bottom: 20px; }
.toolbox-page.toolbox-directory .toolbox-heading-copy { min-width: 0; }
.toolbox-page.toolbox-directory .toolbox-eyebrow { margin: 0; color: var(--color-primary); font-size: 12px; font-weight: 600; line-height: 20px; letter-spacing: 0; }
.toolbox-page.toolbox-directory .toolbox-title { margin: 5px 0 0; font-size: 24px; font-weight: 650; line-height: 1.35; letter-spacing: 0; }
.toolbox-page.toolbox-directory .toolbox-description { max-width: 64ch; margin: 6px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 24px; }
.toolbox-page.toolbox-directory .toolbox-summary { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 10px 18px; max-width: 44%; padding-top: 5px; }
.toolbox-page.toolbox-directory .toolbox-summary > span { display: inline-flex; align-items: center; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 22px; white-space: nowrap; }
.toolbox-page.toolbox-directory .toolbox-summary svg { flex: none; color: var(--color-primary); }
.toolbox-page.toolbox-directory .toolbox-working-toolbar { position: relative; isolation: isolate; margin: 0 0 24px; padding: 16px; border: 1px solid var(--color-border); border-radius: 16px; background: transparent; box-shadow: var(--shadow-xs); }
.toolbox-page.toolbox-directory .toolbox-working-toolbar::before { position: absolute; z-index: -1; inset: 0; width: auto; height: auto; border: 0; border-radius: inherit; background: var(--color-surface); pointer-events: none; content: ''; }
.toolbox-page.toolbox-directory .toolbox-toolbar-row { display: flex; min-width: 0; align-items: center; gap: 16px; }
.toolbox-page.toolbox-directory .toolbox-search { position: relative; display: block; flex: 1; min-width: 0; max-width: none; margin: 0; }
.toolbox-page.toolbox-directory .toolbox-search input { display: block; width: 100%; min-width: 0; min-height: 38px; padding: 7px 76px 7px 38px; border: 1px solid var(--color-border); border-radius: 10px; outline: none; background: var(--color-surface); color: var(--color-text-primary); box-shadow: none; font-size: 14px; line-height: 22px; transition: border-color 160ms, box-shadow 160ms; }
.toolbox-page.toolbox-directory .toolbox-search input::placeholder { color: var(--color-text-muted); opacity: 1; }
.toolbox-page.toolbox-directory .toolbox-search input:focus { border-color: var(--color-primary); box-shadow: 0 0 0 3px var(--color-primary-ring); }
.toolbox-page.toolbox-directory .toolbox-search input::-webkit-search-cancel-button { display: none; }
.toolbox-page.toolbox-directory .toolbox-search__icon { position: absolute; left: 12px; top: 50%; transform: translateY(-50%); color: var(--color-text-muted); pointer-events: none; }
.toolbox-page.toolbox-directory .toolbox-search__clear { position: absolute; right: 3px; top: 50%; display: grid; width: 32px; min-height: 32px; place-items: center; transform: translateY(-50%); border-radius: 7px; background: transparent; color: var(--color-text-secondary); }
.toolbox-page.toolbox-directory .toolbox-search__clear:hover { background: var(--color-surface-soft); color: var(--color-primary); }
.toolbox-page.toolbox-directory .toolbox-search__shortcut { position: absolute; right: 10px; top: 50%; transform: translateY(-50%); color: var(--color-text-muted); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; line-height: 22px; pointer-events: none; }
.toolbox-page.toolbox-directory .toolbox-view-controls { display: flex; flex: none; align-items: center; gap: 12px; }
.toolbox-page.toolbox-directory .toolbox-sort { display: block; width: 156px; min-width: 0; padding: 0; border: 0; border-radius: 0; background: transparent; box-shadow: none; }
.toolbox-page.toolbox-directory .toolbox-sort :deep(.select-trigger) { min-height: 38px; }
.toolbox-page.toolbox-directory .toolbox-view-toggle { display: inline-flex; flex: none; gap: 3px; padding: 3px; border: 0; border-radius: 10px; background: var(--color-surface-soft); box-shadow: none; }
.toolbox-page.toolbox-directory .toolbox-view-toggle button { display: grid; width: 32px; min-height: 32px; place-items: center; border: 0; border-radius: 7px; background: transparent; color: var(--color-text-secondary); transition: color 160ms, background-color 160ms; }
.toolbox-page.toolbox-directory .toolbox-view-toggle button.is-active { background: var(--color-primary-soft); color: var(--color-primary); }
.toolbox-page.toolbox-directory .toolbox-about { margin-top: 12px; }
.toolbox-page.toolbox-directory .toolbox-about summary { display: flex; width: fit-content; max-width: 100%; min-height: 28px; align-items: center; gap: 7px; list-style: none; color: var(--color-text-secondary); font-size: 12px; line-height: 20px; cursor: pointer; }
.toolbox-page.toolbox-directory .toolbox-about summary::-webkit-details-marker { display: none; }
.toolbox-page.toolbox-directory .toolbox-about summary > svg { flex: none; }
.toolbox-page.toolbox-directory .toolbox-about summary > svg:last-child { color: var(--color-text-muted); transition: transform 160ms; }
.toolbox-page.toolbox-directory .toolbox-about[open] summary > svg:last-child { transform: rotate(180deg); }
.toolbox-page.toolbox-directory .toolbox-about-content { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 10px 24px; margin-top: 10px; padding-top: 12px; border-top: 1px solid var(--color-border-subtle); color: var(--color-text-secondary); font-size: 12px; line-height: 22px; }
.toolbox-page.toolbox-directory .toolbox-about-content ul { display: flex; flex-wrap: wrap; gap: 8px 20px; }
.toolbox-page.toolbox-directory .toolbox-about-content li { display: inline-flex; align-items: center; gap: 6px; }
.toolbox-page.toolbox-directory .toolbox-about-content li svg { flex: none; color: var(--color-primary); }
.toolbox-page.toolbox-directory .toolbox-directory-layout { display: grid; min-width: 0; grid-template-columns: 216px minmax(0, 1fr); align-items: start; gap: 24px; }
.toolbox-page.toolbox-directory .toolbox-categories { min-width: 0; }
.toolbox-page.toolbox-directory .toolbox-categories > h2 { margin-bottom: 12px; color: var(--color-text-secondary); font-size: 12px; font-weight: 500; line-height: 22px; }
.toolbox-page.toolbox-directory .toolbox-filter-strip { display: flex; flex-direction: column; flex-wrap: nowrap; gap: 6px; margin: 0; }
.toolbox-page.toolbox-directory .tool-filter { display: flex; width: 100%; min-width: 0; align-items: flex-start; gap: 9px; min-height: 56px; padding: 10px; border: 1px solid transparent; border-radius: 10px; background: transparent; color: var(--color-text-secondary); text-align: left; box-shadow: none; transition: color 160ms, border-color 160ms, background-color 160ms; }
.toolbox-page.toolbox-directory .tool-filter > svg { flex: none; margin-top: 3px; }
.toolbox-page.toolbox-directory .tool-filter-copy { min-width: 0; flex: 1; }
.toolbox-page.toolbox-directory .tool-filter-copy strong { display: block; font-size: 13px; font-weight: 550; line-height: 22px; }
.toolbox-page.toolbox-directory .tool-filter-copy small { display: block; margin-top: 2px; color: var(--color-text-muted); font-size: 12px; font-weight: 400; line-height: 20px; }
.toolbox-page.toolbox-directory .tool-filter-count { flex: none; min-width: 24px; text-align: right; font-size: 12px; font-variant-numeric: tabular-nums; line-height: 22px; }
.toolbox-page.toolbox-directory .tool-filter:hover { color: var(--color-text-primary); background: var(--color-surface-soft); transform: none; }
.toolbox-page.toolbox-directory .tool-filter-active, .toolbox-page.toolbox-directory .tool-filter-active:hover { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); box-shadow: none; }
.toolbox-page.toolbox-directory .toolbox-catalog { min-width: 0; margin: 0; }
.toolbox-page.toolbox-directory .toolbox-catalog__header { display: flex; min-width: 0; flex-direction: row; align-items: flex-start; justify-content: space-between; gap: 16px; margin-bottom: 16px; }
.toolbox-page.toolbox-directory .toolbox-catalog-heading { min-width: 0; }
.toolbox-page.toolbox-directory .toolbox-catalog-title-row { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.toolbox-page.toolbox-directory .toolbox-catalog-title-row h2 { font-size: 17px; font-weight: 650; line-height: 26px; }
.toolbox-page.toolbox-directory .toolbox-result-count { color: var(--color-text-muted); font-size: 12px; font-variant-numeric: tabular-nums; line-height: 22px; }
.toolbox-page.toolbox-directory .toolbox-catalog-heading > p { margin-top: 4px; color: var(--color-text-secondary); font-size: 13px; line-height: 22px; overflow-wrap: anywhere; }
.toolbox-page.toolbox-directory .toolbox-reset { display: inline-flex; min-height: 32px; flex: none; align-items: center; gap: 6px; color: var(--color-primary); font-size: 12px; line-height: 20px; }
.toolbox-page.toolbox-directory .toolbox-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr)); gap: 12px; }
.toolbox-page.toolbox-directory .tool-card { position: relative; display: flex; min-width: 0; min-height: 160px; align-items: flex-start; gap: 12px; padding: 18px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); color: var(--color-text-primary); box-shadow: var(--shadow-xs); text-decoration: none; transition: border-color 180ms, box-shadow 180ms, transform 180ms; }
.toolbox-page.toolbox-directory .tool-card-icon { display: grid; width: 36px; height: 36px; flex: none; place-items: center; border: 0; border-radius: 10px; background: var(--color-primary-soft); color: var(--color-primary); box-shadow: none; }
.toolbox-page.toolbox-directory .tool-card-copy { display: flex; min-width: 0; flex: 1; align-self: stretch; flex-direction: column; align-items: flex-start; }
.toolbox-page.toolbox-directory .tool-card-copy > strong { padding-right: 18px; font-size: 14px; font-weight: 600; line-height: 23px; overflow-wrap: anywhere; }
.toolbox-page.toolbox-directory .tool-card-description { display: block; min-height: 0; margin-top: 7px; overflow: visible; color: var(--color-text-secondary); font-size: 13px; line-height: 23px; overflow-wrap: anywhere; -webkit-line-clamp: unset; }
.toolbox-page.toolbox-directory .tool-card-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-top: auto; padding-top: 14px; }
.toolbox-page.toolbox-directory .tool-card-tags > span { display: inline-flex; min-height: 22px; align-items: center; gap: 4px; padding: 1px 6px; border: 0; border-radius: 5px; background: var(--color-surface-soft); color: var(--color-text-muted); font-size: 12px; font-weight: 400; line-height: 20px; white-space: nowrap; }
.toolbox-page.toolbox-directory .tool-card-tags .tool-card-tech { font-family: var(--font-mono, ui-monospace, monospace); }
.toolbox-page.toolbox-directory .tool-card-arrow { position: absolute; right: 16px; top: 22px; display: grid; place-items: center; color: var(--color-text-muted); transition: color 180ms, transform 180ms; }
.toolbox-page.toolbox-directory .toolbox-grid--list { grid-template-columns: minmax(0, 1fr); gap: 8px; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card { min-height: 86px; align-items: center; padding: 16px 42px 16px 18px; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-copy { display: grid; grid-template-columns: minmax(160px, .75fr) minmax(0, 1fr) auto; align-items: center; gap: 16px; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-copy > strong { padding: 0; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-description { margin: 0; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-tags { justify-content: flex-end; max-width: 190px; margin: 0; padding: 0; }
.toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-arrow { top: 50%; transform: translateY(-50%); }
.toolbox-page.toolbox-directory .tool-empty-state { display: flex; min-height: 280px; flex-direction: column; align-items: center; justify-content: center; padding: 32px 20px; border: 1px dashed var(--color-border-strong); border-radius: 14px; background: var(--color-surface); text-align: center; }
.toolbox-page.toolbox-directory .tool-empty-state__icon { display: grid; width: 48px; height: 48px; margin-bottom: 14px; place-items: center; border-radius: 14px; background: var(--color-surface-soft); color: var(--color-text-secondary); }
.toolbox-page.toolbox-directory .tool-empty-state h3 { font-size: 16px; font-weight: 600; line-height: 24px; }
.toolbox-page.toolbox-directory .tool-empty-state > p { max-width: 46ch; margin-top: 6px; color: var(--color-text-secondary); font-size: 13px; line-height: 23px; overflow-wrap: anywhere; }
.toolbox-page.toolbox-directory .tool-empty-state__label { margin-top: 18px; color: var(--color-text-muted); font-size: 12px; line-height: 20px; }
.toolbox-page.toolbox-directory .tool-empty-state__suggestions { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; margin-top: 8px; }
.toolbox-page.toolbox-directory .tool-empty-state__suggestions button { min-height: 32px; padding: 5px 9px; border-radius: 7px; background: var(--color-surface-soft); color: var(--color-primary); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; line-height: 22px; }
.toolbox-page.toolbox-directory .tool-empty-state__actions { display: flex; flex-wrap: wrap; justify-content: center; gap: 10px; margin-top: 20px; }
.toolbox-page.toolbox-directory .tool-empty-action { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 6px; }
.toolbox-page.toolbox-directory .tool-back-link { display: inline-flex; min-height: 36px; align-items: center; gap: 6px; margin-bottom: 16px; color: var(--color-primary); font-size: 14px; }
.toolbox-page.toolbox-directory .tool-loading { padding: 24px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); color: var(--color-text-secondary); }
.toolbox-page.toolbox-directory .tool-invalid-route { display: flex; min-height: 280px; flex-direction: column; align-items: center; justify-content: center; gap: 14px; padding: 24px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); }
.toolbox-page.toolbox-directory .tool-invalid-route h1 { font-size: 24px; font-weight: 650; }
.toolbox-page.toolbox-directory .tool-invalid-route p { color: var(--color-text-secondary); }
.toolbox-page.toolbox-directory :is(a, button, summary):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .toolbox-page.toolbox-directory .toolbox-working-toolbar::before { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(var(--glass-blur)); backdrop-filter: blur(var(--glass-blur)); }
}
@media (hover: hover) and (pointer: fine) {
  .toolbox-page.toolbox-directory .tool-card:hover { border-color: var(--color-primary-border); box-shadow: var(--shadow-sm); transform: translateY(-2px); }
  .toolbox-page.toolbox-directory .tool-card:hover .tool-card-arrow { color: var(--color-primary); transform: translateX(2px); }
  .toolbox-page.toolbox-directory .toolbox-grid--list .tool-card:hover .tool-card-arrow { transform: translate(2px, -50%); }
}
@media (max-width: 1439px) {
  .toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-copy { grid-template-columns: minmax(0, 1fr); gap: 5px; }
  .toolbox-page.toolbox-directory .toolbox-grid--list .tool-card-tags { justify-content: flex-start; max-width: none; padding-top: 5px; }
}
@media (max-width: 1100px) {
  .toolbox-page.toolbox-directory .toolbox-directory-layout { grid-template-columns: minmax(0, 1fr); gap: 20px; }
  .toolbox-page.toolbox-directory .toolbox-categories > h2 { margin-bottom: 8px; }
  .toolbox-page.toolbox-directory .toolbox-filter-strip { flex-direction: row; flex-wrap: wrap; gap: 8px; }
  .toolbox-page.toolbox-directory .tool-filter { width: auto; min-height: 36px; align-items: center; gap: 7px; padding: 6px 10px; }
  .toolbox-page.toolbox-directory .tool-filter > svg { margin-top: 0; }
  .toolbox-page.toolbox-directory .tool-filter-copy strong { font-size: 13px; font-weight: 500; }
  .toolbox-page.toolbox-directory .tool-filter-copy small { display: none; }
  .toolbox-page.toolbox-directory .tool-filter-count { min-width: 0; line-height: 22px; }
}
@media (max-width: 767px) {
  .toolbox-page.toolbox-directory .toolbox-heading { flex-direction: column; gap: 10px; }
  .toolbox-page.toolbox-directory .toolbox-summary { justify-content: flex-start; max-width: none; padding-top: 0; }
  .toolbox-page.toolbox-directory .toolbox-toolbar-row { flex-wrap: wrap; gap: 12px; }
  .toolbox-page.toolbox-directory .toolbox-search { flex-basis: 100%; }
  .toolbox-page.toolbox-directory .toolbox-view-controls { width: 100%; justify-content: space-between; }
  .toolbox-page.toolbox-directory .toolbox-sort { width: min(240px, 70%); }
  .toolbox-page.toolbox-directory .toolbox-grid { grid-template-columns: repeat(auto-fill, minmax(min(100%, 240px), 1fr)); }
  .toolbox-page.toolbox-directory .toolbox-grid--list { grid-template-columns: minmax(0, 1fr); }
  .toolbox-page.toolbox-directory .toolbox-catalog__header { gap: 10px; }
  .toolbox-page.toolbox-directory .toolbox-reset { min-height: 36px; }
}
@media (max-width: 479px) {
  .toolbox-page.toolbox-directory .toolbox-working-toolbar { padding: 14px; }
  .toolbox-page.toolbox-directory .toolbox-search input { padding-right: 42px; }
  .toolbox-page.toolbox-directory .toolbox-search__shortcut { display: none; }
  .toolbox-page.toolbox-directory .toolbox-grid, .toolbox-page.toolbox-directory .toolbox-grid--list { grid-template-columns: minmax(0, 1fr); }
  .toolbox-page.toolbox-directory .tool-card { min-height: 146px; padding: 16px; }
  .toolbox-page.toolbox-directory .toolbox-grid--list .tool-card { padding: 16px 36px 16px 16px; }
  .toolbox-page.toolbox-directory .tool-card-arrow { right: 14px; top: 20px; }
  .toolbox-page.toolbox-directory .tool-empty-state { padding: 24px 16px; }
}
@media (max-width: 639px), (pointer: coarse) {
  .toolbox-page.toolbox-directory .toolbox-search input, .toolbox-page.toolbox-directory .toolbox-sort :deep(.select-trigger), .toolbox-page.toolbox-directory .tool-filter, .toolbox-page.toolbox-directory .toolbox-view-toggle button, .toolbox-page.toolbox-directory .toolbox-search__clear, .toolbox-page.toolbox-directory .toolbox-reset, .toolbox-page.toolbox-directory .tool-empty-state__suggestions button, .toolbox-page.toolbox-directory .tool-empty-action { min-height: 40px; }
  .toolbox-page.toolbox-directory .toolbox-search__clear { width: 40px; }
  .toolbox-page.toolbox-directory .toolbox-view-toggle button { width: 40px; }
  .toolbox-page.toolbox-directory .toolbox-about summary { min-height: 40px; }
}
@media (prefers-reduced-motion: reduce) {
  .toolbox-page.toolbox-directory :is(a, button, input, summary, svg) { transition: none; }
  .toolbox-page.toolbox-directory .tool-card:hover, .toolbox-page.toolbox-directory .tool-card:hover .tool-card-arrow { transform: none; }
  .toolbox-page.toolbox-directory .toolbox-grid--list .tool-card:hover .tool-card-arrow { transform: translateY(-50%); }
}
@media (prefers-reduced-transparency: reduce) {
  .toolbox-page.toolbox-directory .toolbox-working-toolbar::before { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}
@media (forced-colors: active) {
  .toolbox-page.toolbox-directory .tool-card, .toolbox-page.toolbox-directory .toolbox-working-toolbar, .toolbox-page.toolbox-directory .tool-empty-state { border-color: CanvasText; box-shadow: none; }
  .toolbox-page.toolbox-directory .toolbox-working-toolbar::before { background: Canvas; -webkit-backdrop-filter: none; backdrop-filter: none; }
  .toolbox-page.toolbox-directory .tool-filter[aria-pressed='true'], .toolbox-page.toolbox-directory .toolbox-view-toggle button[aria-pressed='true'] { outline: 1px solid Highlight; outline-offset: -3px; }
  .toolbox-page.toolbox-directory :is(a, button, input, summary):focus-visible { outline-color: Highlight; }
}
</style>
