import { afterEach, describe, expect, it, vi } from 'vitest'
import { canConnectFlowNodes, flowNodeSize, flowRoute, layoutFlowchart, renderFlowchartPng, snapshotFlowchart, snapFlowchartNodes, type DoodleFlowDocument } from '../doodleFlowchart'

const fixture = (): DoodleFlowDocument => ({
  nodes: [
    { id: 'start', type: 'doodle', position: { x: 80, y: 40 }, data: { kind: 'start', label: '开始' } },
    { id: 'process', type: 'doodle', position: { x: 80, y: 220 }, data: { kind: 'process', label: 'Process' } },
  ],
  edges: [{ id: 'edge-1', source: 'start', target: 'process', sourceHandle: 'bottom', targetHandle: 'top' }],
  viewport: { x: 10, y: 20, zoom: 1 },
})
afterEach(() => vi.restoreAllMocks())

describe('Doodle local flow document and geometry', () => {
  it('copies editable fields without Vue Flow DOM/store internals or shared references', () => {
    const source = fixture()
    Object.assign(source.nodes[0]!, { selected: true, dragging: true, computedPosition: { x: 1, y: 2, z: 3 } })
    const snapshot = snapshotFlowchart(source.nodes, source.edges, source.viewport)
    source.nodes[0]!.position.x = 900
    source.nodes[0]!.data.label = 'changed'
    expect(snapshot.nodes[0]).toEqual({ id: 'start', type: 'doodle', position: { x: 80, y: 40 }, data: { kind: 'start', label: '开始' } })
    expect(snapshot.viewport).toEqual({ x: 10, y: 20, zoom: 1 })
  })

  it('rejects duplicate, self, nonexistent and reverse-terminal connections', () => {
    const doc = fixture()
    doc.nodes.push({ id: 'end', type: 'doodle', position: { x: 80, y: 400 }, data: { kind: 'end', label: 'End' } })
    expect(canConnectFlowNodes(doc, { source: 'process', target: 'end' })).toBe(true)
    for (const [source, target] of [['start', 'process'], ['end', 'process'], ['process', 'start'], ['process', 'process'], ['missing', 'process']]) {
      expect(canConnectFlowNodes(doc, { source: source!, target: target! })).toBe(false)
    }
  })

  it('uses consistent decision dimensions and orthogonal routes', () => {
    expect(flowNodeSize('decision')).toEqual({ width: 160, height: 104 })
    for (const side of ['bottom', 'left', 'right']) {
      const points = flowRoute({ x: 80, y: 100 }, { x: 50, y: 20 }, side)
      expect(points[0]).toEqual({ x: 80, y: 100 })
      expect(points.at(-1)).toEqual({ x: 50, y: 20 })
      points.slice(1).forEach((point, i) => expect(point.x === points[i]!.x || point.y === points[i]!.y).toBe(true))
    }
  })

  it('lays connected branches into separate columns and places joins after their parents', () => {
    const nodes = ['start', 'left', 'right', 'join', 'isolated'].map((id, index) => ({
      id, type: 'doodle' as const, position: { x: 900 + index * 17, y: 700 },
      data: { kind: id === 'start' ? 'start' as const : 'process' as const, label: id },
    }))
    const arranged = layoutFlowchart(nodes, [
      { id: 'a', source: 'start', target: 'left' }, { id: 'b', source: 'start', target: 'right' },
      { id: 'c', source: 'left', target: 'join' }, { id: 'd', source: 'right', target: 'join' },
    ])
    const byId = new Map(arranged.map(node => [node.id, node.position]))
    expect(byId.get('start')!.y).toBe(40)
    expect(byId.get('left')!.y).toBe(byId.get('right')!.y)
    expect(byId.get('left')!.x).not.toBe(byId.get('right')!.x)
    const branchCenterX = (byId.get('left')!.x + byId.get('right')!.x) / 2
    expect(byId.get('start')!.x).toBe(branchCenterX)
    expect(byId.get('join')!.x).toBe(branchCenterX)
    expect(byId.get('join')!.y).toBeGreaterThan(byId.get('left')!.y)
    expect(byId.get('isolated')!.y).toBeGreaterThan(byId.get('join')!.y)
  })

  it('places cyclic components safely after acyclic layers without overlapping nodes', () => {
    const nodes = ['start', 'a', 'b', 'downstream', 'isolated'].map((id, index) => ({
      id, type: 'doodle' as const, position: { x: index * 30, y: index * 25 }, data: { kind: 'process' as const, label: id },
    }))
    const arranged = layoutFlowchart(nodes, [
      { id: '1', source: 'start', target: 'a' }, { id: '2', source: 'a', target: 'b' },
      { id: '3', source: 'b', target: 'a' }, { id: '4', source: 'b', target: 'downstream' },
    ])
    expect(new Set(arranged.map(node => `${node.position.x},${node.position.y}`)).size).toBe(nodes.length)
    expect(arranged.find(node => node.id === 'start')!.position.y).toBeLessThan(arranged.find(node => node.id === 'a')!.position.y)
    expect(arranged.find(node => node.id === 'isolated')!.position.y).toBeGreaterThan(arranged.find(node => node.id === 'downstream')!.position.y)
  })

  it('snaps dragged nodes to nearby edges and center lines using a zoom-adjusted tolerance', () => {
    const nodes = [
      { id: 'fixed', type: 'doodle' as const, position: { x: 100, y: 100 }, data: { kind: 'process' as const, label: 'Fixed' } },
      { id: 'moving', type: 'doodle' as const, position: { x: 268, y: 170 }, data: { kind: 'process' as const, label: 'Moving' } },
    ]
    expect(snapFlowchartNodes(nodes, ['moving'], 1, 10)).toEqual({ dx: -8, dy: -6, verticalGuide: 260, horizontalGuide: 164 })
    expect(snapFlowchartNodes(nodes, ['moving'], 2, 10)).toEqual({ dx: 0, dy: 0 })
  })
})

