export const GOLD_MINER_WIDTH = 800
export const GOLD_MINER_HEIGHT = 460
export const GOLD_MINER_LEVEL_COUNT = 10
export const GOLD_MINER_SWING_LIMIT = 1.1
export const GOLD_MINER_SWING_SPEED = 1.2

// Gameplay reference: https://github.com/YangQing-Lin/GoldMiner-LiveServer.
// This engine and its visuals are implemented independently for the ModuRelay arcade.

const ANCHOR_X = GOLD_MINER_WIDTH / 2
const ANCHOR_Y = 30
const EXTEND_SPEED = 360
const RETRACT_SPEED = 360
const MAX_ROPE_LENGTH = 410
const SHOTS_PER_LEVEL = 5

export type GoldMinerKind = 'gold' | 'diamond' | 'rock'
export type GoldMinerStatus = 'ready' | 'playing' | 'level-won' | 'won' | 'over'
export type GoldMinerPhase = 'swinging' | 'extending' | 'retracting'

export interface GoldMinerItem {
  id: string
  kind: GoldMinerKind
  x: number
  y: number
  radius: number
  value: number
  weight: number
}

interface GoldMinerLevel {
  targetScore: number
  items: GoldMinerItem[]
}

export interface GoldMinerState {
  status: GoldMinerStatus
  phase: GoldMinerPhase
  level: number
  angle: number
  swingDirection: -1 | 1
  ropeLength: number
  cargoId: string | null
  items: GoldMinerItem[]
  score: number
  levelScore: number
  levelStartScore: number
  targetScore: number
  turnsRemaining: number
  maxTurns: number
}

