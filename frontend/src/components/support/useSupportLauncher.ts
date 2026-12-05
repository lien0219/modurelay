import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, ref, watch, type CSSProperties, type Ref } from 'vue'
import { usePrefersReducedMotion } from '@/composables/usePrefersReducedMotion'
import { listenToMediaQuery } from '@/utils/mediaQuery'
import { getVisibleViewport } from '@/utils/viewport'

const DESKTOP_POINTER = '(min-width: 1024px) and (any-hover: hover) and (any-pointer: fine)'
const FIRST_PATROL_IDLE_DELAY = 8_000
const IDLE_DELAY = 28_000
const PATROL_COOLDOWN = 120_000
const HOVER_RESUME_DELAY = 600
const SPEECH_DURATION = 3_000
const DRAG_THRESHOLD = 7
const GAP = 10
const QUIET_MODE_KEY = 'modurelay.publicSupport.quietMode'

export type SupportLauncherMode = 'home' | 'auth' | 'console'

type Point = { x: number; y: number }
type Speech = { line: number; below: boolean; alignEnd: boolean }
type Drag = { id: number; start: Point; origin: Point; grip: DOMRect; moved: boolean }

function clamp(value: number, min: number, max: number) {
  return Math.min(Math.max(value, min), Math.max(min, max))
}

function viewportBounds(padding: number) {
  const viewport = getVisibleViewport()
  return {
    left: viewport.left + padding,
    right: viewport.right - padding,
    top: viewport.top + padding,
    bottom: viewport.bottom - padding
  }
}

function keepInView(point: Point, rect: DOMRect): Point {
  const view = viewportBounds(12)
  return {
    x: clamp(point.x, view.left, view.right - rect.width),
    y: clamp(point.y, view.top, view.bottom - rect.height)
  }
}

function positionPanel(anchor: DOMRect): CSSProperties {
  const view = viewportBounds(16)
  const rem = Number.parseFloat(window.getComputedStyle(document.documentElement).fontSize) || 16
  const width = Math.max(1, Math.min(26 * rem, view.right - view.left))
  const height = Math.max(1, view.bottom - view.top)
  const left = clamp(anchor.right - width, view.left, view.right - width)
  const above = Math.max(0, clamp(anchor.top, view.top, view.bottom) - view.top - GAP)
  const below = Math.max(0, view.bottom - clamp(anchor.bottom, view.top, view.bottom) - GAP)
  const canOpenLeft = anchor.left - GAP - view.left >= width
  const canOpenRight = view.right - anchor.right - GAP >= width
  const css: CSSProperties = { right: 'auto', bottom: 'auto', width: `${width}px` }

  // In the middle of a wide viewport, use the side with room instead of
  // reducing the contents to a narrow strip above the launcher.
  if (Math.max(above, below) < Math.min(420, height) && (canOpenLeft || canOpenRight)) {
    const openLeft = canOpenLeft && (!canOpenRight || anchor.left - view.left > view.right - anchor.right)
    const top = clamp(anchor.top - 40, view.top, view.bottom - Math.min(38 * rem, height))
    return {
      ...css, left: `${openLeft ? anchor.left - GAP - width : anchor.right + GAP}px`, top: `${top}px`,
      maxHeight: `min(38rem, ${view.bottom - top}px)`
    }
  }

  // If the anchor would leave too little room for the composer and history,
  // use the available visual viewport instead (including with the keyboard up).
  if (Math.max(above, below) < 340) {
    return { ...css, left: `${left}px`, top: `${view.top}px`, maxHeight: `${height}px` }
  }
  const onTop = above >= below
  const top = onTop
    ? clamp(anchor.top - GAP, view.top, view.bottom)
    : clamp(anchor.bottom + GAP, view.top, view.bottom)
  return {
    ...css, left: `${left}px`, top: `${top}px`, transform: onTop ? 'translateY(-100%)' : undefined,
    maxHeight: `min(38rem, ${onTop ? above : below}px)`
  }
}

