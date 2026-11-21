<template>
  <AppLayout>
    <main class="forum-detail-page forum-reading-page console-content-page console-resource-detail">
      <div class="forum-detail-shell">
        <nav class="forum-detail-nav" :aria-label="t('resourceCenter.title')">
          <RouterLink to="/resource-center" class="forum-detail-back">
            <Icon name="chevronLeft" size="sm" aria-hidden="true" />
            {{ t('resourceCenter.backToList') }}
          </RouterLink>
          <template v-if="detail && !loading">
            <Icon class="forum-detail-nav__separator" name="chevronRight" size="xs" aria-hidden="true" />
            <span class="forum-article__category">{{ detail.post.category.name }}</span>
          </template>
        </nav>

        <div v-if="loading" class="forum-detail-loading" role="status" aria-live="polite" :aria-label="t('common.loading')">
          <span aria-hidden="true"></span>
          <span aria-hidden="true"></span>
          <span aria-hidden="true"></span>
        </div>

        <div v-else-if="detail" class="forum-detail-layout">
          <article class="forum-article" aria-labelledby="forum-post-title">
            <header class="forum-article__header">
              <div class="forum-article__heading">
                <h1 id="forum-post-title">{{ detail.post.title }}</h1>
              </div>
            </header>

            <div class="forum-article__body">
              <ResourceRichContent :content="detail.post.content" />
            </div>

            <footer class="forum-article__footer">
              <button
                v-if="detail.post.status !== 'deleted'"
                type="button"
                class="forum-like-action"
                :class="{ 'is-active': detail.post.liked }"
                :aria-label="detail.post.liked ? t('resourceCenter.liked') : t('resourceCenter.like')"
                :aria-pressed="detail.post.liked"
                @click="togglePostLike"
              >
                <Icon name="thumbsUp" size="sm" aria-hidden="true" />
                {{ detail.post.like_count }} {{ t('resourceCenter.likes') }}
              </button>
              <span><Icon name="chatBubble" size="sm" aria-hidden="true" />{{ commentsPage.total }} {{ t('resourceCenter.comments') }}</span>
              <span><Icon name="eye" size="sm" aria-hidden="true" />{{ detail.post.view_count }} {{ t('resourceCenter.views') }}</span>
              <button
                v-if="canDeletePost && detail.post.status !== 'deleted'"
                type="button"
                class="forum-article__delete"
                :title="t('admin.resourceCenter.deletePost')"
                :aria-label="t('admin.resourceCenter.deletePost')"
                @click="removePost"
              >
                <Icon name="trash" size="sm" aria-hidden="true" />
                {{ t('common.delete') }}
              </button>
            </footer>
          </article>

          <aside class="forum-detail-aside" :aria-label="t('resourceCenter.postDetail')">
            <section class="forum-post-info" aria-labelledby="forum-post-author">
              <div class="forum-post-info__identity">
                <h2 id="forum-post-author">{{ t('resourceCenter.postAuthor') }}</h2>
                <div class="forum-article__author">
                  <span class="forum-article__avatar" aria-hidden="true">{{ avatarInitial(detail.post.author.username) }}</span>
                  <div class="forum-post-info__name">
                    <strong>{{ detail.post.author.username }}</strong>
                    <span :class="detail.post.author.role === 'admin' ? 'forum-article__official' : 'forum-post-info__role'">
                      <Icon v-if="detail.post.author.role === 'admin'" name="badge" size="xs" aria-hidden="true" />
                      {{ detail.post.author.role === 'admin' ? t('resourceCenter.official') : t('resourceCenter.member') }}
                    </span>
                  </div>
                </div>
              </div>
              <dl class="forum-post-info__facts">
                <div>
                  <dt>{{ t('resourceCenter.publishedAt') }}</dt>
                  <dd><time :datetime="detail.post.created_at">{{ formatDate(detail.post.created_at) }}</time></dd>
                </div>
                <div v-if="detail.post.updated_at && detail.post.updated_at !== detail.post.created_at">
                  <dt>{{ t('resourceCenter.lastUpdatedAt') }}</dt>
                  <dd><time :datetime="detail.post.updated_at">{{ formatDate(detail.post.updated_at) }}</time></dd>
                </div>
              </dl>
            </section>
            <section class="forum-detail-disclaimer">
              <Icon name="infoCircle" size="sm" aria-hidden="true" />
              <p>{{ t('resourceCenter.disclaimer') }}</p>
            </section>
          </aside>

          <section class="forum-comments" aria-labelledby="forum-comments-title">
            <header class="forum-comments__header">
              <h2 id="forum-comments-title">{{ t('resourceCenter.comments') }} <span>{{ commentsPage.total }}</span></h2>
              <button type="button" :aria-expanded="commentsExpanded" aria-controls="forum-comment-panel" @click="commentsExpanded = !commentsExpanded">
                {{ commentsExpanded ? t('resourceCenter.collapseComments') : t('resourceCenter.expandComments') }}
                <Icon name="chevronDown" size="xs" :class="{ 'is-expanded': commentsExpanded }" aria-hidden="true" />
              </button>
            </header>

            <div v-if="commentsExpanded" id="forum-comment-panel" class="forum-comments__panel" :aria-busy="commentsLoading">
              <div v-if="commentsLoading" class="forum-comments__loading" role="status" :aria-label="t('common.loading')">
                <span aria-hidden="true"></span>
              </div>

              <div v-else-if="comments.length" class="forum-comments__list">
                <ResourceCommentItem
                  v-for="comment in comments"
                  :key="comment.id"
                  :comment="comment"
                  :can-delete="canDeleteComment(comment)"
                  @reply="startReply"
                  @like="toggleCommentLike"
                  @delete="removeComment"
                />
              </div>

              <section v-else class="forum-comments__empty">
                <span><Icon name="chatBubble" size="md" aria-hidden="true" /></span>
                <p>{{ t('resourceCenter.noCommentsTitle') }}</p>
              </section>

              <Pagination
                v-if="commentsPage.total"
                :page="commentsPage.page"
                :total="commentsPage.total"
                :page-size="commentsPage.page_size"
                :show-page-size-selector="false"
                @update:page="loadComments"
              />

              <footer v-if="detail.post.status !== 'deleted'" class="forum-comment-composer">
                <div v-if="replyingTo" class="forum-replying">
                  <span><Icon name="chatBubble" size="sm" aria-hidden="true" />{{ t('resourceCenter.replyTo', { name: replyingTo.author.username }) }}</span>
                  <button type="button" @click="replyingTo = null"><Icon name="x" size="xs" aria-hidden="true" />{{ t('resourceCenter.cancelReply') }}</button>
                </div>
                <ResourceRichTextEditor v-model="commentContent" :placeholder="t('resourceCenter.writeComment')" :max-length="2000" />
                <div class="forum-comment-composer__footer">
                  <span><Icon name="exclamationTriangle" size="sm" aria-hidden="true" />{{ t('resourceCenter.commentSafetyHint') }}</span>
                  <button
                    type="button"
                    :disabled="commentSubmitting || !richTextHasText(commentContent)"
                    :aria-busy="commentSubmitting"
                    @click="submitComment"
                  >
                    {{ commentSubmitting ? t('common.submitting') : t('resourceCenter.submitComment') }}
                  </button>
                </div>
              </footer>
            </div>
          </section>
        </div>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-user-content.css'
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import ResourceCommentItem from '@/components/resource/ResourceCommentItem.vue'
import ResourceRichContent from '@/components/resource/ResourceRichContent.vue'
import ResourceRichTextEditor from '@/components/resource/ResourceRichTextEditor.vue'
import resourceAPI from '@/api/resourceCenter'
import adminResourceAPI from '@/api/admin/resourceCenter'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { ResourceComment, ResourcePageInfo, ResourcePostDetail } from '@/types'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const loading = ref(true)
const commentsLoading = ref(false)
const detail = ref<ResourcePostDetail | null>(null)
const comments = ref<ResourceComment[]>([])
const commentsPage = ref<ResourcePageInfo>({ page: 1, page_size: 10, total: 0, has_more: false })
const commentsExpanded = ref(true)
const replyingTo = ref<ResourceComment | null>(null)
const commentContent = ref('')
const commentSubmitting = ref(false)

