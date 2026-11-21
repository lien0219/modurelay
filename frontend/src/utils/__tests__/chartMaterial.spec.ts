import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Chart, ChartMeta, Plugin, TooltipModel } from 'chart.js'
import { BasicPlatform, Chart as NativeChart, registerables } from 'chart.js'
import { ChartGradientCache, createGlassChartMaterial, renderGlassTooltip } from '../chartMaterial'

function gradient() {
  return { addColorStop: vi.fn(), [Symbol.toStringTag]: 'CanvasGradient' } as unknown as CanvasGradient
}

function fakeChart(type = 'bar', geometry: Record<string, unknown> = {}) {
  const canvas = document.createElement('canvas')
  canvas.setAttribute('aria-describedby', 'chart-summary')
  document.body.appendChild(canvas)
  const sourceOptions = Object.freeze({ backgroundColor: '#278b55', borderColor: '#278b55', radius: 2 })
  const element = {
    options: sourceOptions,
    active: false,
    getProps: vi.fn(() => ({ x: 20, y: 40, base: 180, horizontal: false, innerRadius: 30, outerRadius: 80, ...geometry })),
    tooltipPosition: () => ({ x: 20, y: 40 })
  }
  const meta = { type, data: [element], dataset: type === 'line' ? { ...element } : undefined }
  const callbacks = { label: vi.fn(() => '$1.23'), footer: vi.fn(() => '42%') }
  const data = { labels: ['one', 'two'], datasets: [{ data: [1, null], yAxisID: 'yPercent', fill: false }] }
  const chart = {
    canvas, width: 500, height: 250, currentDevicePixelRatio: 1,
    ctx: { createLinearGradient: vi.fn(gradient), createRadialGradient: vi.fn(gradient) },
    chartArea: { top: 10, bottom: 200 }, data,
    options: { animation: { duration: 520 }, plugins: { tooltip: { enabled: true, callbacks } } },
    getDatasetMeta: vi.fn(() => meta),
    getActiveElements: vi.fn(() => []), isDatasetVisible: vi.fn(() => true),
    setActiveElements: vi.fn(), stop: vi.fn(), update: vi.fn(), draw: vi.fn(), render: vi.fn(),
    tooltip: { setActiveElements: vi.fn(), getActiveElements: vi.fn(() => []) }
  } as unknown as Chart
  return { chart, meta: meta as unknown as ChartMeta, element, sourceOptions, callbacks, data }
}

function callHook(plugin: Plugin, hook: keyof Plugin, chart: Chart, args: unknown = {}) {
  const callback = plugin[hook] as ((chart: Chart, args: unknown, options: unknown) => void) | undefined
  callback?.(chart, args, {})
}

afterEach(() => {
  document.body.replaceChildren()
  document.documentElement.className = ''
  document.documentElement.removeAttribute('style')
  vi.restoreAllMocks()
})

describe('chart material cache', () => {
  it('reuses gradients and evicts oldest entries with bounded size', () => {
    const cache = new ChartGradientCache(2)
    cache.reset('500x250@1/light')
    const first = cache.get('green', gradient)
    expect(cache.get('green', gradient)).toBe(first)
    const second = cache.get('teal', gradient)
    cache.get('green', gradient)
    cache.get('amber', gradient)
    expect(cache.size).toBe(2)
    expect(cache.get('teal', gradient)).not.toBe(second)
    cache.reset('500x250@2/dark')
    expect(cache.size).toBe(0)
    expect(cache.get('green', gradient)).not.toBe(first)
  })
})

