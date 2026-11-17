<template>
  <AppLayout>
    <div class="console-data-page recharge-page-layout">
      <header class="console-data-heading">
        <div>
          <h1 class="console-data-title">{{ t('recharge.title') }}</h1>
          <p class="console-data-description">{{ t('recharge.description') }}</p>
        </div>
      </header>
      <div class="card flex-1 min-h-0 overflow-hidden">
        <div v-if="loading" class="flex h-full items-center justify-center py-12">
          <div
            class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
          ></div>
        </div>

        <div
          v-else-if="!rechargeEnabled"
          class="flex h-full items-center justify-center p-10 text-center"
        >
          <div class="max-w-md">
            <div
              class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700"
            >
              <Icon name="creditCard" size="lg" class="text-gray-400" />
            </div>
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('recharge.notEnabledTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ t('recharge.notEnabledDesc') }}
            </p>
          </div>
        </div>

        <div
          v-else-if="!isValidUrl"
          class="flex h-full items-center justify-center p-10 text-center"
        >
          <div class="max-w-md">
            <div
              class="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700"
            >
              <Icon name="link" size="lg" class="text-gray-400" />
            </div>
            <h3 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('recharge.notConfiguredTitle') }}
            </h3>
            <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
              {{ t('recharge.notConfiguredDesc') }}
            </p>
          </div>
        </div>

        <div v-else class="recharge-embed-shell">
          <a
            :href="embeddedUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-secondary btn-sm recharge-open-fab"
          >
            <Icon name="externalLink" size="sm" class="mr-1.5" :stroke-width="2" />
            {{ t('recharge.openInNewTab') }}
          </a>
          <iframe
            :src="embeddedUrl"
            class="recharge-embed-frame"
            allowfullscreen
            :title="t('recharge.title')"
          ></iframe>
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/console-data-pages.css'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { buildEmbeddedUrl, detectTheme } from '@/utils/embedded-url'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const loading = ref(false)
const pageTheme = ref<'light' | 'dark'>('light')
let themeObserver: MutationObserver | null = null

const rechargeEnabled = computed(() => {
  return appStore.cachedPublicSettings?.purchase_subscription_enabled ?? false
})

const configuredUrl = computed(() => {
  return (appStore.cachedPublicSettings?.purchase_subscription_url || '').trim()
})

const embeddedUrl = computed(() => {
  return buildEmbeddedUrl(
    configuredUrl.value,
    authStore.user?.id,
    authStore.token,
    pageTheme.value,
    locale.value,
  )
})

const isValidUrl = computed(() => {
  const url = embeddedUrl.value
  return url.startsWith('http://') || url.startsWith('https://')
})

onMounted(async () => {
  pageTheme.value = detectTheme()

  if (typeof document !== 'undefined') {
    themeObserver = new MutationObserver(() => {
      pageTheme.value = detectTheme()
    })
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    })
  }

  if (appStore.publicSettingsLoaded) return
  loading.value = true
  try {
    await appStore.fetchPublicSettings()
  } finally {
    loading.value = false
  }
})

onUnmounted(() => {
  if (themeObserver) {
    themeObserver.disconnect()
    themeObserver = null
  }
})
</script>

<style scoped>

.recharge-page-layout { display: flex; min-width: 0; flex-direction: column; gap: 20px; height: calc(100vh - 64px - 4rem); height: calc(100dvh - 64px - 4rem); min-height: 480px; }
.recharge-page-layout > header { flex-shrink: 0; }
.recharge-page-layout > .card { min-width: 0; border: 1px solid var(--color-border); border-radius: 18px; background: var(--color-surface); box-shadow: var(--shadow-xs); }
.recharge-embed-shell { position: relative; height: 100%; width: 100%; overflow: hidden; border-radius: inherit; background: var(--color-surface); }
.recharge-open-fab { position: absolute; top: 12px; right: 12px; z-index: 10; min-height: 36px; border-color: var(--glass-border); background: var(--color-surface-overlay); box-shadow: var(--shadow-sm); }
.recharge-embed-frame { display: block; width: 100%; height: 100%; border: 0; background: transparent; }
@supports ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))) { .recharge-open-fab { background: var(--glass-bg-strong); -webkit-backdrop-filter: blur(12px); backdrop-filter: blur(12px); } }
@media (max-width: 640px) { .recharge-page-layout { height: calc(100vh - 64px - 2rem); height: calc(100dvh - 64px - 2rem); gap: 16px; } }
@media (pointer: coarse) { .recharge-open-fab { min-height: 44px; } }
@media (prefers-reduced-motion: reduce) { .recharge-open-fab { transition: none; } }
@media (forced-colors: active) { .recharge-open-fab { border: 1px solid ButtonText; background: Canvas; } }

</style>
