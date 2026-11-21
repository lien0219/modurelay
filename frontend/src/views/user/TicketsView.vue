<template>
  <AppLayout>
    <main class="console-data-page tickets-page" data-testid="tickets-page">
      <header class="console-data-heading">
        <div class="min-w-0">
          <h1 class="console-data-title">{{ t('tickets.title') }}</h1>
        </div>
        <button class="btn btn-primary tickets-new-button" data-testid="ticket-create" @click="openCreate">
          <Icon name="plus" size="sm" aria-hidden="true" />
          {{ t('tickets.newTicket') }}
        </button>
      </header>

      <section class="tickets-workspace" :aria-busy="loading">
        <form class="tickets-toolbar glass-panel" role="search" @submit.prevent="applySearch">
          <label class="tickets-search-field">
            <span class="sr-only">{{ t('tickets.searchPlaceholder') }}</span>
            <Icon name="search" size="sm" aria-hidden="true" />
            <input v-model="searchInput" class="input tickets-search-input" type="search" :placeholder="t('tickets.searchPlaceholder')" />
          </label>
          <Select v-model="statusFilter" :options="statusOptions" :aria-label="t('tickets.allStatuses')" />
          <button class="btn btn-secondary" type="submit" :disabled="loading">{{ t('common.search') }}</button>
          <button
            v-if="hasActiveFilters"
            class="btn btn-secondary"
            type="button"
            :disabled="loading"
            data-testid="ticket-reset-filters"
            @click="resetFilters"
          >
            <Icon name="eraser" size="sm" aria-hidden="true" />
            {{ t('common.reset') }}
          </button>
          <button
            class="btn btn-secondary btn-icon"
            type="button"
            :disabled="loading"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            @click="loadTickets"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
          </button>
        </form>

        <p v-if="listError" class="tickets-error" role="alert">{{ listError }}</p>
        <div v-if="loading && !tickets.length" class="tickets-state" role="status">{{ t('common.loading') }}</div>
        <div v-else-if="!tickets.length" class="tickets-state tickets-empty">
          <span class="tickets-empty-icon"><Icon name="chat" size="lg" aria-hidden="true" /></span>
          <h2>{{ t('tickets.empty') }}</h2>
          <button class="btn btn-secondary" @click="openCreate">{{ t('tickets.newTicket') }}</button>
        </div>
        <div v-else class="tickets-table-wrap">
          <table class="tickets-table">
            <thead>
              <tr>
                <th scope="col">{{ t('tickets.fields.subject') }}</th>
                <th scope="col">{{ t('tickets.fields.category') }}</th>
                <th scope="col">{{ t('tickets.fields.priority') }}</th>
                <th scope="col">{{ t('tickets.statusLabel') }}</th>
                <th scope="col">{{ t('tickets.lastUpdated') }}</th>
                <th scope="col"><span class="sr-only">{{ t('tickets.openTicket') }}</span></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="ticket in tickets" :key="ticket.id" data-testid="ticket-row">
                <td class="tickets-subject-cell">
                  <button class="tickets-subject-link" type="button" @click="openDetail(ticket.id)">
                    <span class="tickets-id">#{{ ticket.id }}</span>
                    <span class="tickets-subject-copy">
                      <strong>{{ ticket.subject }}</strong>
                      <small v-if="ticket.latest_message">{{ ticket.latest_message }}</small>
                    </span>
                  </button>
                </td>
                <td><span class="tickets-category">{{ t('tickets.category.' + ticket.category) }}</span></td>
                <td><span class="tickets-priority" :class="'tickets-priority-' + ticket.priority">{{ t('tickets.priority.' + ticket.priority) }}</span></td>
                <td><span class="tickets-status" :class="'tickets-status-' + ticket.status">{{ t('tickets.status.' + ticket.status) }}</span></td>
                <td class="tickets-date">{{ formatDate(ticket.updated_at) }}</td>
                <td class="tickets-action-cell"><button class="btn btn-secondary btn-sm" @click="openDetail(ticket.id)">{{ t('tickets.openTicket') }}</button></td>
              </tr>
            </tbody>
          </table>
        </div>
        <Pagination v-if="total > 0" class="console-data-pagination" :page="page" :total="total" :page-size="pageSize" @update:page="changePage" @update:pageSize="changePageSize" />
      </section>
    </main>

    <BaseDialog :show="showCreate" :title="t('tickets.createTitle')" width="wide" :show-close-button="!submitting" :close-on-escape="!submitting" @close="closeCreate">
      <form class="tickets-form" data-testid="ticket-create-form" @submit.prevent="submitTicket">
        <p v-if="formError" class="tickets-error" role="alert">{{ formError }}</p>
        <div class="tickets-form-grid">
          <label class="tickets-field tickets-subject-field" for="ticket-subject">
            <span class="input-label">{{ t('tickets.fields.subject') }} <span aria-hidden="true">*</span></span>
            <input id="ticket-subject" v-model.trim="draft.subject" class="input" maxlength="120" required :placeholder="t('tickets.subjectPlaceholder')" :aria-invalid="!!subjectError" aria-describedby="ticket-subject-error" />
            <span class="tickets-character-count">{{ draft.subject.length }}/120</span>
            <span v-if="subjectError" id="ticket-subject-error" class="tickets-field-error" role="alert">{{ subjectError }}</span>
          </label>
          <Select v-model="draft.category" :label="t('tickets.fields.category')" :options="categoryOptions" required />
          <Select v-model="draft.priority" :label="t('tickets.fields.priority')" :options="priorityOptions" required />
          <label class="tickets-field tickets-content-field" for="ticket-content">
            <span class="input-label">{{ t('tickets.fields.content') }} <span aria-hidden="true">*</span></span>
            <textarea id="ticket-content" v-model.trim="draft.content" class="input tickets-textarea" rows="6" maxlength="10000" required :placeholder="t('tickets.contentPlaceholder')" :aria-invalid="!!contentError" aria-describedby="ticket-content-error" />
            <span class="tickets-character-count">{{ draft.content.length }}/10000</span>
            <span v-if="contentError" id="ticket-content-error" class="tickets-field-error" role="alert">{{ contentError }}</span>
          </label>
        </div>
        <section class="tickets-attachments" aria-labelledby="ticket-attachments-label">
          <div class="tickets-attachments-heading">
            <div>
              <h3 id="ticket-attachments-label" class="input-label">{{ t('tickets.attachments.label') }}</h3>
              <p>{{ t('tickets.attachments.hint') }}</p>
            </div>
            <button
              class="btn btn-secondary btn-sm"
              type="button"
              data-testid="ticket-attachment-add"
              :disabled="submitting || selectedFiles.length >= MAX_TICKET_ATTACHMENT_COUNT"
              @click="attachmentInput?.click()"
            >
              <Icon name="plus" size="sm" aria-hidden="true" />
              {{ t('tickets.attachments.add') }}
            </button>
            <input
              ref="attachmentInput"
              class="tickets-attachment-input"
              type="file"
              accept="image/jpeg,image/png,image/webp"
              multiple
              :disabled="submitting || selectedFiles.length >= MAX_TICKET_ATTACHMENT_COUNT"
              data-testid="ticket-attachment-input"
              :aria-label="t('tickets.attachments.add')"
              @change="onAttachmentChange"
            />
          </div>
          <ul v-if="selectedFiles.length" class="tickets-attachment-previews">
            <li v-for="(item, index) in selectedFiles" :key="item.previewUrl" data-testid="ticket-attachment-preview">
              <img :src="item.previewUrl" :alt="item.file.name" />
              <span class="tickets-attachment-file-name" :title="item.file.name">{{ item.file.name }}</span>
              <button
                class="tickets-attachment-remove"
                type="button"
                :aria-label="t('tickets.attachments.remove', { name: item.file.name })"
                data-testid="ticket-attachment-remove"
                :disabled="submitting"
                @click="removeSelectedAttachment(index)"
              >
                <Icon name="x" size="sm" aria-hidden="true" />
              </button>
            </li>
          </ul>
          <p v-if="attachmentError" class="tickets-field-error" role="alert">{{ attachmentError }}</p>
        </section>
        <div class="tickets-dialog-actions">
          <button class="btn btn-secondary" type="button" :disabled="submitting" @click="closeCreate">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" type="submit" :disabled="submitting" :aria-busy="submitting">{{ submitting ? t('common.processing') : t('tickets.submit') }}</button>
        </div>
      </form>
    </BaseDialog>

    <BaseDialog :show="selectedTicketId !== null" :title="t('tickets.detailTitle')" width="wide" @close="closeDetail">
      <div v-if="detailLoading" class="tickets-state" role="status">{{ t('common.loading') }}</div>
      <p v-else-if="detailError" class="tickets-error" role="alert">{{ detailError }}</p>
      <section v-else-if="selectedTicket" class="ticket-conversation" :aria-label="selectedTicket.subject">
        <header class="ticket-conversation-header">
          <div class="min-w-0">
            <p class="tickets-id">#{{ selectedTicket.id }}</p>
            <h2>{{ selectedTicket.subject }}</h2>
            <p class="ticket-conversation-meta">{{ t('tickets.createdAt', { value: formatDate(selectedTicket.created_at) }) }}</p>
          </div>
          <span class="tickets-status" :class="'tickets-status-' + selectedTicket.status">{{ t('tickets.status.' + selectedTicket.status) }}</span>
        </header>

        <div class="ticket-messages" aria-live="polite">
          <p v-if="!selectedTicket.messages?.length" class="ticket-no-messages">{{ t('tickets.noMessages') }}</p>
          <article v-for="message in selectedTicket.messages || []" :key="message.id" class="ticket-message" :class="{ 'ticket-message-user': message.sender_type === 'user' }">
            <div class="ticket-message-meta">
              <strong>{{ message.sender_type === 'admin' ? (message.sender_name || t('tickets.adminMessage')) : t('tickets.userMessage') }}</strong>
              <time :datetime="message.created_at">{{ formatDate(message.created_at) }}</time>
            </div>
            <p>{{ message.content }}</p>
            <TicketAttachmentGallery
              v-if="message.id === initialUserMessageId"
              :ticket-id="selectedTicket.id"
              :attachments="selectedTicket.attachments || []"
              audience="user"
            />
          </article>
        </div>

        <form v-if="selectedTicket.status !== 'closed'" class="ticket-reply-form" @submit.prevent="sendReply">
          <label class="tickets-field" for="ticket-reply">
            <span class="input-label">{{ t('tickets.fields.reply') }}</span>
            <textarea id="ticket-reply" v-model.trim="replyText" class="input tickets-textarea" rows="4" maxlength="10000" :placeholder="t('tickets.replyPlaceholder')" :aria-invalid="!!replyError" aria-describedby="ticket-reply-error" />
            <span v-if="replyError" id="ticket-reply-error" class="tickets-field-error" role="alert">{{ replyError }}</span>
          </label>
          <div class="tickets-dialog-actions">
            <button class="btn btn-secondary" type="button" :disabled="detailSubmitting" @click="closeTicket">{{ detailSubmitting ? t('common.processing') : t('tickets.closeTicket') }}</button>
            <button class="btn btn-primary" type="submit" :disabled="detailSubmitting" :aria-busy="detailSubmitting">{{ t('tickets.sendReply') }}</button>
          </div>
        </form>
        <p v-else class="ticket-closed-note" role="status">{{ t('tickets.closedNotice') }}</p>
      </section>
    </BaseDialog>

    <BaseDialog :show="showCloseConfirm" :title="t('tickets.closeTicket')" width="narrow" @close="showCloseConfirm = false">
      <p class="text-sm text-[var(--color-text-secondary)]">{{ t('tickets.closeConfirm') }}</p>
      <template #footer>
        <div class="tickets-dialog-actions">
          <button class="btn btn-secondary" type="button" :disabled="detailSubmitting" @click="showCloseConfirm = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" type="button" :disabled="detailSubmitting" @click="confirmCloseTicket">{{ detailSubmitting ? t('common.processing') : t('tickets.closeTicket') }}</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import TicketAttachmentGallery from '@/components/tickets/TicketAttachmentGallery.vue'
