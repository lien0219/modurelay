<template>
  <article class="resource-comment" :class="{ 'resource-comment--reply': comment.parent_id }" :aria-label="t('resourceCenter.commentNumber', { number: comment.id })">
    <div class="resource-comment__avatar" aria-hidden="true">{{ comment.author.username.slice(0, 1).toUpperCase() }}</div>
    <div class="resource-comment__body">
      <header class="resource-comment__header">
        <div class="resource-comment__identity">
          <div class="resource-comment__name-row">
            <strong>{{ comment.author.username }}</strong>
            <span v-if="comment.author.role === 'admin'" class="is-official">
              <Icon name="badge" size="xs" aria-hidden="true" />
              {{ t('resourceCenter.official') }}
            </span>
          </div>
          <div class="resource-comment__meta">
            <time :datetime="comment.created_at">{{ formatDate(comment.created_at) }}</time>
            <span class="resource-comment__number">#{{ comment.id }}</span>
          </div>
        </div>
      </header>

      <p v-if="comment.parent_id" class="resource-comment__reply-target">
        <Icon name="chatBubble" size="xs" aria-hidden="true" />
        {{ t('resourceCenter.replyReference', { id: comment.parent_id }) }}
      </p>
      <ResourceRichContent class="resource-comment__content" :content="comment.content" />
      <p v-if="comment.status === 'deleted'" class="resource-comment__deleted">{{ t('resourceCenter.deleted') }}</p>

      <footer class="resource-comment__actions">
        <button
          v-if="comment.status !== 'deleted'"
          type="button"
          class="forum-like-action"
          :class="{ 'is-active': comment.liked }"
          :aria-label="comment.liked ? t('resourceCenter.liked') : t('resourceCenter.like')"
          :aria-pressed="comment.liked"
          @click="$emit('like', comment)"
        >
          <Icon name="thumbsUp" size="sm" aria-hidden="true" />
          <span class="forum-like-action__count">{{ comment.like_count }}</span>
        </button>
        <button v-if="comment.status !== 'deleted'" type="button" class="resource-comment__reply" @click="$emit('reply', comment)">
          <Icon name="chatBubble" size="sm" aria-hidden="true" />
          {{ t('resourceCenter.reply') }}
        </button>
        <button
          v-if="canDelete && comment.status !== 'deleted'"
          type="button"
          class="resource-comment__delete"
          :title="t('admin.resourceCenter.deleteComment')"
          :aria-label="t('admin.resourceCenter.deleteComment')"
          @click="$emit('delete', comment)"
        >
          <Icon name="trash" size="sm" aria-hidden="true" />
          {{ t('common.delete') }}
        </button>
      </footer>
    </div>
  </article>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ResourceRichContent from './ResourceRichContent.vue'
import type { ResourceComment } from '@/types'

defineOptions({ name: 'ResourceCommentItem' })
withDefaults(defineProps<{ comment: ResourceComment; canDelete?: boolean }>(), { canDelete: false })
defineEmits<{ reply: [comment: ResourceComment]; like: [comment: ResourceComment]; delete: [comment: ResourceComment] }>()
const { t, locale } = useI18n()

function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}
</script>

<style scoped>
.resource-comment {
  display: grid;
  min-width: 0;
  grid-template-columns: 34px minmax(0, 1fr);
  gap: 12px;
  padding: 20px 0;
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-primary);
}

.resource-comment:last-child {
  border-bottom: 0;
}

.resource-comment--reply {
  margin-left: 22px;
  padding-left: 12px;
  border-left: 2px solid var(--color-primary-border);
}

.resource-comment__avatar {
  display: grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border-radius: 11px;
  background: var(--color-surface-soft);
  color: var(--color-text-secondary);
  font-size: 14px;
  font-weight: 600;
}

.resource-comment__body,
.resource-comment__identity {
  min-width: 0;
}

.resource-comment__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

.resource-comment__identity {
  display: grid;
  gap: 4px;
}

.resource-comment__name-row,
.resource-comment__meta {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
}

.resource-comment__name-row strong {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.resource-comment__name-row .is-official {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--color-primary);
  font-size: 12px;
  line-height: 1.5;
}

.resource-comment__name-row .is-official svg {
  flex: 0 0 auto;
}

.resource-comment__meta {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
}

.resource-comment__number {
  white-space: nowrap;
}

.resource-comment__reply-target {
  display: flex;
  align-items: center;
  gap: 5px;
  margin: 10px 0 0;
  color: var(--color-primary);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.resource-comment__reply-target svg {
  flex: 0 0 auto;
}

.resource-comment__content {
  min-width: 0;
  margin-top: 10px;
  color: var(--color-text-primary);
  font-size: 14px;
  line-height: 1.75;
  overflow-wrap: anywhere;
}

.resource-comment__deleted {
  margin: 8px 0 0;
  color: var(--color-danger);
  font-size: 12px;
  line-height: 1.5;
}

.resource-comment__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  margin: 8px 0 0 -6px;
}

.resource-comment .resource-comment__actions button {
  display: inline-flex;
  min-width: 40px;
  min-height: 40px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 0 6px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  box-shadow: none;
  color: var(--color-text-secondary);
  cursor: pointer;
  font: inherit;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  -webkit-appearance: none;
  appearance: none;
  transition: color var(--motion-fast) var(--ease-standard);
}

.resource-comment__actions svg {
  flex: 0 0 auto;
}

.resource-comment .resource-comment__actions .forum-like-action.is-active {
  color: var(--color-primary);
}

.forum-like-action.is-active svg {
  fill: currentColor;
  fill-opacity: .12;
}

.forum-like-action__count {
  font-variant-numeric: tabular-nums;
}

.resource-comment .resource-comment__actions .resource-comment__delete {
  flex: 0 0 auto;
  margin-inline-start: auto;
}

.resource-comment button:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 3px;
}

@media (hover: hover) and (pointer: fine) {
  .resource-comment .resource-comment__delete:hover {
    color: var(--color-danger);
  }

  .resource-comment .resource-comment__actions :is(.forum-like-action, .resource-comment__reply):hover {
    color: var(--color-primary);
  }
}

@media (max-width: 640px) {
  .resource-comment {
    grid-template-columns: 30px minmax(0, 1fr);
    gap: 10px;
    padding-block: 16px;
  }

  .resource-comment__avatar {
    width: 30px;
    height: 30px;
    border-radius: 10px;
    font-size: 13px;
  }

  .resource-comment--reply {
    margin-left: 8px;
    padding-left: 10px;
  }
}

@media (pointer: coarse) {
  .resource-comment .resource-comment__actions button {
    min-height: 44px;
    min-width: 44px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .resource-comment .resource-comment__delete,
  .resource-comment .resource-comment__actions button {
    transition: none;
  }
}

@media (forced-colors: active) {
  .resource-comment .resource-comment__actions button.is-active {
    outline: 2px solid Highlight;
    outline-offset: -3px;
  }
}
</style>
