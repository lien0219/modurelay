<template>
  <section
    ref="gameRoot"
    class="arcade-game arcade-game--gold-miner"
    data-testid="arcade-game-goldMiner"
    tabindex="0"
    :aria-label="t('arcade.goldMiner.boardLabel')"
    :aria-description="t('arcade.goldMiner.boardDescription')"
    @keydown="handleKeydown"
  >
    <header class="arcade-game-toolbar">
      <div class="arcade-game-stats">
        <div class="arcade-game-stat">
          <span>{{ t('arcade.goldMiner.score') }}</span>
          <strong>{{ formatNumber(game.score) }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.goldMiner.bestScore') }}</span>
          <strong>{{ formatNumber(Math.max(props.bestScore, game.score)) }}</strong>
        </div>
        <div class="arcade-game-stat" data-testid="gold-miner-level">
          <span>{{ t('arcade.goldMiner.level') }}</span>
          <strong>{{ game.level }} / {{ GOLD_MINER_LEVEL_COUNT }}</strong>
        </div>
        <div class="arcade-game-stat">
          <span>{{ t('arcade.goldMiner.target', { score: formatNumber(game.targetScore) }) }}</span>
          <strong>{{ formatNumber(game.levelScore) }} / {{ formatNumber(game.targetScore) }}</strong>
        </div>
      </div>
      <button class="arcade-game-action" type="button" :aria-label="t('arcade.goldMiner.newGame')" @click="resetGame">
        <Icon name="refresh" size="sm" aria-hidden="true" />
        <span>{{ t('arcade.goldMiner.newGame') }}</span>
      </button>
    </header>

    <div class="gold-miner-stage">
      <canvas
        ref="canvas"
        class="gold-miner-canvas"
        data-testid="gold-miner-canvas"
        role="img"
        :aria-label="t('arcade.goldMiner.boardLabel')"
      ></canvas>
      <div v-if="game.status === 'level-won' || game.status === 'won' || game.status === 'over'" class="gold-miner-overlay" role="status" aria-live="assertive">
        <strong>{{ t(statusMessageKey) }}</strong>
        <span>{{ t('arcade.goldMiner.scoreSummary', { score: formatNumber(game.score) }) }}</span>
        <button
          v-if="game.status === 'level-won'"
          class="arcade-game-action"
          data-testid="gold-miner-next-level"
          type="button"
          @click="continueLevel"
        >{{ t('arcade.goldMiner.nextLevel') }}</button>
        <button
          v-else
          class="arcade-game-action"
          :data-testid="game.status === 'over' ? 'gold-miner-retry' : 'gold-miner-play-again'"
          type="button"
          @click="game.status === 'over' ? retryLevel() : resetGame()"
        >{{ t(game.status === 'over' ? 'arcade.goldMiner.retry' : 'arcade.goldMiner.newGame') }}</button>
      </div>
    </div>

    <div class="gold-miner-turn-info">
      <strong data-testid="gold-miner-turns">{{ t('arcade.goldMiner.turns', { count: game.turnsRemaining }) }}</strong>
      <span data-testid="gold-miner-angle">{{ t('arcade.goldMiner.swingAngle', { angle: displayedAngle }) }}</span>
    </div>

    <div class="gold-miner-controls">
      <p>{{ t(game.phase === 'swinging' ? 'arcade.goldMiner.instructions' : game.phase === 'extending' ? 'arcade.goldMiner.lowering' : 'arcade.goldMiner.returning') }}</p>
      <div class="gold-miner-actions">
        <button
          class="arcade-game-action gold-miner-launch"
          data-testid="gold-miner-launch"
          type="button"
          :disabled="!canLaunch"
          @click="dropClaw"
        >{{ t('arcade.goldMiner.drop') }}</button>
      </div>
    </div>
    <p class="gold-miner-live-status" role="status" aria-live="polite">{{ gameAnnouncement }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  advanceGoldMiner,
  createGoldMinerGame,
  getGoldMinerClawTip,
  GOLD_MINER_HEIGHT,
  GOLD_MINER_LEVEL_COUNT,
  GOLD_MINER_WIDTH,
  launchGoldMinerClaw,
  nextGoldMinerLevel,
  retryGoldMinerLevel,
  type GoldMinerItem,
  type GoldMinerKind,
  type GoldMinerState
} from './engine'

type RecordUpdate = { score?: number; durationMs?: number; moves?: number }
const MAX_SIMULATION_STEP_MS = 250
const HOOK_IDLE_LENGTH = 46
const HOOK_ANCHOR = { x: GOLD_MINER_WIDTH / 2, y: 30 }

const props = defineProps<{
  bestScore: number
  bestTimeMs?: number | null
  bestMoves?: number | null
}>()
const emit = defineEmits<{ record: [payload: RecordUpdate] }>()
const { t, locale } = useI18n()

const game = ref<GoldMinerState>(createGoldMinerGame())
const canvas = ref<HTMLCanvasElement | null>(null)
const gameRoot = ref<HTMLElement | null>(null)
const gameAnnouncement = ref('')
const prefersReducedMotion = ref(false)
const canLaunch = computed(() => (game.value.status === 'ready' || game.value.status === 'playing') && game.value.phase === 'swinging' && game.value.turnsRemaining > 0)
const displayedAngle = computed(() => Math.round(game.value.angle * 180 / Math.PI))
const statusMessageKey = computed(() => game.value.status === 'level-won'
  ? 'arcade.goldMiner.levelWon'
  : game.value.status === 'won' ? 'arcade.goldMiner.won' : 'arcade.goldMiner.over')
let frameId = 0
let lastFrameTime = 0
let accumulatedMs = 0
let resizeObserver: ResizeObserver | null = null
let motionQuery: MediaQueryList | null = null
let reducedMotionTimer = 0

function formatNumber(value: number): string {
  return new Intl.NumberFormat(locale.value).format(value)
}

function itemNameKey(kind: GoldMinerKind): string {
  return `arcade.goldMiner.item${kind[0]!.toUpperCase()}${kind.slice(1)}`
}

function drawItem(context: CanvasRenderingContext2D, item: GoldMinerItem) {
  context.save()
  context.translate(item.x, item.y)
  context.beginPath()

  if (item.kind === 'diamond') {
    context.moveTo(0, -item.radius)
    context.lineTo(item.radius * 0.85, -item.radius * 0.18)
    context.lineTo(item.radius * 0.55, item.radius * 0.72)
    context.lineTo(-item.radius * 0.55, item.radius * 0.72)
    context.lineTo(-item.radius * 0.85, -item.radius * 0.18)
    context.closePath()
    context.fillStyle = '#67d8ca'
    context.strokeStyle = '#d0fff4'
  } else if (item.kind === 'rock') {
    context.moveTo(-item.radius * 0.78, item.radius * 0.45)
    context.lineTo(-item.radius, -item.radius * 0.16)
    context.lineTo(-item.radius * 0.5, -item.radius * 0.86)
    context.lineTo(item.radius * 0.2, -item.radius)
    context.lineTo(item.radius * 0.84, -item.radius * 0.52)
    context.lineTo(item.radius, item.radius * 0.24)
    context.lineTo(item.radius * 0.46, item.radius * 0.78)
    context.closePath()
    context.fillStyle = '#7c8981'
    context.strokeStyle = '#c0c8c0'
  } else {
    context.ellipse(0, 0, item.radius, item.radius * 0.76, -0.2, 0, Math.PI * 2)
    context.fillStyle = '#d89b40'
    context.strokeStyle = '#ffe0a0'
  }

  context.fill()
  context.lineWidth = 2
  context.stroke()
  context.fillStyle = item.kind === 'gold' ? '#ffe8b6' : 'rgba(255,255,255,.7)'
  context.beginPath()
  context.arc(-item.radius * 0.24, -item.radius * 0.22, Math.max(2, item.radius * 0.12), 0, Math.PI * 2)
  context.fill()
  context.restore()
}

function drawGame() {
  const element = canvas.value
  const context = element?.getContext('2d')
  if (!element || !context) return

  const pixelRatio = Math.min(window.devicePixelRatio || 1, 2)
  if (element.width !== Math.round(GOLD_MINER_WIDTH * pixelRatio) || element.height !== Math.round(GOLD_MINER_HEIGHT * pixelRatio)) {
    element.width = Math.round(GOLD_MINER_WIDTH * pixelRatio)
    element.height = Math.round(GOLD_MINER_HEIGHT * pixelRatio)
  }
  context.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0)
  context.clearRect(0, 0, GOLD_MINER_WIDTH, GOLD_MINER_HEIGHT)

  const sky = context.createLinearGradient(0, 0, 0, GOLD_MINER_HEIGHT)
  sky.addColorStop(0, '#241b15')
  sky.addColorStop(0.55, '#493521')
  sky.addColorStop(1, '#201a15')
  context.fillStyle = sky
  context.fillRect(0, 0, GOLD_MINER_WIDTH, GOLD_MINER_HEIGHT)

  context.fillStyle = 'rgba(241, 199, 117, .16)'
  for (let index = 0; index < 30; index += 1) {
    const x = (index * 137 + 43) % GOLD_MINER_WIDTH
    const y = 40 + (index * 71) % 150
    context.beginPath()
    context.arc(x, y, index % 3 === 0 ? 2 : 1, 0, Math.PI * 2)
    context.fill()
  }

  context.fillStyle = '#493722'
  context.beginPath()
  context.moveTo(0, 155)
  context.quadraticCurveTo(150, 184, 315, 153)
  context.quadraticCurveTo(565, 119, GOLD_MINER_WIDTH, 166)
  context.lineTo(GOLD_MINER_WIDTH, GOLD_MINER_HEIGHT)
  context.lineTo(0, GOLD_MINER_HEIGHT)
  context.closePath()
  context.fill()

  context.fillStyle = '#34271c'
  context.beginPath()
  context.moveTo(0, 268)
  context.quadraticCurveTo(205, 235, 395, 279)
  context.quadraticCurveTo(610, 320, GOLD_MINER_WIDTH, 260)
  context.lineTo(GOLD_MINER_WIDTH, GOLD_MINER_HEIGHT)
  context.lineTo(0, GOLD_MINER_HEIGHT)
  context.closePath()
  context.fill()

  context.fillStyle = '#573b24'
  context.fillRect(0, 0, GOLD_MINER_WIDTH, 30)
  context.fillStyle = '#a57941'
  context.fillRect(0, 0, GOLD_MINER_WIDTH, 4)
  context.fillStyle = '#76512e'
  context.fillRect(0, 26, GOLD_MINER_WIDTH, 4)
  for (let x = 24; x < GOLD_MINER_WIDTH; x += 96) {
    context.fillStyle = '#d0a35b'
    context.beginPath()
    context.arc(x, 15, 2, 0, Math.PI * 2)
    context.fill()
  }

  context.fillStyle = '#38271b'
  context.fillRect(374, 4, 52, 26)
  context.fillStyle = '#bb8741'
  context.fillRect(379, 7, 42, 7)
  context.fillStyle = '#80572d'
  context.fillRect(382, 18, 36, 8)
  context.fillStyle = '#d2a256'
  context.beginPath()
  context.arc(HOOK_ANCHOR.x, HOOK_ANCHOR.y, 8, 0, Math.PI * 2)
  context.fill()
  context.fillStyle = '#594027'
  context.beginPath()
  context.arc(HOOK_ANCHOR.x, HOOK_ANCHOR.y, 3, 0, Math.PI * 2)
  context.fill()

  context.fillStyle = '#34453d'
  context.fillRect(354, 18, 13, 12)
  context.fillStyle = '#d6a471'
  context.beginPath()
  context.arc(360, 15, 6, 0, Math.PI * 2)
  context.fill()
  context.fillStyle = '#d8b251'
  context.beginPath()
  context.arc(360, 11, 8, Math.PI, Math.PI * 2)
  context.fill()

  for (const item of game.value.items) {
    if (item.id !== game.value.cargoId) drawItem(context, item)
  }

  const ropeLength = game.value.phase === 'swinging' ? HOOK_IDLE_LENGTH : game.value.ropeLength
  const clawTip = getGoldMinerClawTip(game.value.angle, ropeLength)
  const clawX = HOOK_ANCHOR.x + clawTip.x
  const clawY = HOOK_ANCHOR.y + clawTip.y
  context.strokeStyle = '#d4d9d1'
  context.lineWidth = 3
  context.beginPath()
  context.moveTo(HOOK_ANCHOR.x, HOOK_ANCHOR.y)
  context.lineTo(clawX, clawY)
  context.stroke()

  context.save()
  context.translate(clawX, clawY)
  context.rotate(-game.value.angle)
  context.strokeStyle = '#e9eee7'
  context.lineWidth = 4
  context.lineCap = 'round'
  context.beginPath()
  context.moveTo(-10, -5)
  context.lineTo(-4, 4)
  context.lineTo(0, 6)
  context.lineTo(4, 4)
  context.lineTo(10, -5)
  context.stroke()
  context.restore()

  const cargo = game.value.cargoId ? game.value.items.find(item => item.id === game.value.cargoId) : undefined
  if (cargo) {
    const cargoOffset = getGoldMinerClawTip(game.value.angle, ropeLength + cargo.radius)
    drawItem(context, {
      ...cargo,
      x: HOOK_ANCHOR.x + cargoOffset.x,
      y: HOOK_ANCHOR.y + cargoOffset.y
    })
  }

  context.fillStyle = '#261d16'
  context.fillRect(0, GOLD_MINER_HEIGHT - 12, GOLD_MINER_WIDTH, 12)
  context.fillStyle = '#987042'
  context.fillRect(0, GOLD_MINER_HEIGHT - 14, GOLD_MINER_WIDTH, 3)
}

