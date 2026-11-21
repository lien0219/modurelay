<template>
  <AppLayout>
    <div class="console-data-page console-admin-page console-admin-resources w-full min-w-0 space-y-5">
      <header class="console-data-heading console-admin-heading">
        <div class="min-w-0">
          <h1 class="console-data-title text-2xl font-semibold text-gray-900 dark:text-white">{{ t('admin.resourceCenter.title') }}</h1>
          <p class="console-data-description mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.resourceCenter.description') }}</p>
        </div>
        <div class="resource-heading-actions">
          <RouterLink to="/resource-center" class="btn btn-primary inline-flex items-center gap-2">
            <Icon name="chatBubble" size="sm" aria-hidden="true" />{{ t('admin.resourceCenter.openForum') }}
          </RouterLink>
          <button type="button" class="btn btn-secondary inline-flex items-center gap-2" @click="refreshAll">
            <Icon name="refresh" size="sm" aria-hidden="true" />{{ t('admin.resourceCenter.refresh') }}
          </button>
        </div>
      </header>

      <form class="resource-settings card" :aria-busy="saving" @submit.prevent="saveConfig">
        <div class="resource-settings-fields">
          <div class="resource-settings-rules">
            <label class="resource-setting-control">
              <input v-model="config.enabled" type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" />
              <span class="min-w-0"><span class="resource-field-title">{{ t('admin.resourceCenter.enabled') }}</span><span class="resource-field-hint">{{ t('admin.resourceCenter.enabledHint') }}</span></span>
            </label>
            <label class="resource-setting-control">
              <input v-model="config.forbid_urls" type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" />
              <span class="min-w-0"><span class="resource-field-title">{{ t('admin.resourceCenter.forbidUrls') }}</span><span class="resource-field-hint">{{ t('admin.resourceCenter.forbidUrlsHint') }}</span></span>
            </label>
          </div>
          <label class="resource-settings-words">
            <span class="resource-field-title">{{ t('admin.resourceCenter.bannedWords') }}</span>
            <span class="resource-field-hint">{{ t('admin.resourceCenter.bannedWordsHint') }}</span>
            <textarea v-model="bannedWordsText" rows="5" class="form-input mt-3 w-full resize-y" />
          </label>
        </div>
        <div class="resource-settings-actions"><button type="submit" class="btn btn-primary" :disabled="saving">{{ saving ? t('common.saving') : t('admin.resourceCenter.save') }}</button></div>
      </form>

      <ModerationSection
        :title="t('admin.resourceCenter.posts')"
        :loading="postsLoading"
        :empty="!posts.length"
        :page="postsPage"
        :selected-count="selectedPosts.size"
        @search="searchPosts"
        @page="changePostsPage"
        @batch-delete="batchRemovePosts"
      >
        <template #filters>
          <label class="resource-filter-field resource-filter-keyword"><span>{{ t('admin.resourceCenter.keyword') }}</span><input v-model="postFilters.query" type="search" class="form-input w-full" :placeholder="t('resourceCenter.searchPlaceholder')" @keyup.enter="searchPosts" /></label>
          <label class="resource-filter-field"><span>{{ t('admin.resourceCenter.startDate') }}</span><input v-model="postFilters.start" type="date" class="form-input w-full" /></label>
          <label class="resource-filter-field"><span>{{ t('admin.resourceCenter.endDate') }}</span><input v-model="postFilters.end" type="date" class="form-input w-full" /></label>
        </template>
        <template #select-all>
          <input type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" :checked="allPostsSelected" :aria-label="t('admin.resourceCenter.selectPage')" @change="toggleAllPosts" />
        </template>
        <article v-for="post in posts" :key="post.id" class="resource-moderation-record">
          <input v-if="post.status !== 'deleted'" type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" :checked="selectedPosts.has(post.id)" :aria-label="`${t('admin.resourceCenter.selectPage')}: ${post.title}`" @change="toggleSelection(selectedPosts, post.id)" />
          <span v-else class="resource-checkbox-placeholder" aria-hidden="true" />
          <div class="resource-record-content">
            <RouterLink :to="`/resource-center/posts/${post.id}`" class="resource-record-title">{{ post.title }}</RouterLink>
            <div class="resource-record-meta">
              <span>{{ post.category.name }}</span><span>{{ post.author.username }}</span><span>{{ post.author.role === 'admin' ? t('resourceCenter.official') : t('resourceCenter.member') }}</span><span>{{ formatDate(post.created_at) }}</span>
              <span v-if="post.status === 'deleted'" class="badge badge-danger">{{ t('admin.resourceCenter.deleted') }}</span>
            </div>
          </div>
          <button v-if="post.status !== 'deleted'" type="button" class="resource-delete-action" :title="t('admin.resourceCenter.deletePost')" :aria-label="t('admin.resourceCenter.deletePost')" @click="removePost(post)"><Icon name="trash" size="sm" aria-hidden="true" /></button>
        </article>
      </ModerationSection>

      <ModerationSection
        :title="t('admin.resourceCenter.comments')"
        :loading="commentsLoading"
        :empty="!comments.length"
        :page="commentsPage"
        :selected-count="selectedComments.size"
        @search="searchComments"
        @page="changeCommentsPage"
        @batch-delete="batchRemoveComments"
      >
        <template #filters>
          <label class="resource-filter-field resource-filter-keyword"><span>{{ t('admin.resourceCenter.keyword') }}</span><input v-model="commentFilters.query" type="search" class="form-input w-full" :placeholder="t('resourceCenter.searchPlaceholder')" @keyup.enter="searchComments" /></label>
          <label class="resource-filter-field"><span>{{ t('admin.resourceCenter.startDate') }}</span><input v-model="commentFilters.start" type="date" class="form-input w-full" /></label>
          <label class="resource-filter-field"><span>{{ t('admin.resourceCenter.endDate') }}</span><input v-model="commentFilters.end" type="date" class="form-input w-full" /></label>
        </template>
        <template #select-all>
          <input type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" :checked="allCommentsSelected" :aria-label="t('admin.resourceCenter.selectPage')" @change="toggleAllComments" />
        </template>
        <article v-for="comment in comments" :key="comment.id" class="resource-moderation-record">
          <input v-if="comment.status !== 'deleted'" type="checkbox" class="resource-checkbox h-4 w-4 rounded border-gray-300 text-primary-600" :checked="selectedComments.has(comment.id)" :aria-label="`${t('admin.resourceCenter.selectPage')}: ${comment.author.username}`" @change="toggleSelection(selectedComments, comment.id)" />
          <span v-else class="resource-checkbox-placeholder" aria-hidden="true" />
          <div class="resource-record-content">
            <div class="resource-record-meta">
              <span class="resource-record-author">{{ comment.author.username }}</span><span>{{ comment.author.role === 'admin' ? t('resourceCenter.official') : t('resourceCenter.member') }}</span><span>{{ formatDate(comment.created_at) }}</span>
              <span v-if="comment.status === 'deleted'" class="badge badge-danger">{{ t('admin.resourceCenter.deleted') }}</span>
            </div>
            <RouterLink :to="`/resource-center/posts/${comment.post_id}`" class="resource-record-post">{{ comment.post_title || `#${comment.post_id}` }}</RouterLink>
            <ResourceRichContent class="resource-record-body" :content="comment.content" />
          </div>
          <button v-if="comment.status !== 'deleted'" type="button" class="resource-delete-action" :title="t('admin.resourceCenter.deleteComment')" :aria-label="t('admin.resourceCenter.deleteComment')" @click="removeComment(comment)"><Icon name="trash" size="sm" aria-hidden="true" /></button>
        </article>
      </ModerationSection>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineComponent, h, onMounted, reactive, ref, type PropType } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import ResourceRichContent from '@/components/resource/ResourceRichContent.vue'
