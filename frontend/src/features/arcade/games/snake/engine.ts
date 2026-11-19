export type SnakeDirection = 'up' | 'down' | 'left' | 'right'

export type SnakeState = {
  width: number
  height: number
  body: number[]
  direction: SnakeDirection
  food: number | null
  score: number
  status: 'playing' | 'over' | 'won'
}

const opposite: Record<SnakeDirection, SnakeDirection> = {
  up: 'down',
  down: 'up',
  left: 'right',
  right: 'left'
}

function pickIndex(length: number, random: () => number): number {
  return Math.min(length - 1, Math.max(0, Math.floor(random() * length)))
}

function nextFood(width: number, height: number, body: number[], random: () => number): number | null {
  const occupied = new Set(body)
  const empty: number[] = []
  for (let index = 0; index < width * height; index += 1) {
    if (!occupied.has(index)) empty.push(index)
  }
  return empty.length ? empty[pickIndex(empty.length, random)] : null
}

export function createSnakeGame(
  width = 18,
  height = 14,
  random: () => number = Math.random,
  direction: SnakeDirection = 'right'
): SnakeState {
  const safeWidth = Math.max(3, Math.floor(width))
  const safeHeight = Math.max(3, Math.floor(height))
  let row = Math.floor(safeHeight / 2)
  let column = Math.floor(safeWidth / 2)

  if (direction === 'right') column = Math.max(2, column)
  if (direction === 'left') column = Math.min(safeWidth - 3, column)
  if (direction === 'down') row = Math.max(2, row)
  if (direction === 'up') row = Math.min(safeHeight - 3, row)

  const body = [0, 1, 2].map(offset => {
    if (direction === 'right') return row * safeWidth + column - offset
    if (direction === 'left') return row * safeWidth + column + offset
    if (direction === 'down') return (row - offset) * safeWidth + column
    return (row + offset) * safeWidth + column
  })

  return {
    width: safeWidth,
    height: safeHeight,
    body,
    direction,
    food: nextFood(safeWidth, safeHeight, body, random),
    score: 0,
    status: 'playing'
  }
}

export function changeSnakeDirection(state: SnakeState, direction: SnakeDirection): SnakeState {
  if (state.status !== 'playing' || direction === state.direction || opposite[state.direction] === direction) return state
  return { ...state, direction }
}

function nextHead(state: SnakeState): number | null {
  const head = state.body[0]
  const row = Math.floor(head / state.width)
  const column = head % state.width
  if (state.direction === 'up') return row > 0 ? head - state.width : null
  if (state.direction === 'down') return row < state.height - 1 ? head + state.width : null
  if (state.direction === 'left') return column > 0 ? head - 1 : null
  return column < state.width - 1 ? head + 1 : null
}

export function stepSnake(state: SnakeState, random: () => number = Math.random): SnakeState {
  if (state.status !== 'playing') return state

  const head = nextHead(state)
  if (head === null) return { ...state, status: 'over' }

  const ateFood = head === state.food
  const collisionBody = ateFood ? state.body : state.body.slice(0, -1)
  if (collisionBody.includes(head)) return { ...state, status: 'over' }

  const body = [head, ...state.body.slice(0, ateFood ? undefined : -1)]
  if (!ateFood) return { ...state, body }

  const food = nextFood(state.width, state.height, body, random)
  return {
    ...state,
    body,
    food,
    score: state.score + 1,
    status: food === null ? 'won' : 'playing'
  }
}