function handleScoreChange(previousScore: number) {
  if (game.value.score > previousScore) {
    emit('record', { score: game.value.score })
  }
}

function dropClaw() {
  if (!canLaunch.value) return
  game.value = launchGoldMinerClaw(game.value)
  gameAnnouncement.value = t('arcade.goldMiner.clawDropped')
  void nextTick(() => gameRoot.value?.focus({ preventScroll: true }))
  drawGame()
  startAnimationLoop()
}

function handleKeydown(event: KeyboardEvent) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.isComposing || event.repeat) return
  if (event.target instanceof HTMLButtonElement) return
  if (event.key === ' ' || event.key === 'ArrowDown') {
    event.preventDefault()
    dropClaw()
  }
}

function continueLevel() {
  game.value = nextGoldMinerLevel(game.value)
  gameAnnouncement.value = t('arcade.goldMiner.levelStarted', { level: game.value.level })
  drawGame()
  gameRoot.value?.focus({ preventScroll: true })
  startAnimationLoop()
}

function retryLevel() {
  game.value = retryGoldMinerLevel(game.value)
  gameAnnouncement.value = t('arcade.goldMiner.levelRetried', { level: game.value.level })
  drawGame()
  gameRoot.value?.focus({ preventScroll: true })
  startAnimationLoop()
}

