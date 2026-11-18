<template>
  <div class="gateway-public prism-surface not-found-page">
    <PublicGatewayHeader
      :site-name="siteName"
      :site-logo="siteLogo"
      :is-dark="isDark"
      theme-test-id="not-found-theme-toggle"
      @toggle-theme="toggleTheme"
    />

    <main class="not-found-main" aria-labelledby="not-found-title">
      <div class="not-found-layout">
        <div class="not-found-art" aria-hidden="true">
          <svg viewBox="0 0 560 360" fill="none" focusable="false">
            <defs>
              <linearGradient :id="digitGradientId" x1="280" y1="74" x2="280" y2="286" gradientUnits="userSpaceOnUse">
                <stop stop-color="var(--prism-primary)" stop-opacity=".28" />
                <stop offset=".48" stop-color="var(--prism-primary)" stop-opacity=".8" />
                <stop offset="1" stop-color="var(--prism-primary)" stop-opacity=".38" />
              </linearGradient>
              <linearGradient :id="glassGradientId" x1="220" y1="88" x2="340" y2="272" gradientUnits="userSpaceOnUse">
                <stop stop-color="var(--prism-highlight)" />
                <stop offset=".55" stop-color="var(--prism-soft)" stop-opacity=".65" />
                <stop offset="1" stop-color="var(--prism-primary)" stop-opacity=".08" />
              </linearGradient>
              <linearGradient :id="edgeGradientId" x1="70" y1="78" x2="480" y2="272" gradientUnits="userSpaceOnUse">
                <stop stop-color="var(--prism-highlight)" />
                <stop offset="1" stop-color="var(--prism-primary)" stop-opacity=".22" />
              </linearGradient>
            </defs>

            <ellipse cx="280" cy="316" rx="178" ry="15" fill="var(--prism-soft)" />
            <path d="M32 176h36m424 0h36M280 28v24m0 240v24" stroke="var(--prism-border)" stroke-width="1.5" stroke-linecap="round" />
            <circle cx="32" cy="176" r="4" fill="var(--prism-panel)" stroke="var(--prism-border)" stroke-width="1.5" />
            <circle cx="528" cy="176" r="4" fill="var(--prism-panel)" stroke="var(--prism-border)" stroke-width="1.5" />

            <g class="not-found-digits" stroke-linecap="round" stroke-linejoin="round">
              <path d="M144 88 70 202h96M144 88v184" :stroke="`url(#${digitGradientId})`" stroke-width="28" />
              <rect x="220" y="88" width="120" height="184" rx="60" :fill="`url(#${glassGradientId})`" :stroke="`url(#${digitGradientId})`" stroke-width="28" />
              <path d="M458 88 384 202h96M458 88v184" :stroke="`url(#${digitGradientId})`" stroke-width="28" />
              <path d="m134 88-74 114h96m-22-114v184" :stroke="`url(#${edgeGradientId})`" stroke-width="1.5" />
              <rect x="210" y="78" width="120" height="184" rx="60" :stroke="`url(#${edgeGradientId})`" stroke-width="1.5" />
              <path d="m448 88-74 114h96m-22-114v184" :stroke="`url(#${edgeGradientId})`" stroke-width="1.5" />
            </g>

            <g class="not-found-compass" stroke="var(--prism-link)" stroke-width="1.5">
              <circle cx="280" cy="180" r="27" />
              <path d="m290 170-6 14-14 6 6-14 14-6Z" fill="var(--prism-soft)" stroke-linejoin="round" />
              <path d="M280 146v-5m0 78v-5m-34-34h-5m78 0h-5" stroke-linecap="round" />
            </g>
          </svg>
        </div>

        <section class="not-found-content">
          <p class="not-found-status">
            <Icon name="compass" size="sm" aria-hidden="true" />
            <span>HTTP 404</span>
          </p>
          <h1 id="not-found-title">{{ t('errors.pageNotFound') }}</h1>
          <p class="not-found-description">{{ t('errors.pageNotFoundDescription') }}</p>
          <div class="not-found-actions">
            <router-link to="/dashboard" class="prism-button not-found-primary">
              <Icon name="grid" size="md" aria-hidden="true" />
              {{ t('errors.notFoundDashboard') }}
              <Icon name="arrowRight" size="sm" class="not-found-action-arrow" aria-hidden="true" />
            </router-link>
            <button type="button" class="prism-button prism-button-secondary" @click="goBack">
              <Icon name="arrowLeft" size="md" aria-hidden="true" />
              {{ t('errors.notFoundGoBack') }}
            </button>
          </div>
        </section>
      </div>
    </main>

    <footer class="not-found-footer">
      <span class="not-found-footer-brand">{{ siteName }} <span aria-hidden="true">/</span> 404</span>
      <div class="not-found-help">
        <span>{{ t('errors.notFoundNeedHelp') }}</span>
        <details class="not-found-support">
          <summary>
            {{ t('common.contactSupport') }}
            <Icon name="chevronDown" size="xs" aria-hidden="true" />
          </summary>
          <div class="not-found-support-content">
            <p class="not-found-support-title">{{ t('common.contactSupport') }}</p>
            <p>{{ appStore.contactInfo || t('errors.notFoundSupportFallback') }}</p>
          </div>
        </details>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import PublicGatewayHeader from '@/components/layout/PublicGatewayHeader.vue'
