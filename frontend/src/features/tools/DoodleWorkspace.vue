<template>
  <section ref="workspaceRef" class="doodle-workspace" :class="{ 'doodle-workspace--fullscreen': isFullscreen }" aria-labelledby="tool-title-doodle" @keydown="handleWorkspaceKeydown" @keyup="handleWorkspaceKeyup">
    <header class="doodle-header">
      <div class="doodle-heading">
        <span class="doodle-eyebrow">{{ t('tools.workspace.eyebrow') }}</span>
        <h1 id="tool-title-doodle">{{ t('tools.doodle.title') }}</h1>
        <p>{{ t('tools.doodle.description') }}</p>
      </div>
      <span class="doodle-local-badge"><Icon name="lock" size="sm" aria-hidden="true" />{{ t('tools.workspace.localBadge') }}</span>
    </header>

    <section class="doodle-panel" :aria-label="t('tools.doodle.tools')">
      <div class="doodle-toolbar">
        <div class="doodle-mode-toggle" role="group" :aria-label="t('tools.doodle.tools')">
          <button type="button" data-testid="doodle-mode-drawing" :aria-pressed="mode === 'drawing'" @click="setMode('drawing')">{{ t('tools.doodle.drawingMode') }}</button>
          <button type="button" data-testid="doodle-mode-flowchart" :aria-pressed="mode === 'flowchart'" @click="setMode('flowchart')">{{ t('tools.doodle.flowchartMode') }}</button>
        </div>

        <div v-if="mode === 'drawing'" class="doodle-tool-toggle doodle-tool-toggle--tools" role="group" :aria-label="t('tools.doodle.tools')">
          <button v-for="item in drawingTools" :key="item.tool" :data-testid="`doodle-tool-${item.tool}`" type="button" :aria-label="t(`tools.doodle.${item.label}`)" :title="t(`tools.doodle.${item.label}`)" :aria-pressed="drawingTool === item.tool" @click="drawingTool = item.tool">
            <Icon :name="item.icon" size="sm" aria-hidden="true" /><span>{{ t(`tools.doodle.${item.label}`) }}</span>
          </button>
        </div>
        <div v-else class="doodle-tool-toggle doodle-tool-toggle--tools" role="group" :aria-label="t('tools.doodle.tools')">
          <button v-for="item in flowTools" :key="item.tool" :data-testid="`doodle-flow-tool-${item.tool}`" type="button" :aria-label="t(`tools.doodle.${item.label}`)" :title="t(`tools.doodle.${item.label}`)" :aria-pressed="flowTool === item.tool" @click="flowTool = item.tool">
            <Icon :name="item.icon" size="sm" aria-hidden="true" /><span>{{ t(`tools.doodle.${item.label}`) }}</span>
          </button>
        </div>

        <label v-if="mode === 'drawing'" class="doodle-control doodle-control--color">
          <span>{{ t('tools.doodle.color') }}</span>
          <input v-model="brushColor" type="color" :aria-label="t('tools.doodle.color')" data-testid="doodle-color" />
        </label>

        <label v-if="mode === 'drawing'" class="doodle-control doodle-control--size">
          <span>{{ t('tools.doodle.size') }} <output>{{ brushSize }}px</output></span>
          <input v-model.number="brushSize" type="range" min="1" max="32" step="1" :aria-label="t('tools.doodle.size')" data-testid="doodle-size" />
        </label>

        <label class="doodle-control doodle-control--background">
          <span>{{ t('tools.doodle.background') }}</span>
          <select v-model="backgroundMode" :aria-label="t('tools.doodle.background')" data-testid="doodle-background">
            <option value="transparent">{{ t('tools.doodle.transparent') }}</option>
            <option value="white">{{ t('tools.doodle.white') }}</option>
            <option value="dark">{{ t('tools.doodle.dark') }}</option>
          </select>
        </label>

        <div class="doodle-history" role="group" :aria-label="t('tools.doodle.tools')">
          <button type="button" data-testid="doodle-undo" :aria-label="t('tools.doodle.undo')" :title="t('tools.doodle.undo')" :disabled="!canUndo" @click="undo"><Icon name="undo" size="sm" aria-hidden="true" /><span>{{ t('tools.doodle.undo') }}</span></button>
          <button type="button" data-testid="doodle-redo" :aria-label="t('tools.doodle.redo')" :title="t('tools.doodle.redo')" :disabled="!canRedo" @click="redo"><Icon name="redo" size="sm" aria-hidden="true" /><span>{{ t('tools.doodle.redo') }}</span></button>
          <button type="button" data-testid="doodle-clear" :aria-label="t('tools.doodle.clear')" @click="clearActive"><Icon name="trash" size="sm" aria-hidden="true" /><span>{{ t('tools.doodle.clear') }}</span></button>
        </div>

        <button type="button" class="doodle-icon-button" data-testid="doodle-fullscreen" :aria-label="fullscreenLabel" :title="fullscreenLabel" :aria-pressed="isFullscreen" @click="toggleFullscreen"><Icon :name="isFullscreen ? 'collapse' : 'expand'" size="sm" aria-hidden="true" /></button>
        <button type="button" class="doodle-export" data-testid="doodle-export" @click="exportPng"><Icon name="download" size="sm" aria-hidden="true" /><span>{{ t('tools.doodle.export') }}</span></button>
      </div>

      <DoodleDrawingEditor v-show="mode === 'drawing'" ref="drawingRef" v-model:tool="drawingTool" :color="brushColor" :size="brushSize" :background="backgroundMode" :active="mode === 'drawing'" @history-change="drawingHistory = $event" />
      <DoodleFlowchart v-if="flowchartReady" v-show="mode === 'flowchart'" ref="flowchartRef" :tool="flowTool" :background="backgroundMode" :active="mode === 'flowchart'" :labels="flowLabels" @update:tool="flowTool = $event" @history-change="flowHistory = $event" @status="status = $event" />

      <p class="doodle-status" role="status" aria-live="polite" aria-atomic="true">{{ status }}</p>
    </section>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import DoodleDrawingEditor from './DoodleDrawingEditor.vue'