describe('resolved chart materials', () => {
  it('changes only resolved options while preserving data, callbacks, axes and nulls', () => {
    const { chart, meta, element, sourceOptions, data, callbacks } = fakeChart()
    const snapshot = structuredClone(data)
    const readStyle = vi.spyOn(window, 'getComputedStyle')
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeInit', chart)
    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(element.options).not.toBe(sourceOptions)
    expect(element.options.backgroundColor).not.toBe(sourceOptions.backgroundColor)
    expect(sourceOptions.backgroundColor).toBe('#278b55')
    expect(chart.data).toEqual(snapshot)
    expect(chart.options.plugins?.tooltip?.callbacks).toBe(callbacks)
    expect(chart.data.datasets[0].yAxisID).toBe('yPercent')
    callHook(material.plugin, 'beforeDatasetsDraw', chart)
    callHook(material.plugin, 'beforeDatasetsDraw', chart)
    expect(readStyle).toHaveBeenCalledTimes(1)
    expect(chart.ctx.createLinearGradient).toHaveBeenCalledTimes(1)

    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(chart.ctx.createLinearGradient).toHaveBeenCalledTimes(1)
    expect(readStyle).toHaveBeenCalledTimes(2)
    chart.currentDevicePixelRatio = 2
    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(chart.ctx.createLinearGradient).toHaveBeenCalledTimes(2)
    document.documentElement.className = 'dark'
    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(chart.ctx.createLinearGradient).toHaveBeenCalledTimes(3)
    material.destroy()
    expect(element.options).toBe(sourceOptions)
    expect(chart.options.plugins?.tooltip?.enabled).toBe(true)
  })

  it.each([
    { horizontal: false, x: 20, y: 180, base: 80, expected: [0, 180, 0, 80] },
    { horizontal: true, x: 10, y: 80, base: 100, expected: [10, 0, 100, 0] }
  ])('respects negative/horizontal tip and base geometry: $horizontal', ({ expected, ...geometry }) => {
    const { chart, meta } = fakeChart('bar', geometry)
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(chart.ctx.createLinearGradient).toHaveBeenCalledWith(...expected)
  })

  it('uses a radial arc material and preserves line fill behavior', () => {
    const arc = fakeChart('doughnut')
    const line = fakeChart('line')
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    for (const { chart, meta } of [arc, line]) {
      callHook(material.plugin, 'beforeUpdate', chart)
      callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    }
    expect(arc.chart.ctx.createRadialGradient).toHaveBeenCalledWith(20, 40, 30, 20, 40, 80)
    expect(line.chart.ctx.createLinearGradient).toHaveBeenCalledWith(0, 10, 0, 200)
    expect(line.chart.data.datasets[0].fill).toBe(false)
    expect(line.chart.data.datasets[0].data).toEqual([1, null])
    expect(line.meta.dataset?.options.borderColor).toBe('rgba(39,139,85,1)')
  })

  it.each(['doughnut', 'pie', 'polarArea'])('preserves caller-owned arc edges through material and hover updates: %s', (type) => {
    const { chart, meta, element, sourceOptions } = fakeChart(type)
    const edges = { borderWidth: 0, borderColor: 'transparent', borderAlign: 'center', spacing: 0 }
    element.options = Object.freeze({ ...sourceOptions, ...edges })
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeUpdate', chart)
    callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    expect(element.options).toMatchObject(edges)
    expect(typeof element.options.backgroundColor).toBe('object')
    element.active = true
    callHook(material.plugin, 'beforeDatasetsDraw', chart)
    expect(element.options).toMatchObject(edges)
    material.destroy()
    expect(element.options).toMatchObject(edges)
  })

  it('keeps independent chart caches and restores materials after native hover replacement', () => {
    const one = fakeChart()
    const two = fakeChart()
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    for (const { chart, meta } of [one, two]) {
      callHook(material.plugin, 'beforeUpdate', chart)
      callHook(material.plugin, 'afterDatasetUpdate', chart, { meta })
    }
    expect(one.element.options.backgroundColor).not.toBe(two.element.options.backgroundColor)
    one.element.options = { ...one.sourceOptions, backgroundColor: '#378b89' }
    callHook(material.plugin, 'beforeDatasetsDraw', one.chart)
    expect(one.chart.ctx.createLinearGradient).toHaveBeenCalledTimes(2)
    expect(two.chart.ctx.createLinearGradient).toHaveBeenCalledTimes(1)
  })
})

