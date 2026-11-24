import { beforeEach, describe, expect, it } from 'vitest'
import { readArcadeRecords, saveArcadeResult } from './records'

beforeEach(() => localStorage.clear())

describe('arcade local records', () => {
  it('stores the best score, time, and move count by game in this browser', () => {
    saveArcadeResult('2048', { score: 512 })
    saveArcadeResult('snake', { score: 18 })
    saveArcadeResult('minesweeper', { durationMs: 42_000 })
    saveArcadeResult('memory', { durationMs: 31_000, moves: 12 })
    saveArcadeResult('goldMiner', { score: 480 })

    const records = readArcadeRecords()
    expect(records['2048'].bestScore).toBe(512)
    expect(records.snake.bestScore).toBe(18)
    expect(records.minesweeper.bestTimeMs).toBe(42_000)
    expect(records.memory.bestTimeMs).toBe(31_000)
    expect(records.memory.bestMoves).toBe(12)
    expect(records.goldMiner.bestScore).toBe(480)
  })

  it('keeps high scores and lower completion time and move count', () => {
    saveArcadeResult('2048', { score: 800 })
    saveArcadeResult('2048', { score: 620 })
    saveArcadeResult('minesweeper', { durationMs: 35_000 })
    saveArcadeResult('minesweeper', { durationMs: 51_000 })
    saveArcadeResult('memory', { moves: 20 })
    saveArcadeResult('memory', { moves: 14 })

    const records = readArcadeRecords()
    expect(records['2048'].bestScore).toBe(800)
    expect(records.minesweeper.bestTimeMs).toBe(35_000)
    expect(records.memory.bestMoves).toBe(14)
  })

  it('recovers from invalid stored JSON and unavailable storage', () => {
    localStorage.setItem('modurelay.arcade.records.v1', '{bad json')
    expect(readArcadeRecords()['2048'].bestScore).toBe(0)

    const unavailableStorage = {
      getItem: () => { throw new Error('blocked') },
      setItem: () => { throw new Error('blocked') }
    }
    expect(readArcadeRecords(unavailableStorage)['2048'].bestScore).toBe(0)
    expect(() => saveArcadeResult('2048', { score: 16 }, unavailableStorage)).not.toThrow()
  })
})