function resetGame() {
  stopAnimationLoop()
  game.value = createGoldMinerGame()
  lastFrameTime = 0
  accumulatedMs = 0
  gameAnnouncement.value = ''
  drawGame()
  gameRoot.value?.focus({ preventScroll: true })
  startAnimationLoop()
}

function shouldAnimate(): boolean {
  return (game.value.status === 'ready' || game.value.status === 'playing')
    && (game.value.phase === 'swinging' || game.value.phase === 'extending' || game.value.phase === 'retracting')
}

function animate(now: number) {
  frameId = 0
  reducedMotionTimer = 0
  if (document.visibilityState === 'hidden') {
    lastFrameTime = 0
    accumulatedMs = 0
    return
  }

  if (lastFrameTime) accumulatedMs = Math.min(MAX_SIMULATION_STEP_MS, accumulatedMs + Math.max(0, now - lastFrameTime))
  lastFrameTime = now
  if (accumulatedMs >= 16 && shouldAnimate()) {
    const elapsedMs = accumulatedMs
    accumulatedMs = 0
    const previousGame = game.value
    const motionScale = prefersReducedMotion.value ? 0.5 : 1
    game.value = advanceGoldMiner(previousGame, elapsedMs * motionScale)

    if (previousGame.phase === 'extending' && game.value.phase === 'retracting') {
      const cargo = game.value.cargoId ? previousGame.items.find(item => item.id === game.value.cargoId) : undefined
      gameAnnouncement.value = cargo
        ? t('arcade.goldMiner.cargoCaught', { item: t(itemNameKey(cargo.kind)), value: formatNumber(cargo.value) })
        : t('arcade.goldMiner.emptyClaw')
    } else if (previousGame.phase === 'retracting' && game.value.phase === 'swinging') {
      if (game.value.status === 'level-won') {
        gameAnnouncement.value = t('arcade.goldMiner.levelWon')
      } else if (game.value.status === 'won') {
        gameAnnouncement.value = t('arcade.goldMiner.won')
      } else if (game.value.status === 'over') {
        gameAnnouncement.value = t('arcade.goldMiner.over')
      } else if (game.value.score > previousGame.score && previousGame.cargoId) {
        const cargo = previousGame.items.find(item => item.id === previousGame.cargoId)
        if (cargo) {
          gameAnnouncement.value = t('arcade.goldMiner.cargoDelivered', {
            item: t(itemNameKey(cargo.kind)),
            value: formatNumber(cargo.value),
            score: formatNumber(game.value.score)
          })
        }
      }
    }
    handleScoreChange(previousGame.score)
  }
  drawGame()
  if (shouldAnimate()) scheduleAnimationLoop()
}