describe('formatted glass tooltip', () => {
  const model = (changes: Record<string, unknown> = {}) => ({
    opacity: 1, caretX: 495, caretY: 245,
    title: ['<img src=x onerror=alert(1)>'], beforeBody: ['Before'], afterBody: ['After'],
    body: [{ before: ['Prefix'], lines: ['USD $1.234567', '42.5%'], after: ['Suffix'] }],
    footer: ['Official $2.50 | Actual $1.25'], labelColors: [{ borderColor: '#278b55' }],
    ...changes
  }) as unknown as TooltipModel<'bar'>

  it('uses textContent and formatted lines without evaluating HTML or rewriting units', () => {
    const { chart } = fakeChart()
    vi.spyOn(chart.canvas, 'getBoundingClientRect').mockReturnValue({ left: 5, top: 5, width: 500, height: 250 } as DOMRect)
    const state = { tooltip: null, previousDescription: 'chart-summary' }
    const tooltip = renderGlassTooltip(chart, model(), state)!
    expect(tooltip.parentElement).toBe(document.body)
    expect(tooltip.getAttribute('role')).toBe('tooltip')
    expect(tooltip.querySelector('img')).toBeNull()
    expect(tooltip.textContent).toContain('<img src=x onerror=alert(1)>')
    expect(tooltip.textContent).toContain('USD $1.23456742.5%')
    expect(tooltip.textContent).toContain('Official $2.50 | Actual $1.25')
    expect(chart.canvas.getAttribute('aria-describedby')).toContain('chart-summary glass-chart-tooltip-')
    expect(Number.parseInt(tooltip.style.left)).toBeLessThanOrEqual(window.innerWidth - 8)
    expect(Number.parseInt(tooltip.style.top)).toBeGreaterThanOrEqual(8)
    renderGlassTooltip(chart, model({ opacity: 0 }), state)
    expect(tooltip.dataset.visible).toBe('false')
    expect(chart.canvas.getAttribute('aria-describedby')).toBe('chart-summary')
  })

  it('preserves existing external tooltip handlers and explicit disabled tooltips', () => {
    const { chart } = fakeChart()
    const external = vi.fn()
    chart.options.plugins!.tooltip!.external = external
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeInit', chart)
    expect(chart.options.plugins!.tooltip!.external).toBe(external)
    expect(chart.options.plugins!.tooltip!.enabled).toBe(true)
    material.destroy()
    chart.options.plugins!.tooltip!.external = undefined
    chart.options.plugins!.tooltip!.enabled = false
    callHook(material.plugin, 'beforeInit', chart)
    expect(chart.options.plugins!.tooltip!.external).toBeUndefined()
    material.destroy()
  })

  it.each([
    { dialogLayer: null, expectedLayer: '45' },
    { dialogLayer: '50', expectedLayer: '51' },
    { dialogLayer: '80', expectedLayer: '81' }
  ])('positions the body tooltip above its owning dialog: $dialogLayer', ({ dialogLayer, expectedLayer }) => {
    const { chart } = fakeChart()
    if (dialogLayer !== null) {
      const dialog = document.createElement('section')
      dialog.setAttribute('role', 'dialog')
      dialog.style.zIndex = dialogLayer
      document.body.appendChild(dialog)
      dialog.appendChild(chart.canvas)
    }
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeInit', chart)
    Object.assign(chart.tooltip!, model(), {
      getActiveElements: () => [{ datasetIndex: 0, index: 0 }]
    })
    callHook(material.plugin, 'afterDraw', chart)
    const tooltip = document.querySelector('.glass-chart-tooltip') as HTMLElement
    expect(tooltip.parentElement).toBe(document.body)
    expect(tooltip.style.zIndex).toBe(expectedLayer)
    callHook(material.plugin, 'beforeDestroy', chart)
    expect(document.querySelector('.glass-chart-tooltip')).toBeNull()
    expect(chart.canvas.getAttribute('aria-describedby')).toBe('chart-summary')
  })
})

