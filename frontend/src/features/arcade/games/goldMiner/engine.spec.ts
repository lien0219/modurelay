import { describe, expect, it } from 'vitest'
import {
  advanceGoldMiner,
  createGoldMinerGame,
  getGoldMinerClawTarget,
  getGoldMinerClawTip,
  launchGoldMinerClaw,
  nextGoldMinerLevel,
  retryGoldMinerLevel,
  GOLD_MINER_SWING_LIMIT,
  GOLD_MINER_SWING_SPEED,
  GOLD_MINER_LEVEL_COUNT,
  type GoldMinerItem,
  type GoldMinerState
} from './engine'

const makeGold = (overrides: Partial<GoldMinerItem> = {}): GoldMinerItem => ({
  id: 'gold-test',
  kind: 'gold',
  x: 400,
  y: 150,
  radius: 20,
  value: 100,
  weight: 1,
  ...overrides
})

function playingGame(overrides: Partial<GoldMinerState> = {}): GoldMinerState {
  return {
    ...createGoldMinerGame(),
    status: 'playing',
    angle: 0,
    items: [makeGold()],
    targetScore: 100,
    turnsRemaining: 2,
    ...overrides
  }
}

describe('gold miner engine', () => {
  it('creates a deterministic first level with a swinging claw and a limited number of turns', () => {
    const first = createGoldMinerGame()
    const second = createGoldMinerGame()

    expect(first.status).toBe('ready')
    expect(first.phase).toBe('swinging')
    expect(first.level).toBe(1)
    expect(first.turnsRemaining).toBeGreaterThan(0)
    expect(first.targetScore).toBeGreaterThan(0)
    expect(first.items).toEqual(second.items)
  })

  it('advances through ten levels before the campaign ends', () => {
    let level = createGoldMinerGame()

    for (let expectedLevel = 2; expectedLevel <= 10; expectedLevel += 1) {
      const previousLevel = level
      level = nextGoldMinerLevel({ ...level, status: 'level-won' })

      expect(level.level).toBe(expectedLevel)
      expect(level.status).toBe('playing')
      expect(level.turnsRemaining).toBe(level.maxTurns)
      expect(level.targetScore).toBeGreaterThan(previousLevel.targetScore)
      expect(level.items.map(item => item.id)).not.toEqual(previousLevel.items.map(item => item.id))
    }
  })

  it('keeps every fixed level achievable within its throw budget', () => {
    let level = createGoldMinerGame()

    for (let levelNumber = 1; levelNumber <= GOLD_MINER_LEVEL_COUNT; levelNumber += 1) {
      const reachableItems = new Map<string, number>()
      for (let step = 0; step <= 55; step += 1) {
        const aimed = { ...level, angle: -GOLD_MINER_SWING_LIMIT + step * (GOLD_MINER_SWING_LIMIT * 2 / 55) }
        const target = getGoldMinerClawTarget(aimed)
        if (target) reachableItems.set(target.item.id, target.item.value)
      }
      const bestFiveThrows = [...reachableItems.values()].sort((left, right) => right - left).slice(0, level.maxTurns)
        .reduce((total, value) => total + value, 0)

      expect(bestFiveThrows, `level ${levelNumber} should be completable`).toBeGreaterThanOrEqual(level.targetScore)
      if (levelNumber < GOLD_MINER_LEVEL_COUNT) level = nextGoldMinerLevel({ ...level, status: 'level-won' })
    }
  })

  it('can clear each level through real captures and deliveries within five throws', () => {
    let level = createGoldMinerGame()

    for (let levelNumber = 1; levelNumber <= GOLD_MINER_LEVEL_COUNT; levelNumber += 1) {
      while (level.levelScore < level.targetScore && level.turnsRemaining > 0) {
        const targets = level.items.flatMap(item => {
          const angle = Math.atan2(item.x - 400, item.y - 30)
          if (Math.abs(angle) > GOLD_MINER_SWING_LIMIT) return []
          const target = getGoldMinerClawTarget({ ...level, angle })
          return target ? [{ angle, target }] : []
        })
          .sort((left, right) => right.target.item.value - left.target.item.value)
        const nextTarget = targets[0]
        if (!nextTarget) break

        let shot = launchGoldMinerClaw({ ...level, angle: nextTarget.angle })
        for (let step = 0; step < 60 && shot.phase !== 'swinging'; step += 1) {
          shot = advanceGoldMiner(shot, 100)
        }
        level = shot
      }

      expect(level.levelScore, `level ${levelNumber} should clear in real turns`).toBeGreaterThanOrEqual(level.targetScore)
      if (levelNumber < GOLD_MINER_LEVEL_COUNT) level = nextGoldMinerLevel(level)
    }
  })

  it('swings continuously before the first shot and reflects at both endpoints', () => {
    const ready = createGoldMinerGame()
    const firstMove = advanceGoldMiner(ready, 100)
    const afterRightTurn = advanceGoldMiner({ ...ready, angle: GOLD_MINER_SWING_LIMIT - 0.01 }, 100)
    const continuingLeft = advanceGoldMiner(afterRightTurn, 100)
    const afterLeftTurn = advanceGoldMiner({ ...ready, angle: -GOLD_MINER_SWING_LIMIT + 0.01, swingDirection: -1 }, 100)
    const continuingRight = advanceGoldMiner(afterLeftTurn, 100)

    expect(firstMove.status).toBe('ready')
    expect(firstMove.turnsRemaining).toBe(ready.turnsRemaining)
    expect(firstMove.angle).toBeGreaterThan(ready.angle)
    expect(firstMove.angle).toBeCloseTo(ready.angle + GOLD_MINER_SWING_SPEED * 0.1)
    expect(afterRightTurn.angle).toBeLessThanOrEqual(GOLD_MINER_SWING_LIMIT)
    expect(afterRightTurn.swingDirection).toBe(-1)
    expect(continuingLeft.angle).toBeLessThan(afterRightTurn.angle)
    expect(afterLeftTurn.angle).toBeGreaterThanOrEqual(-GOLD_MINER_SWING_LIMIT)
    expect(afterLeftTurn.swingDirection).toBe(1)
    expect(continuingRight.angle).toBeGreaterThan(afterLeftTurn.angle)
  })

  it('keeps large elapsed-time swings inside the arc after crossing both endpoints', () => {
    const ready = createGoldMinerGame()
    const advanced = advanceGoldMiner(ready, 4_000)

    expect(advanced.angle).toBeCloseTo(-0.7)
    expect(advanced.swingDirection).toBe(1)
    expect(advanced.angle).toBeGreaterThanOrEqual(-GOLD_MINER_SWING_LIMIT)
    expect(advanced.angle).toBeLessThanOrEqual(GOLD_MINER_SWING_LIMIT)
  })

  it('launches at the current swing angle and spends one throw', () => {
    const playing = playingGame({ angle: 0.37, swingDirection: -1 })
    const launched = launchGoldMinerClaw(playing)

    expect(launched.turnsRemaining).toBe(playing.turnsRemaining - 1)
    expect(launched.status).toBe('playing')
    expect(launched.phase).toBe('extending')
    expect(launched.angle).toBe(playing.angle)
    expect(advanceGoldMiner(launched, 100).angle).toBe(launched.angle)
  })

  it('does not start a game when a launch is rejected for having no throws left', () => {
    const exhausted = createGoldMinerGame()
    const noThrows = launchGoldMinerClaw({ ...exhausted, turnsRemaining: 0 })

    expect(noThrows).toEqual({ ...exhausted, turnsRemaining: 0 })
  })

  it('uses anchor-relative claw geometry and catches the nearest mineral on its path', () => {
    const playing = playingGame({
      angle: 0,
      items: [makeGold({ id: 'far', y: 210, value: 200 }), makeGold({ id: 'near', y: 150 })]
    })
    const tip = getGoldMinerClawTip(Math.PI / 2, 100)
    const captured = advanceGoldMiner(launchGoldMinerClaw(playing), 600)

    expect(tip.x).toBeCloseTo(100)
    expect(tip.y).toBeCloseTo(0)
    expect(getGoldMinerClawTarget(playing)?.item.id).toBe('near')
    expect(captured.cargoId).toBe('near')
  })

  it('awards a delivered item once and marks the level clear when its goal is reached', () => {
    const launched = launchGoldMinerClaw(playingGame())
    const captured = advanceGoldMiner(launched, 600)
    const delivered = advanceGoldMiner(captured, 1_000)

    expect(captured.score).toBe(0)
    expect(delivered.score).toBe(100)
    expect(delivered.levelScore).toBe(100)
    expect(delivered.items).toHaveLength(0)
    expect(delivered.status).toBe('level-won')
    expect(advanceGoldMiner(delivered, 1_000).score).toBe(100)
  })

  it('consumes a missed shot and fails only after the final hook returns', () => {
    const playing = playingGame({ items: [], turnsRemaining: 1 })
    const launched = launchGoldMinerClaw(playing)
    const extended = advanceGoldMiner(launched, 2_000)

    expect(launched.turnsRemaining).toBe(0)
    expect(extended.status).toBe('playing')
    expect(extended.phase).toBe('retracting')

    const returned = advanceGoldMiner(extended, 2_000)
    expect(returned.phase).toBe('swinging')
    expect(returned.status).toBe('over')
  })

  it('opens the next fixed level and carries cumulative score forward', () => {
    const completed = playingGame({ status: 'level-won', score: 100, levelScore: 100 })
    const next = nextGoldMinerLevel(completed)

    expect(next.level).toBe(2)
    expect(next.status).toBe('playing')
    expect(next.phase).toBe('swinging')
    expect(next.score).toBe(100)
    expect(next.levelScore).toBe(0)
    expect(next.items).not.toEqual(createGoldMinerGame().items)
  })

  it('retries only the failed level with a fresh turn budget and prior-level score intact', () => {
    const failed = playingGame({
      status: 'over',
      level: 2,
      score: 140,
      levelScore: 40,
      levelStartScore: 100,
      turnsRemaining: 0
    })
    const retry = retryGoldMinerLevel(failed)

    expect(retry.level).toBe(2)
    expect(retry.status).toBe('playing')
    expect(retry.score).toBe(100)
    expect(retry.levelScore).toBe(0)
    expect(retry.turnsRemaining).toBeGreaterThan(0)
    expect(retry.items).toEqual(nextGoldMinerLevel(playingGame({ status: 'level-won', level: 1 })).items)
  })

  it('marks the final level as a full-game win', () => {
    const finalShot = playingGame({
      level: GOLD_MINER_LEVEL_COUNT,
      targetScore: 100,
      turnsRemaining: 1
    })
    const captured = advanceGoldMiner(launchGoldMinerClaw(finalShot), 600)
    const won = advanceGoldMiner(captured, 1_000)

    expect(won.status).toBe('won')
  })
})