function scheduleAnimationLoop() {
  if (document.visibilityState === 'hidden' || !shouldAnimate()) return
  if (prefersReducedMotion.value) {
    if (!reducedMotionTimer) reducedMotionTimer = window.setTimeout(() => animate(performance.now()), 160)
  } else if (!frameId) {
    frameId = window.requestAnimationFrame(animate)
  }
}

function startAnimationLoop() {
  if (frameId || reducedMotionTimer || !shouldAnimate()) return
  lastFrameTime = performance.now()
  accumulatedMs = 0
  scheduleAnimationLoop()
}

function stopAnimationLoop() {
  if (frameId) window.cancelAnimationFrame(frameId)
  if (reducedMotionTimer) window.clearTimeout(reducedMotionTimer)
  frameId = 0
  reducedMotionTimer = 0
}

function handleMotionPreferenceChange(event: MediaQueryListEvent | MediaQueryList) {
  prefersReducedMotion.value = event.matches
  stopAnimationLoop()
  startAnimationLoop()
}

function resizeCanvas() {
  drawGame()
}

function handleVisibilityChange() {
  lastFrameTime = 0
  accumulatedMs = 0
  if (document.visibilityState === 'hidden') {
    stopAnimationLoop()
  } else if (shouldAnimate()) {
    startAnimationLoop()
  }
}

