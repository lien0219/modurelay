<template>
  <AppLayout :enable-onboarding="false" :full-bleed="true">
    <main class="arcade-page" :data-theme="theme" data-testid="arcade-root">
      <div class="arcade-shell">
        <header class="arcade-header">
          <div class="arcade-brand">
            <div class="arcade-brand-mark" aria-hidden="true"><Icon name="grid" size="md" /></div>
            <div class="arcade-brand-copy">
              <p class="arcade-eyebrow">{{ t('arcade.eyebrow') }}</p>
              <h1>{{ t('arcade.title') }}</h1>
              <p class="arcade-subtitle">{{ t('arcade.subtitle') }}</p>
            </div>
          </div>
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
        </header>

        <Transition name="arcade-view" mode="out-in">
          <section v-if="!selectedGame" key="catalog" class="arcade-catalog" data-testid="arcade-catalog" :aria-label="t('arcade.catalogTitle')">
            <div class="arcade-section-heading">
              <div>
                <span class="arcade-kicker">{{ t('arcade.catalogEyebrow') }}</span>
                <h2>{{ t('arcade.catalogTitle') }}</h2>
              </div>
              <span class="arcade-game-count"><Icon name="grid" size="sm" aria-hidden="true" />{{ t('arcade.gameCount', { count: games.length }) }}</span>
            </div>

            <div class="arcade-game-grid">
              <article
                v-for="game in games"
                :key="game.id"
                class="arcade-game-card"
                :class="`arcade-game-card--${game.id.replace(/[^a-z0-9]/g, '')}`"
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
                    <span v-for="cell in 9" :key="cell" :class="{ 'is-open': cell % 3 === 1, 'is-mine': cell === 5 }">{{ cell === 2 ? '2' : cell === 4 ? '1' : '' }}</span>
                  </div>
                  <div v-else class="arcade-memory-preview">
                    <span v-for="card in 4" :key="card" :class="{ 'is-flipped': card === 2 || card === 3 }">{{ card === 2 || card === 3 ? 'A' : '' }}</span>
                  </div>
                  <span class="arcade-card-icon"><Icon :name="game.icon" size="md" aria-hidden="true" /></span>
                </div>

                <div class="arcade-card-content">
                  <div class="arcade-card-title-row">
                    <div class="min-w-0">
                      <h3>{{ t(game.titleKey) }}</h3>
                      <p>{{ t(game.descriptionKey) }}</p>
                    </div>
                    <span class="arcade-card-index">{{ game.index }}</span>
                  </div>
                  <div class="arcade-card-footer">
                    <div class="arcade-record-preview" :aria-label="recordLabel(game.id)">
                      <span class="arcade-record-dot" aria-hidden="true"></span>
                      <span>{{ recordSummary(game.id) }}</span>
                    </div>
                    <button type="button" class="arcade-play-button" :data-testid="`arcade-play-${game.id}`" @click="playGame(game.id)">
                      <span>{{ t('arcade.play') }}</span><Icon name="arrowRight" size="sm" aria-hidden="true" />
                    </button>
                  </div>
                </div>
              </article>
            </div>

            <details class="arcade-notices">
              <summary><Icon name="shield" size="sm" aria-hidden="true" /><span>{{ t('arcade.openSourceNotices') }}</span><Icon name="chevronDown" size="sm" aria-hidden="true" /></summary>
              <div class="arcade-notices-content">
                <p>{{ t('arcade.noticeAttribution') }}</p>
                <ul>
                  <li><a href="https://github.com/gabrielecirulli/2048" target="_blank" rel="noopener noreferrer">2048 - MIT</a></li>
                  <li><a href="https://github.com/jakesgordon/javascript-snakes" target="_blank" rel="noopener noreferrer">JavaScript Snakes - MIT</a></li>
                  <li><a href="https://github.com/aymanbagabas/jsminesweeper" target="_blank" rel="noopener noreferrer">jsminesweeper - MIT</a></li>
                  <li><a href="https://github.com/tomdu3/tom-memory-game" target="_blank" rel="noopener noreferrer">Tom Memory Game - MIT</a></li>
                </ul>
                <a class="arcade-notice-file" href="/arcade/THIRD_PARTY_NOTICES.md" target="_blank" rel="noopener noreferrer">{{ t('arcade.fullLicenseNotices') }}</a>
              </div>
            </details>
          </section>

          <section v-else key="game" class="arcade-active-game" data-testid="arcade-active-game">
            <div class="arcade-game-toolbar">
              <button type="button" class="arcade-back-button" data-testid="arcade-back" @click="returnToCatalog">
                <Icon name="arrowLeft" size="sm" aria-hidden="true" /><span>{{ t('arcade.backToGames') }}</span>
              </button>
              <div class="arcade-current-game">
                <span class="arcade-live-dot" aria-hidden="true"></span>
                <h2>{{ t(selectedGameMeta.titleKey) }}</h2>
              </div>
              <div class="arcade-current-record">
                <span>{{ t('arcade.bestScore') }}</span>
              <strong>{{ formatNumber(selectedRecord.bestScore) }}</strong>
              </div>
            </div>
            <section class="arcade-game-stage" :aria-label="t(selectedGameMeta.titleKey)">
              <component
                :is="activeGameComponent"
                :key="selectedGame"
                :best-score="selectedRecord.bestScore"
                :best-time-ms="selectedRecord.bestTimeMs || null"
                :best-moves="selectedRecord.bestMoves || null"
                @record="handleGameRecord"
              />
            </section>
          </section>
        </Transition>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import type { ArcadeGameId, ArcadeResult } from '@/features/arcade/records'