import { ticketsAPI, type SupportTicket, type SupportTicketDetail, type TicketCategory, type TicketPriority, type TicketStatus } from '@/api/tickets'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { MAX_TICKET_ATTACHMENT_COUNT, validateTicketImageFile, type TicketImageValidationError } from '@/utils/ticketAttachments'
import '@/styles/console-data-pages.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const tickets = ref<SupportTicket[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const listError = ref('')
const searchInput = ref('')
const search = ref('')
const statusFilter = ref<TicketStatus | ''>('')
const showCreate = ref(false)
const submitting = ref(false)
const formError = ref('')
const subjectError = ref('')
const contentError = ref('')
const attachmentError = ref('')
const selectedFiles = ref<Array<{ file: File; previewUrl: string }>>([])
const attachmentInput = ref<HTMLInputElement | null>(null)
const selectedTicketId = ref<number | null>(null)
const selectedTicket = ref<SupportTicketDetail | null>(null)
const initialUserMessageId = computed(() => selectedTicket.value?.messages.find(message => message.sender_type === 'user')?.id ?? null)
const detailLoading = ref(false)
const detailError = ref('')
const detailSubmitting = ref(false)
const showCloseConfirm = ref(false)
const replyText = ref('')
const replyError = ref('')
let listRequest = 0
let detailRequest = 0
let attachmentValidationRequest = 0

