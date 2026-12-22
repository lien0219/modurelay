<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { capacityPlanAPI, type CapacityPlanContext, type CapacityPlanInput, type CapacityPlanReport } from '@/api/admin/ops'
import './components/ops-monitoring.css'
import CapacityScenarioPicker from './components/CapacityScenarioPicker.vue'
import { empty, examples, fields, limits, type Draft, type Field, type SavedScenario } from './capacityScenarios'

type Scenario = 'current' | 'custom' | keyof typeof examples
const manual = ref(false)
const groups = computed(() => [
  { title: 'traffic', fields: ['total', 'hot', 'hot_quota', 'headroom_pct', 'tested_per_replica'], hint: 'quotaHint' },
  { title: 'rollout', fields: ['replicas', 'loss', 'surge', 'site'] },
  { title: 'lanesLabel', fields: manual.value ? ['instance', 'ordinary_user', 'burst', 'burst_user'] : ['instance', 'ordinary_user'], hint: manual.value ? 'manualHint' : 'autoHint' },
  { title: 'resources', fields: ['writer_per_replica', 'writer_budget', 'body_mib', 'dispatch_max'], hint: 'writerHint' },
  { title: 'queue', fields: ['dispatch_wait_ms', 'queue_budget_ms'], hint: 'queueHint' }
] satisfies { title: string; fields: Field[]; hint?: string }[])
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const label = (key: string) => t(`admin.ops.planner.${key}`)
const fmt = (v?: number | null) => v == null ? '—' : v.toLocaleString(locale.value)
const current = ref<CapacityPlanContext>()
const loading = ref(true)
const loadError = ref(false)
const scenario = ref<Scenario>('current')
const activeName = ref('')
const form = ref<Draft>({ ...empty })
const edited = ref(false)
let previousSplit: Pick<Draft, 'burst' | 'burst_user'> | undefined
const checked = ref(false)
const pending = ref(false)
const calcError = ref(false)
const changed = ref(false)
const result = ref<CapacityPlanReport>()
let snapshotRequest: AbortController | undefined
let planRequest: AbortController | undefined

function useDraft(input: Draft, source: Scenario, name = '') {
  form.value = { ...input }
  previousSplit = undefined
  manual.value = Number(input.burst) > 0
  activeName.value = name
  scenario.value = source
  checked.value = changed.value = edited.value = false
}

function loadScenario(source: Scenario) {
  if (source === 'single' || source === 'long-term') return useDraft(examples[source], source)
  const c = current.value
  if (!c) return useDraft(empty, 'custom')
  const replicas = c.replicas
  const target = source === 'current' && replicas && c.burst_user > 0 ? c.burst_user * replicas : ''
  useDraft({
    ...empty, total: target && replicas && c.instance > c.burst ? (c.instance - c.burst) * replicas + target : '',
    hot: target, replicas: replicas ?? '', instance: c.instance || '', ordinary_user: c.ordinary_user || '',
    site: c.site || '', writer_per_replica: c.writer_per_replica ?? '', body_mib: c.body_mib || '',
    dispatch_max: c.dispatch_max, burst: c.burst, burst_user: c.burst_user,
    dispatch_wait_ms: c.dispatch_wait_ms ?? 0, queue_budget_ms: c.queue_budget_ms ?? 0
  }, source)
}
function loadSaved(row: SavedScenario) {
  useDraft(row.input, 'custom', row.name)
}
function saved(name: string) {
  activeName.value = name
  scenario.value = 'custom'
  edited.value = false
}
function setPartition(fixed: boolean) {
  if (manual.value === fixed) return
  if (!fixed) previousSplit = { burst: form.value.burst, burst_user: form.value.burst_user }
  const split = previousSplit ?? { burst: current.value?.burst || '', burst_user: current.value?.burst_user || '' }
  manual.value = fixed
  form.value = { ...form.value, ...(fixed ? split : { burst: 0, burst_user: 0 }) }
}