import adminResourceAPI from '@/api/admin/resourceCenter'
import { useAppStore } from '@/stores/app'
import type { ResourceCenterConfig, ResourceComment, ResourcePageInfo, ResourcePost } from '@/types'

const { t, locale } = useI18n()
const appStore = useAppStore()
const emptyPage = (): ResourcePageInfo => ({ page: 1, page_size: 10, total: 0, has_more: false })

const ModerationSection = defineComponent({
  props: { title: { type: String, required: true }, loading: Boolean, empty: Boolean, page: { type: Object as PropType<ResourcePageInfo>, required: true }, selectedCount: { type: Number, required: true } },
  emits: ['search', 'page', 'batch-delete'],
  setup(props, { slots, emit }) {
    return () => h('section', { class: 'resource-moderation card', 'aria-label': props.title, 'aria-busy': props.loading }, [
      h('div', { class: 'resource-moderation-header' }, [
        h('h2', { class: 'resource-moderation-title' }, props.title),
        h('span', { class: 'resource-moderation-count' }, String(props.page.total)),
      ]),
      h('div', { class: 'resource-moderation-filters' }, [slots.filters?.(), h('button', { type: 'button', class: 'btn btn-primary resource-moderation-search', onClick: () => emit('search') }, [h(Icon, { name: 'search', size: 'sm', 'aria-hidden': true }), t('admin.resourceCenter.search')])]),
      h('div', { class: 'resource-moderation-selection' }, [
        h('label', { class: 'resource-moderation-select-page' }, [slots['select-all']?.(), h('span', t('admin.resourceCenter.selectPage'))]),
        props.selectedCount ? h('button', { type: 'button', class: 'btn btn-secondary resource-moderation-batch', onClick: () => emit('batch-delete') }, `${t('admin.resourceCenter.batchDelete')} (${props.selectedCount})`) : null,
      ]),
      props.loading ? h('div', { class: 'resource-moderation-empty', role: 'status' }, [h('span', { class: 'resource-moderation-spinner h-5 w-5 animate-spin rounded-full border-2 border-primary-500 border-t-transparent', 'aria-hidden': true }), t('common.loading')]) : props.empty ? h('div', { class: 'resource-moderation-empty', role: 'status' }, t('admin.resourceCenter.noResults')) : h('div', { class: 'resource-moderation-list' }, slots.default?.()),
      props.page.total ? h(Pagination, { page: props.page.page, total: props.page.total, pageSize: props.page.page_size, showPageSizeSelector: false, 'onUpdate:page': (page: number) => emit('page', page) }) : null,
    ])
  },
})