import { readArcadeRecords, saveArcadeResult } from '@/features/arcade/records'

type ArcadeTheme = 'dark' | 'light'

const THEME_KEY = 'modurelay.arcade.theme.v1'
const { t, locale } = useI18n()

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

const games = [
  { id: '2048' as const, index: '01', icon: 'grid' as const, titleKey: 'arcade.cards.tile.title', descriptionKey: 'arcade.cards.tile.description' },
  { id: 'snake' as const, index: '02', icon: 'arrowsUpDown' as const, titleKey: 'arcade.cards.snake.title', descriptionKey: 'arcade.cards.snake.description' },
  { id: 'minesweeper' as const, index: '03', icon: 'focus' as const, titleKey: 'arcade.cards.minesweeper.title', descriptionKey: 'arcade.cards.minesweeper.description' },
  { id: 'memory' as const, index: '04', icon: 'lightbulb' as const, titleKey: 'arcade.cards.memory.title', descriptionKey: 'arcade.cards.memory.description' }
]

const gameComponents = {
  '2048': defineAsyncComponent(() => import('@/features/arcade/games/game2048/Game2048.vue')),
  snake: defineAsyncComponent(() => import('@/features/arcade/games/snake/SnakeGame.vue')),
  minesweeper: defineAsyncComponent(() => import('@/features/arcade/games/minesweeper/MinesweeperGame.vue')),
  memory: defineAsyncComponent(() => import('@/features/arcade/games/memory/MemoryGame.vue'))
}

const activeGameComponent = computed(() => selectedGame.value ? gameComponents[selectedGame.value] : null)
const selectedGameMeta = computed(() => games.find(game => game.id === selectedGame.value) ?? games[0])
const selectedRecord = computed(() => records.value[selectedGame.value ?? '2048'])

function formatNumber(value: number): string {
  return new Intl.NumberFormat(locale.value).format(value)
}

function recordLabel(gameId: ArcadeGameId): string {
  const record = records.value[gameId]
  if (record.bestScore) return t('arcade.recordScore', { score: formatNumber(record.bestScore) })
  if (record.bestTimeMs) return t('arcade.recordTime', { time: formatDuration(record.bestTimeMs) })
  return t('arcade.noRecord')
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

function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
  try {
    localStorage.setItem(THEME_KEY, theme.value)
  } catch {
    // Keep the current visual preference for this session if storage is blocked.
  }
}

function playGame(gameId: ArcadeGameId) {
  selectedGame.value = gameId
}

function returnToCatalog() {
  selectedGame.value = null
  records.value = readArcadeRecords()
}

