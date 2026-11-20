import type { Connection, Edge, EdgeMarkerType, Node, ViewportTransform } from '@vue-flow/core'

export type DoodleFlowNodeKind = 'start' | 'process' | 'decision' | 'end'
export type DoodleFlowTool = 'select' | 'pan' | 'connect'
export type DoodleBackground = 'transparent' | 'white' | 'dark'
export interface DoodleFlowNodeData { kind: DoodleFlowNodeKind; label: string }
export interface DoodleFlowNode { id: string; type: 'doodle'; position: { x: number; y: number }; data: DoodleFlowNodeData }
export interface DoodleFlowEdge {
  id: string
  type?: 'doodle'
  source: string
  target: string
  sourceHandle?: string | null
  targetHandle?: string | null
  markerEnd?: EdgeMarkerType
}
export interface DoodleFlowDocument {
  nodes: DoodleFlowNode[]
  edges: DoodleFlowEdge[]
  viewport: ViewportTransform
}
export interface DoodleFlowchartLabels {
  tools: string
  start: string
  end: string
  process: string
  decision: string
  nodeLabel: string
  deleteSelection: string
  connectHint: string
  keyboardHint: string
  zoomIn: string
  zoomOut: string
  fitView: string
  arrange: string
  select: string
  pan: string
  connect: string
  moveUp: string
  moveDown: string
  moveLeft: string
  moveRight: string
  autoLayout?: string
}
interface FlowPoint { x: number; y: number }
export interface DoodleFlowPalette { fill: string; text: string; border: string; line: string; fontFamily?: string }

export function flowNodeSize(kind: DoodleFlowNodeKind): { width: number; height: number } {
  return { width: 160, height: kind === 'decision' ? 104 : 64 }
}

