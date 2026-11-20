<template>
  <section
    ref="gameRoot"
    class="arcade-game arcade-game--2048"
    data-testid="arcade-game-2048"
    tabindex="0"
    aria-label="2048"
    @keydown="handleKeydown"
  >
    <header class="arcade-game-toolbar">
      <div class="arcade-game-stats" aria-live="polite">
        <div class="arcade-game-stat">
          <span>{{ t('arcade.game2048.score') }}</span>
          <strong>{{ game.score }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.game2048.bestScore') }}</span>
          <strong>{{ Math.max(props.bestScore, game.score) }}</strong>
        </div>
      </div>
      <button class="arcade-game-action" type="button" :aria-label="t('arcade.game2048.newGame')" @click="newGame">
        <Icon name="refresh" size="sm" aria-hidden="true" />
        <span>{{ t('arcade.game2048.newGame') }}</span>
      </button>
    </header>

    <div class="game2048-stage">
      <div
        class="game2048-board"
        role="group"
        :aria-label="t('arcade.game2048.board')"
        @touchstart.passive="handleTouchStart"
        @touchend.passive="handleTouchEnd"
        @touchcancel.passive="handleTouchCancel"
      >
        <div
          v-for="(value, index) in game.board"
          :key="index"
          class="game2048-cell"
          :class="value ? `game2048-cell--${value}` : 'game2048-cell--empty'"
          :role="value ? 'img' : undefined"
          :aria-label="value ? t('arcade.game2048.tileLabel', { value }) : undefined"
          :aria-hidden="value ? undefined : 'true'"
        >
          <span v-if="value">{{ value }}</span>
        </div>
      </div>
      <div v-if="game.status !== 'playing'" class="game2048-result" role="status" aria-live="assertive">
        <strong>{{ t(game.status === 'won' ? 'arcade.game2048.youWin' : 'arcade.game2048.gameOver') }}</strong>
        <span>{{ t('arcade.game2048.score') }} · {{ game.score }}</span>
        <button class="arcade-game-action" type="button" @click="newGame">
          <Icon name="refresh" size="sm" aria-hidden="true" />
          <span>{{ t('arcade.game2048.newGame') }}</span>
        </button>
      </div>
    </div>

    <p v-if="game.status === 'playing'" class="game2048-live-status" role="status" aria-live="polite">
      {{ t('arcade.game2048.score') }}: {{ game.score }}
    </p>
    <p v-if="game.status === 'playing'" class="game2048-instructions">{{ t('arcade.game2048.touchInstructions') }}</p>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { create2048Game, move2048, type Direction2048, type Game2048State } from './engine'

type RecordUpdate = { score?: number; durationMs?: number; moves?: number }

const props = defineProps<{
  bestScore: number
  bestTimeMs?: number | null
  bestMoves?: number | null
}>()
const emit = defineEmits<{ record: [payload: RecordUpdate] }>()
const { t } = useI18n()

const game = ref<Game2048State>(create2048Game())
const gameRoot = ref<HTMLElement | null>(null)
const startedAt = ref(Date.now())
let touchStart: { id: number; x: number; y: number } | null = null
let terminalRecordSent = false

function focusGame() {
  gameRoot.value?.focus({ preventScroll: true })
}

onMounted(() => {
  focusGame()
})

function applyMove(direction: Direction2048) {
  const previous = game.value
  const next = move2048(previous, direction)
  if (next === previous) return

  game.value = next
  if (next.status !== 'playing' && !terminalRecordSent) {
    terminalRecordSent = true
    emit('record', { score: next.score, durationMs: Math.max(0, Date.now() - startedAt.value) })
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.isComposing) return
  const key = event.key.toLowerCase()
  const directions: Record<string, Direction2048> = {
    arrowup: 'up', w: 'up',
    arrowdown: 'down', s: 'down',
    arrowleft: 'left', a: 'left',
    arrowright: 'right', d: 'right'
  }
  const direction = directions[key]
  if (!direction) return
  event.preventDefault()
  applyMove(direction)
}

function handleTouchStart(event: TouchEvent) {
  if (event.touches.length !== 1) {
    touchStart = null
    return
  }
  const touch = event.touches[0]
  if (touch) touchStart = { id: touch.identifier, x: touch.clientX, y: touch.clientY }
}

function handleTouchEnd(event: TouchEvent) {
  const start = touchStart
  touchStart = null
  if (!start || event.touches.length !== 0 || event.changedTouches.length !== 1) return
  const touch = Array.from(event.changedTouches).find(({ identifier }) => identifier === start.id)
  if (!touch) return

  const dx = touch.clientX - start.x
  const dy = touch.clientY - start.y
  const horizontal = Math.abs(dx)
  const vertical = Math.abs(dy)
  const dominant = Math.max(horizontal, vertical)
  const threshold = Math.max(24, Math.min(44, (gameRoot.value?.clientWidth ?? 320) * 0.1))
  if (dominant < threshold || Math.min(horizontal, vertical) / dominant > 0.65) return
  applyMove(horizontal > vertical ? (dx < 0 ? 'left' : 'right') : (dy < 0 ? 'up' : 'down'))
}

function handleTouchCancel() {
  touchStart = null
}

function newGame() {
  game.value = create2048Game()
  startedAt.value = Date.now()
  terminalRecordSent = false
  focusGame()
}
</script>

<style scoped src="../game-panel.css"></style>

<style scoped>
.arcade-game--2048 {
  position: relative;
}

.game2048-stage { position: relative; display: grid; width: min(100%, 496px); justify-self: center; }
.game2048-board { display: grid; width: 100%; aspect-ratio: 1; grid-template-columns: repeat(4, minmax(0, 1fr)); grid-template-rows: repeat(4, minmax(0, 1fr)); gap: clamp(8px, 2vw, 12px); padding: clamp(8px, 2vw, 14px); border-radius: 12px; background: var(--arcade-board, var(--color-surface-soft)); touch-action: none; }
.game2048-cell { display: grid; min-width: 0; min-height: 0; place-items: center; border: 1px solid var(--arcade-cell-border, var(--color-border)); border-radius: 10px; background: var(--arcade-cell, var(--color-surface)); color: #10202a; font-size: clamp(22px, 6vw, 32px); font-weight: 750; font-variant-numeric: tabular-nums; transition: background-color 140ms ease, color 140ms ease; }
.game2048-cell span { line-height: 1; }
.game2048-cell--2 { background: linear-gradient(145deg, #c8edff, #85d2ff); }
.game2048-cell--4 { background: linear-gradient(145deg, #a9edee, #5acbd4); }
.game2048-cell--8 { background: linear-gradient(145deg, #b5f4d0, #69d9a4); }
.game2048-cell--16 { background: linear-gradient(145deg, #e4f49d, #a9d85c); }
.game2048-cell--32 { background: linear-gradient(145deg, #ffe49b, #ffc04c); }
.game2048-cell--64 { background: linear-gradient(145deg, #ffc5a8, #ff8d6a); }
.game2048-cell--128 { background: linear-gradient(145deg, #f9b5c8, #e77aa7); }
.game2048-cell--256 { background: linear-gradient(145deg, #d5c1ff, #a98bf4); }
.game2048-cell--512 { background: linear-gradient(145deg, #b9c7ff, #758df0); color: #101833; }
.game2048-cell--1024 { background: linear-gradient(145deg, #b6e3ff, #62a8e8); color: #0e2037; font-size: clamp(15px, 4.5vw, 24px); }
.game2048-cell--2048 { background: linear-gradient(145deg, #fff2a6, #ffbf48); color: #34230c; font-size: clamp(15px, 4.5vw, 24px); }
.game2048-cell:not(.game2048-cell--empty) { box-shadow: inset 0 1px 0 rgba(255,255,255,.66), 0 2px 6px rgba(4, 11, 26, .14); }
.game2048-result { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; border: 1px solid var(--arcade-border, var(--color-border)); border-radius: 12px; background: var(--arcade-panel, var(--color-surface)); text-align: center; }
.game2048-result strong { font-size: 28px; }
.game2048-result > span { color: var(--arcade-muted, var(--color-text-secondary)); font-size: 14px; }
.game2048-live-status { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; clip-path: inset(50%); }
.game2048-instructions { margin: 0; color: var(--arcade-muted, var(--color-text-secondary)); font-size: 12px; text-align: center; }

@media (max-width: 680px) {
  .arcade-game--2048 .arcade-game-stats { flex: 1 1 152px; grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (prefers-reduced-motion: reduce) {
  .game2048-cell { transition: none; }
}

</style>
