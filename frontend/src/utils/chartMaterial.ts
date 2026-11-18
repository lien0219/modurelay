import type { ActiveElement, Chart, ChartMeta, Plugin, TooltipModel } from 'chart.js'
import { color as parseChartColor } from 'chart.js/helpers'

type MaterialElement = ChartMeta['data'][number]
type ElementOptions = Record<string, unknown>
const materialProperties = ['backgroundColor', 'borderColor', 'borderWidth', 'radius', 'offset'] as const

interface MaterialTheme {
  key: string
  surface: string
  highlight: string
  dark: boolean
}

interface ElementMaterial {
  source: ElementOptions
  applied: ElementOptions
  observed: ElementOptions
  observedSnapshot: unknown[]
  appliedSnapshot: unknown[]
  active: boolean
}

interface ChartMaterialState {
  theme: MaterialTheme
  cache: ChartGradientCache
  elements: WeakMap<MaterialElement, ElementMaterial>
  tooltip: HTMLDivElement | null
  previousDescription: string | null
  signature?: string
  visible: boolean
  updated: boolean
  motionEnabled: boolean
  requestedHoverOffset?: unknown
  managedHoverOffset?: unknown
}

export interface GlassChartMaterialOptions {
  realtime?: boolean
  motionAllowed: () => boolean
  onActiveIndex: (index: number | null) => void
  onAttach?: (chart: Chart) => void
  onDetach?: (chart: Chart) => void
}

/** A per-chart LRU: gradients cannot be shared across canvas contexts. */
export class ChartGradientCache {
  private readonly values = new Map<string, CanvasGradient>()
  private epoch = ''

  constructor(private readonly limit = 128) {}

  reset(epoch: string): void {
    if (epoch === this.epoch) return
    this.values.clear()
    this.epoch = epoch
  }

  get(key: string, create: () => CanvasGradient): CanvasGradient {
    const cached = this.values.get(key)
    if (cached) {
      this.values.delete(key)
      this.values.set(key, cached)
      return cached
    }
    const gradient = create()
    this.values.set(key, gradient)
    if (this.values.size > this.limit) this.values.delete(this.values.keys().next().value!)
    return gradient
  }

  get size(): number {
    return this.values.size
  }
}

function readTheme(chart: Chart): MaterialTheme {
  const root = chart.canvas.ownerDocument.documentElement
  // One computed-style snapshot per update, never per data point or animation frame.
  const style = getComputedStyle(root)
  const surface = style.getPropertyValue('--color-surface').trim() || '#fff'
  const highlight = style.getPropertyValue('--glass-highlight').trim() || 'rgba(255,255,255,0.55)'
  const dark = root.classList.contains('dark') || root.dataset.theme === 'dark'
  return { surface, highlight, dark, key: `${root.className}|${dark}|${surface}|${highlight}` }
}

function tint(value: unknown, lightness: number, alpha = 1): string | null {
  if (typeof value !== 'string') return null
  const parsed = parseChartColor(value)
  if (!parsed.valid) return null
  const rgb = parsed.rgb
  const adjust = (channel: number) => Math.round(lightness >= 0
    ? channel + (255 - channel) * lightness
    : channel * (1 + lightness))
  return `rgba(${adjust(rgb.r)},${adjust(rgb.g)},${adjust(rgb.b)},${alpha})`
}

function finite(...values: number[]): boolean {
  return values.every(Number.isFinite)
}