export function layoutFlowchart(
  nodes: readonly DoodleFlowNode[],
  edges: readonly DoodleFlowEdge[],
): DoodleFlowNode[] {
  if (!nodes.length) return []

  const nodeById = new Map(nodes.map(node => [node.id, node]))
  const outgoing = new Map(nodes.map(node => [node.id, new Set<string>()]))
  const incoming = new Map(nodes.map(node => [node.id, new Set<string>()]))
  for (const edge of edges) {
    if (!nodeById.has(edge.source) || !nodeById.has(edge.target) || edge.source === edge.target) continue
    outgoing.get(edge.source)!.add(edge.target)
    incoming.get(edge.target)!.add(edge.source)
  }

  // Condense cycles before ranking so every downstream node still follows its parents.
  const visited = new Set<string>()
  const finishOrder: string[] = []
  for (const node of nodes) {
    if (visited.has(node.id)) continue
    const stack: Array<{ id: string; expanded: boolean }> = [{ id: node.id, expanded: false }]
    while (stack.length) {
      const frame = stack.pop()!
      if (frame.expanded) {
        finishOrder.push(frame.id)
        continue
      }
      if (visited.has(frame.id)) continue
      visited.add(frame.id)
      stack.push({ id: frame.id, expanded: true })
      for (const target of outgoing.get(frame.id)!) {
        if (!visited.has(target)) stack.push({ id: target, expanded: false })
      }
    }
  }

  const componentById = new Map<string, number>()
  const components: string[][] = []
  for (const id of finishOrder.reverse()) {
    if (componentById.has(id)) continue
    const componentId = components.length
    const component: string[] = []
    const stack = [id]
    componentById.set(id, componentId)
    while (stack.length) {
      const current = stack.pop()!
      component.push(current)
      for (const parent of incoming.get(current)!) {
        if (componentById.has(parent)) continue
        componentById.set(parent, componentId)
        stack.push(parent)
      }
    }
    components.push(component)
  }

  const componentOutgoing = components.map(() => new Set<number>())
  const componentIncomingCount = components.map(() => 0)
  for (const source of nodes) {
    const sourceComponent = componentById.get(source.id)!
    for (const targetId of outgoing.get(source.id)!) {
      const targetComponent = componentById.get(targetId)!
      if (sourceComponent === targetComponent || componentOutgoing[sourceComponent]!.has(targetComponent)) continue
      componentOutgoing[sourceComponent]!.add(targetComponent)
      componentIncomingCount[targetComponent]!++
    }
  }

  const componentRank = components.map(() => 0)
  const ready = componentIncomingCount.flatMap((count, id) => count === 0 ? [id] : [])
  for (let index = 0; index < ready.length; index++) {
    const source = ready[index]!
    for (const target of componentOutgoing[source]!) {
      componentRank[target] = Math.max(componentRank[target]!, componentRank[source]! + 1)
      componentIncomingCount[target]!--
      if (componentIncomingCount[target] === 0) ready.push(target)
    }
  }

  const indexById = new Map(nodes.map((node, index) => [node.id, index]))
  const connected = nodes.filter(node => incoming.get(node.id)!.size > 0 || outgoing.get(node.id)!.size > 0)
  const isolated = nodes.filter(node => incoming.get(node.id)!.size === 0 && outgoing.get(node.id)!.size === 0)
  const rankById = new Map(connected.map(node => [node.id, componentRank[componentById.get(node.id)!]!]))
  const maxRank = Math.max(-1, ...rankById.values())
  const positions = new Map<string, { x: number; y: number }>()
  const layerWidths = new Map<number, number>()
  for (const node of connected) {
    const rank = rankById.get(node.id)!
    layerWidths.set(rank, (layerWidths.get(rank) || 0) + 1)
  }
  const widestLayer = Math.max(0, ...layerWidths.values())

  for (let rank = 0; rank <= maxRank; rank++) {
    const layer = connected.filter(node => rankById.get(node.id) === rank)
    const branchPriority = (node: DoodleFlowNode) => {
      const priorities: number[] = edges
        .filter(edge => edge.target === node.id && rankById.get(edge.source) !== undefined && rankById.get(edge.source)! < rank)
        .map(edge => edge.sourceHandle === 'left' ? -1 : edge.sourceHandle === 'right' ? 1 : 0)
      return priorities.length ? priorities.reduce<number>((sum, value) => sum + value, 0) / priorities.length : 0
    }
    const parentCenter = (node: DoodleFlowNode) => {
      const parents = [...incoming.get(node.id)!]
        .map(parentId => positions.get(parentId))
        .filter((position): position is { x: number; y: number } => !!position)
      if (!parents.length) return Number.POSITIVE_INFINITY
      return parents.reduce((sum, parent) => sum + parent.x + 80, 0) / parents.length
    }
    layer.sort((left, right) => parentCenter(left) - parentCenter(right)
      || branchPriority(left) - branchPriority(right)
      || indexById.get(left.id)! - indexById.get(right.id)!)
    const layerOffset = (widestLayer - layer.length) * 224 / 2
    layer.forEach((node, column) => positions.set(node.id, { x: 40 + layerOffset + column * 224, y: 40 + rank * 176 }))
  }

  const isolatedRank = maxRank + 1
  isolated.forEach((node, column) => positions.set(node.id, { x: 40 + column * 224, y: 40 + isolatedRank * 176 }))
  return nodes.map(node => ({ ...node, position: positions.get(node.id) || { x: 40, y: 40 } }))
}

