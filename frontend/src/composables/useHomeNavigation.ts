import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { getReducedMotionQuery, listenToMediaQuery } from '@/utils/mediaQuery'

const SECTION_IDS = new Set(['home', 'models', 'about', 'canvas', 'relay', 'plans', 'enterprise', 'contact'])
const COLLAPSE_DURATION = 560

/** Scroll feedback for the official homepage; custom homepage modes opt out. */
export function useHomeNavigation(root: Ref<HTMLElement | null>, enabled: Readonly<Ref<boolean>>) {
  const compact = ref(false)
  // Keep the previous public API while navigation remains visible at every scroll position.
  const hidden = computed(() => false)
  const collapse = ref(0)
  const activeSection = ref('home')
  const progress = ref(0)

  let mounted = false
  let listening = false
  let frame = 0
  let reducedMotion = false
  let media: MediaQueryList | null = null
  let stopMedia: (() => void) | undefined
  let resizeObserver: ResizeObserver | undefined
  let observedRoot: HTMLElement | null = null
  let readScroll = true
  let measureNavigation = true
  let collapseFrom = 0
  let collapseTarget = 0
  let collapseStarted: number | null = null

  function measure() {
    const element = root.value
    const inner = element?.querySelector<HTMLElement>('.prism-header-inner')
    if (!element || !inner) return
    const width = inner.getBoundingClientRect().width
    const brandWidth = inner.querySelector('.prism-brand')?.getBoundingClientRect().width ?? 0
    const navWidth = inner.querySelector('.prism-nav')?.getBoundingClientRect().width ?? 0
    const actionsWidth = inner.querySelector('.prism-header-actions')?.getBoundingClientRect().width ?? 0
    const style = window.getComputedStyle(inner)
    const padding = parseFloat(style.paddingLeft) || 18
    const gap = parseFloat(style.columnGap) || 24
    // Keep the text grid unchanged. Only use free space beside its two edge
    // groups, so longer translations or custom branding never collide.
    const freeEdge = (width - navWidth) / 2 - Math.max(brandWidth, actionsWidth) - gap - padding
    const inset = window.innerWidth > 1080
      ? Math.max(0, Math.min((width - 1160) / 2, freeEdge))
      : 0
    element.style.setProperty('--nav-inline-inset', `${inset}px`)
    element.style.setProperty('--nav-compact-scale', String(width > 0 ? 1 - inset * 2 / width : 1))
  }

  function read() {
    const element = root.value
    if (!element) return 0
    const viewport = window.innerHeight
    const scrollRange = Math.max(0, document.documentElement.scrollHeight - viewport)
    const y = Math.min(scrollRange, Math.max(0, window.scrollY))
    if (y > 48) compact.value = true
    else if (y <= 32) compact.value = false
    progress.value = scrollRange > 0 ? y / scrollRange : 0

    const sections = Array.from(
      element.querySelectorAll<HTMLElement>('[data-home-section]')
    ).filter((section) => SECTION_IDS.has(section.id))
    let current = 'home'
    for (const section of sections) {
      if (section.getBoundingClientRect().top <= viewport * 0.35) current = section.id
    }
    // A short final section may never reach the reading line above the footer.
    if (scrollRange > 0 && y >= scrollRange - 2 && sections.length > 0) {
      current = sections[sections.length - 1].id
    }
    activeSection.value = current
    return reducedMotion ? Number(compact.value) : Math.min(1, y / 160)
  }

  function advanceCollapse(time: number) {
    if (collapseStarted === null) return
    const elapsed = Math.min(1, Math.max(0, (time - collapseStarted) / COLLAPSE_DURATION))
    const eased = 1 - (1 - elapsed) ** 3
    collapse.value = collapseFrom + (collapseTarget - collapseFrom) * eased
    if (elapsed === 1) collapseStarted = null
  }

  function update(time: number) {
    frame = 0
    if (!listening || !root.value) return
    advanceCollapse(time)
    if (measureNavigation) {
      measureNavigation = false
      measure()
    }
    if (readScroll) {
      readScroll = false
      const target = read()
      if (reducedMotion) {
        collapse.value = target
        collapseTarget = target
        collapseStarted = null
      } else if (target !== collapseTarget) {
        // Retarget from the rendered value, including a mid-flight reversal.
        collapseFrom = collapse.value
        collapseTarget = target
        collapseStarted = time
      }
    }
    if (collapseStarted !== null) requestFrame()
  }

  function requestFrame() {
    if (listening && !frame) frame = window.requestAnimationFrame(update)
  }

  function schedule() {
    readScroll = true
    requestFrame()
  }

  function handleResize() {
    measureNavigation = true
    schedule()
  }

  function reveal() {
    schedule()
  }

  function handleMotionChange() {
    reducedMotion = media?.matches ?? false
    schedule()
  }

  function stop() {
    if (frame) window.cancelAnimationFrame(frame)
    frame = 0
    if (listening) {
      window.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', handleResize)
      stopMedia?.()
    }
    resizeObserver?.disconnect()
    resizeObserver = undefined
    observedRoot?.style.removeProperty('--nav-inline-inset')
    observedRoot?.style.removeProperty('--nav-compact-scale')
    observedRoot = null
    listening = false
    media = null
    stopMedia = undefined
    compact.value = false
    collapse.value = 0
    collapseFrom = 0
    collapseTarget = 0
    collapseStarted = null
    readScroll = true
    measureNavigation = true
    activeSection.value = 'home'
    progress.value = 0
  }

  function sync() {
    if (!mounted) return
    if (!enabled.value || !root.value) {
      stop()
      return
    }
    if (listening && observedRoot !== root.value) stop()
    if (!listening) {
      media = getReducedMotionQuery()
      reducedMotion = media?.matches ?? true
      stopMedia = listenToMediaQuery(media, handleMotionChange)
      listening = true
      observedRoot = root.value
      window.addEventListener('scroll', schedule, { passive: true })
      window.addEventListener('resize', handleResize, { passive: true })
      if (typeof ResizeObserver !== 'undefined') {
        resizeObserver = new ResizeObserver(handleResize)
        root.value.querySelectorAll(
          '.prism-header-inner, .prism-header-inner > .prism-brand, ' +
          '.prism-header-inner > .prism-nav, .prism-header-inner > .prism-header-actions'
        ).forEach((element) => resizeObserver?.observe(element))
      }
    }
    schedule()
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

  return { compact, hidden, collapse, activeSection, progress, reveal }
}
