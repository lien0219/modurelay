<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import { adminAPI } from '@/api'
import { opsAPI } from '@/api/admin/ops'
import type { AlertRule, MetricType, Operator } from '../types'
import type { OpsSeverity } from '@/api/admin/ops'
import { formatDateTime } from '../utils/opsFormatters'
import { httpDimensionsFor, httpDimensionKeys, monitoringProtocols, monitoringRoutes, isHTTPMonitoringMetric } from '../monitoringFilters'

const { t } = useI18n()
const appStore = useAppStore()

// 与 DataTable 一致：< 768px 切换为卡片视图，避免宽表在移动端被截断。
const isDesktopViewport = useMediaQuery('(min-width: 768px)')

const loading = ref(false)
const rules = ref<AlertRule[]>([])
const externalIngressAdapter = ref('nginx')
async function loadMonitoringCapabilities() {
  try {
    const capabilities = await opsAPI.getMonitoringCapabilities()
    externalIngressAdapter.value = capabilities.external_ingress_adapter || 'nginx'
  } catch { /* Server validation remains authoritative when discovery is unavailable. */ }
}

async function load() {
  loading.value = true
  try {
    rules.value = await opsAPI.listAlertRules()
  } catch (err: any) {
    console.error('[OpsAlertRulesCard] Failed to load rules', err)
    appStore.showError(err?.response?.data?.detail || t('admin.ops.alertRules.loadFailed'))
    rules.value = []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  load()
  loadGroups()
  loadMonitoringCapabilities()
})

const sortedRules = computed(() => {
  return [...rules.value].sort((a, b) => (b.id || 0) - (a.id || 0))
})

const showEditor = ref(false)
const saving = ref(false)
const editingId = ref<number | null>(null)
const draft = ref<AlertRule | null>(null)

type MetricGroup = 'system' | 'group' | 'account' | 'monitoring'

interface MetricDefinition {
  type: MetricType
  group: MetricGroup
  label: string
  description: string
  recommendedOperator: Operator
  recommendedThreshold: number
  unit?: string
}

const groupMetricTypes = new Set<MetricType>([
  'group_available_accounts',
  'group_available_ratio',
  'group_rate_limit_ratio'
])

const monitoringMetricTypes: MetricType[] = [
  'request_count_started', 'pod_oom_count', 'hpa_target_cpu_utilization_percent', 'hpa_target_memory_utilization_percent', 'deployment_cpu_usage_percent', 'deployment_memory_usage_percent', 'deployment_restarts', 'deployment_oom', 'deployment_oom_count',
  'db_instance_connections', 'db_instance_limit', 'redis_instance_connections', 'redis_instance_limit', 'db_instance_usage_percent', 'redis_instance_usage_percent',
  'qps_started', 'rpm_started',
  'db_pool_wait_count', 'db_pool_wait_duration_ms', 'redis_pool_timeout_count',
  'qps', 'rpm', 'request_count', 'pod_cpu_cores', 'pod_cpu_limit_cores', 'cluster_cpu_usage_percent', 'pod_memory_bytes', 'pod_memory_limit_bytes', 'pod_ready', 'pod_pending', 'pod_unschedulable', 'pod_crash_loop', 'pod_cpu_throttling_percent', 'hpa_current_replicas', 'hpa_desired_replicas', 'hpa_max_replicas', 'hpa_at_max', 'deployment_desired_replicas', 'deployment_available_replicas', 'deployment_ready_replicas', 'scrape_up', 'monitoring_source_unavailable',
  'http_p95_ms', 'http_p99_ms', 'ttft_p95_ms', 'ttft_p99_ms',
  'http_4xx_count', 'http_5xx_count', 'http_429_count', 'http_4xx_rate', 'http_5xx_rate',
  'pod_cpu_usage_percent', 'pod_memory_usage_percent', 'pod_restarts', 'pod_oom'
]
const rateMetricTypes = new Set<MetricType>([
  'success_rate', 'error_rate', 'upstream_error_rate',
  ...monitoringMetricTypes.filter(metric => metric.startsWith('http_') || metric.startsWith('ttft_') || ['qps', 'rpm', 'qps_started', 'rpm_started', 'request_count', 'request_count_started'].includes(metric))
])
const resourceKeys = ['cluster', 'namespace', 'service', 'deployment', 'pod', 'uid', 'source', ...httpDimensionKeys] as const
const visibleRuleResourceKeys = computed(() => {
  const type = draft.value?.metric_type ?? ''
  if (type === 'monitoring_source_unavailable') return []
  if (type.startsWith('db_instance_') || type.startsWith('redis_instance_')) return ['cluster']
  if (type.startsWith('hpa_')) return ['cluster', 'namespace']
  if (type.startsWith('deployment_')) return ['cluster', 'namespace', 'deployment']
  const dimensions = httpDimensionsFor(type, resourceValue('source'), externalIngressAdapter.value)
  const allowed = resourceKeys.filter(key => !httpDimensionKeys.includes(key as typeof httpDimensionKeys[number]) || dimensions.includes(key as typeof httpDimensionKeys[number]))
  if (type.endsWith('_started') || !isHTTPMonitoringMetric(type)) return allowed.filter(key => key !== 'source')
  if (resourceValue('source') === 'external_ingress') return allowed.filter(key => !['pod', 'uid', 'deployment'].includes(key))
  return allowed
})
const silenceUntil = computed({
  get() {
    const raw = draft.value?.filters?.silenced_until
    if (!raw) return ''
    const date = new Date(String(raw))
    return Number.isFinite(date.getTime()) ? new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16) : ''
  },
  set(value: string) { setResource('silenced_until', value ? new Date(value).toISOString() : '') }
})
const isGlobalInfrastructureMetric = computed(() => !!draft.value && (draft.value.metric_type.startsWith('billing_')))
const isMonitoringMetric = computed(() => !!draft.value && monitoringMetricTypes.includes(draft.value.metric_type))
const webhookText = ref('')
const webhookTesting = ref(false)
function resourceValue(key: string): string {
  return String(draft.value?.filters?.[key] ?? '')
}
const ruleSourceOptions = computed(() => [
  { value: '', label: t('admin.ops.monitoring.appSource') },
  { value: 'app', label: t('admin.ops.monitoring.appSource') },
  { value: 'ingress', label: t('admin.ops.monitoring.ingressSource') },
  ...(!draft.value?.metric_type.startsWith('ttft_') ? [{ value: 'external_ingress', label: t('admin.ops.monitoring.externalIngressSource') }] : [])
])
const ruleDimensionOptions = (key: string) => [
  { value: '', label: t('admin.ops.monitoring.allValues') },
  ...(key === 'protocol' ? monitoringProtocols : monitoringRoutes).map(value => ({ value, label: value }))
]
function setResource(key: string, value: string | number | boolean) {
  if (!draft.value) return
  draft.value.filters ??= {}
  if (value === '') delete draft.value.filters[key]
  else draft.value.filters[key] = value
}
async function testWebhook() {
  const url = webhookText.value.split(/\r?\n/).map(value => value.trim()).find(Boolean)
  if (!url) return
  webhookTesting.value = true
  try {
    await opsAPI.testAlertWebhook(url)
    appStore.showSuccess(t('admin.ops.monitoring.webhookTestSuccess'))
  } catch {
    appStore.showError(t('admin.ops.monitoring.webhookTestFailed'))
  } finally {
    webhookTesting.value = false
  }
}