const draft = reactive<{ subject: string; category: TicketCategory; priority: TicketPriority; content: string }>({
  subject: '', category: 'technical', priority: 'normal', content: '',
})

const statusOptions = computed(() => [
  { value: '', label: t('tickets.allStatuses') },
  ...(['open', 'pending_user', 'pending_admin', 'closed'] as TicketStatus[]).map(value => ({ value, label: t('tickets.status.' + value) })),
])
const hasActiveFilters = computed(() => Boolean(search.value || statusFilter.value))
const categoryOptions = computed(() => (['technical', 'billing', 'account', 'partnership', 'other'] as TicketCategory[]).map(value => ({ value, label: t('tickets.category.' + value) })))
const priorityOptions = computed(() => (['low', 'normal', 'high'] as TicketPriority[]).map(value => ({ value, label: t('tickets.priority.' + value) })))

async function loadTickets() {
  const request = ++listRequest
  loading.value = true
  listError.value = ''
  try {
    const { data } = await ticketsAPI.list({ page: page.value, page_size: pageSize.value, status: statusFilter.value, q: search.value })
    if (request !== listRequest) return
    tickets.value = data.items || []
    total.value = data.total || 0
  } catch (error) {
    if (request === listRequest) listError.value = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.loadFailed'))
  } finally {
    if (request === listRequest) loading.value = false
  }
}

