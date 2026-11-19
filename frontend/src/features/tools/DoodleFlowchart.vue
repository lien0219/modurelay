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
      <span class="doodle-flow-toolbar__spacer" />
      <button type="button" :aria-label="labels.zoomOut" :title="labels.zoomOut" @click="zoomBy(.8)"><Icon name="minus" size="sm" /></button>
      <output class="doodle-flow-zoom">{{ Math.round(viewport.zoom * 100) }}%</output>
      <button type="button" :aria-label="labels.zoomIn" :title="labels.zoomIn" @click="zoomBy(1.25)"><Icon name="plus" size="sm" /></button>
      <button type="button" :aria-label="labels.fitView" :title="labels.fitView" @click="fitView"><Icon name="fitScreen" size="sm" /></button>
    </div>

    <div v-if="currentTool === 'connect'" class="doodle-flow-connect" role="group" :aria-label="labels.connect">
      <select v-model="sourceId" data-testid="doodle-flow-source" :aria-label="labels.sourceNode || labels.connectHint">
        <option value="" disabled>{{ labels.sourceNode || labels.start }}</option>
        <option v-for="node in nodes.filter(n => n.data.kind !== 'end')" :key="node.id" :value="node.id">{{ node.data.label }}</option>
      </select>
      <Icon name="arrowRight" size="sm" aria-hidden="true" />
      <select v-model="targetId" data-testid="doodle-flow-target" :aria-label="labels.targetNode || labels.nodeLabel">
        <option value="" disabled>{{ labels.targetNode || labels.end }}</option>
        <option v-for="node in nodes.filter(n => n.data.kind !== 'start')" :key="node.id" :value="node.id">{{ node.data.label }}</option>
      </select>
      <button type="button" data-testid="doodle-flow-connect" :disabled="!validConnection({source: sourceId, target: targetId})" @click="connect({source: sourceId, target: targetId})">{{ labels.connect }}</button>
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
        :selection-on-drag="!isPanning && currentTool === 'select'"
        :pan-activation-key-code="null"
        :selection-key-code="null"
        :delete-key-code="null"
        :disable-keyboard-a11y="true"
        :connect-on-click="true"
        :zoom-on-double-click="false"
        :prevent-scrolling="false"
        :node-drag-threshold="4"
        :is-valid-connection="validConnection"
        :default-marker-color="'var(--color-text-secondary)'"
        @init="initialize"
        @connect="connect"
        @node-click="nodeClicked"
        @edge-click="edgeClicked"
        @pane-click="clearSelection"
        @node-drag-start="dragStarted"
        @node-drag-stop="dragStopped"
        @selection-drag-start="dragStarted"
        @selection-drag-stop="dragStopped"
        @selection-end="syncSelection"
        @viewport-change-end="viewport = $event"
      >
        <template #node-doodle="node">
          <div class="doodle-flow-node" :class="[`doodle-flow-node--${node.data.kind}`, { 'is-selected': selectedNodeIds.includes(node.id) }]" :style="{width: `${flowNodeSize(node.data.kind).width}px`, height: `${flowNodeSize(node.data.kind).height}px`}" :aria-label="node.data.label">
            <svg class="doodle-flow-node__face" :viewBox="`0 0 160 ${flowNodeSize(node.data.kind).height}`" aria-hidden="true" data-flow-face>
              <polygon v-if="node.data.kind === 'decision'" points="80,1 159,52 80,103 1,52" />
              <rect v-else-if="node.data.kind === 'process'" x="1" y="1" width="158" height="62" rx="10" />
              <ellipse v-else cx="80" cy="32" rx="79" ry="31" />
            </svg>
            <span class="doodle-flow-node__label">{{ node.data.label }}</span>
            <Handle v-if="node.data.kind !== 'start'" id="top" type="target" :position="Position.Top" />
            <Handle v-if="node.data.kind !== 'end'" id="bottom" type="source" :position="Position.Bottom" />
            <Handle v-if="node.data.kind === 'decision'" id="left" type="source" :position="Position.Left" />
            <Handle v-if="node.data.kind === 'decision'" id="right" type="source" :position="Position.Right" />
          </div>
        </template>
        <template #edge-doodle="edge">
          <BaseEdge :id="edge.id" :path="flowRoutePath({ x: edge.sourceX, y: edge.sourceY }, { x: edge.targetX, y: edge.targetY }, edge.sourceHandleId || 'bottom')" :marker-end="edge.markerEnd" :interaction-width="20" />
        </template>
      </VueFlow>
      <p v-if="!nodes.length" class="doodle-flow-empty">{{ labels.connectHint }}</p>
    </div>

    <div v-if="selectedNode" class="doodle-flow-inspector">
      <label class="doodle-flow-label">
        <span>{{ labels.nodeLabel }}</span>
        <input :value="selectedNode.data.label" data-testid="doodle-flow-label" maxlength="120" @input="labelDraft = ($event.target as HTMLInputElement).value" @change="commitLabel" @blur="commitLabel" @keydown.enter="commitLabelFromKeyboard" />
      </label>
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
import { canConnectFlowNodes, flowNodeSize, flowRoutePath, renderFlowchartPng, snapshotFlowchart, type DoodleBackground, type DoodleFlowchartLabels, type DoodleFlowDocument, type DoodleFlowEdge, type DoodleFlowNode, type DoodleFlowNodeKind, type DoodleFlowTool } from './doodleFlowchart'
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
const currentTool = ref<DoodleFlowTool>('select')
const sourceId = ref('')
const targetId = ref('')
const labelDraft = ref('')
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
  sourceId.value = ''
  targetId.value = ''
  clearSelection()
}
function clearSelection(): void {
  selectedNodeIds.value = []
  selectedEdgeIds.value = []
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
function validConnection(connection: Pick<Connection, 'source' | 'target'> & Partial<Connection>): boolean {
  return canConnectFlowNodes({ nodes: nodes.value, edges: edges.value }, connection)
}
function connect(connection: Pick<Connection, 'source' | 'target'> & Partial<Connection>): void {
  if (!validConnection(connection)) return
  const previous = snapshot()
  edges.value = [...edges.value, { id: `edge-${++nextId}`, type: 'doodle', source: connection.source, target: connection.target,
    sourceHandle: connection.sourceHandle || 'bottom', targetHandle: 'top', markerEnd: edgeOptions.markerEnd }]
  record(previous)
}
function nodeClicked({ node }: NodeMouseEvent): void {
  if (currentTool.value === 'connect') {
    if (!sourceId.value || sourceId.value === node.id) sourceId.value = node.id
    else { targetId.value = node.id; connect({ source: sourceId.value, target: targetId.value }); sourceId.value = '' }
    return
  }
  if (instance) syncSelection()
  else selectNode(node.id)
}
function edgeClicked({ edge }: EdgeMouseEvent): void {
  commitLabel()
  if (instance) syncSelection()
  else { selectedNodeIds.value = []; selectedEdgeIds.value = [edge.id] }
}
function dragStarted({ node, nodes: dragged }: NodeDragEvent): void {
  commitLabel()
  beforeDrag = snapshot()
  selectedNodeIds.value = dragged?.length ? dragged.map(item => item.id) : [node.id]
  selectedEdgeIds.value = []
  labelDraft.value = nodes.value.find(item => item.id === selectedNodeIds.value[0])?.data.label || ''
}
function dragStopped(): void {
  if (beforeDrag) record(beforeDrag)
  beforeDrag = undefined
}
function commitLabel(): void {
  const node = selectedNode.value
  if (!node || labelDraft.value === node.data.label) return
  const previous = snapshot()
  const label = labelDraft.value.slice(0, 120)
  nodes.value = nodes.value.map(item => item.id === node.id ? { ...item, data: { ...item.data, label } } : item)
  record(previous)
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
  currentTool.value = tool === 'pan' || tool === 'connect' ? tool : 'select'
  sourceId.value = ''
  targetId.value = ''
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
watch(() => props.active, value => { if (!value) { spaceDown.value = false; commitLabel() } })
watch([hasUndo, hasRedo], ([canUndo, canRedo]) => emit('history-change', { canUndo, canRedo }), { immediate: true })
function releaseSpace(): void { spaceDown.value = false }
window.addEventListener('blur', releaseSpace)
window.addEventListener('keyup', handleKeyup)
onBeforeUnmount(() => { window.removeEventListener('blur', releaseSpace); window.removeEventListener('keyup', handleKeyup) })
defineExpose({ undo, redo, clear, deleteSelection, nudgeSelected, getPngCanvas, focusCanvas, setTool, hasUndo, hasRedo, handleKeydown, handleKeyup })
</script>

<style scoped>
.doodle-flowchart { display: flex; min-width: 0; flex: 1; flex-direction: column; gap: 12px; color: var(--color-text-primary); }
.doodle-flow-toolbar, .doodle-flow-connect, .doodle-flow-inspector { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 8px; }
.doodle-flow-toolbar__spacer { flex: 1; }
.doodle-flowchart button { display: inline-flex; min-height: 36px; align-items: center; justify-content: center; gap: 7px; padding: 7px 10px; border: 1px solid var(--color-border); border-radius: 8px; background: var(--color-surface); color: var(--color-text-secondary); cursor: pointer; font: inherit; font-size: 13px; transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease; }
.doodle-flowchart button:hover:not(:disabled) { border-color: var(--color-primary-border); background: var(--color-primary-soft); color: var(--color-primary); }
.doodle-flowchart button:disabled { opacity: .5; cursor: not-allowed; }
.doodle-flowchart button:focus-visible, .doodle-flowchart input:focus-visible, .doodle-flowchart select:focus-visible, .doodle-flow-canvas:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.doodle-flow-zoom { min-width: 44px; text-align: center; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--color-text-secondary); }
.doodle-flow-connect select, .doodle-flow-label input { min-width: 0; min-height: 36px; padding: 7px 10px; border: 1px solid var(--color-border-strong); border-radius: 8px; background: var(--color-surface); color: var(--color-text-primary); font: inherit; font-size: 13px; }
.doodle-flow-connect select { flex: 1 1 140px; max-width: 280px; }
.doodle-flow-canvas { position: relative; width: 100%; height: clamp(300px, 52vh, 640px); min-height: 300px; overflow: hidden; border: 1px solid var(--color-border); border-radius: 10px; background: var(--color-surface-soft); isolation: isolate; }
.doodle-flowchart--white .doodle-flow-canvas { background: #fff; }
.doodle-flowchart--dark .doodle-flow-canvas { background: #0d1210; }
.doodle-flow-empty { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; padding: 24px; margin: 0; color: var(--color-text-muted); font-size: 13px; text-align: center; pointer-events: none; }
.doodle-flow-inspector { min-height: 42px; }
.doodle-flow-label { display: flex; flex: 1 1 240px; min-width: 0; align-items: center; gap: 10px; font-size: 12px; color: var(--color-text-secondary); }
.doodle-flow-label > span { flex: 0 0 auto; }
.doodle-flow-label input { width: 100%; max-width: 440px; }
.doodle-flow-moves { display: flex; gap: 4px; }
.doodle-flow-delete { margin-left: auto; }
.doodle-flow-hint { margin: 0; color: var(--color-text-muted); font-size: 12px; line-height: 1.6; }
.doodle-flow-node { position: relative; display: flex; align-items: center; justify-content: center; color: var(--color-text-primary); }
.doodle-flow-node__face { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; fill: var(--color-surface-raised); stroke: var(--color-border-strong); stroke-width: 1.5; }
.doodle-flow-node.is-selected .doodle-flow-node__face { stroke: var(--color-primary); stroke-width: 2.5; }
.doodle-flow-node__label { position: relative; max-width: 124px; max-height: 51px; overflow: hidden; overflow-wrap: anywhere; text-align: center; font-size: 14px; line-height: 17px; white-space: pre-wrap; }
.doodle-flow-node--decision .doodle-flow-node__label { max-width: 92px; }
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
