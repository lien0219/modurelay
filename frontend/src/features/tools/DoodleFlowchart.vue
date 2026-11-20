<template>
  <section ref="rootRef" class="doodle-flowchart" :class="`doodle-flowchart--${background}`" data-testid="doodle-flowchart" tabindex="-1" @keydown.capture="handleKeydown" @keyup.capture="handleKeyup">
    <div class="doodle-flow-toolbar" role="group" :aria-label="labels.tools">
      <button v-for="kind in nodeKinds" :key="kind" type="button" :data-testid="`doodle-flow-add-${kind}`" @click="addNode(kind)">
        <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <path v-if="kind === 'decision'" d="M12 2 22 12 12 22 2 12Z" />
          <rect v-else-if="kind === 'process'" x="3" y="5" width="18" height="14" rx="2" />
          <ellipse v-else cx="12" cy="12" rx="10" ry="7" />
        </svg>
        {{ labels[kind] }}
      </button>
      <button type="button" data-testid="doodle-flow-arrange" :aria-label="labels.arrange" :title="labels.arrange" :disabled="!nodes.length" @click="arrangeFlow">{{ labels.arrange }}</button>
      <span class="doodle-flow-toolbar__spacer" />
      <button type="button" :aria-label="labels.zoomOut" :title="labels.zoomOut" @click="zoomBy(.8)"><Icon name="minus" size="sm" /></button>
      <output class="doodle-flow-zoom">{{ Math.round(viewport.zoom * 100) }}%</output>
      <button type="button" :aria-label="labels.zoomIn" :title="labels.zoomIn" @click="zoomBy(1.25)"><Icon name="plus" size="sm" /></button>
      <button type="button" :aria-label="labels.fitView" :title="labels.fitView" @click="fitView"><Icon name="fitScreen" size="sm" /></button>
    </div>

    <div ref="canvasRef" class="doodle-flow-canvas doodle-flowchart__viewport" data-testid="doodle-flow-canvas" tabindex="0" :aria-label="labels.keyboardHint" :aria-describedby="hintId">
      <VueFlow
        :id="flowId"
        v-model:nodes="nodes"
        v-model:edges="edges"
        :default-viewport="viewport"
        :default-edge-options="edgeOptions"
        :min-zoom=".2"
        :max-zoom="3"
        :pan-on-drag="isPanning ? true : [1]"
        :nodes-draggable="!isPanning && currentTool !== 'connect'"
        :nodes-connectable="currentTool === 'connect'"
        :selection-on-drag="!isPanning && currentTool === 'select'"
        :pan-activation-key-code="null"
        :selection-key-code="null"
        :delete-key-code="null"
        :disable-keyboard-a11y="true"
        :connect-on-click="true"
        :zoom-on-double-click="false"
        :prevent-scrolling="false"
        :node-drag-threshold="4"
        :default-marker-color="'var(--color-text-secondary)'"
        @init="initialize"
        @connect="connect"
        @node-click="nodeClicked"
        @node-double-click="nodeDoubleClicked"
        @edge-click="edgeClicked"
        @pane-click="clearSelection"
        @node-drag-start="dragStarted"
        @node-drag="dragMoved"
        @node-drag-stop="dragStopped"
        @selection-drag-start="dragStarted"
        @selection-drag="dragMoved"
        @selection-drag-stop="dragStopped"
        @selection-end="syncSelection"
        @viewport-change="viewport = $event"
        @viewport-change-end="viewport = $event"
      >
        <template #node-doodle="node">
          <div class="doodle-flow-node" :class="[`doodle-flow-node--${node.data.kind}`, { 'is-selected': selectedNodeIds.includes(node.id) }]" :style="{width: `${flowNodeSize(node.data.kind).width}px`, height: `${flowNodeSize(node.data.kind).height}px`}" :aria-label="node.data.label" @mousedown.capture="blockHandleDrag" @touchstart.capture="blockHandleDrag">
            <svg class="doodle-flow-node__face" :viewBox="`0 0 160 ${flowNodeSize(node.data.kind).height}`" aria-hidden="true" data-flow-face>
              <polygon v-if="node.data.kind === 'decision'" points="80,1 159,52 80,103 1,52" />
              <rect v-else-if="node.data.kind === 'process'" x="1" y="1" width="158" height="62" rx="10" />
              <ellipse v-else cx="80" cy="32" rx="79" ry="31" />
            </svg>
            <input
              v-if="editingNodeId === node.id"
              :value="labelDraft"
              class="doodle-flow-node__editor"
              data-testid="doodle-flow-label-editor"
              :aria-label="labels.nodeLabel"
              maxlength="120"
              @pointerdown.stop
              @mousedown.stop
              @click.stop
              @dblclick.stop
              @input="labelDraft = ($event.target as HTMLInputElement).value"
              @blur="commitLabel"
              @keydown.enter="commitLabelFromKeyboard"
              @keydown.esc="cancelLabelEdit"
            />
            <span v-else class="doodle-flow-node__label">{{ node.data.label }}</span>
            <!-- Validate new connections here; Vue Flow also uses its global validator when syncing existing edges. -->
            <Handle v-if="node.data.kind !== 'start'" id="top" type="target" :position="Position.Top" :connectable="currentTool === 'connect'" :is-valid-connection="validConnection" />
            <Handle v-if="node.data.kind !== 'end'" id="bottom" type="source" :position="Position.Bottom" :connectable="currentTool === 'connect'" :is-valid-connection="validConnection" />
            <Handle v-if="node.data.kind === 'decision'" id="left" type="source" :position="Position.Left" :connectable="currentTool === 'connect'" :is-valid-connection="validConnection" />
            <Handle v-if="node.data.kind === 'decision'" id="right" type="source" :position="Position.Right" :connectable="currentTool === 'connect'" :is-valid-connection="validConnection" />
          </div>
        </template>
        <template #edge-doodle="edge">
          <BaseEdge :id="edge.id" :path="flowRoutePath({ x: edge.sourceX, y: edge.sourceY }, { x: edge.targetX, y: edge.targetY }, edge.sourceHandleId || 'bottom')" :marker-end="edge.markerEnd" :interaction-width="20" />
        </template>
      </VueFlow>
      <div v-if="snapGuides.vertical !== null" class="doodle-flow-snap-guide doodle-flow-snap-guide--vertical" data-testid="doodle-flow-snap-guide-vertical" aria-hidden="true" :style="{ left: `${snapGuides.vertical * viewport.zoom + viewport.x}px` }" />
      <div v-if="snapGuides.horizontal !== null" class="doodle-flow-snap-guide doodle-flow-snap-guide--horizontal" data-testid="doodle-flow-snap-guide-horizontal" aria-hidden="true" :style="{ top: `${snapGuides.horizontal * viewport.zoom + viewport.y}px` }" />
      <p v-if="!nodes.length" class="doodle-flow-empty">{{ labels.connectHint }}</p>
    </div>

    <div v-if="selectedNode" class="doodle-flow-inspector">
      <div class="doodle-flow-moves" role="group" :aria-label="labels.select">
        <button v-for="move in moves" :key="move.key" type="button" :aria-label="labels[move.label]" :title="labels[move.label]" :data-testid="`doodle-flow-move-${move.key}`" @click="nudgeSelected(move.x, move.y)"><Icon :name="move.icon" size="sm" /></button>
      </div>
      <button type="button" class="doodle-flow-delete" :aria-label="labels.deleteSelection" :title="labels.deleteSelection" @click="deleteSelection"><Icon name="trash" size="sm" /></button>
    </div>
    <p :id="hintId" class="doodle-flow-hint">{{ labels.keyboardHint }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, unref, watch } from 'vue'
