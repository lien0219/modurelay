<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { capacityPlanAPI, type CapacityPlanContext, type CapacityPlanInput, type CapacityPlanReport } from '@/api/admin/ops'
import './components/ops-monitoring.css'

type Field = keyof CapacityPlanInput
type Draft = Record<Field, number | ''>
type Scenario = 'current' | 'single' | 'long-term'
const groups = [
  { title: 'traffic', fields: ['total', 'hot'] },
  { title: 'rollout', fields: ['replicas', 'loss', 'surge', 'instance', 'ordinary_user', 'site'] },
  { title: 'resources', fields: ['writer_per_replica', 'writer_budget', 'body_mib', 'dispatch_max'] }
] as const
const limits: Record<Field, [number, number]> = {
  total: [3, 2000000], hot: [2, 1999999], replicas: [1, 100000], loss: [0, 99999], surge: [0, 100000],
  instance: [3, 100000], ordinary_user: [1, 50000], site: [2, 2000000], writer_per_replica: [1, 100000],
  writer_budget: [1, 2000000000], body_mib: [1, 2000000], dispatch_max: [0, 100000]
}
const single: CapacityPlanInput = {
  total: 4800, hot: 2200, replicas: 1, loss: 0, surge: 0, instance: 4800, ordinary_user: 1000,
  site: 168000, writer_per_replica: 82, writer_budget: 97, body_mib: 1024, dispatch_max: 0
}
const longTerm: CapacityPlanInput = {
  ...single, total: 400000, hot: 60000, replicas: 100, loss: 1, surge: 2, ordinary_user: 512
}
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const label = (key: string) => t(`admin.ops.planner.${key}`)
const fmt = (v?: number | null) => v == null ? '—' : v.toLocaleString(locale.value)
const current = ref<CapacityPlanContext>()
const loading = ref(true)
const loadError = ref(false)
const scenario = ref<Scenario>('current')
const form = ref<Draft>({
  total: '', hot: '', replicas: '', loss: 0, surge: 0, instance: '', ordinary_user: '',
  site: '', writer_per_replica: '', writer_budget: '', body_mib: '', dispatch_max: 0
})
const checked = ref(false)
const pending = ref(false)
const calcError = ref(false)
const changed = ref(false)
const result = ref<CapacityPlanReport>()
let snapshotRequest: AbortController | undefined
let planRequest: AbortController | undefined

function loadScenario(name: Scenario) {
  const c = current.value
  if (name === 'current') {
    if (!c) return
    const replicas = c.replicas
    const target = replicas && c.burst_user > 0 ? c.burst_user * replicas : ''
    form.value = {
      total: target && replicas && c.instance > c.burst ? (c.instance - c.burst) * replicas + target : '',
      hot: target, replicas: c.replicas ?? '', loss: 0, surge: 0, instance: c.instance || '',
      ordinary_user: c.ordinary_user || '', site: c.site || '', writer_per_replica: c.writer_per_replica ?? '',
      writer_budget: '', body_mib: c.body_mib || '', dispatch_max: c.dispatch_max
    }
  } else {
    form.value = { ...(name === 'single' ? single : longTerm) }
  }
  scenario.value = name
  checked.value = false
  changed.value = false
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
  for (const k of Object.keys(limits) as Field[]) {
    const [min, max] = limits[k]
    const n = d[k]
    if (n === '') out[k] = label('required')
    else if (!Number.isSafeInteger(n) || n < min || n > max) out[k] = t('admin.ops.planner.range', { min: fmt(min), max: fmt(max) })
  }
  if (!out.total && !out.hot && d.hot >= d.total) out.hot = label('hotError')
  if (!out.loss && !out.replicas && d.loss >= d.replicas) out.loss = label('lossError')
  if (!out.ordinary_user && ((!out.hot && d.ordinary_user >= d.hot) || (!out.instance && Number(d.ordinary_user) * 2 > Number(d.instance)))) {
    out.ordinary_user = label('ordinaryError')
  }
  return out
})