function parsePositiveInt(value: unknown): number | null {
  if (value == null) return null
  if (typeof value === 'boolean') return null
  const n = typeof value === 'number' ? value : Number.parseInt(String(value), 10)
  return Number.isFinite(n) && n > 0 ? n : null
}

const groupOptionsBase = ref<SelectOption[]>([])

async function loadGroups() {
  try {
    const list = await adminAPI.groups.getAll()
    groupOptionsBase.value = list.map((g) => ({ value: g.id, label: g.name }))
  } catch (err) {
    console.error('[OpsAlertRulesCard] Failed to load groups', err)
    groupOptionsBase.value = []
  }
}

const isGroupMetricSelected = computed(() => {
  const metricType = draft.value?.metric_type
  return metricType ? groupMetricTypes.has(metricType) : false
})

const draftGroupId = computed<number | null>({
  get() {
    return parsePositiveInt(draft.value?.filters?.group_id)
  },
  set(value) {
    if (!draft.value) return
    if (value == null) {
      if (!draft.value.filters) return
      delete draft.value.filters.group_id
      if (Object.keys(draft.value.filters).length === 0) {
        delete draft.value.filters
      }
      return
    }
    if (!draft.value.filters) draft.value.filters = {}
    draft.value.filters.group_id = value
  }
})

const groupOptions = computed<SelectOption[]>(() => {
  if (isGroupMetricSelected.value) return groupOptionsBase.value
  return [{ value: null, label: t('admin.ops.alertRules.form.allGroups') }, ...groupOptionsBase.value]
})