import { useThemeMode } from '@/composables/useThemeMode'
import { brand } from '@/config/brand'
import { useAppStore } from '@/stores'
import { toggleThemeWithTransition } from '@/utils/themeTransition'
import { sanitizeUrl } from '@/utils/url'
import '@/styles/prism.css'
import '@/styles/public-gateway.css'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const isDark = useThemeMode()
const siteName = computed(() => appStore.siteName || brand.name)
const siteLogo = computed(() =>
  sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }) || brand.logo
)
const artId = useId()
const digitGradientId = `${artId}-digit`
const glassGradientId = `${artId}-glass`
const edgeGradientId = `${artId}-edge`

function toggleTheme(event: MouseEvent): void {
  toggleThemeWithTransition(isDark.value, event)
}

function goBack(): void {
  router.back()
}
</script>

<style scoped>
.not-found-page {
  display: grid;
  min-height: 100vh;
  min-height: 100dvh;
  grid-template-rows: auto 1fr auto;
  gap: 24px;
  padding: 22px clamp(20px, 3vw, 48px) max(22px, env(safe-area-inset-bottom));
  background: var(--prism-bg);
}

.not-found-main {
  display: grid;
  width: min(1320px, 100%);
  min-width: 0;
  align-items: center;
  margin-inline: auto;
  padding-block: clamp(32px, 7vh, 80px);
}

.not-found-layout {
  display: grid;
  width: min(1056px, 100%);
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
  align-items: center;
  gap: clamp(28px, 4vw, 64px);
  margin-inline: auto;
}

.not-found-art {
  min-width: 0;
  animation: not-found-enter 440ms var(--ease-enter, ease-out) both;
}

.not-found-art > svg {
  display: block;
  width: 100%;
  height: auto;
}

.not-found-compass {
  transform-origin: 280px 180px;
  transition: transform 240ms ease;
}

.not-found-content {
  min-width: 0;
  animation: not-found-enter 280ms var(--ease-enter, ease-out) both;
}

.not-found-status {
  display: inline-flex;
  min-height: 30px;
  align-items: center;
  gap: 8px;
  padding: 5px 10px;
  border: 1px solid var(--prism-border);
  border-radius: 8px;
  background: var(--prism-panel);
  box-shadow: inset 0 1px 0 var(--prism-highlight);
  color: var(--prism-link);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
}

.not-found-content h1 {
  margin-top: 20px;
  color: var(--prism-text);
  font-size: clamp(26px, 2.5vw, 36px);
  font-weight: 650;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.not-found-description {
  max-width: 400px;
  margin-top: 14px;
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.9;
  overflow-wrap: anywhere;
}

.not-found-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 28px;
}

