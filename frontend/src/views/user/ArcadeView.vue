<template>
  <main class="arcade-page" :data-theme="theme" data-testid="arcade-root">
    <div class="arcade-shell">
      <header class="arcade-header">
        <div class="arcade-brand">
          <div class="arcade-brand-mark" aria-hidden="true"><Icon name="grid" size="md" /></div>
          <div class="arcade-brand-copy">
            <h1>{{ t('arcade.title') }}</h1>
          </div>
        </div>
        <div class="arcade-header-actions">
          <button
            type="button"
            class="arcade-language-toggle"
            data-testid="arcade-language-toggle"
            :disabled="localeSwitching"
            :aria-label="t(localeSwitchLabelKey)"
            :title="t(localeSwitchLabelKey)"
            @click="toggleLocale"
          >
            <span>{{ t(localeNameKey) }}</span>
          </button>
          <button
            type="button"
            class="arcade-theme-toggle"
            data-testid="arcade-theme-toggle"
            :aria-label="theme === 'dark' ? t('arcade.switchToLight') : t('arcade.switchToDark')"
            :title="theme === 'dark' ? t('arcade.switchToLight') : t('arcade.switchToDark')"
            @click="toggleTheme"
          >
            <Icon :name="theme === 'dark' ? 'sun' : 'moon'" size="sm" aria-hidden="true" />
            <span>{{ theme === 'dark' ? t('arcade.themeDark') : t('arcade.themeLight') }}</span>
          </button>
        </div>
      </header>

      <section v-if="!selectedGame" key="catalog" ref="catalog" class="arcade-catalog" data-testid="arcade-catalog" aria-labelledby="arcade-catalog-title">
        <div class="arcade-section-heading">
          <h2 id="arcade-catalog-title">{{ t('arcade.catalogTitle') }}</h2>
          <span class="arcade-game-count">{{ t('arcade.gameCount', { count: games.length }) }}</span>
        </div>

        <div class="arcade-game-grid">
          <article
            v-for="game in games"
            :key="game.id"
            class="arcade-game-card"
            :data-testid="`arcade-game-card-${game.id}`"
          >
            <div class="arcade-card-art" aria-hidden="true">
              <div v-if="game.id === '2048'" class="arcade-tile-preview">
                <span>2</span><span>8</span><span>4</span><span>16</span>
              </div>
              <div v-else-if="game.id === 'snake'" class="arcade-snake-preview">
                <i v-for="cell in 6" :key="cell" :class="{ 'is-head': cell === 1 }"></i><b></b>
              </div>
              <div v-else-if="game.id === 'minesweeper'" class="arcade-mine-preview">
                <span v-for="cell in 9" :key="cell" :class="{ 'is-open': cell === 2 || cell === 4 || cell === 7, 'is-mine': cell === 5 }">{{ cell === 2 ? '2' : cell === 4 ? '1' : '' }}</span>
              </div>
              <div v-else-if="game.id === 'memory'" class="arcade-memory-preview">
                <span v-for="card in 4" :key="card" :class="{ 'is-flipped': card === 2 || card === 3 }">{{ card === 2 || card === 3 ? 'A' : '' }}</span>
              </div>
              <div v-else class="arcade-gold-preview">
                <span class="arcade-gold-preview-rope"></span>
                <i class="arcade-gold-preview-gem"></i>
                <b class="arcade-gold-preview-ore"></b>
              </div>
              <span class="arcade-card-icon"><Icon :name="game.icon" size="md" aria-hidden="true" /></span>
            </div>

            <div class="arcade-card-content">
              <h3 :id="`arcade-title-${game.id}`">{{ t(game.titleKey) }}</h3>
              <div class="arcade-card-footer">
                <span class="arcade-record-preview">{{ recordSummary(game.id) }}</span>
                <button
                  type="button"
                  class="arcade-play-button"
                  :data-testid="`arcade-play-${game.id}`"
                  :aria-labelledby="`arcade-cta-${game.id} arcade-title-${game.id}`"
                  :data-game-id="game.id"
                  @click="playGame(game.id)"
                >
                  <span :id="`arcade-cta-${game.id}`">{{ t('arcade.play') }}</span><Icon name="arrowRight" size="sm" aria-hidden="true" />
                </button>
              </div>
            </div>
          </article>
        </div>

      </section>

      <section v-else key="game" class="arcade-active-game" data-testid="arcade-active-game" aria-labelledby="arcade-current-game">
        <div class="arcade-game-toolbar">
          <button type="button" class="arcade-back-button" data-testid="arcade-back" @click="returnToCatalog">
            <Icon name="arrowLeft" size="sm" aria-hidden="true" /><span>{{ t('arcade.backToGames') }}</span>
          </button>
          <h2 id="arcade-current-game" class="arcade-current-game">{{ t(selectedGameMeta.titleKey) }}</h2>
        </div>
        <div class="arcade-game-stage">
          <component
            :is="activeGameComponent"
            :key="selectedGame"
            :best-score="selectedRecord.bestScore"
            :best-time-ms="selectedRecord.bestTimeMs || null"
            :best-moves="selectedRecord.bestMoves || null"
            @record="handleGameRecord"
          />
        </div>
      </section>
    </div>
  </main>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { ArcadeGameId, ArcadeResult } from '@/features/arcade/records'
