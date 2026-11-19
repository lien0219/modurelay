<template>
  <section class="arcade-game arcade-memory" data-testid="arcade-game-memory">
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
          <span>{{ t('arcade.memory.moves') }}</span>
          <strong data-testid="arcade-memory-moves">{{ game.moves }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.memory.matched') }}</span>
          <strong>{{ matchedPairs }}/{{ PAIR_SYMBOLS.length }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.memory.elapsed') }}</span>
          <strong data-testid="arcade-game-timer">{{ formatDuration(elapsedMs) }}</strong>
        </div>
        <div v-if="props.bestTimeMs != null" class="arcade-game-stat">
          <span>{{ t('arcade.bestTime') }}</span>
          <strong>{{ formatDuration(props.bestTimeMs) }}</strong>
        </div>
        <div v-if="props.bestMoves != null" class="arcade-game-stat">
          <span>{{ t('arcade.bestMoves') }}</span>
          <strong>{{ props.bestMoves }}</strong>
        </div>
      </div>

      <button class="arcade-game-action" data-testid="memory-new-game" type="button" @click="resetGame">
        <Icon name="refresh" size="sm" aria-hidden="true" />
        {{ t('arcade.newGame') }}
      </button>
    </div>

    <p v-if="game.status === 'won'" class="memory-result" role="status" aria-live="polite">
      <span aria-hidden="true">✦</span>
      {{ t('arcade.youWin') }}
    </p>

    <div class="memory-board" role="group" :aria-label="t('arcade.memory.boardLabel')">
      <button
        v-for="(card, index) in game.cards"
        :key="card.id"
        :data-testid="`memory-card-${card.id}`"
        class="memory-card"
        :class="{ 'is-open': card.revealed || card.matched, 'is-matched': card.matched }"
        type="button"
        :disabled="card.matched || game.status === 'won'"
        :aria-pressed="card.revealed || card.matched"
        :aria-label="cardLabel(card, index)"
        @click="flipCard(card.id)"
      >
        <span class="memory-card-face memory-card-back" aria-hidden="true">✦</span>
        <span class="memory-card-face memory-card-front" aria-hidden="true">{{ card.pair }}</span>
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  createMemoryGame,
  flipMemoryCard,
  resolveMemoryMismatch,
  type MemoryCard,
  type MemoryState
} from './engine'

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

const PAIR_SYMBOLS = ['✦', '◈', '△', '○', '□', '⬡', '♡', '☾']
const game = ref<MemoryState>(createMemoryGame(PAIR_SYMBOLS))
const hasStarted = ref(false)
const elapsedMs = ref(0)
const recordSubmitted = ref(false)
const matchedPairs = computed(() => game.value.cards.filter(card => card.matched).length / 2)
const currentScore = computed(() => game.value.status === 'won' ? scoreForWin() : 0)
let mismatchTimeout: ReturnType<typeof setTimeout> | null = null
let accumulatedMs = 0
let segmentStartedAt: number | null = null
let clockInterval: ReturnType<typeof setInterval> | null = null

function formatDuration(value: number) {
  const totalSeconds = Math.max(0, Math.floor(value / 1000))
  return `${Math.floor(totalSeconds / 60)}:${String(totalSeconds % 60).padStart(2, '0')}`
}

function scoreForWin() {
  return Math.max(0, 10000 - game.value.moves * 250 - Math.floor(elapsedMs.value / 1000))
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
  if (mismatchTimeout !== null) clearTimeout(mismatchTimeout)
  mismatchTimeout = null
  resetClock()
  recordSubmitted.value = false
  game.value = createMemoryGame(PAIR_SYMBOLS)
}

function cardLabel(card: MemoryCard, index: number) {
  const state = card.matched
    ? t('arcade.memory.matched')
    : card.revealed ? card.pair : t('arcade.memory.hidden')
  return t('arcade.memory.cardLabel', { number: index + 1, state, pair: card.revealed ? card.pair : '' })
}

function flipCard(id: number) {
  const previous = game.value
  const next = flipMemoryCard(previous, id)
  if (next === previous) return

  startClock()
  game.value = next
  const openCards = next.cards.filter(card => card.revealed && !card.matched)
  if (openCards.length === 2) {
    if (mismatchTimeout !== null) clearTimeout(mismatchTimeout)
    mismatchTimeout = setTimeout(() => {
      game.value = resolveMemoryMismatch(game.value)
      mismatchTimeout = null
    }, 850)
  }

  if (next.status === 'won') {
    finishClock()
    if (!recordSubmitted.value) {
      recordSubmitted.value = true
      emit('record', {
        score: scoreForWin(),
        durationMs: elapsedMs.value,
        moves: next.moves
      })
    }
  }
}

onMounted(() => document.addEventListener('visibilitychange', syncClockVisibility))
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', syncClockVisibility)
  if (mismatchTimeout !== null) clearTimeout(mismatchTimeout)
  clearClock()
})
</script>

