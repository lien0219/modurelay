import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { enableAutoUnmount, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick } from 'vue'
import type { ChartData } from 'chart.js'
import type { ModelStat, TrendDataPoint } from '@/types'
import UserDashboardCharts from '../UserDashboardCharts.vue'

const { glassInstances } = vi.hoisted(() => ({
  glassInstances: [] as Array<{
    activeIndex: { value: number | null }
    setActiveIndex: Mock<(index: number | null) => void>
  }>,
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

// Exercise this component's data and linked UI without rendering a real canvas.
vi.mock('@/composables/useGlassChart', async () => {
  const { ref } = await import('vue')
  return {
    useGlassChart: () => {
      const activeIndex = ref<number | null>(null)
      const setActiveIndex = vi.fn((index: number | null) => { activeIndex.value = index })
      glassInstances.push({ activeIndex, setActiveIndex })
      return {
        glassPlugins: [{ id: 'glass-chart-test' }],
        activeIndex,
        setActiveIndex,
      }
    },
  }
})

vi.mock('vue-chartjs', async () => {
  const { defineComponent } = await import('vue')
  return {
    Doughnut: defineComponent({
      name: 'Doughnut',
      props: ['data', 'options', 'plugins'],
      template: '<div class="doughnut-stub" />',
    }),
  }
})

vi.mock('@/components/charts/TokenUsageTrend.vue', async () => {
  const { defineComponent } = await import('vue')
  return {
    default: defineComponent({
      name: 'TokenUsageTrend',
      props: ['trendData', 'loading'],
      template: '<div class="trend-stub"><slot v-if="!loading && !trendData.length" name="empty" /></div>',
    }),
  }
})

const DateRangePickerStub = defineComponent({
  name: 'DateRangePicker',
  props: ['startDate', 'endDate'],
  emits: ['update:startDate', 'update:endDate', 'change'],
  template: '<div class="date-range-stub" />',
})

const SelectStub = defineComponent({
  name: 'GranularitySelectStub',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  template: '<div class="granularity-stub" />',
})

enableAutoUnmount(afterEach)
beforeEach(() => { glassInstances.length = 0 })
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

function model(name: string, tokens: number, overrides: Partial<ModelStat> = {}): ModelStat {
  return {
    model: name,
    requests: 1,
    input_tokens: tokens,
    output_tokens: 0,
    cache_creation_tokens: 0,
    cache_read_tokens: 0,
    total_tokens: tokens,
    cost: 0.1,
    actual_cost: 0.05,
    ...overrides,
  }
}

function mountCharts(overrides: Partial<InstanceType<typeof UserDashboardCharts>['$props']> = {}, attachTo?: Element) {
  return mount(UserDashboardCharts, {
    attachTo,
    props: {
      loading: false,
      startDate: '2026-11-01',
      endDate: '2026-11-18',
      granularity: 'day',
      trend: [],
      models: [],
      ...overrides,
    },
    global: {
      stubs: {
        DateRangePicker: DateRangePickerStub,
        Select: SelectStub,
        LoadingSpinner: true,
        Icon: true,
      },
    },
  })
}

function chartData(wrapper: VueWrapper) {
  return wrapper.getComponent({ name: 'Doughnut' }).props('data') as ChartData<'doughnut', number[], string>
}

function groupedModels() {
  return [10, 80, 20, 70, 30, 60, 40, 50].map((tokens, index) => model(`model-${index}`, tokens))
}

describe('UserDashboardCharts', () => {
  it('keeps one nonzero model sector continuous and adds spacing only when a second appears', async () => {
    const wrapper = mountCharts({ models: [model('active', 100), model('zero', 0)] })
    const chart = wrapper.getComponent({ name: 'Doughnut' })
    expect(chartData(wrapper).datasets[0]).toMatchObject({ data: [100, 0], borderWidth: 0, spacing: 0, hoverOffset: 5 })
    expect(chart.props('options').layout).toEqual({ padding: 6 })

    await wrapper.setProps({ models: [model('active', 100), model('second', 50)] })
    expect(chartData(wrapper).datasets[0]).toMatchObject({ data: [100, 50], borderWidth: 0, spacing: 1, hoverOffset: 5 })
    expect(chart.props('options').cutout).toBe('74%')
  })

  it('preserves original model order, five financial columns, and display precision', () => {
    const models = [
      model('zeta', 2500, { requests: 12345, actual_cost: 0.123456, cost: 0.987654 }),
      model('alpha', 500, { requests: 2, actual_cost: 0.0001, cost: 0.0002 }),
    ]
    models.forEach(item => Object.freeze(item))
    Object.freeze(models)
    const original = JSON.stringify(models)
    const wrapper = mountCharts({ models })

    expect(chartData(wrapper).labels).toEqual(['zeta', 'alpha'])
    expect(chartData(wrapper).datasets[0].data).toEqual([2500, 500])
    expect(wrapper.findAll('thead th').map(header => header.text())).toEqual([
      'dashboard.model', 'dashboard.requests', 'dashboard.tokens', 'dashboard.actual', 'dashboard.standard',
    ])
    expect(wrapper.findAll('tbody tr').map(row => row.findAll('td').map(cell => cell.text()))).toEqual([
      ['zeta', (12345).toLocaleString(), '2.5K', '$0.1235', '$0.9877'],
      ['alpha', '2', '500', '$0.0001', '$0.0002'],
    ])
    expect(JSON.stringify(models)).toBe(original)
    expect(wrapper.getComponent({ name: 'Doughnut' }).props('plugins')).toEqual([{ id: 'glass-chart-test' }])
  })

  it('keeps exactly six model segments without aggregation or reordering', () => {
    const models = [10, 60, 20, 50, 30, 40].map((tokens, index) => model(`model-${index}`, tokens))
    const wrapper = mountCharts({ models })

    expect(chartData(wrapper).labels).toEqual(models.map(item => item.model))
    expect(chartData(wrapper).datasets[0].data).toEqual([10, 60, 20, 50, 30, 40])
    expect(wrapper.findAll('.dashboard-model-legend__item')).toHaveLength(6)
    expect(wrapper.findAll('tbody tr')).toHaveLength(6)
  })

  it('groups more than six models into the five largest and a lossless Other segment', () => {
    const models = groupedModels()
    const original = JSON.stringify(models)
    const wrapper = mountCharts({ models })
    const data = chartData(wrapper)

    expect(data.labels).toEqual([
      'model-1', 'model-3', 'model-5', 'model-7', 'model-6', 'dashboard.otherModels:{"count":3}',
    ])
    expect(data.datasets[0].data).toEqual([80, 70, 60, 50, 40, 60])
    expect(data.datasets[0].data.reduce((total, value) => total + value, 0)).toBe(360)
    expect(data.datasets[0].backgroundColor).toHaveLength(6)
    expect(wrapper.findAll('.dashboard-model-legend__share').map(share => share.text())).toEqual([
      '22.2%', '19.4%', '16.7%', '13.9%', '11.1%', '16.7%',
    ])
    expect(wrapper.findAll('.dashboard-model-name').map(cell => cell.text())).toEqual(models.map(item => item.model))
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('360')
    expect(JSON.stringify(models)).toBe(original)

    const options = wrapper.getComponent({ name: 'Doughnut' }).props('options') as {
      plugins: { tooltip: { callbacks: { label: (context: { label: string; parsed: number }) => string } } }
    }
    expect(options.plugins.tooltip.callbacks.label({ label: 'Other models', parsed: 60 }))
      .toBe('Other models: 60 tokens (16.7%)')
  })

  it('links grouped rows, legend, and center through keyboard focus without removing rows', async () => {
    const wrapper = mountCharts({ models: groupedModels() })
    const rows = wrapper.findAll('tbody tr')
    const legend = wrapper.findAll('.dashboard-model-legend__item')

    await rows[0].trigger('focusin')
    expect(rows.map(row => row.attributes('data-chart-active'))).toEqual([
      'true', undefined, 'true', undefined, 'true', undefined, undefined, undefined,
    ])
    expect(legend[5].attributes('data-chart-active')).toBe('true')
    expect(wrapper.get('.dashboard-model-center__label').text()).toBe('dashboard.otherModels:{"count":3}')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('60')
    expect(wrapper.get('.dashboard-model-center').text()).toContain('16.7%')

    await rows[0].trigger('focusout')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('360')

    await legend[0].trigger('focus')
    expect(rows[1].attributes('data-chart-active')).toBe('true')
    expect(wrapper.get('.dashboard-model-center__label').text()).toBe('model-1')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('80')
    await legend[0].trigger('blur')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)
    expect(wrapper.findAll('tbody tr')).toHaveLength(8)
    expect(chartData(wrapper).datasets[0].data).toEqual([80, 70, 60, 50, 40, 60])
  })

  it('links pointer hover and click to the correct original or aggregated segment', async () => {
    const wrapper = mountCharts({ models: groupedModels() })
    const rows = wrapper.findAll('tbody tr')
    const legend = wrapper.findAll('.dashboard-model-legend__item')

    await rows[7].trigger('mouseenter')
    expect(legend[3].attributes('data-chart-active')).toBe('true')
    expect(wrapper.get('.dashboard-model-center__label').text()).toBe('model-7')
    await rows[7].trigger('mouseleave')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)

    await legend[5].trigger('mouseenter')
    expect(rows[0].attributes('data-chart-active')).toBe('true')
    expect(rows[2].attributes('data-chart-active')).toBe('true')
    expect(rows[4].attributes('data-chart-active')).toBe('true')
    await legend[5].trigger('mouseleave')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)

    await legend[1].trigger('click')
    expect(rows[3].attributes('data-chart-active')).toBe('true')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('70')
  })

  it('retains zero-token requests and costs without drawing fake sectors or shares', () => {
    const wrapper = mountCharts({
      models: [
        model('image-model', 0, { requests: 7, actual_cost: 1.23456, cost: 2.34567 }),
        model('request-model', 0, { requests: 3, actual_cost: 0.5, cost: 0.75 }),
      ],
    })

    expect(wrapper.find('.doughnut-stub').exists()).toBe(false)
    expect(wrapper.find('.dashboard-model-plot--zero').exists()).toBe(true)
    expect(wrapper.findAll('.dashboard-model-legend__item')).toHaveLength(0)
    expect(wrapper.get('.dashboard-model-zero-hint').text()).toBe('dashboard.noTokenUsage')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('0')
    expect(wrapper.findAll('.dashboard-model-summary dd').map(value => value.text()))
      .toEqual(['10', '$1.7346', '$3.0957'])
    expect(wrapper.findAll('tbody tr').map(row => row.findAll('td').map(cell => cell.text()))).toEqual([
      ['image-model', '7', '0', '$1.2346', '$2.3457'],
      ['request-model', '3', '0', '$0.5000', '$0.7500'],
    ])
    expect(wrapper.findAll('.dashboard-model-share-track > span').map(bar => (bar.element as HTMLElement).style.width))
      .toEqual(['0%', '0%'])
    expect(wrapper.find('.dashboard-model-empty').exists()).toBe(false)
  })

  it.each([false, true])('omits table headers and chart for an empty result while loading=%s', (loading) => {
    const wrapper = mountCharts({ loading })
    const panel = wrapper.get('.dashboard-model-panel')

    expect(panel.find('table').exists()).toBe(false)
    expect(panel.find('thead').exists()).toBe(false)
    expect(panel.find('.doughnut-stub').exists()).toBe(false)
    expect(panel.find('.dashboard-model-summary').exists()).toBe(false)
    expect(panel.find('[role="status"]').exists()).toBe(loading)
    expect(panel.text().includes('dashboard.noDataAvailable')).toBe(!loading)
    expect(panel.text().includes('dashboard.chartEmptyHint')).toBe(!loading)
    expect(panel.attributes('aria-busy')).toBe(String(loading))
    if (loading) expect(panel.get('[role="status"]').attributes('aria-label')).toBe('common.loading')
  })

  it('preserves loaded values under the loading overlay and disables duplicate refreshes', async () => {
    const wrapper = mountCharts({ models: [model('stable-model', 100)] })
    const button = wrapper.get('.dashboard-refresh')

    await button.trigger('click')
    expect(wrapper.emitted('refresh')).toEqual([[]])
    await wrapper.setProps({ loading: true })
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.get('.dashboard-model-panel [role="status"]').exists()).toBe(true)
    expect(button.attributes('disabled')).toBeDefined()
    expect(button.attributes('aria-busy')).toBe('true')
    await button.trigger('click')
    expect(wrapper.emitted('refresh')).toEqual([[]])
    await wrapper.setProps({ loading: false })
    expect(button.attributes('disabled')).toBeUndefined()
    expect(button.attributes('aria-busy')).toBeUndefined()
  })

  it('forwards dates, granularity, and trend data without changing event payloads', async () => {
    const trend: TrendDataPoint[] = [{
      date: '2026-11-18', requests: 3, input_tokens: 12, output_tokens: 8,
      cache_creation_tokens: 0, cache_read_tokens: 0, total_tokens: 20, cost: 0.2, actual_cost: 0.1,
    }]
    const wrapper = mountCharts({ trend })
    const dates = wrapper.getComponent(DateRangePickerStub)
    const granularity = wrapper.getComponent(SelectStub)
    const range = { startDate: '2026-11-02', endDate: '2026-11-17' }

    expect(dates.props()).toEqual({ startDate: '2026-11-01', endDate: '2026-11-18' })
    expect(granularity.props('modelValue')).toBe('day')
    expect(granularity.props('options')).toEqual([
      { value: 'day', label: 'dashboard.day' }, { value: 'hour', label: 'dashboard.hour' },
    ])
    dates.vm.$emit('update:startDate', range.startDate)
    dates.vm.$emit('update:endDate', range.endDate)
    dates.vm.$emit('change', range)
    granularity.vm.$emit('update:modelValue', 'hour')
    granularity.vm.$emit('change', 'hour')
    expect(wrapper.emitted('update:startDate')).toEqual([[range.startDate]])
    expect(wrapper.emitted('update:endDate')).toEqual([[range.endDate]])
    expect(wrapper.emitted('dateRangeChange')).toEqual([[range]])
    expect(wrapper.emitted('update:granularity')).toEqual([['hour']])
    expect(wrapper.emitted('granularityChange')).toEqual([[]])
    expect(wrapper.getComponent({ name: 'TokenUsageTrend' }).props()).toEqual({ trendData: trend, loading: false })

    await wrapper.setProps({ loading: true, startDate: range.startDate, endDate: range.endDate, granularity: 'hour' })
    expect(dates.props()).toEqual(range)
    expect(granularity.props('modelValue')).toBe('hour')
    expect(wrapper.getComponent({ name: 'TokenUsageTrend' }).props('loading')).toBe(true)
  })

  it('clears stale segment selection when a different model result arrives', async () => {
    const wrapper = mountCharts({ models: groupedModels() })
    await wrapper.findAll('.dashboard-model-legend__item')[5].trigger('focus')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(4)

    await wrapper.setProps({ models: [model('replacement-model', 900)] })
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)
    expect(wrapper.get('.dashboard-model-center__label').text()).toBe('dashboard.tokens')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('900')
    expect(wrapper.get('.dashboard-model-center').text()).toContain('common.total')
    expect(chartData(wrapper).labels).toEqual(['replacement-model'])
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
  })

  it.each(['scroll', 'resize'])('restores a focused segment only after %s has settled for 120 ms', async (eventName) => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const wrapper = mountCharts({ models: groupedModels() }, document.body)
    const state = glassInstances[0]
    const focusedButton = wrapper.findAll('.dashboard-model-legend__item')[5].element as HTMLButtonElement
    focusedButton.focus()
    await nextTick()
    expect(document.activeElement).toBe(focusedButton)
    expect(state.activeIndex.value).toBe(5)
    state.setActiveIndex.mockClear()

    // The shared chart layer hides active overlays while the viewport moves.
    state.activeIndex.value = null
    window.dispatchEvent(new Event(eventName))
    await vi.advanceTimersByTimeAsync(119)
    expect(state.activeIndex.value).toBeNull()
    expect(state.setActiveIndex).not.toHaveBeenCalled()
    window.dispatchEvent(new Event(eventName))
    await vi.advanceTimersByTimeAsync(119)
    expect(state.activeIndex.value).toBeNull()
    window.dispatchEvent(new Event(eventName))
    await vi.advanceTimersByTimeAsync(119)
    expect(state.activeIndex.value).toBeNull()
    await vi.advanceTimersByTimeAsync(1)

    expect(state.setActiveIndex.mock.calls).toEqual([[5]])
    expect(wrapper.get('.dashboard-model-center__label').text()).toBe('dashboard.otherModels:{"count":3}')
    expect(wrapper.get('.dashboard-model-center strong').text()).toBe('60')
    expect(wrapper.findAll('[data-chart-active]')).toHaveLength(4)
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.setActiveIndex).toHaveBeenCalledOnce()
  })

  it('does not redraw a focused segment that is already active when scrolling ends', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const wrapper = mountCharts({ models: groupedModels() }, document.body)
    const state = glassInstances[0]
    const focusedRow = wrapper.findAll('tbody tr')[1].element as HTMLTableRowElement
    focusedRow.focus()
    await nextTick()
    expect(document.activeElement).toBe(focusedRow)
    expect(state.activeIndex.value).toBe(0)
    state.setActiveIndex.mockClear()

    window.dispatchEvent(new Event('scroll'))
    await vi.advanceTimersByTimeAsync(500)

    expect(state.activeIndex.value).toBe(0)
    expect(state.setActiveIndex).not.toHaveBeenCalled()
  })

  it.each(['blur', 'replace', 'unmount'] as const)('cancels pending focus restoration after %s', async (cleanup) => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const wrapper = mountCharts({ models: groupedModels() }, document.body)
    const state = glassInstances[0]
    const focusedRow = wrapper.findAll('tbody tr')[0].element as HTMLTableRowElement
    focusedRow.focus()
    await nextTick()
    expect(document.activeElement).toBe(focusedRow)
    expect(state.activeIndex.value).toBe(5)
    state.activeIndex.value = null
    window.dispatchEvent(new Event('scroll'))
    await vi.advanceTimersByTimeAsync(60)

    if (cleanup === 'blur') focusedRow.blur()
    else if (cleanup === 'replace') await wrapper.setProps({ models: [model('replacement-model', 900)] })
    else wrapper.unmount()
    expect(state.activeIndex.value).toBeNull()
    state.setActiveIndex.mockClear()

    window.dispatchEvent(new Event('scroll'))
    window.dispatchEvent(new Event('resize'))
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.activeIndex.value).toBeNull()
    expect(state.setActiveIndex).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
    if (cleanup !== 'unmount') expect(wrapper.findAll('[data-chart-active]')).toHaveLength(0)
  })

  it('labels the model panel, chart, and scroll region and preserves keyboard access', () => {
    const wrapper = mountCharts({ models: [model('accessible-model', 100)] })
    const panel = wrapper.get('.dashboard-model-panel')

    expect(panel.attributes('aria-labelledby')).toBe(panel.get('h2').attributes('id'))
    expect(panel.get('h2').text()).toBe('dashboard.modelDistribution')
    expect(panel.get('.doughnut-stub').attributes('role')).toBe('img')
    expect(panel.get('.doughnut-stub').attributes('aria-label')).toBe('dashboard.modelDistribution')
    expect(panel.get('.dashboard-model-table-scroll').attributes()).toMatchObject({
      tabindex: '0', role: 'region', 'aria-label': 'dashboard.modelDistribution',
    })
    expect(panel.get('caption').text()).toBe('dashboard.modelDistribution')
    expect(panel.findAll('th').every(header => header.attributes('scope') === 'col')).toBe(true)
    expect(panel.get('tbody tr').attributes('tabindex')).toBe('0')
    expect(panel.get('.dashboard-model-name').attributes('title')).toBe('accessible-model')
    expect(panel.get('.dashboard-model-legend__item').attributes('type')).toBe('button')
    expect(panel.get('.dashboard-model-legend__name').attributes('title')).toBe('accessible-model')
  })
})