const metricDefinitions = computed(() => {
  return [
    ...monitoringMetricTypes.map(type => ({
      type,
      group: 'monitoring' as const,
      label: t(`admin.ops.monitoring.metrics.${type}`),
      description: t(type.startsWith('pod_') ? 'admin.ops.monitoring.podRuleHint' : rateMetricTypes.has(type) ? 'admin.ops.monitoring.httpRuleHint' : 'admin.ops.monitoring.infrastructureRuleHint'),
      recommendedOperator: '>' as const,
      recommendedThreshold: type.endsWith('_ms') ? 2000 : type.endsWith('_percent') ? 80 : 1,
      unit: type.endsWith('_ms') ? 'ms' : type.endsWith('_percent') || type.endsWith('_rate') ? '%' : ''
    })),
    ...(['db_advisory_lock_pool_usage_percent', 'db_read_replica_pool_usage_percent', 'billing_missing_usage_logs', 'billing_amount_mismatches', 'billing_failed_settlements', 'billing_compensation_backlog', 'billing_ledger_mismatches'] as MetricType[]).map(type => ({
      type, group: 'monitoring' as const, label: t(`admin.ops.monitoring.metrics.${type}`),
      description: t(type.startsWith('billing_') ? 'admin.ops.monitoring.billing.description' : 'admin.ops.monitoring.capacity.description'), recommendedOperator: '>' as const, recommendedThreshold: type.endsWith('_percent') ? 80 : 0, unit: type.endsWith('_percent') ? '%' : ''
    })),
    // System-level metrics
    {
      type: 'success_rate',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.successRate'),
      description: t('admin.ops.alertRules.metricDescriptions.successRate'),
      recommendedOperator: '<',
      recommendedThreshold: 99,
      unit: '%'
    },
    {
      type: 'error_rate',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.errorRate'),
      description: t('admin.ops.alertRules.metricDescriptions.errorRate'),
      recommendedOperator: '>',
      recommendedThreshold: 1,
      unit: '%'
    },
    {
      type: 'upstream_error_rate',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.upstreamErrorRate'),
      description: t('admin.ops.alertRules.metricDescriptions.upstreamErrorRate'),
      recommendedOperator: '>',
      recommendedThreshold: 1,
      unit: '%'
    },
    {
      type: 'cpu_usage_percent',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.cpu'),
      description: t('admin.ops.alertRules.metricDescriptions.cpu'),
      recommendedOperator: '>',
      recommendedThreshold: 80,
      unit: '%'
    },
    {
      type: 'memory_usage_percent',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.memory'),
      description: t('admin.ops.alertRules.metricDescriptions.memory'),
      recommendedOperator: '>',
      recommendedThreshold: 80,
      unit: '%'
    },
    {
      type: 'db_pool_usage_percent',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.dbPool'),
      description: t('admin.ops.alertRules.metricDescriptions.dbPool'),
      recommendedOperator: '>',
      recommendedThreshold: 80,
      unit: '%'
    },
    {
      type: 'redis_pool_usage_percent',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.redisPool'),
      description: t('admin.ops.alertRules.metricDescriptions.redisPool'),
      recommendedOperator: '>',
      recommendedThreshold: 80,
      unit: '%'
    },
    {
      type: 'concurrency_queue_depth',
      group: 'system',
      label: t('admin.ops.alertRules.metrics.queueDepth'),
      description: t('admin.ops.alertRules.metricDescriptions.queueDepth'),
      recommendedOperator: '>',
      recommendedThreshold: 10
    },

    // Group-level metrics (requires group_id filter)
    {
      type: 'group_available_accounts',
      group: 'group',
      label: t('admin.ops.alertRules.metrics.groupAvailableAccounts'),
      description: t('admin.ops.alertRules.metricDescriptions.groupAvailableAccounts'),
      recommendedOperator: '<',
      recommendedThreshold: 1
    },
    {
      type: 'group_available_ratio',
      group: 'group',
      label: t('admin.ops.alertRules.metrics.groupAvailableRatio'),
      description: t('admin.ops.alertRules.metricDescriptions.groupAvailableRatio'),
      recommendedOperator: '<',
      recommendedThreshold: 50,
      unit: '%'
    },
    {
      type: 'group_rate_limit_ratio',
      group: 'group',
      label: t('admin.ops.alertRules.metrics.groupRateLimitRatio'),
      description: t('admin.ops.alertRules.metricDescriptions.groupRateLimitRatio'),
      recommendedOperator: '>',
      recommendedThreshold: 10,
      unit: '%'
    },

    // Account-level metrics
    {
      type: 'account_rate_limited_count',
      group: 'account',
      label: t('admin.ops.alertRules.metrics.accountRateLimitedCount'),
      description: t('admin.ops.alertRules.metricDescriptions.accountRateLimitedCount'),
      recommendedOperator: '>',
      recommendedThreshold: 0
    },
    {
      type: 'account_error_count',
      group: 'account',
      label: t('admin.ops.alertRules.metrics.accountErrorCount'),
      description: t('admin.ops.alertRules.metricDescriptions.accountErrorCount'),
      recommendedOperator: '>',
      recommendedThreshold: 0
    },
    {
      type: 'account_error_ratio',
      group: 'account',
      label: t('admin.ops.alertRules.metrics.accountErrorRatio'),
      description: t('admin.ops.alertRules.metricDescriptions.accountErrorRatio'),
      recommendedOperator: '>',
      recommendedThreshold: 5,
      unit: '%'
    },
    {
      type: 'account_temp_unscheduled_count',
      group: 'account',
      label: t('admin.ops.alertRules.metrics.accountTempUnscheduledCount'),
      description: t('admin.ops.alertRules.metricDescriptions.accountTempUnscheduledCount'),
      recommendedOperator: '>',
      recommendedThreshold: 0
    },
    {
      type: 'overload_account_count',
      group: 'account',
      label: t('admin.ops.alertRules.metrics.overloadAccountCount'),
      description: t('admin.ops.alertRules.metricDescriptions.overloadAccountCount'),
      recommendedOperator: '>',
      recommendedThreshold: 0
    }
  ] satisfies MetricDefinition[]
})

