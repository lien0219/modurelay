<template>
  <AppLayout>
    <div class="console-data-page console-invoices-page">
      <header class="console-data-heading">
        <div>
          <h1 class="console-data-title">{{ t('invoices.title') }}</h1>
          <p class="console-data-description">{{ t('invoices.description') }}</p>
        </div>
        <div class="console-data-actions">
          <button class="btn btn-primary" data-testid="new-invoice" :disabled="!canApply || eligibilityLoading" @click="openApplication">
            {{ t('invoices.apply') }}
          </button>
        </div>
      </header>

      <section class="invoice-allowance card p-4 sm:p-5" :aria-busy="eligibilityLoading">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="min-w-0 space-y-1">
            <h2 class="text-base font-semibold">{{ t('invoices.quotaTitle') }}</h2>
            <p class="max-w-2xl text-sm text-[var(--color-text-secondary)]">{{ t('invoices.rules', { minimum: formatInvoiceAmount(minimum) }) }}</p>
          </div>
        </div>
        <dl class="invoice-metrics mt-5 grid gap-4 sm:grid-cols-3">
          <div v-for="metric in metrics" :key="metric.key" class="invoice-metric min-w-0" :class="{ 'invoice-metric-available': metric.key === 'available' }">
            <dt class="text-sm text-[var(--color-text-secondary)]">{{ t(`invoices.${metric.key}`) }}</dt>
            <dd class="mt-2 text-2xl font-semibold tabular-nums" :class="metric.key === 'available' ? 'text-[var(--color-primary)]' : ''">
              {{ eligibility ? formatInvoiceAmount(metric.value) : '—' }}
            </dd>
          </div>
        </dl>
        <!-- <p class="mt-4 text-xs leading-relaxed text-[var(--color-text-muted)]">{{ t('invoices.quotaNote') }}</p> -->
        <!-- <p class="mt-2 text-xs leading-relaxed text-[var(--color-text-secondary)]">{{ t('invoices.currencyNote') }}</p> -->
        <div v-if="eligibilityError" class="mt-4 flex flex-wrap items-center gap-3 text-sm text-[var(--color-danger)]" role="alert">
          <span>{{ eligibilityError }}</span>
          <button class="btn btn-secondary" :disabled="eligibilityLoading" @click="loadEligibility">{{ t('invoices.retry') }}</button>
        </div>
        <p v-else-if="blockedReason" class="mt-4 rounded-lg bg-[var(--color-surface-soft)] p-3 text-sm text-[var(--color-text-secondary)]" role="status">{{ blockedReason }}</p>
      </section>

      <section class="invoice-history min-w-0 space-y-3" :aria-label="t('invoices.records')">
        <div class="console-data-toolbar invoice-records-heading flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-base font-semibold">{{ t('invoices.records') }}</h2>
          <button class="btn btn-secondary" :disabled="loading || eligibilityLoading" @click="refresh">{{ t('common.refresh') }}</button>
        </div>
        <p v-if="listError" class="text-sm text-[var(--color-danger)]" role="alert">{{ listError }}</p>
        <div class="console-data-records invoice-records">
          <InvoiceTable :items="items" :loading="loading" @detail="openDetails">
            <template #actions="{ row }">
              <div class="flex items-center gap-2 whitespace-nowrap">
                <button class="btn btn-secondary btn-sm" :disabled="detailLoading" @click="openDetails(row.id)">{{ t('invoices.details') }}</button>
                <button v-if="row.status === 'pending'" class="btn btn-secondary btn-sm" @click="cancelTarget = row">{{ t('invoices.cancel') }}</button>
              </div>
            </template>
          </InvoiceTable>
        </div>
        <Pagination class="console-data-pagination" v-if="total > 0" :page="page" :total="total" :page-size="pageSize" @update:page="changePage" @update:pageSize="changePageSize" />
      </section>
    </div>

    <BaseDialog :show="showApplication" :title="t('invoices.apply')" width="wide" :show-close-button="!submitting" :close-on-escape="!submitting" @close="showApplication = false">
      <form id="invoice-application" class="invoice-application-form space-y-5" @submit.prevent="submitApplication">
        <p class="invoice-application-intro text-sm text-[var(--color-text-secondary)]">{{ t('invoices.applicationHelp') }}</p>
        <div class="invoice-form-grid grid gap-4 sm:grid-cols-2">
          <div class="invoice-amount-field sm:col-span-2">
            <label for="invoice-amount" class="input-label">{{ t('invoices.fields.amount') }} <span aria-hidden="true">*</span></label>
            <input id="invoice-amount" v-model="amount" class="input mt-1" type="text" inputmode="decimal" required :aria-invalid="!!amountError" aria-describedby="invoice-amount-help invoice-amount-error" data-testid="invoice-amount" />
            <p id="invoice-amount-help" class="mt-1 text-xs text-[var(--color-text-muted)]">{{ t('invoices.amountHelp', { minimum: formatInvoiceAmount(minimum), available: formatInvoiceAmount(eligibility?.available_amount_cents ?? 0) }) }}</p>
            <p v-if="amountError" id="invoice-amount-error" class="mt-1 text-sm text-[var(--color-danger)]" role="alert">{{ amountError }}</p>
          </div>
          <div>
            <label for="invoice-type" class="input-label">{{ t('invoices.fields.invoice_type') }}</label>
            <div>
              <Select
                id="invoice-type"
                v-model="form.invoice_type"
                class="mt-1"
                data-testid="invoice-type"
                :aria-label="t('invoices.fields.invoice_type')"
                :options="[
                  { value: 'vat_normal', label: (t('invoices.types.vat_normal')) },
                  { value: 'vat_special', label: (t('invoices.types.vat_special')) }
                ]"
              />
            </div>
          </div>
          <div>
            <label for="invoice-title-type" class="input-label">{{ t('invoices.fields.title_type') }}</label>
            <div>
              <Select
                id="invoice-title-type"
                v-model="form.title_type"
                class="mt-1"
                :disabled="isSpecial"
                data-testid="invoice-title-type"
                :aria-label="t('invoices.fields.title_type')"
                :options="[
                  { value: 'personal', label: (t('invoices.titleTypes.personal')) },
                  { value: 'enterprise', label: (t('invoices.titleTypes.enterprise')) }
                ]"
              />
            </div>
            <p v-if="isSpecial" class="mt-1 text-xs text-[var(--color-text-muted)]">{{ t('invoices.specialHelp') }}</p>
          </div>
          <div>
            <label for="invoice-title" class="input-label">{{ t('invoices.fields.title') }} <span aria-hidden="true">*</span></label>
            <input id="invoice-title" v-model="form.title" class="input mt-1" maxlength="200" required data-testid="invoice-title" />
          </div>
          <div v-if="form.title_type === 'enterprise'">
            <label for="invoice-tax" class="input-label">{{ t('invoices.fields.tax_number') }} <span aria-hidden="true">*</span></label>
            <input id="invoice-tax" v-model="form.tax_number" class="input mt-1" maxlength="32" required data-testid="invoice-tax" />
          </div>
          <div class="sm:col-span-2">
            <label for="invoice-email" class="input-label">{{ t('invoices.fields.email') }} <span aria-hidden="true">*</span></label>
            <input id="invoice-email" v-model="form.email" type="email" class="input mt-1" maxlength="254" required data-testid="invoice-email" />
          </div>
          <div>
            <label for="invoice-contact" class="input-label">{{ t('invoices.fields.contact') }} <span aria-hidden="true">*</span></label>
            <input id="invoice-contact" v-model="form.contact" class="input mt-1" maxlength="200" required :placeholder="t('invoices.contactPlaceholder')" data-testid="invoice-contact" />
          </div>
          <div>
            <label for="invoice-requested-date" class="input-label">{{ t('invoices.fields.requested_issue_date') }}</label>
            <input id="invoice-requested-date" v-model="form.requested_issue_date" type="date" class="input mt-1" aria-describedby="invoice-date-help" data-testid="invoice-requested-date" />
            <p id="invoice-date-help" class="mt-1 text-xs text-[var(--color-text-muted)]">{{ t('invoices.requestedDateHelp') }}</p>
          </div>
          <template v-if="form.title_type === 'enterprise'">
            <div v-for="field in enterpriseFields" :key="field.key" :class="field.key === 'address' ? 'sm:col-span-2' : ''">
              <label :for="`invoice-${field.key}`" class="input-label">{{ t(`invoices.fields.${field.key}`) }} <span v-if="isSpecial" aria-hidden="true">*</span></label>
              <input :id="`invoice-${field.key}`" v-model="form[field.key]" class="input mt-1" :type="field.key === 'phone' ? 'tel' : 'text'" :maxlength="field.max" :required="isSpecial" />
            </div>
          </template>
          <div class="sm:col-span-2">
            <label for="invoice-remark" class="input-label">{{ t('invoices.fields.remark') }}</label>
            <textarea id="invoice-remark" v-model="form.remark" class="input mt-1" rows="3" maxlength="1000" />
          </div>
        </div>
        <p v-if="formError" ref="formErrorElement" tabindex="-1" class="rounded-lg bg-[var(--color-surface-soft)] p-3 text-sm text-[var(--color-danger)]" role="alert">{{ formError }}</p>
      </form>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" :disabled="submitting" @click="showApplication = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" type="submit" form="invoice-application" :disabled="submitting || !canApply" data-testid="submit-invoice">{{ submitting ? t('common.processing') : t('invoices.submit') }}</button>
        </div>
      </template>
    </BaseDialog>

    <BaseDialog :show="!!selected" :title="t('invoices.details')" width="wide" @close="selected = null">
      <div v-if="selected" class="console-invoice-details space-y-5">
        <InvoiceDetails :invoice="selected" />
        <InvoiceDocument v-if="selected.status === 'issued' && selected.document" :key="selected.document.sha256" :document="selected.document" :load-document="loadDocument" />
        <p v-else-if="selected.status === 'issued'" class="text-sm text-[var(--color-text-secondary)]">{{ t('invoices.documentPending') }}</p>
      </div>
    </BaseDialog>

    <BaseDialog :show="!!cancelTarget" :title="t('invoices.cancel')" width="narrow" :show-close-button="!cancelling" :close-on-escape="!cancelling" @close="cancelTarget = null">
      <p class="text-sm text-[var(--color-text-secondary)]">{{ t('invoices.cancelConfirm') }}</p>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button class="btn btn-secondary" :disabled="cancelling" @click="cancelTarget = null">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" :disabled="cancelling" data-testid="confirm-cancel-invoice" @click="cancelApplication">{{ cancelling ? t('common.processing') : t('invoices.cancel') }}</button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import Select from '@/components/common/Select.vue'
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import InvoiceDetails from '@/components/invoices/InvoiceDetails.vue'
import InvoiceDocument from '@/components/invoices/InvoiceDocument.vue'
import InvoiceTable from '@/components/invoices/InvoiceTable.vue'
import { invoicesAPI } from '@/api/invoices'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatInvoiceAmount, parseInvoiceAmount } from '@/utils/invoice'
import type { InvoiceApplication, InvoiceApplicationInput, InvoiceEligibility } from '@/types/invoice'
import '@/styles/console-data-pages.css'