export function snapFlowchartNodes(
  nodes: readonly DoodleFlowNode[],
  movingIds: readonly string[],
  zoom: number,
  tolerance: number,
): { dx: number; dy: number; verticalGuide?: number; horizontalGuide?: number } {
  const moving = new Set(movingIds)
  const movingNodes = nodes.filter(node => moving.has(node.id))
  const stationaryNodes = nodes.filter(node => !moving.has(node.id))
  if (!movingNodes.length || !stationaryNodes.length) return { dx: 0, dy: 0 }

  const safeZoom = Number.isFinite(zoom) && zoom > 0 ? zoom : 1
  const limit = Math.max(0, tolerance) / safeZoom
  const closest = (axis: 'x' | 'y') => {
    let best: { delta: number; guide: number } | undefined
    for (const movingNode of movingNodes) {
      const movingSize = flowNodeSize(movingNode.data.kind)
      const movingStart = movingNode.position[axis]
      const movingLength = axis === 'x' ? movingSize.width : movingSize.height
      const movingFeatures = [
        { value: movingStart, center: false },
        { value: movingStart + movingLength / 2, center: true },
        { value: movingStart + movingLength, center: false },
      ]
      for (const fixedNode of stationaryNodes) {
        const fixedSize = flowNodeSize(fixedNode.data.kind)
        const fixedStart = fixedNode.position[axis]
        const fixedLength = axis === 'x' ? fixedSize.width : fixedSize.height
        const fixedFeatures = [
          { value: fixedStart, center: false },
          { value: fixedStart + fixedLength / 2, center: true },
          { value: fixedStart + fixedLength, center: false },
        ]
        for (let movingIndex = 0; movingIndex < movingFeatures.length; movingIndex++) {
          for (let fixedIndex = 0; fixedIndex < fixedFeatures.length; fixedIndex++) {
            if (movingFeatures[movingIndex]!.center !== fixedFeatures[fixedIndex]!.center) continue
            const delta = fixedFeatures[fixedIndex]!.value - movingFeatures[movingIndex]!.value
            if (Math.abs(delta) > limit || (best && Math.abs(delta) >= Math.abs(best.delta))) continue
            best = { delta, guide: fixedFeatures[fixedIndex]!.value }
          }
        }
      }
    }
    return best
  }

  const vertical = closest('x')
  const horizontal = closest('y')
  return {
    dx: vertical?.delta || 0,
    dy: horizontal?.delta || 0,
    ...(vertical ? { verticalGuide: vertical.guide } : {}),
    ...(horizontal ? { horizontalGuide: horizontal.guide } : {}),
  }
}

/** Keep the local flow document independent of Vue Flow's measured DOM/store fields. */
export function snapshotFlowchart(
  nodes: readonly Pick<Node<DoodleFlowNodeData>, 'id' | 'position' | 'data'>[],
  edges: readonly Edge[],
  viewport: ViewportTransform = { x: 0, y: 0, zoom: 1 },
): DoodleFlowDocument {
  return {
    nodes: nodes.map((node) => ({
      id: node.id,
      type: 'doodle',
      position: { x: node.position.x, y: node.position.y },
      data: { kind: node.data?.kind ?? 'process', label: node.data?.label ?? '' },
    })),
    edges: edges.map((edge) => ({
      id: edge.id,
      type: 'doodle',
      source: edge.source,
      target: edge.target,
      sourceHandle: edge.sourceHandle || 'bottom',
      targetHandle: edge.targetHandle || 'top',
    })),
    viewport: { x: viewport.x, y: viewport.y, zoom: viewport.zoom },
  }
}

export function canConnectFlowNodes(
  document: Pick<DoodleFlowDocument, 'nodes' | 'edges'>,
  connection: Pick<Connection, 'source' | 'target'> & Partial<Pick<Connection, 'sourceHandle' | 'targetHandle'>>,
): boolean {
  if (connection.source === connection.target) return false
  const source = document.nodes.find((node) => node.id === connection.source)
  const target = document.nodes.find((node) => node.id === connection.target)
  if (!source || !target || source.data.kind === 'end' || target.data.kind === 'start') return false
  const sourceHandle = connection.sourceHandle || 'bottom'
  if (!['bottom', ...(source.data.kind === 'decision' ? ['left', 'right'] : [])].includes(sourceHandle)) return false
  if (connection.targetHandle && connection.targetHandle !== 'top') return false
  return !document.edges.some((edge) => (
    edge.source === connection.source && edge.target === connection.target
    && (edge.sourceHandle || 'bottom') === sourceHandle && (edge.targetHandle || 'top') === 'top'
  ))
}

