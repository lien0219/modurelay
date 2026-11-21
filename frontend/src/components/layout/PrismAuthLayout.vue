<template>
  <div class="gateway-public prism-surface prism-auth">
    <AuthRippleBackground :is-dark="isDark" />
    <PublicGatewayHeader
      :site-name="siteName"
      :site-logo="siteLogo || brand.logo"
      :site-subtitle="siteSubtitle"
      :is-dark="isDark"
      theme-test-id="auth-theme-toggle"
      @toggle-theme="toggleTheme"
    />

    <main class="prism-auth-stage">
      <div class="prism-auth-main prism-glass">
        <section class="prism-auth-story" aria-labelledby="prism-auth-title">
          <span class="prism-auth-eyebrow">
            <i aria-hidden="true"></i>
            {{ t('auth.heroEyebrow') }}
          </span>
          <h1 id="prism-auth-title">
            <span>{{ t('auth.heroTitleLead').replace(/[，,。.!！?？;；:：]+$/u, '') }}</span>
            <strong>{{ t('auth.heroTitleAccent') }}</strong>
          </h1>
          <p class="prism-auth-description">{{ t('auth.heroDescription') }}</p>
          <div class="prism-auth-capabilities">
            <span v-for="(capability, index) in capabilities" :key="capability">
              <Icon
                :name="(['link', 'sync', 'chart', 'checkCircle'] as const)[index]"
                size="sm"
                aria-hidden="true"
              />
              {{ capability }}
            </span>
          </div>
          <div class="prism-auth-art">
            <AuthAccessVisual
              :name="siteName"
              :logo="siteLogo || brand.logo"
              :core-label="t('auth.routerCore')"
            />
          </div>
          <div class="prism-auth-providers">
            <span class="prism-auth-provider-label">UPSTREAM</span>
            <span>
              <small>GPT</small>
              OpenAI
            </span>
            <span>
              <small>CL</small>
              Anthropic
            </span>
            <span>
              <small>GE</small>
              Gemini
            </span>
            <span>
              <small>DS</small>
              DeepSeek
            </span>
          </div>
        </section>

        <section class="prism-auth-focus" :aria-label="t('auth.gatewayConsole')">
          <div class="prism-auth-card">
            <div class="prism-auth-card-top">
              <span class="prism-auth-card-symbol" aria-hidden="true">
                <Icon name="grid" size="md" />
              </span>
              <span>{{ t('auth.gatewayConsole') }}</span>
              <span class="prism-auth-card-line" aria-hidden="true"></span>
              <Icon name="lock" size="sm" class="prism-auth-card-lock" aria-hidden="true" />
            </div>
            <div class="prism-auth-form-content"><slot /></div>
            <div v-if="$slots.footer" class="prism-auth-footer"><slot name="footer" /></div>
          </div>
        </section>
      </div>
    </main>
    <p class="prism-auth-copyright">
      &copy; {{ currentYear }} {{ siteName }} &middot; Secure AI Gateway
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import { useAppStore } from '@/stores'
import { useThemeMode } from '@/composables/useThemeMode'
import PublicGatewayHeader from '@/components/layout/PublicGatewayHeader.vue'
import AuthAccessVisual from '@/components/auth/AuthAccessVisual.vue'
import Icon from '@/components/icons/Icon.vue'
import { toggleThemeWithTransition } from '@/utils/themeTransition'
import { sanitizeUrl } from '@/utils/url'
import '@/styles/prism.css'
import '@/styles/public-gateway.css'

