import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

type OptionalConnection = {
  saveData?: boolean
  addEventListener?: (name: string, listener: () => void) => void
  removeEventListener?: (name: string, listener: () => void) => void
}

/** Small, visibility-bound homepage demonstrations; no frame loop or network work. */
export function useHomeAutoplay(
  root: Ref<HTMLElement | null>,
  count: Readonly<Ref<number>> | number,
  interval = 5200,
  suspended?: Readonly<Ref<boolean>>
) {
  const activeIndex = ref(0)
  const cycle = ref(0)
  const hovered = ref(false)
  const focused = ref(false)
  const mounted = ref(false)
  const visible = ref(false)
  const pageVisible = ref(false)
  const reducedMotion = ref(true)
  const savingData = ref(false)
  const sceneCount = computed(() => {
    const value = typeof count === 'number' ? count : count.value
    return Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0
  })
  const motionEnabled = computed(
    () => mounted.value && visible.value && pageVisible.value && !reducedMotion.value && !savingData.value
  )
  const isPlaying = computed(
    () => motionEnabled.value && sceneCount.value > 1 && !hovered.value && !focused.value && !suspended?.value
  )
  const delay = Number.isFinite(interval) && interval > 0 ? interval : 5200
  let timer: number | undefined
  let observer: IntersectionObserver | undefined
  let observed: HTMLElement | null = null
  let media: MediaQueryList | null = null
  let stopMedia: (() => void) | undefined
  let connection: OptionalConnection | undefined
  let observingGeneration = 0

  function stopTimer() {
    if (timer !== undefined) window.clearTimeout(timer)
    timer = undefined
  }

  function scheduleNext() {
    stopTimer()
    if (!isPlaying.value) return
    cycle.value += 1
    timer = window.setTimeout(() => {
      timer = undefined
      if (!isPlaying.value) return
      activeIndex.value = (activeIndex.value + 1) % sceneCount.value
      scheduleNext()
    }, delay)
  }

  function select(index: number) {
    if (!Number.isInteger(index) || index < 0 || index >= sceneCount.value) return
    activeIndex.value = index
    scheduleNext()
  }

  function onPointerEnter(event: PointerEvent) {
    if (event.pointerType !== 'touch') hovered.value = true
  }

  function onFocusOut(event: FocusEvent) {
    const next = event.relatedTarget
    if (!(next instanceof Node) || !root.value?.contains(next)) focused.value = false
  }

  function onVisibilityChange() {
    pageVisible.value = document.visibilityState !== 'hidden'
  }

  function onMotionChange() {
    reducedMotion.value = media?.matches ?? true
  }

  function onConnectionChange() {
    savingData.value = connection?.saveData === true
  }

  function observeRoot() {
    if (!mounted.value || observed === root.value) return
    observingGeneration += 1
    const generation = observingGeneration
    observer?.disconnect()
    observer = undefined
    observed = root.value
    visible.value = false
    if (!observed || typeof IntersectionObserver !== 'function') return
    observer = new IntersectionObserver(entries => {
      if (mounted.value && generation === observingGeneration) {
        visible.value = entries.some(entry => entry.isIntersecting)
      }
    }, { threshold: 0.1 })
    observer.observe(observed)
  }

  watch(isPlaying, scheduleNext, { flush: 'sync' })
  watch(sceneCount, () => {
    if (activeIndex.value >= sceneCount.value) activeIndex.value = Math.max(0, sceneCount.value - 1)
    scheduleNext()
  }, { flush: 'sync' })
  watch(root, observeRoot, { flush: 'post' })

  onMounted(() => {
    media = getReducedMotionQuery()
    onMotionChange()
    stopMedia = listenToMediaQuery(media, onMotionChange)
    connection = (navigator as Navigator & { connection?: OptionalConnection }).connection
    onConnectionChange()
    connection?.addEventListener?.('change', onConnectionChange)
    onVisibilityChange()
    document.addEventListener('visibilitychange', onVisibilityChange)
    mounted.value = true
    observeRoot()
  })

  onBeforeUnmount(() => {
    mounted.value = false
    observingGeneration += 1
    stopTimer()
    observer?.disconnect()
    stopMedia?.()
    connection?.removeEventListener?.('change', onConnectionChange)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })

  return { activeIndex, cycle, motionEnabled, isPlaying, hovered, focused, select, onPointerEnter, onFocusOut }
}