async function loadContext(initial = false) {
  snapshotRequest?.abort()
  invalidatePlan()
  const request = new AbortController()
  snapshotRequest = request
  loading.value = true
  loadError.value = false
  try {
    const data = await capacityPlanAPI.context(request.signal)
    if (request.signal.aborted) return
    current.value = data
    if (initial) loadScenario('current')
    else if (scenario.value === 'current') edited.value = true
  } catch {
    if (request.signal.aborted) return
    current.value = undefined
    loadError.value = true
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

const stats = computed(() => {
  const c = current.value
  const connections = (sample?: CapacityPlanContext['postgresql']) => sample ? `${fmt(sample.used)} / ${fmt(sample.limit)}` : '—'
  return [
    { key: 'reported', icon: 'server', value: fmt(c?.replicas) },
    { key: 'perInstance', icon: 'grid', value: fmt(c?.instance || null) },
    { key: 'pg', icon: 'database', value: connections(c?.postgresql) },
    { key: 'redis', icon: 'cube', value: connections(c?.redis) }
  ] as const
})
const errors = computed(() => {
  const out: Partial<Record<Field, string>> = {}
  const d = form.value
  for (const k of fields) {
    const [min, max] = limits[k]
    const n = d[k]
    if (n === '') out[k] = label('required')
    else if (!Number.isSafeInteger(n) || n < min || n > max) out[k] = t('admin.ops.planner.range', { min: fmt(min), max: fmt(max) })
  }
  if (!out.total && !out.hot && d.hot > d.total) out.hot = label('hotError')
  if (!out.loss && !out.replicas && d.loss >= d.replicas) out.loss = label('lossError')
  if (!out.ordinary_user && !out.instance && Number(d.ordinary_user) * 2 > Number(d.instance)) out.ordinary_user = label('ordinaryError')
  if (d.hot && !out.hot && !out.ordinary_user && d.hot <= Number(d.ordinary_user) && d.hot_quota === 0) out.hot_quota = label('quotaRequired')
  if (manual.value) {
    if (!out.burst && !out.instance && !out.ordinary_user && (!d.burst || Number(d.instance) - d.burst < 2 * Number(d.ordinary_user))) out.burst = label('splitError')
    if (!out.burst_user && !out.burst && !out.ordinary_user && (d.burst_user <= d.ordinary_user || d.burst_user > d.burst)) out.burst_user = label('burstUserError')
  }
  return out
})
const validInput = computed(() => Object.keys(errors.value).length ? null : form.value as CapacityPlanInput)
function focusError() {
  checked.value = true
  const first = groups.value.flatMap(g => g.fields).find(k => errors.value[k])
  if (first) inputs.value?.querySelector<HTMLInputElement>(`#plan-${first}`)?.focus()
}

function invalidatePlan() {
  if (result.value || pending.value) changed.value = true
  planRequest?.abort()
  pending.value = false
  result.value = undefined
  calcError.value = false
}
watch(form, () => { edited.value = true; invalidatePlan() }, { deep: true, flush: 'sync' })

const inputs = ref<HTMLFormElement>()
const assessment = ref<HTMLElement>()
// In a stacked layout the result can be entirely below the submit button.
watch([result, calcError], ([report, failed]) => {
  if (!report && !failed) return
  const panel = assessment.value
  if (!panel) return
  const { top } = panel.getBoundingClientRect()
  if (top < 80 || top > window.innerHeight - 200) panel.scrollIntoView?.({ block: 'start' })
}, { flush: 'post' })

async function calculate() {
  if (pending.value || loading.value) return
  if (!validInput.value) return focusError()
  checked.value = true
  const request = new AbortController()
  planRequest = request
  pending.value = true
  calcError.value = false
  changed.value = false
  result.value = undefined
  try {
    const data = await capacityPlanAPI.calculate({ ...validInput.value }, request.signal)
    if (!request.signal.aborted) result.value = data
  } catch {
    if (!request.signal.aborted) calcError.value = true
  } finally {
    if (!request.signal.aborted) pending.value = false
  }
}

const failure = computed(() => result.value?.issues.find(i => i === 'lanes' || i === 'scale'))
const plan = computed(() => failure.value ? undefined : result.value?.plan)
const budgets = computed(() => {
  const p = result.value?.plan
  if (!p?.site_grant_required_including_surge) return []
  return [
    { key: 'site', required: p.site_grant_required_including_surge, available: Number(form.value.site) },
    { key: 'writer', required: p.writer_client_ceiling_including_surge, available: Number(form.value.writer_budget) }
  ]
})
// Do not confuse current per-replica limits with the proposed split. Use the
// same planned survivor count and headroom in both columns, even on failure.
const currentLanes = computed(() => {
  const c = current.value
  const p = result.value?.plan
  if (!c?.elastic || !p || p.required_ordinary_per_replica == null) return []
  return [
    { key: 'ordinary', actual: c.instance - c.burst, required: p.required_ordinary_per_replica },
    { key: 'hotLimit', actual: Math.min(c.burst, c.burst_user), required: p.required_hot_per_replica }
  ]
})
const overWriterLimit = computed(() => !!current.value?.postgresql && Number(form.value.writer_budget) > current.value.postgresql.limit)
const quotaUnknown = computed(() => !!form.value.hot && !form.value.hot_quota)
const currentQuotaMismatch = computed(() => !!(form.value.hot && form.value.hot_quota && current.value &&
  form.value.hot_quota <= current.value.ordinary_user))
const queueRisk = computed(() => {
  const p = result.value?.plan
  return !!p && p.dispatch_wait_ms >= p.queue_budget_ms
})
const comparison = computed(() => {
  const c = current.value
  const p = plan.value
  if (!p) return []
  return [
    { key: 'site', actual: c?.site || null, proposed: Number(form.value.site) },
    { key: 'instance', actual: c?.instance || null, proposed: Number(form.value.instance) },
    { key: 'ordinary_user', actual: c?.ordinary_user || null, proposed: Number(form.value.ordinary_user) },
    { key: 'writer_per_replica', actual: c?.writer_per_replica, proposed: Number(form.value.writer_per_replica) },
    { key: 'body_mib', actual: c?.body_mib, proposed: Number(form.value.body_mib) },
    { key: 'dispatch_max', actual: c?.dispatch_max, proposed: Number(form.value.dispatch_max) },
    { key: 'ordinary', actual: c?.instance ? c.instance - c.burst : null, proposed: p.ordinary_slots_per_replica },
    { key: 'burst', actual: c?.burst, proposed: p.burst_slots_per_replica },
    { key: 'burstUser', actual: c?.burst_user, proposed: p.burst_user_slots_per_replica },
    { key: 'dispatch_wait_ms', actual: c?.dispatch_wait_ms, proposed: p.dispatch_wait_ms },
    { key: 'queue_budget_ms', actual: c?.queue_budget_ms, proposed: p.queue_budget_ms },
    { key: 'journal', actual: c?.journal, proposed: p.minimum_journal_max_in_flight_per_replica },
    { key: 'userJournal', actual: c?.user_journal, proposed: p.minimum_journal_max_in_flight_per_user }
  ]
})
const command = computed(() => 'go run ./cmd/admission-plan ' + fields
  .map(key => `-${key.replace(/_/g, '-')} ${form.value[key]}`).join(' '))
const draft = computed(() => {
  const p = plan.value
  const c = current.value
  if (!p || result.value?.issues.length !== 0 || !c?.elastic || overWriterLimit.value || queueRisk.value) return ''
  const d = form.value
  const perUser = Math.max(c.user_journal, p.minimum_journal_max_in_flight_per_user)
  return [
    `GATEWAY_ADMISSION_SITE_REGULAR_LIMIT=${d.site}`,
    `GATEWAY_ADMISSION_INSTANCE_REGULAR_LIMIT=${d.instance}`,
    `GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT=${d.ordinary_user}`,
    `GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT=${p.burst_slots_per_replica}`,
    `GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT=${p.burst_user_slots_per_replica}`,
    `GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING=${d.dispatch_max}`,
    `GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS=${d.dispatch_wait_ms}`,
    `BILLING_INFLIGHT_RESERVATION_ADMISSION_QUEUE_BUDGET_MS=${d.queue_budget_ms}`,
    `GATEWAY_REQUEST_BODY_MEMORY_BUDGET_BYTES=${Number(d.body_mib) * 1048576}`,
    `BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT=${Math.max(perUser + 1, c.journal, p.minimum_journal_max_in_flight_per_replica)}`,
    `BILLING_DURABLE_USAGE_SETTLEMENT_MAX_IN_FLIGHT_PER_USER=${perUser}`
  ].join('\n')
})
const overview = computed(() => {
  const d = form.value
  return [
    { key: 'ordinaryTarget', value: !errors.value.total && !errors.value.hot ? Number(d.total) - Number(d.hot) : null },
    { key: 'survive', value: !errors.value.replicas && !errors.value.loss ? Number(d.replicas) - Number(d.loss) : null },
    { key: 'peak', value: !errors.value.replicas && !errors.value.surge ? Number(d.replicas) + Number(d.surge) : null }
  ]
})
const outcome = computed(() => {
  if (!result.value) return 'pending'
  if (result.value.issues.length) return 'short'
  if (quotaUnknown.value || currentQuotaMismatch.value || overWriterLimit.value || queueRisk.value || !current.value?.elastic ||
    currentLanes.value.some(row => row.required > row.actual) || result.value.plan.single_hot_user_handoff_ceiling_after_loss < Number(form.value.hot)) return 'review'
  return form.value.tested_per_replica ? 'ready' : 'staticOnly'
})

onMounted(() => loadContext(true))
onBeforeUnmount(() => {
  snapshotRequest?.abort()
  planRequest?.abort()
})
</script>

<template>
  <section class="capacity-plan" aria-labelledby="capacity-title">
    <header class="ops-monitor-row">
      <div class="ops-monitor-heading">
        <span class="ops-monitor-icon"><Icon name="calculator" aria-hidden="true" /></span>
        <div>
          <h2 id="capacity-title" class="ops-monitor-title">{{ label('title') }}</h2>
          <p class="ops-monitor-description">{{ label('intro') }}</p>
        </div>
      </div>
      <button class="btn btn-secondary" type="button" :disabled="loading" @click="loadContext()">
        <Icon name="refresh" size="sm" aria-hidden="true" />{{ label('refresh') }}
      </button>
    </header>
    <div class="snapshot" :aria-busy="loading">
      <dl class="readings">
        <div v-for="stat in stats" :key="stat.key">
          <dt><Icon :name="stat.icon" size="sm" aria-hidden="true" />{{ label(stat.key) }}</dt>
          <dd>{{ stat.value === '—' ? label('unknown') : stat.value }}</dd>
        </div>
      </dl>
      <dl v-if="current?.elastic" class="dispatch-readings">
        <div><dt>{{ label('window') }}</dt><dd>{{ fmt(current.dispatch_window) }} / {{ fmt(current.dispatch_ceiling) }}</dd></div>
        <div><dt>{{ label('admissionPool') }}</dt><dd>{{ current.admission_pool === 0 ? label('shared') : fmt(current.admission_pool) }}</dd></div>
        <div><dt>{{ label('waits') }}</dt><dd>{{ fmt(current.dispatch_wait_ms) }} / {{ fmt(current.queue_budget_ms) }} ms</dd></div>
        <div><dt>{{ label('timeouts') }}</dt><dd>{{ fmt(current.dispatch_timeouts) }}</dd></div>
      </dl>
      <div class="snapshot-foot" role="status">
        <span v-if="loading">{{ label('loading') }}</span>
        <span v-else-if="loadError" class="error">{{ label('loadError') }}</span>
        <template v-else-if="current">
          <span>{{ label('profile') }} · {{ label(!current.cluster ? 'standalone' : current.elastic ? 'elastic' : 'fixed') }}</span>
          <span>{{ current.sample_at ? t('admin.ops.planner.sampleAt', { time: new Date(current.sample_at).toLocaleString(locale) }) : label('missingSample') }}</span>
        </template>
      </div>
    </div>
    <p v-if="current && !current.elastic" class="note attention">{{ label('modeHint') }}</p>
    <div class="workspace">
      <form ref="inputs" class="surface" novalidate @submit.prevent="calculate">
        <div class="ops-monitor-row">
          <h3 class="ops-monitor-title">{{ label('inputs') }}</h3>
          <button type="button" class="text-action" :disabled="loading || !current" @click="loadScenario('current')">{{ label('loadCurrent') }}</button>
        </div>
        <div class="scenario-row">
          <div class="samples" role="group" :aria-label="label('templates')">
            <button type="button" class="btn btn-secondary btn-sm" data-testid="custom" :disabled="loading"
              :aria-pressed="scenario === 'custom' && !activeName" @click="loadScenario('custom')">{{ label('custom') }}</button>
            <button v-for="key in (['single', 'long-term'] as const)" :key="key" type="button" class="btn btn-secondary btn-sm"
              :disabled="loading" :data-testid="key" :aria-pressed="scenario === key && !edited" @click="loadScenario(key)">{{ label(key === 'single' ? 'single' : 'longTerm') }}</button>
          </div>
          <CapacityScenarioPicker :active="activeName" :input="validInput" :disabled="loading || pending" @invalid="focusError" @load="loadSaved" @saved="saved" />
        </div>
        <p v-if="edited" class="note scenario-note">{{ label('edited') }}</p>
        <p v-else-if="activeName" class="note scenario-note">{{ t('admin.ops.planner.savedHint', { name: activeName }) }}</p>
        <p v-else-if="scenario !== 'current'" class="note scenario-note">{{ label(scenario === 'custom' ? 'customHint' : 'example') }}</p>
        <p v-else-if="current" class="note scenario-note">{{ label(current.replicas && current.burst_user ? 'currentHint' : 'settings') }}</p>
        <fieldset v-for="group in groups" :key="group.title" :disabled="loading && !current">
          <legend>{{ label(group.title) }}</legend>
          <div v-if="group.title === 'lanesLabel'" class="samples partition" role="group" :aria-label="label('lanesLabel')">
            <button type="button" class="btn btn-secondary btn-sm" data-testid="fixed-split" :aria-pressed="manual" @click="setPartition(true)">{{ label('manual') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" data-testid="auto-split" :aria-pressed="!manual" @click="setPartition(false)">{{ label('automatic') }}</button>
          </div>
          <div class="field-grid">
            <label v-for="key in group.fields" :key="key" :for="`plan-${key}`" :class="{ wide: key === 'tested_per_replica' }">
              <span>{{ label(key) }}</span>
              <input :id="`plan-${key}`" v-model.number="form[key]" class="input" type="number" inputmode="numeric" required step="1"
                :min="limits[key][0]" :max="limits[key][1]" :placeholder="label('required')" :aria-invalid="checked && !!errors[key]"
                :aria-describedby="checked && errors[key] ? `error-${key}` : undefined" />
              <small v-if="checked && errors[key]" :id="`error-${key}`" class="error">{{ errors[key] }}</small>
            </label>
          </div>
          <p v-if="group.hint" class="note">{{ label(group.hint) }}</p>
        </fieldset>
        <button class="btn btn-primary submit" type="submit" :disabled="pending || loading" :aria-busy="pending">
          <Icon name="calculator" size="sm" aria-hidden="true" />{{ label(pending ? 'calculating' : 'calculate') }}
        </button>
      </form>
      <section ref="assessment" class="surface assessment" aria-labelledby="assessment-title">
        <div class="ops-monitor-row">
          <h3 id="assessment-title" class="ops-monitor-title">{{ label('result') }}</h3>
          <span class="ops-monitor-state" :data-state="outcome === 'ready' ? 'Available' : outcome" aria-live="polite">{{ label(pending ? 'calculating' : outcome) }}</span>
        </div>
        <dl class="readings summary">
          <div v-for="item in overview" :key="item.key"><dt>{{ label(item.key) }}</dt><dd>{{ fmt(item.value) }}</dd></div>
        </dl>
        <div v-if="calcError" class="message error" role="alert">{{ label('calcError') }}</div>
        <template v-else-if="!result">
          <p class="message note" role="status">{{ label(pending ? 'calculating' : changed ? 'noChange' : 'empty') }}</p>
          <section v-if="current?.elastic" class="block-section">
            <h4>{{ label('runningSplit') }}</h4>
            <div class="split" aria-hidden="true"><span :style="{ flexGrow: current.instance - current.burst }" /><span :style="{ flexGrow: current.burst }" /></div>
            <dl class="result-list">
              <div><dt>{{ label('ordinary') }}</dt><dd>{{ fmt(current.instance - current.burst) }}</dd></div>
              <div><dt>{{ label('burst') }}</dt><dd>{{ fmt(current.burst) }}</dd></div>
              <div><dt>{{ label('burstUser') }}</dt><dd>{{ fmt(current.burst_user) }}</dd></div>
            </dl>
          </section>
        </template>
        <template v-else>
          <p v-if="failure" class="message attention" role="alert">{{ label(failure) }}</p>
          <p v-if="result.issues.includes('quota')" class="message attention" role="alert">{{ t('admin.ops.planner.quota', { min: fmt(Math.max(Number(form.hot), Number(form.ordinary_user) + 1)) }) }}</p>
          <p v-else-if="quotaUnknown" class="note attention">{{ label('unknownQuota') }}</p>
          <section v-if="result.plan.minimum_replicas != null" class="block-section sizing" data-testid="replica-range">
            <h4>{{ label('sizing') }}</h4>
            <dl class="result-list">
              <div><dt>{{ label('testedNeed') }}</dt><dd :class="{ error: result.issues.includes('tested') }">{{ fmt(result.plan.required_total_per_replica) }} / {{ form.tested_per_replica ? fmt(Number(form.tested_per_replica)) : label('untested') }}</dd></div>
              <div><dt>{{ label('minimum') }}</dt><dd>{{ result.plan.minimum_replicas ? fmt(result.plan.minimum_replicas) : label('unreachable') }}</dd></div>
              <div><dt>{{ label('maximum') }}</dt><dd>{{ fmt(result.plan.maximum_replicas) }}</dd></div>
            </dl>
            <p v-if="result.issues.includes('tested')" class="note attention">{{ label('testedShort') }}</p>
            <p v-if="result.plan.minimum_replicas > result.plan.maximum_replicas" class="note attention">{{ label('noOverlap') }}</p>
            <p v-else class="note">{{ label('rangeHint') }}</p>
          </section>
          <section v-if="currentLanes.length" class="block-section" data-testid="current-lanes">
            <h4>{{ label('currentLanes') }}</h4>
            <p class="note">{{ label('currentLanesHint') }}</p>
            <div v-for="row in currentLanes" :key="row.key" class="ops-monitor-row budget-row">
              <span>{{ label(row.key) }} · {{ fmt(row.actual) }} / {{ fmt(row.required) }}</span>
              <strong :class="row.actual < row.required ? 'error' : 'good'">{{ label(row.actual < row.required ? 'lack' : 'margin') }} {{ fmt(Math.abs(row.actual - row.required)) }}</strong>
            </div>
            <p v-if="currentQuotaMismatch" class="note attention">{{ label('currentQuotaHint') }}</p>
          </section>
          <section v-if="budgets.length" class="block-section">
            <h4>{{ label('budget') }}</h4>
            <div v-for="row in budgets" :key="row.key" class="budget-row">
              <div class="ops-monitor-row">
                <strong>{{ label(row.key) }}</strong>
                <span :class="row.required > row.available ? 'error' : 'good'">{{ label(row.required > row.available ? 'lack' : 'margin') }} {{ fmt(Math.abs(row.required - row.available)) }}</span>
              </div>
              <div class="meter" aria-hidden="true"><span :class="{ insufficient: row.required > row.available }" :style="{ width: `${Math.min(100, row.required / row.available * 100)}%` }" /></div>
              <div class="ops-monitor-row note"><span>{{ label('need') }} {{ fmt(row.required) }}</span><span>{{ label('provided') }} {{ fmt(row.available) }}</span></div>
            </div>
          </section>
          <p v-if="overWriterLimit" class="note attention">{{ label('writerLimitHint') }}</p>
          <p v-if="queueRisk" class="note attention">{{ label('queueRisk') }}</p>
          <template v-if="plan">
            <section class="block-section">
              <h4>{{ label(manual ? 'fixedAllocation' : 'allocation') }}</h4>
              <div class="split" aria-hidden="true"><span :style="{ flexGrow: plan.ordinary_slots_per_replica }" /><span :style="{ flexGrow: plan.burst_slots_per_replica }" /></div>
              <div class="ops-monitor-row"><span>{{ label('ordinary') }} <b>{{ fmt(plan.ordinary_slots_per_replica) }}</b></span><span>{{ label('burst') }} <b>{{ fmt(plan.burst_slots_per_replica) }}</b></span></div>
            </section>
            <section class="block-section">
              <h4>{{ label('failure') }}</h4>
              <p class="note">{{ t('admin.ops.planner.afterMargin', { percent: form.headroom_pct }) }}</p>
              <dl class="result-list">
                <div><dt>{{ label('ordinary') }}</dt><dd>{{ fmt(plan.ordinary_slots_after_loss) }}</dd></div>
                <div><dt>{{ label('hotLimit') }}</dt><dd>{{ fmt(plan.single_hot_user_slots_after_loss) }}</dd></div>
                <div><dt>{{ label('handoff') }}</dt><dd>{{ fmt(plan.single_hot_user_handoff_ceiling_after_loss) }}</dd></div>
              </dl>
              <p v-if="plan.single_hot_user_handoff_ceiling_after_loss < Number(form.hot)" class="note attention">{{ label('handoffHint') }}</p>
            </section>
            <details class="block-section" open>
              <summary>{{ label('compare') }}</summary>
              <table>
                <thead><tr><th scope="col">{{ label('item') }}</th><th scope="col">{{ label('actual') }}</th><th scope="col">{{ label('proposed') }}</th></tr></thead>
                <tbody><tr v-for="row in comparison" :key="row.key"><th scope="row">{{ label(row.key) }}</th><td>{{ fmt(row.actual) }}</td><td>{{ fmt(row.proposed) }}</td></tr></tbody>
              </table>
            </details>
          </template>
          <p v-if="result.issues.length || overWriterLimit || queueRisk" class="note message">{{ label('blocked') }}</p>
          <p v-else-if="!draft" class="note message">{{ label('simulation') }}</p>
          <details v-else class="block-section">
            <summary>{{ label('output') }}</summary>
            <p class="note">{{ label('envHint') }}</p>
            <p v-if="quotaUnknown" class="note attention">{{ label('unknownQuota') }}</p>
            <p v-if="current && (Number(form.body_mib) < current.body_mib || plan && plan.dispatch_wait_ms < current.dispatch_wait_ms)" class="note attention">{{ label('reduceHint') }}</p>
            <p v-if="current?.burst && !plan?.burst_slots_per_replica" class="note attention">{{ label('disableBurst') }}</p>
            <p v-if="current?.ordinary_user !== form.ordinary_user" class="note attention">{{ label('thresholdHint') }}</p>
            <pre>{{ draft }}</pre>
            <button class="btn btn-secondary btn-sm" type="button" data-testid="copy-plan" @click="copyToClipboard(draft)"><Icon name="copy" size="sm" aria-hidden="true" />{{ label('copy') }}</button>
          </details>
          <details class="block-section">
            <summary>{{ label('command') }}</summary>
            <pre>{{ command }}</pre>
            <button class="btn btn-secondary btn-sm" type="button" @click="copyToClipboard(command)"><Icon name="copy" size="sm" aria-hidden="true" />{{ label('copyCommand') }}</button>
          </details>
        </template>
      </section>
    </div>
  </section>
</template>
<style scoped>
.capacity-plan {
  display: grid;
  gap: 18px;
  color: var(--color-text-primary);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  container-type: inline-size;
}
.capacity-plan > *, .workspace > *, fieldset, label, .readings > div { min-width: 0; }
.surface, .snapshot {
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: 16px;
  box-shadow: var(--shadow-xs);
}
.surface { padding: 20px; }
.assessment, .field-grid input { scroll-margin-top: 96px; }
.readings, .workspace, .field-grid { display: grid; gap: 16px; }
.readings { grid-template-columns: repeat(4, minmax(0, 1fr)); padding: 16px 20px; }
.readings dt, .samples, .snapshot-foot { display: flex; align-items: center; gap: 8px; }
.readings dt, .note, .snapshot-foot, thead { color: var(--color-text-secondary); font-size: 13px; line-height: 1.55; }
.readings dd { margin-top: 5px; font-size: 19px; font-weight: 650; line-height: 1.35; }
.snapshot-foot { padding: 9px 20px; justify-content: space-between; flex-wrap: wrap; border-top: 1px solid var(--color-border-subtle); }
.workspace { grid-template-columns: minmax(0, 1fr) minmax(0, 1.07fr); align-items: start; }
.text-action { color: var(--color-primary); font-weight: 600; min-height: 36px; }
.text-action:disabled { color: var(--color-text-muted); cursor: not-allowed; }
.scenario-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 10px; }
.samples { flex-wrap: wrap; }
.samples [aria-pressed='true'] { background: var(--color-primary-soft); border-color: var(--color-primary-border); color: var(--color-primary-hover); }
fieldset, .block-section { margin-top: 18px; }
legend, h4, summary { font-weight: 650; }
legend { margin-bottom: 10px; }
.field-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.field-grid label { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--color-text-secondary); }
.field-grid label span { flex: 1; }
.field-grid .wide { grid-column: 1 / -1; }
.field-grid input { min-width: 0; height: 38px; padding: 6px 11px; }
.field-grid [aria-invalid='true'] { border-color: var(--color-danger); }
.field-grid small { font-size: 12px; }
fieldset .note, .scenario-note, h4 + .note, .block-section + .note, .result-list + .note { margin-top: 8px; }
.partition { margin: 0 0 12px; }
.dispatch-readings { display: grid; gap: 12px 16px; grid-template-columns: repeat(4, minmax(0, 1fr)); padding: 12px 20px; border-top: 1px solid var(--color-border-subtle); }
.dispatch-readings dt { color: var(--color-text-secondary); font-size: 13px; }
.dispatch-readings dd { font-weight: 600; margin-top: 3px; }
.samples .btn:focus-visible, .text-action:focus-visible, summary:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
fieldset + fieldset { border-top: 1px solid var(--color-border-subtle); }
fieldset + fieldset legend { padding-right: 10px; }
.assessment p.attention { margin-top: 10px; }
.sizing { margin-top: 12px; }
.submit { width: 100%; margin-top: 18px; }
.summary { grid-template-columns: repeat(3, minmax(0, 1fr)); padding: 15px 0; gap: 8px; }
.summary dd { font-size: 18px; }
.message { padding: 14px; margin-top: 4px; border-radius: 10px; background: var(--color-surface-soft); }
.error { color: var(--color-danger); }
.good { color: var(--color-success); }
.attention, [data-state='short'], [data-state='review'] { color: var(--color-warning); background: var(--color-warning-soft); border-color: var(--color-warning-border); }
p.attention { padding: 10px 12px; border-radius: 8px; }
.block-section { border-top: 1px solid var(--color-border); padding-top: 15px; }
.summary + .block-section { margin-top: 0; }
.budget-row, .split, table, .result-list, details .note { margin-top: 10px; }
.budget-row strong { font-size: 13px; font-weight: 500; }
.meter, .split { display: flex; height: 7px; overflow: hidden; border-radius: 10px; background: var(--color-surface-soft); margin-bottom: 6px; }
.meter { margin-top: 6px; }
.meter span, .split span:first-child { background: var(--color-primary); }
.meter span.insufficient { background: var(--color-warning); }
.split { height: 10px; gap: 2px; }
.split span:nth-child(2) { background: var(--color-accent); }
.result-list > div { display: flex; justify-content: space-between; gap: 10px; margin: 7px 0; }
.result-list dt, tbody th { color: var(--color-text-secondary); }
.result-list dd, tbody td { font-weight: 600; }
table { width: 100%; table-layout: fixed; }
th, td { font-weight: 500; text-align: right; padding: 10px 4px; }
tr th:first-child { width: 44%; text-align: left; }
thead { background: var(--color-surface-soft); }
tbody tr { border-bottom: 1px solid var(--color-border-subtle); }
tbody tr:last-child { border-bottom: 0; }
summary { cursor: pointer; padding: 4px 0; }
pre { margin: 12px 0; white-space: pre-wrap; word-break: break-all; background: var(--color-surface-soft); padding: 12px; font-size: 12px; line-height: 1.7; border-radius: 9px; }
@container (max-width: 830px) {
  .workspace { grid-template-columns: minmax(0, 1fr); }
  .dispatch-readings, .readings:not(.summary) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 510px) {
  .surface, .dispatch-readings, .readings:not(.summary) { padding: 16px; }
  .snapshot-foot { padding: 10px 16px; }
  .readings dd { font-size: 16px; }
  .readings dt { font-size: 12px; }
  .readings dt svg { display: none; }
  .btn, .text-action, summary, .field-grid input { min-height: 42px; }
  .field-grid input { font-size: 16px; }
  th, td { font-size: 13px; }
}
@container (max-width: 300px) {
  .field-grid, .dispatch-readings, .readings:not(.summary), .summary { grid-template-columns: minmax(0,1fr); }
}
</style>