function hasVisibleModal(): boolean {
  // The home route deliberately CSS-hides global announcement and compliance
  // overlays without unmounting them or removing their aria-modal attribute.
  return Array.from(document.querySelectorAll<HTMLElement>('[aria-modal="true"]')).some(modal => {
    if (modal.closest('[hidden]') || !modal.getClientRects().length) return false
    const { visibility, opacity } = window.getComputedStyle(modal)
    return visibility !== 'hidden' && visibility !== 'collapse' && opacity !== '0'
  })
}

export function useSupportLauncher(
  dock: Ref<HTMLElement | null>,
  trigger: Ref<HTMLButtonElement | null>,
  isOpen: Ref<boolean>,
  mode: SupportLauncherMode,
  dismissForDrag: () => void
) {
  const reducedMotion = usePrefersReducedMotion()
  const showQuietMode = ref(false)
  const quietMode = ref(false)
  const parkedPosition = shallowRef<Point | null>(null)
  const heldPosition = shallowRef<Point | null>(null)
  const dockRect = shallowRef<DOMRect | null>(null)
  const panelStyle = shallowRef<CSSProperties>()
  const speech = shallowRef<Speech | null>(null)
  const dragging = ref(false)
  const patrolling = ref(false)
  const paused = ref(false)
  const triggerStyle = computed(() => {
    const point = heldPosition.value ?? parkedPosition.value
    const rect = dockRect.value
    return point && rect ? { transform: `translate3d(${point.x - rect.left}px, ${point.y - rect.top}px, 0)` } : undefined
  })

  let drag: Drag | null = null
  let suppressPointerClick = false
  let animation: Animation | undefined
  let patrolTimer: number | undefined
  let hoverResumeTimer: number | undefined
  let speechTimer: number | undefined
  let spokenLines = 0
  let lastActivity = 0
  let nextPatrolAt = 0
  let hasStartedPatrol = false
  let stopMedia: (() => void) | undefined
  let observer: ResizeObserver | undefined
  let observedViewport: VisualViewport | null

  function measureDock() {
    const rect = dock.value?.getBoundingClientRect() ?? null
    dockRect.value = rect
    if (!rect) return
    if (parkedPosition.value) parkedPosition.value = keepInView(parkedPosition.value, rect)
    if (heldPosition.value) heldPosition.value = keepInView(heldPosition.value, rect)
  }

  function refreshPanel() {
    if (isOpen.value && trigger.value) panelStyle.value = positionPanel(trigger.value.getBoundingClientRect())
  }

  function clearSpeech() {
    window.clearTimeout(speechTimer)
    speech.value = null
  }

  function showSpeech(point: Point, rect: DOMRect) {
    const viewport = getVisibleViewport()
    speech.value = {
      line: spokenLines++,
      below: point.y - viewport.top < 84,
      alignEnd: point.x + rect.width / 2 > viewport.left + viewport.width / 2
    }
    speechTimer = window.setTimeout(clearSpeech, SPEECH_DURATION)
  }

  function stopPatrol() {
    window.clearTimeout(hoverResumeTimer)
    if (!animation) return
    animation.onfinish = null
    animation.cancel()
    animation = undefined
    patrolling.value = false
    paused.value = false
  }

  // A click or drag starts at the currently painted position, but an
  // interrupted patrol does not replace the user's chosen resting point.
  function holdPatrol(rect: DOMRect) {
    if (!animation) return
    heldPosition.value = keepInView({ x: rect.left, y: rect.top }, rect)
    stopPatrol()
  }

  function readQuietMode() {
    try {
      quietMode.value = window.localStorage.getItem(QUIET_MODE_KEY) === '1'
    } catch {
      // Keep the in-memory preference if storage is unavailable.
    }
  }

  function setQuietMode(enabled: boolean) {
    quietMode.value = enabled
    try {
      if (enabled) window.localStorage.setItem(QUIET_MODE_KEY, '1')
      else window.localStorage.removeItem(QUIET_MODE_KEY)
    } catch {
      // The switch still applies for this visit.
    }
  }

  function syncQuietMode(event: StorageEvent) {
    if (event.key === QUIET_MODE_KEY || event.key === null) readQuietMode()
  }

  function canPatrol() {
    return showQuietMode.value && !quietMode.value && !reducedMotion.value &&
      !document.hidden && !drag && !isOpen.value
  }

  function waitForPatrol() {
    const idleDelay = hasStartedPatrol ? IDLE_DELAY : FIRST_PATROL_IDLE_DELAY
    return Math.max(nextPatrolAt, lastActivity + idleDelay) - Date.now()
  }

  function schedulePatrol() {
    window.clearTimeout(patrolTimer)
    if (!canPatrol() || animation) return
    patrolTimer = window.setTimeout(startPatrol, Math.max(1, waitForPatrol()))
  }

  function finishPatrol(point: Point, rect: DOMRect) {
    animation = undefined
    patrolling.value = false
    paused.value = false
    nextPatrolAt = Date.now() + PATROL_COOLDOWN
    if (canPatrol() && !hasVisibleModal()) showSpeech(point, rect)
    schedulePatrol()
  }

  function startPatrol() {
    if (!canPatrol()) return
    if (waitForPatrol() > 0) return schedulePatrol()
    if (hasVisibleModal()) {
      markActivity()
      return schedulePatrol()
    }
    const button = trigger.value
    measureDock()
    const rect = dockRect.value
    if (!button || !rect) return
    const point = parkedPosition.value ?? { x: rect.left, y: rect.top }
    heldPosition.value = null
    const view = viewportBounds(12)
    const above = point.y - view.top
    const below = view.bottom - point.y - rect.height
    const distance = above >= 32 ? -Math.min(96, above) : Math.min(96, below)
    hasStartedPatrol = true
    if (Math.abs(distance) < 32 || typeof button.animate !== 'function') {
      finishPatrol(point, rect)
      return
    }

    const transform = (offset: number) => `translate3d(${point.x - rect.left}px, ${point.y - rect.top + offset}px, 0)`
    patrolling.value = true
    animation = button.animate([
      { transform: transform(0), offset: 0, easing: 'ease-in-out' },
      { transform: transform(distance), offset: 0.38 },
      { transform: transform(distance), offset: 0.63, easing: 'ease-in-out' },
      { transform: transform(0), offset: 1 }
    ], { duration: 2600 })
    animation.onfinish = () => finishPatrol(point, rect)
  }

  function markActivity() {
    lastActivity = Date.now()
  }

  function interruptPatrol() {
    markActivity()
    stopPatrol()
    clearSpeech()
    schedulePatrol()
  }

  function onPointerDown(event: PointerEvent) {
    if (mode === 'auth' || event.button !== 0 || !event.isPrimary || drag || !trigger.value) return
    markActivity()
    suppressPointerClick = false
    const grip = trigger.value.getBoundingClientRect()
    holdPatrol(grip)
    clearSpeech()
    measureDock()
    drag = { id: event.pointerId, start: { x: event.clientX, y: event.clientY }, origin: { x: grip.left, y: grip.top }, grip, moved: false }
    window.clearTimeout(patrolTimer)
    trigger.value.setPointerCapture?.(event.pointerId)
  }

  function onPointerMove(event: PointerEvent) {
    if (!drag) {
      // Give a moving pointer time to catch the mascot. A pointer resting
      // over it must not keep the patrol and its closing speech suspended.
      if (animation && event.pointerType === 'mouse') {
        if (!paused.value) {
          animation.pause()
          paused.value = true
        }
        window.clearTimeout(hoverResumeTimer)
        hoverResumeTimer = window.setTimeout(onPointerLeave, HOVER_RESUME_DELAY)
      }
      return
    }
    if (drag.id !== event.pointerId) return
    const dx = event.clientX - drag.start.x
    const dy = event.clientY - drag.start.y
    if (!drag.moved && Math.hypot(dx, dy) < DRAG_THRESHOLD) return
    if (!drag.moved) {
      drag.moved = true
      dragging.value = true
      heldPosition.value = null
      if (isOpen.value) dismissForDrag()
    }
    parkedPosition.value = keepInView({ x: drag.origin.x + dx, y: drag.origin.y + dy }, drag.grip)
  }

  function onPointerLeave() {
    window.clearTimeout(hoverResumeTimer)
    if (!animation || !paused.value) return
    if (!canPatrol()) return stopPatrol()
    paused.value = false
    animation.play()
  }

  function onPointerEnd(event: PointerEvent) {
    if (!drag || drag.id !== event.pointerId) return
    if (event.type === 'pointerup') onPointerMove(event)
    const { moved, id } = drag
    drag = null
    dragging.value = false
    suppressPointerClick = moved
    if (moved) nextPatrolAt = Date.now() + PATROL_COOLDOWN
    if (event.type !== 'pointerup') heldPosition.value = null
    if (trigger.value?.hasPointerCapture?.(id)) trigger.value.releasePointerCapture(id)
    markActivity()
    schedulePatrol()
  }

  function acceptsClick(event: MouseEvent) {
    if (event.detail > 0 && suppressPointerClick) {
      suppressPointerClick = false
      return false
    }
    if (animation && trigger.value) holdPatrol(trigger.value.getBoundingClientRect())
    clearSpeech()
    return true
  }

  function onViewportChange() {
    const wasPatrolling = !!animation
    stopPatrol()
    clearSpeech()
    measureDock()
    void nextTick(refreshPanel)
    if (wasPatrolling) markActivity()
    schedulePatrol()
  }

  function onEligibilityChange() {
    if (!canPatrol()) {
      stopPatrol()
      clearSpeech()
    }
    markActivity()
    schedulePatrol()
  }

  watch(isOpen, (open) => {
    if (open) {
      stopPatrol()
      clearSpeech()
      refreshPanel()
    } else {
      heldPosition.value = null
    }
    markActivity()
    schedulePatrol()
  }, { flush: 'post' })
  watch([reducedMotion, quietMode], onEligibilityChange)

  onMounted(() => {
    measureDock()
    window.addEventListener('resize', onViewportChange, { passive: true })
    observedViewport = window.visualViewport
    observedViewport?.addEventListener('resize', onViewportChange, { passive: true })
    observedViewport?.addEventListener('scroll', onViewportChange, { passive: true })
    if (dock.value && typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(onViewportChange)
      observer.observe(dock.value)
    }
    if (mode === 'auth') return
    const pointerMedia = window.matchMedia?.(DESKTOP_POINTER) ?? null
    const syncDesktop = () => {
      showQuietMode.value = pointerMedia?.matches === true
      onEligibilityChange()
    }
    readQuietMode()
    syncDesktop()
    stopMedia = listenToMediaQuery(pointerMedia, syncDesktop)
    window.addEventListener('storage', syncQuietMode)
    document.addEventListener('visibilitychange', onEligibilityChange)
    // Don't send the mascot back over a control between its pointerdown and click.
    window.addEventListener('pointerdown', markActivity, { passive: true })
    window.addEventListener('click', interruptPatrol, { passive: true })
    window.addEventListener('wheel', interruptPatrol, { passive: true })
    // Console tables and panels scroll independently; their scroll events don't bubble.
    window.addEventListener('scroll', interruptPatrol, { passive: true, capture: true })
    window.addEventListener('keydown', interruptPatrol)
    window.addEventListener('blur', interruptPatrol)
  })

  onBeforeUnmount(() => {
    window.clearTimeout(patrolTimer)
    clearSpeech()
    stopPatrol()
    stopMedia?.()
    observer?.disconnect()
    window.removeEventListener('resize', onViewportChange)
    observedViewport?.removeEventListener('resize', onViewportChange)
    observedViewport?.removeEventListener('scroll', onViewportChange)
    window.removeEventListener('storage', syncQuietMode)
    document.removeEventListener('visibilitychange', onEligibilityChange)
    window.removeEventListener('pointerdown', markActivity)
    window.removeEventListener('click', interruptPatrol)
    window.removeEventListener('wheel', interruptPatrol)
    window.removeEventListener('scroll', interruptPatrol, true)
    window.removeEventListener('keydown', interruptPatrol)
    window.removeEventListener('blur', interruptPatrol)
  })

  return {
    dragging, patrolling, paused, triggerStyle, panelStyle, speech, onPointerDown, onPointerMove,
    onPointerEnd, onPointerLeave, acceptsClick, showQuietMode, quietMode, setQuietMode
  }
}