function handleGameRecord(result: ArcadeResult) {
  if (!selectedGame.value) return
  records.value = saveArcadeResult(selectedGame.value, result)
}
</script>

<style scoped>
.arcade-page {
  --arcade-bg: #07161b;
  --arcade-panel: rgb(20 42 48 / 82%);
  --arcade-panel-strong: #13292e;
  --arcade-panel-soft: rgb(34 71 77 / 74%);
  --arcade-glass: rgb(20 42 48 / 82%);
  --arcade-glass-strong: rgb(29 57 64 / 94%);
  --arcade-board: rgb(8 24 30 / 82%);
  --arcade-cell: rgb(72 111 116 / 62%);
  --arcade-cell-border: rgb(201 233 226 / 18%);
  --arcade-cell-open: rgb(154 190 182 / 14%);
  --arcade-cell-open-border: rgb(221 245 239 / 10%);
  --arcade-border: rgb(161 226 213 / 20%);
  --arcade-card-border: rgb(201 233 226 / 22%);
  --arcade-accent-border: rgb(115 224 193 / 64%);
  --arcade-accent-soft: rgb(46 199 162 / 18%);
  --arcade-focus: #8cebd3;
  --arcade-flag: #ffc078;
  --arcade-danger: #ff8290;
  --arcade-danger-soft: rgb(255 96 116 / 24%);
  --arcade-number-one: #72dfff;
  --arcade-number-two: #80e9a9;
  --arcade-number-three: #ffd07b;
  --arcade-number-four: #c5a6ff;
  --arcade-memory-symbol: #d8c5ff;
  --arcade-text: #e9fff9;
  --arcade-muted: #a7c8c3;
  --arcade-accent: #73e0c1;
  --arcade-accent-strong: #2ec7a2;
  --arcade-secondary: #b2a3ff;
  --arcade-warm: #ffb37c;
  --arcade-shadow: 0 18px 56px rgb(0 0 0 / 28%);
  min-height: calc(100vh - 3.5rem);
  padding: clamp(1.25rem, 3vw, 3rem);
  color: var(--arcade-text);
  background:
    radial-gradient(ellipse at 14% 0%, rgb(46 199 162 / 14%), transparent 34rem),
    radial-gradient(ellipse at 88% 12%, rgb(178 163 255 / 12%), transparent 30rem),
    var(--arcade-bg);
  font-family: var(--font-sans, 'Noto Sans SC', system-ui, sans-serif);
  transition: background-color 220ms ease, color 220ms ease;
}

.arcade-page[data-theme='light'] {
  --arcade-bg: #edf7f5;
  --arcade-panel: rgb(255 255 255 / 88%);
  --arcade-panel-strong: #ffffff;
  --arcade-panel-soft: rgb(229 245 241 / 88%);
  --arcade-glass: rgb(255 255 255 / 88%);
  --arcade-glass-strong: #ffffff;
  --arcade-board: rgb(218 237 232 / 90%);
  --arcade-cell: rgb(198 225 218 / 88%);
  --arcade-cell-border: rgb(61 111 101 / 22%);
  --arcade-cell-open: rgb(255 255 255 / 88%);
  --arcade-cell-open-border: rgb(61 111 101 / 16%);
  --arcade-border: rgb(46 110 101 / 20%);
  --arcade-card-border: rgb(48 107 97 / 24%);
  --arcade-accent-border: rgb(0 108 89 / 56%);
  --arcade-accent-soft: rgb(8 127 104 / 12%);
  --arcade-focus: #3a38a2;
  --arcade-flag: #8c4b00;
  --arcade-danger: #a51f3b;
  --arcade-danger-soft: rgb(165 31 59 / 14%);
  --arcade-number-one: #075b9c;
  --arcade-number-two: #126b42;
  --arcade-number-three: #8b4a00;
  --arcade-number-four: #5942a8;
  --arcade-memory-symbol: #5942a8;
  --arcade-text: #12332f;
  --arcade-muted: #496d67;
  --arcade-accent: #087f68;
  --arcade-accent-strong: #006c59;
  --arcade-secondary: #6352bf;
  --arcade-warm: #a84e16;
  --arcade-shadow: 0 16px 44px rgb(17 69 62 / 12%);
  background:
    radial-gradient(ellipse at 14% 0%, rgb(46 199 162 / 13%), transparent 34rem),
    radial-gradient(ellipse at 88% 12%, rgb(120 103 206 / 9%), transparent 30rem),
    var(--arcade-bg);
}

