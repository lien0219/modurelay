import { onBeforeUnmount, ref, watch, type WatchSource } from 'vue'

/** Serial polling with cancellation and generation checks for late responses. */
export function useVisibilityPolling<T>(options: {
  active: () => boolean
  interval: () => number
  request: (signal: AbortSignal) => Promise<T>
  receive: (result: T) => void
  failed?: () => void
  resetKey?: WatchSource
}) {
  const busy = ref(false)
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let controller: AbortController | undefined
  let disposed = false
  function cancel() {
    generation++
    clearTimeout(timer)
    controller?.abort()
    busy.value = false
  }
  async function refresh() {
    cancel()
    if (disposed || !options.active() || document.hidden) return
    const current = generation
    controller = new AbortController()
    busy.value = true
    try {
      const result = await options.request(controller.signal)
      if (current === generation && !disposed) options.receive(result)
    } catch {
      if (current === generation && !disposed) options.failed?.()
    } finally {
      if (current === generation && !disposed) {
        busy.value = false
        if (options.active() && !document.hidden) timer = setTimeout(refresh, Math.max(1, Math.min(300, options.interval())) * 1000)
      }
    }
  }
  watch(options.resetKey ? [options.active, options.resetKey] : options.active, () => {
    // Invalidate immediately, but coalesce synchronous draft/config updates.
    cancel()
    const scheduled = generation
    queueMicrotask(() => { if (scheduled === generation && !disposed) void refresh() })
  }, { immediate: true, flush: 'sync' })
  document.addEventListener('visibilitychange', refresh)
  onBeforeUnmount(() => { disposed = true; cancel(); document.removeEventListener('visibilitychange', refresh) })
  return { refresh, cancel, busy }
}
