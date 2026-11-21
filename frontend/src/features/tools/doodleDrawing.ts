export type DrawingTool = 'brush' | 'eraser' | 'select' | 'pan' | 'rectangle' | 'ellipse' | 'diamond' | 'arrow'
export interface DrawingPoint { x: number; y: number }
export interface DrawingObject {
  id: string
  tool: Exclude<DrawingTool, 'select' | 'pan'>
  points: DrawingPoint[]
  color: string
  width: number
}

const round = (value: number) => Math.round(value * 1e10) / 1e10

export function drawingBounds(item: DrawingObject) {
  const xs = item.points.map(point => point.x)
  const ys = item.points.map(point => point.y)
  const x = Math.min(...xs)
  const y = Math.min(...ys)
  return { x, y, width: round(Math.max(...xs) - x), height: round(Math.max(...ys) - y) }
}

export function moveDrawingObject(item: DrawingObject, dx: number, dy: number): DrawingObject {
  return { ...item, points: item.points.map(point => ({ x: round(point.x + dx), y: round(point.y + dy) })) }
}

function distanceToSegment(point: DrawingPoint, start: DrawingPoint, end: DrawingPoint): number {
  const dx = end.x - start.x
  const dy = end.y - start.y
  const length = dx * dx + dy * dy
  const position = length ? Math.max(0, Math.min(1, ((point.x - start.x) * dx + (point.y - start.y) * dy) / length)) : 0
  return Math.hypot(point.x - start.x - position * dx, point.y - start.y - position * dy)
}

export function hitDrawingObject(item: DrawingObject, point: DrawingPoint, width: number, height: number, zoom = 1): boolean {
  if (item.tool === 'eraser' || !item.points.length) return false
  const bounds = drawingBounds(item)
  const tolerance = Math.max(7 / zoom, item.width / 2)
  if (item.tool === 'rectangle' || item.tool === 'ellipse' || item.tool === 'diamond') {
    const x = Math.abs(point.x - bounds.x - bounds.width / 2)
    const y = Math.abs(point.y - bounds.y - bounds.height / 2)
    const rx = bounds.width / 2 + tolerance / width
    const ry = bounds.height / 2 + tolerance / height
    if (item.tool === 'ellipse') return (x / rx) ** 2 + (y / ry) ** 2 <= 1
    if (item.tool === 'diamond') return x / rx + y / ry <= 1
    return x <= rx && y <= ry
  }
  const pixelPoint = { x: point.x * width, y: point.y * height }
  if (item.tool === 'arrow' && item.points.length > 1) {
    const first = item.points[0]!
    const last = item.points.at(-1)!
    const angle = Math.atan2((last.y - first.y) * height, (last.x - first.x) * width)
    const length = Math.max(12, item.width * 3)
    const tip = { x: last.x * width, y: last.y * height }
    for (const offset of [-Math.PI / 6, Math.PI / 6]) {
      const wing = {
        x: tip.x - length * Math.cos(angle + offset),
        y: tip.y - length * Math.sin(angle + offset),
      }
      if (distanceToSegment(pixelPoint, wing, tip) <= tolerance) return true
    }
  }
  for (let index = 0; index < item.points.length; index++) {
    const from = item.points[Math.max(0, index - 1)]!
    const to = item.points[index]!
    if (distanceToSegment(pixelPoint, { x: from.x * width, y: from.y * height }, { x: to.x * width, y: to.y * height }) <= tolerance) return true
  }
  return false
}

export function drawDrawingObject(context: CanvasRenderingContext2D, item: DrawingObject, width: number, height: number, zoom = 1, pan: DrawingPoint = { x: 0, y: 0 }): void {
  const first = item.points[0]
  if (!first) return
  const pixel = (point: DrawingPoint) => ({ x: (point.x * zoom + pan.x) * width, y: (point.y * zoom + pan.y) * height })
  const start = pixel(first)
  const end = pixel(item.points.at(-1)!)
  context.save()
  context.globalCompositeOperation = item.tool === 'eraser' ? 'destination-out' : 'source-over'
  context.strokeStyle = item.color
  context.lineWidth = item.width * zoom
  context.lineCap = 'round'
  context.lineJoin = 'round'
  context.beginPath()
  context.moveTo(start.x, start.y)
  if (item.tool === 'rectangle') {
    context.lineTo(end.x, start.y)
    context.lineTo(end.x, end.y)
    context.lineTo(start.x, end.y)
    context.lineTo(start.x, start.y)
  } else if (item.tool === 'ellipse' || item.tool === 'diamond') {
    const cx = (start.x + end.x) / 2
    const cy = (start.y + end.y) / 2
    const rx = Math.abs(end.x - start.x) / 2
    const ry = Math.abs(end.y - start.y) / 2
    const count = item.tool === 'ellipse' ? 64 : 4
    for (let index = 0; index <= count; index++) {
      const angle = index / count * Math.PI * 2
      const x = cx + Math.cos(angle) * rx
      const y = cy + Math.sin(angle) * ry
      if (index === 0) context.moveTo(x, y)
      else context.lineTo(x, y)
    }
  } else {
    for (const point of item.points.slice(1)) {
      const next = pixel(point)
      context.lineTo(next.x, next.y)
    }
    if (item.points.length === 1) context.lineTo(start.x, start.y)
    if (item.tool === 'arrow') {
      const angle = Math.atan2(end.y - start.y, end.x - start.x)
      const length = Math.max(12, item.width * 3) * zoom
      context.moveTo(end.x - length * Math.cos(angle - Math.PI / 6), end.y - length * Math.sin(angle - Math.PI / 6))
      context.lineTo(end.x, end.y)
      context.lineTo(end.x - length * Math.cos(angle + Math.PI / 6), end.y - length * Math.sin(angle + Math.PI / 6))
    }
  }
  context.stroke()
  context.restore()
}
