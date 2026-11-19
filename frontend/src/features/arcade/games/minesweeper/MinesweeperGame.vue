<template>
  <section class="arcade-game arcade-minesweeper" data-testid="arcade-game-minesweeper">
    <div class="arcade-game-toolbar">
      <div class="arcade-game-stats">
        <div class="arcade-game-stat">
          <span>{{ t('arcade.score') }}</span>
          <strong>{{ currentScore }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.bestScore') }}</span>
          <strong>{{ props.bestScore }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.minesweeper.minesRemaining', { count: minesRemaining }) }}</span>
          <strong>{{ minesRemaining }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.minesweeper.elapsed') }}</span>
          <strong data-testid="arcade-game-timer">{{ formatDuration(elapsedMs) }}</strong>
        </div>
        <div v-if="props.bestTimeMs != null" class="arcade-game-stat">
          <span>{{ t('arcade.bestTime') }}</span>
          <strong>{{ formatDuration(props.bestTimeMs) }}</strong>
        </div>
      </div>

      <button class="arcade-game-action" data-testid="minesweeper-new-game" type="button" @click="resetGame">
        <Icon name="refresh" size="sm" aria-hidden="true" />
        {{ t('arcade.newGame') }}
      </button>
    </div>

    <div class="minesweeper-controls">
      <div class="minesweeper-segment" role="group" :aria-label="t('arcade.difficulty.label')">
        <button
          v-for="level in difficultyOptions"
          :key="level.id"
          :data-testid="`minesweeper-difficulty-${level.id}`"
          type="button"
          :aria-pressed="difficulty === level.id"
          @click="selectDifficulty(level.id)"
        >
          {{ t(`arcade.difficulty.${level.id}`) }}
        </button>
      </div>

      <div class="minesweeper-segment" role="group" :aria-label="t('arcade.minesweeper.mode')">
        <button
          data-testid="minesweeper-mode-reveal"
          type="button"
          :aria-pressed="mode === 'reveal'"
          @click="mode = 'reveal'"
        >
          {{ t('arcade.minesweeper.reveal') }}
        </button>
        <button
          data-testid="minesweeper-mode-flag"
          type="button"
          :aria-pressed="mode === 'flag'"
          @click="mode = 'flag'"
        >
          {{ t('arcade.minesweeper.flag') }}
        </button>
      </div>
    </div>

    <p v-if="game.status !== 'playing'" class="minesweeper-result" role="status" aria-live="polite">
      <span class="minesweeper-result-mark" aria-hidden="true">{{ game.status === 'won' ? '✓' : '×' }}</span>
      {{ game.status === 'won' ? t('arcade.youWin') : t('arcade.gameOver') }}
    </p>

    <div class="minesweeper-board-scroll">
      <div
        class="minesweeper-board"
        role="group"
        :aria-label="t('arcade.minesweeper.boardLabel')"
        :style="{ gridTemplateColumns: `repeat(${game.columns}, minmax(0, 1fr))` }"
      >
        <button
          v-for="(cell, index) in game.cells"
          :key="index"
          :data-testid="`minesweeper-cell-${index}`"
          class="minesweeper-cell"
          :class="{
            'is-revealed': cell.revealed,
            'is-flagged': cell.flagged,
            'is-mine': cell.revealed && cell.mine
          }"
          :data-flagged="cell.flagged"
          :data-adjacent="cell.adjacent"
          type="button"
          :disabled="game.status !== 'playing'"
          :aria-pressed="cell.flagged ? 'true' : undefined"
          :aria-label="cellLabel(cell, index)"
          :title="cellLabel(cell, index)"
          tabindex="0"
          @click="handleCellClick(index)"
          @contextmenu.prevent="toggleFlag(index)"
        >
          <span aria-hidden="true">{{ cellContent(cell) }}</span>
        </button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  createMinesweeperGame,
  revealMinesweeperCell,
  toggleMinesweeperFlag,
  type MinesweeperState,
  type MineCell
} from './engine'

type Difficulty = 'easy' | 'medium' | 'hard'
type RecordPayload = { score?: number; durationMs?: number; moves?: number }

const props = withDefaults(defineProps<{
  bestScore: number
  bestTimeMs?: number | null
  bestMoves?: number | null
}>(), {
  bestScore: 0,
  bestTimeMs: null,
  bestMoves: null
})
const emit = defineEmits<{ record: [payload: RecordPayload] }>()
const { t } = useI18n()

const difficultyOptions: Array<{ id: Difficulty; rows: number; columns: number; mines: number }> = [
  { id: 'easy', rows: 9, columns: 9, mines: 10 },
  { id: 'medium', rows: 16, columns: 16, mines: 40 },
  { id: 'hard', rows: 16, columns: 30, mines: 99 }
]
const difficulty = ref<Difficulty>('easy')
const mode = ref<'reveal' | 'flag'>('reveal')
const game = ref<MinesweeperState>(createMinesweeperGame(9, 9, 10, 0))
const hasStarted = ref(false)
const elapsedMs = ref(0)
const recordSubmitted = ref(false)
let accumulatedMs = 0
let segmentStartedAt: number | null = null
let clockInterval: ReturnType<typeof setInterval> | null = null

const selectedLevel = computed(() => difficultyOptions.find(level => level.id === difficulty.value)!)
const minesRemaining = computed(() => Math.max(0, game.value.mineCount - game.value.cells.filter(cell => cell.flagged).length))
const currentScore = computed(() => game.value.status === 'won' ? scoreForWin(elapsedMs.value) : 0)

function formatDuration(value: number) {
  const totalSeconds = Math.max(0, Math.floor(value / 1000))
  return `${Math.floor(totalSeconds / 60)}:${String(totalSeconds % 60).padStart(2, '0')}`
}

function scoreForWin(duration: number) {
  return Math.max(0, selectedLevel.value.mines * 100 + 600 - Math.floor(duration / 1000))
}

function updateElapsed() {
  if (segmentStartedAt !== null) elapsedMs.value = accumulatedMs + Date.now() - segmentStartedAt
}

function clearClock() {
  if (clockInterval !== null) clearInterval(clockInterval)
  clockInterval = null
  if (segmentStartedAt !== null) {
    accumulatedMs += Date.now() - segmentStartedAt
    elapsedMs.value = accumulatedMs
  }
  segmentStartedAt = null
}

function resumeClock() {
  if (!hasStarted.value || game.value.status !== 'playing' || document.visibilityState !== 'visible' || clockInterval !== null) return
  segmentStartedAt = Date.now()
  clockInterval = setInterval(updateElapsed, 250)
}

function syncClockVisibility() {
  if (document.visibilityState !== 'visible') clearClock()
  else resumeClock()
}

function startClock() {
  if (hasStarted.value) return
  hasStarted.value = true
  accumulatedMs = 0
  elapsedMs.value = 0
  resumeClock()
}

function resetClock() {
  clearClock()
  accumulatedMs = 0
  elapsedMs.value = 0
  hasStarted.value = false
}

function finishClock() {
  clearClock()
}

function resetGame() {
  resetClock()
  recordSubmitted.value = false
  const level = selectedLevel.value
  game.value = createMinesweeperGame(level.rows, level.columns, level.mines, 0)
  mode.value = 'reveal'
}

function selectDifficulty(value: Difficulty) {
  if (difficulty.value === value) return
  difficulty.value = value
  resetGame()
}

function toggleFlag(index: number) {
  game.value = toggleMinesweeperFlag(game.value, index)
}

function handleCellClick(index: number) {
  if (mode.value === 'flag') {
    toggleFlag(index)
    return
  }

  const cell = game.value.cells[index]
  if (!cell || cell.flagged || game.value.status !== 'playing') return
  const level = selectedLevel.value
  let currentGame = game.value
  if (!hasStarted.value) {
    currentGame = createMinesweeperGame(level.rows, level.columns, level.mines, index)
    game.value.cells.forEach((existingCell, flaggedIndex) => {
      if (existingCell.flagged) currentGame = toggleMinesweeperFlag(currentGame, flaggedIndex)
    })
  }
  startClock()
  game.value = revealMinesweeperCell(currentGame, index)

  if (game.value.status !== 'playing') {
    finishClock()
    if (game.value.status === 'won' && !recordSubmitted.value) {
      recordSubmitted.value = true
      emit('record', { score: scoreForWin(elapsedMs.value), durationMs: elapsedMs.value })
    }
  }
}

function cellContent(cell: MineCell) {
  if (cell.flagged && !cell.revealed) return 'F'
  if (!cell.revealed) return ''
  if (cell.mine) return '✹'
  return cell.adjacent > 0 ? String(cell.adjacent) : ''
}

function cellLabel(cell: MineCell, index: number) {
  const row = Math.floor(index / game.value.columns) + 1
  const column = (index % game.value.columns) + 1
  if (cell.flagged) return t('arcade.minesweeper.cellFlagged', { row, column })
  if (!cell.revealed) return t('arcade.minesweeper.cellHidden', { row, column })
  if (cell.mine) return t('arcade.minesweeper.cellMine', { row, column })
  return t('arcade.minesweeper.cellRevealed', { row, column, adjacent: cell.adjacent })
}

onMounted(() => document.addEventListener('visibilitychange', syncClockVisibility))
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', syncClockVisibility)
  clearClock()
})
</script>