.arcade-shell { width: min(100%, 1320px); margin: 0 auto; }
.arcade-header { display: flex; align-items: center; justify-content: space-between; gap: 1.5rem; margin: 0 auto clamp(2rem, 4vw, 3.5rem); }
.arcade-brand { display: flex; align-items: center; gap: 1rem; min-width: 0; }
.arcade-brand-mark { display: grid; width: 3.25rem; height: 3.25rem; flex: 0 0 auto; place-items: center; border: 1px solid var(--arcade-border); border-radius: 1rem; color: var(--arcade-accent); background: var(--arcade-panel); box-shadow: inset 0 1px rgb(255 255 255 / 18%), var(--arcade-shadow); backdrop-filter: blur(18px); -webkit-backdrop-filter: blur(18px); }
.arcade-brand-copy { min-width: 0; }
.arcade-eyebrow, .arcade-kicker { margin: 0 0 0.35rem; color: var(--arcade-accent); font-size: 0.72rem; font-weight: 750; letter-spacing: 0.1em; text-transform: uppercase; }
.arcade-brand h1 { margin: 0; font-size: clamp(1.5rem, 3vw, 2.25rem); line-height: 1.15; font-weight: 780; }
.arcade-subtitle { margin: 0.4rem 0 0; color: var(--arcade-muted); font-size: 0.94rem; }
.arcade-theme-toggle, .arcade-back-button { display: inline-flex; min-height: 2.75rem; align-items: center; justify-content: center; gap: 0.55rem; border: 1px solid var(--arcade-border); border-radius: 0.9rem; color: var(--arcade-text); background: var(--arcade-panel); cursor: pointer; backdrop-filter: blur(18px); -webkit-backdrop-filter: blur(18px); transition: border-color 180ms ease, background-color 180ms ease, transform 180ms ease; }
.arcade-theme-toggle { padding: 0.65rem 0.9rem; }
.arcade-page[data-theme='light'] .arcade-play-button { color: #ffffff; }
.arcade-theme-toggle svg { color: var(--arcade-warm); }
.arcade-theme-toggle:hover, .arcade-back-button:hover { border-color: var(--arcade-accent); transform: translateY(-1px); }
.arcade-theme-toggle:focus-visible, .arcade-play-button:focus-visible, .arcade-back-button:focus-visible { outline: 3px solid var(--arcade-secondary); outline-offset: 3px; }
.arcade-section-heading { display: flex; align-items: end; justify-content: space-between; gap: 1rem; margin-bottom: 1rem; }
.arcade-section-heading h2 { margin: 0; font-size: 1.35rem; line-height: 1.2; }
.arcade-game-count { display: inline-flex; align-items: center; gap: 0.45rem; padding: 0.5rem 0.75rem; border: 1px solid var(--arcade-border); border-radius: 999px; color: var(--arcade-muted); background: var(--arcade-panel); font-size: 0.82rem; }
.arcade-game-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1rem; }
.arcade-game-card { min-width: 0; overflow: hidden; border: 1px solid var(--arcade-border); border-radius: 1.2rem; background: var(--arcade-panel); box-shadow: var(--arcade-shadow); backdrop-filter: blur(22px); -webkit-backdrop-filter: blur(22px); animation: arcade-arrive 420ms both; }
.arcade-game-card:nth-child(2) { animation-delay: 50ms; }
.arcade-game-card:nth-child(3) { animation-delay: 100ms; }
.arcade-game-card:nth-child(4) { animation-delay: 150ms; }
.arcade-card-art { position: relative; display: grid; min-height: 10rem; overflow: hidden; place-items: center; border-bottom: 1px solid var(--arcade-border); background: linear-gradient(135deg, rgb(46 199 162 / 20%), transparent 58%), var(--arcade-panel-soft); }
.arcade-game-card--snake .arcade-card-art { background: linear-gradient(135deg, rgb(178 163 255 / 23%), transparent 58%), var(--arcade-panel-soft); }
.arcade-game-card--minesweeper .arcade-card-art { background: linear-gradient(135deg, rgb(255 179 124 / 22%), transparent 58%), var(--arcade-panel-soft); }
.arcade-game-card--memory .arcade-card-art { background: linear-gradient(135deg, rgb(112 185 255 / 20%), transparent 58%), var(--arcade-panel-soft); }
.arcade-card-icon { position: absolute; top: 0.8rem; right: 0.8rem; display: grid; width: 2.4rem; height: 2.4rem; place-items: center; border: 1px solid var(--arcade-border); border-radius: 0.8rem; color: var(--arcade-text); background: var(--arcade-panel); backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px); }
.arcade-tile-preview, .arcade-mine-preview, .arcade-memory-preview { display: grid; grid-template-columns: repeat(3, 2.25rem); gap: 0.38rem; transform: rotate(-7deg); }
.arcade-tile-preview span, .arcade-mine-preview span, .arcade-memory-preview span { display: grid; width: 2.25rem; aspect-ratio: 1; place-items: center; border: 1px solid rgb(255 255 255 / 20%); border-radius: 0.55rem; color: var(--arcade-text); background: rgb(55 146 126 / 50%); box-shadow: inset 0 1px rgb(255 255 255 / 18%); font-size: 0.8rem; font-weight: 800; }
.arcade-tile-preview span:nth-child(2) { color: #202326; background: #f6d58c; }
.arcade-tile-preview span:nth-child(3) { color: #202326; background: #f5b870; }
.arcade-tile-preview span:nth-child(4) { grid-column: 2; color: #fff; background: #8a6ad8; }
.arcade-snake-preview { display: grid; grid-template-columns: repeat(5, 1.2rem); grid-template-rows: repeat(3, 1.2rem); gap: 0.15rem; transform: rotate(-12deg); }
.arcade-snake-preview i { grid-column: 3; width: 1rem; height: 1rem; border-radius: 0.32rem; background: var(--arcade-accent); box-shadow: 0 0 14px rgb(68 208 177 / 38%); }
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
.arcade-card-content { padding: 1.05rem 1.1rem 1rem; }
.arcade-card-title-row { display: flex; align-items: start; justify-content: space-between; gap: 1rem; }
.arcade-card-title-row h3 { margin: 0; font-size: 1.1rem; line-height: 1.35; }
.arcade-card-title-row p { margin: 0.38rem 0 0; color: var(--arcade-muted); font-size: 0.88rem; line-height: 1.5; }
.arcade-card-index { color: var(--arcade-muted); font-size: 0.76rem; font-variant-numeric: tabular-nums; }
.arcade-card-footer { display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; margin-top: 1.15rem; }
.arcade-record-preview { display: flex; min-width: 0; align-items: center; gap: 0.45rem; color: var(--arcade-muted); font-size: 0.78rem; }
.arcade-record-preview span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.arcade-record-dot, .arcade-live-dot { width: 0.45rem; height: 0.45rem; flex: 0 0 auto; border-radius: 50%; background: var(--arcade-accent); box-shadow: 0 0 11px rgb(46 199 162 / 42%); }
.arcade-play-button { display: inline-flex; min-height: 2.5rem; flex: 0 0 auto; align-items: center; justify-content: center; gap: 0.55rem; padding: 0.55rem 0.8rem; border: 0; border-radius: 0.8rem; color: #08201b; background: var(--arcade-accent); cursor: pointer; font-weight: 750; transition: background-color 180ms ease, transform 180ms ease, box-shadow 180ms ease; }
.arcade-play-button:hover { background: var(--arcade-accent-strong); color: #fff; box-shadow: 0 7px 20px rgb(46 199 162 / 24%); transform: translateY(-1px); }
.arcade-notices { margin-top: 1.25rem; color: var(--arcade-muted); }
.arcade-notices summary { display: flex; width: fit-content; min-height: 2.5rem; align-items: center; gap: 0.55rem; padding: 0.45rem 0.7rem; border: 1px solid var(--arcade-border); border-radius: 0.8rem; background: var(--arcade-panel); cursor: pointer; list-style: none; }
.arcade-notices summary::-webkit-details-marker { display: none; }
.arcade-notices summary svg:last-child { margin-left: 0.25rem; transition: transform 160ms ease; }
.arcade-notices[open] summary svg:last-child { transform: rotate(180deg); }
.arcade-notices-content { max-width: 46rem; padding: 0.75rem 0.25rem; font-size: 0.8rem; line-height: 1.6; }
.arcade-notices-content p { margin: 0 0 0.45rem; }
.arcade-notices-content ul { display: flex; flex-wrap: wrap; gap: 0.25rem 1.2rem; margin: 0 0 0.45rem; padding-left: 1.1rem; }
.arcade-notices-content a { color: var(--arcade-accent); text-decoration: underline; text-underline-offset: 0.15em; }
.arcade-notice-file { display: inline-block; }
.arcade-game-toolbar { display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; gap: 1rem; margin-bottom: 1rem; }
.arcade-back-button { justify-self: start; padding: 0.55rem 0.8rem; }
.arcade-current-game { display: flex; align-items: center; gap: 0.65rem; }
.arcade-current-game h2 { margin: 0; font-size: 1.2rem; }
.arcade-current-record { display: flex; align-items: baseline; justify-self: end; gap: 0.55rem; color: var(--arcade-muted); font-size: 0.8rem; }
.arcade-current-record strong { color: var(--arcade-text); font-size: 1rem; font-variant-numeric: tabular-nums; }
.arcade-game-stage { min-width: 0; padding: 0; }
.arcade-view-enter-active, .arcade-view-leave-active { transition: opacity 160ms ease, transform 160ms ease; }
.arcade-view-enter-from { opacity: 0; transform: translateY(8px); }
.arcade-view-leave-to { opacity: 0; transform: translateY(-5px); }
@keyframes arcade-arrive { from { opacity: 0; transform: translateY(10px); } to { opacity: 1; transform: translateY(0); } }

@media (max-width: 767px) {
  .arcade-page { min-height: 100vh; padding: 1rem 0.9rem 2rem; }
  .arcade-header { align-items: flex-start; gap: 0.75rem; margin-bottom: 1.75rem; }
  .arcade-brand { gap: 0.7rem; }
  .arcade-brand-mark { width: 2.75rem; height: 2.75rem; border-radius: 0.85rem; }
  .arcade-subtitle { max-width: 32ch; font-size: 0.84rem; }
  .arcade-theme-toggle { min-width: 2.75rem; padding: 0.6rem; }
  .arcade-theme-toggle span { display: none; }
  .arcade-game-grid { grid-template-columns: 1fr; gap: 0.8rem; }
  .arcade-card-art { min-height: 8.5rem; }
  .arcade-card-content { padding: 0.9rem; }
  .arcade-section-heading h2 { font-size: 1.2rem; }
  .arcade-game-toolbar { grid-template-columns: 1fr auto; }
  .arcade-current-game { grid-column: 1 / -1; grid-row: 1; }
  .arcade-back-button { grid-column: 1; grid-row: 2; }
  .arcade-current-record { grid-column: 2; grid-row: 2; }
  .arcade-game-stage { padding: 0; }
}

@media (min-width: 768px) and (max-width: 1023px) {
  .arcade-page { padding-inline: 1.5rem; }
  .arcade-card-art { min-height: 8.5rem; }
}

@media (prefers-reduced-motion: reduce) {
  .arcade-page, .arcade-theme-toggle, .arcade-back-button, .arcade-play-button, .arcade-notices summary svg:last-child,
  .arcade-view-enter-active, .arcade-view-leave-active { transition-duration: 0.01ms; }
  .arcade-game-card { animation: none; }
  .arcade-view-enter-from, .arcade-view-leave-to { transform: none; }
}

@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) {
  .arcade-brand-mark, .arcade-theme-toggle, .arcade-game-card, .arcade-card-icon, .arcade-play-button,
  .arcade-notices summary { background-color: var(--arcade-panel-strong); }
}
</style>
