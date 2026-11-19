<template>
  <AppLayout>
    <TablePageLayout class="console-data-page console-admin-page admin-tickets-page">
      <template #heading>
        <div class="console-data-heading">
          <div class="min-w-0">
            <h1 class="console-data-title">{{ t('admin.tickets.title') }}</h1>
            <p class="console-data-description">{{ t('admin.tickets.description') }}</p>
          </div>
        </div>
      </template>

      <template #filters>
        <form class="admin-tickets-filters" role="search" @submit.prevent="applySearch">
          <label class="admin-ticket-search">
            <span class="sr-only">{{ t('admin.tickets.filters.search') }}</span>
            <Icon name="search" size="sm" aria-hidden="true" />
            <input
              v-model="searchInput"
              class="input"
              type="search"
              :placeholder="t('admin.tickets.filters.search')"
            />
          </label>
          <Select
            v-model="filters.status"
            class="admin-ticket-filter-select"
            :options="statusOptions"
            :aria-label="t('admin.tickets.filters.status')"
            data-testid="admin-ticket-status-filter"
            @update:model-value="applyFilters"
          />
          <Select
            v-model="filters.category"
            class="admin-ticket-filter-select"
            :options="categoryOptions"
            :aria-label="t('admin.tickets.filters.category')"
            @update:model-value="applyFilters"
          />
          <Select
            v-model="filters.priority"
            class="admin-ticket-filter-select"
            :options="priorityOptions"
            :aria-label="t('admin.tickets.filters.priority')"
            @update:model-value="applyFilters"
          />
          <div class="admin-ticket-filter-actions">
            <button class="btn btn-primary" type="submit" :disabled="loading">
              <Icon name="search" size="sm" aria-hidden="true" />
              {{ t('common.search') }}
            </button>
            <button class="btn btn-secondary" type="button" :disabled="loading" @click="resetFilters">
              {{ t('common.reset') }}
            </button>
          </div>
        </form>
      </template>

      <template #table>
        <DataTable :columns="columns" :data="tickets" :loading="loading" row-key="id">
          <template #cell-subject="{ row }">
            <div class="admin-ticket-subject">
              <span class="admin-ticket-id">#{{ row.id }}</span>
              <span class="admin-ticket-subject-text" :title="row.subject">{{ row.subject }}</span>
            </div>
          </template>

          <template #cell-user="{ row }">
            <div class="admin-ticket-user">
              <span class="admin-ticket-user-name">{{ row.name || row.email || ('#' + row.user_id) }}</span>
              <span v-if="row.name && row.email" class="admin-ticket-user-email">{{ row.email }}</span>
            </div>
          </template>

          <template #cell-category="{ row }">
            <span class="admin-ticket-tag">{{ t('admin.tickets.category.' + row.category) }}</span>
          </template>

          <template #cell-priority="{ row }">
            <span class="admin-ticket-tag" :class="'admin-ticket-priority-' + row.priority">
              {{ t('admin.tickets.priority.' + row.priority) }}
            </span>
          </template>

          <template #cell-status="{ row }">
            <span class="admin-ticket-tag" :class="'admin-ticket-status-' + row.status">
              {{ t('admin.tickets.status.' + row.status) }}
            </span>
          </template>

          <template #cell-updated_at="{ row }">
            <time class="admin-ticket-date" :datetime="row.updated_at">{{ formatDate(row.updated_at) }}</time>
          </template>

          <template #cell-actions="{ row }">
            <button
              class="admin-ticket-open-button"
              type="button"
              :data-testid="'admin-ticket-open-' + row.id"
              @click="openTicket(row.id)"
            >
              {{ t('admin.tickets.open') }}
              <Icon name="chevronRight" size="sm" aria-hidden="true" />
            </button>
          </template>

          <template #empty>
            <div class="admin-ticket-empty">
              <span class="admin-ticket-empty-icon"><Icon name="chat" size="lg" aria-hidden="true" /></span>
              <p>{{ t('admin.tickets.empty') }}</p>
            </div>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="total > 0"
          :page="page"
          :total="total"
          :page-size="pageSize"
          @update:page="changePage"
          @update:pageSize="changePageSize"
        />
      </template>
    </TablePageLayout>

    <BaseDialog
      :show="detailVisible"
      :title="t('admin.tickets.detailTitle')"
      width="wide"
      :close-on-click-outside="!detailSaving"
      :close-on-escape="!detailSaving"
      @close="closeDetail"
    >
      <div v-if="detailLoading" class="admin-ticket-dialog-state" role="status">
        <span class="admin-ticket-spinner" aria-hidden="true"></span>
        {{ t('common.loading') }}
      </div>
      <p v-else-if="detailError" class="admin-ticket-error" role="alert">{{ detailError }}</p>
      <section v-else-if="selectedTicket" class="admin-ticket-detail" data-testid="admin-ticket-detail">
        <header class="admin-ticket-detail-header">
          <div class="min-w-0">
            <div class="admin-ticket-detail-kicker">
              <span class="admin-ticket-id">#{{ selectedTicket.id }}</span>
              <span class="admin-ticket-tag" :class="'admin-ticket-status-' + selectedTicket.status">
                {{ t('admin.tickets.status.' + selectedTicket.status) }}
              </span>
            </div>
            <h2>{{ selectedTicket.subject }}</h2>
            <p>
              {{ selectedTicket.name || selectedTicket.email || ('#' + selectedTicket.user_id) }}
              <span v-if="selectedTicket.name && selectedTicket.email"> · {{ selectedTicket.email }}</span>
              <span> · {{ formatDate(selectedTicket.created_at) }}</span>
            </p>
          </div>
        </header>

        <section class="admin-ticket-conversation" :aria-label="t('admin.tickets.conversation')">
          <h3>{{ t('admin.tickets.conversation') }}</h3>
          <p v-if="!selectedTicket.messages?.length" class="admin-ticket-no-messages">{{ t('admin.tickets.noMessages') }}</p>
          <article
            v-for="message in selectedTicket.messages || []"
            :key="message.id"
            class="admin-ticket-message"
            :class="{ 'admin-ticket-message-admin': message.sender_type === 'admin' }"
          >
            <div class="admin-ticket-message-meta">
              <strong>{{ message.sender_type === 'admin' ? (message.sender_name || t('admin.tickets.adminMessage')) : (message.sender_name || t('admin.tickets.userMessage')) }}</strong>
              <time :datetime="message.created_at">{{ formatDate(message.created_at) }}</time>
            </div>
            <p>{{ message.content }}</p>
            <TicketAttachmentGallery
              v-if="message.id === initialUserMessageId"
              :ticket-id="selectedTicket.id"
              :attachments="selectedTicket.attachments || []"
              audience="admin"
            />
          </article>
        </section>

        <form v-if="selectedTicket.status !== 'closed'" class="admin-ticket-reply" @submit.prevent="sendReply">
          <label for="admin-ticket-reply" class="input-label">{{ t('admin.tickets.reply') }}</label>
          <textarea
            id="admin-ticket-reply"
            v-model.trim="replyText"
            class="input admin-ticket-reply-input"
            rows="4"
            maxlength="10000"
            :placeholder="t('admin.tickets.replyPlaceholder')"
            :aria-invalid="!!replyError"
            aria-describedby="admin-ticket-reply-error"
            data-testid="admin-ticket-reply"
          ></textarea>
          <p v-if="replyError" id="admin-ticket-reply-error" class="admin-ticket-error" role="alert">{{ replyError }}</p>
          <div class="admin-ticket-dialog-actions">
            <button class="btn btn-primary" type="submit" :disabled="detailSaving" data-testid="admin-ticket-send-reply">
              {{ detailSaving ? t('common.processing') : t('admin.tickets.sendReply') }}
            </button>
          </div>
        </form>
        <p v-else class="admin-ticket-closed-note" role="status">{{ t('admin.tickets.closedNotice') }}</p>

        <div class="admin-ticket-management">
          <div class="admin-ticket-management-heading">
            <h3>{{ t('admin.tickets.manage') }}</h3>
            <button class="btn btn-secondary" type="button" :disabled="detailSaving || !hasChanges" @click="saveTicket">
              {{ detailSaving ? t('common.processing') : t('admin.tickets.actions.save') }}
            </button>
          </div>
          <div class="admin-ticket-management-fields">
            <Select v-model="editStatus" :label="t('admin.tickets.statusLabel')" :options="statusOptions.slice(1)" />
            <Select v-model="editPriority" :label="t('admin.tickets.priorityLabel')" :options="priorityOptions.slice(1)" />
          </div>
        </div>
      </section>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import TicketAttachmentGallery from '@/components/tickets/TicketAttachmentGallery.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import adminTicketsAPI, { type AdminTicket, type AdminTicketDetail } from '@/api/admin/tickets'
