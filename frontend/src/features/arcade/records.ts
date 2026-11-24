export type ArcadeGameId = '2048' | 'snake' | 'minesweeper' | 'memory' | 'goldMiner'

export interface ArcadeResult {
  score?: number
  durationMs?: number
  moves?: number
}

export interface ArcadeGameRecord {
  bestScore: number
  bestTimeMs: number
  bestMoves: number
}

export type ArcadeRecords = Record<ArcadeGameId, ArcadeGameRecord>

interface ArcadeStorage {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
}

const STORAGE_KEY = 'modurelay.arcade.records.v1'
const GAME_IDS: ArcadeGameId[] = ['2048', 'snake', 'minesweeper', 'memory', 'goldMiner']

function emptyRecord(): ArcadeGameRecord {
  return { bestScore: 0, bestTimeMs: 0, bestMoves: 0 }
}

function emptyRecords(): ArcadeRecords {
  return {
    '2048': emptyRecord(),
    snake: emptyRecord(),
    minesweeper: emptyRecord(),
    memory: emptyRecord(),
    goldMiner: emptyRecord()
  }
}

function getStorage(storage?: ArcadeStorage): ArcadeStorage | null {
  if (storage) return storage
  try {
    return globalThis.localStorage ?? null
  } catch {
    return null
  }
}

function validMetric(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0
}

function normalizeRecords(value: unknown): ArcadeRecords {
  const records = emptyRecords()
  if (!value || typeof value !== 'object' || Array.isArray(value)) return records

  const source = value as Record<string, unknown>
  for (const gameId of GAME_IDS) {
    const candidate = source[gameId]
    if (!candidate || typeof candidate !== 'object' || Array.isArray(candidate)) continue
    const item = candidate as Record<string, unknown>
    records[gameId] = {
      bestScore: validMetric(item.bestScore),
      bestTimeMs: validMetric(item.bestTimeMs),
      bestMoves: validMetric(item.bestMoves)
    }
  }
  return records
}

export function readArcadeRecords(storage?: ArcadeStorage): ArcadeRecords {
  try {
    const raw = getStorage(storage)?.getItem(STORAGE_KEY)
    return raw ? normalizeRecords(JSON.parse(raw)) : emptyRecords()
  } catch {
    return emptyRecords()
  }
}

export function saveArcadeResult(
  gameId: ArcadeGameId,
  result: ArcadeResult,
  storage?: ArcadeStorage
): ArcadeRecords {
  const records = readArcadeRecords(storage)
  const current = records[gameId]
  const score = validMetric(result.score)
  const durationMs = validMetric(result.durationMs)
  const moves = validMetric(result.moves)

  if (score > current.bestScore) current.bestScore = score
  if (durationMs && (!current.bestTimeMs || durationMs < current.bestTimeMs)) current.bestTimeMs = durationMs
  if (moves && (!current.bestMoves || moves < current.bestMoves)) current.bestMoves = moves

  try {
    getStorage(storage)?.setItem(STORAGE_KEY, JSON.stringify(records))
  } catch {
    // Storage can be disabled or full; the game result remains usable in memory.
  }
  return records
}