const canDeletePost = computed(() => Boolean(detail.value && (authStore.isAdmin || authStore.user?.id === detail.value.post.author.id)))

function avatarInitial(value: string): string {
  return value.trim().slice(0, 1).toUpperCase() || 'U'
}

function postID(): number {
  const id = Number(route.params.id)
  return Number.isFinite(id) && id > 0 ? id : 0
}

function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

function errorMessage(error: unknown): string {
  const candidate = error as { message?: string; code?: string }
  if (candidate?.code === 'RESOURCE_CONTENT_BLOCKED') return t('resourceCenter.blockedContent')
  if (candidate?.code === 'RESOURCE_CONTENT_TOO_LONG') return t('resourceCenter.contentTooLong')
  return candidate?.message || t('resourceCenter.loadFailed')
}

function richTextHasText(value: string): boolean {
  const node = document.createElement('div')
  node.innerHTML = value
  return Boolean((node.textContent || '').replace(/\u00a0/g, ' ').trim())
}

async function loadDetail(): Promise<void> {
  const id = postID()
  if (!id) {
    await router.replace('/resource-center')
    return
  }

  loading.value = true
  try {
    const data = authStore.isAdmin ? await adminResourceAPI.getPost(id) : await resourceAPI.getPost(id)
    detail.value = data
    comments.value = data.comments
    commentsPage.value = { ...data.comments_page, page_size: 10 }
  } catch (error) {
    appStore.showError(errorMessage(error))
    await router.replace('/resource-center')
  } finally {
    loading.value = false
  }
}