function applySearch() {
  search.value = searchInput.value.trim()
  page.value = 1
  void loadTickets()
}

function changePage(value: number) {
  page.value = value
  void loadTickets()
}

function changePageSize(value: number) {
  pageSize.value = value
  changePage(1)
}

function resetFilters() {
  searchInput.value = ''
  search.value = ''
  page.value = 1
  if (statusFilter.value) {
    statusFilter.value = ''
    return
  }
  void loadTickets()
}

function openCreate() {
  clearSelectedAttachments()
  Object.assign(draft, { subject: '', category: 'technical', priority: 'normal', content: '' })
  formError.value = ''
  subjectError.value = ''
  contentError.value = ''
  showCreate.value = true
}

function closeCreate() {
  if (!submitting.value) {
    showCreate.value = false
    clearSelectedAttachments()
  }
}

function clearSelectedAttachments() {
  attachmentValidationRequest++
  selectedFiles.value.forEach(item => URL.revokeObjectURL(item.previewUrl))
  selectedFiles.value = []
  attachmentError.value = ''
  if (attachmentInput.value) attachmentInput.value.value = ''
}

function attachmentValidationMessage(error: TicketImageValidationError) {
  return t(`tickets.attachments.errors.${error}`)
}

async function onAttachmentChange(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  attachmentError.value = ''
  if (!files.length) return
  if (selectedFiles.value.length + files.length > MAX_TICKET_ATTACHMENT_COUNT) {
    attachmentError.value = t('tickets.attachments.errors.count', { count: MAX_TICKET_ATTACHMENT_COUNT })
    return
  }

  const request = ++attachmentValidationRequest
  const validated: Array<{ file: File; previewUrl: string }> = []
  for (const file of files) {
    const error = await validateTicketImageFile(file)
    if (request !== attachmentValidationRequest) return
    if (error) {
      validated.forEach(item => URL.revokeObjectURL(item.previewUrl))
      attachmentError.value = attachmentValidationMessage(error)
      return
    }
    validated.push({ file, previewUrl: URL.createObjectURL(file) })
  }
  selectedFiles.value = [...selectedFiles.value, ...validated]
}

