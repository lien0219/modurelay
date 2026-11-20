import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import DoodleFlowchart from '../DoodleFlowchart.vue'
import type { DoodleFlowchartLabels, DoodleFlowNode } from '../doodleFlowchart'

vi.mock('@vue-flow/core', async (original) => {
  const actual = await original<Record<string, unknown>>()
  return {
    ...actual,
    Handle: defineComponent({
      name: 'Handle',
      props: ['id', 'type', 'connectable', 'position'],
      emits: ['pointerStart'],
      template: '<button type="button" class="vue-flow__handle" :data-handle-id="id" :data-handle-type="type" @mousedown="$emit(\'pointerStart\')" @click.stop />',
    }),
    VueFlow: defineComponent({
      name: 'VueFlow',
      props: ['nodes', 'edges', 'panOnDrag', 'nodesDraggable', 'nodesConnectable', 'connectOnClick'],
      emits: ['connect', 'nodeClick', 'nodeDoubleClick', 'edgeClick', 'paneClick', 'nodeDragStart', 'nodeDrag', 'nodeDragStop', 'selectionDragStart', 'selectionDrag', 'selectionDragStop', 'viewportChange', 'update:nodes', 'update:edges', 'init', 'selectionEnd'],
      setup(props, { emit }) {
        const source = ref<{ nodeId: string; handleId: string } | null>(null)
        function connectFromClickedHandle(event: MouseEvent): void {
          if (!props.nodesConnectable || !props.connectOnClick) return
          const handle = (event.target as HTMLElement).closest<HTMLElement>('.vue-flow__handle')
          if (!handle) return
          const nodeId = handle.closest<HTMLElement>('[data-node-id]')?.dataset.nodeId
          const handleId = handle.dataset.handleId
          if (!nodeId || !handleId) return
          if (handle.dataset.handleType === 'source') {
            source.value = { nodeId, handleId }
          } else if (source.value) {
            emit('connect', { source: source.value.nodeId, sourceHandle: source.value.handleId, target: nodeId, targetHandle: handleId })
            source.value = null
          }
        }
        return { connectFromClickedHandle }
      },
      template: '<div class="flow-test-viewport" @click.capture="connectFromClickedHandle"><div v-for="node in nodes" :key="node.id" class="vue-flow__node" :data-id="node.id" :data-node-id="node.id" tabindex="0" @click="$emit(\'nodeClick\', {node, event: $event})" @dblclick="$emit(\'nodeDoubleClick\', {node, event: $event})"><slot name="node-doodle" v-bind="node" /></div><svg><g v-for="edge in edges" :key="edge.id" class="vue-flow__edge" :data-id="edge.id" tabindex="0" /></svg></div>',
    }),
  }
})
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span aria-hidden="true" />' } }))

const labels: DoodleFlowchartLabels = {
  tools: 'Flowchart tools',
  start: 'Start', end: 'End', process: 'Process', decision: 'Decision', nodeLabel: 'Node label',
  deleteSelection: 'Delete selection', connectHint: 'Choose source and destination', keyboardHint: 'Shortcuts',
  zoomIn: 'Zoom in', zoomOut: 'Zoom out', fitView: 'Fit view', arrange: 'Arrange flow', select: 'Select', pan: 'Pan', connect: 'Connect',
  moveUp: 'Move up', moveDown: 'Move down', moveLeft: 'Move left', moveRight: 'Move right', autoLayout: 'Auto arrange',
}
type FlowApi = {
  undo(): void
  redo(): void
  clear(): void
  deleteSelection(): void
  getPngCanvas(): HTMLCanvasElement | null
  setTool(tool: string): void
  hasUndo: boolean
  hasRedo: boolean
}

enableAutoUnmount(afterEach)
beforeEach(() => vi.clearAllMocks())
afterEach(() => vi.restoreAllMocks())
const setup = () => {
  const wrapper = mount(DoodleFlowchart, { props: { labels, background: 'transparent' }, attachTo: document.body })
  return { wrapper, api: wrapper.vm as unknown as FlowApi, flow: () => wrapper.findComponent({ name: 'VueFlow' }) }
}

