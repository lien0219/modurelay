<template>
  <section
    class="arcade-game arcade-game--snake"
    data-testid="arcade-game-snake"
    tabindex="0"
    aria-label="Snake"
    @keydown="handleKeydown"
  >
    <header class="snake-header">
      <div class="snake-title">
        <span class="snake-eyebrow">MODURELAY ARCADE</span>
        <h2>Snake</h2>
      </div>
      <div class="snake-metrics" aria-live="polite">
        <div class="snake-metric">
          <span>{{ t('arcade.snake.score') }}</span>
          <strong>{{ game.score }}</strong>
        </div>
        <div class="snake-metric">
          <span>{{ t('arcade.snake.bestScore') }}</span>
          <strong>{{ Math.max(props.bestScore, game.score) }}</strong>
        </div>
        <div v-if="props.bestTimeMs" class="snake-metric snake-metric--time">
          <span>{{ t('arcade.snake.bestTime') }}</span>
          <strong>{{ formatTime(props.bestTimeMs) }}</strong>
        </div>
      </div>
    </header>

    <div class="snake-play-area">
      <div
        class="snake-board"
        role="img"
        :aria-label="t('arcade.snake.boardSummary', { score: game.score, length: game.body.length })"
        :style="{ gridTemplateColumns: `repeat(${game.width}, minmax(0, 1fr))` }"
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
        <div class="snake-status" :class="{ 'snake-status--ready': !started }" role="status" aria-live="polite">
          <template v-if="!started">
            <span>{{ t('arcade.snake.ready') }}</span>
          </template>
          <template v-else-if="game.status === 'playing'">
            <span>{{ t('arcade.snake.score') }} · {{ game.score }}</span>
            <span>{{ formatTime(elapsedMs) }}</span>
          </template>
          <strong v-else>{{ t(game.status === 'won' ? 'arcade.snake.youWin' : 'arcade.snake.gameOver') }}</strong>
        </div>

        <div class="snake-dpad" role="group" :aria-label="t('arcade.snake.controls.label')">
          <span class="snake-dpad-spacer" aria-hidden="true" />
          <button type="button" :aria-label="t('arcade.snake.controls.up')" @click="changeDirection('up')">
            <Icon name="arrowUp" size="md" aria-hidden="true" />
          </button>
          <span class="snake-dpad-spacer" aria-hidden="true" />
          <button type="button" :aria-label="t('arcade.snake.controls.left')" @click="changeDirection('left')">
            <Icon name="arrowLeft" size="md" aria-hidden="true" />
          </button>
          <button type="button" :aria-label="t('arcade.snake.controls.down')" @click="changeDirection('down')">
            <Icon name="arrowDown" size="md" aria-hidden="true" />
          </button>
          <button type="button" :aria-label="t('arcade.snake.controls.right')" @click="changeDirection('right')">
            <Icon name="arrowRight" size="md" aria-hidden="true" />
          </button>
        </div>

        <div class="snake-actions">
          <button
            v-if="!started && game.status === 'playing'"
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
            class="snake-action snake-action--secondary"
            type="button"
            :aria-label="t(paused ? 'arcade.snake.resume' : 'arcade.snake.pause')"
            @click="togglePause"
          >
            <Icon v-if="paused" name="play" size="sm" aria-hidden="true" />
            <span v-else class="snake-pause-icon" aria-hidden="true"><i /><i /></span>
            <span>{{ t(paused ? 'arcade.snake.resume' : 'arcade.snake.pause') }}</span>
          </button>
          <button class="snake-action snake-action--primary" type="button" :aria-label="t('arcade.snake.newGame')" @click="newGame">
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
const started = ref(false)
const paused = ref(false)
const elapsedMs = ref(0)
const occupied = computed(() => new Set(game.value.body))
let intervalId: number | null = null
let elapsedBeforeRun = 0
let runStartedAt = 0
let recordSent = false
let pausedByVisibility = false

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
  if (direction !== game.value.direction) {
    game.value = createSnakeGame(game.value.width, game.value.height, Math.random, direction)
  }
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
  game.value = updateDirection(game.value, direction)
}