import { BaseEdge, Handle, MarkerType, Position, VueFlow, type Connection, type EdgeMouseEvent, type NodeDragEvent, type NodeMouseEvent, type VueFlowStore } from '@vue-flow/core'
import Icon from '@/components/icons/Icon.vue'
import { canConnectFlowNodes, flowNodeSize, flowRoutePath, layoutFlowchart, renderFlowchartPng, snapshotFlowchart, snapFlowchartNodes, type DoodleBackground, type DoodleFlowchartLabels, type DoodleFlowDocument, type DoodleFlowEdge, type DoodleFlowNode, type DoodleFlowNodeKind, type DoodleFlowTool } from './doodleFlowchart'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'

const props = withDefaults(defineProps<{ labels: DoodleFlowchartLabels; background?: DoodleBackground; tool?: string; active?: boolean }>(), { background: 'transparent', tool: 'select', active: true })
const emit = defineEmits<{ 'update:tool': [tool: DoodleFlowTool]; status: [message: string]; 'history-change': [value: {canUndo: boolean; canRedo: boolean}] }>()
const rootRef = ref<HTMLElement | null>(null)
const canvasRef = ref<HTMLElement | null>(null)
const nodes = ref<DoodleFlowNode[]>([])
const edges = ref<DoodleFlowEdge[]>([])
const viewport = ref({ x: 0, y: 0, zoom: 1 })
const selectedNodeIds = ref<string[]>([])
const selectedEdgeIds = ref<string[]>([])
const snapGuides = ref<{ vertical: number | null; horizontal: number | null }>({ vertical: null, horizontal: null })
const currentTool = ref<DoodleFlowTool>('select')
const labelDraft = ref('')
const editingNodeId = ref<string | null>(null)
const spaceDown = ref(false)
const past = ref<DoodleFlowDocument[]>([])
const future = ref<DoodleFlowDocument[]>([])
const nodeKinds: DoodleFlowNodeKind[] = ['start', 'process', 'decision', 'end']
const flowId = `doodle-flow-${Math.random().toString(36).slice(2, 10)}`
const hintId = `${flowId}-hint`
const hasUndo = computed(() => past.value.length > 0)
const hasRedo = computed(() => future.value.length > 0)
const selectedNode = computed(() => nodes.value.find(node => selectedNodeIds.value.includes(node.id)))
const isPanning = computed(() => currentTool.value === 'pan' || spaceDown.value)
const edgeOptions = { type: 'doodle', markerEnd: { type: MarkerType.ArrowClosed, color: 'var(--color-text-secondary)' } }
const moves = [
  { key: 'up', x: 0, y: -10, label: 'moveUp', icon: 'arrowUp' },
  { key: 'down', x: 0, y: 10, label: 'moveDown', icon: 'arrowDown' },
  { key: 'left', x: -10, y: 0, label: 'moveLeft', icon: 'arrowLeft' },
  { key: 'right', x: 10, y: 0, label: 'moveRight', icon: 'arrowRight' },
] as const
let instance: VueFlowStore | undefined
let nextId = 0
let beforeDrag: DoodleFlowDocument | undefined