import type { TicketCategory, TicketPriority, TicketStatus } from '@/api/tickets'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import '@/styles/console-data-pages.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const tickets = ref<AdminTicket[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const searchInput = ref('')
const search = ref('')
const filters = reactive<{ status: TicketStatus | ''; category: TicketCategory | ''; priority: TicketPriority | '' }>({
  status: '', category: '', priority: '',
})
const detailVisible = ref(false)
const detailLoading = ref(false)
const detailSaving = ref(false)
const detailError = ref('')
const selectedTicket = ref<AdminTicketDetail | null>(null)
const initialUserMessageId = computed(() => selectedTicket.value?.messages.find(message => message.sender_type === 'user')?.id ?? null)
const replyText = ref('')
const replyError = ref('')
const editStatus = ref<TicketStatus>('open')
const editPriority = ref<TicketPriority>('normal')
let listRequest = 0
let detailRequest = 0

const columns = computed<Column[]>(() => [
  { key: 'subject', label: t('admin.tickets.columns.subject') },
  { key: 'user', label: t('admin.tickets.columns.user') },
  { key: 'category', label: t('admin.tickets.columns.category') },
  { key: 'priority', label: t('admin.tickets.columns.priority') },
  { key: 'status', label: t('admin.tickets.columns.status') },
  { key: 'updated_at', label: t('admin.tickets.columns.updatedAt') },
  { key: 'actions', label: t('admin.tickets.columns.actions') },
])