import { readArcadeRecords, saveArcadeResult } from '@/features/arcade/records'
import { setLocale } from '@/i18n'

type ArcadeTheme = 'dark' | 'light'

const THEME_KEY = 'modurelay.arcade.theme.v1'
const { t, locale } = useI18n()
const targetLocale = computed(() => locale.value === 'zh' ? 'en' : 'zh')
const localeNameKey = computed(() => targetLocale.value === 'en' ? 'arcade.languageEnglish' : 'arcade.languageChinese')
const localeSwitchLabelKey = computed(() => targetLocale.value === 'en' ? 'arcade.switchToEnglish' : 'arcade.switchToChinese')
const localeSwitching = ref(false)

function readTheme(): ArcadeTheme {
  try {
    return localStorage.getItem(THEME_KEY) === 'light' ? 'light' : 'dark'
  } catch {
    return 'dark'
  }
}

const theme = ref<ArcadeTheme>(readTheme())
const records = ref(readArcadeRecords())
const selectedGame = ref<ArcadeGameId | null>(null)
const catalog = ref<HTMLElement | null>(null)
let catalogScrollTop = 0

const games = [
  { id: '2048' as const, icon: 'grid' as const, titleKey: 'arcade.cards.tile.title' },
  { id: 'snake' as const, icon: 'arrowsUpDown' as const, titleKey: 'arcade.cards.snake.title' },
  { id: 'minesweeper' as const, icon: 'focus' as const, titleKey: 'arcade.cards.minesweeper.title' },
  { id: 'memory' as const, icon: 'lightbulb' as const, titleKey: 'arcade.cards.memory.title' },
  { id: 'goldMiner' as const, icon: 'diamond' as const, titleKey: 'arcade.cards.goldMiner.title' }
]

const gameComponents = {
  '2048': defineAsyncComponent(() => import('@/features/arcade/games/game2048/Game2048.vue')),
  snake: defineAsyncComponent(() => import('@/features/arcade/games/snake/SnakeGame.vue')),
  minesweeper: defineAsyncComponent(() => import('@/features/arcade/games/minesweeper/MinesweeperGame.vue')),
  memory: defineAsyncComponent(() => import('@/features/arcade/games/memory/MemoryGame.vue')),
  goldMiner: defineAsyncComponent(() => import('@/features/arcade/games/goldMiner/GoldMinerGame.vue'))
}

const activeGameComponent = computed(() => selectedGame.value ? gameComponents[selectedGame.value] : null)
const selectedGameMeta = computed(() => games.find(game => game.id === selectedGame.value) ?? games[0])
const selectedRecord = computed(() => records.value[selectedGame.value ?? '2048'])
function formatNumber(value: number): string {
  return new Intl.NumberFormat(locale.value).format(value)
}

function recordSummary(gameId: ArcadeGameId): string {
  const record = records.value[gameId]
  if (gameId === 'minesweeper' || gameId === 'memory') {
    return record.bestTimeMs ? t('arcade.recordTime', { time: formatDuration(record.bestTimeMs) }) : t('arcade.noRecord')
  }
  return record.bestScore ? t('arcade.recordScore', { score: formatNumber(record.bestScore) }) : t('arcade.noRecord')
}

