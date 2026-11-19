<template>
  <section
    class="arcade-game arcade-game--2048"
    data-testid="arcade-game-2048"
    tabindex="0"
    aria-label="2048"
    @keydown="handleKeydown"
  >
    <header class="arcade-game__header">
      <div class="arcade-game__identity">
        <span class="arcade-game__eyebrow">MODURELAY ARCADE</span>
        <h2>2048</h2>
      </div>
      <div class="arcade-game__metrics" aria-live="polite">
        <div class="arcade-game__metric">
          <span>{{ t('arcade.game2048.score') }}</span>
          <strong>{{ game.score }}</strong>
        </div>
        <div class="arcade-game__metric arcade-game__metric--best">
          <span>{{ t('arcade.game2048.bestScore') }}</span>
          <strong>{{ Math.max(props.bestScore, game.score) }}</strong>
        </div>
      </div>
      <button class="arcade-game__action" type="button" :aria-label="t('arcade.game2048.newGame')" @click="newGame">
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
        <button class="arcade-game__action" type="button" @click="newGame">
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
import { ref } from 'vue'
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
const startedAt = ref(Date.now())
let touchStart: { x: number; y: number } | null = null
let terminalRecordSent = false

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
  const touch = event.touches[0]
  if (touch) touchStart = { x: touch.clientX, y: touch.clientY }
}

function handleTouchEnd(event: TouchEvent) {
  const start = touchStart
  const touch = event.changedTouches[0]
  touchStart = null
  if (!start || !touch) return

  const dx = touch.clientX - start.x
  const dy = touch.clientY - start.y
  const distance = Math.max(Math.abs(dx), Math.abs(dy))
  if (distance < 24) return
  applyMove(Math.abs(dx) > Math.abs(dy) ? (dx < 0 ? 'left' : 'right') : (dy < 0 ? 'up' : 'down'))
}

function newGame() {
  game.value = create2048Game()
  startedAt.value = Date.now()
  terminalRecordSent = false
}
</script>

<style scoped>
.arcade-game--2048 {
  --game-ink: #f7f8ff;
  --game-muted: #b1bad2;
  --game-border: rgba(215, 226, 255, .16);
  --game-panel: rgba(16, 23, 43, .78);
  --game-panel-raised: rgba(28, 39, 66, .82);
  position: relative;
  display: grid;
  gap: 22px;
  min-width: 0;
  padding: clamp(16px, 3vw, 28px);
  overflow: hidden;
  border: 1px solid var(--game-border);
  border-radius: 24px;
  background:
    radial-gradient(ellipse at 10% 0%, rgba(68, 169, 255, .15), transparent 45%),
    radial-gradient(ellipse at 100% 100%, rgba(129, 93, 255, .12), transparent 42%),
    linear-gradient(145deg, rgba(12, 18, 35, .96), rgba(20, 28, 50, .9));
  color: var(--game-ink);
  box-shadow: 0 24px 64px rgba(4, 9, 23, .3), inset 0 1px 0 rgba(255, 255, 255, .12);
  outline: none;
}

@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .arcade-game--2048 { -webkit-backdrop-filter: blur(18px); backdrop-filter: blur(18px); }
}