const { t } = useI18n()
const appStore = useAppStore()
const eligibility = ref<InvoiceEligibility | null>(null)
const eligibilityLoading = ref(true)
const eligibilityError = ref('')
const loading = ref(true)
const listError = ref('')
const items = ref<InvoiceApplication[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
let listRequest = 0
const selected = ref<InvoiceApplication | null>(null)
const detailLoading = ref(false)
const cancelTarget = ref<InvoiceApplication | null>(null)
const cancelling = ref(false)
const showApplication = ref(false)
const submitting = ref(false)
const formError = ref('')
const formErrorElement = ref<HTMLElement | null>(null)
const amount = ref('')
const amountError = ref('')
const freshForm = (): InvoiceApplicationInput => ({ amount_cents: 0, invoice_type: 'vat_normal', title_type: 'enterprise', title: '', tax_number: '', email: '', address: '', phone: '', bank_name: '', bank_account: '', remark: '', contact: '', requested_issue_date: '' })
const form = reactive(freshForm())
const enterpriseFields = [{ key: 'address', max: 500 }, { key: 'phone', max: 50 }, { key: 'bank_name', max: 200 }, { key: 'bank_account', max: 100 }] as const
const minimum = computed(() => eligibility.value?.minimum_amount_cents ?? 30000)
const canApply = computed(() => !!eligibility.value?.enabled && eligibility.value.total_recharged_cents >= minimum.value && eligibility.value.available_amount_cents >= minimum.value)
const isSpecial = computed(() => form.invoice_type === 'vat_special')
const metrics = computed(() => [
  { key: 'totalRecharged', value: eligibility.value?.total_recharged_cents ?? 0 },
  { key: 'reserved', value: eligibility.value?.reserved_amount_cents ?? 0 },
  { key: 'available', value: eligibility.value?.available_amount_cents ?? 0 },
])
const blockedReason = computed(() => {
  if (!eligibility.value) return ''
  if (!eligibility.value.enabled) return t('invoices.disabled')
  if (eligibility.value.total_recharged_cents < minimum.value) return t('invoices.insufficientRecharge', { minimum: formatInvoiceAmount(minimum.value) })
  if (eligibility.value.available_amount_cents < minimum.value) return t('invoices.insufficientAvailable', { minimum: formatInvoiceAmount(minimum.value) })
  return ''
})
watch(isSpecial, value => { if (value) form.title_type = 'enterprise' })
watch(amount, () => { amountError.value = '' })

async function loadEligibility() {
  eligibilityLoading.value = true
  eligibilityError.value = ''
  try { eligibility.value = (await invoicesAPI.eligibility()).data }
  catch (error) {
    eligibility.value = null
    eligibilityError.value = extractI18nErrorMessage(error, t, 'invoices.errors', t('invoices.loadFailed'))
  } finally { eligibilityLoading.value = false }
}

async function loadRecords() {
  const request = ++listRequest
  loading.value = true
  listError.value = ''
  try {
    const { data } = await invoicesAPI.list({ page: page.value, page_size: pageSize.value })
    if (request !== listRequest) return
    items.value = data.items || []
    total.value = data.total
  } catch (error) {
    if (request === listRequest) listError.value = extractI18nErrorMessage(error, t, 'invoices.errors', t('invoices.loadFailed'))
  } finally { if (request === listRequest) loading.value = false }
}

async function refresh() { await Promise.all([loadEligibility(), loadRecords()]) }
function changePage(value: number) { page.value = value; void loadRecords() }
function changePageSize(value: number) { pageSize.value = value; changePage(1) }
function openApplication() {
  if (!canApply.value) return
  Object.assign(form, freshForm())
  amount.value = ''
  formError.value = ''
  amountError.value = ''
  showApplication.value = true
}

async function submitApplication() {
  if (submitting.value || !canApply.value) return
  const cents = parseInvoiceAmount(amount.value)
  if (cents === null || cents < minimum.value || cents > (eligibility.value?.available_amount_cents ?? 0)) {
    amountError.value = t('invoices.amountInvalid', { minimum: formatInvoiceAmount(minimum.value), available: formatInvoiceAmount(eligibility.value?.available_amount_cents ?? 0) })
    await nextTick()
    document.getElementById('invoice-amount')?.focus()
    return
  }
  if (!form.contact.trim()) {
    formError.value = t('invoices.contactRequired')
    await nextTick()
    document.getElementById('invoice-contact')?.focus()
    return
  }
  submitting.value = true
  formError.value = ''
  try {
    const payload: InvoiceApplicationInput = { ...form, amount_cents: cents }
    for (const key of ['title', 'tax_number', 'email', 'address', 'phone', 'bank_name', 'bank_account', 'remark', 'contact'] as const) {
      payload[key] = payload[key].trim()
    }
    payload.tax_number = payload.tax_number.replace(/\s+/g, '').toUpperCase()
    payload.bank_account = payload.bank_account.replace(/\s+/g, '')
    payload.phone = payload.phone.replace(/\s+/g, '')
    payload.email = payload.email.replace(/\s+/g, '')
    if (payload.title_type === 'personal') {
      payload.tax_number = ''; payload.address = ''; payload.phone = ''; payload.bank_name = ''; payload.bank_account = ''
    }
    await invoicesAPI.create(payload)
    showApplication.value = false
    appStore.showSuccess(t('invoices.submitted'))
    page.value = 1
    await refresh()
  } catch (error) {
    formError.value = extractI18nErrorMessage(error, t, 'invoices.errors', t('invoices.submitFailed'))
    await loadEligibility()
    await nextTick()
    formErrorElement.value?.focus()
  } finally { submitting.value = false }
}

async function openDetails(id: number) {
  if (detailLoading.value) return
  detailLoading.value = true
  try { selected.value = (await invoicesAPI.detail(id)).data }
  catch (error) { appStore.showError(extractI18nErrorMessage(error, t, 'invoices.errors', t('invoices.loadFailed'))) }
  finally { detailLoading.value = false }
}

function loadDocument(download = false) {
  if (!selected.value) return Promise.reject(new Error(t('invoices.documentLoadFailed')))
  return invoicesAPI.document(selected.value.id, download)
}

async function cancelApplication() {
  if (!cancelTarget.value || cancelling.value) return
  cancelling.value = true
  try {
    await invoicesAPI.cancel(cancelTarget.value.id)
    cancelTarget.value = null
    appStore.showSuccess(t('invoices.cancelled'))
    await refresh()
  } catch (error) { appStore.showError(extractI18nErrorMessage(error, t, 'invoices.errors', t('invoices.updateFailed'))) }
  finally { cancelling.value = false }
}

onMounted(refresh)
</script>

<style scoped>
.console-invoices-page { display: flex; min-width: 0; flex-direction: column; gap: 20px; }
.invoice-allowance {
  border-color: var(--color-border);
  border-radius: 18px;
  padding: 20px;
  background: var(--color-surface);
  box-shadow: var(--shadow-xs);
}
.invoice-allowance h2, .invoice-records-heading h2 { font-size: 16px; font-weight: 600; line-height: 1.5; }
.invoice-allowance p { line-height: 1.65; overflow-wrap: anywhere; }
.invoice-metrics { gap: 12px; }
.invoice-metric {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 14px;
  background: var(--color-surface-soft);
}
.invoice-metric dt { font-size: 12px; line-height: 1.6; }
.invoice-metric dd { font-size: clamp(24px, 2.5vw, 30px); font-weight: 650; line-height: 1.3; letter-spacing: -0.03em; overflow-wrap: anywhere; }
.invoice-metric-available { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
.invoice-history { display: flex; min-width: 0; flex-direction: column; gap: 16px; }
.invoice-history > * { margin-top: 0; }
.invoice-records { min-width: 0; overflow: hidden; }
.invoice-application-intro { padding-bottom: 16px; border-bottom: 1px solid var(--color-border); line-height: 1.7; }
.invoice-form-grid > div { min-width: 0; }
.invoice-amount-field { padding: 16px; border: 1px solid var(--color-primary-border); border-radius: 14px; background: var(--color-primary-soft); }
.invoice-amount-field input { font-size: 20px; font-variant-numeric: tabular-nums; }
.invoice-application-form .input-label { color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.invoice-application-form :is(input, select, textarea) { width: 100%; min-width: 0; }
.invoice-application-form p { overflow-wrap: anywhere; line-height: 1.65; }
.console-invoice-details { min-width: 0; }
.console-invoice-details :deep(.invoice-details-summary) { border: 1px solid var(--color-border); border-radius: 14px; }
.console-invoice-details :deep(.invoice-details-fields) { padding: 4px 0; gap: 20px 24px; }
.console-invoice-details :deep(.invoice-details-fields dt) { color: var(--color-text-secondary); }
.console-invoice-details :deep(.invoice-document-actions) { gap: 8px; }
@media (max-width: 639px) {
  .console-invoices-page { gap: 18px; }
  .invoice-allowance { padding: 16px; border-radius: 16px; }
  .invoice-metric { padding: 14px; border-radius: 12px; }
  .invoice-metric dd { font-size: 26px; }
  .console-invoices-page .invoice-records { border: 0; background: transparent; box-shadow: none; overflow: visible; }
  .invoice-amount-field { padding: 14px; }
  .console-invoice-details :deep(.invoice-document-actions) { width: 100%; }
  .console-invoice-details :deep(.invoice-document-actions > button) { flex: 1 1 auto; }
}
@media (forced-colors: active) {
  .invoice-metric, .invoice-metric-available, .invoice-amount-field { border-color: CanvasText; background: Canvas; }
}
</style>
