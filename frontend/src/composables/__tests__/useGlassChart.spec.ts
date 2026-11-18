import { effectScope, nextTick } from 'vue'
import type { Chart, Plugin } from 'chart.js'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useGlassChart } from '../useGlassChart'

function mockChart() {
  const canvas = document.createElement('canvas')
  document.body.appendChild(canvas)
  return {
    canvas, width: 500, height: 250, currentDevicePixelRatio: 1,
    data: { labels: ['one'], datasets: [{ data: [3] }] },
    options: { animation: { duration: 480 }, plugins: { tooltip: { enabled: true } } },
    getDatasetMeta: () => ({ type: 'bar', data: [] }),
    stop: vi.fn(), update: vi.fn(), setActiveElements: vi.fn(), draw: vi.fn(), render: vi.fn(),
    getActiveElements: vi.fn(() => [])
  } as unknown as Chart
}

function hook(plugin: Plugin, name: keyof Plugin, chart: Chart, args: unknown = {}) {
  const fn = plugin[name] as ((chart: Chart, args: unknown, options: unknown) => void) | undefined
  fn?.(chart, args, {})
}

afterEach(() => {
  document.body.replaceChildren()
  document.documentElement.className = ''
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('useGlassChart lifecycle', () => {
  it('shares listeners but isolates multiple canvases, and dynamically disables motion', async () => {
    let reduced = false
    let mediaChanged: (() => void) | undefined
    const media = {
      get matches() { return reduced },
      addEventListener: vi.fn((_event, listener) => { mediaChanged = listener }),
      removeEventListener: vi.fn()
    }
    vi.spyOn(window, 'matchMedia').mockReturnValue(media as unknown as MediaQueryList)
    let intersect: IntersectionObserverCallback | undefined
    const observe = vi.fn()
    const unobserve = vi.fn()
    const disconnect = vi.fn()
    vi.stubGlobal('IntersectionObserver', class {
      constructor(callback: IntersectionObserverCallback) { intersect = callback }
      observe = observe
      unobserve = unobserve
      disconnect = disconnect
    })
    const removed = vi.spyOn(document, 'removeEventListener')
    const scope = effectScope()
    const api = scope.run(() => useGlassChart())!
    const first = mockChart()
    const second = mockChart()
    const plugin = api.glassPlugins[0]
    hook(plugin, 'beforeInit', first)
    hook(plugin, 'beforeInit', second)
    hook(plugin, 'beforeUpdate', first)
    hook(plugin, 'beforeUpdate', second)
    expect(media.addEventListener).toHaveBeenCalledTimes(1)
    expect(observe).toHaveBeenCalledTimes(2)
    expect(first.options.animation).toMatchObject({ duration: 480 })

    reduced = true
    mediaChanged?.()
    expect(first.stop).toHaveBeenCalledTimes(1)
    expect(second.stop).toHaveBeenCalledTimes(1)
    hook(plugin, 'beforeUpdate', first)
    hook(plugin, 'beforeUpdate', second)
    expect(first.options.animation).toMatchObject({ duration: 0 })
    expect(second.options.animation).toMatchObject({ duration: 0 })

    reduced = false
    mediaChanged?.()
    intersect?.([{ target: first.canvas, isIntersecting: false } as IntersectionObserverEntry], {} as IntersectionObserver)
    hook(plugin, 'beforeUpdate', first)
    hook(plugin, 'beforeUpdate', second)
    expect(first.options.animation).toMatchObject({ duration: 0 })
    expect(second.options.animation).toMatchObject({ duration: 480 })
    document.documentElement.className = 'dark'
    await nextTick()
    await new Promise(resolve => setTimeout(resolve, 0))
    expect(second.update).toHaveBeenCalledWith('none')

    api.setActiveIndex(null)
    expect(first.setActiveElements).toHaveBeenCalledWith([])
    expect(second.setActiveElements).toHaveBeenCalledWith([])
    vi.mocked(first.draw).mockClear()
    vi.mocked(second.draw).mockClear()
    window.dispatchEvent(new Event('scroll'))
    expect(first.draw).not.toHaveBeenCalled()
    expect(second.draw).not.toHaveBeenCalled()
    scope.stop()
    expect(disconnect).toHaveBeenCalledTimes(1)
    expect(unobserve).toHaveBeenCalledTimes(2)
    expect(media.removeEventListener).toHaveBeenCalledTimes(1)
    expect(removed).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    expect(api.activeIndex.value).toBeNull()
  })

  it('supports legacy WebKit media listeners and preserves updates while hidden', () => {
    let listener: (() => void) | undefined
    const media = {
      matches: false,
      addListener: vi.fn(callback => { listener = callback }),
      removeListener: vi.fn()
    }
    vi.spyOn(window, 'matchMedia').mockReturnValue(media as unknown as MediaQueryList)
    const scope = effectScope()
    const { glassPlugins } = scope.run(() => useGlassChart({ realtime: true }))!
    const chart = mockChart()
    hook(glassPlugins[0], 'beforeInit', chart)
    expect(media.addListener).toHaveBeenCalledTimes(1)
    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    document.dispatchEvent(new Event('visibilitychange'))
    hook(glassPlugins[0], 'beforeUpdate', chart)
    expect(chart.options.animation).toMatchObject({ duration: 0 })
    expect(chart.update).toHaveBeenCalledWith('none')
    listener?.()
    hook(glassPlugins[0], 'afterDestroy', chart)
    expect(media.removeListener).toHaveBeenCalledTimes(1)
    scope.stop()
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
  })
})