function removeSelectedAttachment(index: number) {
  const [removed] = selectedFiles.value.splice(index, 1)
  if (removed) URL.revokeObjectURL(removed.previewUrl)
  attachmentError.value = ''
}

async function submitTicket() {
  if (submitting.value) return
  subjectError.value = draft.subject ? '' : t('tickets.validation.subject')
  contentError.value = draft.content ? '' : t('tickets.validation.content')
  if (subjectError.value || contentError.value) {
    document.getElementById(subjectError.value ? 'ticket-subject' : 'ticket-content')?.focus()
    return
  }
  submitting.value = true
  formError.value = ''
  try {
    let payload: typeof draft | FormData = { ...draft }
    if (selectedFiles.value.length) {
      const formData = new FormData()
      formData.append('subject', draft.subject)
      formData.append('category', draft.category)
      formData.append('priority', draft.priority)
      formData.append('content', draft.content)
      selectedFiles.value.forEach(item => formData.append('attachments', item.file))
      payload = formData
    }
    const { data } = await ticketsAPI.create(payload)
    showCreate.value = false
    clearSelectedAttachments()
    appStore.showSuccess(t('tickets.createSuccess'))
    await loadTickets()
    if (data?.id) void openDetail(data.id)
  } catch (error) {
    formError.value = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.submitFailed'))
  } finally {
    submitting.value = false
  }
}

