<template>
  <section
    ref="gameRoot"
    class="arcade-game arcade-game--snake"
    data-testid="arcade-game-snake"
    tabindex="0"
    :aria-label="t('arcade.cards.snake.title')"
    @keydown="handleKeydown"
  >
    <div class="snake-metrics">
      <div class="snake-metric" aria-live="polite">
        <span>{{ t('arcade.snake.score') }}</span>
        <strong>{{ game.score }}</strong>
      </div>
      <div class="snake-metric">
        <span>{{ t('arcade.snake.bestScore') }}</span>
        <strong>{{ Math.max(props.bestScore, game.score) }}</strong>
      </div>
      <div class="snake-metric">
        <span>{{ t('arcade.snake.elapsed') }}</span>
        <strong>{{ formatTime(elapsedMs) }}</strong>
      </div>
      <div v-if="props.bestTimeMs" class="snake-metric">
        <span>{{ t('arcade.snake.bestTime') }}</span>
        <strong>{{ formatTime(props.bestTimeMs) }}</strong>
      </div>
    </div>

    <div class="snake-play-area">
      <div
        class="snake-board"
        role="img"
        :aria-label="t('arcade.snake.boardSummary', { score: game.score, length: game.body.length })"
        :style="{ gridTemplateColumns: `repeat(${game.width}, minmax(0, 1fr))`, aspectRatio: `${game.width} / ${game.height}` }"
        @click="focusGame"
      >
        <div
          v-for="index in game.width * game.height"
          :key="index - 1"
          class="snake-cell"
          :class="cellClass(index - 1)"
          aria-hidden="true"
        />
      </div>

      <div class="snake-controls">
        <div class="snake-status" role="status">
          <strong v-if="game.status === 'won'" class="snake-status--won">{{ t('arcade.snake.youWin') }}</strong>
          <strong v-else-if="game.status === 'over'" class="snake-status--over">{{ t('arcade.snake.gameOver') }}</strong>
          <strong v-else-if="paused">{{ t('arcade.snake.paused') }}</strong>
          <span v-else>{{ t(started ? 'arcade.snake.instructions' : 'arcade.snake.ready') }}</span>
        </div>

        <div ref="directionControls" class="snake-dpad" role="group" :aria-label="t('arcade.snake.controls.label')">
          <button type="button" :aria-label="t('arcade.snake.controls.up')" :disabled="game.status !== 'playing'" @click="changeDirection('up')">
            <Icon name="arrowUp" size="md" aria-hidden="true" />
          </button>
          <button type="button" :aria-label="t('arcade.snake.controls.left')" :disabled="game.status !== 'playing'" @click="changeDirection('left')">
            <Icon name="arrowLeft" size="md" aria-hidden="true" />
          </button>
          <button type="button" :aria-label="t('arcade.snake.controls.down')" :disabled="game.status !== 'playing'" @click="changeDirection('down')">
            <Icon name="arrowDown" size="md" aria-hidden="true" />
          </button>
          <button type="button" :aria-label="t('arcade.snake.controls.right')" :disabled="game.status !== 'playing'" @click="changeDirection('right')">
            <Icon name="arrowRight" size="md" aria-hidden="true" />
          </button>
        </div>

        <div class="snake-actions">
          <button
            v-if="!started && game.status === 'playing'"
            ref="startButton"
            class="snake-action snake-action--primary"
            type="button"
            :aria-label="t('arcade.snake.start')"
            @click="startGame()"
          >
            <Icon name="play" size="sm" aria-hidden="true" />
            <span>{{ t('arcade.snake.start') }}</span>
          </button>
          <button
            v-else-if="game.status === 'playing'"
            ref="pauseButton"
            class="snake-action snake-action--secondary"
            :class="{ 'snake-action--primary': paused }"
            type="button"
            :aria-label="t(paused ? 'arcade.snake.resume' : 'arcade.snake.pause')"
            @click="togglePause"
          >
            <Icon v-if="paused" name="play" size="sm" aria-hidden="true" />
            <span v-else class="snake-pause-icon" aria-hidden="true"><i /><i /></span>
            <span>{{ t(paused ? 'arcade.snake.resume' : 'arcade.snake.pause') }}</span>
          </button>
          <button
            class="snake-action snake-action--secondary"
            :class="{ 'snake-action--primary': game.status !== 'playing' }"
            type="button"
            :aria-label="t('arcade.snake.newGame')"
            @click="newGame"
          >
            <Icon name="refresh" size="sm" aria-hidden="true" />
            <span>{{ t('arcade.snake.newGame') }}</span>
          </button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  changeSnakeDirection as updateDirection,
  createSnakeGame,
  stepSnake,
  type SnakeDirection,
  type SnakeState
} from './engine'

type RecordUpdate = { score?: number; durationMs?: number; moves?: number }

