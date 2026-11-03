<template>
  <div>
    <div class="billing-workspace mx-auto max-w-[1700px] space-y-5 pb-10">
      <header class="billing-hero">
        <div class="billing-hero-top">
          <div class="min-w-0">
            <p class="billing-eyebrow">{{ t('billingCenter.workspace') }}</p>
            <h1 class="billing-heading">{{ t('billingCenter.title') }}</h1>
            <p class="billing-subtitle">{{ t('billingCenter.subtitle') }}</p>
          </div>
          <div class="billing-actions">
            <button v-if="tab==='findings'||tab==='operations'||tab==='history'" class="btn btn-secondary btn-sm" type="button" :disabled="loading||unavailable" @click="exportCurrentPage">{{ t('billingCenter.exportPage') }}</button>
            <button class="btn btn-secondary btn-sm" type="button" :disabled="loading" @click="reload"><span aria-hidden="true">↻</span> {{ t('billingCenter.refresh') }}</button>
          </div>
        </div>
        <div class="billing-status-line">
          <span class="billing-pill" :class="capabilityState === 'enabled' ? 'billing-pill--good' : 'billing-pill--muted'">
            <span class="billing-status-dot" aria-hidden="true"></span>
            {{ loading ? t('common.loading') : capabilityState === 'enabled' ? t('billingCenter.available') : t('billingCenter.checking') }}
          </span>
          <span class="billing-status-time">{{ t('billingCenter.lastReconciled') }}: {{ formatTime(summary?.checked_at) }}</span>
          <span class="billing-hero-safety">{{ t('billingCenter.safeNotice') }}</span>
        </div>
      </header>
      <section v-if="unavailable" class="billing-unavailable" role="status">
        <div class="billing-unavailable-icon" aria-hidden="true">!</div>
        <div class="min-w-0 flex-1">
          <h2 class="billing-unavailable-title">{{ capabilityState === 'outdated' ? t('billingCenter.outdatedTitle') : t('billingCenter.pendingTitle') }}</h2>
          <p class="billing-unavailable-description">{{ capabilityState === 'outdated' ? t('billingCenter.outdated') : t('billingCenter.disabled') }}</p>
          <p class="mt-2 text-xs text-[var(--color-text-secondary)]">{{ t('billingCenter.legacyAvailable') }}</p>
        </div>
        <router-link to="/admin/ops" class="btn btn-secondary btn-sm">{{ t('billingCenter.opsOverview') }}</router-link>
      </section>
      <div v-else-if="error" class="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-700 dark:border-red-900 dark:bg-red-950/30 dark:text-red-300" role="alert">
        {{ t('billingCenter.failed') }}
      </div>
      <template v-if="!unavailable">
        <div class="billing-metrics">
          <div v-for="(stat,index) in stats" :key="stat.label" class="billing-metric" :class="{'billing-metric--alert': index===0 && Number(summary?.amount_mismatches ?? 0)>0}">
            <div class="billing-metric-top">
              <span class="billing-metric-label">{{ stat.label }}</span>
              <span class="billing-metric-mark" aria-hidden="true">{{ metricMarks[index] }}</span>
            </div>
            <div class="billing-metric-value" :aria-busy="loading">{{ loading && summary==null ? '…' : stat.value }}</div>
            <div class="billing-metric-foot">{{ metricFootnotes[index] }}</div>
          </div>
        </div>
        <div class="billing-table-card">
          <div class="billing-section-top">
            <div>
              <h2 class="billing-section-title">{{ t('billingCenter.exploreTitle') }}</h2>
              <p class="billing-section-subtitle">{{ t('billingCenter.exploreSubtitle') }}</p>
            </div>
            <span class="billing-record-count" v-if="tab!=='finance' && tab!=='health'">{{ count }} {{ t('billingCenter.records') }}</span>
          </div>
          <div class="billing-tabs" role="tablist" :aria-label="t('billingCenter.exploreTitle')">
            <button v-for="item in tabs" :key="item.key" type="button" role="tab" :aria-selected="tab===item.key"
              class="billing-tab" :class="{'billing-tab--active': tab===item.key}"
              @click="changeTab(item.key)">{{ item.title }}</button>
          </div>
          <div v-if="tab==='findings' || tab==='operations'" class="billing-filters">
            <input v-model.trim="search" class="input min-w-[200px] max-w-lg flex-1" maxlength="255" :placeholder="t('billingCenter.search')" @keyup.enter="applySearch" />
            <select v-model="state" class="input w-40" @change="applySearch">
              <option value="all">{{ t('billingCenter.all') }}</option>
              <option :value="tab==='findings'?'open':'manual_required'">{{ t('billingCenter.open') }}</option>
              <option value="resolved">{{ t('billingCenter.resolved') }}</option>
            </select>
            <select v-if="tab==='findings'" v-model="kind" class="input w-48" @change="applySearch">
              <option value="all">{{ t('billingCenter.all') }}</option>
              <option value="amount_mismatch">{{ t('billingCenter.amountMismatch') }}</option>
              <option value="missing_usage_log">{{ t('billingCenter.missingLog') }}</option>
            </select>
            <button type="button" class="btn btn-primary" @click="applySearch">{{ t('billingCenter.searchButton') }}</button>
          </div>
          <div v-if="tab==='findings'" class="billing-table-wrap overflow-x-auto">
            <table class="billing-table w-full min-w-[880px] text-left text-sm">
              <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900 dark:text-gray-400"><tr>
                <th class="p-3">{{ t('billingCenter.request') }}</th>
                <th class="p-3">{{ t('billingCenter.classification') }}</th>
                <th class="p-3 text-right">{{ t('billingCenter.expected') }}</th>
                <th class="p-3 text-right">{{ t('billingCenter.logged') }}</th>
                <th class="p-3 text-right">{{ t('billingCenter.difference') }}</th>
                <th class="p-3">{{ t('billingCenter.checked') }}</th>
                <th class="p-3">{{ t('billingCenter.result') }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="item in findings.items" :key="item.id" class="border-t border-gray-100 hover:bg-gray-50 dark:border-dark-700 dark:hover:bg-dark-700/40">
                  <td class="max-w-60 p-3"><button type="button" class="block max-w-60 truncate text-left font-mono text-xs text-primary-600 hover:underline dark:text-primary-400" :title="item.request_id" @click="openDetail(item.id)">{{ item.request_id }}</button><span class="text-xs text-gray-400">#{{ item.settlement_id }}</span></td>
                  <td class="p-3 text-xs"><span class="billing-classification" :class="item.classification === 'micro_variance' ? 'billing-classification--subtle' : 'billing-classification--warning'">{{ classification(item.classification) }}</span></td>
                  <td class="p-3 text-right font-mono text-xs tabular-nums">{{ item.expected_cost }}</td>
                  <td class="p-3 text-right font-mono text-xs tabular-nums">{{ item.actual_cost ?? '—' }}</td>
                  <td class="p-3 text-right font-mono text-xs tabular-nums">{{ item.difference ?? '—' }}</td>
                  <td class="p-3 whitespace-nowrap text-xs">{{ formatTime(item.last_seen_at) }}</td>
                  <td class="p-3 text-xs"><span class="billing-classification" :class="item.resolved_at ? 'billing-classification--good' : 'billing-classification--warning'">{{ item.resolved_at ? t('billingCenter.resolved') : t('billingCenter.open') }}</span></td>
                </tr>
                <tr v-if="!loading && findings.items.length===0"><td colspan="7" class="billing-table-empty"><strong>{{ t('billingCenter.noData') }}</strong><span>{{ t('billingCenter.emptyHint') }}</span></td></tr>
              </tbody>
            </table>
          </div>
          <div v-else-if="tab==='operations'" class="overflow-x-auto">
            <table class="billing-table w-full min-w-[740px] text-left text-sm">
              <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900 dark:text-gray-400"><tr>
                <th class="p-3">{{ t('billingCenter.request') }}</th><th class="p-3">{{ t('billingCenter.operation') }}</th>
                <th class="p-3">{{ t('billingCenter.opState') }}</th><th class="p-3">{{ t('billingCenter.errorCode') }}</th>
                <th class="p-3">{{ t('billingCenter.attempts') }}</th><th class="p-3">{{ t('billingCenter.created') }}</th>
                <th class="p-3">{{ t('billingCenter.recheck') }}</th>
              </tr></thead>
              <tbody>
                <tr v-for="item in operations.items" :key="item.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="p-3"><router-link :to="usageLink(item.request_id, item.user_id, item.created_at)" class="font-mono text-xs text-primary-600 hover:underline">{{ item.request_id }}</router-link></td>
                  <td class="p-3">{{ item.operation }}</td><td class="p-3">{{ item.state }}</td>
                  <td class="p-3">{{ item.error_code || '—' }}</td><td class="p-3">{{ item.attempts }}</td>
                  <td class="p-3 whitespace-nowrap">{{ formatTime(item.created_at) }}</td>
                  <td class="p-3">
                    <form v-if="item.state==='manual_required'" class="flex min-w-52 flex-col gap-2" @submit.prevent="recheckOperation(item.id)">
                      <input v-model="operationNotes[item.id]" class="input w-full text-xs" maxlength="1000" :placeholder="t('billingCenter.recheckNote')" required />
                      <button type="submit" class="btn btn-secondary btn-sm" :disabled="pendingOperation!==null||!operationNotes[item.id]?.trim()">{{ t('billingCenter.recheck') }}</button>
                    </form>
                    <span v-else>—</span>
                  </td>
                </tr>
                <tr v-if="!loading && operations.items.length===0"><td colspan="7" class="billing-table-empty"><strong>{{ t('billingCenter.noData') }}</strong><span>{{ t('billingCenter.emptyHint') }}</span></td></tr>
              </tbody>
            </table>
          </div>
          <div v-else-if="tab==='history'" class="overflow-x-auto">
            <table class="billing-table w-full min-w-[780px] text-left text-sm">
              <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-900 dark:text-gray-400">
                <tr><th class="p-3">{{ t('billingCenter.request') }}</th><th class="p-3">{{ t('billingCenter.reviewState') }}</th>
                  <th class="p-3">{{ t('billingCenter.loss') }}</th><th class="p-3">{{ t('billingCenter.recovered') }}</th>
                  <th class="p-3">{{ t('billingCenter.reviewer') }}</th><th class="p-3">{{ t('billingCenter.created') }}</th></tr>
              </thead>
              <tbody>
                <tr v-for="item in history.items" :key="item.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="p-3"><button v-if="item.source_available" type="button" class="max-w-56 truncate font-mono text-xs text-primary-600 hover:underline" :title="item.request_id" @click="openDetail(item.finding_id)">{{ item.request_id }}</button><span v-else class="font-mono text-xs" :title="t('billingCenter.evidenceArchived')">{{ item.request_id }}</span><div class="text-xs text-gray-500">#{{ item.settlement_id }}</div></td>
                  <td class="p-3">{{ item.state }}<div class="mt-1 max-w-56 truncate text-xs text-gray-500" :title="item.note">{{ item.note }}</div></td>
                  <td class="p-3 font-mono">{{ item.confirmed_loss_usd }}</td>
                  <td class="p-3 font-mono">{{ item.recovered_usd }}</td>
                  <td class="p-3">{{ item.reviewer_id }}</td>
                  <td class="p-3 whitespace-nowrap">{{ formatTime(item.created_at) }}</td>
                </tr>
                <tr v-if="!loading && history.items.length===0"><td colspan="6" class="billing-table-empty"><strong>{{ t('billingCenter.noData') }}</strong><span>{{ t('billingCenter.emptyHint') }}</span></td></tr>
              </tbody>
            </table>
          </div>
          <div v-else-if="tab==='finance'" class="grid grid-cols-1 gap-4 p-5 md:grid-cols-3">
            <div class="rounded-xl border border-[var(--color-border)] bg-[var(--color-surface-soft)] p-5">
              <p class="text-xs text-gray-500">{{ t('billingCenter.titleLoss') }}</p>
              <p class="mt-2 text-xl font-semibold tabular-nums">{{ summary?.manually_confirmed_loss_usd ?? '—' }} USD</p>
            </div>
            <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-900">
              <p class="text-xs text-gray-500">{{ t('billingCenter.titleRecovery') }}</p>
              <p class="mt-2 text-xl font-semibold tabular-nums">{{ summary?.manually_recorded_recovery_usd ?? '—' }} USD</p>
            </div>
            <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-900">
              <p class="text-xs text-gray-500">{{ t('billingCenter.titleOutstanding') }}</p>
              <p class="mt-2 text-xl font-semibold tabular-nums">{{ summary?.manually_unrecovered_loss_usd ?? '—' }} USD</p>
            </div>
            <p class="md:col-span-3 text-sm text-gray-500">{{ t('billingCenter.reviewHelp') }}</p>
          </div>
          <div v-else-if="tab==='health'" class="space-y-4 p-4">
            <p class="text-sm text-gray-500">{{ t('billingCenter.readOnly') }}</p>
            <dl class="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <div v-for="item in healthItems" :key="item.label" class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900"><dt class="text-xs text-gray-500">{{ item.label }}</dt><dd class="mt-1 font-semibold">{{ item.value }}</dd></div>
            </dl>
            <div v-if="health?.recording_gaps?.length" class="space-y-2">
              <div v-for="gap in health.recording_gaps" :key="gap.instance_id" class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 p-3 text-sm dark:border-dark-700">
                <div class="min-w-0"><div class="break-all font-mono text-xs">{{ gap.instance_id }}</div>
                  <p class="text-xs text-gray-500">{{ gap.missed_count }} / {{ gap.acknowledged_count }} · {{ formatTime(gap.last_missed_at) }}</p></div>
                <form v-if="gap.missed_count>gap.acknowledged_count" class="flex flex-1 flex-wrap justify-end gap-2" @submit.prevent="acknowledgeGap(gap.instance_id)">
                  <input v-model="gapNotes[gap.instance_id]" class="input w-64 text-xs" maxlength="1000" required :placeholder="t('billingCenter.recheckNote')" />
                  <button type="submit" class="btn btn-secondary btn-sm" :disabled="pendingGap!==null||!gapNotes[gap.instance_id]?.trim()">{{ t('billingCenter.acknowledge') }}</button>
                </form>
              </div>
            </div>
            <router-link to="/admin/ops" class="text-sm text-primary-600 hover:underline">{{ t('billingCenter.back') }}</router-link>
          </div>
          <div v-if="tab!=='health' && tab!=='finance'" class="flex items-center justify-between border-t border-gray-200 p-3 text-sm dark:border-dark-600">
            <span class="text-gray-500">{{ count }} · {{ t('billingCenter.page') }} {{ page }} / {{ maxPage }}</span>
            <div class="flex gap-2">
              <button class="btn btn-secondary btn-sm" type="button" :disabled="page<=1||loading" @click="gotoPage(page-1)">{{ t('billingCenter.prev') }}</button>
              <button class="btn btn-secondary btn-sm" type="button" :disabled="page>=maxPage||loading" @click="gotoPage(page+1)">{{ t('billingCenter.next') }}</button>
            </div>
          </div>
        </div>
        <div class="billing-footnote"><span aria-hidden="true">ⓘ</span><p>{{ t('billingCenter.lossDisclaimer') }}</p></div>
      </template>
      <div v-if="detail || detailLoading" class="fixed inset-0 z-[90] flex justify-end bg-black/45" @click.self="closeDetail">
        <section role="dialog" aria-modal="true" :aria-label="t('billingCenter.view')" class="h-full w-full max-w-2xl overflow-y-auto bg-white p-5 shadow-xl dark:bg-dark-800">
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-lg font-semibold">{{ t('billingCenter.view') }}</h2>
            <button class="btn btn-secondary btn-sm" type="button" @click="closeDetail">×</button>
          </div>
          <p v-if="detailLoading" class="mt-5 text-sm text-gray-500">{{ t('common.loading') }}</p>
          <template v-if="detail">
            <p class="mt-3 break-all font-mono text-xs text-gray-500">{{ detail.request_id }}</p>
            <p class="mt-2 text-sm">{{ classification(detail.classification) }} · {{ detail.evidence_status }}</p>
            <div class="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-3">
              <div v-for="field in detailFields" :key="field.label" class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
                <div class="text-xs text-gray-500">{{ field.label }}</div><div class="mt-1 break-all font-mono text-xs">{{ field.value ?? '—' }}</div>
              </div>
            </div>
            <div class="mt-4 rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-900">
              <p>{{ t('billingCenter.readOnly') }}</p>
              <router-link v-if="detail.usage_log_id" class="mt-2 inline-block text-primary-600 hover:underline" :to="usageLink(detail.request_id, detail.user_id, detail.request_created_at ?? detail.first_seen_at, detail.api_key_id)">{{ t('billingCenter.usage') }}</router-link>
              <p v-else class="mt-2 text-amber-700 dark:text-amber-300">{{ t('billingCenter.emptyRecord') }}</p>
            </div>
            <div class="mt-5 space-y-3 border-t border-gray-200 pt-4 dark:border-dark-700">
              <h3 class="font-semibold">{{ t('billingCenter.review') }}</h3>
              <p class="text-xs text-gray-500">{{ t('billingCenter.reviewHelp') }}</p>
              <select v-model="review.state" class="input w-full">
                <option value="needs_review">{{ t('billingCenter.needsReview') }}</option>
                <option value="precision_variance">{{ t('billingCenter.precision') }}</option>
                <option value="no_financial_loss">{{ t('billingCenter.noLoss') }}</option>
                <option value="confirmed_loss">{{ t('billingCenter.confirmed') }}</option>
              </select>
              <textarea v-model="review.note" class="input w-full" rows="3" maxlength="1000" :placeholder="t('billingCenter.reviewNote')" />
              <input v-model.trim="review.evidence_ref" class="input w-full" maxlength="200" :placeholder="t('billingCenter.evidence')" />
              <div v-if="review.state==='confirmed_loss'" class="grid grid-cols-2 gap-2">
                <label class="text-xs">{{ t('billingCenter.loss') }}<input v-model.trim="review.confirmed_loss_usd" class="input mt-1 w-full" inputmode="decimal" /></label>
                <label class="text-xs">{{ t('billingCenter.recovered') }}<input v-model.trim="review.recovered_usd" class="input mt-1 w-full" inputmode="decimal" /></label>
              </div>
              <button type="button" class="btn btn-primary" :disabled="reviewSaving||review.note.trim().length<10" @click="saveReview">{{ t('billingCenter.save') }}</button>
              <p v-if="reviewMessage" class="text-xs text-gray-500">{{ reviewMessage }}</p>
            </div>
            <div class="mt-5 border-t border-gray-200 pt-4 dark:border-dark-700">
              <h3 class="mb-2 font-semibold">{{ t('billingCenter.reviews') }}</h3>
              <p v-if="reviews.length===0" class="text-sm text-gray-500">{{ t('billingCenter.noData') }}</p>
              <div v-for="item in reviews" :key="item.id" class="mb-2 rounded-lg border border-gray-200 p-3 text-xs dark:border-dark-700">
                <div class="flex justify-between"><strong>{{ item.state }}</strong><time>{{ formatTime(item.created_at) }}</time></div>
                <p class="mt-1 whitespace-pre-wrap">{{ item.note }}</p>
                <p class="mt-1 text-gray-500">{{ t('billingCenter.reviewer') }}: {{ item.reviewer_id }} · {{ item.confirmed_loss_usd }} USD · {{ item.recovered_usd }} USD</p>
              </div>
            </div>
          </template>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { billingCenterAPI, listBillingReviewHistory, opsAPI, type BillingCenterDetail, type BillingCenterFinding, type BillingCenterOperation, type BillingCenterPage, type BillingCenterReview, type BillingCenterReviewHistoryItem, type BillingCenterSummary, type OpsBillingHealth } from '@/api/admin/ops'

const { t } = useI18n()
const metricMarks = ['!', '≈', '∑', 'USD', '+', '−']
type Tab = 'findings' | 'operations' | 'finance' | 'history' | 'health'
const tabs = computed((): Array<{ key: Tab; title: string }> => [
  { key: 'findings', title: t('billingCenter.findings') },
  { key: 'operations', title: t('billingCenter.operations') },
  { key: 'finance', title: t('billingCenter.finance') },
  { key: 'history', title: t('billingCenter.history') },
  { key: 'health', title: t('billingCenter.health') }
])
const tab = ref<Tab>('findings')
const state = ref('open')
const kind = ref('all')
const search = ref('')
const appliedSearch = ref('')
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const unavailable = ref(false)
const capabilityState = ref<'unchecked' | 'enabled' | 'disabled' | 'outdated'>('unchecked')
const error = ref(false)
const summary = ref<BillingCenterSummary | null>(null)
const health = ref<OpsBillingHealth | null>(null)
const findings = ref<BillingCenterPage<BillingCenterFinding>>({ items: [], total: 0, page: 1, page_size: pageSize })
const operations = ref<BillingCenterPage<BillingCenterOperation>>({ items: [], total: 0, page: 1, page_size: pageSize })
const history = ref<BillingCenterPage<BillingCenterReviewHistoryItem>>({items: [], total: 0, page: 1, page_size: pageSize})
const operationNotes = reactive<Record<number, string>>({})
const gapNotes = reactive<Record<string, string>>({})
const pendingOperation = ref<number | null>(null)
const pendingGap = ref<string | null>(null)
const detail = ref<BillingCenterDetail | null>(null)
const detailLoading = ref(false)
const reviews = ref<BillingCenterReview[]>([])
const reviewSaving = ref(false)
const reviewMessage = ref('')
const review = reactive({ state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
let controller: AbortController | null = null
let sequence = 0
let detailSequence = 0
function safeAmount(value: string | number | null | undefined) {
  return value == null ? '—' : String(value)
}
function formatTime(value?: string | null) { return value ? new Date(value).toLocaleString() : '—' }
const metricFootnotes = computed(() => [
  t('billingCenter.metricHintMismatch'),
  t('billingCenter.metricHintMicro'),
  t('billingCenter.metricHintGap'),
  t('billingCenter.metricHintLoss'),
  t('billingCenter.metricHintRecovery'),
  t('billingCenter.metricHintOutstanding')
])
const stats = computed(() => [
  { label: t('billingCenter.titleIssues'), value: safeAmount(summary.value?.amount_mismatches) },
  { label: t('billingCenter.titleMicro'), value: safeAmount(summary.value?.micro_variances) },
  { label: t('billingCenter.titleGap'), value: safeAmount(summary.value?.unacknowledged_gaps) },
  { label: t('billingCenter.titleLoss'), value: summary.value?.manually_confirmed_loss_usd ?? '—' },
  { label: t('billingCenter.titleRecovery'), value: summary.value?.manually_recorded_recovery_usd ?? '—' },
  { label: t('billingCenter.titleOutstanding'), value: summary.value?.manually_unrecovered_loss_usd ?? '—' }
])
const healthItems = computed(() => [
  { label: t('billingCenter.titleIssues'), value: safeAmount(health.value?.amount_mismatches) },
  { label: t('billingCenter.missingLog'), value: safeAmount(health.value?.missing_usage_logs) },
  { label: t('billingCenter.titleGap'), value: safeAmount(summary.value?.unacknowledged_gaps) },
  { label: t('billingCenter.status'), value: health.value?.state ?? t('billingCenter.unknown') },
])
const count = computed(() => tab.value==='findings' ? findings.value.total : tab.value==='history' ? history.value.total : operations.value.total)
const maxPage = computed(() => Math.max(1, Math.ceil(count.value/pageSize)))
const detailFields = computed(() => {
  const d = detail.value
  if (!d) return []
  return [
    { label: t('billingCenter.settlement'), value: d.settlement_id },
    { label: t('billingCenter.expected'), value: d.expected_cost },
    { label: t('billingCenter.logged'), value: d.actual_cost },
    { label: t('billingCenter.difference'), value: d.difference },
    { label: t('billingCenter.user'), value: d.user_id },
    { label: t('billingCenter.key'), value: d.api_key_id },
    { label: t('billingCenter.account'), value: d.account_id },
    { label: t('billingCenter.model'), value: d.model },
    { label: t('billingCenter.requestedModel'), value: d.requested_model },
    { label: t('billingCenter.upstream'), value: d.upstream_model },
    { label: t('billingCenter.input'), value: d.input_tokens },
    { label: t('billingCenter.output'), value: d.output_tokens },
    { label: t('billingCenter.cacheWrite'), value: d.cache_creation_tokens },
    { label: t('billingCenter.cacheRead'), value: d.cache_read_tokens },
    { label: t('billingCenter.rate'), value: d.rate_multiplier },
    { label: t('billingCenter.balance'), value: d.balance_cost },
    { label: t('billingCenter.subscription'), value: d.subscription_cost },
    { label: t('billingCenter.costEstimate'), value: d.account_stats_cost }
  ]
})
function classification(code: string) {
  if (code === 'micro_variance') return t('billingCenter.micro')
  if (code === 'missing_usage_log') return t('billingCenter.missingLog')
  return t('billingCenter.unverified')
}
function usageLink(requestId: string, userId: number | null, at: string, keyId?: number | null) {
  const time = new Date(at)
  const date = Number.isFinite(time.getTime())
    ? [time.getFullYear(), String(time.getMonth() + 1).padStart(2, '0'), String(time.getDate()).padStart(2, '0')].join('-')
    : ''
  const params = new URLSearchParams({ request_id: requestId })
  if (userId) params.set('user_id', String(userId))
  if (keyId) params.set('api_key_id', String(keyId))
  if (date) { params.set('start_date', date); params.set('end_date', date) }
  return '/admin/usage?' + params.toString()
}
async function reload() {
  const seq = ++sequence
  controller?.abort()
  controller = new AbortController()
  const signal = controller.signal
  error.value = false
  loading.value = true
  try {
    // One backend capability request first; never fan out into multiple 404s
    // when the feature flag is off or the UI is newer than the running backend.
    if (capabilityState.value !== 'enabled') {
      const capabilities = await billingCenterAPI.capabilities(signal)
      if (signal.aborted || seq !== sequence) return
      if (!capabilities.enabled) {
        capabilityState.value = 'disabled'
        unavailable.value = true
        summary.value = null
        return
      }
      capabilityState.value = 'enabled'
    }
    unavailable.value = false
    const [newSummary, pageData] = await Promise.all([
      billingCenterAPI.summary(signal),
      tab.value === 'findings'
        ? billingCenterAPI.findings({page:page.value,page_size:pageSize,state:state.value,kind:kind.value,request_id:appliedSearch.value},signal)
        : tab.value === 'operations'
          ? billingCenterAPI.operations({page:page.value,page_size:pageSize,state:state.value,request_id:appliedSearch.value},signal)
          : tab.value === 'history'
            ? listBillingReviewHistory(page.value, pageSize, signal)
            : tab.value === 'health'
              ? opsAPI.getBillingHealth({ signal })
              : Promise.resolve(null)
    ])
    if (signal.aborted || seq!==sequence) return
    summary.value = newSummary
    if (tab.value==='findings') findings.value = pageData as BillingCenterPage<BillingCenterFinding>
    else if (tab.value==='operations') operations.value = pageData as BillingCenterPage<BillingCenterOperation>
    else if (tab.value==='history') history.value = pageData as BillingCenterPage<BillingCenterReviewHistoryItem>
    else if (tab.value==='health') health.value = pageData as OpsBillingHealth
    unavailable.value = false
  } catch (err: unknown) {
    if (signal.aborted || seq!==sequence) return
    const httpError = err as { response?: { status?: number } }
    if (httpError.response?.status === 404) {
      // A missing capability endpoint means backend/UI version skew; a 404
      // after capability success means its feature state changed meanwhile.
      capabilityState.value = 'outdated'
      unavailable.value = true
    } else {
      error.value = true
    }
  } finally { if (seq===sequence) loading.value = false }
}
async function recheckOperation(id: number) {
  const note = operationNotes[id]?.trim()
  if (!note || pendingOperation.value!==null) return
  pendingOperation.value = id
  try { await opsAPI.recheckBillingOperation(id,note); operationNotes[id]=''; await reload() }
  catch { error.value=true }
  finally { pendingOperation.value=null }
}
async function acknowledgeGap(instanceId: string) {
  const note=gapNotes[instanceId]?.trim()
  if (!note || pendingGap.value!==null) return
  pendingGap.value=instanceId
  try { await opsAPI.acknowledgeBillingRecordingGap(instanceId,note);gapNotes[instanceId]='';await reload() }
  catch { error.value=true }
  finally { pendingGap.value=null }
}
function exportCurrentPage() {
  const csvEscape=(value: string|number|null|undefined) => {
    const raw=String(value ?? '')
    const safe=/^[=+@\-\t\r]/.test(raw) ? "'"+raw : raw
    return '"' + safe.replace(/"/g,'""') + '"'
  }
  const rows: Array<Array<string|number|null|undefined>> =
    tab.value==='findings' ? [
      ['Request ID','Settlement ID','Type','Classification','Expected USD','Usage USD','Difference USD','Resolved'],
      ...findings.value.items.map(x=>[x.request_id,x.settlement_id,x.kind,x.classification,x.expected_cost,x.actual_cost,x.difference,x.resolved_at])
    ] : tab.value==='operations' ? [
      ['Request ID','Operation','State','Error Code','Attempts','Created'],
      ...operations.value.items.map(x=>[x.request_id,x.operation,x.state,x.error_code,x.attempts,x.created_at])
    ] : [
      ['Request ID','Settlement ID','State','Reviewer ID','Confirmed Loss USD','Recovered USD','Created'],
      ...history.value.items.map(x=>[x.request_id,x.settlement_id,x.state,x.reviewer_id,x.confirmed_loss_usd,x.recovered_usd,x.created_at])
    ]
  const csv='\uFEFF'+rows.map(row=>row.map(csvEscape).join(',')).join('\r\n')
  const url=URL.createObjectURL(new Blob([csv],{type:'text/csv;charset=utf-8'}))
  const link=document.createElement('a')
  link.href=url;link.download='modurelay-billing-'+tab.value+'-page-'+page.value+'.csv'
  document.body.append(link);link.click();link.remove();URL.revokeObjectURL(url)
}
function changeTab(next: Tab) {
  tab.value = next; page.value = 1; state.value = next==='findings' ? 'open' : 'all'
  void reload()
}
function applySearch() { appliedSearch.value = search.value; page.value = 1; void reload() }
function gotoPage(next: number) { page.value = next; void reload() }
async function openDetail(id: number) {
  const requestSeq = ++detailSequence
  Object.assign(review, { state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
  detail.value = null;reviews.value=[];detailLoading.value=true;reviewMessage.value=''
  try {
    const [d, history] = await Promise.all([billingCenterAPI.detail(id),billingCenterAPI.reviews(id)])
    if (requestSeq!==detailSequence) return
    detail.value=d; reviews.value=history
  } catch {
    if (requestSeq===detailSequence) {
      reviewMessage.value=t('billingCenter.failed')
      error.value=true
    }
  }
  finally { if (requestSeq===detailSequence) detailLoading.value=false }
}
function closeDetail() {
  detailSequence++
  detail.value=null;detailLoading.value=false;reviews.value=[]
  Object.assign(review, { state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
}
async function saveReview() {
  if (!detail.value || reviewSaving.value) return
  reviewSaving.value = true; reviewMessage.value = ''
  const id = detail.value.id
  try {
    await billingCenterAPI.review(id, { ...review,
      confirmed_loss_usd: review.state==='confirmed_loss' ? review.confirmed_loss_usd : '0',
      recovered_usd: review.state==='confirmed_loss' ? review.recovered_usd : '0' })
    reviews.value = await billingCenterAPI.reviews(id)
    reviewMessage.value=t('billingCenter.saved')
    void reload()
  } catch { reviewMessage.value=t('billingCenter.failed') }
  finally { reviewSaving.value=false }
}
onMounted(() => { void reload() })
onBeforeUnmount(() => { controller?.abort();sequence++ })
</script>
, '↗', '−']
type Tab = 'findings' | 'operations' | 'finance' | 'history' | 'health'
const tabs = computed((): Array<{ key: Tab; title: string }> => [
  { key: 'findings', title: t('billingCenter.findings') },
  { key: 'operations', title: t('billingCenter.operations') },
  { key: 'finance', title: t('billingCenter.finance') },
  { key: 'history', title: t('billingCenter.history') },
  { key: 'health', title: t('billingCenter.health') }
])
const tab = ref<Tab>('findings')
const state = ref('open')
const kind = ref('all')
const search = ref('')
const appliedSearch = ref('')
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const unavailable = ref(false)
const capabilityState = ref<'unchecked' | 'enabled' | 'disabled' | 'outdated'>('unchecked')
const error = ref(false)
const summary = ref<BillingCenterSummary | null>(null)
const health = ref<OpsBillingHealth | null>(null)
const findings = ref<BillingCenterPage<BillingCenterFinding>>({ items: [], total: 0, page: 1, page_size: pageSize })
const operations = ref<BillingCenterPage<BillingCenterOperation>>({ items: [], total: 0, page: 1, page_size: pageSize })
const history = ref<BillingCenterPage<BillingCenterReviewHistoryItem>>({items: [], total: 0, page: 1, page_size: pageSize})
const operationNotes = reactive<Record<number, string>>({})
const gapNotes = reactive<Record<string, string>>({})
const pendingOperation = ref<number | null>(null)
const pendingGap = ref<string | null>(null)
const detail = ref<BillingCenterDetail | null>(null)
const detailLoading = ref(false)
const reviews = ref<BillingCenterReview[]>([])
const reviewSaving = ref(false)
const reviewMessage = ref('')
const review = reactive({ state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
let controller: AbortController | null = null
let sequence = 0
let detailSequence = 0
function safeAmount(value: string | number | null | undefined) {
  return value == null ? '—' : String(value)
}
function formatTime(value?: string | null) { return value ? new Date(value).toLocaleString() : '—' }
const stats = computed(() => [
  { label: t('billingCenter.titleIssues'), value: safeAmount(summary.value?.amount_mismatches) },
  { label: t('billingCenter.titleMicro'), value: safeAmount(summary.value?.micro_variances) },
  { label: t('billingCenter.titleGap'), value: safeAmount(summary.value?.unacknowledged_gaps) },
  { label: t('billingCenter.titleLoss'), value: summary.value?.manually_confirmed_loss_usd ?? '—' },
  { label: t('billingCenter.titleRecovery'), value: summary.value?.manually_recorded_recovery_usd ?? '—' },
  { label: t('billingCenter.titleOutstanding'), value: summary.value?.manually_unrecovered_loss_usd ?? '—' }
])
const healthItems = computed(() => [
  { label: t('billingCenter.titleIssues'), value: safeAmount(health.value?.amount_mismatches) },
  { label: t('billingCenter.missingLog'), value: safeAmount(health.value?.missing_usage_logs) },
  { label: t('billingCenter.titleGap'), value: safeAmount(summary.value?.unacknowledged_gaps) },
  { label: t('billingCenter.status'), value: health.value?.state ?? t('billingCenter.unknown') },
])
const count = computed(() => tab.value==='findings' ? findings.value.total : tab.value==='history' ? history.value.total : operations.value.total)
const maxPage = computed(() => Math.max(1, Math.ceil(count.value/pageSize)))
const detailFields = computed(() => {
  const d = detail.value
  if (!d) return []
  return [
    { label: t('billingCenter.settlement'), value: d.settlement_id },
    { label: t('billingCenter.expected'), value: d.expected_cost },
    { label: t('billingCenter.logged'), value: d.actual_cost },
    { label: t('billingCenter.difference'), value: d.difference },
    { label: t('billingCenter.user'), value: d.user_id },
    { label: t('billingCenter.key'), value: d.api_key_id },
    { label: t('billingCenter.account'), value: d.account_id },
    { label: t('billingCenter.model'), value: d.model },
    { label: t('billingCenter.requestedModel'), value: d.requested_model },
    { label: t('billingCenter.upstream'), value: d.upstream_model },
    { label: t('billingCenter.input'), value: d.input_tokens },
    { label: t('billingCenter.output'), value: d.output_tokens },
    { label: t('billingCenter.cacheWrite'), value: d.cache_creation_tokens },
    { label: t('billingCenter.cacheRead'), value: d.cache_read_tokens },
    { label: t('billingCenter.rate'), value: d.rate_multiplier },
    { label: t('billingCenter.balance'), value: d.balance_cost },
    { label: t('billingCenter.subscription'), value: d.subscription_cost },
    { label: t('billingCenter.costEstimate'), value: d.account_stats_cost }
  ]
})
function classification(code: string) {
  if (code === 'micro_variance') return t('billingCenter.micro')
  if (code === 'missing_usage_log') return t('billingCenter.missingLog')
  return t('billingCenter.unverified')
}
function usageLink(requestId: string, userId: number | null, at: string, keyId?: number | null) {
  const time = new Date(at)
  const date = Number.isFinite(time.getTime())
    ? [time.getFullYear(), String(time.getMonth() + 1).padStart(2, '0'), String(time.getDate()).padStart(2, '0')].join('-')
    : ''
  const params = new URLSearchParams({ request_id: requestId })
  if (userId) params.set('user_id', String(userId))
  if (keyId) params.set('api_key_id', String(keyId))
  if (date) { params.set('start_date', date); params.set('end_date', date) }
  return '/admin/usage?' + params.toString()
}
async function reload() {
  const seq = ++sequence
  controller?.abort()
  controller = new AbortController()
  const signal = controller.signal
  error.value = false
  loading.value = true
  try {
    // One backend capability request first; never fan out into multiple 404s
    // when the feature flag is off or the UI is newer than the running backend.
    if (capabilityState.value !== 'enabled') {
      const capabilities = await billingCenterAPI.capabilities(signal)
      if (signal.aborted || seq !== sequence) return
      if (!capabilities.enabled) {
        capabilityState.value = 'disabled'
        unavailable.value = true
        summary.value = null
        return
      }
      capabilityState.value = 'enabled'
    }
    unavailable.value = false
    const [newSummary, pageData] = await Promise.all([
      billingCenterAPI.summary(signal),
      tab.value === 'findings'
        ? billingCenterAPI.findings({page:page.value,page_size:pageSize,state:state.value,kind:kind.value,request_id:appliedSearch.value},signal)
        : tab.value === 'operations'
          ? billingCenterAPI.operations({page:page.value,page_size:pageSize,state:state.value,request_id:appliedSearch.value},signal)
          : tab.value === 'history'
            ? listBillingReviewHistory(page.value, pageSize, signal)
            : tab.value === 'health'
              ? opsAPI.getBillingHealth({ signal })
              : Promise.resolve(null)
    ])
    if (signal.aborted || seq!==sequence) return
    summary.value = newSummary
    if (tab.value==='findings') findings.value = pageData as BillingCenterPage<BillingCenterFinding>
    else if (tab.value==='operations') operations.value = pageData as BillingCenterPage<BillingCenterOperation>
    else if (tab.value==='history') history.value = pageData as BillingCenterPage<BillingCenterReviewHistoryItem>
    else if (tab.value==='health') health.value = pageData as OpsBillingHealth
    unavailable.value = false
  } catch (err: unknown) {
    if (signal.aborted || seq!==sequence) return
    const httpError = err as { response?: { status?: number } }
    if (httpError.response?.status === 404) {
      // A missing capability endpoint means backend/UI version skew; a 404
      // after capability success means its feature state changed meanwhile.
      capabilityState.value = 'outdated'
      unavailable.value = true
    } else {
      error.value = true
    }
  } finally { if (seq===sequence) loading.value = false }
}
async function recheckOperation(id: number) {
  const note = operationNotes[id]?.trim()
  if (!note || pendingOperation.value!==null) return
  pendingOperation.value = id
  try { await opsAPI.recheckBillingOperation(id,note); operationNotes[id]=''; await reload() }
  catch { error.value=true }
  finally { pendingOperation.value=null }
}
async function acknowledgeGap(instanceId: string) {
  const note=gapNotes[instanceId]?.trim()
  if (!note || pendingGap.value!==null) return
  pendingGap.value=instanceId
  try { await opsAPI.acknowledgeBillingRecordingGap(instanceId,note);gapNotes[instanceId]='';await reload() }
  catch { error.value=true }
  finally { pendingGap.value=null }
}
function exportCurrentPage() {
  const csvEscape=(value: string|number|null|undefined) => {
    const raw=String(value ?? '')
    const safe=/^[=+@\-\t\r]/.test(raw) ? "'"+raw : raw
    return '"' + safe.replace(/"/g,'""') + '"'
  }
  const rows: Array<Array<string|number|null|undefined>> =
    tab.value==='findings' ? [
      ['Request ID','Settlement ID','Type','Classification','Expected USD','Usage USD','Difference USD','Resolved'],
      ...findings.value.items.map(x=>[x.request_id,x.settlement_id,x.kind,x.classification,x.expected_cost,x.actual_cost,x.difference,x.resolved_at])
    ] : tab.value==='operations' ? [
      ['Request ID','Operation','State','Error Code','Attempts','Created'],
      ...operations.value.items.map(x=>[x.request_id,x.operation,x.state,x.error_code,x.attempts,x.created_at])
    ] : [
      ['Request ID','Settlement ID','State','Reviewer ID','Confirmed Loss USD','Recovered USD','Created'],
      ...history.value.items.map(x=>[x.request_id,x.settlement_id,x.state,x.reviewer_id,x.confirmed_loss_usd,x.recovered_usd,x.created_at])
    ]
  const csv='\uFEFF'+rows.map(row=>row.map(csvEscape).join(',')).join('\r\n')
  const url=URL.createObjectURL(new Blob([csv],{type:'text/csv;charset=utf-8'}))
  const link=document.createElement('a')
  link.href=url;link.download='modurelay-billing-'+tab.value+'-page-'+page.value+'.csv'
  document.body.append(link);link.click();link.remove();URL.revokeObjectURL(url)
}
function changeTab(next: Tab) {
  tab.value = next; page.value = 1; state.value = next==='findings' ? 'open' : 'all'
  void reload()
}
function applySearch() { appliedSearch.value = search.value; page.value = 1; void reload() }
function gotoPage(next: number) { page.value = next; void reload() }
async function openDetail(id: number) {
  const requestSeq = ++detailSequence
  Object.assign(review, { state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
  detail.value = null;reviews.value=[];detailLoading.value=true;reviewMessage.value=''
  try {
    const [d, history] = await Promise.all([billingCenterAPI.detail(id),billingCenterAPI.reviews(id)])
    if (requestSeq!==detailSequence) return
    detail.value=d; reviews.value=history
  } catch {
    if (requestSeq===detailSequence) {
      reviewMessage.value=t('billingCenter.failed')
      error.value=true
    }
  }
  finally { if (requestSeq===detailSequence) detailLoading.value=false }
}
function closeDetail() {
  detailSequence++
  detail.value=null;detailLoading.value=false;reviews.value=[]
  Object.assign(review, { state: 'needs_review', note: '', evidence_ref: '', confirmed_loss_usd: '0', recovered_usd: '0' })
}
async function saveReview() {
  if (!detail.value || reviewSaving.value) return
  reviewSaving.value = true; reviewMessage.value = ''
  const id = detail.value.id
  try {
    await billingCenterAPI.review(id, { ...review,
      confirmed_loss_usd: review.state==='confirmed_loss' ? review.confirmed_loss_usd : '0',
      recovered_usd: review.state==='confirmed_loss' ? review.recovered_usd : '0' })
    reviews.value = await billingCenterAPI.reviews(id)
    reviewMessage.value=t('billingCenter.saved')
    void reload()
  } catch { reviewMessage.value=t('billingCenter.failed') }
  finally { reviewSaving.value=false }
}
onMounted(() => { void reload() })
onBeforeUnmount(() => { controller?.abort();sequence++ })
</script>


<style scoped>
.billing-workspace { --billing-border: var(--color-border, #e5e7eb); color: var(--color-text-primary); }
.billing-hero {
  border: 1px solid var(--billing-border);
  border-radius: 18px;
  padding: clamp(18px, 2.4vw, 28px);
  background: var(--color-surface, #fff);
  box-shadow: 0 2px 12px rgba(17,24,39,.035);
}
.billing-hero-top { display: flex; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; gap: 20px; }
.billing-eyebrow { margin-bottom: 8px; font-size: 11px; letter-spacing: .11em; text-transform: uppercase; color: var(--color-text-secondary); font-weight: 700; }
.billing-heading { font-size: clamp(22px, 2vw, 28px); line-height: 1.25; letter-spacing: -.025em; font-weight: 740; }
.billing-subtitle { margin-top: 10px; font-size: 13px; color: var(--color-text-secondary); }
.billing-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.billing-status-line { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 18px; padding-top: 20px; margin-top: 22px; border-top: 1px solid var(--billing-border); font-size: 12px; color: var(--color-text-secondary); }
.billing-pill { display: inline-flex; gap: 7px; align-items: center; padding: 5px 10px; border: 1px solid var(--billing-border); border-radius: 999px; }
.billing-pill--good { color: #15803d; background: #f0fdf4; border-color: #bbf7d0; }
.billing-pill--muted { color: var(--color-text-secondary); }
.billing-status-dot { display: inline-block; width: 7px; height: 7px; border-radius: 100%; background: currentColor; }
.billing-status-time { font-variant-numeric: tabular-nums; }
.billing-hero-safety { margin-left: auto; }
.billing-metrics { display: grid; grid-template-columns: repeat(3,minmax(0,1fr)); gap: 12px; }
.billing-metric { min-width: 0; background: var(--color-surface,#fff); border: 1px solid var(--billing-border); border-radius: 14px; padding: 18px 20px; box-shadow: 0 1px 4px rgba(17,24,39,.025); }
.billing-metric--alert { border-color: #fed7aa; }
.billing-metric-top { display:flex; align-items:center; justify-content:space-between; gap:12px; }
.billing-metric-label { font-size:12px; font-weight: 550; color: var(--color-text-secondary); }
.billing-metric-mark { font-size:16px; opacity:.46; font-weight:600; }
.billing-metric-value { margin-top: 10px; line-height: 1.2; font-size: clamp(23px,2vw,29px); font-weight:730; letter-spacing: -.035em; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.billing-metric-foot { margin-top: 10px; color:var(--color-text-secondary); font-size:11px; }
.billing-table-card { overflow:hidden; border-radius: 16px; background: var(--color-surface,#fff); border:1px solid var(--billing-border); }
.billing-section-top { display:flex; justify-content:space-between; align-items:center; gap:12px; padding:22px 22px 15px; }
.billing-section-title { font-size:16px; font-weight:700; }
.billing-section-subtitle { font-size:12px; color:var(--color-text-secondary); margin-top:5px; }
.billing-record-count { white-space:nowrap; background:var(--color-surface-soft,#f8fafc); padding:5px 10px; border-radius: 8px; font-size:12px; color: var(--color-text-secondary); }
.billing-tabs { display:flex; flex-wrap:wrap; align-items:center; padding:0 16px; gap:2px; border-bottom:1px solid var(--billing-border); }
.billing-tab { position:relative; padding:14px 14px; color:var(--color-text-secondary); font-size:13px; font-weight:550; transition:color .15s; }
.billing-tab:hover { color:var(--color-text-primary); }
.billing-tab--active { color:var(--color-primary,#4f46e5); font-weight:700; }
.billing-tab--active:after { content:''; position:absolute; bottom:-1px; left:12px; right:12px; height:2px; background:var(--color-primary,#4f46e5); border-radius:2px 2px 0 0; }
.billing-filters { display:flex; flex-wrap:wrap; gap:10px; background:var(--color-surface-soft,#f8fafc); border-bottom:1px solid var(--billing-border); padding:14px 20px; }
.billing-table-wrap { min-height: 240px; }
.billing-table th { font-size:11px; font-weight:600; text-transform:none; letter-spacing:.012em; white-space:nowrap; padding:13px 14px; }
.billing-table td { padding:14px; }
.billing-table tbody tr { transition:background .12s; }
.billing-classification { display:inline-block; white-space:nowrap; padding:4px 8px; border-radius:6px; font-size:11px; font-weight:600; }
.billing-classification--warning { background:#ffedd5; color:#9a3412; }
.billing-classification--subtle { background:var(--color-surface-soft,#f3f4f6); color:var(--color-text-secondary); }
.billing-classification--good { background:#dcfce7; color:#166534; }
.billing-table-empty { text-align:center; color:var(--color-text-secondary); padding:50px 20px!important; }
.billing-table-empty strong,.billing-table-empty span { display:block; }
.billing-table-empty strong { color:var(--color-text-primary); margin-bottom:8px; font-weight:600; }
.billing-table-empty span { font-size:12px; }
.billing-footnote { display:flex; gap:9px; align-items:flex-start; font-size:12px; line-height:1.65; color:var(--color-text-secondary); padding:2px 4px; }
.billing-unavailable { display:flex; flex-wrap:wrap; align-items:center; gap:16px; background:var(--color-surface,#fff); border:1px solid var(--billing-border); padding:22px; border-radius:16px; }
.billing-unavailable-icon { width:38px; height:38px; display:flex; align-items:center; justify-content:center; border-radius:11px; background:#fffbeb; color:#b45309; font-weight:700; font-size:19px; }
.billing-unavailable-title { font-size:16px; font-weight:700; }
.billing-unavailable-description { max-width:850px; color:var(--color-text-secondary); font-size:13px; margin-top:6px; line-height:1.7; }
@media (max-width:1023px) { .billing-metrics { grid-template-columns:repeat(2,minmax(0,1fr)); } .billing-hero-safety { margin-left:0; } }
@media (max-width:640px) { .billing-metrics {grid-template-columns:repeat(2,minmax(0,1fr));gap:9px} .billing-metric {padding:13px} .billing-hero{padding:16px} .billing-section-top{padding:16px} .billing-tabs{padding:0 7px} .billing-tab{padding:11px 10px;font-size:12px} .billing-actions{width:100%} .billing-filters{padding:12px} }
:global(.dark) .billing-pill--good { background: rgba(22,101,52,.18); border-color:rgba(34,197,94,.32); color:#86efac; }
:global(.dark) .billing-classification--warning { background:rgba(154,52,18,.25); color:#fdba74; }
:global(.dark) .billing-classification--good { background:rgba(22,101,52,.25); color:#86efac; }
:global(.dark) .billing-metric--alert { border-color:rgba(245,158,11,.4); }
</style>