/** The SVG editor and PNG renderer share the same orthogonal connector geometry. */
export function flowRoute(from: FlowPoint, to: FlowPoint, side: string = 'bottom'): FlowPoint[] {
  if (side === 'left' || side === 'right') {
    const exitX = from.x + (side === 'left' ? -36 : 36)
    return [from, { x: exitX, y: from.y }, { x: exitX, y: to.y - 28 }, { x: to.x, y: to.y - 28 }, to]
  }
  if (to.y >= from.y + 48) {
    const middleY = from.y + (to.y - from.y) / 2
    return [from, { x: from.x, y: middleY }, { x: to.x, y: middleY }, to]
  }
  const exitX = Math.max(from.x, to.x) + 116
  return [from, { x: from.x, y: from.y + 28 }, { x: exitX, y: from.y + 28 },
    { x: exitX, y: to.y - 28 }, { x: to.x, y: to.y - 28 }, to]
}

export function flowRoutePath(from: FlowPoint, to: FlowPoint, side: string = 'bottom'): string {
  return flowRoute(from, to, side).map((point, index) => `${index === 0 ? 'M' : 'L'} ${point.x} ${point.y}`).join(' ')
}

function edgeRoute(edge: DoodleFlowEdge, nodes: Map<string, DoodleFlowNode>): FlowPoint[] {
  const source = nodes.get(edge.source)
  const target = nodes.get(edge.target)
  if (!source || !target) return []
  const size = flowNodeSize(source.data.kind)
  const handle = edge.sourceHandle || 'bottom'
  const from = handle === 'left'
    ? { x: source.position.x, y: source.position.y + size.height / 2 }
    : handle === 'right'
      ? { x: source.position.x + size.width, y: source.position.y + size.height / 2 }
      : { x: source.position.x + size.width / 2, y: source.position.y + size.height }
  return flowRoute(from, { x: target.position.x + flowNodeSize(target.data.kind).width / 2, y: target.position.y }, handle)
}

function roundedRectangle(ctx: CanvasRenderingContext2D, width: number, height: number): void {
  const radius = 10
  ctx.moveTo(radius, 0)
  ctx.lineTo(width - radius, 0)
  ctx.quadraticCurveTo(width, 0, width, radius)
  ctx.lineTo(width, height - radius)
  ctx.quadraticCurveTo(width, height, width - radius, height)
  ctx.lineTo(radius, height)
  ctx.quadraticCurveTo(0, height, 0, height - radius)
  ctx.lineTo(0, radius)
  ctx.quadraticCurveTo(0, 0, radius, 0)
}

function labelLines(ctx: CanvasRenderingContext2D, label: string, maxWidth: number): string[] {
  const lines: string[] = []
  let line = ''
  for (const char of Array.from(label)) {
    if (char === '\n' || (line && ctx.measureText(line + char).width > maxWidth)) {
      lines.push(line)
      line = char === '\n' ? '' : char
    } else line += char
  }
  if (line || !lines.length) lines.push(line)
  if (lines.length > 3) {
    lines.length = 3
    let last = lines[2]!
    while (last && ctx.measureText(last + '…').width > maxWidth) last = last.slice(0, -1)
    lines[2] = last + '…'
  }
  return lines
}

