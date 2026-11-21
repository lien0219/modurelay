<template>
  <div ref="rootRef" class="doodle-drawing-editor" @keydown="handleKeydown" @keyup="handleKeyup">
    <div class="doodle-canvas-frame" :class="[`doodle-canvas-frame--${background}`, { 'doodle-canvas-frame--pan': tool === 'pan' || spacePressed, 'doodle-canvas-frame--select': tool === 'select' }]">
      <canvas ref="canvasRef" class="doodle-canvas" data-testid="doodle-canvas" tabindex="0" role="img"
        :aria-label="t('tools.doodle.canvasLabel')" aria-describedby="doodle-keyboard-hint"
        @pointerdown="startPointer" @pointermove="movePointer" @pointerup="finishPointer" @pointercancel="cancelPointer" @lostpointercapture="finishPointer"
        @blur="finishKeyboard" @wheel="handleWheel" />
      <div v-if="selectionStyle" class="doodle-selection" data-testid="doodle-selection" :style="selectionStyle" aria-hidden="true" />
    </div>
    <div class="doodle-canvas-footer">
      <p id="doodle-keyboard-hint" class="doodle-hint">{{ t('tools.doodle.drawKeyboardHint') }}</p>
      <div v-if="selectedObject" class="doodle-selection-actions" role="group" :aria-label="t('tools.doodle.selection')">
        <button v-for="direction in directions" :key="direction.label" type="button" :aria-label="t(`tools.doodle.${direction.label}`)" :title="t(`tools.doodle.${direction.label}`)" @click="nudge(direction.x * 10, direction.y * 10)"><Icon :name="direction.icon" size="sm" /></button>
        <button type="button" :aria-label="t('tools.doodle.deleteSelection')" :title="t('tools.doodle.deleteSelection')" @click="deleteSelection"><Icon name="trash" size="sm" /></button>
      </div>
    </div>
    <p v-if="!isSupported" class="doodle-error" role="alert">{{ t('tools.doodle.canvasUnsupported') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { drawingBounds, drawDrawingObject, hitDrawingObject, moveDrawingObject, type DrawingObject, type DrawingPoint, type DrawingTool } from './doodleDrawing'

const props = withDefaults(defineProps<{ tool?: DrawingTool; color?: string; size?: number; background?: 'transparent' | 'white' | 'dark'; active?: boolean }>(), { tool: 'brush', color: '#278b55', size: 5, background: 'transparent', active: true })
const emit = defineEmits<{ 'history-change': [value: { canUndo: boolean; canRedo: boolean }]; 'update:tool': [tool: DrawingTool]; status: [message: string] }>()
const { t } = useI18n()
const rootRef = ref<HTMLElement | null>(null)
const canvasRef = ref<HTMLCanvasElement | null>(null)
const objects = shallowRef<DrawingObject[]>([])
const past = shallowRef<DrawingObject[][]>([])
const future = shallowRef<DrawingObject[][]>([])
const selectedId = ref<string | null>(null)
const revision = ref(0)
const pan = ref({ x: 0, y: 0 })
const zoom = ref(1)
const spacePressed = ref(false)
const isSupported = ref(true)
const hasUndo = computed(() => past.value.length > 0)
const hasRedo = computed(() => future.value.length > 0)
const selectedObject = computed(() => { void revision.value; return objects.value.find(item => item.id === selectedId.value) })
const selectionStyle = computed(() => {
  if (!selectedObject.value || props.tool !== 'select') return undefined
  const bounds = drawingBounds(selectedObject.value)
  return { left: `${(bounds.x * zoom.value + pan.value.x) * 100}%`, top: `${(bounds.y * zoom.value + pan.value.y) * 100}%`, width: `${bounds.width * zoom.value * 100}%`, height: `${bounds.height * zoom.value * 100}%` }
})
const directions = [
  { label: 'moveLeft', x: -1, y: 0, icon: 'arrowLeft' }, { label: 'moveUp', x: 0, y: -1, icon: 'arrowUp' },
  { label: 'moveDown', x: 0, y: 1, icon: 'arrowDown' }, { label: 'moveRight', x: 1, y: 0, icon: 'arrowRight' },
] as const
let context: CanvasRenderingContext2D | null = null
let cssWidth = 1
let cssHeight = 1
let sequence = 0
let resizeObserver: ResizeObserver | undefined
let activePointer: number | undefined
let fallback = false
let drawingId: string | undefined
let keyboardDrawing = false
let keyboardCursor: DrawingPoint = { x: .5, y: .5 }
let pointerStart: DrawingPoint = { x: 0, y: 0 }
let panStart: DrawingPoint = { x: 0, y: 0 }
let movingOriginal: DrawingObject | undefined
let panning = false
let before: DrawingObject[] | undefined
let frame: number | undefined

// Committed objects are immutable. History shares them instead of cloning every point
// on every pointer interaction; only the new draft or moved object is replaced.
const snapshot = () => objects.value.slice()
function beginEdit() { before = snapshot() }
function commitEdit() {
  if (before && (before.length !== objects.value.length || before.some((item, index) => item !== objects.value[index]))) {
    past.value = [...past.value.slice(-39), before]
    future.value = []
  }
  before = undefined
  revision.value++
}
function redraw() {
  if (!context) return
  context.clearRect(0, 0, cssWidth, cssHeight)
  for (const item of objects.value) drawDrawingObject(context, item, cssWidth, cssHeight, zoom.value, pan.value)
  revision.value++
}
function scheduleDraw() {
  if (frame !== undefined) return
  if (typeof requestAnimationFrame !== 'function') { redraw(); return }
  frame = requestAnimationFrame(() => { frame = undefined; redraw() })
}
function flushDraw() {
  if (frame !== undefined) cancelAnimationFrame(frame)
  frame = undefined
  redraw()
}
function resizeCanvas() {
  const canvas = canvasRef.value
  if (!canvas || !props.active) return
  const rect = canvas.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return
  cssWidth = Math.max(1, Math.round(rect.width))
  cssHeight = Math.max(1, Math.round(rect.height))
  const dpr = Math.min(2, window.devicePixelRatio || 1, Math.sqrt(6_000_000 / (cssWidth * cssHeight)))
  canvas.width = Math.max(1, Math.round(cssWidth * dpr))
  canvas.height = Math.max(1, Math.round(cssHeight * dpr))
  try { context = canvas.getContext('2d') } catch { context = null }
  isSupported.value = !!context
  context?.setTransform(dpr, 0, 0, dpr, 0, 0)
  flushDraw()
}
function pointAt(event: PointerEvent): DrawingPoint {
  const rect = canvasRef.value?.getBoundingClientRect()
  return { x: (((event.clientX - (rect?.left || 0)) / (rect?.width || cssWidth)) - pan.value.x) / zoom.value, y: (((event.clientY - (rect?.top || 0)) / (rect?.height || cssHeight)) - pan.value.y) / zoom.value }
}
function addObject(point: DrawingPoint) {
  if (props.tool === 'select' || props.tool === 'pan') return
  const item: DrawingObject = { id: `drawing-${++sequence}`, tool: props.tool, color: props.color, width: props.size, points: [{ ...point }] }
  objects.value = [...objects.value, item]
  drawingId = item.id
  selectedId.value = null
  return item
}
function startPointer(event: PointerEvent) {
  if (activePointer !== undefined || event.button !== 0) return
  if (!context) resizeCanvas()
  if (!context) return
  finishKeyboard()
  event.preventDefault()
  canvasRef.value?.focus({ preventScroll: true })
  activePointer = event.pointerId
  pointerStart = pointAt(event)
  panStart = { ...pan.value }
  panning = props.tool === 'pan' || spacePressed.value
  if (!panning) {
    beginEdit()
    if (props.tool === 'select') {
      const hit = objects.value.slice().reverse().find(item => hitDrawingObject(item, pointerStart, cssWidth, cssHeight, zoom.value))
      selectedId.value = hit?.id || null
      movingOriginal = hit
    } else addObject(pointerStart)
  }
  let captured = false
  try { if (canvasRef.value?.setPointerCapture) { canvasRef.value.setPointerCapture(event.pointerId); captured = true } } catch { /* Use window pointer events where capture is unavailable. */ }
  if (!captured) {
    fallback = true
    window.addEventListener('pointermove', movePointer)
    window.addEventListener('pointerup', finishPointer)
    window.addEventListener('pointercancel', cancelPointer)
  }
  flushDraw()
}
function movePointer(event: PointerEvent) {
  if (activePointer === undefined || event.pointerId !== activePointer) return
  const next = pointAt(event)
  if (panning) {
    // Derive drag distance in screen coordinates so pan changes do not feed back into it.
    const rect = canvasRef.value!.getBoundingClientRect()
    pan.value = { x: panStart.x + (event.clientX - rect.left) / (rect.width || cssWidth) - (pointerStart.x * zoom.value + panStart.x), y: panStart.y + (event.clientY - rect.top) / (rect.height || cssHeight) - (pointerStart.y * zoom.value + panStart.y) }
  } else if (movingOriginal) {
    const dx = next.x - pointerStart.x
    const dy = next.y - pointerStart.y
    const moved = Math.abs(dx) < 1e-10 && Math.abs(dy) < 1e-10 ? movingOriginal : moveDrawingObject(movingOriginal, dx, dy)
    const current = objects.value.find(item => item.id === movingOriginal!.id)
    if (current?.points[0]?.x === moved.points[0]?.x && current?.points[0]?.y === moved.points[0]?.y) return
    objects.value = objects.value.map(item => item.id === moved.id ? moved : item)
  } else {
    const item = objects.value.find(candidate => candidate.id === drawingId)
    if (!item) return
    if (item.tool === 'brush' || item.tool === 'eraser') {
      const previous = item.points.at(-1)!
      if (next.x === previous.x && next.y === previous.y) return
      if (item.points.length < 6000) item.points.push(next)
    } else item.points = [item.points[0]!, next]
  }
  scheduleDraw()
}
function detachPointer() {
  const id = activePointer
  activePointer = undefined
  drawingId = undefined
  movingOriginal = undefined
  panning = false
  if (fallback) {
    window.removeEventListener('pointermove', movePointer)
    window.removeEventListener('pointerup', finishPointer)
    window.removeEventListener('pointercancel', cancelPointer)
    fallback = false
  }
  try { if (id !== undefined) canvasRef.value?.releasePointerCapture?.(id) } catch { /* Capture may already be released by the browser. */ }
}
function finishPointer(event?: PointerEvent) {
  if (activePointer === undefined || (event && event.pointerId !== activePointer)) return
  if (event && event.type !== 'lostpointercapture') movePointer(event)
  detachPointer()
  commitEdit()
  flushDraw()
}
function cancelPointer(event?: PointerEvent) {
  if (activePointer === undefined || (event && event.pointerId !== activePointer)) return
  if (before) objects.value = before
  before = undefined
  detachPointer()
  flushDraw()
}
function finishKeyboard() {
  if (!keyboardDrawing) return
  keyboardDrawing = false
  drawingId = undefined
  commitEdit()
  flushDraw()
}
function undo() {
  finishPointer()
  finishKeyboard()
  const previous = past.value.at(-1)
  if (!previous) return
  future.value = [...future.value, snapshot()]
  past.value = past.value.slice(0, -1)
  objects.value = previous
  selectedId.value = null
  flushDraw()
}
function redo() {
  finishPointer()
  finishKeyboard()
  const next = future.value.at(-1)
  if (!next) return
  past.value = [...past.value, snapshot()]
  future.value = future.value.slice(0, -1)
  objects.value = next
  selectedId.value = null
  flushDraw()
}
function clear() {
  detachPointer()
  before = undefined
  keyboardDrawing = false
  objects.value = []
  past.value = []
  future.value = []
  selectedId.value = null
  pan.value = { x: 0, y: 0 }
  zoom.value = 1
  flushDraw()
}
function nudge(dx: number, dy: number) {
  if (!selectedObject.value) return
  beginEdit()
  objects.value = objects.value.map(item => item.id === selectedId.value ? moveDrawingObject(item, dx / cssWidth / zoom.value, dy / cssHeight / zoom.value) : item)
  commitEdit()
  flushDraw()
}
function deleteSelection() {
  if (!selectedObject.value) return
  beginEdit()
  objects.value = objects.value.filter(item => item.id !== selectedId.value)
  selectedId.value = null
  commitEdit()
  flushDraw()
}
function isEditing(event: KeyboardEvent) {
  return event.isComposing || event.keyCode === 229 || (event.target instanceof Element && !!event.target.closest('input,textarea,select,[contenteditable]:not([contenteditable="false"])'))
}
function handleKeydown(event: KeyboardEvent) {
  if (event.defaultPrevented || !props.active || isEditing(event)) return
  const key = event.key.toLowerCase()
  if (event.ctrlKey || event.metaKey) {
    if (!event.altKey && (key === 'z' || key === 'y')) { event.preventDefault(); if (key === 'y' || event.shiftKey) redo(); else undo() }
    return
  }
  if (event.altKey) return
  if (key === ' ') { event.preventDefault(); spacePressed.value = true; return }
  if (key === 'escape') { cancelPointer(); finishKeyboard(); selectedId.value = null; spacePressed.value = false; return }
  const shortcuts: Record<string, DrawingTool> = { v: 'select', b: 'brush', e: 'eraser', r: 'rectangle', o: 'ellipse', d: 'diamond', a: 'arrow' }
  if (shortcuts[key]) { event.preventDefault(); finishKeyboard(); emit('update:tool', shortcuts[key]); return }
  if (key === 'delete' || key === 'backspace') {
    if (selectedObject.value) { event.preventDefault(); deleteSelection() }
    return
  }
  if (event.target !== canvasRef.value) return
  const step = event.shiftKey ? 10 : 1
  const deltas: Record<string, DrawingPoint> = { ArrowUp: { x: 0, y: -step }, ArrowDown: { x: 0, y: step }, ArrowLeft: { x: -step, y: 0 }, ArrowRight: { x: step, y: 0 } }
  const delta = deltas[event.key]
  if (delta) {
    event.preventDefault()
    if (selectedObject.value && props.tool === 'select') { nudge(delta.x, delta.y); return }
    keyboardCursor = { x: keyboardCursor.x + delta.x / cssWidth / zoom.value, y: keyboardCursor.y + delta.y / cssHeight / zoom.value }
    if (keyboardDrawing) {
      const item = objects.value.find(candidate => candidate.id === drawingId)
      if (item) {
        if (item.tool === 'brush' || item.tool === 'eraser') item.points.push({ ...keyboardCursor })
        else item.points = [item.points[0]!, { ...keyboardCursor }]
        flushDraw()
      }
    }
    return
  }
  if (key === 'enter' && !event.repeat && props.tool !== 'select' && props.tool !== 'pan') {
    event.preventDefault()
    if (keyboardDrawing) finishKeyboard()
    else { if (!context) resizeCanvas(); if (!context) return; beginEdit(); keyboardDrawing = !!addObject(keyboardCursor); flushDraw() }
  }
}
function handleKeyup(event: KeyboardEvent) { if (event.key === ' ') spacePressed.value = false }
function releaseKeys() { spacePressed.value = false; finishKeyboard(); finishPointer() }
function handleWheel(event: WheelEvent) {
  if (!event.ctrlKey && !event.metaKey) return
  event.preventDefault()
  const rect = canvasRef.value!.getBoundingClientRect()
  const x = (event.clientX - rect.left) / rect.width
  const y = (event.clientY - rect.top) / rect.height
  const nextZoom = Math.max(.25, Math.min(4, zoom.value * Math.exp(-event.deltaY * .002)))
  pan.value = { x: x - (x - pan.value.x) * nextZoom / zoom.value, y: y - (y - pan.value.y) * nextZoom / zoom.value }
  zoom.value = nextZoom
  scheduleDraw()
}
function resetView() { pan.value = { x: 0, y: 0 }; zoom.value = 1; flushDraw() }
function zoomBy(factor: number) {
  const next = Math.max(.25, Math.min(4, zoom.value * factor))
  pan.value = { x: .5 - (.5 - pan.value.x) * next / zoom.value, y: .5 - (.5 - pan.value.y) * next / zoom.value }
  zoom.value = next
  flushDraw()
}
function getPngCanvas(): HTMLCanvasElement | null {
  const source = canvasRef.value
  if (!source || !context) return null
  finishPointer()
  finishKeyboard()
  flushDraw()
  const canvas = document.createElement('canvas')
  canvas.width = source.width
  canvas.height = source.height
  const exportContext = canvas.getContext('2d')
  if (!exportContext) return null
  exportContext.drawImage(source, 0, 0)
  if (props.background !== 'transparent') {
    exportContext.globalCompositeOperation = 'destination-over'
    exportContext.fillStyle = props.background === 'white' ? '#ffffff' : '#0d1210'
    exportContext.fillRect(0, 0, canvas.width, canvas.height)
  }
  return canvas
}
function focusCanvas() { canvasRef.value?.focus({ preventScroll: true }) }
function setTool(tool: DrawingTool) { finishKeyboard(); finishPointer(); emit('update:tool', tool) }

watch([hasUndo, hasRedo], ([canUndo, canRedo]) => emit('history-change', { canUndo, canRedo }), { immediate: true })
watch(() => props.tool, () => { finishKeyboard(); finishPointer(); spacePressed.value = false })
watch(() => props.active, active => { if (!active) releaseKeys(); else requestAnimationFrame(resizeCanvas) })
onMounted(() => {
  // Acquire a context even before the first measurable layout, allowing keyboard use and export.
  try { context = canvasRef.value?.getContext('2d') || null } catch { context = null }
  isSupported.value = !!context
  resizeCanvas()
  if (typeof ResizeObserver !== 'undefined' && canvasRef.value) { resizeObserver = new ResizeObserver(resizeCanvas); resizeObserver.observe(canvasRef.value) }
  window.addEventListener('resize', resizeCanvas)
  window.addEventListener('blur', releaseKeys)
  window.addEventListener('keyup', handleKeyup)
})
onBeforeUnmount(() => {
  detachPointer()
  resizeObserver?.disconnect()
  if (frame !== undefined) cancelAnimationFrame(frame)
  window.removeEventListener('resize', resizeCanvas)
  window.removeEventListener('blur', releaseKeys)
  window.removeEventListener('keyup', handleKeyup)
})
defineExpose({ undo, redo, clear, getPngCanvas, focusCanvas, handleKeydown, handleKeyup, hasUndo, hasRedo, zoomBy, resetView, setTool })
</script>

<style scoped>
.doodle-drawing-editor { display: flex; flex: 1; min-height: 0; min-width: 0; flex-direction: column; }
.doodle-canvas-frame { position: relative; flex: 1; min-height: 260px; overflow: hidden; border: 1px solid var(--color-border); border-radius: 10px; background: var(--color-surface-soft); }
.doodle-canvas-frame--white { background: #fff; }
.doodle-canvas-frame--dark { background: #0d1210; }
.doodle-canvas { display: block; width: 100%; height: 100%; min-height: 300px; aspect-ratio: 16 / 9; max-height: min(66vh, 700px); touch-action: none; cursor: crosshair; }
.doodle-canvas-frame--pan .doodle-canvas { cursor: grab; }
.doodle-canvas-frame--pan .doodle-canvas:active { cursor: grabbing; }
.doodle-canvas-frame--select .doodle-canvas { cursor: default; }
.doodle-canvas:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -3px; }
.doodle-selection { position: absolute; pointer-events: none; min-width: 2px; min-height: 2px; outline: 1px dashed var(--color-primary); outline-offset: 5px; }
.doodle-canvas-footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; padding-top: 10px; }
.doodle-hint { min-width: 0; flex: 1 1 280px; margin: 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.doodle-selection-actions { display: flex; flex-wrap: wrap; gap: 6px; }
.doodle-selection-actions button { display: inline-flex; align-items: center; justify-content: center; width: 36px; height: 36px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; transition: background-color 150ms ease, color 150ms ease; }
.doodle-selection-actions button:hover { background: var(--color-primary-soft); color: var(--color-primary); }
.doodle-selection-actions button:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
.doodle-error { margin: 10px 0 0; color: var(--color-danger); font-size: 13px; }
@media (max-width: 720px) { .doodle-canvas { min-height: 320px; aspect-ratio: 1 / 1; } }
@media (pointer: coarse) { .doodle-selection-actions button { width: 44px; height: 44px; } }
@media (prefers-reduced-motion: reduce) { .doodle-selection-actions button { transition: none; } }
@media (forced-colors: active) { .doodle-canvas-frame, .doodle-selection-actions button { border-color: CanvasText; } .doodle-selection { outline-color: Highlight; } }
</style>