async function loadComments(page: number): Promise<void> {
  if (!detail.value) return
  commentsLoading.value = true
  try {
    const result = authStore.isAdmin
      ? await adminResourceAPI.listComments(detail.value.post.id, { page, page_size: 10 })
      : await resourceAPI.listComments(detail.value.post.id, { page, page_size: 10 })
    comments.value = result.items
    commentsPage.value = result
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    commentsLoading.value = false
  }
}

async function togglePostLike(): Promise<void> {
  if (!detail.value) return
  try {
    const result = await resourceAPI.togglePostLike(detail.value.post.id)
    detail.value.post.liked = result.liked
    detail.value.post.like_count += result.liked ? 1 : -1
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

async function toggleCommentLike(comment: ResourceComment): Promise<void> {
  try {
    const result = await resourceAPI.toggleCommentLike(comment.id)
    comment.liked = result.liked
    comment.like_count += result.liked ? 1 : -1
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

function startReply(comment: ResourceComment): void {
  replyingTo.value = comment
}

async function submitComment(): Promise<void> {
  if (!detail.value || !richTextHasText(commentContent.value)) return
  commentSubmitting.value = true
  try {
    await resourceAPI.createComment(detail.value.post.id, {
      parent_id: replyingTo.value?.id,
      content: commentContent.value,
    })
    commentContent.value = ''
    replyingTo.value = null
    appStore.showSuccess(t('resourceCenter.commentPublished'))
    const lastPage = Math.max(1, Math.ceil((commentsPage.value.total + 1) / 10))
    await loadComments(lastPage)
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    commentSubmitting.value = false
  }
}

function canDeleteComment(comment: ResourceComment): boolean {
  return authStore.isAdmin || authStore.user?.id === comment.author.id
}

async function removePost(): Promise<void> {
  if (!detail.value || !canDeletePost.value || !window.confirm(t('admin.resourceCenter.confirmDeletePost'))) return
  try {
    if (authStore.isAdmin) await adminResourceAPI.deletePost(detail.value.post.id)
    else await resourceAPI.deletePost(detail.value.post.id)
    appStore.showSuccess(t('common.deleted'))
    await router.push('/resource-center')
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

async function removeComment(comment: ResourceComment): Promise<void> {
  if (!canDeleteComment(comment) || !window.confirm(t('admin.resourceCenter.confirmDeleteComment'))) return
  try {
    if (authStore.isAdmin) await adminResourceAPI.deleteComment(comment.id)
    else await resourceAPI.deleteComment(comment.id)
    appStore.showSuccess(t('common.deleted'))
    await loadComments(commentsPage.value.page)
  } catch (error) {
    appStore.showError(errorMessage(error))
  }
}

onMounted(() => {
  void loadDetail()
})

watch(() => route.params.id, () => {
  void loadDetail()
})
</script>

<style scoped>
.forum-reading-page.console-resource-detail {
  --forum-reading-measure: 74ch;
  min-width: 0;
  color: var(--color-text-primary);
}

.forum-reading-page.console-resource-detail .forum-detail-shell {
  width: 100%;
  max-width: none;
  margin: 0;
  padding: 0 0 20px;
}

.forum-reading-page.console-resource-detail .forum-detail-nav {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
}

.forum-reading-page.console-resource-detail .forum-detail-back {
  display: inline-flex;
  min-height: 36px;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  padding: 0 10px 0 6px;
  border: 1px solid var(--color-border);
  border-radius: 9px;
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.5;
  text-decoration: none;
  transition: background-color var(--motion-fast) var(--ease-standard), border-color var(--motion-fast) var(--ease-standard), color var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-detail-nav__separator {
  flex: 0 0 auto;
  color: var(--color-text-muted);
}

.forum-reading-page.console-resource-detail .forum-article__category {
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: 13px;
  font-weight: 500;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-detail-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 244px;
  grid-template-areas: 'article aside' 'comments aside';
  align-items: start;
  gap: 20px;
}

.forum-reading-page.console-resource-detail .forum-article,
.forum-reading-page.console-resource-detail .forum-comments {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
  box-shadow: none;
}

.forum-reading-page.console-resource-detail .forum-article {
  grid-area: article;
}

.forum-reading-page.console-resource-detail .forum-article__header {
  width: 100%;
  box-sizing: border-box;
  padding: 24px 24px 20px;
  border: 0;
  font-size: 15px;
}

.forum-reading-page.console-resource-detail .forum-article__heading {
  min-width: 0;
}

.forum-reading-page.console-resource-detail .forum-article h1 {
  max-width: 40ch;
  margin: 0;
  color: var(--color-text-primary);
  font-size: clamp(22px, 2vw, 28px);
  font-weight: 650;
  line-height: 1.4;
  letter-spacing: normal;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-article__delete {
  flex: 0 0 auto;
  margin-inline-start: auto;
  padding: 0 2px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  font: inherit;
  box-shadow: none;
  -webkit-appearance: none;
  appearance: none;
  transition: color var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-article__body {
  min-height: 0;
  padding: 0 24px 28px;
  color: var(--color-text-primary);
  font-size: 15px;
  line-height: 1.8;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-article__body > * {
  width: 100%;
  max-width: var(--forum-reading-measure);
  margin: 0;
}

.forum-reading-page.console-resource-detail .forum-article__body :deep(.resource-rich-content) {
  color: inherit;
  font-size: inherit;
  line-height: inherit;
}

.forum-reading-page.console-resource-detail .forum-article__body :deep(pre) {
  max-width: 100%;
  padding: 14px 16px;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
  line-height: 1.7;
  overscroll-behavior-x: contain;
}

.forum-reading-page.console-resource-detail .forum-article__body :deep(code) {
  background: var(--color-surface-soft);
  color: var(--color-text-primary);
}

.forum-reading-page.console-resource-detail .forum-article__body :deep(pre code) {
  padding: 0;
  background: transparent;
}

.forum-reading-page.console-resource-detail .forum-article__body :deep(blockquote) {
  border-inline-start-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-text-secondary);
}

.forum-reading-page.console-resource-detail .forum-article__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 18px;
  padding: 12px 24px;
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-surface);
  color: var(--color-text-muted);
  font-size: 13px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
}

.forum-reading-page.console-resource-detail .forum-article__footer button,
.forum-reading-page.console-resource-detail .forum-article__footer > span {
  display: inline-flex;
  min-height: 40px;
  align-items: center;
  gap: 6px;
}

.forum-reading-page.console-resource-detail .forum-like-action {
  padding: 0 2px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  font: inherit;
  box-shadow: none;
  -webkit-appearance: none;
  appearance: none;
  transition: color var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-like-action.is-active {
  color: var(--color-primary);
}

.forum-reading-page.console-resource-detail .forum-like-action.is-active svg {
  fill: currentColor;
  fill-opacity: .12;
}

.forum-reading-page.console-resource-detail .forum-detail-aside {
  display: grid;
  min-width: 0;
  grid-area: aside;
  gap: 16px;
}

.forum-reading-page.console-resource-detail .forum-post-info {
  min-width: 0;
  padding: 18px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-surface);
}

.forum-reading-page.console-resource-detail .forum-post-info h2 {
  margin: 0 0 12px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.5;
}

.forum-reading-page.console-resource-detail .forum-article__author {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  margin: 0;
}

.forum-reading-page.console-resource-detail .forum-article__avatar {
  display: grid;
  width: 40px;
  height: 40px;
  flex: 0 0 40px;
  place-items: center;
  border-radius: 12px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 16px;
  font-weight: 650;
}

.forum-reading-page.console-resource-detail .forum-post-info__name {
  display: grid;
  min-width: 0;
  justify-items: start;
  gap: 3px;
}

.forum-reading-page.console-resource-detail .forum-post-info__name strong {
  max-width: 100%;
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-article__official,
.forum-reading-page.console-resource-detail .forum-post-info__role {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: 4px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-article__official {
  color: var(--color-primary);
}

.forum-reading-page.console-resource-detail .forum-post-info__facts {
  display: grid;
  gap: 14px;
  margin: 18px 0 0;
  padding-top: 16px;
  border-top: 1px solid var(--color-border-subtle);
}

.forum-reading-page.console-resource-detail .forum-post-info__facts > div {
  display: grid;
  min-width: 0;
  gap: 4px;
}

.forum-reading-page.console-resource-detail .forum-post-info__facts dt {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}

.forum-reading-page.console-resource-detail .forum-post-info__facts dd {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.6;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-detail-disclaimer {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  padding: 0 2px;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.65;
}

.forum-reading-page.console-resource-detail .forum-detail-disclaimer > svg {
  flex: 0 0 auto;
  margin-top: 2px;
}

.forum-reading-page.console-resource-detail .forum-detail-disclaimer p {
  min-width: 0;
  margin: 0;
}

.forum-reading-page.console-resource-detail .forum-comments {
  grid-area: comments;
}

.forum-reading-page.console-resource-detail .forum-comments__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 20px;
  border: 0;
}

.forum-reading-page.console-resource-detail .forum-comments__panel {
  min-width: 0;
  border-top: 1px solid var(--color-border-subtle);
}

.forum-reading-page.console-resource-detail .forum-comments__header h2 {
  display: flex;
  min-width: 0;
  align-items: baseline;
  gap: 8px;
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.5;
}

.forum-reading-page.console-resource-detail .forum-comments__header h2 span {
  color: var(--color-text-muted);
  font-size: 13px;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
}

.forum-reading-page.console-resource-detail .forum-comments__header > button {
  display: inline-flex;
  min-height: 36px;
  flex: 0 0 auto;
  align-items: center;
  gap: 6px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
  font: inherit;
  font-size: 12px;
  transition: background-color var(--motion-fast) var(--ease-standard), color var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-comments__header > button svg {
  flex: 0 0 auto;
  transition: transform var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-comments__header > button svg.is-expanded {
  transform: rotate(180deg);
}

.forum-reading-page.console-resource-detail .forum-comments__list {
  display: grid;
  min-width: 0;
  padding: 0 20px;
}

.forum-reading-page.console-resource-detail .forum-comments__loading {
  display: grid;
  place-items: center;
  padding: 32px 20px;
}

.forum-reading-page.console-resource-detail .forum-comments__loading span {
  width: 24px;
  height: 24px;
  border: 2px solid var(--color-primary);
  border-top-color: transparent;
  border-radius: 50%;
  animation: detail-spin .8s linear infinite;
}

.forum-reading-page.console-resource-detail .forum-comments__empty {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 20px;
  color: var(--color-text-muted);
}

.forum-reading-page.console-resource-detail .forum-comments__empty > span {
  display: grid;
  width: 32px;
  height: 32px;
  flex: 0 0 32px;
  place-items: center;
  border-radius: 9px;
  background: var(--color-surface-soft);
}

.forum-reading-page.console-resource-detail .forum-comments__empty p {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
}

.forum-reading-page.console-resource-detail .forum-comment-composer {
  padding: 20px;
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-surface);
}

.forum-reading-page.console-resource-detail .forum-replying {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
  padding: 6px 10px;
  border-radius: 9px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 12px;
  line-height: 1.5;
}

.forum-reading-page.console-resource-detail .forum-replying > span {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 6px;
  overflow-wrap: anywhere;
}

.forum-reading-page.console-resource-detail .forum-replying > span svg {
  flex: 0 0 auto;
  margin-top: 2px;
}

.forum-reading-page.console-resource-detail .forum-replying button {
  display: inline-flex;
  min-height: 32px;
  flex: 0 0 auto;
  align-items: center;
  gap: 4px;
  padding: 0 6px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font: inherit;
  font-weight: 600;
}

.forum-reading-page.console-resource-detail .forum-comment-composer__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-top: 12px;
}

.forum-reading-page.console-resource-detail .forum-comment-composer__footer > span {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 6px;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.6;
}

.forum-reading-page.console-resource-detail .forum-comment-composer__footer > span svg {
  flex: 0 0 auto;
  margin-top: 2px;
}

.forum-reading-page.console-resource-detail .forum-comment-composer__footer > button {
  min-height: 36px;
  flex: 0 0 auto;
  padding: 0 14px;
  border: 1px solid var(--color-action);
  border-radius: 9px;
  background: var(--color-action);
  color: var(--color-on-action);
  cursor: pointer;
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  transition: background-color var(--motion-fast) var(--ease-standard), border-color var(--motion-fast) var(--ease-standard);
}

.forum-reading-page.console-resource-detail .forum-comment-composer__footer > button:disabled {
  cursor: not-allowed;
  opacity: .5;
}

.forum-reading-page.console-resource-detail .forum-detail-loading {
  display: grid;
  gap: 14px;
  padding: 24px;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
}

.forum-reading-page.console-resource-detail .forum-detail-loading span {
  height: 16px;
  border-radius: 6px;
  background: var(--color-surface-soft);
  animation: detail-pulse 1.5s ease-in-out infinite;
}

.forum-reading-page.console-resource-detail .forum-detail-loading span:first-child {
  width: 60%;
  height: 28px;
}

.forum-reading-page.console-resource-detail .forum-detail-loading span:nth-child(2) {
  width: 35%;
}

.forum-reading-page.console-resource-detail .forum-detail-loading span:last-child {
  height: 120px;
}

.forum-reading-page.console-resource-detail .forum-detail-back:focus-visible,
.forum-reading-page.console-resource-detail button:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}

@keyframes detail-pulse {
  0%, 100% { opacity: .5; }
  50% { opacity: 1; }
}

@keyframes detail-spin {
  to { transform: rotate(360deg); }
}

@media (hover: hover) and (pointer: fine) {
  .forum-reading-page.console-resource-detail .forum-detail-back:hover {
    border-color: var(--color-primary-border);
    background: var(--color-primary-soft);
    color: var(--color-primary);
  }

  .forum-reading-page.console-resource-detail .forum-like-action:hover {
    color: var(--color-primary);
  }

  .forum-reading-page.console-resource-detail .forum-article__delete:hover {
    color: var(--color-danger);
  }

  .forum-reading-page.console-resource-detail .forum-comments__header > button:hover,
  .forum-reading-page.console-resource-detail .forum-replying button:hover {
    background: var(--color-surface-soft);
    color: var(--color-primary);
  }

  .forum-reading-page.console-resource-detail .forum-comment-composer__footer > button:hover:not(:disabled) {
    border-color: var(--color-action-hover);
    background: var(--color-action-hover);
  }
}

@media (max-width: 1100px) {
  .forum-reading-page.console-resource-detail .forum-detail-layout {
    grid-template-columns: minmax(0, 1fr);
    grid-template-areas: 'article' 'aside' 'comments';
    gap: 16px;
  }

  .forum-reading-page.console-resource-detail .forum-post-info {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr);
    align-items: center;
    gap: 20px;
  }

  .forum-reading-page.console-resource-detail .forum-post-info__facts {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-self: stretch;
    align-content: center;
    margin: 0;
    padding: 0;
    border: 0;
  }
}

@media (max-width: 640px) {
  .forum-reading-page.console-resource-detail .forum-detail-nav {
    margin-bottom: 12px;
  }

  .forum-reading-page.console-resource-detail .forum-article,
  .forum-reading-page.console-resource-detail .forum-comments {
    border-radius: 14px;
  }

  .forum-reading-page.console-resource-detail .forum-article__header {
    padding: 20px 16px 16px;
  }

  .forum-reading-page.console-resource-detail .forum-article__body {
    padding: 0 16px 22px;
  }

  .forum-reading-page.console-resource-detail .forum-article__footer {
    gap: 8px 12px;
    padding: 10px 16px;
    font-size: 12px;
  }

  .forum-reading-page.console-resource-detail .forum-post-info {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    padding: 16px;
  }

  .forum-reading-page.console-resource-detail .forum-post-info__facts {
    gap: 12px;
  }

  .forum-reading-page.console-resource-detail .forum-comments__header,
  .forum-reading-page.console-resource-detail .forum-comment-composer {
    padding: 16px;
  }

  .forum-reading-page.console-resource-detail .forum-comments__list {
    padding-inline: 16px;
  }

  .forum-reading-page.console-resource-detail .forum-comments__empty {
    padding: 16px;
  }

  .forum-reading-page.console-resource-detail .forum-comment-composer__footer {
    align-items: stretch;
    flex-direction: column;
    gap: 12px;
  }

  .forum-reading-page.console-resource-detail .forum-comment-composer__footer > button {
    width: 100%;
  }
}

@media (pointer: coarse) {
  .forum-reading-page.console-resource-detail .forum-detail-back,
  .forum-reading-page.console-resource-detail .forum-article__footer button,
  .forum-reading-page.console-resource-detail .forum-comments__header > button,
  .forum-reading-page.console-resource-detail .forum-replying button,
  .forum-reading-page.console-resource-detail .forum-comment-composer__footer > button {
    min-height: 44px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .forum-reading-page.console-resource-detail .forum-detail-loading span,
  .forum-reading-page.console-resource-detail .forum-comments__loading span {
    animation: none;
  }

  .forum-reading-page.console-resource-detail button,
  .forum-reading-page.console-resource-detail .forum-detail-back,
  .forum-reading-page.console-resource-detail .forum-comments__header > button svg {
    transition: none;
  }
}

@media (forced-colors: active) {
  .forum-reading-page.console-resource-detail .forum-article__footer button.is-active {
    outline: 2px solid Highlight;
    outline-offset: -3px;
  }
}
</style>
