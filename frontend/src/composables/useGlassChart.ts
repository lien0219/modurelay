import { getCurrentScope, onScopeDispose, readonly, ref } from 'vue'
import type { Chart, Plugin } from 'chart.js'
import { createGlassChartMaterial } from '@/utils/chartMaterial'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'
import '@/styles/chart-material.css'

// Chart.js plugins are invariant in TType because callback contexts include datasets.
// This local plugin only uses common chart/element APIs and supports every controller.
type UniversalChartPlugin = Plugin<'line'> & Plugin<'bar'> & Plugin<'doughnut'> &
  Plugin<'pie'> & Plugin<'radar'> & Plugin<'polarArea'> & Plugin<'scatter'> & Plugin<'bubble'>

/** Local chart materials, native motion and formatted HTML tooltips. No global registration. */
export function useGlassChart(options: { realtime?: boolean } = {}) {
  const activeIndex = ref<number | null>(null)
  const media = getReducedMotionQuery()
  const canvases = new Map<HTMLCanvasElement, Chart>()
  let intersection: IntersectionObserver | undefined
  let themeObserver: MutationObserver | undefined
  let stopMedia: (() => void) | undefined
  let listening = false

  const motionAllowed = () => !media?.matches && typeof document !== 'undefined' && !document.hidden
  const refresh = () => material.refresh()
  // Scrolling only hides the body overlay; it never redraws every canvas per event.
  const hideOnViewportChange = () => material.hideTooltips()

  const stop = () => {
    intersection?.disconnect()
    intersection = undefined
    themeObserver?.disconnect()
    themeObserver = undefined
    stopMedia?.()
    stopMedia = undefined
    if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', refresh)
    if (typeof window !== 'undefined') {
      window.removeEventListener('scroll', hideOnViewportChange, true)
      window.removeEventListener('resize', hideOnViewportChange)
    }
    listening = false
  }

  const material = createGlassChartMaterial({
    ...options,
    motionAllowed,
    onActiveIndex: value => { activeIndex.value = value },
    onAttach(chart) {
      canvases.set(chart.canvas, chart)
      if (!listening) {
        listening = true
        stopMedia = listenToMediaQuery(media, refresh)
        document.addEventListener('visibilitychange', refresh)
        window.addEventListener('scroll', hideOnViewportChange, { passive: true, capture: true })
        window.addEventListener('resize', hideOnViewportChange, { passive: true })
        if (typeof IntersectionObserver !== 'undefined') {
          intersection = new IntersectionObserver(entries => {
            entries.forEach(entry => {
              const target = canvases.get(entry.target as HTMLCanvasElement)
              if (target) material.setVisible(target, entry.isIntersecting)
            })
          })
        }
        if (typeof MutationObserver !== 'undefined') {
          themeObserver = new MutationObserver(refresh)
          themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-theme', 'style'] })
        }
      }
      intersection?.observe(chart.canvas)
    },
    onDetach(chart) {
      intersection?.unobserve(chart.canvas)
      canvases.delete(chart.canvas)
      if (!canvases.size) stop()
    }
  })

  if (getCurrentScope()) {
    onScopeDispose(() => {
      material.destroy()
      stop()
    })
  }

  return {
    glassPlugins: [material.plugin as unknown as UniversalChartPlugin],
    activeIndex: readonly(activeIndex),
    setActiveIndex: material.setActiveIndex
  }
}