async function openDetail(id: number) {
  const request = ++detailRequest
  selectedTicketId.value = id
  const cachedTicket = tickets.value.find(ticket => ticket.id === id)
  selectedTicket.value = cachedTicket ? { ...cachedTicket, messages: [], attachments: [] } : null
  detailError.value = ''
  replyError.value = ''
  replyText.value = ''
  detailLoading.value = true
  try {
    const { data } = await ticketsAPI.detail(id)
    if (request === detailRequest && selectedTicketId.value === id) selectedTicket.value = data
  } catch (error) {
    if (request === detailRequest) detailError.value = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.loadFailed'))
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

function closeDetail() {
  if (detailSubmitting.value) return
  detailRequest++
  selectedTicketId.value = null
  selectedTicket.value = null
  replyText.value = ''
}

async function sendReply() {
  if (!selectedTicket.value || detailSubmitting.value) return
  if (!replyText.value.trim()) {
    replyError.value = t('tickets.validation.reply')
    document.getElementById('ticket-reply')?.focus()
    return
  }
  detailSubmitting.value = true
  replyError.value = ''
  try {
    const { data } = await ticketsAPI.reply(selectedTicket.value.id, replyText.value.trim())
    selectedTicket.value = data
    replyText.value = ''
    appStore.showSuccess(t('tickets.replySuccess'))
    await loadTickets()
  } catch (error) {
    replyError.value = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.replyFailed'))
  } finally {
    detailSubmitting.value = false
  }
}

async function closeTicket() {
  if (!selectedTicket.value || detailSubmitting.value) return
  showCloseConfirm.value = true
}

async function confirmCloseTicket() {
  if (!selectedTicket.value || detailSubmitting.value) return
  detailSubmitting.value = true
  try {
    const { data } = await ticketsAPI.close(selectedTicket.value.id)
    selectedTicket.value = data
    showCloseConfirm.value = false
    appStore.showSuccess(t('tickets.closeSuccess'))
    await loadTickets()
  } catch (error) {
    detailError.value = extractI18nErrorMessage(error, t, 'tickets.errors', t('tickets.closeFailed'))
  } finally {
    detailSubmitting.value = false
  }
}

function formatDate(value?: string | null) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale.value.startsWith('zh') ? 'zh-CN' : 'en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

watch(statusFilter, () => { page.value = 1; void loadTickets() })
onMounted(() => { void loadTickets() })
onBeforeUnmount(clearSelectedAttachments)
</script>

<style scoped>
.tickets-page { display: flex; min-width: 0; flex-direction: column; gap: clamp(22px, 2vw, 24px); }
.tickets-workspace { min-width: 0; display: flex; flex-direction: column; gap: 14px; }
.tickets-toolbar { display: flex; align-items: center; gap: 10px; padding: 12px; border-radius: 14px; }
.tickets-search-field { position: relative; display: flex; min-width: 180px; flex: 1; align-items: center; gap: 9px; color: var(--color-text-muted); }
.tickets-search-field > svg { position: absolute; left: 12px; pointer-events: none; }
.tickets-search-input { min-height: 38px; padding-left: 36px; }
.tickets-table-wrap { overflow-x: auto; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); }
.tickets-table { width: 100%; border-collapse: collapse; text-align: left; }
.tickets-table th { padding: 12px 16px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 12px; font-weight: 600; white-space: nowrap; }
.tickets-table td { padding: 13px 16px; border-top: 1px solid var(--color-border-subtle); color: var(--color-text-secondary); font-size: 13px; vertical-align: middle; }
.tickets-table tbody tr:hover { background: var(--color-surface-soft); }
.tickets-subject-cell { min-width: 220px; }
.tickets-subject-link { display: flex; max-width: 100%; align-items: center; gap: 10px; color: var(--color-text-primary); text-align: left; font-weight: 600; }
.tickets-subject-copy { display: grid; min-width: 0; gap: 3px; }
.tickets-subject-copy strong { overflow-wrap: anywhere; font-weight: 600; }
.tickets-subject-copy small { overflow: hidden; color: var(--color-text-muted); font-size: 12px; font-weight: 400; text-overflow: ellipsis; white-space: nowrap; }
.tickets-subject-link:hover { color: var(--color-primary); }
.tickets-subject-link:focus-visible { border-radius: 4px; outline: 2px solid var(--color-primary-ring); outline-offset: 3px; }
.tickets-id { color: var(--color-text-muted); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; white-space: nowrap; }
.tickets-category, .tickets-priority, .tickets-status { display: inline-flex; align-items: center; justify-content: center; min-height: 25px; padding: 3px 8px; border: 1px solid var(--color-border-subtle); border-radius: 999px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 12px; line-height: 1.3; white-space: nowrap; }
.tickets-status-open { border-color: var(--color-warning-border); background: var(--color-warning-soft); color: var(--color-warning); }
.tickets-status-pending_user { border-color: var(--color-info-border); background: var(--color-info-soft); color: var(--color-info); }
.tickets-status-pending_admin { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.tickets-status-closed { border-color: var(--color-border-subtle); color: var(--color-text-muted); }
.tickets-priority-high { border-color: var(--color-danger-border); background: var(--color-danger-soft); color: var(--color-danger); }
.tickets-date { min-width: 160px; white-space: nowrap; }
.tickets-action-cell { text-align: right; white-space: nowrap; }
.tickets-state { display: grid; min-height: 180px; place-content: center; gap: 8px; padding: 28px 16px; border: 1px solid var(--color-border); border-radius: 14px; background: var(--color-surface); color: var(--color-text-secondary); text-align: center; }
.tickets-empty h2 { color: var(--color-text-primary); font-weight: 600; }
.tickets-empty p { margin: 0 0 8px; }
.tickets-empty-icon { display: grid; width: 44px; height: 44px; place-items: center; margin: 0 auto 4px; border-radius: 12px; background: var(--color-primary-soft); color: var(--color-primary); }
.tickets-error, .tickets-field-error { color: var(--color-danger); font-size: 13px; }
.tickets-form { display: flex; flex-direction: column; gap: 18px; }
.tickets-form-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.tickets-attachments { display: grid; min-width: 0; gap: 10px; }
.tickets-attachments-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 14px; }
.tickets-attachments-heading > div { min-width: 0; }
.tickets-attachments-heading h3 { margin: 0; color: var(--color-text-primary); font-size: 13px; font-weight: 600; }
.tickets-attachments-heading p { margin: 4px 0 0; color: var(--color-text-muted); font-size: 12px; }
.tickets-attachment-input { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; clip-path: inset(50%); }
.tickets-attachment-previews { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr)); gap: 8px; margin: 0; padding: 0; list-style: none; }
.tickets-attachment-previews li { display: grid; min-width: 0; min-height: 62px; grid-template-columns: 46px minmax(0, 1fr) 28px; align-items: center; gap: 9px; border: 1px solid var(--color-border-subtle); border-radius: 10px; background: var(--color-surface-soft); padding: 7px 8px; }
.tickets-attachment-previews img { display: block; width: 46px; height: 46px; border: 1px solid var(--color-border-subtle); border-radius: 7px; object-fit: cover; }
.tickets-attachment-file-name { min-width: 0; overflow: hidden; color: var(--color-text-secondary); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.tickets-attachment-remove { display: grid; width: 28px; height: 28px; place-items: center; border-radius: 6px; color: var(--color-text-muted); }
.tickets-attachment-remove:hover:not(:disabled) { background: var(--color-danger-soft); color: var(--color-danger); }
.tickets-attachment-remove:focus-visible { outline: 2px solid var(--color-primary-ring); outline-offset: 2px; }
.tickets-attachment-remove:disabled { cursor: not-allowed; opacity: 0.55; }
.tickets-field { display: flex; min-width: 0; flex-direction: column; gap: 6px; }
.tickets-field input { min-height: 40px; }
.tickets-subject-field, .tickets-content-field { grid-column: 1 / -1; }
.tickets-textarea { min-height: 100px; resize: vertical; line-height: 1.55; }
.tickets-character-count { align-self: flex-end; color: var(--color-text-muted); font-size: 12px; }
.tickets-dialog-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 10px; }
.ticket-conversation { display: flex; min-height: 0; flex-direction: column; gap: 18px; }
.ticket-conversation-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; padding-bottom: 14px; border-bottom: 1px solid var(--color-border-subtle); }
.ticket-conversation-header h2 { margin-top: 4px; overflow-wrap: anywhere; color: var(--color-text-primary); font-size: 18px; font-weight: 650; }
.ticket-conversation-meta, .ticket-message-meta time { color: var(--color-text-muted); font-size: 12px; }
.ticket-messages { display: flex; max-height: min(46dvh, 420px); min-height: 120px; flex-direction: column; gap: 12px; overflow-y: auto; padding: 2px 2px 4px; }
.ticket-message { max-width: 92%; align-self: flex-start; padding: 12px 14px; border: 1px solid var(--color-border-subtle); border-radius: 12px 12px 12px 4px; background: var(--color-surface-soft); }
.ticket-message-user { align-self: flex-end; border-color: var(--color-primary-border); border-radius: 12px 12px 4px 12px; background: var(--color-primary-soft); }
.ticket-message-meta { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 14px; color: var(--color-text-secondary); font-size: 12px; }
.ticket-message p { margin-top: 7px; overflow-wrap: anywhere; color: var(--color-text-primary); font-size: 14px; line-height: 1.6; white-space: pre-wrap; }
.ticket-no-messages, .ticket-closed-note { color: var(--color-text-muted); font-size: 13px; }
.ticket-reply-form { display: flex; flex-direction: column; gap: 12px; padding-top: 14px; border-top: 1px solid var(--color-border-subtle); }
@media (max-width: 640px) {
  .tickets-toolbar { align-items: stretch; flex-wrap: wrap; }
  .tickets-search-field { min-width: 100%; }
  .tickets-toolbar :deep(.relative) { min-width: 0; flex: 1; }
  .tickets-form-grid { grid-template-columns: minmax(0, 1fr); }
  .tickets-attachments-heading > div { flex: 1 1 100%; }
  .tickets-subject-field, .tickets-content-field { grid-column: auto; }
  .tickets-new-button { min-height: 42px; }
  .tickets-table th, .tickets-table td { padding: 11px 12px; }
  .ticket-message { max-width: 100%; }
  .tickets-dialog-actions > button { flex: 1; min-height: 42px; }
}
@media (prefers-reduced-motion: reduce) {
  .tickets-subject-link { transition: none; }
}
</style>
