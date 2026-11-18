<template>
  <header class="plaza-nav">
    <div class="plaza-nav__inner">
      <RouterLink to="/home" class="plaza-nav__brand" :title="siteName">
        <span class="plaza-nav__mark">
          <img :src="siteLogo || brand.logo" :alt="siteName" width="36" height="36" />
        </span>
        <span class="plaza-nav__name">{{ siteName }}</span>
      </RouterLink>

      <nav class="plaza-nav__actions" :aria-label="t('modelPlaza.title')">
        <RouterLink to="/home" class="plaza-nav__home" :aria-label="t('nav.home')" :title="t('nav.home')">
          <Icon name="arrowLeft" size="sm" aria-hidden="true" />
          <span>{{ t('nav.home') }}</span>
        </RouterLink>
        <button
          type="button"
          class="plaza-nav__theme"
          data-testid="plaza-theme-toggle"
          :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          :aria-pressed="isDark"
          @click="toggleThemeWithTransition(isDark, $event)"
        >
          <Icon :name="isDark ? 'sun' : 'moon'" size="md" aria-hidden="true" />
        </button>
        <RouterLink
          :to="isAuthenticated ? backTarget : { path: '/login', query: { redirect: '/model-plaza' } }"
          class="plaza-nav__primary"
        >
          {{ isAuthenticated ? t('modelPlaza.nav.backToDashboard') : t('modelPlaza.nav.login') }}
          <Icon name="arrowRight" size="sm" aria-hidden="true" />
        </RouterLink>
      </nav>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import Icon from '@/components/icons/Icon.vue'
import { useThemeMode } from '@/composables/useThemeMode'
import { toggleThemeWithTransition } from '@/utils/themeTransition'
import { sanitizeUrl } from '@/utils/url'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const isDark = useThemeMode()

const settings = computed(() => appStore.cachedPublicSettings)
const siteName = computed(() => settings.value?.site_name || brand.name)
const siteLogo = computed(() =>
  sanitizeUrl(settings.value?.site_logo || '', { allowRelative: true, allowDataUrl: true })
)
const isAuthenticated = computed(() => authStore.isAuthenticated)
const backTarget = computed(() => (authStore.isAdmin ? '/admin/dashboard' : '/dashboard'))
</script>

<style scoped>
.plaza-nav {
  position: sticky;
  top: 0;
  z-index: 30;
  border-bottom: 1px solid var(--glass-border);
  background: var(--glass-fallback-strong);
  box-shadow: inset 0 1px 0 var(--glass-highlight), var(--shadow-xs);
}

.plaza-nav__inner {
  display: flex;
  width: 100%;
  min-width: 0;
  min-height: 76px;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px var(--plaza-page-inset, 24px);
}

.plaza-nav__brand {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
  border-radius: 10px;
  color: var(--color-text-primary);
}

.plaza-nav__mark {
  display: grid;
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  place-items: center;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-surface);
  box-shadow: inset 0 1px 0 var(--glass-highlight);
}

.plaza-nav__mark img { display: block; width: 100%; height: 100%; object-fit: contain; }
.plaza-nav__name { min-width: 0; overflow-wrap: anywhere; font-size: 16px; font-weight: 650; line-height: 1.4; }
.plaza-nav__actions { display: flex; flex-shrink: 0; align-items: center; gap: 10px; }

.plaza-nav__home,
.plaza-nav__theme,
.plaza-nav__primary {
  display: inline-flex;
  min-height: 38px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  border: 1px solid transparent;
  border-radius: 10px;
  font-size: 14px;
  font-weight: 550;
  line-height: 1.5;
  transition: color 160ms ease, background-color 160ms ease, border-color 160ms ease, box-shadow 160ms ease;
}

.plaza-nav__home { padding: 8px 12px; color: var(--color-text-secondary); }
.plaza-nav__theme { width: 38px; color: var(--color-text-secondary); border-color: var(--glass-border); background: var(--color-surface); }
.plaza-nav__primary { padding: 8px 16px; color: var(--color-on-action); background: var(--color-action); box-shadow: inset 0 1px 0 var(--glass-highlight); }
.plaza-nav__actions :deep(svg) { flex-shrink: 0; }
.plaza-nav :is(a, button):focus-visible { outline: 2px solid var(--color-primary); outline-offset: 3px; }
.plaza-nav__primary:active { background: var(--color-action-active); }

@media (hover: hover) {
  .plaza-nav__home:hover,
  .plaza-nav__theme:hover { color: var(--color-text-primary); background: var(--color-surface-soft); border-color: var(--color-border-strong); }
  .plaza-nav__primary:hover { background: var(--color-action-hover); }
}

@supports ((-webkit-backdrop-filter: blur(1px)) or (backdrop-filter: blur(1px))) {
  .plaza-nav { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(18px); backdrop-filter: blur(18px); }
}

@media (max-width: 639px) {
  .plaza-nav__inner { min-height: 68px; flex-wrap: wrap; gap: 10px 12px; padding-block: 12px; }
  .plaza-nav__brand { flex: 1 1 120px; }
  .plaza-nav__mark { width: 36px; height: 36px; border-radius: 10px; }
  .plaza-nav__actions { max-width: 100%; flex-wrap: wrap; gap: 8px; margin-left: auto; }
  .plaza-nav__home { padding-inline: 8px; }
  .plaza-nav__primary { padding-inline: 12px; }
}

@media (pointer: coarse) {
  .plaza-nav__home, .plaza-nav__theme, .plaza-nav__primary { min-height: 44px; }
  .plaza-nav__theme { width: 44px; }
}

@media (max-width: 479px) {
  .plaza-nav__brand { max-width: 100%; flex: 0 1 auto; }
  .plaza-nav__actions { flex-wrap: nowrap; }
  .plaza-nav__home { width: 38px; flex-shrink: 0; padding-inline: 0; }
  .plaza-nav__home span { display: none; }
  .plaza-nav__theme { flex-shrink: 0; }
  .plaza-nav__primary { min-width: 0; }
}

@media (max-width: 479px) and (pointer: coarse) {
  .plaza-nav__home { width: 44px; }
}

@media (prefers-reduced-motion: reduce) {
  .plaza-nav__home, .plaza-nav__theme, .plaza-nav__primary { transition: none; }
}

@media (prefers-reduced-transparency: reduce) {
  .plaza-nav { background: var(--color-surface); -webkit-backdrop-filter: none; backdrop-filter: none; }
}

@media (forced-colors: active) {
  .plaza-nav, .plaza-nav__mark, .plaza-nav__theme, .plaza-nav__primary { border-color: CanvasText; }
}
</style>
