import { describe, expect, it } from 'vitest'
import {
  createMinesweeperGame,
  revealMinesweeperCell,
  toggleMinesweeperFlag
} from './engine'

describe('minesweeper engine', () => {
  it('places the requested number of mines without placing one on the safe first cell', () => {
    const game = createMinesweeperGame(3, 3, 2, 4, () => 0)

    expect(game.cells.filter(cell => cell.mine)).toHaveLength(2)
    expect(game.cells[4].mine).toBe(false)
    expect(game.cells[4].adjacent).toBe(2)
    expect(game.cells[3].adjacent).toBe(2)
  })

  it('expands zero cells until numbered boundaries and wins after every safe cell is revealed', () => {
    const game = createMinesweeperGame(3, 3, 1, 8, () => 0)
    const revealed = revealMinesweeperCell(game, 8)

    expect(revealed.status).toBe('won')
    expect(revealed.cells[0].revealed).toBe(false)
    expect(revealed.cells.filter(cell => !cell.mine && cell.revealed)).toHaveLength(8)
  })

  it('loses when a hidden mine is revealed', () => {
    const game = createMinesweeperGame(2, 2, 1, 3, () => 0)
    const lost = revealMinesweeperCell(game, 0)

    expect(game.cells[0].mine).toBe(true)
    expect(lost.status).toBe('lost')
    expect(lost.cells[0].revealed).toBe(true)
  })

  it('toggles flags only on hidden cells while the game is active', () => {
    const game = createMinesweeperGame(2, 2, 1, 3, () => 0)
    const flagged = toggleMinesweeperFlag(game, 0)
    const unflagged = toggleMinesweeperFlag(flagged, 0)
    const revealed = revealMinesweeperCell(game, 1)

    expect(flagged.cells[0].flagged).toBe(true)
    expect(unflagged.cells[0].flagged).toBe(false)
    expect(toggleMinesweeperFlag(revealed, 1)).toBe(revealed)
  })

  it('ignores out-of-range actions and caps mine count to available safe cells', () => {
    const game = createMinesweeperGame(2, 2, 99, 1, () => 0)

    expect(game.cells.filter(cell => cell.mine)).toHaveLength(3)
    expect(revealMinesweeperCell(game, -1)).toBe(game)
    expect(toggleMinesweeperFlag(game, 4)).toBe(game)
  })
})