const config = reactive<ResourceCenterConfig>({ enabled: true, forbid_urls: false, banned_words: [] })
const bannedWordsText = ref('')
const saving = ref(false)
const posts = ref<ResourcePost[]>([])
const postsPage = ref<ResourcePageInfo>(emptyPage())
const postsLoading = ref(true)
const comments = ref<ResourceComment[]>([])
const commentsPage = ref<ResourcePageInfo>(emptyPage())
const commentsLoading = ref(true)
const postFilters = reactive({ query: '', start: '', end: '' })
const commentFilters = reactive({ query: '', start: '', end: '' })
const selectedPosts = reactive(new Set<number>())
const selectedComments = reactive(new Set<number>())
const allPostsSelected = computed(() => posts.value.some(item => item.status !== 'deleted') && posts.value.filter(item => item.status !== 'deleted').every(item => selectedPosts.has(item.id)))
const allCommentsSelected = computed(() => comments.value.some(item => item.status !== 'deleted') && comments.value.filter(item => item.status !== 'deleted').every(item => selectedComments.has(item.id)))

function formatDate(value: string): string { return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value)) }
function apiError(error: unknown): string { return String((error as { message?: string })?.message || t('common.unknownError')) }
function dateParams(start: string, end: string): { start_at?: string; end_at?: string } {
  const params: { start_at?: string; end_at?: string } = {}
  if (start) params.start_at = new Date(`${start}T00:00:00`).toISOString()
  if (end) { const value = new Date(`${end}T00:00:00`); value.setDate(value.getDate() + 1); params.end_at = value.toISOString() }
  return params
}
function toggleSelection(target: Set<number>, id: number): void { target.has(id) ? target.delete(id) : target.add(id) }
function toggleAllPosts(): void { allPostsSelected.value ? selectedPosts.clear() : posts.value.filter(item => item.status !== 'deleted').forEach(item => selectedPosts.add(item.id)) }
function toggleAllComments(): void { allCommentsSelected.value ? selectedComments.clear() : comments.value.filter(item => item.status !== 'deleted').forEach(item => selectedComments.add(item.id)) }

