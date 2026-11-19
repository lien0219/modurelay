<template>
  <AppLayout>
    <main class="forum-page forum-directory-page console-content-page console-resource-page">
      <div class="forum-shell">
        <section class="forum-hero" aria-labelledby="forum-title">
          <div class="forum-hero__copy">
            <span class="forum-kicker">{{ t('resourceCenter.heroEyebrow') }}</span>
            <h1 id="forum-title">{{ t('resourceCenter.heroTitle') }}</h1>
            <p>{{ t('resourceCenter.heroDescription') }}</p>
          </div>
          <div class="forum-hero__actions">
            <button type="button" class="forum-side-activity" :aria-expanded="notificationOpen" aria-controls="forum-notifications" @click="notificationOpen = !notificationOpen">
              <Icon name="bell" size="sm" aria-hidden="true" />
              <span>{{ t('resourceCenter.notifications') }}</span>
              <span v-if="unreadCount" class="forum-unread-badge">{{ unreadCount }}</span>
            </button>
            <button type="button" class="forum-hero__publish" @click="openComposer">
              <Icon name="plus" size="sm" aria-hidden="true" />{{ t('resourceCenter.newPost') }}
            </button>
          </div>
        </section>

        <section class="forum-disclaimer">
          <Icon name="exclamationTriangle" size="sm" aria-hidden="true" />
          <p>{{ t('resourceCenter.disclaimer') }}</p>
        </section>

        <section v-if="notificationOpen" id="forum-notifications" class="forum-notifications" aria-labelledby="forum-notifications-title">
          <header>
            <h2 id="forum-notifications-title">{{ t('resourceCenter.notifications') }}<span v-if="unreadCount">{{ unreadCount }}</span></h2>
            <div class="forum-notifications__actions">
              <button type="button" :disabled="!unreadCount" @click="markAllRead">{{ t('resourceCenter.markAllRead') }}</button>
              <button type="button" :aria-label="t('resourceCenter.close')" @click="notificationOpen = false"><Icon name="x" size="sm" aria-hidden="true" /></button>
            </div>
          </header>
          <div v-if="notifications.length" class="forum-notifications__list">
            <button v-for="item in notifications" :key="item.id" type="button" class="forum-notification" :class="{ 'is-read': item.read }" @click="openNotification(item)">
              <span class="forum-notification__dot" aria-hidden="true"></span>
              <span>
                <strong>{{ item.kind === 'reply' ? t('resourceCenter.notificationReply', { actor: item.actor.username }) : t('resourceCenter.notificationComment', { actor: item.actor.username }) }}</strong>
                <time :datetime="item.created_at">{{ formatDate(item.created_at) }}</time>
              </span>
              <Icon name="chevronRight" size="sm" aria-hidden="true" />
            </button>
          </div>
          <div v-else class="forum-notifications__empty"><Icon name="bell" size="md" aria-hidden="true" /><span>{{ t('resourceCenter.noNotifications') }}</span></div>
        </section>

        <div class="forum-layout">
          <section class="forum-feed" aria-labelledby="forum-feed-title">
            <div class="forum-controls">
              <nav class="forum-categories" :aria-label="t('resourceCenter.categories')">
                <button type="button" class="forum-category" :class="{ 'is-active': selectedCategory === 0 }" :aria-pressed="selectedCategory === 0" @click="selectCategory(0)">{{ t('resourceCenter.allCategories') }}</button>
                <button v-for="category in categories" :key="category.id" type="button" class="forum-category" :class="{ 'is-active': selectedCategory === category.id }" :aria-pressed="selectedCategory === category.id" @click="selectCategory(category.id)">{{ category.name }}</button>
              </nav>
              <div class="forum-search-row">
                <label class="forum-search">
                  <span class="sr-only">{{ t('resourceCenter.searchPlaceholder') }}</span>
                  <Icon name="search" size="sm" aria-hidden="true" />
                  <input v-model="query" type="search" :placeholder="t('resourceCenter.searchPlaceholder')" @keyup.enter="searchPosts" />
                </label>
                <Select v-model="sortBy" class="forum-sort-control" :aria-label="t('resourceCenter.sortLabel')" @change="searchPosts"
                  :options="[{ value: 'latest', label: t('resourceCenter.latest') }, { value: 'popular', label: t('resourceCenter.popular') }]" />
                <button type="button" class="forum-search-button" @click="searchPosts"><Icon name="search" size="sm" aria-hidden="true" /><span>{{ t('resourceCenter.search') }}</span></button>
              </div>
            </div>

            <div class="forum-feed__heading">
              <h2 id="forum-feed-title">{{ categories.find(category => category.id === selectedCategory)?.name || t('resourceCenter.allCategories') }}</h2>
              <span aria-live="polite">{{ t('resourceCenter.resultCount', { count: postsPage.total }) }}</span>
            </div>

            <div v-if="loading" class="forum-loading" aria-busy="true" :aria-label="t('common.loading')">
              <span v-for="i in 3" :key="i" class="forum-post forum-post--skeleton">
                <span class="forum-skeleton forum-skeleton--tag"></span><span class="forum-skeleton forum-skeleton--title"></span>
                <span class="forum-skeleton forum-skeleton--body"></span><span class="forum-skeleton forum-skeleton--meta"></span>
              </span>
            </div>
            <section v-else-if="!posts.length" class="forum-empty">
              <span class="forum-empty__icon"><Icon name="chatBubble" size="lg" aria-hidden="true" /></span>
              <h2>{{ query.trim() || selectedCategory ? t('resourceCenter.noResultsTitle') : t('resourceCenter.emptyTitle') }}</h2>
              <p>{{ query.trim() || selectedCategory ? t('resourceCenter.noResultsHint') : t('resourceCenter.noPosts') }}</p>
              <div class="forum-empty__actions">
                <button v-if="query.trim() || selectedCategory" type="button" class="forum-reset-button" @click="query = ''; selectCategory(0)">{{ t('resourceCenter.clearFilters') }}</button>
                <button type="button" @click="openComposer"><Icon name="plus" size="sm" aria-hidden="true" />{{ t('resourceCenter.newPost') }}</button>
              </div>
            </section>
            <div v-else class="forum-posts">
              <article v-for="post in posts" :key="post.id" class="forum-post">
                <div class="forum-post__main">
                  <RouterLink :to="'/resource-center/posts/' + post.id" class="forum-post__content">
                    <div class="forum-post__topline">
                      <span class="forum-post__category">{{ post.category.name }}</span>
                      <span v-if="post.author.role === 'admin'" class="forum-post__official"><Icon name="badge" size="xs" aria-hidden="true" />{{ t('resourceCenter.official') }}</span>
                    </div>
                    <h2>{{ post.title }}</h2>
                    <ResourceRichContent class="forum-post__excerpt" :content="post.content" preview />
                  </RouterLink>
                </div>
                <footer class="forum-post__footer">
                  <span class="forum-author"><span class="forum-author__avatar" aria-hidden="true">{{ avatarInitial(post.author.username) }}</span><span>{{ post.author.username }}</span></span>
                  <time :datetime="post.created_at">{{ formatDate(post.created_at) }}</time>
                  <div class="forum-post__actions">
                    <button type="button" class="forum-like-action" :class="{ 'is-active': post.liked }" :aria-pressed="post.liked"
                      :aria-label="post.liked ? t('resourceCenter.liked') : t('resourceCenter.like')" :title="post.liked ? t('resourceCenter.liked') : t('resourceCenter.like')" @click="togglePostLike(post)"><Icon name="thumbsUp" size="sm" aria-hidden="true" /><span class="forum-like-action__count">{{ post.like_count }}</span></button>
                    <span class="forum-post__metrics">
                      <span class="forum-post__metric"><Icon name="chatBubble" size="xs" aria-hidden="true" />{{ post.comment_count }} {{ t('resourceCenter.comments') }}</span>
                      <span class="forum-post__metric">{{ post.view_count }} {{ t('resourceCenter.views') }}</span>
                    </span>
                    <button v-if="canDeletePost(post)" type="button" class="is-danger" :title="t('admin.resourceCenter.deletePost')" :aria-label="t('admin.resourceCenter.deletePost')" @click="removePost(post)"><Icon name="trash" size="sm" aria-hidden="true" /><span>{{ t('common.delete') }}</span></button>
                  </div>
                </footer>
              </article>
            </div>
            <div v-if="postsPage.total" class="forum-pagination">
              <Pagination :page="postsPage.page" :total="postsPage.total" :page-size="postsPage.page_size" :show-page-size-selector="false" @update:page="changePage" />
            </div>
          </section>

          <aside class="forum-sidebar" :aria-label="t('resourceCenter.guideEyebrow')">
            <section class="forum-side-card">
              <div class="forum-side-card__heading">
                <span class="forum-side-card__icon"><Icon name="chatBubble" size="md" aria-hidden="true" /></span>
                <div><span class="forum-section-kicker">{{ t('resourceCenter.guideEyebrow') }}</span><h2>{{ t('resourceCenter.guideTitle') }}</h2></div>
              </div>
              <ul class="forum-guide-list">
                <li><Icon name="user" size="sm" aria-hidden="true" /><div><strong>{{ t('resourceCenter.guideRespectTitle') }}</strong><p>{{ t('resourceCenter.guideRespectDescription') }}</p></div></li>
                <li><Icon name="check" size="sm" aria-hidden="true" /><div><strong>{{ t('resourceCenter.guideVerifyTitle') }}</strong><p>{{ t('resourceCenter.guideVerifyDescription') }}</p></div></li>
                <li><Icon name="exclamationTriangle" size="sm" aria-hidden="true" /><div><strong>{{ t('resourceCenter.guideSafetyTitle') }}</strong><p>{{ t('resourceCenter.guideSafetyDescription') }}</p></div></li>
              </ul>
              <button type="button" class="forum-side-publish" @click="openComposer"><Icon name="plus" size="sm" aria-hidden="true" />{{ t('resourceCenter.newPost') }}</button>
            </section>
          </aside>
        </div>
      </div>
    </main>

    <div v-if="composerOpen" class="forum-modal forum-directory-page console-content-page console-resource-page" role="dialog" aria-modal="true" :aria-labelledby="composerTitleId" @click.self="composerOpen = false" @keydown="handleComposerKeydown">
      <form ref="composerPanel" class="forum-composer" tabindex="-1" @submit.prevent="publishPost">
        <header class="forum-composer__header">
          <div><span class="forum-section-kicker">{{ t('resourceCenter.composerEyebrow') }}</span><h2 :id="composerTitleId">{{ t('resourceCenter.newPost') }}</h2><p>{{ t('resourceCenter.composerDescription') }}</p></div>
          <button type="button" :aria-label="t('resourceCenter.close')" @click="composerOpen = false"><Icon name="x" size="md" aria-hidden="true" /></button>
        </header>
        <div class="forum-composer__body">
          <label><span>{{ t('resourceCenter.postTitle') }}</span><input v-model="postForm.title" required maxlength="120" class="forum-field" :placeholder="t('resourceCenter.postTitlePlaceholder')" /></label>
          <label><span>{{ t('resourceCenter.categories') }}</span>
            <Select required class="w-full" v-model="postForm.category_id" :aria-label="t('resourceCenter.categories')"
              :options="[{ value: 0, label: t('resourceCenter.chooseCategory'), disabled: true }, ...categories.map(category => ({ value: category.id, label: category.name }))]" />
          </label>
          <div><span class="forum-composer__label">{{ t('resourceCenter.postContent') }}</span><ResourceRichTextEditor v-model="postForm.content" :placeholder="t('resourceCenter.postContent')" :max-length="10000" /></div>
        </div>
        <footer class="forum-composer__footer">
          <span><Icon name="exclamationTriangle" size="sm" aria-hidden="true" />{{ t('resourceCenter.composerSafetyHint') }}</span>
          <div><button type="button" class="forum-composer__cancel" @click="composerOpen = false">{{ t('common.cancel') }}</button><button type="submit" class="forum-composer__submit" :disabled="postSubmitting || !richTextHasText(postForm.content)" :aria-busy="postSubmitting">{{ postSubmitting ? t('common.submitting') : t('resourceCenter.publish') }}</button></div>
        </footer>
      </form>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import '@/styles/console-user-content.css'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, useId, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import ResourceRichContent from '@/components/resource/ResourceRichContent.vue'