function materialize(chart: Chart, meta: ChartMeta, state: ChartMaterialState): void {
  const { ctx, chartArea } = chart
  if (!chartArea) return

  const apply = (element: MaterialElement, kind: 'arc' | 'bar' | 'line' | 'point') => {
    if (!element?.options) return
    const previous = state.elements.get(element)
    const current = element.options as ElementOptions
    const snapshot = (value: ElementOptions) => materialProperties.map(property => value[property])
    const equal = (left: unknown[], right: unknown[]) => left.every((value, index) => value === right[index])
    let observed = current
    if (previous?.applied === current && equal(snapshot(current), previous.appliedSnapshot) && previous.active === element.active) {
      if (equal(snapshot(previous.observed), previous.observedSnapshot)) return
      // Native hover animations may still be advancing their original options object.
      observed = previous.observed
    }
    let source = observed
    if (previous && (observed === previous.applied || observed === previous.observed)) {
      source = { ...observed }
      materialProperties.forEach((property, index) => {
        if (source[property] === previous.appliedSnapshot[index]) source[property] = previous.source[property]
      })
    }
    const options: ElementOptions = { ...source, $shared: false }
    const baseColor = kind === 'line' || kind === 'point'
      ? source.borderColor ?? source.backgroundColor
      : source.backgroundColor
    const bright = tint(baseColor, state.theme.dark ? 0.06 : 0.12)
    const shade = tint(baseColor, state.theme.dark ? -0.46 : -0.16)
    if (!bright || !shade) return // Preserve caller-owned CanvasGradient/CanvasPattern.

    if (kind === 'arc') {
      const geometry = element.getProps(['x', 'y', 'innerRadius', 'outerRadius'], true)
      const { x, y, innerRadius, outerRadius } = geometry as unknown as {
        x: number; y: number; innerRadius: number; outerRadius: number
      }
      if (!finite(x, y, innerRadius, outerRadius) || outerRadius <= innerRadius) return
      options.backgroundColor = state.cache.get(`arc|${baseColor}|${x}|${y}|${innerRadius}|${outerRadius}`, () => {
        const gradient = ctx.createRadialGradient(x, y, Math.max(0, innerRadius), x, y, outerRadius)
        gradient.addColorStop(0, shade)
        gradient.addColorStop(0.68, tint(baseColor, state.theme.dark ? -0.22 : -0.04)!)
        gradient.addColorStop(0.94, tint(baseColor, state.theme.dark ? -0.12 : 0.02)!)
        gradient.addColorStop(0.985, bright)
        gradient.addColorStop(1, tint(baseColor, state.theme.dark ? -0.02 : 0.04)!)
        return gradient
      })
      options.borderColor = state.theme.surface
      options.borderWidth = 1.5
      options.borderAlign = 'inner'
      // Dataset-level hoverOffset takes precedence over global defaults in Chart.js.
      // Gate only the resolved element so reduced motion also covers explicit offsets.
      if (!state.motionEnabled) options.offset = 0
    } else if (kind === 'bar') {
      const geometry = element.getProps(['x', 'y', 'base', 'horizontal'], true)
      const { x, y, base, horizontal } = geometry as unknown as {
        x: number; y: number; base: number; horizontal: boolean
      }
      const tip = horizontal ? x : y
      if (!finite(x, y, base) || tip === base) return
      options.backgroundColor = state.cache.get(`bar|${baseColor}|${horizontal}|${tip}|${base}`, () => {
        // Tip/base orientation also covers negative values and horizontal bars.
        const gradient = horizontal
          ? ctx.createLinearGradient(tip, 0, base, 0)
          : ctx.createLinearGradient(0, tip, 0, base)
        gradient.addColorStop(0, bright)
        gradient.addColorStop(0.3, tint(baseColor, state.theme.dark ? -0.16 : -0.02)!)
        gradient.addColorStop(1, shade)
        return gradient
      })
      options.borderColor = tint(baseColor, state.theme.dark ? 0.08 : 0.16, 0.85)
      options.borderWidth = 1
      options.borderRadius = typeof source.borderRadius === 'number' ? Math.max(5, source.borderRadius) : source.borderRadius ?? 5
    } else if (kind === 'line') {
      options.borderColor = tint(baseColor, 0)!
      options.backgroundColor = state.cache.get(`line|${baseColor}|${chartArea.top}|${chartArea.bottom}`, () => {
        const gradient = ctx.createLinearGradient(0, chartArea.top, 0, chartArea.bottom)
        gradient.addColorStop(0, tint(baseColor, state.theme.dark ? -0.18 : -0.04, state.theme.dark ? 0.27 : 0.19)!)
        gradient.addColorStop(1, tint(baseColor, 0, 0.015)!)
        return gradient
      })
    } else {
      options.borderColor = tint(baseColor, 0)!
      options.backgroundColor = state.theme.surface
      if (element.active) {
        options.radius = Math.max(4, Number(source.radius) || 0)
        options.borderWidth = 2
      }
    }
    element.options = options
    state.elements.set(element, {
      source, applied: options, observed,
      observedSnapshot: snapshot(observed), appliedSnapshot: snapshot(options), active: element.active
    })
  }

  if (meta.type === 'line') {
    if (meta.dataset) apply(meta.dataset, 'line')
    meta.data.forEach(element => apply(element, 'point'))
  } else if (['doughnut', 'pie', 'polarArea'].includes(meta.type)) {
    meta.data.forEach(element => apply(element, 'arc'))
  } else if (meta.type === 'bar') {
    meta.data.forEach(element => apply(element, 'bar'))
  }
}