import type { DrawingTool } from './doodleDrawing'
import type { DoodleFlowchartLabels } from './doodleFlowchart'

type Mode = 'drawing' | 'flowchart'
type FlowTool = 'select' | 'pan' | 'connect'
type BackgroundMode = 'transparent' | 'white' | 'dark'
interface HistoryState { canUndo: boolean; canRedo: boolean }
interface DrawingEditorHandle {
  undo(): void; redo(): void; clear(): void; getPngCanvas(): HTMLCanvasElement | null
  focusCanvas(): void; handleKeydown(event: KeyboardEvent): void; handleKeyup(event: KeyboardEvent): void
  zoomBy(factor: number): void; resetView(): void; hasUndo: boolean; hasRedo: boolean
}
interface FlowchartHandle {
  undo(): void; redo(): void; clear(): void; deleteSelection(): void; nudgeSelected(dx: number, dy: number): void
  getPngCanvas(): HTMLCanvasElement | null; focusCanvas(): void; handleKeydown(event: KeyboardEvent): void; handleKeyup(event: KeyboardEvent): void; hasUndo: boolean; hasRedo: boolean
}

import DoodleFlowchart from './DoodleFlowchart.vue'
const { t } = useI18n()
const workspaceRef = ref<HTMLElement | null>(null)
const drawingRef = ref<DrawingEditorHandle | null>(null)
const flowchartRef = ref<FlowchartHandle | null>(null)
const mode = ref<Mode>('drawing')
const flowchartReady = ref(false)
const drawingTool = ref<DrawingTool>('brush')
const flowTool = ref<FlowTool>('select')
const brushColor = ref('#278b55')
const brushSize = ref(5)
const backgroundMode = ref<BackgroundMode>('transparent')
const drawingHistory = ref<HistoryState>({ canUndo: false, canRedo: false })
const flowHistory = ref<HistoryState>({ canUndo: false, canRedo: false })
const isFullscreen = ref(false)
const cssFullscreen = ref(false)
const status = ref('')
const drawingTools = [
  { tool: 'brush', label: 'brush', icon: 'edit' },
  { tool: 'eraser', label: 'eraser', icon: 'eraser' },
  { tool: 'select', label: 'select', icon: 'cursorArrow' },
  { tool: 'rectangle', label: 'rectangle', icon: 'square' },
  { tool: 'ellipse', label: 'ellipse', icon: 'circle' },
  { tool: 'diamond', label: 'diamond', icon: 'diamond' },
  { tool: 'arrow', label: 'arrow', icon: 'arrowRight' },
  { tool: 'pan', label: 'pan', icon: 'hand' },
 ] as const