const selectedMetricDefinition = computed(() => {
  const metricType = draft.value?.metric_type
  if (!metricType) return null
  return metricDefinitions.value.find((m) => m.type === metricType) ?? null
})

const metricOptions = computed(() => {
  const buildGroup = (group: MetricGroup): SelectOption[] => {
    const items = metricDefinitions.value.filter((m) => m.group === group)
    if (items.length === 0) return []
    const headerValue = `__group__${group}`
    return [
      {
        value: headerValue,
        label: t(`admin.ops.alertRules.metricGroups.${group}`),
        disabled: true,
        kind: 'group'
      },
      ...items.map((m) => ({ value: m.type, label: m.label }))
    ]
  }

  return [...buildGroup('system'), ...buildGroup('monitoring'), ...buildGroup('group'), ...buildGroup('account')]
})

const operatorOptions = computed(() => {
  const ops: Operator[] = ['>', '>=', '<', '<=', '==', '!=']
  return ops.map((o) => ({ value: o, label: o }))
})

const severityOptions = computed(() => {
  const sev: OpsSeverity[] = ['P0', 'P1', 'P2', 'P3']
  return sev.map((s) => ({ value: s, label: s }))
})

const windowOptions = computed(() => {
  const windows = [1, 5, 15, 60]
  return windows.map((m) => ({ value: m, label: `${m}m` }))
})

function newRuleDraft(): AlertRule {
  return {
    name: '',
    description: '',
    enabled: true,
    metric_type: 'error_rate',
    operator: '>',
    threshold: 1,
    window_minutes: 1,
    sustained_minutes: 2,
    severity: 'P1',
    cooldown_minutes: 10,
    min_requests: 0,
    notify_email: true
  }
}

function openCreate() {
  editingId.value = null
  draft.value = newRuleDraft()
  webhookText.value = ''
  showEditor.value = true
}

function openEdit(rule: AlertRule) {
  editingId.value = rule.id ?? null
  const next = JSON.parse(JSON.stringify(rule)) as AlertRule
  if (!(typeof next.min_requests === 'number' && Number.isInteger(next.min_requests))) {
    next.min_requests = 0
  }
  draft.value = next
  webhookText.value = Array.isArray(next.filters?.webhook_urls) ? next.filters.webhook_urls.join('\n') : ''
  showEditor.value = true
}

const editorValidation = computed(() => {
  const errors: string[] = []
  const r = draft.value
  if (!r) return { valid: true, errors }
  if (!r.name || !r.name.trim()) errors.push(t('admin.ops.alertRules.validation.nameRequired'))
  if (!r.metric_type) errors.push(t('admin.ops.alertRules.validation.metricRequired'))
  if (groupMetricTypes.has(r.metric_type) && !parsePositiveInt(r.filters?.group_id)) {
    errors.push(t('admin.ops.alertRules.validation.groupIdRequired'))
  }
  if (!r.operator) errors.push(t('admin.ops.alertRules.validation.operatorRequired'))
  if (!(typeof r.threshold === 'number' && Number.isFinite(r.threshold)))
    errors.push(t('admin.ops.alertRules.validation.thresholdRequired'))
  if (!(typeof r.window_minutes === 'number' && Number.isFinite(r.window_minutes) && [1, 5, 15, 60].includes(r.window_minutes))) {
    errors.push(t('admin.ops.alertRules.validation.windowRange'))
  }
  if (!(typeof r.sustained_minutes === 'number' && Number.isInteger(r.sustained_minutes) && r.sustained_minutes >= 1 && r.sustained_minutes <= 1440)) {
    errors.push(t('admin.ops.alertRules.validation.sustainedRange'))
  }
  if (!(typeof r.cooldown_minutes === 'number' && Number.isInteger(r.cooldown_minutes) && r.cooldown_minutes >= 0 && r.cooldown_minutes <= 1440)) {
    errors.push(t('admin.ops.alertRules.validation.cooldownRange'))
  }
  if (rateMetricTypes.has(r.metric_type)) {
    const minRequests = r.min_requests ?? 0
    if (!(Number.isInteger(minRequests) && minRequests >= 0 && minRequests <= 1000000)) {
      errors.push(t('admin.ops.alertRules.validation.minRequestsRange'))
    }
  }
  if (webhookText.value.split(/\r?\n/).filter(value => value.trim()).some(value => {
    try { const url = new URL(value.trim()); return url.protocol !== 'https:' || !!url.username || !!url.password } catch { return true }
  })) errors.push(t('admin.ops.monitoring.webhookInvalid'))
  const minErrors = r.filters?.min_errors
  if (minErrors != null && (!Number.isInteger(minErrors) || minErrors < 0)) errors.push(t('admin.ops.monitoring.minErrorsInvalid'))
  return { valid: errors.length === 0, errors }
})