function invalidatePlan() {
  if (result.value || pending.value) changed.value = true
  planRequest?.abort()
  pending.value = false
  result.value = undefined
  calcError.value = false
}
watch(form, invalidatePlan, { deep: true, flush: 'sync' })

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
  checked.value = true
  const first = Object.keys(errors.value)[0]
  if (first) {
    inputs.value?.querySelector<HTMLInputElement>(`#plan-${first}`)?.focus()
    return
  }
  const request = new AbortController()
  planRequest = request
  pending.value = true
  calcError.value = false
  changed.value = false
  result.value = undefined
  try {
    const data = await capacityPlanAPI.calculate({ ...form.value } as CapacityPlanInput, request.signal)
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
const comparison = computed(() => {
  const c = current.value
  const p = plan.value
  if (!p) return []
  return [
    { key: 'site', actual: c?.site || null, proposed: Number(form.value.site) },
    { key: 'instance', actual: c?.instance || null, proposed: Number(form.value.instance) },
    { key: 'ordinary_user', actual: c?.ordinary_user || null, proposed: Number(form.value.ordinary_user) },
    { key: 'writer_per_replica', actual: c?.writer_per_replica, proposed: Number(form.value.writer_per_replica) },
    { key: 'ordinary', actual: c?.instance ? c.instance - c.burst : null, proposed: p.ordinary_slots_per_replica },
    { key: 'burst', actual: c?.burst, proposed: p.burst_slots_per_replica },
    { key: 'burstUser', actual: c?.burst_user, proposed: p.burst_slots_per_replica },
    { key: 'journal', actual: c?.journal, proposed: p.minimum_journal_max_in_flight_per_replica },
    { key: 'userJournal', actual: c?.user_journal, proposed: p.minimum_journal_max_in_flight_per_user }
  ]
})
const command = computed(() => 'go run ./cmd/admission-plan ' + Object.entries(form.value)
  .map(([key, value]) => `-${key.replace(/_/g, '-')} ${value}`).join(' '))
const draft = computed(() => {
  const p = plan.value
  const c = current.value
  if (!p || result.value?.issues.length !== 0 || !c?.elastic) return ''
  const d = form.value
  const perUser = Math.max(c.user_journal, p.minimum_journal_max_in_flight_per_user)
  return [
    `GATEWAY_ADMISSION_SITE_REGULAR_LIMIT=${d.site}`,
    `GATEWAY_ADMISSION_INSTANCE_REGULAR_LIMIT=${d.instance}`,
    `GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT=${d.ordinary_user}`,
    `GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT=${p.burst_slots_per_replica}`,
    `GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT=${p.burst_slots_per_replica}`,
    `GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING=${d.dispatch_max}`,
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
const outcome = computed(() => !result.value ? 'pending' : result.value.issues.length ? 'short' : 'ready')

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
        <div class="samples">
          <button v-for="key in (['single', 'long-term'] as const)" :key="key" type="button" class="btn btn-secondary btn-sm" :disabled="loading && !current" :data-testid="key" :aria-pressed="scenario === key" @click="loadScenario(key)">{{ label(key === 'single' ? 'single' : 'longTerm') }}</button>
        </div>
        <p v-if="scenario !== 'current'" class="note">{{ label('example') }}</p>
        <p v-else-if="current" class="note">{{ label(current.replicas && current.burst_user ? 'currentHint' : 'settings') }}</p>
        <fieldset v-for="group in groups" :key="group.title" :disabled="loading && !current">
          <legend>{{ label(group.title) }}</legend>
          <div class="field-grid">
            <label v-for="key in group.fields" :key="key" :for="`plan-${key}`">
              <span>{{ label(key) }}</span>
              <input :id="`plan-${key}`" v-model.number="form[key]" class="input" type="number" inputmode="numeric" required step="1"
                :min="limits[key][0]" :max="limits[key][1]" :placeholder="label('required')" :aria-invalid="checked && !!errors[key]"
                :aria-describedby="checked && errors[key] ? `error-${key}` : undefined" />
              <small v-if="checked && errors[key]" :id="`error-${key}`" class="error">{{ errors[key] }}</small>
            </label>
          </div>
        </fieldset>
        <p class="note">{{ label('writerHint') }}</p>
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
        <p v-else-if="!result" class="message note" role="status">{{ label(pending ? 'calculating' : changed ? 'noChange' : 'empty') }}</p>
        <template v-else>
          <p v-if="failure" class="message attention" role="alert">{{ label(failure) }}</p>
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
          <p v-if="current?.postgresql && Number(form.writer_budget) > current.postgresql.limit" class="note attention">{{ label('writerLimitHint') }}</p>
          <template v-if="plan">
            <section class="block-section">
              <h4>{{ label('allocation') }}</h4>
              <div class="split" aria-hidden="true"><span :style="{ flexGrow: plan.ordinary_slots_per_replica }" /><span :style="{ flexGrow: plan.burst_slots_per_replica }" /></div>
              <div class="ops-monitor-row"><span>{{ label('ordinary') }} <b>{{ fmt(plan.ordinary_slots_per_replica) }}</b></span><span>{{ label('burst') }} <b>{{ fmt(plan.burst_slots_per_replica) }}</b></span></div>
            </section>
            <section class="block-section">
              <h4>{{ label('failure') }}</h4>
              <dl class="result-list">
                <div><dt>{{ label('ordinary') }}</dt><dd>{{ fmt(plan.ordinary_slots_after_loss) }}</dd></div>
                <div><dt>{{ label('hotLimit') }}</dt><dd>{{ fmt(plan.single_hot_user_slots_after_loss) }}</dd></div>
                <div><dt>{{ label('handoff') }}</dt><dd>{{ fmt(plan.single_hot_user_handoff_ceiling_after_loss) }}</dd></div>
              </dl>
              <p v-if="plan.single_hot_user_handoff_ceiling_after_loss < Number(form.hot)" class="note attention">{{ label('handoffHint') }}</p>
            </section>
            <section class="block-section">
              <h4>{{ label('compare') }}</h4>
              <table>
                <thead><tr><th scope="col">{{ label('item') }}</th><th scope="col">{{ label('actual') }}</th><th scope="col">{{ label('proposed') }}</th></tr></thead>
                <tbody><tr v-for="row in comparison" :key="row.key"><th scope="row">{{ label(row.key) }}</th><td>{{ fmt(row.actual) }}</td><td>{{ fmt(row.proposed) }}</td></tr></tbody>
              </table>
            </section>
          </template>
          <p v-if="result.issues.length" class="note message">{{ label('blocked') }}</p>
          <p v-else-if="!draft" class="note message">{{ label('simulation') }}</p>
          <details v-else class="block-section">
            <summary>{{ label('output') }}</summary>
            <p class="note">{{ label('envHint') }}</p>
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
.samples { margin: 10px 0; flex-wrap: wrap; }
.samples [aria-pressed='true'] { background: var(--color-primary-soft); border-color: var(--color-primary-border); color: var(--color-primary-hover); }
fieldset, .block-section { margin-top: 18px; }
legend, h4, summary { font-weight: 650; }
legend { margin-bottom: 10px; }
.field-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.field-grid label { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--color-text-secondary); }
.field-grid label span { flex: 1; }
.field-grid input { min-width: 0; height: 38px; padding: 6px 11px; }
.field-grid [aria-invalid='true'] { border-color: var(--color-danger); }
.field-grid small { font-size: 12px; }
form > fieldset + .note { margin-top: 10px; }
.submit { width: 100%; margin-top: 18px; }
.summary { grid-template-columns: repeat(3, minmax(0, 1fr)); padding: 15px 0; gap: 8px; }
.summary dd { font-size: 18px; }
.message { padding: 14px; margin-top: 4px; border-radius: 10px; background: var(--color-surface-soft); }
.error { color: var(--color-danger); }
.good { color: var(--color-success); }
.attention, [data-state='short'] { color: var(--color-warning); background: var(--color-warning-soft); border-color: var(--color-warning-border); }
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
  .readings:not(.summary) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 510px) {
  .surface, .readings:not(.summary) { padding: 16px; }
  .snapshot-foot { padding: 10px 16px; }
  .readings dd { font-size: 16px; }
  .readings dt { font-size: 12px; }
  .readings dt svg { display: none; }
  .btn, .text-action, summary, .field-grid input { min-height: 42px; }
  .field-grid input { font-size: 16px; }
  th, td { font-size: 13px; }
}
@container (max-width: 300px) {
  .field-grid, .readings:not(.summary), .summary { grid-template-columns: minmax(0,1fr); }
}
</style>