<style scoped>
.arcade-memory {
  display: grid;
  gap: 18px;
  min-width: 0;
  color: var(--arcade-text, #edf4ff);
}

.arcade-game-toolbar {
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

.arcade-game-action {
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

.arcade-game-action:hover {
  border-color: var(--arcade-accent-border, rgba(104, 226, 205, 0.65));
  background: var(--arcade-glass-strong, rgba(36, 57, 82, 0.84));
}

.arcade-game-action:focus-visible,
.memory-card:focus-visible {
  outline: 3px solid var(--arcade-focus, #67e8d1);
  outline-offset: 3px;
}

.memory-result {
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

.memory-result span { color: var(--arcade-accent, #82efdc); }

.memory-board {
  display: grid;
  width: min(100%, 620px);
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: clamp(8px, 2vw, 14px);
  margin-inline: auto;
  padding: clamp(10px, 2vw, 18px);
  border: 1px solid var(--arcade-border, rgba(222, 235, 255, 0.16));
  border-radius: 22px;
  background: var(--arcade-board, rgba(9, 16, 30, 0.58));
}

.memory-card {
  position: relative;
  display: grid;
  min-width: 0;
  aspect-ratio: 1;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--arcade-card-border, rgba(219, 230, 255, 0.2));
  border-radius: clamp(12px, 2vw, 19px);
  background: var(--arcade-glass, rgba(34, 47, 70, 0.68));
  color: var(--arcade-text, #edf4ff);
  font: inherit;
  font-size: clamp(24px, 7vw, 48px);
  cursor: pointer;
  transition: transform 220ms ease, background-color 180ms ease, border-color 180ms ease, box-shadow 180ms ease;
}

.memory-card:hover:not(:disabled) {
  transform: translateY(-2px);
  border-color: var(--arcade-accent-border, rgba(104, 226, 205, 0.65));
  box-shadow: 0 10px 25px rgba(3, 8, 20, 0.24);
}

.memory-card:disabled { cursor: default; }

.memory-card-face {
  position: absolute;
  display: grid;
  inset: 0;
  place-items: center;
  backface-visibility: hidden;
  transition: transform 220ms ease, opacity 160ms ease;
}

.memory-card-back {
  color: var(--arcade-accent, #82efdc);
  font-size: clamp(19px, 5vw, 32px);
}

.memory-card-front {
  transform: rotateY(180deg);
  opacity: 0;
  color: var(--arcade-memory-symbol, #d8c5ff);
}

.memory-card.is-open .memory-card-back,
.memory-card.is-matched .memory-card-back { transform: rotateY(180deg); opacity: 0; }
.memory-card.is-open .memory-card-front,
.memory-card.is-matched .memory-card-front { transform: rotateY(0); opacity: 1; }
.memory-card.is-matched { border-color: var(--arcade-accent-border, rgba(104, 226, 205, 0.65)); background: var(--arcade-accent-soft, rgba(70, 205, 183, 0.18)); }

@supports (backdrop-filter: blur(1px)) {
  .arcade-game-stat,
  .arcade-game-action,
  .memory-card { -webkit-backdrop-filter: blur(14px); backdrop-filter: blur(14px); }
}

@media (max-width: 620px) {
  .arcade-game-toolbar { align-items: flex-start; flex-direction: column; }
  .arcade-game-stats { width: 100%; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .arcade-game-stat { min-width: 0; }
  .arcade-game-action { align-self: flex-end; min-height: 44px; }
  .memory-board { gap: 7px; padding: 8px; border-radius: 16px; }
  .memory-card { border-radius: 11px; }
}

@media (prefers-reduced-motion: reduce) {
  .arcade-game-action,
  .memory-card,
  .memory-card-face { transition: none; }
  .memory-card:hover:not(:disabled) { transform: none; }
}
</style>
