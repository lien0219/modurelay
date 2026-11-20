import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { VueFlow } from '@vue-flow/core'
import DoodleFlowchart from '../DoodleFlowchart.vue'
import type { DoodleFlowchartLabels } from '../doodleFlowchart'

const labels: DoodleFlowchartLabels = {
  tools: 'Flowchart tools', start: 'Start', end: 'End', process: 'Process', decision: 'Decision',
  nodeLabel: 'Node label', deleteSelection: 'Delete selection', connectHint: 'Click connection points',
  keyboardHint: 'Shortcuts', zoomIn: 'Zoom in', zoomOut: 'Zoom out', fitView: 'Fit canvas',
  arrange: 'Arrange flow', select: 'Select', pan: 'Pan', connect: 'Connect',
  moveUp: 'Move up', moveDown: 'Move down', moveLeft: 'Move left', moveRight: 'Move right',
}

describe('Doodle flowchart with the real Vue Flow store', () => {
  it('keeps a clicked connection through model synchronization, duplicate attempts, undo and redo', async () => {
    // jsdom has no hit testing; Vue Flow falls back to the clicked handle's DOM attributes.
    const elementFromPoint = Object.getOwnPropertyDescriptor(document, 'elementFromPoint')
    Object.defineProperty(document, 'elementFromPoint', { configurable: true, value: () => null })
    const wrapper = mount(DoodleFlowchart, { props: { labels, tool: 'connect' }, attachTo: document.body })
    try {
      await wrapper.get('[data-testid="doodle-flow-add-start"]').trigger('click')
      await wrapper.get('[data-testid="doodle-flow-add-process"]').trigger('click')
      const flow = wrapper.findComponent(VueFlow)
      const source = () => wrapper.get('.vue-flow__node[data-id="node-1"] [data-handleid="bottom"]')
      const target = () => wrapper.get('.vue-flow__node[data-id="node-2"] [data-handleid="top"]')

      await source().trigger('mousedown', { button: 0 })
      await source().trigger('mouseup', { button: 0 })
      await source().trigger('click')
      await target().trigger('mousedown', { button: 0 })
      await target().trigger('mouseup', { button: 0 })
      await target().trigger('click')
      await flushPromises()
      expect(flow.props('edges')).toEqual([
        expect.objectContaining({ source: 'node-1', sourceHandle: 'bottom', target: 'node-2', targetHandle: 'top' }),
      ])

      await source().trigger('click')
      await target().trigger('click')
      await flushPromises()
      expect(flow.props('edges')).toHaveLength(1)

      const api = wrapper.vm as unknown as { undo(): void; redo(): void }
      api.undo()
      await flushPromises()
      expect(flow.props('edges')).toHaveLength(0)
      expect(flow.props('nodes')).toHaveLength(2)
      api.redo()
      await flushPromises()
      expect(flow.props('edges')).toHaveLength(1)

      await wrapper.get('[data-testid="doodle-flow-arrange"]').trigger('click')
      await flushPromises()
      expect(flow.props('edges')).toHaveLength(1)
    } finally {
      wrapper.unmount()
      if (elementFromPoint) Object.defineProperty(document, 'elementFromPoint', elementFromPoint)
      else Reflect.deleteProperty(document, 'elementFromPoint')
    }
  })
})