function formatDuration(durationMs: number): string {
  const totalSeconds = Math.floor(durationMs / 1000)
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  return `${minutes}:${String(seconds).padStart(2, '0')}`
}

async function toggleLocale() {
  if (localeSwitching.value) return
  localeSwitching.value = true
  try {
    await setLocale(targetLocale.value)
  } finally {
    localeSwitching.value = false
  }
}

function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
  try {
    localStorage.setItem(THEME_KEY, theme.value)
  } catch {
    // Keep the current visual preference for this session if storage is blocked.
  }
}

function playGame(gameId: ArcadeGameId) {
  catalogScrollTop = window.scrollY
  selectedGame.value = gameId
  window.scrollTo(0, 0)
}

async function returnToCatalog() {
  const previousGame = selectedGame.value
  selectedGame.value = null
  records.value = readArcadeRecords()

  await nextTick()
  window.scrollTo(0, catalogScrollTop)
  catalog.value?.querySelector<HTMLButtonElement>(`[data-game-id="${previousGame}"]`)?.focus({ preventScroll: true })
}

function handleGameRecord(result: ArcadeResult) {
  if (!selectedGame.value) return
  records.value = saveArcadeResult(selectedGame.value, result)
}
</script>

<style scoped>
.arcade-page {
  --arcade-bg: var(--prism-bg);
  --arcade-panel: var(--prism-panel);
  --arcade-panel-strong: var(--prism-panel);
  --arcade-panel-soft: var(--prism-soft);
  --arcade-glass: var(--prism-glass);
  --arcade-glass-strong: var(--prism-panel);
  --arcade-board: var(--prism-soft);
  --arcade-cell: rgb(101 220 152 / 14%);
  --arcade-cell-border: rgb(222 246 227 / 14%);
  --arcade-cell-open: rgb(101 220 152 / 14%);
  --arcade-cell-open-border: rgb(222 246 227 / 10%);
  --arcade-border: var(--prism-border);
  --arcade-card-border: var(--prism-border);
  --arcade-accent-border: var(--prism-primary);
  --arcade-accent-soft: rgb(101 220 152 / 16%);
  --arcade-focus: var(--prism-primary);
  --arcade-flag: #f0b96c;
  --arcade-danger: #f08787;
  --arcade-danger-soft: rgb(240 135 135 / 18%);
  --arcade-success: #76d39a;
  --arcade-success-soft: rgb(118 211 154 / 14%);
  --arcade-success-border: rgb(118 211 154 / 30%);
  --arcade-number-one: #78c9e8;
  --arcade-number-two: #65dc98;
  --arcade-number-three: #f0b96c;
  --arcade-number-four: #b6c1b8;
  --arcade-memory-symbol: #65dc98;
  --arcade-text: var(--prism-text);
  --arcade-muted: var(--prism-body);
  --arcade-accent: var(--prism-primary);
  --arcade-accent-strong: var(--prism-link);
  --arcade-action: var(--prism-action);
  --arcade-on-action: var(--prism-on-primary);
  --arcade-action-hover: var(--prism-primary-hover);
  --arcade-secondary: var(--prism-link);
  --arcade-warm: #f0b96c;
  --arcade-shadow: 0 8px 22px var(--prism-shadow-color);
  min-height: 100vh;
  min-height: 100dvh;
  padding: clamp(1.25rem, 3vw, 3rem);
  color: var(--arcade-text);
  background: var(--arcade-bg);
  font-family: var(--font-sans, 'Noto Sans SC', system-ui, sans-serif);
  transition: background-color 220ms ease, color 220ms ease;
}

