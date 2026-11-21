<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <main class="console-content-page console-model-catalog">
      <header class="console-content-heading">
        <h1>{{ t('modelPlaza.title') }}</h1>
        <p>{{ t('modelPlaza.description') }}</p>
      </header>
      <ModelPlazaContent :response="data" :loading="loading" :error="loadFailed" embedded class="console-model-catalog__content" />
    </main>
  </AppLayout>

  <!-- 独立形态:自带导航条(logo/站名 + 登录/回后台) -->
  <div v-else class="plaza-public">
    <PlazaNavBar />
    <main class="plaza-public-main">
      <ModelPlazaContent :response="data" :loading="loading" :error="loadFailed" />
    </main>
  </div>
</template>

<script setup lang="ts">
import '@/styles/console-user-content.css'
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import ModelPlazaContent from '@/components/modelPlaza/ModelPlazaContent.vue'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()

// embedded=1 但未登录(如转发的链接)自动降级为独立形态。
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)

const data = ref<ModelPlazaResponse | null>(null)
const loading = ref(true)
const loadFailed = ref(false)

onMounted(async () => {
  // 独立形态导航条需要站点名/Logo;有 __APP_CONFIG__ 注入时同步命中缓存。
  void appStore.fetchPublicSettings()
  try {
    data.value = await getModelPlaza()
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.plaza-public {
  --plaza-page-inset: clamp(16px, 2.5vw, 64px);
  min-width: 0;
  min-height: 100vh;
  color: var(--color-text-primary);
  background: var(--color-bg);
}

.plaza-public-main {
  width: 100%;
  min-width: 0;
  padding: 28px var(--plaza-page-inset) 40px;
}

@supports (min-height: 100svh) {
  .plaza-public { min-height: 100svh; }
}

@media (max-width: 639px) {
  .plaza-public-main { padding-block: 20px 28px; }
}
</style>
