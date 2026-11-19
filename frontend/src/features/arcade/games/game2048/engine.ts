export type Direction2048 = 'up' | 'down' | 'left' | 'right'

export type Game2048State = {
  board: number[]
  score: number
  status: 'playing' | 'won' | 'over'
}

const SIZE = 4

function pickIndex(length: number, random: () => number): number {
  return Math.min(length - 1, Math.max(0, Math.floor(random() * length)))
}

function spawnTile(board: number[], random: () => number): number[] {
  const empty = board.flatMap((value, index) => value === 0 ? [index] : [])
  if (empty.length === 0) return board

  const next = [...board]
  next[empty[pickIndex(empty.length, random)]] = random() < 0.9 ? 2 : 4
  return next
}

export function create2048Game(random: () => number = Math.random): Game2048State {
  let board = Array<number>(SIZE * SIZE).fill(0)
  board = spawnTile(board, random)
  board = spawnTile(board, random)
  return { board, score: 0, status: 'playing' }
}

function mergeLine(line: number[]): { values: number[]; score: number } {
  const compact = line.filter(value => value !== 0)
  const merged: number[] = []
  let score = 0

  for (let index = 0; index < compact.length; index += 1) {
    if (compact[index] === compact[index + 1]) {
      const value = compact[index] * 2
      merged.push(value)
      score += value
      index += 1
    } else {
      merged.push(compact[index])
    }
  }

  return { values: [...merged, ...Array<number>(SIZE - merged.length).fill(0)], score }
}

function hasLegalMove(board: number[]): boolean {
  for (let row = 0; row < SIZE; row += 1) {
    for (let column = 0; column < SIZE; column += 1) {
      const index = row * SIZE + column
      if (board[index] === 0) return true
      if (column < SIZE - 1 && board[index] === board[index + 1]) return true
      if (row < SIZE - 1 && board[index] === board[index + SIZE]) return true
    }
  }
  return false
}

function lineIndices(direction: Direction2048, line: number): number[] {
  if (direction === 'left') return Array.from({ length: SIZE }, (_, column) => line * SIZE + column)
  if (direction === 'right') return Array.from({ length: SIZE }, (_, column) => line * SIZE + (SIZE - column - 1))
  if (direction === 'up') return Array.from({ length: SIZE }, (_, row) => row * SIZE + line)
  return Array.from({ length: SIZE }, (_, row) => (SIZE - row - 1) * SIZE + line)
}

export function move2048(
  state: Game2048State,
  direction: Direction2048,
  random: () => number = Math.random
): Game2048State {
  if (state.status !== 'playing') return state

  const board = [...state.board]
  let score = state.score

  for (let line = 0; line < SIZE; line += 1) {
    const indices = lineIndices(direction, line)
    const result = mergeLine(indices.map(index => state.board[index]))
    score += result.score
    indices.forEach((index, position) => { board[index] = result.values[position] })
  }

  const changed = board.some((value, index) => value !== state.board[index])
  if (!changed) {
    return hasLegalMove(board) ? state : { ...state, status: 'over' }
  }

  const nextBoard = spawnTile(board, random)
  const status = nextBoard.some(value => value >= 2048)
    ? 'won'
    : hasLegalMove(nextBoard) ? 'playing' : 'over'

  return { board: nextBoard, score, status }
}