.arcade-page[data-theme='light'] {
  --arcade-bg: var(--prism-bg);
  --arcade-panel: var(--prism-panel);
  --arcade-panel-strong: var(--prism-panel);
  --arcade-panel-soft: var(--prism-soft);
  --arcade-glass: var(--prism-glass);
  --arcade-glass-strong: var(--prism-panel);
  --arcade-board: var(--prism-soft);
  --arcade-cell: rgb(39 139 85 / 12%);
  --arcade-cell-border: rgb(39 139 85 / 18%);
  --arcade-cell-open: #ffffff;
  --arcade-cell-open-border: rgb(39 139 85 / 12%);
  --arcade-border: var(--prism-border);
  --arcade-card-border: var(--prism-border);
  --arcade-accent-border: var(--prism-primary);
  --arcade-accent-soft: rgb(39 139 85 / 10%);
  --arcade-focus: var(--prism-primary);
  --arcade-flag: #8c4b00;
  --arcade-danger: #a52836;
  --arcade-danger-soft: rgb(165 40 54 / 12%);
  --arcade-success: #247c4d;
  --arcade-success-soft: rgb(36 124 77 / 10%);
  --arcade-success-border: rgb(36 124 77 / 26%);
  --arcade-number-one: #075b9c;
  --arcade-number-two: #247c4d;
  --arcade-number-three: #8a5100;
  --arcade-number-four: #526159;
  --arcade-memory-symbol: #247c4d;
  --arcade-text: var(--prism-text);
  --arcade-muted: var(--prism-body);
  --arcade-accent: var(--prism-primary);
  --arcade-accent-strong: var(--prism-action);
  --arcade-action: var(--prism-action);
  --arcade-on-action: var(--prism-on-primary);
  --arcade-action-hover: var(--prism-primary-hover);
  --arcade-secondary: var(--prism-link);
  --arcade-warm: #8a5100;
  --arcade-shadow: 0 8px 22px var(--prism-shadow-color);
}