describe('flowchart complete PNG rendering', () => {
  const context = () => ({
    setTransform: vi.fn(), translate: vi.fn(), clearRect: vi.fn(), fillRect: vi.fn(), save: vi.fn(), restore: vi.fn(),
    beginPath: vi.fn(), moveTo: vi.fn(), lineTo: vi.fn(), closePath: vi.fn(), stroke: vi.fn(), fill: vi.fn(),
    quadraticCurveTo: vi.fn(), ellipse: vi.fn(), fillText: vi.fn(), measureText: vi.fn((s: string) => ({ width: s.length * 7 })),
  })
  const palette = { fill: '#151d18', text: '#eaf0eb', border: '#82988a', line: '#b8c8bc' }

  it('renders nodes, labels, connectors and arrowheads over the requested background', () => {
    const ctx = context()
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
    const canvas = renderFlowchartPng(fixture(), { background: 'dark', palette })
    expect(canvas).toBeInstanceOf(HTMLCanvasElement)
    expect(ctx.fillRect).toHaveBeenCalledWith(0, 0, canvas!.width, canvas!.height)
    expect(ctx.fillText.mock.calls.map(([text]) => text)).toEqual(['开始', 'Process'])
    expect(ctx.ellipse).toHaveBeenCalledOnce()
    expect(ctx.quadraticCurveTo).toHaveBeenCalled()
    expect(ctx.fill).toHaveBeenCalledTimes(3)
    expect(ctx.stroke).toHaveBeenCalledTimes(3)
  })

  it('preserves transparency and limits large backing stores', () => {
    const ctx = context()
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
    const doc = fixture()
    doc.nodes[1]!.position = { x: 100000, y: 100000 }
    const canvas = renderFlowchartPng(doc, { background: 'transparent', palette })!
    expect(canvas.width).toBeLessThanOrEqual(4096)
    expect(canvas.height).toBeLessThanOrEqual(4096)
    expect(canvas.width * canvas.height).toBeLessThanOrEqual(8000000)
    expect(ctx.fillRect).not.toHaveBeenCalled()
  })

  it('returns null when the browser cannot create a rendering context', () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
    expect(renderFlowchartPng(fixture(), { background: 'white', palette })).toBeNull()
  })
})
