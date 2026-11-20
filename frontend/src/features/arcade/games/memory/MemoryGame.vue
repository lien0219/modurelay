<template>
  <section
    ref="gameRoot"
    class="arcade-game arcade-memory"
    data-testid="arcade-game-memory"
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
const gameRoot = ref<HTMLElement | null>(null)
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

onMounted(() => {
  gameRoot.value?.focus({ preventScroll: true })
  document.addEventListener('visibilitychange', syncClockVisibility)
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', syncClockVisibility)
  if (mismatchTimeout !== null) clearTimeout(mismatchTimeout)
  clearClock()
})
</script>

<style scoped src="../game-panel.css"></style>

<style scoped>
.memory-card:focus-visible {
  outline: 2px solid var(--arcade-focus, var(--color-primary));
  outline-offset: 3px;
}

.memory-result {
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

.memory-result span { color: var(--arcade-success, var(--color-success)); }

.memory-board {
  display: grid;
  width: min(100%, 496px);
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: clamp(8px, 2vw, 14px);
  justify-self: center;
  padding: clamp(8px, 2vw, 14px);
  border-radius: 12px;
  background: var(--arcade-board, var(--color-surface-soft));
}

.memory-card {
  position: relative;
  display: grid;
  min-width: 0;
  aspect-ratio: 1;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--arcade-card-border, var(--color-border));
  border-radius: 12px;
  background: var(--arcade-panel, var(--color-surface));
  color: var(--arcade-text, var(--color-text-primary));
  font: inherit;
  font-size: clamp(24px, 7vw, 48px);
  cursor: pointer;
  transition: background-color 180ms ease, border-color 180ms ease;
}

.memory-card:hover:not(:disabled) {
  border-color: var(--arcade-accent-border, var(--color-primary-border));
  background: var(--arcade-panel-soft, var(--color-surface-soft));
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
  color: var(--arcade-accent, var(--color-primary));
  font-size: clamp(19px, 5vw, 32px);
}

.memory-card-front {
  transform: rotateY(180deg);
  opacity: 0;
  color: var(--arcade-memory-symbol, var(--color-primary));
}

.memory-card.is-open .memory-card-back,
.memory-card.is-matched .memory-card-back { transform: rotateY(180deg); opacity: 0; }
.memory-card.is-open .memory-card-front,
.memory-card.is-matched .memory-card-front { transform: rotateY(0); opacity: 1; }
.memory-card.is-open { border-color: var(--arcade-accent-border, var(--color-primary-border)); background: var(--arcade-accent-soft, var(--color-primary-soft)); }
.memory-card.is-matched { border-color: var(--arcade-success-border, var(--color-success-border)); background: var(--arcade-success-soft, var(--color-success-soft)); }


@media (max-width: 680px) {
  .memory-card { border-radius: 9px; }
}

@media (prefers-reduced-motion: reduce) {
  .memory-card,
  .memory-card-face { transition: none; }
}
</style>