const minRequestsApplies = computed(() => (draft.value ? rateMetricTypes.has(draft.value.metric_type) : false))

function rulePayload(rule: AlertRule): AlertRule {
  const payload = { ...rule, filters: { ...rule.filters } }
  if (payload.metric_type !== 'http_4xx_rate' && payload.metric_type !== 'http_4xx_count') delete payload.filters.exclude_429
  if (!['http_4xx_rate', 'http_5xx_rate', 'http_4xx_count', 'http_5xx_count', 'http_429_count'].includes(payload.metric_type)) delete payload.filters.min_errors
  if (monitoringMetricTypes.includes(payload.metric_type) || isGlobalInfrastructureMetric.value) { delete payload.filters.group_id; delete payload.filters.platform; delete payload.filters.region }
  for (const key of resourceKeys) {
    if (!monitoringMetricTypes.includes(payload.metric_type) || !visibleRuleResourceKeys.value.includes(key)) delete payload.filters[key]
  }
  const urls = webhookText.value.split(/\r?\n/).map(value => value.trim()).filter(Boolean)
  if (urls.length) payload.filters.webhook_urls = urls
  else delete payload.filters.webhook_urls
  if (!rateMetricTypes.has(payload.metric_type)) {
    payload.min_requests = 0
  }
  return payload
}

async function save() {
  if (!draft.value) return
  if (!editorValidation.value.valid) {
    appStore.showError(editorValidation.value.errors[0] || t('admin.ops.alertRules.validation.invalid'))
    return
  }
  saving.value = true
  try {
    const payload = rulePayload(draft.value)
    if (editingId.value) {
      await opsAPI.updateAlertRule(editingId.value, payload)
    } else {
      await opsAPI.createAlertRule(payload)
    }
    showEditor.value = false
    draft.value = null
    editingId.value = null
    await load()
    appStore.showSuccess(t('admin.ops.alertRules.saveSuccess'))
  } catch (err: any) {
    console.error('[OpsAlertRulesCard] Failed to save rule', err)
    appStore.showError(err?.response?.data?.detail || t('admin.ops.alertRules.saveFailed'))
  } finally {
    saving.value = false
  }
}

const showDeleteConfirm = ref(false)
const pendingDelete = ref<AlertRule | null>(null)

function requestDelete(rule: AlertRule) {
  pendingDelete.value = rule
  showDeleteConfirm.value = true
}

async function confirmDelete() {
  if (!pendingDelete.value?.id) return
  try {
    await opsAPI.deleteAlertRule(pendingDelete.value.id)
    showDeleteConfirm.value = false
    pendingDelete.value = null
    await load()
    appStore.showSuccess(t('admin.ops.alertRules.deleteSuccess'))
  } catch (err: any) {
    console.error('[OpsAlertRulesCard] Failed to delete rule', err)
    appStore.showError(err?.response?.data?.detail || t('admin.ops.alertRules.deleteFailed'))
  }
}

function cancelDelete() {
  showDeleteConfirm.value = false
  pendingDelete.value = null
}
</script>

