<template>
  <header class="gateway-header prism-glass">
    <RouterLink to="/home" class="prism-brand gateway-header-brand">
      <span class="prism-brand-mark"><img :src="siteLogo || brand.logo" :alt="siteName" /></span>
      <span class="gateway-header-brand-copy">
        <strong>{{ siteName }}</strong>
        <span v-if="siteSubtitle" class="gateway-header-subtitle">{{ siteSubtitle }}</span>
      </span>
    </RouterLink>

    <nav class="gateway-header-nav" :aria-label="t('auth.gatewayConsole')">
      <RouterLink to="/home" class="gateway-nav-link">
        <Icon name="arrowLeft" size="sm" aria-hidden="true" />
        {{ t('nav.home') }}
      </RouterLink>
      <RouterLink to="/key-usage" class="gateway-nav-link">
        <Icon name="chart" size="sm" aria-hidden="true" />
        {{ t('keyUsage.title') }}
      </RouterLink>
      <a
        v-if="safeDocsUrl"
        :href="safeDocsUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="gateway-nav-link gateway-doc-link"
      >
        {{ t('home.viewDocs') }}
        <Icon name="externalLink" size="xs" aria-hidden="true" />
      </a>
    </nav>

    <div class="gateway-header-tools">
      <LocaleSwitcher />
      <button
        type="button"
        class="prism-icon-button gateway-theme-toggle"
        :data-testid="themeTestId"
        :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
        :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
        :aria-pressed="isDark"
        @click="$emit('toggleTheme', $event)"
      >
        <Icon :name="isDark ? 'sun' : 'moon'" size="md" aria-hidden="true" />
      </button>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { brand } from '@/config/brand'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'

const props = withDefaults(
  defineProps<{
    siteName: string
    siteLogo?: string
    siteSubtitle?: string
    isDark: boolean
    themeTestId?: string
    docsUrl?: string
  }>(),
  {
    siteLogo: '',
    siteSubtitle: '',
    themeTestId: 'public-theme-toggle',
    docsUrl: ''
  }
)
defineEmits<{ toggleTheme: [event: MouseEvent] }>()
const { t } = useI18n()
const safeDocsUrl = computed(() => sanitizeUrl(props.docsUrl, { allowRelative: true }))
</script>