const statusOptions = computed(() => [
  { value: '', label: t('admin.tickets.filters.all') },
  ...(['open', 'pending_user', 'pending_admin', 'closed'] as TicketStatus[]).map(value => ({ value, label: t('admin.tickets.status.' + value) })),
])
const categoryOptions = computed(() => [
  { value: '', label: t('admin.tickets.filters.all') },
  ...(['technical', 'billing', 'account', 'partnership', 'other'] as TicketCategory[]).map(value => ({ value, label: t('admin.tickets.category.' + value) })),
])
const priorityOptions = computed(() => [
  { value: '', label: t('admin.tickets.filters.all') },
  ...(['low', 'normal', 'high'] as TicketPriority[]).map(value => ({ value, label: t('admin.tickets.priority.' + value) })),
])
const hasChanges = computed(() => !!selectedTicket.value && (editStatus.value !== selectedTicket.value.status || editPriority.value !== selectedTicket.value.priority))

async function loadTickets() {
  const request = ++listRequest
  loading.value = true
  try {
    const result = await adminTicketsAPI.list({
      page: page.value,
      page_size: pageSize.value,
      status: filters.status,
      category: filters.category,
      priority: filters.priority,
      q: search.value,
    })
    if (request !== listRequest) return
    tickets.value = result.items || []
    total.value = result.total || 0
  } catch (error) {
    if (request === listRequest) appStore.showError(extractI18nErrorMessage(error, t, 'admin.tickets.errors', t('admin.tickets.loadFailed')))
  } finally {
    if (request === listRequest) loading.value = false
  }
}

function applySearch() {
  search.value = searchInput.value.trim()
  page.value = 1
  void loadTickets()
}

function applyFilters() {
  page.value = 1
  void loadTickets()
}