const props = defineProps<{
  bestScore: number
  bestTimeMs?: number | null
  bestMoves?: number | null
}>()
const emit = defineEmits<{ record: [payload: RecordUpdate] }>()
const { t } = useI18n()

const TICK_MS = 150
const game = ref<SnakeState>(createSnakeGame())
const gameRoot = ref<HTMLElement | null>(null)
const directionControls = ref<HTMLElement | null>(null)
const startButton = ref<HTMLButtonElement | null>(null)
const pauseButton = ref<HTMLButtonElement | null>(null)
const started = ref(false)
const paused = ref(false)
const elapsedMs = ref(0)
const occupied = computed(() => new Set(game.value.body))
let intervalId: number | null = null
let elapsedBeforeRun = 0
let runStartedAt = 0
let recordSent = false
let pausedByVisibility = false
let turnQueued = false

function isDocumentVisible() {
  return document.visibilityState === 'visible'
}

function clearTimer() {
  if (intervalId === null) return
  window.clearInterval(intervalId)
  intervalId = null
}

function startTimer() {
  if (intervalId !== null || !started.value || paused.value || !isDocumentVisible() || game.value.status !== 'playing') return
  runStartedAt = Date.now()
  intervalId = window.setInterval(tick, TICK_MS)
}

function startGame(direction = game.value.direction) {
  if (started.value || game.value.status !== 'playing') return
  if (document.activeElement === startButton.value) focusGame()
  if (direction !== game.value.direction) {
    game.value = createSnakeGame(game.value.width, game.value.height, Math.random, direction)
  }
  turnQueued = false
  started.value = true
  paused.value = false
  pausedByVisibility = false
  startTimer()
}

function pauseTimer() {
  if (!paused.value && intervalId !== null) {
    elapsedBeforeRun += Math.max(0, Date.now() - runStartedAt)
    elapsedMs.value = elapsedBeforeRun
  }
  clearTimer()
  paused.value = true
}

function finishRun(state: SnakeState) {
  clearTimer()
  if (document.activeElement === pauseButton.value || directionControls.value?.contains(document.activeElement)) {
    focusGame()
  }
  if (recordSent) return
  recordSent = true
  emit('record', {
    score: state.score,
    durationMs: elapsedMs.value
  })
}

function tick() {
  if (!isDocumentVisible()) {
    pauseByVisibility()
    return
  }

  turnQueued = false
  const next = stepSnake(game.value)
  game.value = next
  elapsedMs.value = elapsedBeforeRun + Math.max(0, Date.now() - runStartedAt)
  if (next.status !== 'playing') finishRun(next)
}

function changeDirection(direction: SnakeDirection) {
  if (!started.value) {
    startGame(direction)
    return
  }
  if (turnQueued) return

  const next = updateDirection(game.value, direction)
  if (next === game.value) return
  game.value = next
  turnQueued = true
}

function handleKeydown(event: KeyboardEvent) {
  if (game.value.status !== 'playing') return
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.isComposing) return
  const key = event.key.toLowerCase()
  const directions: Record<string, SnakeDirection> = {
    arrowup: 'up', w: 'up',
    arrowdown: 'down', s: 'down',
    arrowleft: 'left', a: 'left',
    arrowright: 'right', d: 'right'
  }
  const direction = directions[key]
  if (!direction) return
  event.preventDefault()
  changeDirection(direction)
}

function togglePause() {
  if (!started.value || game.value.status !== 'playing') return
  if (paused.value) {
    if (!isDocumentVisible()) return
    paused.value = false
    pausedByVisibility = false
    startTimer()
  } else {
    pausedByVisibility = false
    pauseTimer()
  }
}

function newGame() {
  clearTimer()
  game.value = createSnakeGame()
  turnQueued = false
  started.value = false
  paused.value = false
  elapsedMs.value = 0
  elapsedBeforeRun = 0
  recordSent = false
  pausedByVisibility = false
  focusGame()
}

function focusGame() {
  gameRoot.value?.focus({ preventScroll: true })
}

function pauseByVisibility() {
  if (!started.value || paused.value) return
  pausedByVisibility = true
  pauseTimer()
}

function handleVisibilityChange() {
  if (!isDocumentVisible()) {
    pauseByVisibility()
    return
  }
  if (pausedByVisibility && started.value && game.value.status === 'playing') {
    pausedByVisibility = false
    paused.value = false
    startTimer()
  } else if (started.value && !paused.value) {
    startTimer()
  }
}

function cellClass(index: number) {
  if (game.value.body[0] === index) return 'snake-cell--head'
  if (occupied.value.has(index)) return 'snake-cell--body'
  if (game.value.food === index) return 'snake-cell--food'
  return ''
}

function formatTime(value: number) {
  const seconds = Math.floor(Math.max(0, value) / 1000)
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}