describe('native motion and linked activity', () => {
  it('limits first/update/realtime timing and responds dynamically to reduced motion', () => {
    const { chart } = fakeChart()
    let motionAllowed = true
    const material = createGlassChartMaterial({ motionAllowed: () => motionAllowed, onActiveIndex: vi.fn() })
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 480 })
    callHook(material.plugin, 'afterUpdate', chart)
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 160 })
    motionAllowed = false
    material.refresh()
    expect(chart.stop).toHaveBeenCalledTimes(1)
    expect(chart.update).toHaveBeenCalledWith('none')
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 0 })
    motionAllowed = true
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 160 })
    material.setVisible(chart, false)
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 0 })
    material.setVisible(chart, true)
    callHook(material.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 160 })
    material.destroy()

    const realtime = createGlassChartMaterial({ realtime: true, motionAllowed: () => true, onActiveIndex: vi.fn() })
    callHook(realtime.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 480 })
    callHook(realtime.plugin, 'afterUpdate', chart)
    callHook(realtime.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 0 })
    chart.options.animation = false
    callHook(realtime.plugin, 'beforeUpdate', chart)
    expect(chart.options.animation).toBe(false)
  })

  it('links canvas and table hover without replacing business callbacks, then removes tooltip DOM', () => {
    const { chart } = fakeChart()
    const indexChanged = vi.fn()
    const onHover = vi.fn()
    chart.options.onHover = onHover
    const material = createGlassChartMaterial({ motionAllowed: () => true, onActiveIndex: indexChanged })
    callHook(material.plugin, 'beforeInit', chart)
    material.setActiveIndex(0)
    expect(chart.setActiveElements).toHaveBeenCalledWith([{ datasetIndex: 0, index: 0 }])
    expect(chart.tooltip?.setActiveElements).toHaveBeenCalledWith([{ datasetIndex: 0, index: 0 }], { x: 20, y: 40 })
    material.setActiveIndex(null)
    expect(chart.setActiveElements).toHaveBeenLastCalledWith([])
    vi.mocked(chart.getActiveElements).mockReturnValue([{ index: 0, datasetIndex: 0 } as never])
    callHook(material.plugin, 'afterEvent', chart, { event: { type: 'mousemove' } })
    expect(indexChanged).toHaveBeenLastCalledWith(0)
    callHook(material.plugin, 'afterEvent', chart, { event: { type: 'mouseout' } })
    expect(indexChanged).toHaveBeenLastCalledWith(null)
    expect(chart.options.onHover).toBe(onHover)
    Object.assign(chart.tooltip!, {
      opacity: 1, title: ['Title'], body: [{ lines: ['$1'] }], caretX: 20, caretY: 20,
      getActiveElements: () => [{ datasetIndex: 0, index: 0 }]
    })
    callHook(material.plugin, 'afterDraw', chart)
    expect(document.querySelectorAll('.glass-chart-tooltip')).toHaveLength(1)
    callHook(material.plugin, 'afterDestroy', chart)
    expect(document.querySelectorAll('.glass-chart-tooltip')).toHaveLength(0)
    expect(chart.canvas.getAttribute('aria-describedby')).toBe('chart-summary')
    expect(chart.options.plugins!.tooltip!.external).toBeUndefined()
  })
})