const flowTools = [
  { tool: 'select', label: 'select', icon: 'cursorArrow' },
  { tool: 'pan', label: 'pan', icon: 'hand' },
  { tool: 'connect', label: 'connect', icon: 'link' },
] as const
const activeHistory = computed(() => mode.value === 'drawing' ? drawingHistory.value : flowHistory.value)
const canUndo = computed(() => activeHistory.value.canUndo)
const canRedo = computed(() => activeHistory.value.canRedo)
const fullscreenLabel = computed(() => t(`tools.doodle.${isFullscreen.value ? 'exitFullscreen' : 'fullscreen'}`))
const flowLabels = computed<DoodleFlowchartLabels>(() => ({
  tools: t('tools.doodle.tools'), start: t('tools.doodle.startNode'), end: t('tools.doodle.endNode'), process: t('tools.doodle.processNode'), decision: t('tools.doodle.decisionNode'), nodeLabel: t('tools.doodle.nodeLabel'), deleteSelection: t('tools.doodle.deleteSelection'), connectHint: t('tools.doodle.connectHint'), keyboardHint: t('tools.doodle.flowKeyboardHint'), zoomIn: t('tools.doodle.zoomIn'), zoomOut: t('tools.doodle.zoomOut'), fitView: t('tools.doodle.fitView'), select: t('tools.doodle.select'), pan: t('tools.doodle.pan'), connect: t('tools.doodle.connect'), sourceNode: t('tools.doodle.connectFrom'), targetNode: t('tools.doodle.connectTo'), moveUp: t('tools.doodle.moveUp'), moveDown: t('tools.doodle.moveDown'), moveLeft: t('tools.doodle.moveLeft'), moveRight: t('tools.doodle.moveRight'),
}))

function setMode(next: Mode) {
  mode.value = next
  if (next === 'flowchart') flowchartReady.value = true
  status.value = ''
}
function undo() { if (mode.value === 'drawing') drawingRef.value?.undo(); else flowchartRef.value?.undo() }
function redo() { if (mode.value === 'drawing') drawingRef.value?.redo(); else flowchartRef.value?.redo() }
function clearActive() { if (mode.value === 'drawing') drawingRef.value?.clear(); else flowchartRef.value?.clear() }

function syncFullscreen() {
  isFullscreen.value = document.fullscreenElement === workspaceRef.value || cssFullscreen.value
}
async function toggleFullscreen() {
  const element = workspaceRef.value
  if (!element) return
  if (isFullscreen.value) {
    if (document.fullscreenElement && typeof document.exitFullscreen === 'function') {
      try { await document.exitFullscreen() } catch { cssFullscreen.value = false }
    } else cssFullscreen.value = false
    syncFullscreen()
    return
  }
  const request = element.requestFullscreen
  if (typeof request === 'function') {
    try { await request.call(element); syncFullscreen(); return } catch { /* Fall back to a layout fullscreen when permission is denied. */ }
  }
  cssFullscreen.value = true
  syncFullscreen()
}