const LEVELS: GoldMinerLevel[] = [
  {
    targetScore: 320,
    items: [
      { id: 'l1-gold-1', kind: 'gold', x: 400, y: 190, radius: 24, value: 180, weight: 1 },
      { id: 'l1-gold-2', kind: 'gold', x: 280, y: 250, radius: 30, value: 220, weight: 1.4 },
      { id: 'l1-gold-3', kind: 'gold', x: 525, y: 235, radius: 25, value: 190, weight: 1.2 },
      { id: 'l1-diamond-1', kind: 'diamond', x: 465, y: 330, radius: 18, value: 400, weight: 0.6 },
      { id: 'l1-rock-1', kind: 'rock', x: 200, y: 365, radius: 32, value: 25, weight: 2.8 },
      { id: 'l1-gold-4', kind: 'gold', x: 350, y: 360, radius: 34, value: 300, weight: 1.8 }
    ]
  },
  {
    targetScore: 460,
    items: [
      { id: 'l2-diamond-1', kind: 'diamond', x: 510, y: 260, radius: 20, value: 400, weight: 0.6 },
      { id: 'l2-gold-1', kind: 'gold', x: 320, y: 200, radius: 26, value: 190, weight: 1 },
      { id: 'l2-gold-2', kind: 'gold', x: 590, y: 365, radius: 34, value: 300, weight: 1.8 },
      { id: 'l2-gold-3', kind: 'gold', x: 235, y: 335, radius: 28, value: 240, weight: 1.4 },
      { id: 'l2-rock-1', kind: 'rock', x: 420, y: 390, radius: 38, value: 15, weight: 3.2 },
      { id: 'l2-diamond-2', kind: 'diamond', x: 690, y: 285, radius: 17, value: 350, weight: 0.6 }
    ]
  },
  {
    targetScore: 600,
    items: [
      { id: 'l3-gold-1', kind: 'gold', x: 400, y: 180, radius: 24, value: 180, weight: 1 },
      { id: 'l3-diamond-1', kind: 'diamond', x: 300, y: 310, radius: 18, value: 420, weight: 0.6 },
      { id: 'l3-gold-2', kind: 'gold', x: 520, y: 330, radius: 32, value: 280, weight: 1.7 },
      { id: 'l3-gold-3', kind: 'gold', x: 680, y: 390, radius: 30, value: 260, weight: 1.5 },
      { id: 'l3-rock-1', kind: 'rock', x: 200, y: 390, radius: 40, value: 15, weight: 3.2 },
      { id: 'l3-diamond-2', kind: 'diamond', x: 610, y: 215, radius: 16, value: 360, weight: 0.6 }
    ]
  },
  {
    targetScore: 760,
    items: [
      { id: 'l4-gold-1', kind: 'gold', x: 300, y: 190, radius: 24, value: 180, weight: 1 },
      { id: 'l4-diamond-1', kind: 'diamond', x: 495, y: 220, radius: 18, value: 400, weight: 0.6 },
      { id: 'l4-gold-2', kind: 'gold', x: 610, y: 300, radius: 34, value: 300, weight: 1.8 },
      { id: 'l4-gold-3', kind: 'gold', x: 390, y: 370, radius: 32, value: 270, weight: 1.6 },
      { id: 'l4-diamond-2', kind: 'diamond', x: 210, y: 360, radius: 17, value: 360, weight: 0.6 },
      { id: 'l4-rock-1', kind: 'rock', x: 700, y: 400, radius: 40, value: 15, weight: 3.2 }
    ]
  },
  {
    targetScore: 950,
    items: [
      { id: 'l5-diamond-1', kind: 'diamond', x: 400, y: 250, radius: 20, value: 450, weight: 0.6 },
      { id: 'l5-gold-1', kind: 'gold', x: 270, y: 310, radius: 34, value: 300, weight: 1.8 },
      { id: 'l5-gold-2', kind: 'gold', x: 535, y: 350, radius: 34, value: 320, weight: 1.8 },
      { id: 'l5-diamond-2', kind: 'diamond', x: 650, y: 220, radius: 18, value: 400, weight: 0.6 },
      { id: 'l5-rock-1', kind: 'rock', x: 190, y: 410, radius: 42, value: 15, weight: 3.2 },
      { id: 'l5-gold-3', kind: 'gold', x: 405, y: 405, radius: 32, value: 280, weight: 1.6 }
    ]
  },
  {
    targetScore: 1050,
    items: [
      { id: 'l6-diamond-1', kind: 'diamond', x: 181, y: 170, radius: 20, value: 460, weight: 0.6 },
      { id: 'l6-gold-1', kind: 'gold', x: 200, y: 280, radius: 28, value: 320, weight: 1.4 },
      { id: 'l6-gold-2', kind: 'gold', x: 309, y: 388, radius: 34, value: 300, weight: 1.8 },
      { id: 'l6-diamond-2', kind: 'diamond', x: 460, y: 324, radius: 18, value: 480, weight: 0.6 },
      { id: 'l6-gold-3', kind: 'gold', x: 598, y: 319, radius: 30, value: 290, weight: 1.5 },
      { id: 'l6-rock-1', kind: 'rock', x: 669, y: 203, radius: 38, value: 15, weight: 3.2 }
    ]
  },
  {
    targetScore: 1150,
    items: [
      { id: 'l7-diamond-1', kind: 'diamond', x: 145, y: 213, radius: 18, value: 480, weight: 0.6 },
      { id: 'l7-gold-1', kind: 'gold', x: 209, y: 323, radius: 32, value: 330, weight: 1.6 },
      { id: 'l7-gold-2', kind: 'gold', x: 342, y: 388, radius: 36, value: 320, weight: 1.8 },
      { id: 'l7-diamond-2', kind: 'diamond', x: 513, y: 340, radius: 18, value: 500, weight: 0.6 },
      { id: 'l7-gold-3', kind: 'gold', x: 652, y: 301, radius: 34, value: 310, weight: 1.7 },
      { id: 'l7-rock-1', kind: 'rock', x: 672, y: 185, radius: 40, value: 15, weight: 3.2 }
    ]
  },
  {
    targetScore: 1250,
    items: [
      { id: 'l8-diamond-1', kind: 'diamond', x: 138, y: 177, radius: 18, value: 500, weight: 0.6 },
      { id: 'l8-gold-1', kind: 'gold', x: 164, y: 300, radius: 30, value: 350, weight: 1.6 },
      { id: 'l8-gold-2', kind: 'gold', x: 280, y: 389, radius: 36, value: 340, weight: 1.8 },
      { id: 'l8-diamond-2', kind: 'diamond', x: 441, y: 368, radius: 18, value: 520, weight: 0.6 },
      { id: 'l8-gold-3', kind: 'gold', x: 604, y: 362, radius: 34, value: 330, weight: 1.7 },
      { id: 'l8-rock-1', kind: 'rock', x: 655, y: 213, radius: 40, value: 15, weight: 3.2 }
    ]
  },
  {
    targetScore: 1350,
    items: [
      { id: 'l9-diamond-1', kind: 'diamond', x: 126, y: 247, radius: 16, value: 520, weight: 0.6 },
      { id: 'l9-gold-1', kind: 'gold', x: 218, y: 363, radius: 34, value: 370, weight: 1.8 },
      { id: 'l9-gold-2', kind: 'gold', x: 369, y: 409, radius: 40, value: 360, weight: 1.8 },
      { id: 'l9-diamond-2', kind: 'diamond', x: 496, y: 366, radius: 18, value: 540, weight: 0.6 },
      { id: 'l9-gold-3', kind: 'gold', x: 658, y: 336, radius: 36, value: 350, weight: 1.8 },
      { id: 'l9-rock-1', kind: 'rock', x: 654, y: 177, radius: 40, value: 15, weight: 3.2 }
    ]
  },
  {
    targetScore: 1450,
    items: [
      { id: 'l10-diamond-1', kind: 'diamond', x: 75, y: 229, radius: 18, value: 550, weight: 0.6 },
      { id: 'l10-gold-1', kind: 'gold', x: 167, y: 350, radius: 34, value: 390, weight: 1.8 },
      { id: 'l10-gold-2', kind: 'gold', x: 323, y: 412, radius: 38, value: 380, weight: 1.8 },
      { id: 'l10-diamond-2', kind: 'diamond', x: 466, y: 397, radius: 16, value: 580, weight: 0.6 },
      { id: 'l10-gold-3', kind: 'gold', x: 622, y: 339, radius: 36, value: 370, weight: 1.8 },
      { id: 'l10-rock-1', kind: 'rock', x: 694, y: 219, radius: 42, value: 15, weight: 3.2 }
    ]
  }
]

