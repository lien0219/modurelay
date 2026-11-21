<template>
  <section
    ref="gameRoot"
    class="arcade-game arcade-minesweeper"
    data-testid="arcade-game-minesweeper"
    tabindex="-1"
  >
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

    <p v-if="game.status !== 'playing'" class="minesweeper-result" :class="{ 'is-lost': game.status === 'lost' }" role="status" aria-live="polite">
      <span class="minesweeper-result-mark" aria-hidden="true">{{ game.status === 'won' ? '✓' : '×' }}</span>
      {{ game.status === 'won' ? t('arcade.youWin') : t('arcade.gameOver') }}
    </p>

    <div class="minesweeper-board-scroll">
      <div
        class="minesweeper-board"
        role="group"
        :aria-label="t('arcade.minesweeper.boardLabel')"
        :style="{ '--mine-columns': game.columns }"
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
const gameRoot = ref<HTMLElement | null>(null)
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
  if (cell.flagged && !cell.revealed) return '⚑'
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

onMounted(() => {
  gameRoot.value?.focus({ preventScroll: true })
  document.addEventListener('visibilitychange', syncClockVisibility)
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', syncClockVisibility)
  clearClock()
})
</script>

<style scoped src="../game-panel.css"></style>

<style scoped>
.minesweeper-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--arcade-border, var(--color-border));
}

.minesweeper-segment {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.minesweeper-segment button {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 1px solid var(--arcade-border, var(--color-border));
  border-radius: 10px;
  background: var(--arcade-panel, var(--color-surface));
  color: var(--arcade-text, var(--color-text-primary));
  padding: 4px 12px;
  font: inherit;
  font-size: 14px;
  cursor: pointer;
  transition: background-color 160ms ease, border-color 160ms ease;
}

.minesweeper-segment button:hover {
  border-color: var(--arcade-accent-border, var(--color-primary-border));
  background: var(--arcade-panel-soft, var(--color-surface-soft));
}

.minesweeper-segment button:focus-visible,
.minesweeper-board-scroll:focus-visible {
  outline: 2px solid var(--arcade-focus, var(--color-primary));
  outline-offset: 2px;
}

.minesweeper-segment button[aria-pressed='true'] {
  border-color: var(--arcade-accent-border, var(--color-primary-border));
  background: var(--arcade-accent-soft, var(--color-primary-soft));
  font-weight: 650;
}

.minesweeper-result {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--arcade-success-soft, var(--color-success-soft));
  color: var(--arcade-text, var(--color-text-primary));
  font-weight: 650;
}

.minesweeper-result-mark {
  color: var(--arcade-success, var(--color-success));
}

.minesweeper-result.is-lost { background: var(--arcade-danger-soft, var(--color-danger-soft)); }
.minesweeper-result.is-lost .minesweeper-result-mark { color: var(--arcade-danger, var(--color-danger)); }

.minesweeper-board-scroll {
  min-width: 0;
  max-width: 100%;
  overflow-x: auto;
  overscroll-behavior-x: contain;
  padding: 3px;
}

.minesweeper-board {
  --mine-gap: 4px;
  --mine-padding: 10px;
  --mine-spacing: calc((var(--mine-columns) - 1) * var(--mine-gap) + 2 * var(--mine-padding));
  display: grid;
  width: min(100%, calc(var(--mine-columns) * 38px + var(--mine-spacing)));
  min-width: calc(var(--mine-columns) * 24px + var(--mine-spacing));
  grid-template-columns: repeat(var(--mine-columns), minmax(0, 1fr));
  gap: var(--mine-gap);
  margin-inline: auto;
  padding: var(--mine-padding);
  border-radius: 12px;
  background: var(--arcade-board, var(--color-surface-soft));
}

.minesweeper-cell {
  display: grid;
  aspect-ratio: 1;
  place-items: center;
  padding: 0;
  border: 1px solid var(--arcade-cell-border, var(--color-border-strong));
  border-radius: 6px;
  background: var(--arcade-panel, var(--color-surface));
  color: var(--arcade-text, var(--color-text-primary));
  font: inherit;
  font-size: clamp(12px, 1.5vw, 15px);
  font-weight: 750;
  cursor: pointer;
  transition: background-color 140ms ease, border-color 140ms ease;
}

.minesweeper-cell:focus-visible {
  outline: 2px solid var(--arcade-focus, var(--color-primary));
  outline-offset: -2px;
}

@media (hover: hover) {
  .minesweeper-cell:not(:disabled):not(.is-revealed):hover { border-color: var(--arcade-accent-border, var(--color-primary-border)); }
}

.minesweeper-cell:disabled,
.minesweeper-cell.is-revealed { cursor: default; }
.minesweeper-cell.is-revealed { border-color: var(--arcade-cell-open-border, var(--color-border)); background: var(--arcade-board, var(--color-surface-soft)); }
.minesweeper-cell.is-flagged { color: var(--arcade-flag, var(--color-warning)); }
.minesweeper-cell.is-mine { background: var(--arcade-danger-soft, var(--color-danger-soft)); color: var(--arcade-danger, var(--color-danger)); }
.minesweeper-cell.is-revealed:not(.is-mine)[data-adjacent='1'] { color: var(--arcade-number-one, var(--color-info)); }
.minesweeper-cell.is-revealed:not(.is-mine)[data-adjacent='2'] { color: var(--arcade-number-two, var(--color-success)); }
.minesweeper-cell.is-revealed:not(.is-mine)[data-adjacent='3'] { color: var(--arcade-number-three, var(--color-warning)); }
.minesweeper-cell.is-revealed:not(.is-mine)[data-adjacent='4'] { color: var(--arcade-number-four, var(--color-text-secondary)); }

@media (max-width: 680px) {
  .minesweeper-controls { align-items: stretch; flex-direction: column; }
  .minesweeper-segment { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); }
  .minesweeper-segment button { min-height: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .minesweeper-segment button,
  .minesweeper-cell { transition: none; }
}
</style>