describe('Doodle flowchart editor', () => {
  it('adds independent shapes, edits a label and supports undo and redo', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    expect(flow().props('nodes')).toHaveLength(2)
    expect(wrapper.find('[data-testid="doodle-flow-label"]').exists()).toBe(false)
    const selected = flow().props('nodes')[1] as DoodleFlowNode
    await wrapper.get(`[data-node-id="${selected.id}"]`).trigger('dblclick')
    const editor = wrapper.get<HTMLInputElement>('[data-testid="doodle-flow-label-editor"]')
    await editor.setValue('Review input')
    await editor.trigger('blur')
    expect(flow().props('nodes')[1].data.label).toBe('Review input')
    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[1].data.label).toBe('Process')
    api.redo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[1].data.label).toBe('Review input')
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: true, canRedo: false }])
  })

  it('records inline label editing once when Enter is followed by blur', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const node = flow().props('nodes')[0] as DoodleFlowNode
    await wrapper.get(`[data-node-id="${node.id}"]`).trigger('dblclick')
    const editor = wrapper.get<HTMLInputElement>('[data-testid="doodle-flow-label-editor"]')
    await editor.setValue('Approved')
    await editor.trigger('keydown', { key: 'Enter', isComposing: false })
    await editor.trigger('blur')

    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[0].data.label).toBe('Process')
    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')).toHaveLength(0)
  })

  it('places newly added nodes in distinct grid cells without obscuring earlier nodes', async () => {
    const { wrapper, flow } = setup()
    for (let index = 0; index < 7; index++) await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const positions = (flow().props('nodes') as DoodleFlowNode[]).map(node => `${node.position.x},${node.position.y}`)
    expect(new Set(positions).size).toBe(7)
  })

  it('arranges branches by their connections and records the whole arrangement as one edit', async () => {
    const { wrapper, api, flow } = setup()
    for (const kind of ['start', 'decision', 'process', 'process', 'end', 'process'] as const) {
      await wrapper.get(`[data-testid="doodle-flow-add-${kind}"]`).trigger('click')
    }
    const initialNodes = flow().props('nodes') as DoodleFlowNode[]
    const [start, decision, left, right, end] = initialNodes
    api.setTool('connect')
    for (const connection of [
      { source: start!.id, target: decision!.id },
      { source: decision!.id, target: left!.id, sourceHandle: 'left' },
      { source: decision!.id, target: right!.id, sourceHandle: 'right' },
      { source: left!.id, target: end!.id },
      { source: right!.id, target: end!.id },
    ]) flow().vm.$emit('connect', connection)
    await wrapper.vm.$nextTick()

    await wrapper.get('[data-testid="doodle-flow-arrange"]').trigger('click')
    await wrapper.vm.$nextTick()
    const arrangedNodes = flow().props('nodes') as DoodleFlowNode[]
    const byId = new Map(arrangedNodes.map(node => [node.id, node]))
    expect(byId.get(start!.id)!.position.y).toBeLessThan(byId.get(decision!.id)!.position.y)
    expect(byId.get(left!.id)!.position.y).toBe(byId.get(right!.id)!.position.y)
    expect(byId.get(left!.id)!.position.x).toBeLessThan(byId.get(right!.id)!.position.x)
    expect(byId.get(end!.id)!.position.y).toBeGreaterThan(byId.get(left!.id)!.position.y)
    expect(byId.get(initialNodes[5]!.id)!.position.y).toBeGreaterThan(byId.get(end!.id)!.position.y)
    expect(flow().props('edges')).toHaveLength(5)

    api.undo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)).toEqual(initialNodes.map(node => node.position))
    expect(flow().props('edges')).toHaveLength(5)
    api.redo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)).toEqual(arrangedNodes.map(node => node.position))
  })

  it('accepts connections through Vue Flow and prevents duplicate and reverse-terminal edges', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    const [start, end] = flow().props('nodes') as DoodleFlowNode[]
    api.setTool('connect')
    flow().vm.$emit('connect', { source: start!.id, target: end!.id, sourceHandle: 'bottom', targetHandle: 'top' })
    await wrapper.vm.$nextTick()
    expect(flow().props('edges')).toHaveLength(1)
    flow().vm.$emit('connect', { source: start!.id, target: end!.id })
    flow().vm.$emit('connect', { source: end!.id, target: start!.id })
    await wrapper.vm.$nextTick()
    expect(flow().props('edges')).toHaveLength(1)
    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('edges')).toHaveLength(0)
    api.redo()
    await wrapper.vm.$nextTick()
    expect(flow().props('edges')).toHaveLength(1)
  })

  it('connects only through clicked connection points in connect mode', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const [start, process] = flow().props('nodes') as DoodleFlowNode[]
    expect(flow().props('nodesConnectable')).toBe(false)
    expect(wrapper.find('[data-testid="doodle-flow-source"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="doodle-flow-target"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="doodle-flow-connect"]').exists()).toBe(false)
    api.setTool('connect')
    await wrapper.vm.$nextTick()
    expect(flow().props('nodesConnectable')).toBe(true)
    const sourceHandle = wrapper.get(`[data-node-id="${start!.id}"] [data-handle-id="bottom"]`)
    await sourceHandle.trigger('mousedown')
    expect(wrapper.findComponent({ name: 'Handle' }).emitted('pointerStart')).toBeUndefined()
    await wrapper.get(`[data-node-id="${start!.id}"]`).trigger('click')
    await wrapper.get(`[data-node-id="${process!.id}"]`).trigger('click')
    expect(flow().props('edges')).toHaveLength(0)
    await sourceHandle.trigger('click')
    await wrapper.get(`[data-node-id="${process!.id}"]`).trigger('click')
    expect(flow().props('edges')).toHaveLength(0)
    await wrapper.get(`[data-node-id="${process!.id}"] [data-handle-id="top"]`).trigger('click')
    expect(flow().props('edges')).toHaveLength(1)
    api.setTool('select')
    await wrapper.get(`[data-node-id="${process!.id}"]`).trigger('click')
    expect(flow().props('edges')).toHaveLength(1)
    const previousY = flow().props('nodes')[1].position.y
    await wrapper.get('[data-testid="doodle-flow-move-down"]').trigger('click')
    expect(flow().props('nodes')[1].position.y).toBe(previousY + 10)
  })

  it('records a node drag as one edit and deletes a selected edge without deleting nodes', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const node = flow().props('nodes')[0] as DoodleFlowNode
    const initialPosition = { ...node.position }
    flow().vm.$emit('nodeDragStart', { node, nodes: [node], event: new MouseEvent('mousedown') })
    const moved = { ...node, position: { x: node.position.x + 70, y: node.position.y + 40 } }
    flow().vm.$emit('update:nodes', [moved])
    flow().vm.$emit('nodeDragStop', { node: moved, nodes: [moved], event: new MouseEvent('mouseup') })
    await wrapper.vm.$nextTick()
    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[0].position).toEqual(initialPosition)
    api.redo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[0].position).toEqual(moved.position)

    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    const end = flow().props('nodes')[1] as DoodleFlowNode
    api.setTool('connect')
    flow().vm.$emit('connect', { source: node.id, target: end.id })
    await wrapper.vm.$nextTick()
    flow().vm.$emit('edgeClick', { edge: flow().props('edges')[0], event: new MouseEvent('click') })
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')).toHaveLength(2)
    expect(flow().props('edges')).toHaveLength(0)
  })

  it('previews edge and center-line snaps while dragging and commits the aligned position once on release', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const [fixed, moving] = flow().props('nodes') as DoodleFlowNode[]
    const initial = [
      { ...fixed!, position: { x: 100, y: 100 } },
      { ...moving!, position: { x: 268, y: 170 } },
    ]
    flow().vm.$emit('update:nodes', initial)
    await wrapper.vm.$nextTick()
    const dragged = { ...initial[1]!, position: { x: 268, y: 170 } }
    flow().vm.$emit('nodeDragStart', { node: dragged, nodes: [dragged], event: new MouseEvent('mousedown') })
    flow().vm.$emit('nodeDrag', { node: dragged, nodes: [dragged], event: new MouseEvent('mousemove') })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-testid="doodle-flow-snap-guide-vertical"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doodle-flow-snap-guide-horizontal"]').exists()).toBe(true)
    expect((flow().props('nodes') as DoodleFlowNode[])[1]!.position).toEqual({ x: 268, y: 170 })

    flow().vm.$emit('nodeDragStop', { node: dragged, nodes: [dragged], event: new MouseEvent('mouseup') })
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[])[1]!.position).toEqual({ x: 260, y: 164 })
    expect(wrapper.find('[data-testid="doodle-flow-snap-guide-vertical"]').exists()).toBe(false)

    api.undo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)).toEqual(initial.map(node => node.position))
    api.redo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[])[1]!.position).toEqual({ x: 260, y: 164 })
  })

  it('deletes the actual box selection instead of the previously clicked node', async () => {
    const { wrapper, api, flow } = setup()
    for (let i = 0; i < 3; i++) await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const currentNodes = flow().props('nodes') as DoodleFlowNode[]
    flow().vm.$emit('init', { getSelectedNodes: currentNodes.slice(0, 2), getSelectedEdges: [], removeSelectedElements: vi.fn() })
    flow().vm.$emit('selectionEnd', new MouseEvent('mouseup'))
    await wrapper.vm.$nextTick()
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes').map((node: DoodleFlowNode) => node.id)).toEqual([currentNodes[2]!.id])
  })

  it('uses the current zoom for snap tolerance before the viewport interaction ends', async () => {
    const { wrapper, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const [fixed, moving] = flow().props('nodes') as DoodleFlowNode[]
    const initial = [
      { ...fixed!, position: { x: 100, y: 100 } },
      { ...moving!, position: { x: 500, y: 500 } },
    ]
    flow().vm.$emit('update:nodes', initial)
    await wrapper.vm.$nextTick()
    flow().vm.$emit('nodeDragStart', { node: initial[1], nodes: [initial[1]], event: new MouseEvent('mousedown') })
    const dragged = { ...initial[1]!, position: { x: 268, y: 170 } }
    flow().vm.$emit('update:nodes', [initial[0], dragged])
    flow().vm.$emit('viewportChange', { x: 80, y: 36, zoom: 2 })
    flow().vm.$emit('nodeDrag', { node: dragged, nodes: [dragged], event: new MouseEvent('mousemove') })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-testid="doodle-flow-snap-guide-vertical"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="doodle-flow-snap-guide-horizontal"]').exists()).toBe(false)
    flow().vm.$emit('nodeDragStop', { node: dragged, nodes: [dragged], event: new MouseEvent('mouseup') })
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[1].position).toEqual(dragged.position)
  })

  it('snaps a multi-selection as one translation and undoes it once for paired Vue Flow drag events', async () => {
    const { wrapper, api, flow } = setup()
    for (let index = 0; index < 3; index++) await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const current = flow().props('nodes') as DoodleFlowNode[]
    const initial = current.map((node, index) => ({ ...node, position: [
      { x: 100, y: 100 }, { x: 600, y: 500 }, { x: 824, y: 500 },
    ][index]! }))
    flow().vm.$emit('update:nodes', initial)
    await wrapper.vm.$nextTick()
    const start = { node: initial[1], nodes: initial.slice(1), event: new MouseEvent('mousedown') }
    // Vue Flow's selection overlay emits both selection and node drag hooks.
    flow().vm.$emit('selectionDragStart', start)
    flow().vm.$emit('nodeDragStart', start)
    const dragged = initial.slice(1).map(node => ({ ...node, position: { x: node.position.x - 332, y: node.position.y - 330 } }))
    flow().vm.$emit('update:nodes', [initial[0], ...dragged])
    const stop = { node: dragged[0], nodes: dragged, event: new MouseEvent('mouseup') }
    flow().vm.$emit('selectionDragStop', stop)
    flow().vm.$emit('nodeDragStop', stop)
    await wrapper.vm.$nextTick()
    const snapped = (flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)
    expect(snapped).toEqual([{ x: 100, y: 100 }, { x: 260, y: 164 }, { x: 484, y: 164 }])

    api.undo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)).toEqual(initial.map(node => node.position))
    api.redo()
    await wrapper.vm.$nextTick()
    expect((flow().props('nodes') as DoodleFlowNode[]).map(node => node.position)).toEqual(snapped)
  })

  it('keeps modified click selection consistent with the Vue Flow store', async () => {
    const { wrapper, api, flow } = setup()
    for (let i = 0; i < 3; i++) await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const currentNodes = flow().props('nodes') as DoodleFlowNode[]
    flow().vm.$emit('init', { getSelectedNodes: currentNodes.slice(0, 2), getSelectedEdges: [], removeSelectedElements: vi.fn() })
    flow().vm.$emit('nodeClick', { node: currentNodes[1], event: new MouseEvent('click', { shiftKey: true }) })
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes').map((node: DoodleFlowNode) => node.id)).toEqual([currentNodes[2]!.id])
  })

  it('protects input editing and IME while enabling focused editor keyboard nudge and pan', async () => {
    const { wrapper, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-decision"]').trigger('click')
    const originalX = flow().props('nodes')[0].position.x
    await wrapper.get(`[data-node-id="${(flow().props('nodes')[0] as DoodleFlowNode).id}"]`).trigger('dblclick')
    await wrapper.get('[data-testid="doodle-flow-label-editor"]').trigger('keydown', { key: 'ArrowRight' })
    expect(flow().props('nodes')[0].position.x).toBe(originalX)
    await wrapper.trigger('keydown', { key: 'Delete', isComposing: true })
    expect(flow().props('nodes')).toHaveLength(1)
    await wrapper.trigger('keydown', { key: 'ArrowRight' })
    expect(flow().props('nodes')[0].position.x).toBe(originalX + 10)
    await wrapper.trigger('keydown', { key: ' ' })
    expect(flow().props('panOnDrag')).toBe(true)
    await wrapper.trigger('keyup', { key: ' ' })
    expect(flow().props('panOnDrag')).toEqual([1])
    await wrapper.trigger('keydown', { key: ' ' })
    window.dispatchEvent(new KeyboardEvent('keyup', { key: ' ' }))
    await wrapper.vm.$nextTick()
    expect(flow().props('panOnDrag')).toEqual([1])
  })

  it('does not commit a label while Enter is confirming an IME composition', async () => {
    const { wrapper, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    await wrapper.get(`[data-node-id="${(flow().props('nodes')[0] as DoodleFlowNode).id}"]`).trigger('dblclick')
    const input = wrapper.get<HTMLInputElement>('[data-testid="doodle-flow-label-editor"]')
    input.element.value = '中文输入'
    await input.trigger('input')
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    expect(flow().props('nodes')[0].data.label).toBe('Process')
    await input.trigger('keydown', { key: 'Enter', isComposing: false })
    expect(flow().props('nodes')[0].data.label).toBe('中文输入')
  })

  it('selects a keyboard-focused node before Enter and Delete act on it', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    const currentNodes = flow().props('nodes') as DoodleFlowNode[]
    const selected: DoodleFlowNode[] = []
    flow().vm.$emit('init', {
      get getSelectedNodes() { return selected }, getSelectedEdges: [],
      findNode: (id: string) => currentNodes.find(node => node.id === id),
      addSelectedNodes: (nodes: DoodleFlowNode[]) => selected.push(...nodes), removeSelectedElements: () => selected.splice(0),
    })
    await wrapper.get(`[data-node-id="${currentNodes[0]!.id}"]`).trigger('keydown', { key: 'Enter' })
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes').map((node: DoodleFlowNode) => node.id)).toEqual([currentNodes[1]!.id])
  })

  it('selects a focused SVG edge with Enter before deleting only that edge', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    const [source, target] = flow().props('nodes') as DoodleFlowNode[]
    api.setTool('connect')
    flow().vm.$emit('connect', { source: source!.id, target: target!.id })
    await wrapper.vm.$nextTick()
    await wrapper.get('.vue-flow__edge').trigger('keydown', { key: 'Enter' })
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')).toHaveLength(2)
    expect(flow().props('edges')).toHaveLength(0)
  })

  it('clears both history branches and exports all nodes with no DOM-only capture dependency', async () => {
    const context = {
      fillRect: vi.fn(), setTransform: vi.fn(), translate: vi.fn(), beginPath: vi.fn(), moveTo: vi.fn(),
      lineTo: vi.fn(), quadraticCurveTo: vi.fn(), ellipse: vi.fn(), fill: vi.fn(), stroke: vi.fn(),
      save: vi.fn(), restore: vi.fn(), fillText: vi.fn(), measureText: vi.fn(() => ({ width: 30 })), closePath: vi.fn(),
    }
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D)
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    expect(api.getPngCanvas()).toBeInstanceOf(HTMLCanvasElement)
    expect(context.fillText.mock.calls.map(([text]) => text)).toEqual(['Start', 'End'])
    api.undo()
    api.clear()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')).toHaveLength(0)
    expect(api.hasUndo).toBe(false)
    expect(api.hasRedo).toBe(false)
  })
})