describe('native Chart.js integration with a mocked drawing context', () => {
  // BasicPlatform normally forces animation:false, hiding same-object hover mutations.
  class AnimationPlatform extends BasicPlatform {
    override updateConfig() {}
  }

  function createNative(material: ReturnType<typeof createGlassChartMaterial>, tooltip: Record<string, unknown>, hoverOffset?: number) {
    NativeChart.register(...registerables)
    const canvas = document.createElement('canvas')
    canvas.width = 500
    canvas.height = 250
    document.body.appendChild(canvas)
    const values: Record<PropertyKey, unknown> = {
      canvas,
      measureText: (text: unknown) => ({ width: String(text).length * 7 }),
      getLineDash: () => [],
      createLinearGradient: gradient,
      createRadialGradient: gradient
    }
    const context = new Proxy(values, {
      get(target, key) {
        if (!(key in target)) target[key] = vi.fn()
        return target[key]
      },
      set(target, key, value) { target[key] = value; return true }
    }) as unknown as CanvasRenderingContext2D
    vi.spyOn(canvas, 'getContext').mockReturnValue(context)
    return new NativeChart(canvas, {
      type: 'doughnut',
      platform: AnimationPlatform,
      data: { labels: ['Green', 'Teal'], datasets: [{ data: [3, 7], backgroundColor: ['#278b55', '#378b89'], hoverOffset }] },
      options: {
        responsive: false,
        animation: { duration: 0 },
        plugins: { legend: { display: false }, tooltip }
      },
      plugins: [material.plugin]
    })
  }

  it('retains gradients across native same-object hover updates, multiple updates and remount', () => {
    const label = vi.fn(context => `Formatted $${context.raw}.00`)
    const footer = vi.fn(() => 'Callback total $10.00')
    const tooltip = Object.freeze({ enabled: true, callbacks: Object.freeze({ label, footer }) })
    const material = createGlassChartMaterial({ motionAllowed: () => false, onActiveIndex: vi.fn() })
    let chart = createNative(material, tooltip)
    const native = chart as unknown as Chart
    const element = chart.getDatasetMeta(0).data[0]
    expect(typeof element.options.backgroundColor).toBe('object')
    chart.setActiveElements([{ datasetIndex: 0, index: 0 }])
    chart.draw()
    expect(typeof element.options.backgroundColor).toBe('object')
    chart.setActiveElements([])
    chart.draw()
    expect(typeof element.options.backgroundColor).toBe('object')
    chart.tooltip!.setActiveElements([{ datasetIndex: 0, index: 0 }], { x: 100, y: 100 })
    chart.draw()
    const overlay = document.querySelector('.glass-chart-tooltip')!
    expect(overlay.textContent).toContain('Formatted $3.00')
    expect(overlay.textContent).toContain('Callback total $10.00')
    const swatch = overlay.querySelector('.glass-chart-tooltip__swatch') as HTMLElement
    expect(swatch.style.backgroundColor).toBe('rgb(39, 139, 85)')
    const firstGradient = element.options.backgroundColor
    document.documentElement.className = 'dark'
    chart.update('none')
    chart.update('none')
    expect(element.options.backgroundColor).not.toBe(firstGradient)
    expect(tooltip.enabled).toBe(true)
    expect(tooltip).not.toHaveProperty('external')
    expect(tooltip.callbacks.label).toBe(label)
    expect(native.options.onHover).toBeNull()
    chart.destroy()
    expect(document.querySelector('.glass-chart-tooltip')).toBeNull()

    chart = createNative(material, tooltip)
    chart.tooltip!.setActiveElements([{ datasetIndex: 0, index: 1 }], { x: 100, y: 100 })
    chart.draw()
    expect(document.querySelector('.glass-chart-tooltip')?.textContent).toContain('Formatted $7.00')
    expect(tooltip).not.toHaveProperty('external')
    chart.destroy()
  })

  it('starts legend-driven native hover animation and gates explicit dataset offsets on reduced motion', async () => {
    let motionAllowed = true
    const material = createGlassChartMaterial({ realtime: true, motionAllowed: () => motionAllowed, onActiveIndex: vi.fn() })
    const chart = createNative(material, {}, 8)
    const element = chart.getDatasetMeta(0).data[0]
    chart.stop()
    chart.update('none')
    expect(chart.options.animation).toMatchObject({ duration: 0 })
    expect(chart.options.transitions?.active?.animation?.duration).toBe(140)
    material.setActiveIndex(0)
    await new Promise(resolve => setTimeout(resolve, 200))
    expect(element.options.offset).toBe(8)
    expect(typeof element.options.backgroundColor).toBe('object')

    motionAllowed = false
    material.refresh()
    expect(element.options.offset).toBe(0)
    expect(chart.options.transitions?.active?.animation?.duration).toBe(0)
    motionAllowed = true
    material.setVisible(chart as unknown as Chart, false)
    material.setVisible(chart as unknown as Chart, true)
    expect(chart.options.transitions?.active?.animation?.duration).toBe(140)
    material.setActiveIndex(null)
    chart.destroy()
  })
})