import ResourceRichTextEditor from '@/components/resource/ResourceRichTextEditor.vue'
import resourceAPI from '@/api/resourceCenter'
import adminResourceAPI from '@/api/admin/resourceCenter'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { setModalScrollLock } from '@/composables/modalScrollLock'
import type { ResourceCategory, ResourceNotification, ResourcePageInfo, ResourcePost } from '@/types'

const { t, locale } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()

const categories = ref<ResourceCategory[]>([])
const posts = ref<ResourcePost[]>([])
const postsPage = ref<ResourcePageInfo>({ page: 1, page_size: 10, total: 0, has_more: false })
const selectedCategory = ref(0)
const query = ref('')
const sortBy = ref<'latest' | 'popular'>('latest')
const loading = ref(true)
const notifications = ref<ResourceNotification[]>([])
const notificationOpen = ref(false)
const composerOpen = ref(false)
const postSubmitting = ref(false)
const postForm = reactive({ category_id: 0, title: '', content: '' })
const composerPanel = ref<HTMLFormElement | null>(null)
const composerTitleId = useId()
const composerScrollOwner = Symbol('ResourceComposer')
let composerTrigger: HTMLElement | null = null
let composerFocusVersion = 0
let composerDisposed = false

function focusComposerElement(element: HTMLElement): void {
  try { element.focus({ preventScroll: true }) } catch { element.focus() }
}