async function loadConfig(): Promise<void> { try { const data = await adminResourceAPI.getConfig(); Object.assign(config, data); bannedWordsText.value = data.banned_words.join('\n') } catch (error) { appStore.showError(apiError(error)) } }
async function loadPosts(page = postsPage.value.page): Promise<void> { postsLoading.value = true; selectedPosts.clear(); try { const result = await adminResourceAPI.listPosts({ q: postFilters.query.trim() || undefined, sort: 'latest', ...dateParams(postFilters.start, postFilters.end), page, page_size: 10 }); posts.value = result.items; postsPage.value = result } catch (error) { appStore.showError(apiError(error)) } finally { postsLoading.value = false } }
async function loadComments(page = commentsPage.value.page): Promise<void> { commentsLoading.value = true; selectedComments.clear(); try { const result = await adminResourceAPI.listAllComments({ q: commentFilters.query.trim() || undefined, ...dateParams(commentFilters.start, commentFilters.end), page, page_size: 10 }); comments.value = result.items; commentsPage.value = result } catch (error) { appStore.showError(apiError(error)) } finally { commentsLoading.value = false } }
function searchPosts(): void { void loadPosts(1) }
function searchComments(): void { void loadComments(1) }
function changePostsPage(page: number): void { void loadPosts(page) }
function changeCommentsPage(page: number): void { void loadComments(page) }
async function refreshAll(): Promise<void> { await Promise.all([loadConfig(), loadPosts(), loadComments()]) }
async function saveConfig(): Promise<void> { saving.value = true; try { const data = await adminResourceAPI.updateConfig({ enabled: config.enabled, forbid_urls: config.forbid_urls, banned_words: bannedWordsText.value.split(/\r?\n/).map(item => item.trim()).filter(Boolean) }); Object.assign(config, data); bannedWordsText.value = data.banned_words.join('\n'); appStore.showSuccess(t('admin.resourceCenter.saved')) } catch (error) { appStore.showError(apiError(error)) } finally { saving.value = false } }
async function removePost(post: ResourcePost): Promise<void> { if (!window.confirm(t('admin.resourceCenter.confirmDeletePost'))) return; try { await adminResourceAPI.deletePost(post.id); appStore.showSuccess(t('common.deleted')); await loadPosts() } catch (error) { appStore.showError(apiError(error)) } }
async function removeComment(comment: ResourceComment): Promise<void> { if (!window.confirm(t('admin.resourceCenter.confirmDeleteComment'))) return; try { await adminResourceAPI.deleteComment(comment.id); appStore.showSuccess(t('common.deleted')); await loadComments() } catch (error) { appStore.showError(apiError(error)) } }
async function batchRemovePosts(): Promise<void> { const ids = [...selectedPosts]; if (!ids.length || !window.confirm(t('admin.resourceCenter.confirmBatchDelete', { count: ids.length }))) return; try { const result = await adminResourceAPI.batchDeletePosts(ids); appStore.showSuccess(t('admin.resourceCenter.batchDeleted', { count: result.deleted })); await loadPosts() } catch (error) { appStore.showError(apiError(error)) } }
async function batchRemoveComments(): Promise<void> { const ids = [...selectedComments]; if (!ids.length || !window.confirm(t('admin.resourceCenter.confirmBatchDelete', { count: ids.length }))) return; try { const result = await adminResourceAPI.batchDeleteComments(ids); appStore.showSuccess(t('admin.resourceCenter.batchDeleted', { count: result.deleted })); await loadComments() } catch (error) { appStore.showError(apiError(error)) } }