onMounted(() => {
  focusGame()
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  clearTimer()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.arcade-game--snake {
  display: grid;
  min-width: 0;
  gap: 1rem;
  padding: clamp(0.75rem, 3vw, 1.25rem);
  border: 1px solid var(--arcade-border, var(--color-border));
  border-radius: 1rem;
  background: var(--arcade-panel, var(--color-surface));
  color: var(--arcade-text, var(--color-text-primary));
  box-shadow: var(--arcade-shadow, var(--shadow-sm));
}

.arcade-game--snake:focus-visible,
.snake-dpad button:focus-visible,
.snake-action:focus-visible {
  outline: 2px solid var(--arcade-focus, var(--color-primary));
  outline-offset: 3px;
}

.snake-metrics {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.snake-metric {
  display: grid;
  min-width: 5.25rem;
  gap: 0.125rem;
  padding: 0.5rem 0.75rem;
  border-radius: 0.625rem;
  background: var(--arcade-panel-soft, var(--color-surface-soft));
}

.snake-metric span {
  color: var(--arcade-muted, var(--color-text-secondary));
  font-size: 0.75rem;
}

.snake-metric strong {
  font-size: 1rem;
  font-variant-numeric: tabular-nums;
}

.snake-play-area {
  display: grid;
  grid-template-columns: minmax(0, 40rem) minmax(11rem, 15rem);
  justify-content: center;
  align-items: center;
  gap: clamp(1rem, 3vw, 2rem);
}

.snake-board {
  display: grid;
  width: 100%;
  grid-auto-rows: minmax(0, 1fr);
  gap: 2px;
  padding: 0.5rem;
  border-radius: 0.75rem;
  background: var(--arcade-board, var(--color-surface-soft));
}

.snake-cell {
  min-width: 0;
  min-height: 0;
  border-radius: 3px;
  background: var(--arcade-cell, var(--color-primary-soft));
}

.snake-cell--body { background: var(--arcade-accent, var(--color-primary)); }

.snake-cell--head {
  border: 2px solid var(--arcade-on-action, var(--color-on-action));
  background: var(--arcade-accent, var(--color-primary));
}

.snake-cell--food {
  border-radius: 50%;
  background: var(--arcade-flag, var(--color-warning));
}

.snake-controls {
  display: grid;
  justify-items: center;
  gap: 0.875rem;
}

.snake-status {
  display: grid;
  min-height: 2.75rem;
  align-items: center;
  color: var(--arcade-muted, var(--color-text-secondary));
  font-size: 0.875rem;
  text-align: center;
}

.snake-status strong { color: var(--arcade-text, var(--color-text-primary)); }
.snake-status .snake-status--won { color: var(--arcade-accent-strong, var(--color-success)); }
.snake-status .snake-status--over { color: var(--arcade-danger, var(--color-danger)); }

.snake-dpad {
  display: grid;
  grid-template-columns: repeat(3, 3rem);
  grid-template-rows: repeat(2, 3rem);
  gap: 0.375rem;
}

.snake-dpad button,
.snake-action {
  border: 1px solid var(--arcade-border, var(--color-border));
  border-radius: 0.625rem;
  background: var(--arcade-panel-soft, var(--color-surface-soft));
  color: var(--arcade-text, var(--color-text-primary));
  cursor: pointer;
  transition: border-color 160ms ease, background-color 160ms ease;
}

.snake-dpad button { display: grid; place-items: center; }
.snake-dpad button:nth-child(1) { grid-column: 2; grid-row: 1; }
.snake-dpad button:nth-child(2) { grid-column: 1; grid-row: 2; }
.snake-dpad button:nth-child(3) { grid-column: 2; grid-row: 2; }
.snake-dpad button:nth-child(4) { grid-column: 3; grid-row: 2; }
.snake-dpad button:disabled { opacity: 0.5; cursor: default; }

.snake-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.5rem;
}

.snake-pause-icon {
  display: inline-flex;
  width: 0.875rem;
  height: 0.875rem;
  align-items: stretch;
  justify-content: center;
  gap: 3px;
}

.snake-pause-icon i { width: 4px; border-radius: 2px; background: currentColor; }

.snake-action {
  display: inline-flex;
  min-height: 2.75rem;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  padding: 0 0.75rem;
  font-size: 0.875rem;
  font-weight: 650;
}

.snake-action--primary {
  border-color: transparent;
  background: var(--arcade-action, var(--color-action));
  color: var(--arcade-on-action, var(--color-on-action));
}

@media (hover: hover) {
  .snake-dpad button:not(:disabled):hover,
  .snake-action:not(.snake-action--primary):hover {
    border-color: var(--arcade-accent-border, var(--color-primary-border));
  }

  .snake-action--primary:hover {
    background: var(--arcade-action-hover, var(--color-action-hover));
  }
}

@media (max-width: 680px) {
  .snake-play-area { grid-template-columns: minmax(0, 32rem); }
  .snake-metric { flex: 1 1 5.25rem; }
}

@media (prefers-reduced-motion: reduce) {
  .snake-dpad button,
  .snake-action { transition: none; }
}
</style>