<style scoped>
.arcade-minesweeper {
  display: grid;
  gap: 18px;
  min-width: 0;
  color: var(--arcade-text, #edf4ff);
}

.arcade-game-toolbar,
.minesweeper-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}

.arcade-game-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.arcade-game-stat {
  display: grid;
  min-width: 90px;
  gap: 3px;
  padding: 9px 12px;
  border: 1px solid var(--arcade-border, rgba(222, 235, 255, 0.15));
  border-radius: 13px;
  background: var(--arcade-glass, rgba(20, 31, 51, 0.62));
  color: var(--arcade-muted, rgba(237, 244, 255, 0.68));
  font-size: 12px;
}

.arcade-game-stat strong {
  color: var(--arcade-text, #edf4ff);
  font-size: 16px;
  font-variant-numeric: tabular-nums;
}

.arcade-game-action,
.minesweeper-segment button {
  display: inline-flex;
  min-height: 42px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 1px solid var(--arcade-border, rgba(222, 235, 255, 0.18));
  border-radius: 12px;
  background: var(--arcade-glass, rgba(20, 31, 51, 0.68));
  color: var(--arcade-text, #edf4ff);
  padding: 0 13px;
  font: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: background-color 160ms ease, border-color 160ms ease, color 160ms ease, transform 160ms ease;
}

.arcade-game-action:hover,
.minesweeper-segment button:hover {
  border-color: var(--arcade-accent-border, rgba(104, 226, 205, 0.65));
  background: var(--arcade-glass-strong, rgba(36, 57, 82, 0.84));
}

.arcade-game-action:focus-visible,
.minesweeper-segment button:focus-visible,
.minesweeper-cell:focus-visible {
  outline: 3px solid var(--arcade-focus, #67e8d1);
  outline-offset: 2px;
}

.minesweeper-controls { flex-wrap: wrap; }

.minesweeper-segment {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.minesweeper-segment button[aria-pressed='true'] {
  border-color: var(--arcade-accent-border, rgba(104, 226, 205, 0.7));
  background: var(--arcade-accent-soft, rgba(70, 205, 183, 0.2));
  color: var(--arcade-accent, #82efdc);
}

.minesweeper-result {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 12px 14px;
  border: 1px solid var(--arcade-accent-border, rgba(104, 226, 205, 0.42));
  border-radius: 14px;
  background: var(--arcade-accent-soft, rgba(70, 205, 183, 0.12));
  color: var(--arcade-text, #edf4ff);
  font-weight: 650;
}

.minesweeper-result-mark {
  display: grid;
  width: 27px;
  height: 27px;
  place-items: center;
  border-radius: 50%;
  background: var(--arcade-accent, #63d7c2);
  color: #102421;
}

.minesweeper-board-scroll {
  max-width: 100%;
  overflow-x: auto;
  overscroll-behavior-x: contain;
  padding: 3px;
}

.minesweeper-board {
  display: grid;
  width: max-content;
  gap: 4px;
  margin: 0 auto;
  padding: 10px;
  border: 1px solid var(--arcade-border, rgba(222, 235, 255, 0.16));
  border-radius: 19px;
  background: var(--arcade-board, rgba(9, 16, 30, 0.58));
}

.minesweeper-cell {
  display: grid;
  width: clamp(25px, 3.4vw, 38px);
  aspect-ratio: 1;
  place-items: center;
  border: 1px solid var(--arcade-cell-border, rgba(218, 231, 255, 0.16));
  border-radius: 8px;
  background: var(--arcade-cell, rgba(72, 94, 126, 0.58));
  color: var(--arcade-cell-number, #d9e7ff);
  font: inherit;
  font-size: clamp(11px, 1.5vw, 15px);
  font-weight: 750;
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease, transform 140ms ease;
}

.minesweeper-cell:hover:not(:disabled) { transform: translateY(-1px); }
.minesweeper-cell:disabled { cursor: default; }
.minesweeper-cell.is-revealed { border-color: var(--arcade-cell-open-border, rgba(222, 235, 255, 0.1)); background: var(--arcade-cell-open, rgba(190, 209, 232, 0.15)); }
.minesweeper-cell.is-flagged { color: var(--arcade-flag, #ffb454); }
.minesweeper-cell.is-mine { background: var(--arcade-danger-soft, rgba(255, 96, 116, 0.28)); color: var(--arcade-danger, #ff8191); }
.minesweeper-cell[data-adjacent='1'] { color: var(--arcade-number-one, #69d7ff); }
.minesweeper-cell[data-adjacent='2'] { color: var(--arcade-number-two, #71e1a2); }
.minesweeper-cell[data-adjacent='3'] { color: var(--arcade-number-three, #ffc56b); }
.minesweeper-cell[data-adjacent='4'] { color: var(--arcade-number-four, #c5a6ff); }

@supports (backdrop-filter: blur(1px)) {
  .arcade-game-stat,
  .arcade-game-action,
  .minesweeper-segment button { -webkit-backdrop-filter: blur(14px); backdrop-filter: blur(14px); }
}

@media (max-width: 680px) {
  .arcade-game-toolbar { align-items: flex-start; flex-direction: column; }
  .arcade-game-stats { width: 100%; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .arcade-game-stat { min-width: 0; }
  .arcade-game-action { align-self: flex-end; min-height: 44px; }
  .minesweeper-controls { align-items: stretch; flex-direction: column; }
  .minesweeper-segment { display: grid; grid-template-columns: repeat(auto-fit, minmax(92px, 1fr)); }
  .minesweeper-segment button { min-height: 44px; }
  .minesweeper-board { margin: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .arcade-game-action,
  .minesweeper-segment button,
  .minesweeper-cell { transition: none; }
  .minesweeper-cell:hover:not(:disabled) { transform: none; }
}
</style>