function isEditingTarget(target: EventTarget | null): boolean {
  return target instanceof Element && !!target.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"])')
}
function handleWorkspaceKeydown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || isEditingTarget(event.target)) return
  const key = event.key.toLowerCase()
  if (event.target instanceof Element && event.target.closest('.doodle-flowchart')) return
  if (key === 'escape' || key === 'f') return
  if ((event.ctrlKey || event.metaKey) && !event.altKey && (key === 'z' || key === 'y')) { event.preventDefault(); if (key === 'y' || event.shiftKey) redo(); else undo(); return }
  if (mode.value === 'flowchart') {
    if (key === 'v') { event.preventDefault(); flowTool.value = 'select' }
    else if (key === 'h') { event.preventDefault(); flowTool.value = 'pan' }
    else if (key === 'a') { event.preventDefault(); flowTool.value = 'connect' }
    else if (key === 'delete' || key === 'backspace') flowchartRef.value?.deleteSelection()
    else if (event.target === workspaceRef.value && event.key.startsWith('Arrow')) {
      const delta = event.key === 'ArrowUp' ? [0, -10] : event.key === 'ArrowDown' ? [0, 10] : event.key === 'ArrowLeft' ? [-10, 0] : [10, 0]
      flowchartRef.value?.nudgeSelected(delta[0]!, delta[1]!)
    }
    return
  }
  drawingRef.value?.handleKeydown(event)
}
function handleWorkspaceKeyup(event: KeyboardEvent) {
  if (mode.value === 'drawing') drawingRef.value?.handleKeyup(event)
}
function handleGlobalFullscreenKey(event: KeyboardEvent) {
  const target = event.target
  const insideWorkspace = target instanceof Node ? workspaceRef.value?.contains(target) : document.activeElement && workspaceRef.value?.contains(document.activeElement)
  if (!insideWorkspace || event.defaultPrevented || event.isComposing || event.keyCode === 229 || isEditingTarget(target)) return
  if (event.key === 'Escape' && cssFullscreen.value) {
    cssFullscreen.value = false
    syncFullscreen()
    event.preventDefault()
    return
  }
  if (mode.value === 'drawing' && document.activeElement === workspaceRef.value?.querySelector('.doodle-canvas')) {
    drawingRef.value?.handleKeydown(event)
    if (event.defaultPrevented) return
  }
  if (mode.value === 'flowchart' && document.activeElement === workspaceRef.value?.querySelector('.doodle-flow-canvas')) {
    flowchartRef.value?.handleKeydown(event)
    if (event.defaultPrevented) return
  }
  if (event.key === 'Escape' && cssFullscreen.value) {
    cssFullscreen.value = false
    syncFullscreen()
    event.preventDefault()
  } else if (event.key.toLowerCase() === 'f' && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault()
    void toggleFullscreen()
  }
}
function exportPng() {
  const canvas = mode.value === 'drawing' ? drawingRef.value?.getPngCanvas() : flowchartRef.value?.getPngCanvas()
  if (!canvas) { status.value = t('tools.doodle.exportFailed'); return }
  try {
    const link = document.createElement('a')
    link.download = `modurelay-${mode.value === 'drawing' ? 'doodle' : 'flowchart'}.png`
    link.href = canvas.toDataURL('image/png')
    document.body.append(link)
    link.click()
    link.remove()
    status.value = t('tools.doodle.exported')
  } catch { status.value = t('tools.doodle.exportFailed') }
}
function onFullscreenChange() { syncFullscreen() }

onMounted(() => {
  const computedColor = getComputedStyle(document.documentElement).getPropertyValue('--color-primary').trim()
  if (/^#[\da-f]{6}$/i.test(computedColor)) brushColor.value = computedColor
  document.addEventListener('fullscreenchange', onFullscreenChange)
  window.addEventListener('keydown', handleGlobalFullscreenKey, true)
})
onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  window.removeEventListener('keydown', handleGlobalFullscreenKey, true)
})
</script>

