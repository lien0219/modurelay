import { describe, expect, it } from 'vitest'
import { create2048Game, move2048, type Game2048State } from './engine'

const makeState = (board: number[], score = 0): Game2048State => ({ board, score, status: 'playing' })

describe('2048 engine', () => {
  it('starts with two tiles on a 4 by 4 board', () => {
    const game = create2048Game(() => 0)

    expect(game.board).toHaveLength(16)
    expect(game.board.filter(Boolean)).toHaveLength(2)
    expect(game.board.filter(Boolean).every(value => value === 2)).toBe(true)
    expect(game.score).toBe(0)
    expect(game.status).toBe('playing')
  })

  it('merges each tile once and adds the merged values to score', () => {
    const game = makeState([2, 2, 2, 2, ...Array(12).fill(0)])
    const moved = move2048(game, 'left', () => 0)

    expect(moved.board.slice(0, 4)).toEqual([4, 4, 2, 0])
    expect(moved.score).toBe(8)
    expect(moved.board.filter(Boolean)).toHaveLength(3)
  })

  it('does not spawn a tile when a move changes nothing', () => {
    const game = makeState([2, ...Array(15).fill(0)])

    expect(move2048(game, 'left', () => 0)).toBe(game)
  })

  it('marks a win when a move creates a 2048 tile', () => {
    const game = makeState([1024, 1024, ...Array(14).fill(0)])

    expect(move2048(game, 'left', () => 0).status).toBe('won')
  })

  it('marks the game over when a full board has no legal moves', () => {
    const game = makeState([
      2, 4, 2, 4,
      4, 2, 4, 2,
      2, 4, 2, 4,
      4, 2, 4, 2
    ])

    expect(move2048(game, 'left').status).toBe('over')
  })
})