onMounted(() => { void refreshAll() })
</script>

<style scoped>
.console-admin-resources { max-width: none; }
.resource-heading-actions { display: flex; min-width: 0; flex-wrap: wrap; gap: 8px; }
.resource-heading-actions .btn { min-height: 40px; white-space: nowrap; }
.resource-settings { overflow: hidden; }
.resource-settings-fields { display: grid; min-width: 0; gap: 20px; padding: 20px; }
.resource-settings-rules { min-width: 0; }
.resource-setting-control { display: flex; min-height: 84px; align-items: flex-start; gap: 12px; padding-block: 14px; cursor: pointer; }
.resource-setting-control + .resource-setting-control { border-top: 1px solid var(--color-border-subtle); }
.resource-setting-control .resource-checkbox { margin-top: 3px; }
.resource-field-title { display: block; color: var(--color-text-primary); font-size: 14px; font-weight: 600; line-height: 1.5; }
.resource-field-hint { display: block; margin-top: 5px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.65; overflow-wrap: anywhere; }
.resource-settings-words { display: block; min-width: 0; }
.resource-settings-words textarea { display: block; min-height: 124px; max-width: 100%; }
.resource-settings-actions { display: flex; justify-content: flex-end; padding: 14px 20px; border-top: 1px solid var(--color-border-subtle); background: var(--color-surface-soft); }
.resource-settings-actions .btn { min-width: 112px; min-height: 40px; }
.resource-checkbox { flex: 0 0 16px; accent-color: var(--color-primary); }
.resource-checkbox-placeholder { width: 16px; }

