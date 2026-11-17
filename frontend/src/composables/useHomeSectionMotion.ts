import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

/** Optional presentation: content remains readable without observers or WAAPI. */
export function useHomeSectionMotion(
  root: Ref<HTMLElement | null>,
  enabled: Readonly<Ref<boolean>>
) {
  let mounted = false
  let observer: IntersectionObserver | null = null
  let media: MediaQueryList | null = null
  let stopMedia: (() => void) | undefined
  let frame = 0
  let runId = 0
  const animations = new Map<HTMLElement, Animation>()
  const scenes = new Set<HTMLElement>()
  const visibleScenes = new Set<HTMLElement>()

  function updateScenes() {
    frame = 0
    if (!mounted || !observer || document.hidden) return
    const viewport = window.innerHeight
    for (const scene of visibleScenes) {
      const rect = scene.getBoundingClientRect()
      const progress = Math.min(1, Math.max(0, (viewport - rect.top) / (viewport + rect.height)))
      // A small camera movement on the whole preview keeps the real image intact.
      scene.style.setProperty('--scene-rise', ((0.5 - progress) * 20).toFixed(2) + 'px')
    }
  }

  function scheduleScenes() {
    if (mounted && observer && !frame && !document.hidden && visibleScenes.size) {
      frame = window.requestAnimationFrame(updateScenes)
    }
  }

  function stopFrame() {
    if (frame) window.cancelAnimationFrame(frame)
    frame = 0
  }

  function cancelAnimation(element: HTMLElement) {
    const animation = animations.get(element)
    if (!animation) return
    animation.onfinish = null
    animation.cancel()
    animations.delete(element)
  }

  function pauseBackground() {
    if (document.hidden) {
      for (const element of animations.keys()) cancelAnimation(element)
      stopFrame()
    } else {
      scheduleScenes()
    }
  }

  function stop() {
    // Disconnected observers can still have a queued delivery from the old root.
    runId++
    observer?.disconnect()
    observer = null
    stopMedia?.()
    stopMedia = undefined
    media = null
    for (const element of animations.keys()) cancelAnimation(element)
    for (const scene of scenes) scene.style.removeProperty('--scene-rise')
    scenes.clear()
    visibleScenes.clear()
    stopFrame()
    window.removeEventListener('scroll', scheduleScenes)
    window.removeEventListener('resize', scheduleScenes)
    document.removeEventListener('visibilitychange', pauseBackground)
  }

  function sync() {
    stop()
    if (!mounted || !enabled.value || !root.value) return
    media = getReducedMotionQuery()
    stopMedia = listenToMediaQuery(media, sync)
    if (!media || media.matches || typeof IntersectionObserver === 'undefined') return
    const currentRun = runId
    const elementRoot = root.value
    const revealed = new WeakSet<Element>()
    observer = new IntersectionObserver(
      (entries) => {
        if (!mounted || !enabled.value || currentRun !== runId || root.value !== elementRoot) return
        for (const entry of entries) {
          const element = entry.target as HTMLElement
          if (element.hasAttribute('data-home-scene')) {
            if (entry.isIntersecting) visibleScenes.add(element)
            else {
              visibleScenes.delete(element)
              element.style.removeProperty('--scene-rise')
              if (!visibleScenes.size) stopFrame()
            }
            scheduleScenes()
          }
          if (!entry.isIntersecting) cancelAnimation(element)
          if (!entry.isIntersecting || document.hidden || revealed.has(element)) continue
          revealed.add(element)
          if (!element.hasAttribute('data-home-reveal') || typeof element.animate !== 'function')
            continue
          const animation = element.animate(
            [
              { opacity: 0.2, transform: 'translateY(24px)' },
              { opacity: 1, transform: 'translateY(0)' }
            ],
            { duration: 640, easing: 'cubic-bezier(0.2, 0.65, 0.2, 1)' }
          )
          animations.set(element, animation)
          animation.onfinish = () => {
            animation.onfinish = null
            if (animations.get(element) === animation) animations.delete(element)
          }
        }
      },
      { threshold: 0.08 }
    )
    elementRoot
      .querySelectorAll<HTMLElement>('[data-home-reveal], [data-home-scene]')
      .forEach((element) => {
        if (element.hasAttribute('data-home-scene')) scenes.add(element)
        observer?.observe(element)
      })
    window.addEventListener('scroll', scheduleScenes, { passive: true })
    window.addEventListener('resize', scheduleScenes, { passive: true })
    document.addEventListener('visibilitychange', pauseBackground)
  }

  watch([root, enabled], sync, { flush: 'post' })
  onMounted(() => {
    mounted = true
    sync()
  })
  onBeforeUnmount(() => {
    mounted = false
    stop()
  })
}
