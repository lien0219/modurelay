import { onMounted, onUnmounted, ref, type Ref } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

/**
 * Reactive prefers-reduced-motion preference.
 */
export function usePrefersReducedMotion(): Ref<boolean> {
  const prefersReducedMotion = ref(false)
  let mediaQuery: MediaQueryList | null = null
  let stopMedia: (() => void) | undefined

  const update = () => {
    prefersReducedMotion.value = mediaQuery?.matches ?? false
  }

  onMounted(() => {
    mediaQuery = getReducedMotionQuery()
    if (!mediaQuery) return
    update()
    stopMedia = listenToMediaQuery(mediaQuery, update)
  })

  onUnmounted(() => {
    stopMedia?.()
    mediaQuery = null
  })

  return prefersReducedMotion
}
