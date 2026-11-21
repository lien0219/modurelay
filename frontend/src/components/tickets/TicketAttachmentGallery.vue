<template>
  <section v-if="attachments.length" class="ticket-attachments" :aria-label="t(copyKey('title'))">
    <h3>{{ t(copyKey('title')) }}</h3>
    <ul class="ticket-attachment-list">
      <li v-for="attachment in attachments" :key="attachment.id" class="ticket-attachment-item">
        <button
          class="ticket-attachment-button"
          type="button"
          data-testid="ticket-attachment-thumbnail"
          :disabled="!previewUrls[attachment.id]"
          :aria-label="t(copyKey('view')) + ': ' + attachment.file_name"
          @click="selectedAttachmentId = attachment.id"
        >
          <span class="ticket-attachment-thumb">
            <img v-if="previewUrls[attachment.id]" :src="previewUrls[attachment.id]" alt="" />
            <span v-else-if="loadingIds[attachment.id]" class="ticket-attachment-loading" aria-hidden="true"></span>
            <Icon v-else name="image" size="md" aria-hidden="true" />
          </span>
          <span class="ticket-attachment-copy">
            <strong :title="attachment.file_name">{{ attachment.file_name }}</strong>
            <small>{{ formatSize(attachment.size_bytes) }}</small>
          </span>
          <Icon name="eye" size="sm" aria-hidden="true" />
        </button>
        <p v-if="errors[attachment.id]" class="ticket-attachment-error" role="alert">
          {{ t(copyKey('loadFailed')) }}
          <button type="button" class="ticket-attachment-retry" @click="loadAttachment(attachment)">{{ t(copyKey('retry')) }}</button>
        </p>
      </li>
    </ul>

    <BaseDialog :show="selectedAttachment !== null" :title="selectedAttachment?.file_name || t(copyKey('title'))" width="wide" @close="selectedAttachmentId = null">
      <div class="ticket-attachment-viewer" data-testid="ticket-attachment-viewer">
        <img v-if="selectedAttachment && previewUrls[selectedAttachment.id]" :src="previewUrls[selectedAttachment.id]" :alt="selectedAttachment.file_name" />
        <p v-else role="status">{{ t(copyKey('loadFailed')) }}</p>
      </div>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { ticketsAPI, type TicketAttachment } from '@/api/tickets'
import adminTicketsAPI from '@/api/admin/tickets'

const props = defineProps<{
  ticketId: number
  attachments: TicketAttachment[]
  audience: 'user' | 'admin'
}>()
const { t } = useI18n()
const previewUrls = ref<Record<number, string>>({})
const loadingIds = ref<Record<number, boolean>>({})
const errors = ref<Record<number, boolean>>({})
const selectedAttachmentId = ref<number | null>(null)
const selectedAttachment = computed(() => props.attachments.find(item => item.id === selectedAttachmentId.value) ?? null)
let requestVersion = 0

function copyKey(key: string) {
  return `${props.audience === 'admin' ? 'admin.tickets' : 'tickets'}.attachments.${key}`
}

function revokePreviewUrls() {
  Object.values(previewUrls.value).forEach(url => URL.revokeObjectURL(url))
  previewUrls.value = {}
}

async function loadAttachment(attachment: TicketAttachment, version = requestVersion) {
  loadingIds.value = { ...loadingIds.value, [attachment.id]: true }
  errors.value = { ...errors.value, [attachment.id]: false }
  try {
    const response = props.audience === 'admin'
      ? await adminTicketsAPI.attachment(props.ticketId, attachment.id)
      : await ticketsAPI.attachment(props.ticketId, attachment.id)
    if (version !== requestVersion) return
    previewUrls.value = { ...previewUrls.value, [attachment.id]: URL.createObjectURL(response.data) }
  } catch {
    if (version === requestVersion) errors.value = { ...errors.value, [attachment.id]: true }
  } finally {
    if (version === requestVersion) loadingIds.value = { ...loadingIds.value, [attachment.id]: false }
  }
}

watch(
  () => [props.ticketId, props.audience, props.attachments.map(item => item.id).join(',')],
  () => {
    const version = ++requestVersion
    selectedAttachmentId.value = null
    revokePreviewUrls()
    loadingIds.value = {}
    errors.value = {}
    props.attachments.forEach(attachment => { void loadAttachment(attachment, version) })
  },
  { immediate: true },
)

function formatSize(size: number) {
  if (size < 1024 * 1024) return `${Math.max(1, Math.round(size / 1024))} KB`
  return `${(size / (1024 * 1024)).toFixed(1)} MB`
}

onBeforeUnmount(() => {
  requestVersion++
  revokePreviewUrls()
})
</script>

<style scoped>
.ticket-attachments { display: grid; min-width: 0; gap: 10px; }
.ticket-attachments h3 { margin: 0; color: var(--color-text-primary); font-size: 14px; font-weight: 650; }
.ticket-attachment-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 210px), 1fr)); gap: 8px; margin: 0; padding: 0; list-style: none; }
.ticket-attachment-item { min-width: 0; }
.ticket-attachment-button { display: grid; width: 100%; min-width: 0; min-height: 68px; grid-template-columns: 52px minmax(0, 1fr) 16px; align-items: center; gap: 10px; border: 1px solid var(--color-border-subtle); border-radius: 10px; background: var(--color-surface); padding: 7px 10px; color: var(--color-text-secondary); text-align: start; cursor: pointer; transition: border-color 160ms ease, background-color 160ms ease; }
.ticket-attachment-button:hover:not(:disabled) { border-color: var(--color-primary-border); background: var(--color-surface-soft); }
.ticket-attachment-button:focus-visible { outline: 2px solid var(--color-primary-ring); outline-offset: 2px; }
.ticket-attachment-button:disabled { cursor: wait; }
.ticket-attachment-thumb { display: grid; width: 52px; height: 52px; place-items: center; overflow: hidden; border: 1px solid var(--color-border-subtle); border-radius: 7px; background: var(--color-surface-soft); color: var(--color-text-muted); }
.ticket-attachment-thumb img { width: 100%; height: 100%; object-fit: cover; }
.ticket-attachment-copy { display: grid; min-width: 0; gap: 3px; }
.ticket-attachment-copy strong { overflow: hidden; color: var(--color-text-primary); font-size: 12px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.ticket-attachment-copy small { color: var(--color-text-muted); font-size: 11px; }
.ticket-attachment-loading { width: 16px; height: 16px; border: 2px solid var(--color-border); border-top-color: var(--color-primary); border-radius: 50%; animation: ticket-attachment-spin 750ms linear infinite; }
.ticket-attachment-error { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; margin: 4px 0 0; color: var(--color-danger); font-size: 12px; }
.ticket-attachment-retry { color: var(--color-primary); text-decoration: underline; text-underline-offset: 2px; }
.ticket-attachment-viewer { display: grid; min-height: 120px; place-items: center; }
.ticket-attachment-viewer img { display: block; max-width: 100%; max-height: min(68vh, 680px); object-fit: contain; }
.ticket-attachment-viewer p { color: var(--color-text-secondary); }
@keyframes ticket-attachment-spin { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) { .ticket-attachment-button { transition: none; } .ticket-attachment-loading { animation-duration: 1.6s; } }
</style>
