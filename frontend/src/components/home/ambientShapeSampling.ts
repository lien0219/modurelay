import { AMBIENT_SHAPE_IDS, AMBIENT_SHAPE_PATHS, type AmbientShapeId } from './ambientShapePaths'

type Point = { x: number; y: number }
type Stroke = { points: Point[]; weight: number; closed: boolean }
type MeasuredStroke = Stroke & { lengths: number[]; length: number }
export type AmbientShapeTargets = Readonly<Record<AmbientShapeId, Float32Array>>

const targetCache = new Map<number, AmbientShapeTargets>()

/** Original vector paths are flattened once; animation never reads SVG or image pixels. */
function flattenPath(data: string, weight: number): Stroke[] {
  const tokens = data.match(/[MLCQHVZ]|[-+]?(?:\d*\.\d+|\d+\.?\d*)(?:e[-+]?\d+)?/gi) ?? []
  const strokes: Stroke[] = []
  let points: Point[] = []
  let cursor = 0
  let command = ''
  let x = 0
  let y = 0
  const take = () => Number(tokens[cursor++])
  const add = (nextX: number, nextY: number) => {
    x = nextX
    y = nextY
    points.push({ x, y })
  }
  const finish = (closed = false) => {
    if (points.length > 1) strokes.push({ points, weight, closed })
    points = []
  }
  while (cursor < tokens.length) {
    if (/^[a-z]$/i.test(tokens[cursor])) command = tokens[cursor++]
    if (command === 'Z') {
      if (points.length) add(points[0].x, points[0].y)
      finish(true)
      command = ''
    } else if (command === 'M') {
      finish()
      add(take(), take())
      command = 'L'
    } else if (command === 'L') {
      add(take(), take())
    } else if (command === 'H') {
      add(take(), y)
    } else if (command === 'V') {
      add(x, take())
    } else if (command === 'Q' || command === 'C') {
      const startX = x
      const startY = y
      const firstX = take()
      const firstY = take()
      const secondX = command === 'C' ? take() : firstX
      const secondY = command === 'C' ? take() : firstY
      const endX = take()
      const endY = take()
      for (let step = 1; step <= 16; step++) {
        const t = step / 16
        const a = 1 - t
        if (command === 'C') {
          add(
            a ** 3 * startX + 3 * a * a * t * firstX + 3 * a * t * t * secondX + t ** 3 * endX,
            a ** 3 * startY + 3 * a * a * t * firstY + 3 * a * t * t * secondY + t ** 3 * endY
          )
        } else {
          add(
            a * a * startX + 2 * a * t * firstX + t * t * endX,
            a * a * startY + 2 * a * t * firstY + t * t * endY
          )
        }
      }
    } else {
      throw new Error('Unsupported ambient shape command: ' + command)
    }
  }
  finish()
  return strokes
}

function measure(stroke: Stroke): MeasuredStroke {
  const lengths = [0]
  for (let index = 1; index < stroke.points.length; index++) {
    const previous = stroke.points[index - 1]
    const point = stroke.points[index]
    lengths.push(lengths[index - 1] + Math.hypot(point.x - previous.x, point.y - previous.y))
  }
  return { ...stroke, lengths, length: lengths[lengths.length - 1] }
}

/** A shared spatial ordering keeps the same nearby particles together during each morph. */
export function ambientSpatialOrder(x: number, y: number) {
  const column = Math.max(0, Math.min(1023, Math.round(x * 1023)))
  const row = Math.max(0, Math.min(1023, Math.round(y * 1023)))
  let order = 0
  for (let bit = 0; bit < 10; bit++) {
    order |= ((column >> bit) & 1) << (bit * 2)
    order |= ((row >> bit) & 1) << (bit * 2 + 1)
  }
  return order
}

function sampleShape(id: AmbientShapeId, count: number) {
  const definition = AMBIENT_SHAPE_PATHS[id]
  const strokes = definition.paths
    .flatMap((path) => flattenPath(path.d, path.weight ?? 1))
    .map(measure)
    .filter((stroke) => stroke.length > 0)
  const minimum = Math.min(3, Math.floor(count / strokes.length))
  const spare = count - minimum * strokes.length
  const total = strokes.reduce((sum, stroke) => sum + stroke.length * stroke.weight, 0)
  const shares = strokes.map((stroke) => (spare * stroke.length * stroke.weight) / total)
  const budgets = shares.map((share) => minimum + Math.floor(share))
  let remaining = count - budgets.reduce((sum, budget) => sum + budget, 0)
  const fractions = shares
    .map((share, index) => ({ index, fraction: share % 1 }))
    .sort((a, b) => b.fraction - a.fraction)
  for (const item of fractions) {
    if (!remaining) break
    budgets[item.index]++
    remaining--
  }
  const { x, y, width, height } = definition.bounds
  const samples: (Point & { order: number })[] = []
  strokes.forEach((stroke, strokeIndex) => {
    const budget = budgets[strokeIndex]
    let segment = 1
    for (let index = 0; index < budget; index++) {
      const distance = (stroke.length * index) / Math.max(1, budget - (stroke.closed ? 0 : 1))
      while (segment < stroke.lengths.length - 1 && stroke.lengths[segment] < distance) segment++
      const start = stroke.points[segment - 1]
      const end = stroke.points[segment]
      const span = stroke.lengths[segment] - stroke.lengths[segment - 1]
      const weight = span ? (distance - stroke.lengths[segment - 1]) / span : 0
      const nextX = (start.x + (end.x - start.x) * weight - x - width / 2) / width
      const nextY = (start.y + (end.y - start.y) * weight - y - height / 2) / width
      samples.push({ x: nextX, y: nextY, order: ambientSpatialOrder(nextX + 0.5, nextY * width / height + 0.5) })
    }
  })
  samples.sort((a, b) => a.order - b.order)
  const result = new Float32Array(count * 2)
  samples.forEach((point, index) => {
    result[index * 2] = point.x
    result[index * 2 + 1] = point.y
  })
  return result
}

/** Text preparation must not also sample five unused photo silhouettes. */
export function getAmbientShapeTargets(count: number): AmbientShapeTargets {
  const cached = targetCache.get(count)
  if (cached) {
    targetCache.delete(count)
    targetCache.set(count, cached)
    return cached
  }
  const targets = {} as Record<AmbientShapeId, Float32Array>
  for (const id of AMBIENT_SHAPE_IDS) {
    Object.defineProperty(targets, id, {
      configurable: true,
      enumerable: true,
      get() {
        const values = sampleShape(id, count)
        Object.defineProperty(targets, id, { value: values, enumerable: true })
        return values
      }
    })
  }
  targetCache.set(count, targets)
  if (targetCache.size > 2) targetCache.delete(targetCache.keys().next().value!)
  return targets
}
