import { describe, expect, it } from 'vitest'
import { changeSnakeDirection, createSnakeGame, stepSnake, type SnakeState } from './engine'

const makeState = (overrides: Partial<SnakeState> = {}): SnakeState => ({
  width: 7,
  height: 7,
  body: [24, 23, 22],
  direction: 'right',
  food: 0,
  score: 0,
  status: 'playing',
  ...overrides
})

describe('snake engine', () => {
  it('starts with a three-segment snake and food outside its body', () => {
    const game = createSnakeGame(7, 7, () => 0)

    expect(game.body).toHaveLength(3)
    expect(game.body[0]).toBeGreaterThan(game.body[1])
    expect(game.food).not.toBeNull()
    expect(game.body).not.toContain(game.food)
    expect(game.status).toBe('playing')
  })

  it.each([
    ['right', 25],
    ['left', 23],
    ['up', 17],
    ['down', 31]
  ] as const)('starts safely in the requested %s direction', (direction, nextHead) => {
    const game = createSnakeGame(7, 7, () => 0, direction)
    const moved = stepSnake(game)

    expect(game.body).toHaveLength(3)
    expect(game.body).not.toContain(game.food)
    expect(moved.status).toBe('playing')
    expect(moved.body[0]).toBe(nextHead)
  })

  it('moves one cell and removes the tail when not eating', () => {
    const moved = stepSnake(makeState())

    expect(moved.body).toEqual([25, 24, 23])
    expect(moved.score).toBe(0)
    expect(moved.food).toBe(0)
  })

  it('grows, scores, and moves food after eating', () => {
    const moved = stepSnake(makeState({ food: 25 }), () => 0)

    expect(moved.body).toEqual([25, 24, 23, 22])
    expect(moved.score).toBe(1)
    expect(moved.food).toBe(0)
  })

  it('rejects a direct reversal', () => {
    const game = makeState()

    expect(changeSnakeDirection(game, 'left')).toBe(game)
  })

  it('ends on a wall collision', () => {
    const game = makeState({ width: 5, height: 5, body: [4, 3, 2], food: 0 })

    expect(stepSnake(game).status).toBe('over')
  })

  it('ends when the head collides with a body segment that will not vacate', () => {
    const game = makeState({ body: [5, 6, 12, 11, 10], direction: 'down', food: 0 })

    expect(stepSnake(game).status).toBe('over')
  })

  it('allows the head to enter the cell vacated by the tail', () => {
    const game = makeState({ body: [5, 6, 13, 12], direction: 'down', food: 0 })

    expect(stepSnake(game).body).toEqual([12, 5, 6, 13])
    expect(stepSnake(game).status).toBe('playing')
  })

  it('wins when eating fills the board', () => {
    const game = makeState({ width: 2, height: 2, body: [0, 1, 3], direction: 'down', food: 2 })

    const won = stepSnake(game)
    expect(won.body).toEqual([2, 0, 1, 3])
    expect(won.food).toBeNull()
    expect(won.status).toBe('won')
  })
})