function levelState(level: number, score: number, status: GoldMinerStatus): GoldMinerState {
  const definition = LEVELS[level - 1] ?? LEVELS[0]!
  return {
    status,
    phase: 'swinging',
    level,
    angle: -GOLD_MINER_SWING_LIMIT,
    swingDirection: 1,
    ropeLength: 0,
    cargoId: null,
    items: definition.items.map(item => ({ ...item })),
    score,
    levelScore: 0,
    levelStartScore: score,
    targetScore: definition.targetScore,
    turnsRemaining: SHOTS_PER_LEVEL,
    maxTurns: SHOTS_PER_LEVEL
  }
}

export function createGoldMinerGame(): GoldMinerState {
  return levelState(1, 0, 'ready')
}

export function startGoldMinerGame(state: GoldMinerState): GoldMinerState {
  if (state.status !== 'ready') return state
  return { ...state, status: 'playing' }
}

export function getGoldMinerClawTip(angle: number, length: number): { x: number; y: number } {
  return { x: Math.sin(angle) * length, y: Math.cos(angle) * length }
}

function itemOnClawPath(items: GoldMinerItem[], angle: number, ropeLength = MAX_ROPE_LENGTH): { item: GoldMinerItem; distance: number } | null {
  const direction = getGoldMinerClawTip(angle, 1)
  const directionX = direction.x
  const directionY = direction.y
  let nearest: { item: GoldMinerItem; distance: number } | null = null

  for (const item of items) {
    const offsetX = item.x - ANCHOR_X
    const offsetY = item.y - ANCHOR_Y
    const along = offsetX * directionX + offsetY * directionY
    const across = Math.abs(offsetX * directionY - offsetY * directionX)
    if (along < 0 || across > item.radius) continue

    const entryDistance = Math.max(0, along - Math.sqrt(item.radius ** 2 - across ** 2))
    if (entryDistance > ropeLength) continue
    if (!nearest || entryDistance < nearest.distance) nearest = { item, distance: entryDistance }
  }

  return nearest
}

export function getGoldMinerClawTarget(state: GoldMinerState, ropeLength = MAX_ROPE_LENGTH): { item: GoldMinerItem; distance: number } | null {
  return itemOnClawPath(state.items, state.angle, ropeLength)
}