function openComposer(event: MouseEvent): void {
  composerTrigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  composerOpen.value = true
}

function restoreComposerFocus(): void {
  const trigger = composerTrigger
  composerTrigger = null
  const active = document.activeElement
  // Navigation or another overlay may already own focus by the time we close.
  if (trigger?.isConnected && (!active || active === document.body || active === document.documentElement || composerPanel.value?.contains(active))) {
    focusComposerElement(trigger)
  }
}

function composerControls(): HTMLElement[] {
  return Array.from(composerPanel.value?.querySelectorAll<HTMLElement>(
    'a[href], button:not(:disabled), input:not(:disabled):not([type="hidden"]), select:not(:disabled), textarea:not(:disabled), [contenteditable="true"], [tabindex]:not([tabindex="-1"])'
  ) ?? []).filter(control => {
    if (control.closest('[hidden], [inert], [aria-hidden="true"]') || control.matches(':disabled')) return false
    if (control.tabIndex < 0 && !control.matches('[contenteditable="true"]')) return false
    for (let item: HTMLElement | null = control; item && item !== composerPanel.value; item = item.parentElement) {
      const style = window.getComputedStyle(item)
      if (style.display === 'none' || style.visibility === 'hidden' || style.visibility === 'collapse') return false
    }
    return true
  })
}

function composerIsTopmost(): boolean {
  const dialogs = document.querySelectorAll('[role="dialog"][aria-modal="true"]')
  return !!composerPanel.value && dialogs[dialogs.length - 1] === composerPanel.value.parentElement
}