.arcade-shell { width: min(100%, 1320px); margin: 0 auto; }
.arcade-header { display: flex; align-items: center; justify-content: space-between; gap: 1.5rem; margin: 0 auto 2rem; }
.arcade-brand { display: flex; align-items: center; gap: 1rem; min-width: 0; }
.arcade-brand-mark { display: grid; width: 3.25rem; height: 3.25rem; flex: 0 0 auto; place-items: center; border: 1px solid var(--arcade-border); border-radius: 1rem; color: var(--arcade-accent); background: var(--arcade-panel); box-shadow: inset 0 1px rgb(255 255 255 / 18%), var(--arcade-shadow); backdrop-filter: blur(18px); -webkit-backdrop-filter: blur(18px); }
.arcade-brand-copy { min-width: 0; }
.arcade-brand h1 { margin: 0; font-size: clamp(1.5rem, 2.5vw, 1.75rem); line-height: 1.2; font-weight: 700; }
.arcade-header-actions { display: flex; flex: 0 0 auto; align-items: center; justify-content: flex-end; gap: 0.55rem; }
.arcade-theme-toggle, .arcade-language-toggle, .arcade-back-button { display: inline-flex; min-height: 2.75rem; align-items: center; justify-content: center; gap: 0.55rem; border: 1px solid var(--arcade-border); border-radius: 0.9rem; color: var(--arcade-text); background: var(--arcade-panel); cursor: pointer; backdrop-filter: blur(18px); -webkit-backdrop-filter: blur(18px); transition: border-color 180ms ease, background-color 180ms ease, transform 180ms ease; }
.arcade-theme-toggle, .arcade-language-toggle { padding: 0.55rem 0.8rem; }
.arcade-language-toggle:disabled { cursor: wait; opacity: 0.7; }
.arcade-page[data-theme='light'] .arcade-play-button { color: #ffffff; }
.arcade-theme-toggle svg { color: var(--arcade-warm); }
.arcade-theme-toggle:hover, .arcade-language-toggle:hover, .arcade-back-button:hover { border-color: var(--arcade-accent); transform: translateY(-1px); }
.arcade-theme-toggle:focus-visible, .arcade-language-toggle:focus-visible, .arcade-play-button:focus-visible, .arcade-back-button:focus-visible { outline: 3px solid var(--arcade-focus); outline-offset: 3px; }
.arcade-section-heading { display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-bottom: 1rem; }
.arcade-section-heading h2 { margin: 0; font-size: 1.35rem; line-height: 1.2; }
.arcade-game-count { color: var(--arcade-muted); font-size: 0.84rem; font-variant-numeric: tabular-nums; }
.arcade-game-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 1rem; }
@media (min-width: 1200px) {
  .arcade-game-grid { grid-template-columns: repeat(5, minmax(0, 1fr)); }
}
.arcade-game-card { display: grid; grid-template-rows: auto 1fr; min-width: 0; overflow: hidden; border: 1px solid var(--arcade-border); border-radius: 8px; background: var(--arcade-panel); box-shadow: var(--arcade-shadow); transition: border-color 160ms ease, box-shadow 160ms ease; }
.arcade-game-card:hover { border-color: var(--arcade-accent-border); box-shadow: 0 12px 30px rgb(0 0 0 / 20%); }
.arcade-card-art { position: relative; display: grid; min-height: 8rem; overflow: hidden; place-items: center; border-bottom: 1px solid var(--arcade-border); background: var(--arcade-panel-soft); }
.arcade-card-icon { position: absolute; top: 0.8rem; right: 0.8rem; display: grid; width: 2.4rem; height: 2.4rem; place-items: center; border: 1px solid var(--arcade-border); border-radius: 8px; color: var(--arcade-text); background: var(--arcade-panel); backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px); }
.arcade-tile-preview, .arcade-mine-preview, .arcade-memory-preview { display: grid; grid-template-columns: repeat(3, 2.25rem); gap: 0.38rem; transform: rotate(-7deg); }
.arcade-tile-preview span, .arcade-mine-preview span, .arcade-memory-preview span { display: grid; width: 2.25rem; aspect-ratio: 1; place-items: center; border: 1px solid rgb(255 255 255 / 20%); border-radius: 0.55rem; color: var(--arcade-text); background: rgb(55 146 126 / 50%); box-shadow: inset 0 1px rgb(255 255 255 / 18%); font-size: 0.8rem; font-weight: 800; }
.arcade-tile-preview span:nth-child(2) { color: #202326; background: #f6d58c; }
.arcade-tile-preview span:nth-child(3) { color: #202326; background: #f5b870; }
.arcade-tile-preview span:nth-child(4) { grid-column: 2; color: #fff; background: #8a6ad8; }
.arcade-snake-preview { display: grid; grid-template-columns: repeat(5, 1.2rem); grid-template-rows: repeat(3, 1.2rem); gap: 0.15rem; transform: rotate(-12deg); }
.arcade-snake-preview i { grid-column: 3; width: 1rem; height: 1rem; border-radius: 0.32rem; background: var(--arcade-accent); }
.arcade-snake-preview i:nth-child(1) { grid-row: 2; }
.arcade-snake-preview i:nth-child(2) { grid-row: 1; }
.arcade-snake-preview i:nth-child(3) { grid-row: 1; grid-column: 2; }
.arcade-snake-preview i:nth-child(4) { grid-row: 2; grid-column: 2; }
.arcade-snake-preview i:nth-child(5) { grid-row: 3; grid-column: 2; }
.arcade-snake-preview i:nth-child(6) { grid-row: 3; grid-column: 3; }
.arcade-snake-preview i.is-head { background: var(--arcade-secondary); }
.arcade-snake-preview b { grid-row: 1; grid-column: 5; width: 0.65rem; height: 0.65rem; align-self: center; justify-self: center; border-radius: 50%; background: var(--arcade-warm); }
.arcade-mine-preview span { background: rgb(32 80 85 / 64%); }
.arcade-mine-preview span.is-open { color: var(--arcade-accent); background: rgb(119 171 163 / 24%); }
.arcade-mine-preview span.is-mine { color: #fff; background: #dc6570; }
.arcade-memory-preview { transform: rotate(5deg); }
.arcade-memory-preview span { background: rgb(73 94 164 / 62%); }
.arcade-memory-preview span.is-flipped { color: #1c3c38; background: #a4eddb; }
.arcade-gold-preview { position: relative; width: 8rem; height: 6.5rem; }
.arcade-gold-preview-rope { position: absolute; top: 0.2rem; left: 50%; width: 2px; height: 4.2rem; background: var(--arcade-muted); transform: rotate(24deg); transform-origin: top; }
.arcade-gold-preview-gem { position: absolute; top: 3.65rem; left: 4.55rem; width: 1.05rem; height: 1.05rem; background: #65dcce; clip-path: polygon(50% 0, 100% 38%, 78% 100%, 22% 100%, 0 38%); }
.arcade-gold-preview-ore { position: absolute; bottom: 0.2rem; left: 2rem; width: 2.4rem; height: 1.55rem; border-radius: 44% 56% 28% 32%; background: linear-gradient(145deg, #f4d07c, #c38431); transform: rotate(-15deg); }
.arcade-card-title-row { display: flex; align-items: start; justify-content: space-between; gap: 1rem; }
.arcade-card-content { display: grid; grid-template-rows: auto 1fr; gap: 0.75rem; padding: 1rem; }
.arcade-card-content h3 { margin: 0; font-size: 1.1rem; line-height: 1.35; }
.arcade-card-footer { display: flex; min-width: 0; align-items: center; justify-content: space-between; gap: 0.75rem; }
.arcade-record-preview { display: flex; min-width: 0; align-items: center; gap: 0.45rem; color: var(--arcade-muted); font-size: 0.78rem; }
.arcade-record-preview span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.arcade-record-dot, .arcade-live-dot { width: 0.45rem; height: 0.45rem; flex: 0 0 auto; border-radius: 50%; background: var(--arcade-accent); }
.arcade-play-button { display: inline-flex; min-height: 2.75rem; flex: 0 0 auto; align-items: center; justify-content: center; gap: 0.55rem; padding: 0.55rem 0.8rem; border: 0; border-radius: 6px; color: var(--arcade-on-action); background: var(--arcade-action); cursor: pointer; font-weight: 700; transition: background-color 180ms ease, transform 180ms ease, box-shadow 180ms ease; }
.arcade-play-button:hover { background: var(--arcade-action-hover); color: var(--arcade-on-action); box-shadow: 0 5px 14px rgb(0 0 0 / 16%); transform: translateY(-1px); }
.arcade-active-game { width: min(100%, 960px); margin-inline: auto; }
.arcade-game-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem 1rem; margin-bottom: 1rem; }
.arcade-back-button { justify-self: start; padding: 0.55rem 0.8rem; }
.arcade-current-game { margin: 0; font-size: clamp(1.25rem, 2vw, 1.5rem); font-weight: 700; line-height: 1.3; }
.arcade-game-stage { min-width: 0; }

@media (max-width: 767px) {
  .arcade-page { min-height: 100vh; min-height: 100dvh; padding: 1rem 0.9rem 2rem; }
  .arcade-header { align-items: flex-start; gap: 0.75rem; margin-bottom: 1.75rem; }
  .arcade-brand { gap: 0.7rem; }
  .arcade-brand-mark { width: 2.75rem; height: 2.75rem; border-radius: 0.85rem; }
  .arcade-theme-toggle, .arcade-language-toggle { min-width: 2.75rem; padding: 0.6rem; }
  .arcade-theme-toggle span { display: none; }
  .arcade-game-grid { grid-template-columns: 1fr; gap: 0.8rem; }
  .arcade-card-art { min-height: 8.5rem; }
  .arcade-card-content { padding: 0.9rem; }
  .arcade-section-heading h2 { font-size: 1.2rem; }
}

@media (min-width: 768px) and (max-width: 1023px) {
  .arcade-page { padding-inline: 1.5rem; }
  .arcade-game-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .arcade-game-grid > :last-child:nth-child(odd) { grid-column: 1 / -1; }
  .arcade-card-art { min-height: 8.5rem; }
}

@media (prefers-reduced-motion: reduce) {
  .arcade-page, .arcade-theme-toggle, .arcade-language-toggle, .arcade-back-button, .arcade-play-button, .arcade-game-card { transition: none; }
  .arcade-theme-toggle:hover, .arcade-language-toggle:hover, .arcade-back-button:hover, .arcade-play-button:hover { transform: none; }
}

@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .arcade-brand-mark, .arcade-theme-toggle, .arcade-language-toggle, .arcade-game-card, .arcade-card-icon, .arcade-play-button { background-color: var(--arcade-panel-strong); }
}
</style>