function restoreElements(chart: Chart, state: ChartMaterialState): void {
  chart.data.datasets.forEach((_dataset, index) => {
    const meta = chart.getDatasetMeta(index)
    for (const element of [...meta.data, ...(meta.dataset ? [meta.dataset] : [])]) {
      const material = state.elements.get(element)
      if (material?.applied === element.options) element.options = material.source
    }
  })
  state.elements = new WeakMap()
}

function hideTooltip(chart: Chart, state: ChartMaterialState): void {
  if (!state.tooltip || state.tooltip.dataset.visible !== 'true') return
  state.tooltip.dataset.visible = 'false'
  state.signature = ''
  if (state.previousDescription === null) chart.canvas.removeAttribute('aria-describedby')
  else chart.canvas.setAttribute('aria-describedby', state.previousDescription)
}

let tooltipId = 0

/** Render only Chart.js's formatted model; callbacks and multi-axis units stay intact. */
export function renderGlassTooltip(chart: Chart, model: TooltipModel<'bar'>, state: Pick<
  ChartMaterialState, 'tooltip' | 'previousDescription' | 'signature'
>): HTMLDivElement | null {
  if (!model.opacity || !model.body?.length) {
    if (state.tooltip) state.tooltip.dataset.visible = 'false'
    if (state.previousDescription === null) chart.canvas.removeAttribute('aria-describedby')
    else chart.canvas.setAttribute('aria-describedby', state.previousDescription)
    state.signature = ''
    return state.tooltip
  }
  const signature = JSON.stringify([
    model.title, model.beforeBody, model.body, model.afterBody, model.footer,
    model.labelColors, model.caretX, model.caretY, chart.width, chart.height
  ])
  if (state.tooltip?.dataset.visible === 'true' && state.signature === signature) return state.tooltip
  state.signature = signature
  const doc = chart.canvas.ownerDocument
  if (!state.tooltip) {
    const tooltip = doc.createElement('div')
    tooltip.className = 'glass-chart-tooltip'
    tooltip.id = `glass-chart-tooltip-${++tooltipId}`
    tooltip.setAttribute('role', 'tooltip')
    // Body-mounted tooltips must sit above their own dialog, while page tooltips
    // stay below the normal modal layer so a newly opened dialog covers them.
    const dialog = chart.canvas.closest<HTMLElement>('[role="dialog"]')
    const dialogLayer = dialog ? Number.parseInt(getComputedStyle(dialog).zIndex, 10) : Number.NaN
    tooltip.style.zIndex = String(Number.isFinite(dialogLayer) ? dialogLayer + 1 : 45)
    doc.body.appendChild(tooltip)
    state.tooltip = tooltip
  }
  const tooltip = state.tooltip
  const content = doc.createDocumentFragment()
  const appendLines = (lines: string[] | undefined, className: string, swatch?: unknown) => {
    for (const line of lines ?? []) {
      const row = doc.createElement('div')
      row.className = className
      if (typeof swatch === 'string' && tint(swatch, 0)) {
        const marker = doc.createElement('span')
        marker.className = 'glass-chart-tooltip__swatch'
        marker.style.backgroundColor = swatch
        marker.setAttribute('aria-hidden', 'true')
        row.appendChild(marker)
      }
      const label = doc.createElement('span')
      label.textContent = line
      row.appendChild(label)
      content.appendChild(row)
    }
  }
  appendLines(model.title, 'glass-chart-tooltip__title')
  appendLines(model.beforeBody, 'glass-chart-tooltip__text')
  model.body.forEach((body, index) => {
    appendLines(body.before, 'glass-chart-tooltip__text')
    appendLines(body.lines, 'glass-chart-tooltip__row', model.labelColors?.[index]?.borderColor)
    appendLines(body.after, 'glass-chart-tooltip__text')
  })
  appendLines(model.afterBody, 'glass-chart-tooltip__text')
  appendLines(model.footer, 'glass-chart-tooltip__footer')
  tooltip.replaceChildren(content)
  tooltip.dataset.visible = 'true'
  chart.canvas.setAttribute('aria-describedby', [state.previousDescription, tooltip.id].filter(Boolean).join(' '))

  const canvasRect = chart.canvas.getBoundingClientRect()
  const width = tooltip.offsetWidth
  const height = tooltip.offsetHeight
  const view = doc.defaultView!
  const caretX = canvasRect.left + model.caretX * (canvasRect.width / (chart.width || 1))
  const caretY = canvasRect.top + model.caretY * (canvasRect.height / (chart.height || 1))
  const left = Math.max(8, Math.min(caretX + 14, view.innerWidth - width - 8))
  const top = Math.max(8, Math.min(caretY - height / 2, view.innerHeight - height - 8))
  tooltip.style.left = `${Math.round(left)}px`
  tooltip.style.top = `${Math.round(top)}px`
  return tooltip
}