/** Native Canvas rendering includes node faces, text and arrowheads, without DOM rasterization. */
export function renderFlowchartPng(
  document: DoodleFlowDocument,
  options: { background: DoodleBackground; palette: DoodleFlowPalette },
): HTMLCanvasElement | null {
  try {
    const nodes = document.nodes.filter((node) => Number.isFinite(node.position.x) && Number.isFinite(node.position.y))
    const lookup = new Map(nodes.map(node => [node.id, node]))
    const routes = document.edges.map((edge) => edgeRoute(edge, lookup)).filter((points) => points.length > 1)
    const points = nodes.flatMap((node) => {
      const size = flowNodeSize(node.data.kind)
      return [node.position, { x: node.position.x + size.width, y: node.position.y + size.height }]
    }).concat(routes.flat())
    const padding = 40
    let minX = points.length ? Infinity : 0
    let minY = points.length ? Infinity : 0
    let maxX = points.length ? -Infinity : 240
    let maxY = points.length ? -Infinity : 120
    for (const point of points) {
      minX = Math.min(minX, point.x); minY = Math.min(minY, point.y)
      maxX = Math.max(maxX, point.x); maxY = Math.max(maxY, point.y)
    }
    const width = Math.max(320, maxX - minX + padding * 2)
    const height = Math.max(200, maxY - minY + padding * 2)
    const scale = Math.min(2, 4096 / width, 4096 / height, Math.sqrt(8000000 / (width * height)))
    const canvas = globalThis.document.createElement('canvas')
    canvas.width = Math.max(1, Math.floor(width * scale))
    canvas.height = Math.max(1, Math.floor(height * scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) return null
    if (options.background !== 'transparent') {
      ctx.fillStyle = options.background === 'white' ? '#ffffff' : '#0d1210'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
    }
    ctx.setTransform(scale, 0, 0, scale, (padding - minX) * scale, (padding - minY) * scale)
    ctx.lineWidth = 2
    ctx.lineCap = 'round'
    ctx.lineJoin = 'round'
    for (const points of routes) {
      ctx.beginPath()
      ctx.strokeStyle = options.palette.line
      ctx.moveTo(points[0]!.x, points[0]!.y)
      for (const point of points.slice(1)) ctx.lineTo(point.x, point.y)
      ctx.stroke()
      const tip = points.at(-1)!
      const before = points.at(-2)!
      const angle = Math.atan2(tip.y - before.y, tip.x - before.x)
      ctx.beginPath()
      ctx.moveTo(tip.x, tip.y)
      ctx.lineTo(tip.x - 10 * Math.cos(angle - Math.PI / 6), tip.y - 10 * Math.sin(angle - Math.PI / 6))
      ctx.lineTo(tip.x - 10 * Math.cos(angle + Math.PI / 6), tip.y - 10 * Math.sin(angle + Math.PI / 6))
      ctx.closePath()
      ctx.fillStyle = options.palette.line
      ctx.fill()
    }
    for (const node of nodes) {
      const { width: nodeWidth, height: nodeHeight } = flowNodeSize(node.data.kind)
      ctx.save()
      ctx.translate(node.position.x, node.position.y)
      ctx.beginPath()
      if (node.data.kind === 'decision') {
        ctx.moveTo(nodeWidth / 2, 0)
        ctx.lineTo(nodeWidth, nodeHeight / 2)
        ctx.lineTo(nodeWidth / 2, nodeHeight)
        ctx.lineTo(0, nodeHeight / 2)
        ctx.closePath()
      } else if (node.data.kind === 'start' || node.data.kind === 'end') {
        ctx.ellipse(nodeWidth / 2, nodeHeight / 2, nodeWidth / 2, nodeHeight / 2, 0, 0, Math.PI * 2)
      } else roundedRectangle(ctx, nodeWidth, nodeHeight)
      ctx.fillStyle = options.palette.fill
      ctx.strokeStyle = options.palette.border
      ctx.fill()
      ctx.stroke()
      ctx.fillStyle = options.palette.text
      ctx.font = `500 14px ${options.palette.fontFamily || 'sans-serif'}`
      ctx.textAlign = 'center'
      ctx.textBaseline = 'middle'
      const lines = labelLines(ctx, node.data.label, node.data.kind === 'decision' ? 92 : 124)
      lines.forEach((line, index) => ctx.fillText(line, nodeWidth / 2, nodeHeight / 2 + (index - (lines.length - 1) / 2) * 17))
      ctx.restore()
    }
    return canvas
  } catch {
    return null
  }
}
