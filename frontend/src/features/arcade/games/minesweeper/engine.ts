export type MineCell = {
  mine: boolean
  adjacent: number
  revealed: boolean
  flagged: boolean
}

export type MinesweeperState = {
  rows: number
  columns: number
  mineCount: number
  cells: MineCell[]
  status: 'playing' | 'won' | 'lost'
}

const normalizeRandom = (random: () => number, limit: number) => {
  const value = random()
  if (!Number.isFinite(value)) return 0
  return Math.min(limit - 1, Math.max(0, Math.floor(value * limit)))
}

const neighborIndexes = (index: number, rows: number, columns: number) => {
  const row = Math.floor(index / columns)
  const column = index % columns
  const result: number[] = []

  for (let rowOffset = -1; rowOffset <= 1; rowOffset += 1) {
    for (let columnOffset = -1; columnOffset <= 1; columnOffset += 1) {
      if (rowOffset === 0 && columnOffset === 0) continue
      const nextRow = row + rowOffset
      const nextColumn = column + columnOffset
      if (nextRow < 0 || nextRow >= rows || nextColumn < 0 || nextColumn >= columns) continue
      result.push(nextRow * columns + nextColumn)
    }
  }

  return result
}

export function createMinesweeperGame(
  rows: number,
  columns: number,
  mineCount: number,
  safeIndex: number,
  random: () => number = Math.random
): MinesweeperState {
  const safeRows = Number.isFinite(rows) ? Math.max(1, Math.floor(rows)) : 1
  const safeColumns = Number.isFinite(columns) ? Math.max(1, Math.floor(columns)) : 1
  const size = safeRows * safeColumns
  const firstSafeIndex = Math.min(size - 1, Math.max(0, Math.floor(Number.isFinite(safeIndex) ? safeIndex : 0)))
  const safeMineCount = Math.min(size - 1, Math.max(0, Math.floor(Number.isFinite(mineCount) ? mineCount : 0)))
  const available = Array.from({ length: size }, (_, index) => index).filter(index => index !== firstSafeIndex)
  const mines = new Set<number>()

  for (let index = 0; index < safeMineCount; index += 1) {
    const selectedIndex = index + normalizeRandom(random, available.length - index)
    ;[available[index], available[selectedIndex]] = [available[selectedIndex], available[index]]
    mines.add(available[index])
  }

  const cells = Array.from({ length: size }, (_, index) => ({
    mine: mines.has(index),
    adjacent: neighborIndexes(index, safeRows, safeColumns).filter(neighbor => mines.has(neighbor)).length,
    revealed: false,
    flagged: false
  }))

  return {
    rows: safeRows,
    columns: safeColumns,
    mineCount: safeMineCount,
    cells,
    status: 'playing'
  }
}

export function revealMinesweeperCell(state: MinesweeperState, index: number): MinesweeperState {
  if (state.status !== 'playing' || !Number.isInteger(index) || index < 0 || index >= state.cells.length) return state
  const selected = state.cells[index]
  if (selected.revealed || selected.flagged) return state

  const cells = state.cells.map(cell => ({ ...cell }))
  if (selected.mine) {
    cells[index].revealed = true
    return { ...state, cells, status: 'lost' }
  }

  const pending = [index]
  const visited = new Set<number>()

  while (pending.length > 0) {
    const currentIndex = pending.pop()!
    if (visited.has(currentIndex)) continue
    visited.add(currentIndex)
    const cell = cells[currentIndex]
    if (cell.revealed || cell.flagged || cell.mine) continue

    cell.revealed = true
    if (cell.adjacent === 0) {
      pending.push(...neighborIndexes(currentIndex, state.rows, state.columns))
    }
  }

  const allSafeCellsRevealed = cells.every(cell => cell.mine || cell.revealed)
  return { ...state, cells, status: allSafeCellsRevealed ? 'won' : 'playing' }
}

export function toggleMinesweeperFlag(state: MinesweeperState, index: number): MinesweeperState {
  if (state.status !== 'playing' || !Number.isInteger(index) || index < 0 || index >= state.cells.length) return state
  const selected = state.cells[index]
  if (selected.revealed) return state
  const cells = state.cells.map(cell => ({ ...cell }))
  cells[index].flagged = !cells[index].flagged
  return { ...state, cells }
}
