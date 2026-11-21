import { describe, expect, it } from 'vitest'
import { createMemoryGame, flipMemoryCard, resolveMemoryMismatch } from './engine'

describe('memory game engine', () => {
  it('creates a shuffled deck with two cards per pair', () => {
    const game = createMemoryGame(['leaf', 'wave', 'star'], () => 0)

    expect(game.cards).toHaveLength(6)
    expect(new Set(game.cards.map(card => card.id)).size).toBe(6)
    expect(game.cards.filter(card => card.pair === 'leaf')).toHaveLength(2)
    expect(game.status).toBe('playing')
  })

  it('counts a matching pair once and wins after all pairs are found', () => {
    const game = createMemoryGame(['leaf'], () => 0)
    const firstId = game.cards[0].id
    const secondId = game.cards[1].id
    const oneOpen = flipMemoryCard(game, firstId)
    const duplicateFlip = flipMemoryCard(oneOpen, firstId)
    const matched = flipMemoryCard(duplicateFlip, secondId)

    expect(duplicateFlip.moves).toBe(0)
    expect(matched.moves).toBe(1)
    expect(matched.cards.every(card => card.matched && card.revealed)).toBe(true)
    expect(matched.status).toBe('won')
  })

  it('keeps a mismatch visible until resolved, then hides it for another turn', () => {
    const game = createMemoryGame(['leaf', 'wave'], () => 0)
    const firstId = game.cards.find(card => card.pair === 'leaf')!.id
    const otherId = game.cards.find(card => card.pair === 'wave')!.id
    const oneOpen = flipMemoryCard(game, firstId)
    const mismatch = flipMemoryCard(oneOpen, otherId)
    const blocked = flipMemoryCard(mismatch, game.cards.find(card => card.id !== firstId && card.id !== otherId)!.id)
    const hidden = resolveMemoryMismatch(mismatch)

    expect(mismatch.moves).toBe(1)
    expect(mismatch.cards.filter(card => card.revealed && !card.matched)).toHaveLength(2)
    expect(blocked).toBe(mismatch)
    expect(hidden.cards.filter(card => card.revealed && !card.matched)).toHaveLength(0)
    expect(flipMemoryCard(hidden, firstId).moves).toBe(1)
  })

  it('ignores unknown card identifiers and returns an empty deck as already won', () => {
    const game = createMemoryGame([], () => 0)

    expect(game.status).toBe('won')
    expect(game.cards).toEqual([])
    expect(flipMemoryCard(game, 0)).toBe(game)
    expect(resolveMemoryMismatch(game)).toBe(game)
  })
})