onMounted(() => {
  gameRoot.value?.focus({ preventScroll: true })
  motionQuery = typeof window.matchMedia === 'function' ? window.matchMedia('(prefers-reduced-motion: reduce)') : null
  if (motionQuery) {
    prefersReducedMotion.value = motionQuery.matches
    if (motionQuery.addEventListener) motionQuery.addEventListener('change', handleMotionPreferenceChange)
    else motionQuery.addListener?.(handleMotionPreferenceChange)
  }
  drawGame()
  if (typeof ResizeObserver !== 'undefined' && canvas.value) {
    resizeObserver = new ResizeObserver(resizeCanvas)
    resizeObserver.observe(canvas.value)
  }
  window.addEventListener('resize', resizeCanvas)
  document.addEventListener('visibilitychange', handleVisibilityChange)
  startAnimationLoop()
})

onBeforeUnmount(() => {
  stopAnimationLoop()
  if (motionQuery?.removeEventListener) motionQuery.removeEventListener('change', handleMotionPreferenceChange)
  else motionQuery?.removeListener?.(handleMotionPreferenceChange)
  resizeObserver?.disconnect()
  window.removeEventListener('resize', resizeCanvas)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped src="../game-panel.css"></style>

<style scoped>
.arcade-game--gold-miner { min-width: 0; }
.gold-miner-stage { position: relative; overflow: hidden; width: min(100%, 800px); justify-self: center; border: 1px solid var(--arcade-border, var(--color-border)); border-radius: 12px; background: #18271f; }
.gold-miner-canvas { display: block; width: 100%; aspect-ratio: 40 / 23; }
.gold-miner-overlay { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; flex-direction: column; gap: 14px; padding: 24px; background: rgb(12 20 15 / 78%); color: #f3f6ef; text-align: center; }
.gold-miner-overlay strong { font-size: clamp(20px, 4vw, 30px); }
.gold-miner-overlay span { max-width: 34rem; color: #d2dfd3; font-size: 14px; line-height: 1.6; }
.gold-miner-turn-info { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 18px; color: var(--arcade-muted, var(--color-text-secondary)); font-size: 13px; line-height: 1.5; }
.gold-miner-turn-info strong { color: var(--color-text-primary); }
.gold-miner-controls { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.gold-miner-controls p { margin: 0; color: var(--arcade-muted, var(--color-text-secondary)); font-size: 13px; line-height: 1.5; }
.gold-miner-actions { display: flex; align-items: center; gap: 8px; }
.gold-miner-launch { min-width: 144px; min-height: 48px; }
.gold-miner-actions button:disabled { opacity: 0.55; cursor: not-allowed; }
.gold-miner-live-status { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0, 0, 0, 0); clip-path: inset(50%); white-space: nowrap; }
.gold-miner-actions button:focus-visible, .gold-miner-overlay .arcade-game-action:focus-visible { outline: 2px solid var(--arcade-focus, var(--color-primary)); outline-offset: 3px; }

@media (prefers-reduced-motion: reduce) {
  .gold-miner-stage { scroll-behavior: auto; }
}

@media (max-width: 600px) {
  .gold-miner-controls { align-items: stretch; flex-direction: column; }
  .gold-miner-actions { width: 100%; }
  .gold-miner-launch { width: 100%; flex: 1; }
  .gold-miner-overlay { gap: 9px; padding: 12px; }
  .gold-miner-overlay span { font-size: 12px; line-height: 1.4; }
}
</style>