const snapshot = () => snapshotFlowchart(nodes.value, edges.value, viewport.value)
const core = (doc: DoodleFlowDocument) => JSON.stringify([doc.nodes, doc.edges])
function record(previous: DoodleFlowDocument): void {
  if (core(previous) === core(snapshot())) return
  past.value.push(previous)
  if (past.value.length > 80) past.value.shift()
  future.value = []
}
function hydrate(doc: DoodleFlowDocument): void {
  const copied = snapshotFlowchart(doc.nodes, doc.edges, doc.viewport)
  nodes.value = copied.nodes
  edges.value = copied.edges
  // History edits objects; the user's current pan/zoom remains stable.
  clearSelection()
}
function undo(): void {
  commitLabel()
  const previous = past.value.pop()
  if (!previous) return
  future.value.push(snapshot())
  hydrate(previous)
}
function redo(): void {
  commitLabel()
  const next = future.value.pop()
  if (!next) return
  past.value.push(snapshot())
  hydrate(next)
}
function clear(): void {
  nodes.value = []
  edges.value = []
  past.value = []
  future.value = []
  clearSelection()
}
function clearSelection(): void {
  selectedNodeIds.value = []
  selectedEdgeIds.value = []
  editingNodeId.value = null
  labelDraft.value = ''
  instance?.removeSelectedElements()
}
function selectNode(id: string): void {
  commitLabel()
  selectedNodeIds.value = [id]
  selectedEdgeIds.value = []
  labelDraft.value = nodes.value.find(node => node.id === id)?.data.label || ''
}
function syncSelection(): void {
  commitLabel()
  selectedNodeIds.value = instance ? unref(instance.getSelectedNodes).map(node => node.id) : []
  selectedEdgeIds.value = instance ? unref(instance.getSelectedEdges).map(edge => edge.id) : []
  labelDraft.value = selectedNode.value?.data.label || ''
}
function addNode(kind: DoodleFlowNodeKind): void {
  commitLabel()
  const previous = snapshot()
  const bounds = canvasRef.value?.getBoundingClientRect()
  const width = bounds?.width || 800
  const size = flowNodeSize(kind)
  const columnCount = Math.max(1, Math.floor((width / viewport.value.zoom - 80) / 224))
  const startX = (40 - viewport.value.x) / viewport.value.zoom
  const startY = (40 - viewport.value.y) / viewport.value.zoom
  let cell = 0
  let position = { x: startX, y: startY }
  // Search empty cells instead of recycling offsets, including after nodes are moved.
  while (nodes.value.some(node => {
    const other = flowNodeSize(node.data.kind)
    return position.x < node.position.x + other.width + 20 && position.x + size.width + 20 > node.position.x
      && position.y < node.position.y + other.height + 20 && position.y + size.height + 20 > node.position.y
  })) {
    cell++
    position = { x: startX + cell % columnCount * 224, y: startY + Math.floor(cell / columnCount) * 168 }
  }
  const node: DoodleFlowNode = {
    id: `node-${++nextId}`,
    type: 'doodle',
    position,
    data: { kind, label: props.labels[kind] },
  }
  nodes.value = [...nodes.value, node]
  selectNode(node.id)
  record(previous)
  if (instance) void nextTick(() => {
    const right = (position.x + size.width) * viewport.value.zoom + viewport.value.x
    const bottom = (position.y + size.height) * viewport.value.zoom + viewport.value.y
    if (right > width - 20 || bottom > (bounds?.height || 440) - 20) fitView()
  })
}
function arrangeFlow(): void {
  commitLabel()
  if (!nodes.value.length) return
  const previous = snapshot()
  nodes.value = layoutFlowchart(nodes.value, edges.value)
  record(previous)
  void nextTick(fitView)
}
function validConnection(connection: Pick<Connection, 'source' | 'target'> & Partial<Connection>): boolean {
  return canConnectFlowNodes({ nodes: nodes.value, edges: edges.value }, connection)
}
function connect(connection: Pick<Connection, 'source' | 'target'> & Partial<Connection>): void {
  if (currentTool.value !== 'connect' || !validConnection(connection)) return
  const previous = snapshot()
  edges.value = [...edges.value, { id: `edge-${++nextId}`, type: 'doodle', source: connection.source, target: connection.target,
    sourceHandle: connection.sourceHandle || 'bottom', targetHandle: 'top', markerEnd: edgeOptions.markerEnd }]
  record(previous)
}
function nodeClicked({ node }: NodeMouseEvent): void {
  if (currentTool.value === 'connect') return
  if (instance) syncSelection()
  else selectNode(node.id)
}
function blockHandleDrag(event: MouseEvent | TouchEvent): void {
  const target = event.target
  if (currentTool.value === 'connect' && target instanceof Element && target.closest('.vue-flow__handle')) {
    event.stopPropagation()
  }
}
function nodeDoubleClicked({ node }: NodeMouseEvent): void {
  if (currentTool.value !== 'select') return
  selectNode(node.id)
  editingNodeId.value = node.id
  labelDraft.value = node.data.label
  void nextTick(() => {
    const input = rootRef.value?.querySelector<HTMLInputElement>('[data-testid="doodle-flow-label-editor"]')
    input?.focus()
    input?.select()
  })
}
function edgeClicked({ edge }: EdgeMouseEvent): void {
  commitLabel()
  if (instance) syncSelection()
  else { selectedNodeIds.value = []; selectedEdgeIds.value = [edge.id] }
}
function dragStarted({ node, nodes: dragged }: NodeDragEvent): void {
  commitLabel()
  beforeDrag = snapshot()
  snapGuides.value = { vertical: null, horizontal: null }
  selectedNodeIds.value = dragged?.length ? dragged.map(item => item.id) : [node.id]
  selectedEdgeIds.value = []
  labelDraft.value = nodes.value.find(item => item.id === selectedNodeIds.value[0])?.data.label || ''
}
function dragMoved({ node, nodes: dragged }: NodeDragEvent): void {
  const movingIds = dragged?.length ? dragged.map(item => item.id) : [node.id]
  const snapped = snapFlowchartNodes(nodes.value, movingIds, viewport.value.zoom, 10)
  snapGuides.value = {
    vertical: snapped.verticalGuide ?? null,
    horizontal: snapped.horizontalGuide ?? null,
  }
}
function dragStopped({ node, nodes: dragged }: NodeDragEvent): void {
  const movingIds = dragged?.length ? dragged.map(item => item.id) : [node.id]
  const moving = new Set(movingIds)
  const snapped = snapFlowchartNodes(nodes.value, movingIds, viewport.value.zoom, 10)
  if (snapped.dx || snapped.dy) {
    nodes.value = nodes.value.map(item => moving.has(item.id)
      ? { ...item, position: { x: item.position.x + snapped.dx, y: item.position.y + snapped.dy } } : item)
  }
  snapGuides.value = { vertical: null, horizontal: null }
  if (beforeDrag) record(beforeDrag)
  beforeDrag = undefined
}
function commitLabel(): void {
  const editingId = editingNodeId.value
  const node = nodes.value.find(item => item.id === editingId)
  if (!editingId || !node) return
  const label = labelDraft.value.slice(0, 120)
  if (label !== node.data.label) {
    const previous = snapshot()
    nodes.value = nodes.value.map(item => item.id === editingId ? { ...item, data: { ...item.data, label } } : item)
    record(previous)
  }
  editingNodeId.value = null
}
function cancelLabelEdit(event: KeyboardEvent): void {
  if (!editingNodeId.value) return
  event.preventDefault()
  const node = nodes.value.find(item => item.id === editingNodeId.value)
  labelDraft.value = node?.data.label || ''
  editingNodeId.value = null
}
function commitLabelFromKeyboard(event: KeyboardEvent): void {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  commitLabel()
}
function deleteSelection(): void {
  commitLabel()
  if (!selectedNodeIds.value.length && !selectedEdgeIds.value.length) return
  const previous = snapshot()
  const deleted = new Set(selectedNodeIds.value)
  nodes.value = nodes.value.filter(node => !deleted.has(node.id))
  edges.value = edges.value.filter(edge => !deleted.has(edge.source) && !deleted.has(edge.target) && !selectedEdgeIds.value.includes(edge.id))
  record(previous)
  clearSelection()
}
function nudgeSelected(dx: number, dy: number): void {
  if (!selectedNodeIds.value.length) return
  const previous = snapshot()
  nodes.value = nodes.value.map(node => selectedNodeIds.value.includes(node.id)
    ? { ...node, position: { x: node.position.x + dx, y: node.position.y + dy } } : node)
  record(previous)
}
function setTool(tool: string): void {
  commitLabel()
  currentTool.value = tool === 'pan' || tool === 'connect' ? tool : 'select'
  emit('update:tool', currentTool.value)
}
function initialize(flow: VueFlowStore): void { instance = flow }
function zoomBy(factor: number): void {
  const zoom = Math.min(3, Math.max(.2, viewport.value.zoom * factor))
  if (!instance) { viewport.value = { ...viewport.value, zoom }; return }
  void instance.zoomTo(zoom)
  void nextTick(() => { if (instance) viewport.value = instance.getViewport() })
}
function fitView(): void { if (instance && nodes.value.length) void instance.fitView({ padding: .2, duration: 0 }) }
function focusCanvas(): void { canvasRef.value?.focus({ preventScroll: true }) }
function isEditable(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && !!target.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"])')
}
function handleKeydown(event: KeyboardEvent): void {
  if (!props.active || event.defaultPrevented || event.isComposing || event.keyCode === 229 || isEditable(event.target)) return
  const key = event.key.toLowerCase()
  const command = event.ctrlKey || event.metaKey
  let handled = true
  if (command && key === 'z') event.shiftKey ? redo() : undo()
  else if (command && key === 'y') redo()
  else if (command || event.altKey) return
  else if (event.key === ' ') spaceDown.value = true
  else if (key === 'v') setTool('select')
  else if (key === 'h') setTool('pan')
  else if (key === 'a') setTool('connect')
  else if (event.key === 'Delete' || event.key === 'Backspace') deleteSelection()
  else if (event.key === 'Escape') { spaceDown.value = false; clearSelection(); return }
  else if (event.key.startsWith('Arrow') && selectedNodeIds.value.length) {
    const distance = event.shiftKey ? 50 : 10
    nudgeSelected(event.key === 'ArrowRight' ? distance : event.key === 'ArrowLeft' ? -distance : 0,
      event.key === 'ArrowDown' ? distance : event.key === 'ArrowUp' ? -distance : 0)
  } else if (event.key === 'Enter') {
    const nodeElement = event.target instanceof Element ? event.target.closest('.vue-flow__node[data-id]') : null
    const id = nodeElement?.getAttribute('data-id')
    if (id) {
      const node = nodes.value.find(item => item.id === id)
      if (node) {
        if (instance && currentTool.value !== 'connect') {
          instance.removeSelectedElements()
          const graphNode = instance.findNode(id)
          if (graphNode) instance.addSelectedNodes([graphNode])
        }
        nodeClicked({ node, event } as unknown as NodeMouseEvent)
      }
    } else {
      const edgeElement = event.target instanceof Element ? event.target.closest('.vue-flow__edge[data-id]') : null
      const edgeId = edgeElement?.getAttribute('data-id')
      const edge = edges.value.find(item => item.id === edgeId)
      if (edge) {
        commitLabel()
        instance?.removeSelectedElements()
        const graphEdge = instance?.findEdge(edge.id)
        if (graphEdge) instance?.addSelectedEdges([graphEdge])
        selectedNodeIds.value = []
        selectedEdgeIds.value = [edge.id]
      } else handled = false
    }
  } else handled = false
  if (handled) { event.preventDefault(); event.stopPropagation() }
}
function handleKeyup(event: KeyboardEvent): void { if (event.key === ' ') spaceDown.value = false }
function getPngCanvas(): HTMLCanvasElement | null {
  commitLabel()
  const root = rootRef.value
  const style = root ? getComputedStyle(root) : undefined
  const token = (name: string, fallback: string) => style?.getPropertyValue(name).trim() || fallback
  return renderFlowchartPng(snapshot(), { background: props.background, palette: {
    fill: token('--color-surface-raised', '#ffffff'), text: token('--color-text-primary', '#111111'),
    border: token('--color-border-strong', '#888888'), line: token('--color-text-secondary', '#555555'),
    fontFamily: style?.fontFamily,
  } })
}
watch(() => props.tool, value => { if (value !== currentTool.value) setTool(value) }, { immediate: true })
watch(() => props.active, value => { if (!value) { spaceDown.value = false; snapGuides.value = { vertical: null, horizontal: null }; commitLabel() } })
watch([hasUndo, hasRedo], ([canUndo, canRedo]) => emit('history-change', { canUndo, canRedo }), { immediate: true })
function releaseSpace(): void { spaceDown.value = false }
window.addEventListener('blur', releaseSpace)
window.addEventListener('keyup', handleKeyup)
onBeforeUnmount(() => { window.removeEventListener('blur', releaseSpace); window.removeEventListener('keyup', handleKeyup) })
defineExpose({ undo, redo, clear, deleteSelection, nudgeSelected, getPngCanvas, focusCanvas, setTool, hasUndo, hasRedo, handleKeydown, handleKeyup })
</script>

