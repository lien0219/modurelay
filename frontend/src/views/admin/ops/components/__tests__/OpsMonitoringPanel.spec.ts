import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import { Line } from 'vue-chartjs'
import { ref } from 'vue'
import Select from '@/components/common/Select.vue'
import OpsMonitoringPanel from '../OpsMonitoringPanel.vue'
import type { OpsMonitoringCapabilities, OpsMonitoringResources, OpsMonitoringResult } from '@/api/admin/ops'

const { getCapabilities, getResources, query, replace, routeQuery } = vi.hoisted(() => ({
  getCapabilities: vi.fn(), getResources: vi.fn(), query: vi.fn(), replace: vi.fn().mockResolvedValue(undefined), routeQuery: {} as Record<string, string>
}))
const language = ref('en')
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, te: () => false, locale: language }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: routeQuery }), useRouter: () => ({ replace }) }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getMonitoringCapabilities: getCapabilities, getMonitoringResources: getResources, queryMonitoring: query } }))
vi.mock('@/utils/chartColors', async () => {
  const { ref } = await import('vue')
  return { useChartThemeColors: () => ref({ primary: 'indigo', secondary: 'cyan', neutral: 'gray', warning: 'orange', text: 'black', grid: 'gray', surface: 'white' }), getChartSeriesStyle: () => ({ borderDash: [] }) }
})
enableAutoUnmount(afterEach)
const capability: OpsMonitoringCapabilities = {
  mode: 'standalone', prometheus_configured: true, kubernetes: false, history: true,
  metrics: [{ id: 'qps', unit: 'requests/s', kubernetes_only: false }, { id: 'pod_cpu_cores', unit: 'cores', kubernetes_only: true }]
}
const result: OpsMonitoringResult = {
  metric: 'qps', state: 'Available', unit: 'requests/s', step_seconds: 60,
  series: [{ labels: { service: 'relay' }, points: [{ timestamp: '2026-10-22T00:00:00Z', value: 10 }, { timestamp: '2026-10-22T00:01:00Z', value: null }, { timestamp: '2026-10-22T00:02:00Z', value: 0 }] }]
}
function mountPanel(props: { refreshToken?: number } = {}) {
  return shallowMount(OpsMonitoringPanel, {
    props,
    global: { stubs: { Select: {
      props: ['modelValue', 'options', 'disabled'],
      emits: ['update:modelValue', 'change'],
      template: `<select :value="modelValue" :disabled="disabled" @change="$emit('update:modelValue', $event.target.value); $emit('change', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>`
    } } }
  })
}
beforeEach(() => {
  language.value = 'en'
  vi.clearAllMocks()
  Object.keys(routeQuery).forEach(key => delete routeQuery[key])
  getCapabilities.mockResolvedValue(capability)
    getResources.mockResolvedValue({ state: 'Available', scope: {}, pods: [] })
  query.mockResolvedValue(result)
})

