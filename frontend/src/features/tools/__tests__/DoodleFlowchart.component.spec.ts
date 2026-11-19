import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import DoodleFlowchart from '../DoodleFlowchart.vue'
import type { DoodleFlowchartLabels, DoodleFlowNode } from '../doodleFlowchart'

vi.mock('@vue-flow/core', async (original) => {
  const actual = await original<Record<string, unknown>>()
  return {
    ...actual,
    VueFlow: defineComponent({
      name: 'VueFlow',
      props: ['nodes', 'edges', 'panOnDrag', 'nodesDraggable', 'connectOnClick'],
      emits: ['connect', 'nodeClick', 'edgeClick', 'paneClick', 'nodeDragStart', 'nodeDragStop', 'update:nodes', 'update:edges', 'init', 'selectionEnd'],
      template: '<div class="flow-test-viewport"><button v-for="node in nodes" :key="node.id" class="vue-flow__node" :data-id="node.id" :data-node-id="node.id" @click="$emit(\'nodeClick\', {node, event: $event})">{{ node.data.label }}</button><svg><g v-for="edge in edges" :key="edge.id" class="vue-flow__edge" :data-id="edge.id" tabindex="0" /></svg></div>',
    }),
  }
})
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span aria-hidden="true" />' } }))

const labels: DoodleFlowchartLabels = {
  tools: 'Flowchart tools', sourceNode: 'Source node', targetNode: 'Target node',
  start: 'Start', end: 'End', process: 'Process', decision: 'Decision', nodeLabel: 'Node label',
  deleteSelection: 'Delete selection', connectHint: 'Choose source and destination', keyboardHint: 'Shortcuts',
  zoomIn: 'Zoom in', zoomOut: 'Zoom out', fitView: 'Fit view', select: 'Select', pan: 'Pan', connect: 'Connect',
  moveUp: 'Move up', moveDown: 'Move down', moveLeft: 'Move left', moveRight: 'Move right',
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
    await wrapper.get('[data-testid="doodle-flow-label"]').setValue('Review input')
    await wrapper.get('[data-testid="doodle-flow-label"]').trigger('change')
    expect(flow().props('nodes')[1].data.label).toBe('Review input')
    api.undo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[1].data.label).toBe('Process')
    api.redo()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')[1].data.label).toBe('Review input')
    expect(wrapper.emitted('history-change')?.at(-1)).toEqual([{ canUndo: true, canRedo: false }])
  })

  it('places newly added nodes in distinct grid cells without obscuring earlier nodes', async () => {
    const { wrapper, flow } = setup()
    for (let index = 0; index < 7; index++) await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const positions = (flow().props('nodes') as DoodleFlowNode[]).map(node => `${node.position.x},${node.position.y}`)
    expect(new Set(positions).size).toBe(7)
  })

  it('accepts connections through Vue Flow and prevents duplicate and reverse-terminal edges', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-end"]').trigger('click')
    const [start, end] = flow().props('nodes') as DoodleFlowNode[]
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

  it('offers click-operated connections and movement controls as alternatives to dragging', async () => {
    const { wrapper, api, flow } = setup()
    await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
    await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
    const [start, process] = flow().props('nodes') as DoodleFlowNode[]
    api.setTool('connect')
    await wrapper.vm.$nextTick()
    await wrapper.get('[data-testid="doodle-flow-source"]').setValue(start!.id)
    await wrapper.get('[data-testid="doodle-flow-target"]').setValue(process!.id)
    await wrapper.get('[data-testid="doodle-flow-connect"]').trigger('click')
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
    flow().vm.$emit('connect', { source: node.id, target: end.id })
    await wrapper.vm.$nextTick()
    flow().vm.$emit('edgeClick', { edge: flow().props('edges')[0], event: new MouseEvent('click') })
    api.deleteSelection()
    await wrapper.vm.$nextTick()
    expect(flow().props('nodes')).toHaveLength(2)
    expect(flow().props('edges')).toHaveLength(0)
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
    await wrapper.get('[data-testid="doodle-flow-label"]').trigger('keydown', { key: 'ArrowRight' })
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
    const input = wrapper.get<HTMLInputElement>('[data-testid="doodle-flow-label"]')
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