.not-found-actions .prism-button {
  min-height: 44px;
  padding: 11px 16px;
  border-radius: 11px;
  font-weight: 550;
}

.not-found-action-arrow {
  transition: transform 180ms ease;
}

.not-found-footer {
  display: flex;
  width: min(1320px, 100%);
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  gap: 12px 24px;
  margin-inline: auto;
  padding-top: 16px;
  border-top: 1px solid var(--prism-border);
  color: var(--prism-muted);
  font-size: 12px;
  line-height: 1.6;
}

.not-found-footer-brand {
  min-width: 0;
  overflow-wrap: anywhere;
}

.not-found-footer-brand > span {
  margin-inline: 8px;
}

.not-found-help {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 10px;
}

.not-found-support {
  position: relative;
}

.not-found-support > summary {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  gap: 4px;
  border-radius: 6px;
  color: var(--prism-link);
  cursor: pointer;
  list-style: none;
}

.not-found-support > summary::-webkit-details-marker {
  display: none;
}

.not-found-support > summary > svg {
  transition: transform 180ms ease;
}

.not-found-support[open] > summary > svg {
  transform: rotate(180deg);
}

.not-found-support-content {
  position: absolute;
  right: 0;
  bottom: calc(100% + 12px);
  z-index: 50;
  width: min(320px, calc(100vw - 40px));
  max-height: min(240px, 45vh);
  overflow: auto;
  padding: 16px;
  border: 1px solid var(--prism-border);
  border-radius: 12px;
  background: var(--prism-panel);
  box-shadow: 0 12px 32px -16px var(--prism-shadow-color);
  color: var(--prism-body);
  font-size: 13px;
  line-height: 1.8;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.not-found-support-title {
  margin-bottom: 6px;
  color: var(--prism-text);
  font-weight: 600;
}

@keyframes not-found-enter {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@media (hover: hover) and (pointer: fine) {
  .not-found-art:hover .not-found-compass {
    transform: rotate(12deg);
  }

  .not-found-primary:hover .not-found-action-arrow {
    transform: translateX(2px);
  }
}

@media (pointer: coarse) {
  .not-found-support > summary {
    min-height: 44px;
  }
}

@media (max-width: 767px) {
  .not-found-page {
    gap: 16px;
    padding: 16px 20px max(16px, env(safe-area-inset-bottom));
  }

  .not-found-main {
    padding-block: 24px 40px;
  }

  .not-found-layout {
    max-width: 480px;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }

  .not-found-art {
    width: min(400px, 100%);
    margin-inline: auto;
  }

  .not-found-content {
    text-align: center;
  }

  .not-found-description {
    margin-inline: auto;
  }

  .not-found-actions {
    justify-content: center;
  }

  .not-found-footer {
    position: relative;
    flex-wrap: wrap;
    justify-content: center;
    text-align: center;
  }

  .not-found-support {
    position: static;
  }

  .not-found-support-content {
    right: auto;
    left: 50%;
    text-align: left;
    transform: translateX(-50%);
  }
}

@media (max-width: 479px) {
  .not-found-layout {
    gap: 4px;
  }

  .not-found-art {
    max-width: 320px;
  }

  .not-found-actions {
    flex-direction: column;
  }

  .not-found-footer-brand {
    width: 100%;
  }
}

@media (prefers-reduced-motion: reduce) {
  .not-found-art,
  .not-found-content {
    animation: none;
  }

  .not-found-compass,
  .not-found-action-arrow,
  .not-found-support > summary > svg {
    transition: none;
  }

  .not-found-art:hover .not-found-compass,
  .not-found-primary:hover .not-found-action-arrow {
    transform: none;
  }
}

@media (forced-colors: active) {
  .not-found-status,
  .not-found-support-content {
    border-color: CanvasText;
    box-shadow: none;
  }

  .not-found-digits > *,
  .not-found-compass {
    stroke: CanvasText;
  }

  .not-found-digits > rect {
    fill: Canvas;
  }
}
</style>
