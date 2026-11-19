import { computed, onBeforeUnmount, onMounted, ref, watch, type ComputedRef, type Ref, type WatchStopHandle } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

interface DataSaverConnection {
  readonly saveData?: boolean
  addEventListener?: (type: string, listener: EventListener) => void
  removeEventListener?: (type: string, listener: EventListener) => void
}

/** Controls decorative CSS motion only; the outcome-driven lottery animation stays independent. */
export function useActivityAmbience(target: Ref<HTMLElement | null>): { ambienceActive: ComputedRef<boolean> } {
  const mounted = ref(false)
  const documentVisible = ref(false)
  const inViewport = ref(false)
  const reducedMotion = ref(false)
  const saveData = ref(false)
  let observer: IntersectionObserver | undefined
  let observationGeneration = 0
  let stopTarget: WatchStopHandle | undefined
  let stopMedia: (() => void) | undefined
  let connection: DataSaverConnection | undefined

  const updateVisibility = () => { documentVisible.value = !document.hidden }
  const updateSaveData = () => { saveData.value = connection?.saveData === true }

  const ambienceActive = computed(() => mounted.value
    && Boolean(target.value)
    && documentVisible.value
    && inViewport.value
    && !reducedMotion.value
    && !saveData.value)

  onMounted(() => {
    mounted.value = true
    updateVisibility()
    document.addEventListener('visibilitychange', updateVisibility)

    const media = getReducedMotionQuery()
    const updateMotion = () => { reducedMotion.value = media?.matches ?? false }
    updateMotion()
    stopMedia = listenToMediaQuery(media, updateMotion)

    connection = (navigator as Navigator & { connection?: DataSaverConnection }).connection
    updateSaveData()
    connection?.addEventListener?.('change', updateSaveData)

    stopTarget = watch(target, (element) => {
      const generation = ++observationGeneration
      observer?.disconnect()
      observer = undefined
      inViewport.value = false
      // Older browsers retain the static presentation without scroll polling or layout reads.
      if (!element || typeof IntersectionObserver === 'undefined') return
      try {
        observer = new IntersectionObserver((entries) => {
          if (!mounted.value || generation !== observationGeneration) return
          for (let index = entries.length - 1; index >= 0; index -= 1) {
            const entry = entries[index]
            if (entry.target !== element) continue
            inViewport.value = entry.isIntersecting
            break
          }
        })
        observer.observe(element)
      } catch {
        observer?.disconnect()
        observer = undefined
      }
    }, { immediate: true, flush: 'post' })
  })

  onBeforeUnmount(() => {
    mounted.value = false
    observationGeneration += 1
    stopTarget?.()
    observer?.disconnect()
    observer = undefined
    stopMedia?.()
    document.removeEventListener('visibilitychange', updateVisibility)
    connection?.removeEventListener?.('change', updateSaveData)
    connection = undefined
  })

  return { ambienceActive }
}