export function launchGoldMinerClaw(state: GoldMinerState): GoldMinerState {
  if ((state.status !== 'ready' && state.status !== 'playing') || state.phase !== 'swinging' || state.turnsRemaining <= 0) return state
  const playing = startGoldMinerGame(state)
  return { ...playing, phase: 'extending', ropeLength: 0, cargoId: null, turnsRemaining: playing.turnsRemaining - 1 }
}

function advanceSwing(angle: number, direction: -1 | 1, elapsedMs: number): { angle: number; swingDirection: -1 | 1 } {
  const halfSweep = GOLD_MINER_SWING_LIMIT * 2
  const cycle = halfSweep * 2
  const position = Math.max(0, Math.min(halfSweep, angle + GOLD_MINER_SWING_LIMIT))
  const unfoldedPosition = direction === 1 ? position : cycle - position
  const distance = GOLD_MINER_SWING_SPEED * elapsedMs / 1000
  if (!Number.isFinite(distance)) return { angle, swingDirection: direction }

  const cyclePosition = ((unfoldedPosition + distance) % cycle + cycle) % cycle
  const nextPosition = cyclePosition <= halfSweep ? cyclePosition : cycle - cyclePosition
  const nextDirection: -1 | 1 = cyclePosition < halfSweep ? 1 : -1
  return { angle: nextPosition - GOLD_MINER_SWING_LIMIT, swingDirection: nextDirection }
}

function finishShot(state: GoldMinerState): GoldMinerState {
  if (state.cargoId) {
    const cargo = state.items.find(item => item.id === state.cargoId)
    if (cargo) {
      const score = state.score + cargo.value
      const levelScore = state.levelScore + cargo.value
      const items = state.items.filter(item => item.id !== cargo.id)
      const status = levelScore >= state.targetScore
        ? (state.level === GOLD_MINER_LEVEL_COUNT ? 'won' : 'level-won')
        : state.turnsRemaining === 0 ? 'over' : 'playing'
      return { ...state, score, levelScore, items, status, phase: 'swinging', ropeLength: 0, cargoId: null }
    }
  }

  return {
    ...state,
    status: state.turnsRemaining === 0 ? 'over' : 'playing',
    phase: 'swinging',
    ropeLength: 0,
    cargoId: null
  }
}

export function advanceGoldMiner(state: GoldMinerState, elapsedMs: number): GoldMinerState {
  if (state.status !== 'playing' && state.status !== 'ready') return state
  if (!Number.isFinite(elapsedMs) || elapsedMs <= 0) return state

  if (state.phase === 'swinging') {
    const swing = advanceSwing(state.angle, state.swingDirection, elapsedMs)
    return { ...state, ...swing }
  }
  if (state.status !== 'playing') return state

  if (state.phase === 'extending') {
    const ropeLength = Math.min(MAX_ROPE_LENGTH, state.ropeLength + EXTEND_SPEED * elapsedMs / 1000)
    const hit = itemOnClawPath(state.items, state.angle, ropeLength)
    if (hit) return { ...state, ropeLength: hit.distance, cargoId: hit.item.id, phase: 'retracting' }
    if (ropeLength >= MAX_ROPE_LENGTH) return { ...state, ropeLength, phase: 'retracting' }
    return { ...state, ropeLength }
  }

  const cargo = state.cargoId ? state.items.find(item => item.id === state.cargoId) : undefined
  const speed = RETRACT_SPEED / (cargo?.weight ?? 1)
  const ropeLength = Math.max(0, state.ropeLength - speed * elapsedMs / 1000)
  const next = { ...state, ropeLength }
  return ropeLength === 0 ? finishShot(next) : next
}

export function nextGoldMinerLevel(state: GoldMinerState): GoldMinerState {
  if (state.status !== 'level-won' || state.level >= GOLD_MINER_LEVEL_COUNT) return state
  return levelState(state.level + 1, state.score, 'playing')
}

export function retryGoldMinerLevel(state: GoldMinerState): GoldMinerState {
  if (state.status !== 'over') return state
  return levelState(state.level, state.levelStartScore, 'playing')
}