.arcade-game--2048:focus-visible { outline: 3px solid rgba(108, 220, 255, .9); outline-offset: 4px; }
.arcade-game__header { display: flex; align-items: center; gap: 14px; }
.arcade-game__identity { min-width: 0; margin-right: auto; }
.arcade-game__eyebrow { color: #8fa0c4; font-size: 10px; font-weight: 700; letter-spacing: .14em; }
.arcade-game__identity h2 { margin: 4px 0 0; font-size: clamp(24px, 4vw, 34px); line-height: 1; font-weight: 800; }
.arcade-game__metrics { display: flex; gap: 8px; }
.arcade-game__metric { display: grid; min-width: 86px; gap: 3px; padding: 8px 12px; border: 1px solid var(--game-border); border-radius: 12px; background: var(--game-panel); text-align: center; }
.arcade-game__metric span { color: var(--game-muted); font-size: 11px; }
.arcade-game__metric strong { color: #f8fbff; font-size: 18px; font-variant-numeric: tabular-nums; }
.arcade-game__metric--best strong { color: #a6f0d0; }
.arcade-game__action { display: inline-flex; min-height: 42px; align-items: center; justify-content: center; gap: 8px; padding: 0 14px; border: 1px solid rgba(149, 217, 255, .28); border-radius: 12px; background: linear-gradient(145deg, rgba(51, 101, 153, .68), rgba(49, 66, 117, .7)); color: #f4f8ff; font-size: 13px; font-weight: 650; cursor: pointer; transition: background-color 160ms ease, border-color 160ms ease, transform 160ms ease; }
.arcade-game__action:hover { transform: translateY(-1px); border-color: rgba(163, 230, 255, .56); background-color: rgba(70, 121, 173, .88); }
.arcade-game__action:focus-visible { outline: 3px solid #79deff; outline-offset: 3px; }
.game2048-stage { position: relative; display: grid; width: min(100%, 540px); justify-self: center; }
.game2048-board { display: grid; width: 100%; aspect-ratio: 1; grid-template-columns: repeat(4, minmax(0, 1fr)); grid-template-rows: repeat(4, minmax(0, 1fr)); gap: clamp(7px, 1.6vw, 12px); padding: clamp(8px, 1.8vw, 14px); border: 1px solid rgba(216, 229, 255, .18); border-radius: 20px; background: linear-gradient(145deg, rgba(8, 13, 28, .76), rgba(29, 39, 66, .75)); box-shadow: inset 0 2px 12px rgba(0, 0, 0, .24); touch-action: none; }
.game2048-cell { display: grid; min-width: 0; min-height: 0; place-items: center; border: 1px solid rgba(220, 230, 255, .08); border-radius: clamp(8px, 1.8vw, 14px); background: rgba(150, 169, 210, .1); color: #10202a; font-size: clamp(20px, 5.4vw, 40px); font-weight: 800; font-variant-numeric: tabular-nums; text-shadow: 0 1px 0 rgba(255, 255, 255, .3); transition: background-color 140ms ease, color 140ms ease, transform 140ms ease; }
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
.game2048-cell--1024 { background: linear-gradient(145deg, #b6e3ff, #62a8e8); color: #0e2037; font-size: clamp(17px, 4.2vw, 33px); }
.game2048-cell--2048 { background: linear-gradient(145deg, #fff2a6, #ffbf48); color: #34230c; box-shadow: 0 0 22px rgba(255, 205, 87, .34); font-size: clamp(16px, 4vw, 30px); }
.game2048-cell:not(.game2048-cell--empty) { box-shadow: inset 0 1px 0 rgba(255,255,255,.66), 0 4px 12px rgba(4, 11, 26, .16); }
.game2048-result { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; border: 1px solid rgba(220, 232, 255, .22); border-radius: 20px; background: rgba(9, 16, 32, .8); color: #f8fbff; text-align: center; -webkit-backdrop-filter: blur(16px); backdrop-filter: blur(16px); }
.game2048-result strong { font-size: clamp(24px, 5vw, 36px); }
.game2048-result > span { color: var(--game-muted); font-size: 14px; }
.game2048-live-status { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; clip-path: inset(50%); }
.game2048-instructions { margin: -10px 0 0; color: var(--game-muted); font-size: 12px; text-align: center; }

@media (max-width: 600px) {
  .arcade-game--2048 { gap: 16px; padding: 14px; border-radius: 18px; }
  .arcade-game__header { flex-wrap: wrap; }
  .arcade-game__identity { flex: 1 1 calc(50% - 8px); }
  .arcade-game__metrics { order: 3; flex: 1 1 100%; }
  .arcade-game__metric { flex: 1; }
  .arcade-game__action { min-height: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .arcade-game__action, .game2048-cell { transition: none; }
  .arcade-game__action:hover { transform: none; }
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 {
  --game-ink: #17352b;
  --game-muted: #4d6b61;
  --game-border: rgba(37, 103, 79, .2);
  --game-panel: rgba(255, 255, 255, .78);
  border-color: rgba(39, 112, 84, .22);
  background:
    radial-gradient(ellipse at 10% 0%, rgba(73, 190, 139, .14), transparent 45%),
    radial-gradient(ellipse at 100% 100%, rgba(93, 167, 221, .12), transparent 42%),
    linear-gradient(145deg, rgba(250, 255, 252, .96), rgba(232, 246, 239, .94));
  color: var(--game-ink);
  box-shadow: 0 20px 52px rgba(27, 89, 65, .13), inset 0 1px 0 rgba(255, 255, 255, .92);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048:focus-visible {
  outline-color: #16724d;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__eyebrow {
  color: #39745b;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__metric {
  border-color: rgba(42, 106, 81, .16);
  background: rgba(255, 255, 255, .76);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .9);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__metric span {
  color: #527165;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__metric strong {
  color: #17352b;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__metric--best strong {
  color: #08734c;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__action {
  border-color: rgba(18, 103, 70, .3);
  background: linear-gradient(145deg, #217c56, #145b43);
  color: #fff;
  box-shadow: 0 5px 14px rgba(26, 112, 76, .18), inset 0 1px 0 rgba(255, 255, 255, .24);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__action:hover {
  border-color: rgba(13, 88, 58, .55);
  background: linear-gradient(145deg, #268a60, #17664b);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .arcade-game__action:focus-visible {
  outline-color: #075f3d;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-board {
  border-color: rgba(46, 106, 84, .18);
  background: linear-gradient(145deg, rgba(213, 234, 223, .94), rgba(226, 241, 233, .96));
  box-shadow: inset 0 2px 12px rgba(31, 87, 64, .1), 0 10px 28px rgba(45, 107, 81, .1);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-cell {
  border-color: rgba(53, 104, 82, .12);
  color: #172b23;
  text-shadow: none;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-cell--empty {
  background: rgba(255, 255, 255, .46);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-cell:not(.game2048-cell--empty) {
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .74), 0 3px 9px rgba(31, 66, 49, .14);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-cell--512,
:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-cell--1024 {
  color: #102a38;
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-result {
  border-color: rgba(45, 111, 82, .24);
  background: rgba(247, 253, 249, .92);
  color: #17352b;
  box-shadow: 0 12px 32px rgba(25, 73, 53, .14), inset 0 1px 0 rgba(255, 255, 255, .92);
}

:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-result > span,
:global(.arcade-page[data-theme='light']) .arcade-game--2048 .game2048-instructions {
  color: #4d6b61;
}
</style>