function handleComposerKeydown(event: KeyboardEvent): void {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return
  const panel = composerPanel.value
  if (!panel || !composerIsTopmost()) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopImmediatePropagation()
    composerOpen.value = false
    return
  }
  if (event.key !== 'Tab') return
  const controls = composerControls()
  const first = controls[0]
  const last = controls[controls.length - 1]
  if (!first || !panel.contains(document.activeElement) || document.activeElement === panel || (event.shiftKey && document.activeElement === first) || (!event.shiftKey && document.activeElement === last)) {
    event.preventDefault()
    focusComposerElement((event.shiftKey ? last : first) ?? panel)
  }
}

function handleComposerOutsideKeydown(event: KeyboardEvent): void {
  // The rich editor intentionally blurs on Ctrl+Enter. Keep modal keyboard
  // handling available when that leaves focus on body or a background control.
  // Listen during bubbling so a teleported Select can handle Escape or restore
  // its trigger before the composer handles the remaining keyboard event.
  if (composerOpen.value && event.target instanceof Node && !composerPanel.value?.contains(event.target)) {
    handleComposerKeydown(event)
  }
}

watch(composerOpen, async isOpen => {
  const version = ++composerFocusVersion
  setModalScrollLock(composerScrollOwner, isOpen)
  await nextTick()
  if (composerDisposed || version !== composerFocusVersion || composerOpen.value !== isOpen) return
  if (isOpen) {
    const panel = composerPanel.value
    if (panel && composerIsTopmost()) focusComposerElement(panel.querySelector<HTMLInputElement>('input') ?? panel)
  } else {
    restoreComposerFocus()
  }
})

onUnmounted(() => {
  composerDisposed = true
  document.removeEventListener('keydown', handleComposerOutsideKeydown)
  setModalScrollLock(composerScrollOwner, false)
  restoreComposerFocus()
})

const unreadCount = computed(() => notifications.value.filter(item => !item.read).length)

function avatarInitial(value: string): string {
  return value.trim().slice(0, 1).toUpperCase() || 'U'
}

function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

function errorMessage(error: unknown): string {
  const candidate = error as { message?: string; code?: string }
  if (candidate?.code === 'RESOURCE_CONTENT_BLOCKED') return t('resourceCenter.blockedContent')
  if (candidate?.code === 'RESOURCE_TITLE_TOO_LONG') return t('resourceCenter.titleTooLong')
  if (candidate?.code === 'RESOURCE_CONTENT_TOO_LONG') return t('resourceCenter.contentTooLong')
  return candidate?.message || t('resourceCenter.loadFailed')
}

function richTextHasText(value: string): boolean {
  const node = document.createElement('div')
  node.innerHTML = value
  return Boolean((node.textContent || '').replace(/\u00a0/g, ' ').trim())
}

async function loadPosts(page = 1): Promise<void> {
  loading.value = true
  try {
    const result = await resourceAPI.listPosts({
      category_id: selectedCategory.value || undefined,
      q: query.value.trim() || undefined,
      sort: sortBy.value,
      page,
      page_size: 10,
    })
    posts.value = result.items
    postsPage.value = result
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    loading.value = false
  }
}

async function loadNotifications(): Promise<void> {
  try {
    notifications.value = await resourceAPI.listNotifications()
  } catch {
    notifications.value = []
  }
}