<style scoped>
.doodle-flowchart { display: flex; min-width: 0; flex: 1; flex-direction: column; gap: 12px; color: var(--color-text-primary); }
.doodle-flow-toolbar, .doodle-flow-inspector { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 8px; }
.doodle-flow-toolbar__spacer { flex: 1; }
.doodle-flowchart button { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 7px; padding: 7px 10px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; font: inherit; font-size: 13px; transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease; }
.doodle-flowchart button:hover:not(:disabled) { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.doodle-flowchart button:disabled { opacity: .5; cursor: not-allowed; }
.doodle-flowchart button:focus-visible, .doodle-flowchart input:focus-visible, .doodle-flowchart select:focus-visible, .doodle-flow-canvas:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.doodle-flow-zoom { min-width: 44px; text-align: center; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--color-text-secondary); }
.doodle-flow-canvas { position: relative; width: 100%; height: clamp(300px, 52vh, 640px); min-height: 300px; overflow: hidden; border: 1px solid var(--color-border); border-radius: 10px; background: var(--color-surface-soft); isolation: isolate; }
.doodle-flowchart--white .doodle-flow-canvas { background: #fff; }
.doodle-flowchart--dark .doodle-flow-canvas { background: #0d1210; }
.doodle-flow-empty { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; padding: 24px; margin: 0; color: var(--color-text-muted); font-size: 13px; text-align: center; pointer-events: none; }
.doodle-flow-snap-guide { position: absolute; z-index: 10; background: var(--color-primary); opacity: .75; pointer-events: none; }
.doodle-flow-snap-guide--vertical { top: 0; bottom: 0; width: 1px; }
.doodle-flow-snap-guide--horizontal { left: 0; right: 0; height: 1px; }
.doodle-flow-inspector { min-height: 42px; }
.doodle-flow-moves { display: flex; gap: 4px; }
.doodle-flow-delete { margin-left: auto; }
.doodle-flow-hint { margin: 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.doodle-flow-node { position: relative; display: flex; align-items: center; justify-content: center; color: var(--color-text-primary); }
.doodle-flow-node__face { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; fill: var(--color-surface-raised); stroke: var(--color-border-strong); stroke-width: 1.5; }
.doodle-flow-node.is-selected .doodle-flow-node__face { stroke: var(--color-primary); stroke-width: 2.5; }
.doodle-flow-node__label { position: relative; max-width: 124px; max-height: 51px; overflow: hidden; overflow-wrap: anywhere; text-align: center; font-size: 14px; line-height: 17px; white-space: pre-wrap; }
.doodle-flow-node--decision .doodle-flow-node__label { max-width: 92px; }
.doodle-flow-node__editor { position: relative; z-index: 1; width: calc(100% - 32px); min-width: 0; max-width: 124px; min-height: 32px; padding: 3px 5px; border: 1px solid var(--color-primary-border); border-radius: 3px; background: var(--color-surface-raised); color: var(--color-text-primary); font: inherit; font-size: 14px; line-height: 17px; text-align: center; }
.doodle-flow-node--decision .doodle-flow-node__editor { max-width: 92px; }
.doodle-flowchart :deep(.vue-flow__node-doodle) { border: 0; padding: 0; background: transparent; border-radius: 0; box-shadow: none; }
.doodle-flowchart :deep(.vue-flow__node:focus-visible) { outline: 2px solid var(--color-primary); outline-offset: 5px; border-radius: 8px; }
.doodle-flowchart :deep(.vue-flow__edge-path) { stroke: var(--color-text-secondary); stroke-width: 2; }
.doodle-flowchart :deep(.vue-flow__edge.selected .vue-flow__edge-path) { stroke: var(--color-primary); stroke-width: 3; }
.doodle-flowchart :deep(.vue-flow__handle) { width: 10px; height: 10px; border: 2px solid var(--color-surface-raised); background: var(--color-primary); }
.doodle-flowchart :deep(.vue-flow__handle:hover), .doodle-flowchart :deep(.vue-flow__handle:focus-visible) { outline: 5px solid var(--color-primary-soft); }
.doodle-flowchart :deep(.vue-flow__selection) { border-color: var(--color-primary-border); background: var(--color-primary-soft); }
@media (pointer: coarse) { .doodle-flowchart button, .doodle-flowchart input, .doodle-flowchart select { min-height: 44px; } .doodle-flowchart :deep(.vue-flow__handle) { width: 14px; height: 14px; } }
@media (max-width: 540px) { .doodle-flow-toolbar__spacer { flex-basis: 100%; } .doodle-flow-canvas { height: 380px; } .doodle-flow-toolbar button { flex-grow: 1; } .doodle-flow-inspector { gap: 10px; } }
@media (prefers-reduced-motion: reduce) { .doodle-flowchart button { transition: none; } }
@media (forced-colors: active) { .doodle-flow-node__face { fill: Canvas; stroke: CanvasText; } .doodle-flow-node__label { color: CanvasText; } .doodle-flowchart :deep(.vue-flow__edge-path) { stroke: CanvasText; } .doodle-flowchart button, .doodle-flow-canvas { border-color: CanvasText; } }
</style>