.resource-moderation { min-width: 0; overflow: hidden; }
.resource-moderation :deep(.resource-moderation-header) { display: flex; min-width: 0; align-items: center; gap: 10px; padding: 18px 20px; border-bottom: 1px solid var(--color-border-subtle); }
.resource-moderation :deep(.resource-moderation-title) { min-width: 0; margin: 0; color: var(--color-text-primary); font-size: 16px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.resource-moderation :deep(.resource-moderation-count) { display: inline-flex; min-width: 28px; align-items: center; justify-content: center; padding: 2px 8px; border: 1px solid var(--color-border-subtle); border-radius: 8px; color: var(--color-text-secondary); background: var(--color-surface-soft); font-size: 12px; font-variant-numeric: tabular-nums; }
.resource-moderation :deep(.resource-moderation-filters) { display: grid; min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: end; gap: 12px; padding: 16px 20px; border-bottom: 1px solid var(--color-border-subtle); }
.resource-filter-field { display: flex; min-width: 0; flex-direction: column; gap: 6px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.5; }
.resource-filter-field input { width: 100%; min-width: 0; max-width: 100%; height: 42px; min-height: 42px; }
.resource-filter-keyword { grid-column: 1 / -1; }
.resource-moderation :deep(.resource-moderation-search) { grid-column: 1 / -1; height: 42px; min-height: 42px; white-space: nowrap; }
.resource-moderation :deep(.resource-moderation-selection) { display: flex; min-height: 60px; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; padding: 10px 20px; border-bottom: 1px solid var(--color-border-subtle); background: var(--color-surface-soft); }
.resource-moderation :deep(.resource-moderation-select-page) { display: inline-flex; min-height: 36px; min-width: 0; align-items: center; gap: 12px; color: var(--color-text-secondary); font-size: 12px; cursor: pointer; }
.resource-moderation :deep(.resource-moderation-batch) { min-height: 36px; color: var(--color-danger); white-space: nowrap; }
.resource-moderation :deep(.resource-moderation-empty) { display: flex; min-height: 144px; align-items: center; justify-content: center; gap: 10px; padding: 28px 20px; color: var(--color-text-secondary); font-size: 14px; text-align: center; }
.resource-moderation-record { display: grid; min-width: 0; grid-template-columns: 16px minmax(0, 1fr) 36px; align-items: start; gap: 12px; padding: 18px 20px; }
.resource-moderation-record + .resource-moderation-record { border-top: 1px solid var(--color-border-subtle); }
.resource-moderation-record > .resource-checkbox { margin-top: 4px; }
.resource-record-content { min-width: 0; }
.resource-record-title { color: var(--color-text-primary); font-size: 14px; font-weight: 600; line-height: 1.65; overflow-wrap: anywhere; }
.resource-record-title:hover { color: var(--color-primary); }
.resource-record-meta { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 6px 12px; margin-top: 5px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.6; }
.resource-record-meta > span { min-width: 0; overflow-wrap: anywhere; }
.resource-record-author { color: var(--color-text-primary); font-weight: 500; }
.resource-record-post { display: block; margin-top: 7px; color: var(--color-primary); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.resource-record-post:hover { text-decoration: underline; }
.resource-record-body { margin-top: 8px; overflow-wrap: anywhere; }
.resource-delete-action { display: inline-flex; width: 36px; min-height: 36px; align-items: center; justify-content: center; margin-top: -6px; border: 1px solid transparent; border-radius: 10px; color: var(--color-text-secondary); background: transparent; transition: color 140ms ease, border-color 140ms ease, background-color 140ms ease; }
.resource-delete-action:hover { color: var(--color-danger); border-color: var(--color-danger-border); background: var(--color-danger-soft); }
.console-admin-resources :is(button, a, input, textarea):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.resource-moderation :deep(button:focus-visible) { outline: 2px solid var(--color-primary); outline-offset: 3px; }

@media (min-width: 768px) {
  .resource-moderation :deep(.resource-moderation-filters) { grid-template-columns: minmax(0, 1fr) minmax(132px, 0.45fr) minmax(132px, 0.45fr) auto; }
  .resource-filter-keyword { grid-column: auto; }
  .resource-moderation :deep(.resource-moderation-search) { grid-column: auto; }
}

@media (min-width: 1024px) {
  .resource-settings-fields { grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.3fr); gap: 28px; }
  .resource-settings-rules { padding-right: 28px; border-right: 1px solid var(--color-border-subtle); }
}

@media (max-width: 639px) {
  .resource-heading-actions { width: 100%; }
  .resource-heading-actions .btn { flex: 1 1 auto; }
  .resource-settings-fields { gap: 16px; padding: 16px; }
  .resource-settings-actions { padding: 12px 16px; }
  .resource-settings-actions .btn { width: 100%; }
  .resource-moderation :deep(.resource-moderation-header) { padding: 16px; }
  .resource-moderation :deep(.resource-moderation-filters) { padding: 16px; }
  .resource-moderation :deep(.resource-moderation-selection) { padding: 10px 16px; }
  .resource-moderation-record { gap: 10px; padding: 16px; }
}

@media (pointer: coarse) {
  .resource-heading-actions .btn,
  .resource-settings-actions .btn,
  .resource-filter-field input,
  .resource-moderation :deep(.resource-moderation-search),
  .resource-moderation :deep(.resource-moderation-batch),
  .resource-moderation :deep(.resource-moderation-select-page) { min-height: 44px; }
  .resource-filter-field input,
  .resource-moderation :deep(.resource-moderation-search) { height: 44px; }
  .resource-delete-action { width: 44px; min-height: 44px; }
  .resource-moderation-record { grid-template-columns: 16px minmax(0, 1fr) 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .resource-delete-action { transition: none; }
  .resource-moderation :deep(.resource-moderation-spinner) { animation: none; }
}
</style>