function resetFilters() {
  searchInput.value = ''
  search.value = ''
  filters.status = ''
  filters.category = ''
  filters.priority = ''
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

async function openTicket(id: number) {
  const request = ++detailRequest
  const ticket = tickets.value.find(item => item.id === id)
  detailVisible.value = true
  detailLoading.value = true
  detailError.value = ''
  replyError.value = ''
  replyText.value = ''
  selectedTicket.value = ticket ? { ...ticket, messages: [], attachments: [] } : null
  try {
    const result = await adminTicketsAPI.detail(id)
    if (request !== detailRequest) return
    selectedTicket.value = result
    editStatus.value = result.status
    editPriority.value = result.priority
  } catch (error) {
    if (request === detailRequest) detailError.value = extractI18nErrorMessage(error, t, 'admin.tickets.errors', t('admin.tickets.loadFailed'))
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

function closeDetail() {
  if (detailSaving.value) return
  detailRequest++
  detailVisible.value = false
  selectedTicket.value = null
  replyText.value = ''
}

async function sendReply() {
  if (!selectedTicket.value || detailSaving.value) return
  const content = replyText.value.trim()
  if (!content) {
    replyError.value = t('admin.tickets.validation.reply')
    document.getElementById('admin-ticket-reply')?.focus()
    return
  }
  detailSaving.value = true
  replyError.value = ''
  try {
    selectedTicket.value = await adminTicketsAPI.reply(selectedTicket.value.id, content)
    editStatus.value = selectedTicket.value.status
    editPriority.value = selectedTicket.value.priority
    replyText.value = ''
    appStore.showSuccess(t('admin.tickets.replySuccess'))
    await loadTickets()
  } catch (error) {
    replyError.value = extractI18nErrorMessage(error, t, 'admin.tickets.errors', t('admin.tickets.replyFailed'))
  } finally {
    detailSaving.value = false
  }
}

async function saveTicket() {
  if (!selectedTicket.value || detailSaving.value || !hasChanges.value) return
  detailSaving.value = true
  try {
    selectedTicket.value = await adminTicketsAPI.update(selectedTicket.value.id, { status: editStatus.value, priority: editPriority.value })
    editStatus.value = selectedTicket.value.status
    editPriority.value = selectedTicket.value.priority
    appStore.showSuccess(t('admin.tickets.updateSuccess'))
    await loadTickets()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.tickets.errors', t('admin.tickets.updateFailed')))
  } finally {
    detailSaving.value = false
  }
}

function formatDate(value?: string | null) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale.value.startsWith('zh') ? 'zh-CN' : 'en-US', { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

watch(() => locale.value, () => { void loadTickets() })
onMounted(() => { void loadTickets() })
</script>

<style scoped>
.admin-tickets-page { min-width: 0; }
.admin-tickets-filters { display: flex; min-width: 0; flex-wrap: wrap; align-items: end; gap: 10px; }
.admin-ticket-search { position: relative; display: flex; min-width: min(100%, 240px); flex: 1 1 280px; align-items: center; }
.admin-ticket-search > svg { position: absolute; left: 12px; z-index: 1; color: var(--color-text-muted); pointer-events: none; }
.admin-ticket-search .input { min-height: 40px; padding-left: 36px; }
.admin-ticket-filter-select { width: min(100%, 180px); flex: 0 1 170px; }
.admin-ticket-filter-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-left: auto; }
.admin-ticket-subject, .admin-ticket-user { display: flex; min-width: 0; flex-direction: column; gap: 3px; }
.admin-ticket-subject-text, .admin-ticket-user-name { overflow: hidden; color: var(--color-text-primary); font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.admin-ticket-id, .admin-ticket-user-email, .admin-ticket-date { color: var(--color-text-muted); font-size: 12px; }
.admin-ticket-tag { display: inline-flex; min-height: 24px; max-width: 100%; align-items: center; border: 1px solid var(--color-border-subtle); border-radius: 999px; background: var(--color-surface-soft); padding: 3px 9px; color: var(--color-text-secondary); font-size: 12px; line-height: 1.25; white-space: nowrap; }
.admin-ticket-priority-high, .admin-ticket-status-open { border-color: var(--color-warning-border); background: var(--color-warning-soft); color: var(--color-warning); }
.admin-ticket-status-pending_user { border-color: var(--color-info-border); background: var(--color-info-soft); color: var(--color-info); }
.admin-ticket-status-pending_admin { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.admin-ticket-status-closed, .admin-ticket-priority-low { color: var(--color-text-muted); }
.admin-ticket-open-button { display: inline-flex; min-height: 34px; align-items: center; gap: 5px; border-radius: 8px; padding: 0 8px; color: var(--color-primary); font-size: 13px; font-weight: 600; transition: background-color 160ms ease, color 160ms ease; }
.admin-ticket-open-button:hover { background: var(--color-primary-soft); color: var(--color-primary-hover); }
.admin-ticket-open-button:focus-visible { outline: 2px solid var(--color-primary-ring); outline-offset: 2px; }
.admin-ticket-empty { display: grid; min-height: 160px; place-content: center; justify-items: center; gap: 10px; color: var(--color-text-secondary); }
.admin-ticket-empty-icon { display: grid; width: 42px; height: 42px; place-items: center; border-radius: 12px; background: var(--color-primary-soft); color: var(--color-primary); }
.admin-ticket-dialog-state { display: flex; min-height: 180px; align-items: center; justify-content: center; gap: 10px; color: var(--color-text-secondary); }
.admin-ticket-spinner { width: 18px; height: 18px; border: 2px solid var(--color-border); border-top-color: var(--color-primary); border-radius: 50%; animation: admin-ticket-spin 800ms linear infinite; }
@keyframes admin-ticket-spin { to { transform: rotate(360deg); } }
.admin-ticket-detail { display: flex; max-height: min(72vh, 760px); min-height: 0; flex-direction: column; gap: 18px; overflow-y: auto; padding: 2px 2px 4px; }
.admin-ticket-detail-header { display: flex; justify-content: space-between; gap: 14px; border-bottom: 1px solid var(--color-border-subtle); padding-bottom: 15px; }
.admin-ticket-detail-kicker { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.admin-ticket-detail-header h2 { margin: 8px 0 4px; color: var(--color-text-primary); font-size: 18px; font-weight: 650; overflow-wrap: anywhere; }
.admin-ticket-detail-header p { margin: 0; color: var(--color-text-muted); font-size: 12px; overflow-wrap: anywhere; }
.admin-ticket-conversation { display: grid; gap: 10px; }
.admin-ticket-conversation h3, .admin-ticket-management-heading h3 { margin: 0; color: var(--color-text-primary); font-size: 14px; font-weight: 650; }
.admin-ticket-message { min-width: 0; border: 1px solid var(--color-border-subtle); border-radius: 12px; background: var(--color-surface-soft); padding: 12px 14px; }
.admin-ticket-message-admin { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.admin-ticket-message-meta { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 6px 14px; color: var(--color-text-secondary); font-size: 12px; }
.admin-ticket-message-meta time { color: var(--color-text-muted); }
.admin-ticket-message > p { margin: 8px 0 0; color: var(--color-text-primary); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; white-space: pre-wrap; }
.admin-ticket-no-messages, .admin-ticket-closed-note { margin: 0; color: var(--color-text-muted); font-size: 13px; }
.admin-ticket-reply { display: grid; gap: 8px; }
.admin-ticket-reply-input { min-height: 100px; resize: vertical; line-height: 1.55; }
.admin-ticket-error { margin: 0; color: var(--color-danger); font-size: 13px; }
.admin-ticket-dialog-actions { display: flex; justify-content: flex-end; gap: 8px; }
.admin-ticket-management { display: grid; gap: 12px; border-top: 1px solid var(--color-border-subtle); padding-top: 14px; }
.admin-ticket-management-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
.admin-ticket-management-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
@media (max-width: 700px) {
  .admin-ticket-filter-select { flex: 1 1 130px; width: auto; }
  .admin-ticket-filter-actions { width: 100%; margin-left: 0; }
  .admin-ticket-filter-actions > button { flex: 1; justify-content: center; }
  .admin-ticket-management-fields { grid-template-columns: 1fr; }
  .admin-ticket-detail { max-height: 70dvh; }
}
@media (prefers-reduced-motion: reduce) {
  .admin-ticket-spinner { animation-duration: 1.6s; }
  .admin-ticket-open-button { transition: none; }
}
</style>