// The optional scene must never turn an unavailable asset into an auth error.
const AuthRippleBackground = defineAsyncComponent<Component>(() =>
  import('@/components/auth/AuthRippleBackground.vue')
    .then(module => module.default)
    .catch(() => ({ render: () => null }))
)
const { t } = useI18n()
const appStore = useAppStore()
const isDark = useThemeMode()
const siteName = computed(() => appStore.siteName || brand.name)
const siteLogo = computed(() =>
  sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true })
)
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || brand.slogan)
const currentYear = new Date().getFullYear()
const capabilities = computed(() => [
  t('auth.capabilityRouting'),
  t('auth.capabilityBalancing'),
  t('auth.capabilityMetering'),
  t('auth.capabilityAvailability')
])
function toggleTheme(event: MouseEvent) {
  toggleThemeWithTransition(isDark.value, event)
}
onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
.prism-auth {
  position: relative;
  display: grid;
  min-height: 100vh;
  min-height: 100dvh;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto 1fr auto;
  padding: 22px clamp(20px, 3vw, 48px) 24px;
  isolation: isolate;
}
.prism-auth::before {
  position: fixed;
  z-index: -1;
  inset: 0;
  background: radial-gradient(ellipse at 18% 54%, color-mix(in srgb, var(--prism-primary) 5%, transparent), transparent 48%);
  content: '';
  pointer-events: none;
}
.prism-auth-stage {
  position: relative;
  z-index: 1;
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: center;
  padding-block: clamp(24px, 4vh, 44px);
}
.prism-auth-main {
  position: relative;
  display: grid;
  width: min(1080px, 100%);
  grid-template-columns: minmax(0, .96fr) minmax(0, 1.04fr);
  align-items: stretch;
  margin-inline: auto;
  border-radius: 28px;
  animation: auth-surface-enter 240ms ease-out both;
}
.prism-auth-story {
  display: flex;
  min-width: 0;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  padding: clamp(28px, 3.2vw, 42px);
  border-right: 1px solid var(--prism-border);
  border-radius: 28px 0 0 28px;
  background: color-mix(in srgb, var(--prism-soft) 48%, transparent);
}
.prism-auth-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: var(--prism-link);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.5;
}
.prism-auth-eyebrow i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--prism-mint);
}
.prism-auth-story h1 {
  display: grid;
  gap: 5px;
  margin-top: 22px;
  font-size: clamp(30px, 2.6vw, 37px);
  font-weight: 600;
  line-height: 1.34;
  letter-spacing: -.04em;
  text-wrap: balance;
}
.prism-auth-story h1 strong { color: var(--prism-primary); font-weight: inherit; }
.prism-auth-description {
  max-width: 500px;
  margin-top: 16px;
  color: var(--prism-body);
  font-size: 14px;
  line-height: 1.9;
}
.prism-auth-capabilities {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  width: 100%;
  gap: 12px 16px;
  margin-top: 20px;
}
.prism-auth-capabilities span {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--prism-body);
  font-size: 12px;
  line-height: 1.6;
}
.prism-auth-capabilities svg { flex-shrink: 0; color: var(--prism-mint-ink); }
.prism-auth-art { width: min(320px, 100%); margin: 18px auto; }
.prism-auth-providers {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  width: 100%;
  gap: 10px 16px;
  margin-top: 0;
  padding-top: 18px;
  border-top: 1px solid var(--prism-border);
  color: var(--prism-body);
  font-size: 11px;
  font-weight: 550;
}
.prism-auth-providers .prism-auth-provider-label {
  width: 100%;
  color: var(--prism-muted);
  font: 10px/1.5 ui-monospace, monospace;
  letter-spacing: .06em;
}
.prism-auth-providers > span:not(.prism-auth-provider-label) { display: inline-flex; align-items: center; gap: 5px; }
.prism-auth-providers small { color: var(--prism-muted); font: 9px/1.5 ui-monospace, monospace; }
.prism-auth-focus {
  display: flex;
  min-width: 0;
  width: 100%;
  align-items: center;
  padding: clamp(28px, 3.2vw, 42px);
  border-radius: 0 28px 28px 0;
  background: color-mix(in srgb, var(--prism-panel) 62%, transparent);
}
.prism-auth-card { position: relative; width: 100%; max-width: 440px; margin-inline: auto; }
.prism-auth-card-top { position: relative; display: flex; align-items: center; gap: 10px; margin-bottom: 25px; color: var(--prism-muted); font-size: 11px; }
.prism-auth-card-symbol {
  display: grid;
  width: 32px;
  height: 32px;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid color-mix(in srgb, var(--prism-primary) 18%, var(--prism-border));
  border-radius: 10px;
  color: var(--prism-link);
  background: color-mix(in srgb, var(--prism-primary) 5%, var(--prism-panel));
}
.prism-auth-card-line { min-width: 0; height: 1px; flex: 1; margin-left: 8px; background: var(--prism-border); }
.prism-auth-card-lock { flex-shrink: 0; opacity: .7; }
.prism-auth-form-content { position: relative; min-width: 0; }
.prism-auth-footer { position: relative; margin-top: 25px; padding-top: 21px; border-top: 1px solid var(--prism-border); color: var(--prism-muted); font-size: 13px; line-height: 1.8; text-align: center; }
.prism-auth-copyright { position: relative; z-index: 1; min-width: 0; margin: 0; color: var(--prism-muted); font-size: 11px; line-height: 1.6; text-align: center; overflow-wrap: anywhere; }
:deep(.auth-page), :deep(.auth-form) { min-width: 0; }
:deep(.auth-page-heading) { max-width: 100%; padding: 0; text-align: left; }
:deep(.auth-page-heading::before) { display: none; }
:deep(.auth-page-title) { color: var(--prism-text); font-size: clamp(26px, 2.4vw, 30px); font-weight: 600; line-height: 1.4; letter-spacing: -.035em; text-wrap: balance; }
:deep(.auth-page-subtitle) { margin-top: 8px; color: var(--prism-body); font-size: 13px; line-height: 1.8; }
:deep(.auth-page-title), :deep(.auth-page-subtitle) { overflow-wrap: anywhere; }
:deep(.input-label) { display: block; margin-bottom: 8px; color: var(--prism-body); font-size: 13px; font-weight: 550; }
:deep(.auth-input-wrap) { position: relative; }
:deep(.auth-input-wrap .input) {
  min-height: 47px;
  border: 1px solid var(--prism-border);
  border-radius: 12px;
  color: var(--prism-text);
  background: var(--prism-panel);
  box-shadow: inset 0 1px 0 var(--prism-highlight);
  font-size: 14px;
  transition: border-color 160ms ease, box-shadow 160ms ease, background-color 160ms ease;
}
:deep(.auth-input-wrap .input::placeholder) { color: var(--prism-muted); opacity: .85; }
:deep(.auth-input-wrap .input:hover:not(:disabled):not(:focus)) { border-color: color-mix(in srgb, var(--prism-primary) 45%, var(--prism-border)); }
:deep(.auth-input-wrap .input:focus) { outline: none; border-color: var(--prism-primary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--prism-primary) 17%, transparent); }
:deep(.auth-input-wrap .input.input-error), :deep(.auth-input-wrap .input[aria-invalid='true']) { border-color: var(--color-danger); }
:deep(.auth-input-wrap .input.input-error:focus), :deep(.auth-input-wrap .input[aria-invalid='true']:focus) { box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-danger) 14%, transparent); }
:deep(.auth-input-wrap .input:disabled) { opacity: .65; cursor: not-allowed; }
:deep(.auth-input-icon) { color: var(--prism-muted); transition: color 160ms ease; }
:deep(.auth-input-wrap:focus-within .auth-input-icon) { color: var(--prism-primary); }
:deep(.auth-password-toggle) { display: inline-flex; min-width: 44px; align-items: center; justify-content: center; border-radius: 0 12px 12px 0; color: var(--prism-muted); transition: color 160ms ease, background-color 160ms ease; }
:deep(.auth-password-toggle:hover:not(:disabled)) { color: var(--prism-link); background: color-mix(in srgb, var(--prism-primary) 6%, transparent); }
:deep(.auth-password-toggle:disabled) { opacity: .5; cursor: not-allowed; }
:deep(.input-hint) { color: var(--prism-muted); font-size: 12px; line-height: 1.7; }
:deep(.auth-submit) {
  min-height: 48px;
  height: auto;
  padding-block: 12px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--prism-on-primary);
  background: var(--prism-action);
  background-image: none;
  box-shadow: inset 0 1px 0 var(--prism-highlight), 0 8px 18px -14px var(--prism-shadow-color);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.5;
  white-space: normal;
  transition: background-color 160ms ease, transform 160ms ease;
}
:deep(.auth-submit:hover:not(:disabled)) { background: var(--prism-primary-hover); transform: translateY(-1px); }
:deep(.auth-submit:disabled) { opacity: .55; cursor: not-allowed; }
:deep(.auth-submit .text-white) { color: inherit; }
:deep(.auth-submit svg) { flex-shrink: 0; }
:deep(.btn-secondary) { min-height: 46px; height: auto; padding-block: 11px; border: 1px solid var(--prism-border); border-radius: 12px; color: var(--prism-body); background: var(--prism-panel); font-size: 13px; line-height: 1.5; white-space: normal; box-shadow: inset 0 1px 0 var(--prism-highlight); }
:deep(.btn-secondary:hover:not(:disabled)) { border-color: color-mix(in srgb, var(--prism-primary) 45%, var(--prism-border)); background: var(--prism-soft); }
:deep(.btn-secondary svg) { flex-shrink: 0; }
:deep(.auth-link) { display: inline-flex; min-height: 28px; align-items: center; color: var(--prism-link); font-weight: 600; text-underline-offset: 4px; }
:deep(.auth-link:hover) { text-decoration: underline; }
:deep(.auth-divider-line) { background: var(--prism-border); }
:deep(.auth-divider-label) { color: var(--prism-muted); }
:deep(.auth-input-wrap .input.border-green-500) { border-color: var(--color-success); }
:deep(.auth-input-wrap .input.border-red-500) { border-color: var(--color-danger); }
@media (max-width: 1100px) {
  .prism-auth-main { grid-template-columns: minmax(0, .95fr) minmax(365px, 1.05fr); }
  .prism-auth-story, .prism-auth-focus { padding: 32px 28px; }
  .prism-auth-story h1 { font-size: 32px; }
}
@media (max-width: 880px) {
  .prism-auth { padding: 20px 24px 26px; }
  .prism-auth-stage { padding-block: 24px; }
  .prism-auth-main { width: min(560px, 100%); grid-template-columns: 1fr; }
  .prism-auth-focus { order: -1; padding: 32px; border-radius: 28px 28px 0 0; }
  .prism-auth-story { padding: 28px 32px; border-top: 1px solid var(--prism-border); border-right: 0; border-radius: 0 0 28px 28px; }
  .prism-auth-story h1 { display: block; margin-top: 16px; font-size: 28px; line-height: 1.6; }
  .prism-auth-story h1 strong { margin-left: 5px; }
  .prism-auth-description { max-width: 100%; margin-top: 14px; font-size: 13px; }
  .prism-auth-art { width: min(300px, 100%); margin-block: 18px; }
  .prism-auth-capabilities { margin-block: 20px 0; gap: 12px; }
  .prism-auth-providers { gap: 12px 20px; padding-top: 18px; }
}
@media (max-width: 520px) {
  .prism-auth { padding: 14px 14px 28px; }
  .prism-auth-stage { padding-block: 20px; }
  .prism-auth-main { border-radius: 24px; }
  .prism-auth-focus { padding: 26px 22px; border-radius: 24px 24px 0 0; }
  .prism-auth-card-top { margin-bottom: 24px; }
  :deep(.auth-input-wrap .input) { min-height: 49px; font-size: 16px; }
  :deep(.auth-page-title) { font-size: 27px; }
  .prism-auth-copyright { font-size: 10px; }
  .prism-auth-story { padding: 25px 22px; border-radius: 0 0 24px 24px; }
  .prism-auth-story h1 { font-size: 26px; }
}
@keyframes auth-surface-enter {
  from { opacity: .72; transform: translateY(8px); }
  to { opacity: 1; transform: translateY(0); }
}
@media (prefers-reduced-motion: reduce) {
  .prism-auth-main { animation: none; }
  :deep(.auth-submit:hover:not(:disabled)) { transform: none; }
}
</style>