function handleKeydown(event: KeyboardEvent) {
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
  started.value = false
  paused.value = false
  elapsedMs.value = 0
  elapsedBeforeRun = 0
  recordSent = false
  pausedByVisibility = false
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
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  clearTimer()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.arcade-game--snake {
  --snake-ink: #f7f9fc;
  --snake-muted: #aebbd0;
  --snake-edge: rgba(210, 230, 244, .15);
  display: grid;
  gap: 22px;
  min-width: 0;
  padding: clamp(16px, 3vw, 28px);
  border: 1px solid var(--snake-edge);
  border-radius: 24px;
  background:
    radial-gradient(ellipse at 0 0, rgba(39, 213, 174, .14), transparent 44%),
    radial-gradient(ellipse at 100% 100%, rgba(94, 148, 255, .14), transparent 42%),
    linear-gradient(145deg, rgba(11, 23, 37, .97), rgba(16, 37, 49, .93));
  color: var(--snake-ink);
  box-shadow: 0 24px 64px rgba(3, 15, 24, .3), inset 0 1px 0 rgba(255, 255, 255, .1);
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .arcade-game--snake { -webkit-backdrop-filter: blur(18px); backdrop-filter: blur(18px); }
}

.arcade-game--snake:focus-visible { outline: 3px solid rgba(113, 239, 214, .9); outline-offset: 4px; }
.snake-header { display: flex; align-items: center; justify-content: space-between; gap: 18px; }
.snake-title { min-width: 0; }
.snake-eyebrow { color: #8eacc4; font-size: 10px; font-weight: 700; letter-spacing: .14em; }
.snake-title h2 { margin: 4px 0 0; font-size: clamp(24px, 4vw, 34px); line-height: 1; font-weight: 800; }
.snake-metrics { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
.snake-metric { display: grid; min-width: 84px; gap: 3px; padding: 8px 12px; border: 1px solid var(--snake-edge); border-radius: 12px; background: rgba(16, 31, 46, .72); text-align: center; }
.snake-metric span { color: var(--snake-muted); font-size: 11px; }
.snake-metric strong { color: #f6fbff; font-size: 18px; font-variant-numeric: tabular-nums; }
.snake-metric--time strong { color: #a8f0d7; }
.snake-play-area { display: grid; grid-template-columns: minmax(0, 1fr) minmax(172px, .38fr); align-items: center; gap: clamp(18px, 4vw, 36px); }
.snake-board { display: grid; width: min(100%, 640px); aspect-ratio: 18 / 14; justify-self: center; gap: 2px; padding: 8px; border: 1px solid rgba(190, 224, 228, .16); border-radius: 18px; background: linear-gradient(145deg, rgba(8, 22, 35, .82), rgba(17, 45, 54, .76)); box-shadow: inset 0 2px 12px rgba(0, 0, 0, .24); }
.snake-cell { min-width: 0; min-height: 0; border-radius: 3px; background: rgba(123, 169, 183, .08); }
.snake-cell--body { background: linear-gradient(145deg, #81e0bb, #32a98c); box-shadow: inset 0 1px 0 rgba(231, 255, 244, .7), 0 2px 8px rgba(20, 189, 148, .18); }
.snake-cell--head { background: linear-gradient(145deg, #d4ff82, #a1df4b); box-shadow: inset 0 1px 0 rgba(255,255,255,.8), 0 0 14px rgba(180, 244, 97, .32); }
.snake-cell--food { border-radius: 50%; background: radial-gradient(circle at 35% 30%, #ffe8a3, #ff8c62 72%); box-shadow: 0 0 12px rgba(255, 148, 100, .4); }
.snake-controls { display: grid; justify-items: center; gap: 16px; }
.snake-status { display: flex; width: 100%; min-height: 44px; align-items: center; justify-content: space-between; gap: 10px; color: var(--snake-muted); font-size: 13px; font-variant-numeric: tabular-nums; }
.snake-status--ready { justify-content: center; text-align: center; }
.snake-status strong { width: 100%; color: #fff0c8; font-size: 18px; text-align: center; }
.snake-dpad { display: grid; grid-template-columns: repeat(3, 48px); grid-template-rows: repeat(2, 48px); gap: 8px; }
.snake-dpad button { display: grid; width: 48px; height: 48px; place-items: center; border: 1px solid rgba(168, 217, 224, .23); border-radius: 14px; background: linear-gradient(145deg, rgba(65, 105, 116, .72), rgba(31, 64, 77, .82)); color: #e9fbff; cursor: pointer; transition: transform 160ms ease, border-color 160ms ease, background-color 160ms ease; }
.snake-dpad button:hover { transform: translateY(-1px); border-color: rgba(147, 243, 212, .6); background-color: rgba(62, 124, 119, .86); }
.snake-dpad button:focus-visible, .snake-action:focus-visible { outline: 3px solid rgba(113, 239, 214, .95); outline-offset: 3px; }
.snake-dpad button:nth-of-type(1) { grid-column: 2; grid-row: 1; }
.snake-dpad button:nth-of-type(2) { grid-column: 1; grid-row: 2; }
.snake-dpad button:nth-of-type(3) { grid-column: 2; grid-row: 2; }
.snake-dpad button:nth-of-type(4) { grid-column: 3; grid-row: 2; }
.snake-dpad-spacer { display: block; }
.snake-actions { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
.snake-pause-icon { display: inline-flex; width: 14px; height: 14px; align-items: stretch; justify-content: center; gap: 3px; }
.snake-pause-icon i { width: 4px; border-radius: 2px; background: currentColor; }
.snake-action { display: inline-flex; min-height: 42px; align-items: center; justify-content: center; gap: 8px; padding: 0 12px; border: 1px solid rgba(167, 215, 224, .22); border-radius: 12px; color: #f2fbff; font-size: 12px; font-weight: 650; cursor: pointer; transition: transform 160ms ease, border-color 160ms ease, background-color 160ms ease; }
.snake-action:hover { transform: translateY(-1px); border-color: rgba(147, 243, 212, .58); }
.snake-action--secondary { background: rgba(36, 71, 82, .78); }
.snake-action--primary { background: linear-gradient(145deg, rgba(44, 139, 122, .82), rgba(46, 100, 121, .84)); }

@media (max-width: 760px) {
  .arcade-game--snake { gap: 16px; padding: 14px; border-radius: 18px; }
  .snake-header { flex-direction: column; align-items: stretch; }
  .snake-metrics { justify-content: stretch; }
  .snake-metric { flex: 1 1 80px; }
  .snake-play-area { grid-template-columns: minmax(0, 1fr); }
  .snake-board { width: min(100%, 560px); }
  .snake-controls { grid-template-columns: minmax(0, 1fr) auto; justify-items: stretch; gap: 12px; }
  .snake-status { grid-column: 1 / -1; }
  .snake-dpad { grid-column: 1; grid-row: 2; }
  .snake-actions { grid-column: 2; grid-row: 2; align-content: center; }
}

@media (max-width: 420px) {
  .snake-controls { grid-template-columns: minmax(0, 1fr); justify-items: center; }
  .snake-status, .snake-dpad, .snake-actions { grid-column: 1; }
  .snake-status { grid-row: 1; }
  .snake-dpad { grid-row: 2; }
  .snake-actions { grid-row: 3; }
}

@media (prefers-reduced-motion: reduce) {
  .snake-dpad button, .snake-action { transition: none; }
  .snake-dpad button:hover, .snake-action:hover { transform: none; }
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake {
  --snake-ink: #17352b;
  --snake-muted: #4d6b61;
  --snake-edge: rgba(37, 103, 79, .2);
  border-color: rgba(39, 112, 84, .22);
  background:
    radial-gradient(ellipse at 0 0, rgba(73, 190, 139, .14), transparent 44%),
    radial-gradient(ellipse at 100% 100%, rgba(93, 167, 221, .12), transparent 42%),
    linear-gradient(145deg, rgba(250, 255, 252, .96), rgba(232, 246, 239, .94));
  color: var(--snake-ink);
  box-shadow: 0 20px 52px rgba(27, 89, 65, .13), inset 0 1px 0 rgba(255, 255, 255, .92);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake:focus-visible {
  outline-color: #16724d;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-eyebrow {
  color: #39745b;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-metric {
  border-color: rgba(42, 106, 81, .16);
  background: rgba(255, 255, 255, .76);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .9);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-metric span {
  color: #527165;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-metric strong {
  color: #17352b;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-metric--time strong {
  color: #08734c;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-board {
  border-color: rgba(46, 106, 84, .2);
  background: linear-gradient(145deg, rgba(216, 237, 226, .96), rgba(226, 242, 233, .98));
  box-shadow: inset 0 2px 12px rgba(31, 87, 64, .1), 0 10px 28px rgba(45, 107, 81, .1);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-cell {
  background: rgba(73, 124, 98, .1);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-cell--body {
  background: linear-gradient(145deg, #52c68f, #17875f);
  box-shadow: inset 0 1px 0 rgba(237, 255, 245, .72), 0 2px 7px rgba(15, 105, 69, .2);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-cell--head {
  background: linear-gradient(145deg, #c5ef62, #78bd2b);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .82), 0 0 12px rgba(104, 159, 35, .28);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-cell--food {
  background: radial-gradient(circle at 35% 30%, #ffe6a0, #e85e38 76%);
  box-shadow: 0 0 10px rgba(192, 78, 42, .26);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-status strong {
  color: #76500a;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-dpad button {
  border-color: rgba(42, 106, 81, .22);
  background: linear-gradient(145deg, rgba(255, 255, 255, .92), rgba(218, 238, 226, .96));
  color: #18563c;
  box-shadow: 0 4px 12px rgba(31, 87, 64, .1), inset 0 1px 0 rgba(255, 255, 255, .9);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-dpad button:hover {
  border-color: rgba(22, 114, 77, .48);
  background: linear-gradient(145deg, #fff, #d6f0e1);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-dpad button:focus-visible,
:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-action:focus-visible {
  outline-color: #075f3d;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-action {
  border-color: rgba(42, 106, 81, .22);
  color: #174632;
  box-shadow: 0 4px 12px rgba(31, 87, 64, .1), inset 0 1px 0 rgba(255, 255, 255, .74);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-action--secondary {
  background: rgba(255, 255, 255, .82);
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-action--primary {
  border-color: rgba(18, 103, 70, .3);
  background: linear-gradient(145deg, #217c56, #145b43);
  color: #fff;
}

:global(.arcade-page[data-theme='light']) .arcade-game--snake .snake-action:hover {
  border-color: rgba(13, 88, 58, .52);
}
</style>