describe('cluster monitoring source and data semantics', () => {
  it('updates date labels and rebuilds chart tick formatting when the language changes without fetching again', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    const line = wrapper.findComponent(Line)
    const originalOptions = line.props('options')!
    const timestamp = result.series[0].points[0].timestamp
    expect(line.props('data').labels?.[0]).toBe(new Date(timestamp).toLocaleString('en'))
    const requestsBefore = query.mock.calls.length

    language.value = 'zh'
    await flushPromises()

    const options = line.props('options')!
    expect(options).not.toBe(originalOptions)
    expect(line.props('data').labels?.[0]).toBe(new Date(timestamp).toLocaleString('zh'))
    const tick = options.scales!.x!.ticks!.callback!
    expect(tick.call({} as never, 0, 0, [])).toBe(new Date(timestamp).toLocaleString('zh', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }))
    expect(query).toHaveBeenCalledTimes(requestsBefore)
  })
  it('offers an actual Pod selector instead of manual namespace and resource inputs in Kubernetes mode', async () => {
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.findComponent(Select).exists()).toBe(true)
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="monitor-filter-namespace"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-cluster"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-service"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-deployment"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-uid"]').exists()).toBe(false)
  })
  it('discovers Pods without a pod_info query and queries the selected Pod in the fixed deployment scope', async () => {
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true, resource_scope: { cluster: 'west', namespace: 'prod' } })
    getResources.mockResolvedValue({ state: 'Available', scope: { cluster: 'west', namespace: 'prod' }, pods: [{ cluster: 'west', namespace: 'prod', pod: 'relay-2', uid: 'uid-2' }] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(getResources).toHaveBeenCalledOnce()
    expect(query.mock.calls.every(([params]) => params.metric !== 'pod_info')).toBe(true)
    expect(query.mock.calls[0][0]).toMatchObject({ cluster: 'west', namespace: 'prod' })
    expect(wrapper.get('[data-testid="monitor-resource-scope"]').text()).toContain('prod')
    await wrapper.get('[data-testid="monitor-filter-pod"]').setValue('relay-2')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ cluster: 'west', namespace: 'prod', pod: 'relay-2', uid: 'uid-2' })
    expect(replace).toHaveBeenLastCalledWith({ query: expect.objectContaining({ mon_pod: 'relay-2', mon_uid: 'uid-2' }) })
    await wrapper.get('[data-testid="monitor-filter-pod"]').setValue('')
    await flushPromises()
    expect(query.mock.lastCall![0]).not.toHaveProperty('uid')
    expect(query.mock.lastCall![0]).not.toHaveProperty('pod')
  })
  it('preserves a shared historical Pod UID when discovery finds a replacement with the same name', async () => {
    Object.assign(routeQuery, { mon_pod: 'relay-2', mon_uid: 'old-uid', mon_namespace: 'prod' })
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true })
    getResources.mockResolvedValue({ state: 'Available', scope: { namespace: 'prod' }, pods: [{ namespace: 'prod', pod: 'relay-2', uid: 'new-uid' }] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.calls[0][0]).toMatchObject({ pod: 'relay-2', uid: 'old-uid' })
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').text()).toContain('admin.ops.monitoring.retainedPod')
    getResources.mockRejectedValueOnce(new Error('forbidden'))
    await wrapper.get('button[type="button"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.ops.monitoring.podDiscoveryFailed')
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').element).toHaveProperty('value', 'relay-2')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ pod: 'relay-2', uid: 'old-uid', namespace: 'prod' })
  })
  it('reports empty discovery and missing resource metrics with actionable text without fabricating zeroes', async () => {
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true })
    query.mockResolvedValue({ metric: 'pod_cpu_cores', unit: 'cores', state: 'Unknown', reason: 'kubernetes_metrics_unavailable', series: [] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('admin.ops.monitoring.noPods')
    expect(wrapper.get('[data-testid="monitor-kubernetes-metrics-hint"]').text()).toBe('admin.ops.monitoring.kubernetesMetricsUnavailable')
    expect(wrapper.findComponent(Line).exists()).toBe(false)
  })
  it('keeps fixed scope within supported dimensions and restores it after switching back to Pod metrics', async () => {
    const scope = { cluster: 'west', namespace: 'prod', service: 'modurelay-metrics', deployment: 'relay' }
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true, resource_scope: scope, metrics: [...capability.metrics, { id: 'db_instance_connections', unit: 'count', kubernetes_only: false }] })
    getResources.mockResolvedValue({ state: 'Available', scope, pods: [] })
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="monitor-metric"]').setValue('db_instance_connections')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ cluster: 'west' })
    for (const key of ['namespace', 'service', 'deployment', 'pod', 'uid']) expect(query.mock.lastCall![0]).not.toHaveProperty(key)
    await wrapper.get('[data-testid="monitor-metric"]').setValue('pod_cpu_cores')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject(scope)
  })
  it('ignores a stale discovery response after a newer refresh and preserves the selected scope', async () => {
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true })
    const wrapper = mountPanel({ refreshToken: 0 })
    await flushPromises()
    let resolveOld!: (value: OpsMonitoringResources) => void
    getResources.mockImplementationOnce(() => new Promise<OpsMonitoringResources>(resolve => { resolveOld = resolve }))
    await wrapper.get('button[type="button"]').trigger('click')
    getResources.mockResolvedValueOnce({ state: 'Available', scope: {}, pods: [{ pod: 'new-pod' }] })
    await wrapper.setProps({ refreshToken: 1 })
    await flushPromises()
    resolveOld({ state: 'Available', scope: {}, pods: [{ pod: 'stale-pod' }] })
    await flushPromises()
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').text()).toContain('new-pod')
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').text()).not.toContain('stale-pod')
  })
  it('does not mount billing reconciliation in the operations overview', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.findComponent({ name: 'OpsBillingHealth' }).exists()).toBe(false)
  })
  it('does not apply the application metrics Service to an external Ingress query', async () => {
    const scope = { cluster: 'west', namespace: 'prod', service: 'modurelay-metrics' }
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true, resource_scope: scope, sources: ['app', 'ingress', 'external_ingress'], external_ingress_adapter: 'nginx' })
    getResources.mockResolvedValue({ state: 'Available', scope, pods: [] })
    let wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ service: 'modurelay-metrics' })
    expect(replace.mock.lastCall![0].query).not.toHaveProperty('mon_service')
    Object.assign(routeQuery, replace.mock.lastCall![0].query)
    wrapper.unmount()
    wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="monitor-source"]').setValue('external_ingress')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ source: 'external_ingress', cluster: 'west', namespace: 'prod' })
    expect(query.mock.lastCall![0]).not.toHaveProperty('service')
    await wrapper.get('[data-testid="monitor-source"]').setValue('app')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ service: 'modurelay-metrics' })
  })
  it.each([
    { mon_cluster: 'old-cluster', mon_namespace: '' },
    { mon_cluster: 'west', mon_namespace: 'old-prod' }
  ])('keeps a historical scope separate from current defaults and allows returning to the deployment: %j', async (historical) => {
    Object.assign(routeQuery, historical, { mon_pod: 'relay-2', mon_uid: 'old-uid' })
    const scope = { cluster: 'west', namespace: 'prod', service: 'modurelay-metrics' }
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true, resource_scope: { cluster: 'west', namespace: 'prod' } })
    getResources.mockResolvedValue({ state: 'Available', scope, pods: [{ ...scope, pod: 'relay-3', uid: 'uid-3' }] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ cluster: historical.mon_cluster, pod: 'relay-2', uid: 'old-uid' })
    expect(query.mock.lastCall![0]).not.toHaveProperty('service')
    expect(query.mock.lastCall![0].namespace).toBe(historical.mon_namespace || undefined)
    await wrapper.get('[data-testid="monitor-current-scope"]').trigger('click')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject(scope)
    expect(query.mock.lastCall![0]).not.toHaveProperty('pod')
    expect(query.mock.lastCall![0]).not.toHaveProperty('uid')
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').text()).toContain('relay-3')
  })
  it('does not require application scrape membership for a discovered Pod resource query', async () => {
    Object.assign(routeQuery, { mon_metric: 'pod_cpu_cores' })
    const scope = { cluster: 'west', namespace: 'prod', service: 'modurelay-metrics' }
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true, resource_scope: scope })
    getResources.mockResolvedValue({ state: 'Available', scope, pods: [{ ...scope, pod: 'relay-2', uid: 'uid-2' }] })
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="monitor-filter-pod"]').setValue('relay-2')
    await flushPromises()
    expect(query.mock.lastCall![0]).toMatchObject({ metric: 'pod_cpu_cores', cluster: 'west', namespace: 'prod', pod: 'relay-2', uid: 'uid-2' })
    expect(query.mock.lastCall![0]).not.toHaveProperty('service')
    expect(replace.mock.lastCall![0].query).not.toHaveProperty('mon_service')
  })
  it('keeps missing samples as null, legal zero as zero, and hides Kubernetes filters in standalone mode', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    const chart = wrapper.findComponent(Line)
    expect(chart.props('data').datasets[0].data).toEqual([10, null, 0])
    expect(chart.props('data').datasets[0].spanGaps).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-pod"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('admin.ops.monitoring.standaloneHint')
    expect(wrapper.text()).toContain('admin.ops.monitoring.latestValues')
  })
  it('clears earlier results and shows Unknown on a source failure', async () => {
    const wrapper = mountPanel()
    await flushPromises()
    query.mockRejectedValueOnce(new Error('source unavailable'))
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.findComponent(Line).exists()).toBe(false)
    expect(wrapper.find('[role="alert"]').text()).toContain('admin.ops.monitoring.queryFailed')
    expect(wrapper.find('[role="status"]').text()).toContain('admin.ops.monitoring.states.Unknown')
  })
  it('shows insufficient data without fabricating a chart', async () => {
    query.mockResolvedValue({ ...result, state: 'InsufficientData', series: [] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.find('[role="status"]').text()).toContain('admin.ops.monitoring.states.InsufficientData')
    expect(wrapper.findComponent(Line).exists()).toBe(false)
  })
  it('round trips shared filters and time range without changing existing Ops query keys', async () => {
    Object.assign(routeQuery, { platform: 'openai', mon_cluster: 'west', mon_namespace: 'prod', mon_pod: 'relay-2', mon_range: '7d', mon_source: 'ingress' })
    getCapabilities.mockResolvedValue({ ...capability, mode: 'kubernetes', kubernetes: true })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query).toHaveBeenCalledWith(expect.objectContaining({ cluster: 'west', namespace: 'prod', pod: 'relay-2', source: 'ingress' }), expect.anything())
    const params = query.mock.calls[0][0]
    expect(new Date(params.end).getTime() - new Date(params.start).getTime()).toBe(7 * 86400_000)
    expect(replace).toHaveBeenCalledWith({ query: expect.objectContaining({ platform: 'openai', mon_namespace: 'prod', mon_range: '7d' }) })
    expect(wrapper.get('[data-testid="monitor-filter-pod"]').element).toHaveProperty('value', 'relay-2')
  })
  it('renders long sample tables only on demand and in bounded pages', async () => {
    query.mockResolvedValue({ ...result, series: [{ labels: {}, points: Array.from({ length: 401 }, (_, index) => ({ timestamp: new Date(Date.UTC(2026, 9, 22, 0, index)).toISOString(), value: index })) }] })
    const wrapper = mountPanel()
    await flushPromises()
    const details = wrapper.get('details')
    expect(details.find('table').exists()).toBe(false)
    ;(details.element as HTMLDetailsElement).open = true
    await details.trigger('toggle')
    expect(details.findAll('tbody tr')).toHaveLength(200)
    const next = details.findAll('button').find(button => button.text() === 'admin.ops.monitoring.nextSamples')!
    await next.trigger('click')
    expect(details.findAll('tbody tr')).toHaveLength(200)
    await next.trigger('click')
    expect(details.findAll('tbody tr')).toHaveLength(1)
    expect(details.find('tbody').text()).toContain('400')
  })
  it('links different metric units using the same time scope and preserves gaps at the cursor', async () => {
    Object.assign(routeQuery, { mon_secondary: 'http_p95_ms' })
    getCapabilities.mockResolvedValue({ ...capability, metrics: [...capability.metrics, { id: 'http_p95_ms', unit: 'ms', kubernetes_only: false }] })
    query.mockImplementation(async params => params.metric === 'http_p95_ms' ? { ...result, metric: 'http_p95_ms', unit: 'ms', series: [{ labels: { service: 'relay' }, points: result.series[0].points.map((point, index) => ({ ...point, value: (index + 1) * 100 })) }] } : result)
    const wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.calls[1][0]).toMatchObject({ start: query.mock.calls[0][0].start, end: query.mock.calls[0][0].end, window: '5m' })
    const charts = wrapper.findAllComponents(Line)
    expect(charts).toHaveLength(2)
    expect(charts[0].props('data').labels).toEqual(charts[1].props('data').labels)
    expect(charts[0].props('options').scales.y.title.text).toBe('requests/s')
    expect(charts[1].props('options').scales.y.title.text).toBe('ms')
    await wrapper.get('[data-testid="monitor-cursor"]').setValue('1')
    expect(wrapper.text()).toContain('admin.ops.monitoring.states.Unknown requests/s')
    expect(wrapper.text()).toContain('200 ms')
  })
  it('ignores an in-flight result after the query scope changes', async () => {
    let resolveQuery!: (value: OpsMonitoringResult) => void
    query.mockImplementationOnce(() => new Promise<OpsMonitoringResult>(resolve => { resolveQuery = resolve }))
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('[data-testid="monitor-range"]').setValue('7d')
    resolveQuery(result)
    await flushPromises()
    expect(wrapper.findComponent(Line).exists()).toBe(false)
  })
  it('converts memory bytes to MiB consistently without filling data gaps', async () => {
    query.mockResolvedValue({ ...result, unit: 'bytes', series: [{ labels: {}, points: [{ timestamp: '2026-10-22T00:00:00Z', value: 1048576 }, { timestamp: '2026-10-22T00:01:00Z', value: null }] }] })
    const wrapper = mountPanel()
    await flushPromises()
    expect(wrapper.findComponent(Line).props('data').datasets[0].data).toEqual([1, null])
    expect(wrapper.get('[role="status"]').text()).toContain('MiB')
  })
  it('rejects invalid custom ranges before querying the source', async () => {
    Object.assign(routeQuery, { mon_range: 'custom', mon_start: '2026-10-22T02:00', mon_end: '2026-10-22T01:00' })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.ops.monitoring.invalidRange')
  })
  it('opens a shared absolute window in local controls and preserves its UTC instants', async () => {
    Object.assign(routeQuery, { mon_range: 'custom', mon_start: '2026-10-22T02:00:00.000Z', mon_end: '2026-10-22T03:00:00.000Z' })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query).toHaveBeenCalledWith(expect.objectContaining({ start: routeQuery.mon_start, end: routeQuery.mon_end }), expect.anything())
    const controls = wrapper.findAll('input[type="datetime-local"]')
    expect(new Date((controls[0].element as HTMLInputElement).value).toISOString()).toBe(routeQuery.mon_start)
    expect(replace).toHaveBeenCalledWith({ query: expect.objectContaining({ mon_start: routeQuery.mon_start, mon_end: routeQuery.mon_end }) })
  })
  it('shares edited local wall times as absolute UTC instants', async () => {
    Object.assign(routeQuery, { mon_range: 'custom', mon_start: '2026-10-22T10:00', mon_end: '2026-10-22T11:00' })
    mountPanel()
    await flushPromises()
    const params = query.mock.calls[0][0]
    expect(params.start).toBe(new Date('2026-10-22T10:00').toISOString())
    expect(replace).toHaveBeenCalledWith({ query: expect.objectContaining({ mon_start: params.start, mon_end: params.end }) })
    expect(params.start).toMatch(/Z$/)
  })
  it('queries bounded HTTP dimensions and removes status filters when switching to a histogram', async () => {
    getCapabilities.mockResolvedValue({ ...capability, metrics: [...capability.metrics, { id: 'http_p95_ms', unit: 'ms', kubernetes_only: false }] })
    Object.assign(routeQuery, { mon_protocol: 'sse', mon_route: 'gemini', mon_status_code: '502' })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.calls[0][0]).toMatchObject({ protocol: 'sse', route: 'gemini', status_code: '502' })
    await wrapper.get('[data-testid="monitor-metric"]').setValue('http_p95_ms')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const params = query.mock.lastCall![0]
    expect(params).toMatchObject({ protocol: 'sse', route: 'gemini' })
    expect(params).not.toHaveProperty('status_code')
  })
  it('keeps external nginx metrics separate and does not expose unsupported dimensions', async () => {
    getCapabilities.mockResolvedValue({ ...capability, kubernetes: true, mode: 'kubernetes', sources: ['app', 'ingress', 'external_ingress'], external_ingress_adapter: 'nginx' })
    Object.assign(routeQuery, { mon_source: 'external_ingress', mon_status_code: '504', mon_service: 'relay' })
    const wrapper = mountPanel()
    await flushPromises()
    expect(query.mock.calls[0][0]).toMatchObject({ source: 'external_ingress', service: 'relay', status_code: '504' })
    expect(wrapper.find('[data-testid="monitor-filter-pod"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-route"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="monitor-filter-protocol"]').exists()).toBe(false)
  })
  it('preserves rendered chart and avoids redundant route query replacement during refreshToken refresh', async () => {
    const wrapper = shallowMount(OpsMonitoringPanel, { props: { refreshToken: 0 } })
    await flushPromises()
    expect(wrapper.findComponent(Line).exists()).toBe(true)
    replace.mockClear()

    let resolveRefresh!: (value: OpsMonitoringResult) => void
    query.mockImplementationOnce(() => new Promise<OpsMonitoringResult>(resolve => { resolveRefresh = resolve }))
    await wrapper.setProps({ refreshToken: 1 })

    // While the refresh query is in flight, existing chart and latest-values remain mounted (preventing scroll collapse).
    expect(wrapper.findComponent(Line).exists()).toBe(true)
    expect(wrapper.text()).toContain('admin.ops.monitoring.latestValues')

    resolveRefresh(result)
    await flushPromises()
    expect(wrapper.findComponent(Line).exists()).toBe(true)
    expect(replace).not.toHaveBeenCalled()
  })
})
