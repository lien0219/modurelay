export type MemoryCard = {
  id: number
  pair: string
  revealed: boolean
  matched: boolean
}

export type MemoryState = {
  cards: MemoryCard[]
  moves: number
  status: 'playing' | 'won'
}

export function createMemoryGame(pairs: string[], random: () => number = Math.random): MemoryState {
  const uniquePairs = [...new Set(pairs.filter(pair => typeof pair === 'string' && pair.length > 0))]
  const cards = uniquePairs.flatMap(pair => [pair, pair]).map((pair, id) => ({
    id,
    pair,
    revealed: false,
    matched: false
  }))

  for (let index = cards.length - 1; index > 0; index -= 1) {
    const value = random()
    const candidate = Number.isFinite(value) ? Math.floor(value * (index + 1)) : 0
    const swapIndex = Math.min(index, Math.max(0, candidate))
    ;[cards[index], cards[swapIndex]] = [cards[swapIndex], cards[index]]
  }

  return { cards, moves: 0, status: cards.length === 0 ? 'won' : 'playing' }
}

export function flipMemoryCard(state: MemoryState, id: number): MemoryState {
  if (state.status !== 'playing' || !Number.isInteger(id)) return state
  const index = state.cards.findIndex(card => card.id === id)
  if (index < 0 || state.cards[index].revealed || state.cards[index].matched) return state

  const openCards = state.cards.filter(card => card.revealed && !card.matched)
  if (openCards.length >= 2) return state

  const cards = state.cards.map(card => ({ ...card }))
  cards[index].revealed = true

  if (openCards.length === 0) return { ...state, cards }

  const first = openCards[0]
  const second = cards[index]
  const moves = state.moves + 1
  if (first.pair === second.pair) {
    const firstIndex = cards.findIndex(card => card.id === first.id)
    cards[firstIndex].matched = true
    cards[firstIndex].revealed = true
    cards[index].matched = true
    const allMatched = cards.every(card => card.matched)
    return { cards, moves, status: allMatched ? 'won' : 'playing' }
  }

  return { cards, moves, status: 'playing' }
}

export function resolveMemoryMismatch(state: MemoryState): MemoryState {
  if (state.status === 'won' || !state.cards.some(card => card.revealed && !card.matched)) return state
  return {
    ...state,
    cards: state.cards.map(card => card.matched ? card : { ...card, revealed: false })
  }
}