export function createGlassChartMaterial(options: GlassChartMaterialOptions) {
  const states = new WeakMap<Chart, ChartMaterialState>()
  const charts = new Set<Chart>()

  const ensure = (chart: Chart): ChartMaterialState => {
    const existing = states.get(chart)
    if (existing) return existing
    const state: ChartMaterialState = {
      theme: { key: '', surface: '', highlight: '', dark: false },
      cache: new ChartGradientCache(),
      elements: new WeakMap(),
      tooltip: null,
      previousDescription: chart.canvas.getAttribute('aria-describedby'),
      visible: true,
      updated: false,
      motionEnabled: false,
    }
    states.set(chart, state)
    charts.add(chart)
    options.onAttach?.(chart)
    return state
  }

  const ownsTooltip = (chart: Chart) => {
    const tooltip = chart.options.plugins?.tooltip
    return Boolean(tooltip && tooltip.enabled !== false && !tooltip.external)
  }

  const updateTooltip = (chart: Chart) => {
    const state = ensure(chart)
    const tooltip = chart.tooltip
    if (!tooltip || !ownsTooltip(chart)) {
      hideTooltip(chart, state)
      return
    }
    const active = tooltip.getActiveElements()
    const model = {
      ...tooltip,
      opacity: active.length && state.visible && !chart.canvas.ownerDocument.hidden ? 1 : 0,
      labelColors: tooltip.labelColors?.map((label, index) => {
        const point = tooltip.dataPoints?.[index]
        const element = point && chart.getDatasetMeta(point.datasetIndex).data[point.dataIndex]
        const original = element && state.elements.get(element)?.source
        // Keep custom callback label colors. Gradients use the original same-series hue.
        const dataSet = point && chart.data.datasets[point.datasetIndex]
        const customColor = chart.config?.options?.plugins?.tooltip?.callbacks?.labelColor || dataSet?.tooltip?.callbacks?.labelColor
        const series = point && chart.getDatasetMeta(point.datasetIndex).type === 'line'
          ? dataSet?.borderColor ?? dataSet?.backgroundColor
          : dataSet?.backgroundColor ?? dataSet?.borderColor
        const seriesColor = Array.isArray(series) && point ? series[point.dataIndex] : series
        const rawColor = customColor
          ? typeof label.backgroundColor === 'string' ? label.backgroundColor : label.borderColor
          : typeof seriesColor === 'string' ? seriesColor : original?.backgroundColor ?? original?.borderColor ?? label.backgroundColor ?? label.borderColor
        return { ...label, borderColor: rawColor }
      })
    } as TooltipModel<'bar'>
    renderGlassTooltip(chart, model, state)
  }

  const configureMotion = (chart: Chart, state: ChartMaterialState) => {
    const motionEnabled = options.motionAllowed() && state.visible
    const duration = motionEnabled
      ? state.updated ? options.realtime ? 0 : 160 : 480
      : 0
    // Resolved Chart.js options are proxies whose descriptors cannot safely be spread.
    // Only clone raw config branches, then install them through the public setter.
    const rawOptions = chart.config?.options ?? chart.options
    const current = rawOptions.animation
    state.motionEnabled = motionEnabled && current !== false
    const configuredOffset = rawOptions.elements?.arc?.hoverOffset
    if (configuredOffset !== state.managedHoverOffset) state.requestedHoverOffset = configuredOffset
    const hoverOffset = motionEnabled && current !== false ? state.requestedHoverOffset ?? 5 : 0
    chart.options.elements = {
      ...rawOptions.elements,
      arc: { ...rawOptions.elements?.arc, hoverOffset: hoverOffset as number }
    }
    state.managedHoverOffset = hoverOffset
    // Realtime consumers may deliberately disable all animations in their options.
    if (current === false) return
    chart.options.animation = { ...(current || {}), duration, easing: 'easeOutQuart' }
    chart.options.transitions = {
      ...rawOptions.transitions,
      active: {
        ...rawOptions.transitions?.active,
        animation: { ...rawOptions.transitions?.active?.animation, duration: motionEnabled ? 140 : 0 }
      },
      show: {
        ...rawOptions.transitions?.show,
        animation: { ...rawOptions.transitions?.show?.animation, duration: Math.min(duration, 160) }
      },
      hide: {
        ...rawOptions.transitions?.hide,
        animation: { ...rawOptions.transitions?.hide?.animation, duration: Math.min(duration, 160) }
      }
    }
  }

  const detach = (chart: Chart) => {
    const state = states.get(chart)
    if (!state) return
    restoreElements(chart, state)
    hideTooltip(chart, state)
    state.tooltip?.remove()
    states.delete(chart)
    charts.delete(chart)
    options.onDetach?.(chart)
    if (!charts.size) options.onActiveIndex(null)
  }

  const plugin: Plugin = {
    id: 'modurelayGlassMaterial',
    beforeInit(chart) {
      const state = ensure(chart)
      configureMotion(chart, state)
    },
    beforeUpdate(chart) {
      const state = ensure(chart)
      restoreElements(chart, state)
      state.theme = readTheme(chart)
      state.cache.reset(`${chart.width}|${chart.height}|${chart.currentDevicePixelRatio}|${state.theme.key}`)
      configureMotion(chart, state)
    },
    afterDatasetUpdate(chart, { meta }) {
      materialize(chart, meta, ensure(chart))
    },
    beforeDatasetsDraw(chart) {
      const state = ensure(chart)
      chart.data.datasets.forEach((_dataset, index) => materialize(chart, chart.getDatasetMeta(index), state))
    },
    afterUpdate(chart) {
      ensure(chart).updated = true
    },
    afterEvent(chart, { event }) {
      options.onActiveIndex(event.type === 'mouseout' ? null : chart.getActiveElements()[0]?.index ?? null)
      updateTooltip(chart)
    },
    beforeTooltipDraw(chart) {
      if (ownsTooltip(chart)) return false
    },
    afterDraw: updateTooltip,
    beforeDestroy: detach,
    afterDestroy: detach,
    stop: detach
  }

  return {
    plugin,
    setVisible(chart: Chart, visible: boolean) {
      const state = states.get(chart)
      if (!state || state.visible === visible) return
      state.visible = visible
      if (!visible) hideTooltip(chart, state)
      chart.stop()
      // Reconfigure hover/motion on re-entry without replaying the initial animation.
      chart.update('none')
    },
    refresh() {
      charts.forEach(chart => {
        const state = states.get(chart)!
        if (!options.motionAllowed()) hideTooltip(chart, state)
        chart.stop()
        chart.update('none')
      })
    },
    hideTooltips() {
      options.onActiveIndex(null)
      charts.forEach(chart => hideTooltip(chart, states.get(chart)!))
    },
    setActiveIndex(index: number | null) {
      options.onActiveIndex(index)
      charts.forEach(chart => {
        const active: Pick<ActiveElement, 'datasetIndex' | 'index'>[] = []
        if (index !== null && Number.isInteger(index) && index >= 0) {
          chart.data.datasets.forEach((_dataset, datasetIndex) => {
            if (chart.isDatasetVisible(datasetIndex) && chart.getDatasetMeta(datasetIndex).data[index]) {
              active.push({ datasetIndex, index })
            }
          })
        }
        chart.setActiveElements(active)
        if (!active.length) {
          chart.tooltip?.setActiveElements([], { x: 0, y: 0 })
          hideTooltip(chart, ensure(chart))
        } else {
          const { datasetIndex, index: dataIndex } = active[0]
          const element = chart.getDatasetMeta(datasetIndex).data[dataIndex]
          const position = element.tooltipPosition(true)
          chart.tooltip?.setActiveElements(active, position)
        }
        // render() starts native hover animation queues; draw() alone leaves them idle.
        chart.render()
      })
    },
    destroy() {
      Array.from(charts).forEach(detach)
    }
  }
}