async function load(): Promise<void> {
  try {
    const [categoryData] = await Promise.all([resourceAPI.listCategories(), loadPosts(), loadNotifications()])
    categories.value = categoryData
    if (!postForm.category_id && categoryData.length) postForm.category_id = categoryData[0].id
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

function searchPosts(): void {
  void loadPosts(1)
}

function selectCategory(id: number): void {
  selectedCategory.value = id
  void loadPosts(1)
}

function changePage(page: number): void {
  void loadPosts(page)
}

async function togglePostLike(post: ResourcePost): Promise<void> {
  try {
    const result = await resourceAPI.togglePostLike(post.id)
    post.liked = result.liked
    post.like_count += result.liked ? 1 : -1
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

function canDeletePost(post: ResourcePost): boolean {
  return authStore.isAdmin || authStore.user?.id === post.author.id
}

async function removePost(post: ResourcePost): Promise<void> {
  if (!window.confirm(t('admin.resourceCenter.confirmDeletePost'))) return
  try {
    if (authStore.isAdmin) await adminResourceAPI.deletePost(post.id)
    else await resourceAPI.deletePost(post.id)
    appStore.showSuccess(t('common.deleted'))
    await loadPosts(postsPage.value.page)
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

async function publishPost(): Promise<void> {
  if (!postForm.category_id || !postForm.title.trim() || !richTextHasText(postForm.content)) return
  postSubmitting.value = true
  try {
    const post = await resourceAPI.createPost({
      category_id: postForm.category_id,
      title: postForm.title.trim(),
      content: postForm.content,
    })
    appStore.showSuccess(t('resourceCenter.postPublished'))
    composerOpen.value = false
    postForm.title = ''
    postForm.content = ''
    await router.push('/resource-center/posts/' + post.id)
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    postSubmitting.value = false
  }
}

async function markAllRead(): Promise<void> {
  await resourceAPI.markAllNotificationsRead()
  notifications.value = notifications.value.map(item => ({ ...item, read: true }))
}

async function openNotification(item: ResourceNotification): Promise<void> {
  if (!item.read) {
    await resourceAPI.markNotificationRead(item.id)
    item.read = true
  }
  notificationOpen.value = false
  await router.push('/resource-center/posts/' + item.post_id)
}

onMounted(() => {
  document.addEventListener('keydown', handleComposerOutsideKeydown)
  void load()
})
</script>

<style scoped>
.forum-directory-page.console-resource-page {
  min-width: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-shell {
  display: grid;
  width: 100%;
  max-width: none;
  gap: 16px;
  margin: 0;
  padding: 0 0 20px;
}

.forum-directory-page.console-resource-page :is(h1, h2, p, ul) {
  margin: 0;
}

.forum-directory-page.console-resource-page svg {
  flex-shrink: 0;
}

.forum-directory-page.console-resource-page :is(button, input) {
  font: inherit;
}

.forum-directory-page.console-resource-page button {
  cursor: pointer;
}

.forum-directory-page.console-resource-page button:disabled {
  cursor: not-allowed;
  opacity: .55;
}

.forum-directory-page.console-resource-page :is(button, a, input):focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}

.forum-directory-page.console-resource-page .forum-hero {
  display: flex;
  grid-template-columns: none;
  min-height: 0;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  padding: 4px 0;
  overflow: visible;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
}

.forum-directory-page.console-resource-page .forum-hero__copy {
  min-width: 0;
  padding: 0;
}

.forum-directory-page.console-resource-page .forum-kicker, .forum-directory-page.console-resource-page .forum-section-kicker {
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.5;
  letter-spacing: normal;
  text-transform: none;
}

.forum-directory-page.console-resource-page .forum-hero h1 {
  margin-top: 6px;
  color: var(--color-text-primary);
  font-size: 24px;
  font-weight: 650;
  line-height: 1.4;
  letter-spacing: normal;
}

.forum-directory-page.console-resource-page .forum-hero__copy > p {
  max-width: 74ch;
  margin-top: 6px;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.65;
}

.forum-directory-page.console-resource-page .forum-hero__actions {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.forum-directory-page.console-resource-page :is(.forum-hero__publish, .forum-side-publish, .forum-search-button, .forum-composer__submit, .forum-empty__actions > button:not(.forum-reset-button)) {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 8px 14px;
  border: 1px solid var(--color-action);
  border-radius: 10px;
  background: var(--color-action);
  color: var(--color-on-action);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  transition: background-color 160ms ease, border-color 160ms ease;
}

.forum-directory-page.console-resource-page .forum-side-activity {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 8px 12px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.4;
}

.forum-directory-page.console-resource-page .forum-unread-badge {
  display: inline-flex;
  min-width: 20px;
  min-height: 20px;
  align-items: center;
  justify-content: center;
  padding: 1px 5px;
  border-radius: 6px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}

.forum-directory-page.console-resource-page .forum-disclaimer {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.65;
}

.forum-directory-page.console-resource-page .forum-disclaimer > svg {
  margin-top: 2px;
  color: var(--color-warning);
}

.forum-directory-page.console-resource-page .forum-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 280px;
  align-items: start;
  gap: 20px;
  margin: 0;
}

.forum-directory-page.console-resource-page .forum-feed, .forum-directory-page.console-resource-page .forum-sidebar {
  min-width: 0;
}

.forum-directory-page.console-resource-page .forum-controls {
  display: grid;
  gap: 14px;
  padding: 16px;
  border: 1px solid var(--glass-border);
  border-radius: 14px;
  background: var(--color-surface-soft);
  box-shadow: none;
}

.forum-directory-page.console-resource-page .forum-categories {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  gap: 6px;
  overflow: visible;
}

.forum-directory-page.console-resource-page .forum-category {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 7px 12px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 14px;
  font-weight: 500;
  line-height: 1.5;
  text-align: start;
  white-space: normal;
  overflow-wrap: anywhere;
  transition: background-color 160ms ease, color 160ms ease;
}

.forum-directory-page.console-resource-page .forum-category.is-active {
  border-color: var(--color-primary-border);
  background: var(--color-surface);
  color: var(--color-primary);
  font-weight: 650;
}

.forum-directory-page.console-resource-page .forum-search-row {
  --forum-filter-control-height: 40px;
  display: grid;
  min-width: 0;
  grid-template-columns: minmax(0, 1fr) 144px auto;
  align-items: stretch;
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-search {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: var(--forum-filter-control-height);
  background: transparent;
}

.forum-directory-page.console-resource-page .forum-search > svg {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: 12px;
  color: var(--color-text-muted);
  pointer-events: none;
  transform: translateY(-50%);
}

.forum-directory-page.console-resource-page .forum-search input {
  display: block;
  width: 100%;
  min-width: 0;
  min-height: var(--forum-filter-control-height);
  padding: 7px 12px 7px 36px;
  border: 1px solid var(--color-border-strong);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 14px;
  line-height: 1.5;
  transition: border-color 160ms ease;
}

.forum-directory-page.console-resource-page .forum-search input::placeholder {
  color: var(--color-text-muted);
}

.forum-directory-page.console-resource-page .forum-search input:focus {
  border-color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-sort-control {
  display: flex;
  min-width: 0;
}

.forum-directory-page.console-resource-page .forum-sort-control :deep(.select-trigger) {
  height: auto;
  min-height: var(--forum-filter-control-height);
  font-size: 14px;
}

.forum-directory-page.console-resource-page .forum-search-button {
  grid-column: auto;
  min-height: var(--forum-filter-control-height);
}

.forum-directory-page.console-resource-page .forum-feed__heading {
  display: flex;
  min-width: 0;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin: 20px 0 12px;
}

.forum-directory-page.console-resource-page .forum-feed__heading h2 {
  min-width: 0;
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-feed__heading > span {
  flex: 0 0 auto;
  color: var(--color-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.forum-directory-page.console-resource-page .forum-posts, .forum-directory-page.console-resource-page .forum-loading {
  display: grid;
  gap: 0;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
}

.forum-directory-page.console-resource-page .forum-post {
  min-width: 0;
  padding: 20px;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  transition: background-color 160ms ease;
}

.forum-directory-page.console-resource-page .forum-post:last-child {
  border-bottom: 0;
}

.forum-directory-page.console-resource-page .forum-post__main {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.forum-directory-page.console-resource-page .forum-post__content {
  display: block;
  min-width: 0;
  flex: 1;
  color: inherit;
  text-decoration: none;
}

.forum-directory-page.console-resource-page .forum-post__topline {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-post__category, .forum-directory-page.console-resource-page .forum-post__official {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  align-items: center;
  gap: 4px;
  padding: 3px 7px;
  border-radius: 6px;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-post__official {
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-post h2 {
  margin-top: 9px;
  color: var(--color-text-primary);
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
  letter-spacing: normal;
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-post__excerpt {
  display: -webkit-box;
  max-height: 3.3em;
  margin-top: 6px;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-post__actions {
  display: flex;
  min-width: 0;
  width: 100%;
  flex: 1 0 100%;
  align-items: center;
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-post__actions button {
  display: inline-flex;
  min-width: 40px;
  min-height: 40px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 6px 9px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  box-shadow: none;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  -webkit-appearance: none;
  appearance: none;
  transition: color var(--motion-fast) var(--ease-standard);
}

.forum-directory-page.console-resource-page .forum-post__actions button:is(:hover, :active, .is-active) {
  border: 0;
  background: transparent;
  box-shadow: none;
}

.forum-directory-page.console-resource-page .forum-like-action.is-active {
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-like-action.is-active svg {
  fill: currentColor;
  fill-opacity: .12;
}

.forum-directory-page.console-resource-page .forum-post__actions svg {
  flex: 0 0 auto;
}

.forum-directory-page.console-resource-page .forum-post__actions button.is-danger {
  margin-inline-start: auto;
  color: var(--color-text-muted);
}

.forum-directory-page.console-resource-page .forum-post__footer {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  padding: 0;
  margin-top: 14px;
  border: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-author {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  align-items: center;
  gap: 7px;
  color: var(--color-text-secondary);
}

.forum-directory-page.console-resource-page .forum-author > span:last-child {
  min-width: 0;
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-author__avatar {
  display: grid;
  width: 24px;
  height: 24px;
  flex: 0 0 auto;
  place-items: center;
  border: 0;
  border-radius: 7px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 600;
}

.forum-directory-page.console-resource-page .forum-post__metrics {
  display: inline-flex;
  min-width: 0;
  flex: 1;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  margin-inline-start: 0;
}

.forum-directory-page.console-resource-page .forum-post__metric {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.forum-directory-page.console-resource-page .forum-empty {
  display: grid;
  min-height: 0;
  align-content: center;
  justify-items: center;
  gap: 10px;
  padding: 40px 20px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  text-align: center;
}

.forum-directory-page.console-resource-page .forum-empty__icon {
  display: grid;
  width: 44px;
  height: 44px;
  place-items: center;
  margin: 0 0 2px;
  border-radius: 12px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-empty h2 {
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-empty p {
  max-width: 44ch;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.65;
}

.forum-directory-page.console-resource-page .forum-empty__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 6px;
}

.forum-directory-page.console-resource-page .forum-reset-button {
  min-height: 36px;
  padding: 8px 14px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 14px;
  line-height: 1.4;
}

.forum-directory-page.console-resource-page .forum-pagination {
  padding: 12px 0 0;
  margin: 0;
  border: 0;
  background: transparent;
}

.forum-directory-page.console-resource-page .forum-pagination :deep(.pagination-panel) {
  padding-inline: 0;
  border: 0;
  background: transparent;
}

.forum-directory-page.console-resource-page .forum-sidebar {
  display: grid;
  align-content: start;
  gap: 16px;
}

.forum-directory-page.console-resource-page .forum-side-card {
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: none;
}

.forum-directory-page.console-resource-page .forum-side-card__heading {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}

.forum-directory-page.console-resource-page .forum-side-card__heading > div {
  min-width: 0;
}

.forum-directory-page.console-resource-page .forum-side-card__icon {
  display: grid;
  width: 36px;
  height: 36px;
  flex: 0 0 auto;
  place-items: center;
  border-radius: 10px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-side-card h2 {
  margin-top: 4px;
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-guide-list {
  display: grid;
  gap: 20px;
  padding: 0;
  margin-top: 24px;
  list-style: none;
}

.forum-directory-page.console-resource-page .forum-guide-list li {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 10px;
}

.forum-directory-page.console-resource-page .forum-guide-list li > svg {
  margin-top: 3px;
  color: var(--color-text-muted);
}

.forum-directory-page.console-resource-page .forum-guide-list li > div {
  min-width: 0;
}

.forum-directory-page.console-resource-page .forum-guide-list strong {
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-guide-list p {
  margin-top: 4px;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.65;
}

.forum-directory-page.console-resource-page .forum-side-publish {
  width: 100%;
  margin-top: 24px;
}

.forum-directory-page.console-resource-page .forum-notifications {
  min-width: 0;
  padding: 0;
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface);
  box-shadow: none;
}

.forum-directory-page.console-resource-page .forum-notifications > header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 16px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.forum-directory-page.console-resource-page .forum-notifications h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 16px;
  font-weight: 650;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-notifications h2 > span {
  color: var(--color-primary);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

.forum-directory-page.console-resource-page .forum-notifications__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-notifications__actions button {
  display: inline-flex;
  min-width: 36px;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  padding: 6px 10px;
  border: 1px solid var(--color-border);
  border-radius: 9px;
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-notifications__list {
  display: grid;
  max-height: 360px;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.forum-directory-page.console-resource-page .forum-notification {
  display: grid;
  width: 100%;
  grid-template-columns: 7px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  border: 0;
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
  color: var(--color-text-primary);
  text-align: start;
}

.forum-directory-page.console-resource-page .forum-notification:last-child {
  border-bottom: 0;
}

.forum-directory-page.console-resource-page .forum-notification__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-notification.is-read .forum-notification__dot {
  background: var(--color-text-muted);
}

.forum-directory-page.console-resource-page .forum-notification > span:nth-child(2) {
  min-width: 0;
}

.forum-directory-page.console-resource-page .forum-notification strong {
  display: block;
  font-size: 14px;
  font-weight: 500;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-notification time {
  display: block;
  margin-top: 4px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-notifications__empty {
  display: flex;
  min-height: 0;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 28px 16px;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-post--skeleton {
  display: grid;
  gap: 10px;
}

.forum-directory-page.console-resource-page .forum-skeleton {
  display: block;
  height: 14px;
  border-radius: 5px;
  background: var(--color-surface-soft);
}

.forum-directory-page.console-resource-page .forum-skeleton--tag {
  width: 70px;
  height: 22px;
}

.forum-directory-page.console-resource-page .forum-skeleton--title {
  width: 65%;
  height: 20px;
}

.forum-directory-page.console-resource-page .forum-skeleton--body {
  width: 90%;
}

.forum-directory-page.console-resource-page .forum-skeleton--meta {
  width: 40%;
}

.forum-directory-page.console-resource-page.forum-modal {
  position: fixed;
  z-index: 1000;
  inset: 0;
  display: grid;
  width: auto;
  max-width: none;
  place-items: center;
  padding: 20px;
  overflow-y: auto;
  background: var(--mr-overlay-backdrop, rgb(0 0 0 / .48));
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
}

.forum-directory-page.console-resource-page .forum-composer {
  display: flex;
  width: min(100%, 720px);
  max-height: calc(100vh - 40px);
  max-height: calc(100dvh - 40px);
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  outline: none;
  background: var(--color-surface-overlay);
  box-shadow: var(--shadow-overlay);
}

.forum-directory-page.console-resource-page .forum-composer__header {
  display: flex;
  min-width: 0;
  flex: 0 0 auto;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 20px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.forum-directory-page.console-resource-page .forum-composer__header h2 {
  margin-top: 4px;
  font-size: 20px;
  font-weight: 650;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-composer__header p {
  margin-top: 4px;
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.6;
}

.forum-directory-page.console-resource-page .forum-composer__header > button {
  display: grid;
  width: 36px;
  height: 36px;
  flex: 0 0 auto;
  place-items: center;
  border: 0;
  border-radius: 9px;
  background: transparent;
  color: var(--color-text-secondary);
}

.forum-directory-page.console-resource-page .forum-composer__body {
  display: grid;
  min-height: 0;
  gap: 20px;
  padding: 20px;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.forum-directory-page.console-resource-page .forum-composer__body > label {
  display: grid;
  min-width: 0;
  gap: 8px;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-composer__label {
  display: block;
  margin-bottom: 8px;
  color: var(--color-text-secondary);
  font-size: 14px;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-field {
  width: 100%;
  min-width: 0;
  min-height: 40px;
  padding: 9px 12px;
  border: 1px solid var(--color-border-strong);
  border-radius: 10px;
  outline: none;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 14px;
  line-height: 1.5;
}

.forum-directory-page.console-resource-page .forum-field:focus {
  border-color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-composer__footer {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 20px;
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-surface);
}

.forum-directory-page.console-resource-page .forum-composer__footer > span {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 6px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.65;
}

.forum-directory-page.console-resource-page .forum-composer__footer > span > svg {
  margin-top: 2px;
}

.forum-directory-page.console-resource-page .forum-composer__footer > div {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-composer__cancel {
  min-height: 36px;
  padding: 8px 14px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text-primary);
  font-size: 14px;
  line-height: 1.4;
}

@supports ((backdrop-filter: blur(12px)) or (-webkit-backdrop-filter: blur(12px))) {
.forum-directory-page.console-resource-page .forum-controls {
  background: var(--glass-bg);
  -webkit-backdrop-filter: blur(12px);
  backdrop-filter: blur(12px);
}
}

@media (max-width: 1180px) {
.forum-directory-page.console-resource-page .forum-layout {
  grid-template-columns: minmax(0, 1fr);
}

.forum-directory-page.console-resource-page .forum-guide-list {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px;
}

.forum-directory-page.console-resource-page .forum-side-publish {
  width: auto;
  margin-top: 20px;
}
}

@media (max-width: 640px) {
.forum-directory-page.console-resource-page .forum-shell {
  gap: 14px;
}

.forum-directory-page.console-resource-page .forum-hero {
  flex-direction: column;
  align-items: stretch;
  gap: 16px;
}

.forum-directory-page.console-resource-page .forum-hero h1 {
  font-size: 22px;
}

.forum-directory-page.console-resource-page .forum-hero__actions {
  justify-content: flex-start;
}

.forum-directory-page.console-resource-page .forum-controls {
  padding: 12px;
  gap: 12px;
}

.forum-directory-page.console-resource-page .forum-search-row {
  --forum-filter-control-height: 44px;
  grid-template-columns: minmax(0, 1fr) auto;
}

.forum-directory-page.console-resource-page .forum-search {
  grid-column: 1 / -1;
}

.forum-directory-page.console-resource-page .forum-search input {
  font-size: 16px;
}

.forum-directory-page.console-resource-page .forum-category {
  min-height: 40px;
  padding: 8px 10px;
  font-size: 13px;
}

.forum-directory-page.console-resource-page .forum-post {
  padding: 16px;
}

.forum-directory-page.console-resource-page .forum-post__main {
  gap: 8px;
}

.forum-directory-page.console-resource-page .forum-post__actions button {
  min-width: 40px;
  min-height: 40px;
  padding: 6px;
}

.forum-directory-page.console-resource-page .forum-post__footer {
  gap: 8px 12px;
}

.forum-directory-page.console-resource-page .forum-empty {
  padding: 28px 16px;
}

.forum-directory-page.console-resource-page .forum-guide-list {
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  margin-top: 20px;
}

.forum-directory-page.console-resource-page .forum-side-card {
  padding: 16px;
}

.forum-directory-page.console-resource-page.forum-modal {
  padding: 12px;
}

.forum-directory-page.console-resource-page .forum-composer {
  max-height: calc(100vh - 24px);
  max-height: calc(100dvh - 24px);
  border-radius: 16px;
}

.forum-directory-page.console-resource-page .forum-composer__header, .forum-directory-page.console-resource-page .forum-composer__body {
  padding: 16px;
}

.forum-directory-page.console-resource-page .forum-composer__header h2 {
  font-size: 18px;
}

.forum-directory-page.console-resource-page .forum-field {
  min-height: 44px;
  font-size: 16px;
}

.forum-directory-page.console-resource-page .forum-composer__footer {
  align-items: stretch;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
}

.forum-directory-page.console-resource-page .forum-composer__footer > div {
  justify-content: flex-end;
}
}

@media (pointer: coarse) {
.forum-directory-page.console-resource-page .forum-search-row {
  --forum-filter-control-height: 44px;
}

.forum-directory-page.console-resource-page :is(.forum-category, .forum-post__actions button, .forum-hero__publish, .forum-side-activity, .forum-side-publish, .forum-search-button, .forum-reset-button, .forum-empty__actions > button, .forum-notifications__actions button, .forum-composer__header > button, .forum-composer__cancel, .forum-composer__submit) {
  min-height: 44px;
  min-width: 44px;
}
}

@media (hover: hover) and (pointer: fine) {
.forum-directory-page.console-resource-page .forum-post:hover {
  border-color: var(--color-border-subtle);
  background: var(--color-surface-soft);
  box-shadow: none;
  transform: none;
}

.forum-directory-page.console-resource-page .forum-post__content:hover h2 {
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-category:hover, .forum-directory-page.console-resource-page .forum-notification:hover, .forum-directory-page.console-resource-page .forum-side-activity:hover {
  background: var(--color-surface-soft);
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page .forum-post__actions button.is-danger:hover {
  color: var(--color-danger);
}

.forum-directory-page.console-resource-page .forum-like-action:hover {
  color: var(--color-primary);
}

.forum-directory-page.console-resource-page :is(.forum-hero__publish, .forum-side-publish, .forum-search-button, .forum-composer__submit, .forum-empty__actions > button:not(.forum-reset-button)):hover:not(:disabled) {
  border-color: var(--color-action-hover);
  background: var(--color-action-hover);
}
}

@media (prefers-reduced-motion: reduce) {
.forum-directory-page.console-resource-page *, .forum-directory-page.console-resource-page *::before, .forum-directory-page.console-resource-page *::after {
  transition: none !important;
  animation: none !important;
}
}

@media (forced-colors: active) {
.forum-directory-page.console-resource-page .forum-category.is-active, .forum-directory-page.console-resource-page .forum-post__actions button.is-active {
  outline: 1px solid Highlight;
  outline-offset: -2px;
}

.forum-directory-page.console-resource-page .forum-controls {
  background: Canvas;
  -webkit-backdrop-filter: none;
  backdrop-filter: none;
}
}
</style>