<style scoped>
.doodle-workspace { width: 100%; min-width: 0; color: var(--color-text-primary); }
.doodle-workspace--fullscreen { position: fixed; z-index: 1000; inset: 0; display: flex; flex-direction: column; overflow: auto; padding: clamp(12px, 2vw, 28px); background: var(--color-bg); }
.doodle-workspace--fullscreen .doodle-panel { display: flex; flex: 1; flex-direction: column; min-height: 0; }
.doodle-workspace--fullscreen :deep(.doodle-drawing-editor), .doodle-workspace--fullscreen :deep(.doodle-flowchart) { flex: 1; min-height: 0; }
.doodle-workspace--fullscreen :deep(.doodle-canvas-frame), .doodle-workspace--fullscreen :deep(.doodle-flowchart__viewport) { min-height: 0; max-height: none; flex: 1; }
.doodle-workspace--fullscreen :deep(.doodle-canvas) { min-height: 0; max-height: none; aspect-ratio: auto; }
.doodle-workspace--fullscreen :deep(.doodle-flowchart__viewport) { height: auto; }
.doodle-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 20px; margin: 0 0 20px; }
.doodle-heading { min-width: 0; }
.doodle-eyebrow { color: var(--color-text-muted); font-size: 12px; font-weight: 550; }
.doodle-heading h1 { margin: 4px 0 0; font-size: 24px; font-weight: 650; line-height: 1.35; }
.doodle-heading p { margin: 6px 0 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.6; }
.doodle-local-badge { display: inline-flex; min-height: 32px; align-items: center; gap: 7px; padding: 4px 10px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); font-size: 12px; white-space: nowrap; }
.doodle-local-badge svg { color: var(--color-primary); }
.doodle-panel { min-width: 0; padding: 16px; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.doodle-toolbar { display: flex; min-width: 0; flex-wrap: wrap; align-items: end; gap: 10px; margin-bottom: 14px; }
.doodle-mode-toggle, .doodle-tool-toggle, .doodle-history { display: flex; flex-wrap: wrap; gap: 6px; }
.doodle-mode-toggle button, .doodle-tool-toggle button, .doodle-history button, .doodle-export, .doodle-icon-button { display: inline-flex; min-height: 38px; align-items: center; justify-content: center; gap: 7px; padding: 7px 10px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; font: inherit; font-size: 13px; transition: color 160ms ease, border-color 160ms ease, background-color 160ms ease; }
.doodle-mode-toggle button:hover, .doodle-tool-toggle button:hover, .doodle-history button:hover:not(:disabled), .doodle-icon-button:hover { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary-hover); }
.doodle-mode-toggle button[aria-pressed="true"], .doodle-tool-toggle button[aria-pressed="true"] { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary-hover); }
.doodle-tool-toggle { max-width: 100%; }
.doodle-tool-toggle button { padding-inline: 9px; }
.doodle-history button:disabled { cursor: not-allowed; opacity: .5; }
.doodle-export { margin-left: auto; border-color: transparent; background: var(--color-action); color: var(--color-on-action); }
.doodle-export:hover { background: var(--color-action-hover); }
.doodle-icon-button { width: 38px; padding: 7px; }
.doodle-control { display: grid; min-width: 0; gap: 5px; color: var(--color-text-secondary); font-size: 12px; }
.doodle-control > span { display: flex; align-items: center; gap: 6px; white-space: nowrap; }
.doodle-control output { color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
.doodle-control--color input { width: 44px; height: 38px; padding: 3px; border: 1px solid var(--color-border-strong); border-radius: 8px; background: var(--color-surface-soft); cursor: pointer; }
.doodle-control--size { width: min(150px, 100%); }
.doodle-control--size input { width: 100%; accent-color: var(--color-primary); }
.doodle-control--background select { min-height: 38px; padding: 6px 28px 6px 9px; border: 1px solid var(--color-border-strong); border-radius: 8px; background: var(--color-surface-soft); color: var(--color-text-primary); font: inherit; }
.doodle-toolbar button:focus-visible, .doodle-toolbar input:focus-visible, .doodle-toolbar select:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.doodle-status { min-height: 1px; margin: 0; color: var(--color-text-secondary); font-size: 12px; }
@media (max-width: 720px) { .doodle-panel { padding: 12px; } .doodle-toolbar { align-items: end; gap: 8px; } .doodle-tool-toggle { order: 2; flex: 1 1 100%; } .doodle-history { order: 3; } .doodle-export { order: 4; margin-left: 0; } }
@media (pointer: coarse) { .doodle-mode-toggle button, .doodle-tool-toggle button, .doodle-history button, .doodle-export, .doodle-icon-button, .doodle-control--background select { min-height: 44px; } .doodle-icon-button { width: 44px; } .doodle-control--color input { width: 48px; height: 44px; } }
@media (prefers-reduced-motion: reduce) { .doodle-mode-toggle button, .doodle-tool-toggle button, .doodle-history button, .doodle-export, .doodle-icon-button { transition: none; } }
@media (forced-colors: active) { .doodle-panel, .doodle-toolbar button, .doodle-toolbar input, .doodle-toolbar select { border: 1px solid CanvasText; } .doodle-toolbar button:focus-visible, .doodle-toolbar input:focus-visible, .doodle-toolbar select:focus-visible { outline-color: Highlight; } }
</style>