<template>
  <div class="rounded-2xl bg-[var(--color-surface)] p-6 shadow-sm ring-1 ring-[var(--color-border-subtle)]">
    <div class="mb-4 flex flex-wrap items-start justify-between gap-3 sm:gap-4">
      <div>
        <h3 class="text-sm font-bold text-[var(--color-text-primary)]">{{ t('admin.ops.alertRules.title') }}</h3>
        <p class="mt-1 text-xs text-[var(--color-text-secondary)]">{{ t('admin.ops.alertRules.description') }}</p>
      </div>

      <div class="flex items-center gap-2">
        <button class="btn btn-sm btn-primary" :disabled="loading" @click="openCreate">
          {{ t('admin.ops.alertRules.create') }}
        </button>
        <button
          class="flex items-center gap-1.5 rounded-lg bg-[var(--color-surface-soft)] px-3 py-1.5 text-xs font-bold text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-border-subtle)] disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="loading"
          @click="load"
        >
          <svg class="h-3.5 w-3.5" :class="{ 'animate-spin': loading }" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
          </svg>
          {{ t('common.refresh') }}
        </button>
      </div>
    </div>

    <div v-if="loading" class="py-10 text-center text-sm text-[var(--color-text-secondary)]">
      {{ t('admin.ops.alertRules.loading') }}
    </div>

    <div v-else-if="sortedRules.length === 0" class="rounded-xl border border-dashed border-[var(--color-border)] p-8 text-center text-sm text-[var(--color-text-secondary)]">
      {{ t('admin.ops.alertRules.empty') }}
    </div>

    <div v-else class="max-h-[520px] overflow-hidden rounded-xl border border-[var(--color-border)]">
      <div class="max-h-[520px] overflow-y-auto">
        <div v-if="!isDesktopViewport" class="divide-y divide-[var(--color-border-subtle)]">
          <div v-for="row in sortedRules" :key="row.id" class="space-y-2 p-4">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-1">
                  <div class="text-xs font-bold text-[var(--color-text-primary)]">{{ row.name }}</div>
                  <span
                    v-if="row.data_status === 'insufficient_data' || row.data_status === 'unknown' || row.data_status === 'unavailable' || row.data_status === 'not_applicable' || row.data_status === 'invalid_rule'"
                    class="inline-flex items-center gap-1 whitespace-nowrap rounded bg-amber-100 px-1.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-400"
                  >
                    {{ row.data_status === 'insufficient_data' ? t('admin.ops.alertRules.insufficientData') : t(`admin.ops.monitoring.ruleStates.${row.data_status}`) }}
                  </span>
                </div>
                <div v-if="row.description" class="mt-0.5 line-clamp-2 text-xs text-[var(--color-text-secondary)]">
                  {{ row.description }}
                </div>
              </div>
              <span class="shrink-0 text-xs font-bold text-[var(--color-text-secondary)]">{{ row.severity }}</span>
            </div>
            <div class="text-xs text-[var(--color-text-secondary)]">
              <span class="font-mono">{{ row.metric_type }}</span>
              <span class="mx-1 text-[var(--color-text-muted)]">{{ row.operator }}</span>
              <span class="font-mono">{{ row.threshold }}</span>
            </div>
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs text-[var(--color-text-secondary)]">
                {{ row.enabled ? t('common.enabled') : t('common.disabled') }}
              </span>
              <div class="flex items-center gap-2">
                <button class="btn btn-sm btn-secondary" @click="openEdit(row)">{{ t('common.edit') }}</button>
                <button class="btn btn-sm btn-danger" @click="requestDelete(row)">{{ t('common.delete') }}</button>
              </div>
            </div>
            <div v-if="row.updated_at" class="text-xs text-[var(--color-text-muted)]">
              {{ formatDateTime(row.updated_at) }}
            </div>
          </div>
        </div>
        <table v-else class="min-w-full divide-y divide-[var(--color-border)]">
          <thead class="sticky top-0 z-10 bg-[var(--color-surface-soft)]">
            <tr>
              <th class="px-4 py-3 text-left text-xs font-bold uppercase tracking-wider text-[var(--color-text-secondary)]">
                {{ t('admin.ops.alertRules.table.name') }}
              </th>
              <th class="px-4 py-3 text-left text-xs font-bold uppercase tracking-wider text-[var(--color-text-secondary)]">
                {{ t('admin.ops.alertRules.table.metric') }}
              </th>
              <th class="px-4 py-3 text-left text-xs font-bold uppercase tracking-wider text-[var(--color-text-secondary)]">
                {{ t('admin.ops.alertRules.table.severity') }}
              </th>
              <th class="px-4 py-3 text-left text-xs font-bold uppercase tracking-wider text-[var(--color-text-secondary)]">
                {{ t('admin.ops.alertRules.table.enabled') }}
              </th>
              <th class="px-4 py-3 text-right text-xs font-bold uppercase tracking-wider text-[var(--color-text-secondary)]">
                {{ t('admin.ops.alertRules.table.actions') }}
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--color-border)] bg-[var(--color-surface)]">
            <tr v-for="row in sortedRules" :key="row.id" class="hover:bg-[var(--color-surface-soft)]">
              <td class="px-4 py-3">
                <div class="flex flex-wrap items-center gap-1">
                  <div class="text-xs font-bold text-[var(--color-text-primary)]">{{ row.name }}</div>
                  <span
                    v-if="row.data_status === 'insufficient_data' || row.data_status === 'unknown' || row.data_status === 'unavailable' || row.data_status === 'not_applicable' || row.data_status === 'invalid_rule'"
                    class="inline-flex items-center gap-1 whitespace-nowrap rounded bg-amber-100 px-1.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-400"
                  >
                    {{ row.data_status === 'insufficient_data' ? t('admin.ops.alertRules.insufficientData') : t(`admin.ops.monitoring.ruleStates.${row.data_status}`) }}
                  </span>
                </div>
                <div v-if="row.description" class="mt-0.5 line-clamp-2 text-xs text-[var(--color-text-secondary)]">
                  {{ row.description }}
                </div>
                <div v-if="row.updated_at" class="mt-1 text-xs text-[var(--color-text-muted)]">
                  {{ formatDateTime(row.updated_at) }}
                </div>
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-xs text-[var(--color-text-secondary)]">
                <span class="font-mono">{{ row.metric_type }}</span>
                <span class="mx-1 text-[var(--color-text-muted)]">{{ row.operator }}</span>
                <span class="font-mono">{{ row.threshold }}</span>
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-xs font-bold text-[var(--color-text-secondary)]">
                {{ row.severity }}
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-xs text-[var(--color-text-secondary)]">
                {{ row.enabled ? t('common.enabled') : t('common.disabled') }}
              </td>
              <td class="whitespace-nowrap px-4 py-3 text-right text-xs">
                <button class="btn btn-sm btn-secondary" @click="openEdit(row)">{{ t('common.edit') }}</button>
                <button class="ml-2 btn btn-sm btn-danger" @click="requestDelete(row)">{{ t('common.delete') }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <BaseDialog
      :show="showEditor"
      :title="editingId ? t('admin.ops.alertRules.editTitle') : t('admin.ops.alertRules.createTitle')"
      width="wide"
      @close="showEditor = false"
    >
      <div class="space-y-4">
        <div v-if="!editorValidation.valid" class="rounded-xl bg-red-50 p-4 text-xs text-red-700 dark:bg-red-900/30 dark:text-red-300">
          <div class="font-bold">{{ t('admin.ops.alertRules.validation.title') }}</div>
          <ul class="mt-1 list-disc pl-5">
            <li v-for="e in editorValidation.errors" :key="e">{{ e }}</li>
          </ul>
        </div>

        <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div class="md:col-span-2">
            <label class="input-label">{{ t('admin.ops.alertRules.form.name') }}</label>
            <input v-model="draft!.name" class="input" type="text" />
          </div>

          <div class="md:col-span-2">
            <label class="input-label">{{ t('admin.ops.alertRules.form.description') }}</label>
            <input v-model="draft!.description" class="input" type="text" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.metric') }}</label>
            <Select v-model="draft!.metric_type" :options="metricOptions" />
            <div v-if="selectedMetricDefinition" class="mt-1 space-y-0.5 text-xs text-[var(--color-text-secondary)]">
              <p>{{ selectedMetricDefinition.description }}</p>
              <p>
                {{
                  t('admin.ops.alertRules.hints.recommended', {
                    operator: selectedMetricDefinition.recommendedOperator,
                    threshold: selectedMetricDefinition.recommendedThreshold,
                    unit: selectedMetricDefinition.unit || ''
                  })
                }}
              </p>
            </div>
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.operator') }}</label>
            <Select v-model="draft!.operator" :options="operatorOptions" />
          </div>

          <div v-if="!isMonitoringMetric && !isGlobalInfrastructureMetric" class="md:col-span-2">
            <label class="input-label">
              {{ t('admin.ops.alertRules.form.groupId') }}
              <span v-if="isGroupMetricSelected" class="ml-1 text-red-500">*</span>
            </label>
            <Select
              v-model="draftGroupId"
              :options="groupOptions"
              searchable
              :placeholder="t('admin.ops.alertRules.form.groupPlaceholder')"
              :error="isGroupMetricSelected && !draftGroupId"
            />
            <p class="mt-1 text-xs text-[var(--color-text-secondary)]">
              {{ isGroupMetricSelected ? t('admin.ops.alertRules.hints.groupRequired') : t('admin.ops.alertRules.hints.groupOptional') }}
            </p>
          </div>

          <fieldset v-if="isMonitoringMetric && visibleRuleResourceKeys.length" class="grid grid-cols-1 gap-3 rounded-xl border border-[var(--color-border)] p-4 md:col-span-2 md:grid-cols-2">
            <legend class="px-1 text-sm font-semibold">{{ t('admin.ops.monitoring.resourceFilters') }}</legend>
            <label v-for="key in visibleRuleResourceKeys" :key="key" class="block text-sm">
              <span class="input-label">{{ t(`admin.ops.monitoring.filters.${key}`) }}</span>
              <Select v-if="key ==='source'" :model-value="resourceValue(key)" :options="ruleSourceOptions" :aria-label="t(`admin.ops.monitoring.filters.${key}`)" data-testid="rule-filter-source" @update:model-value="setResource(key, String($event ??''))" />
              <Select v-else-if="key ==='protocol' || key ==='route'" :model-value="resourceValue(key)" :options="ruleDimensionOptions(key)" :aria-label="t(`admin.ops.monitoring.filters.${key}`)" :data-testid="`rule-filter-${key}`" @update:model-value="setResource(key, String($event ??''))" />
              <input v-else :value="resourceValue(key)" :data-testid="`rule-filter-${key}`" class="input" @input="setResource(key, ($event.target as HTMLInputElement).value.trim())" />
            </label>
            <label v-if="draft!.metric_type === 'http_4xx_rate' || draft!.metric_type === 'http_4xx_count'" class="flex items-center gap-2 text-sm md:col-span-2">
              <input type="checkbox" :checked="!!draft!.filters?.exclude_429" @change="setResource('exclude_429', ($event.target as HTMLInputElement).checked)" />
              {{ t('admin.ops.monitoring.exclude429') }}
            </label>
            <label v-if="draft!.metric_type === 'http_4xx_rate' || draft!.metric_type === 'http_5xx_rate'" class="block text-sm md:col-span-2">
              <span class="input-label">{{ t('admin.ops.monitoring.minErrors') }}</span>
              <input class="input" type="number" min="0" step="1" :value="draft!.filters?.min_errors ?? 0" @input="setResource('min_errors', Number(($event.target as HTMLInputElement).value))" />
            </label>
            <p class="text-xs text-[var(--color-text-secondary)] md:col-span-2">{{ t('admin.ops.monitoring.resourceRuleHint') }}</p>
          </fieldset>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.threshold') }}</label>
            <input v-model.number="draft!.threshold" class="input" type="number" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.severity') }}</label>
            <Select v-model="draft!.severity" :options="severityOptions" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.window') }}</label>
            <Select v-model="draft!.window_minutes" :options="windowOptions" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.sustained') }}</label>
            <input v-model.number="draft!.sustained_minutes" class="input" type="number" min="1" max="1440" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.cooldown') }}</label>
            <input v-model.number="draft!.cooldown_minutes" class="input" type="number" min="0" max="1440" />
          </div>

          <div>
            <label class="input-label">{{ t('admin.ops.alertRules.form.minRequests') }}</label>
            <input
              v-model.number="draft!.min_requests"
              class="input"
              type="number"
              min="0"
              max="1000000"
              :disabled="!minRequestsApplies"
            />
            <p class="mt-1 text-xs text-[var(--color-text-secondary)]">{{ t('admin.ops.alertRules.hints.minRequests') }}</p>
          </div>

          <div class="flex items-center justify-between rounded-xl bg-[var(--color-surface-soft)] px-4 py-3 md:col-span-2">
            <span class="text-xs font-bold text-[var(--color-text-secondary)]">{{ t('admin.ops.alertRules.form.enabled') }}</span>
            <input v-model="draft!.enabled" type="checkbox" class="h-4 w-4 rounded border-[var(--color-border-strong)] text-primary-600 focus:ring-primary-500" />
          </div>

          <label class="block text-sm">
            <span class="input-label">{{ t('admin.ops.monitoring.criticalThreshold') }}</span>
            <input :value="draft!.filters?.critical_threshold ?? ''" type="number" min="0" step="any" class="input" @input="setResource('critical_threshold', ($event.target as HTMLInputElement).value === '' ? '' : Number(($event.target as HTMLInputElement).value))" />
            <span class="mt-1 block text-xs text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.criticalHint') }}</span>
          </label>
          <label class="block text-sm">
            <span class="input-label">{{ t('admin.ops.monitoring.silenceUntil') }}</span>
            <input v-model="silenceUntil" class="input" type="datetime-local" />
          </label>

          <div class="md:col-span-2">
            <label for="rule-webhook-urls" class="input-label">{{ t('admin.ops.monitoring.webhookUrls') }}</label>
            <textarea id="rule-webhook-urls" v-model="webhookText" rows="3" class="input font-mono text-sm" />
            <p class="mt-1 text-xs text-[var(--color-text-secondary)]">{{ t('admin.ops.monitoring.webhookHint') }}</p>
            <button class="btn btn-sm btn-secondary mt-2" :disabled="webhookTesting || !webhookText.trim()" @click="testWebhook">{{ t('admin.ops.monitoring.testWebhook') }}</button>
          </div>

          <div class="flex items-center justify-between rounded-xl bg-[var(--color-surface-soft)] px-4 py-3 md:col-span-2">
            <span class="text-xs font-bold text-[var(--color-text-secondary)]">{{ t('admin.ops.alertRules.form.notifyEmail') }}</span>
            <input v-model="draft!.notify_email" type="checkbox" class="h-4 w-4 rounded border-[var(--color-border-strong)] text-primary-600 focus:ring-primary-500" />
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex items-center justify-end gap-2">
          <button class="btn btn-secondary" :disabled="saving" @click="showEditor = false">
            {{ t('common.cancel') }}
          </button>
          <button class="btn btn-primary" :disabled="saving" @click="save">
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :show="showDeleteConfirm"
      :title="t('admin.ops.alertRules.deleteConfirmTitle')"
      :message="t('admin.ops.alertRules.deleteConfirmMessage')"
      :confirmText="t('common.delete')"
      :cancelText="t('common.cancel')"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />
  </div>
</template>
