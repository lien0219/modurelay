<template>
  <div class="app-shell console-shell min-h-screen" :class="[
    { 'console-shell--collapsed': sidebarCollapsed },
    consoleTheme ? `console-shell--nav-${appStore.navigationPlacement}` : undefined,
  ]">

    <!-- Sidebar -->
    <AppSidebar />

    <!-- Main Content Area -->
    <div
      ref="mainColumnRef"
      class="app-main-column relative min-h-screen transition-[margin] duration-300"
      :class="[sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64']"
    >
      <!-- Header -->
      <AppHeader />

      <!-- Main Content -->
      <main
        class="app-main"
        :class="workspace ? 'app-main--workspace p-0' : (fullBleed ? 'p-0' : 'p-4 md:p-6 lg:p-8')"
      >
        <div
          class="app-main-content"
          :class="{
            'app-main-content--workspace': workspace,
            'app-main-content--full-bleed': fullBleed,
          }"
        >
          <slot />
        </div>
      </main>
    </div>
    <PublicSupport v-if="showConsoleSupport" :key="route.path" mode="console" />
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/layout-fixes.css'
import '@/styles/console-shell.css'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useAdminSettingsStore, useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import { extractSemanticVersion } from '@/utils/version'
import { observeHeaderHeight } from '@/utils/observeHeaderHeight'
import { isConsoleThemeRoute } from '@/composables/useConsoleThemeScope'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const PublicSupport = defineAsyncComponent(() => import('@/components/support/PublicSupport.vue'))

const props = withDefaults(defineProps<{
  enableOnboarding?: boolean
  workspace?: boolean
  fullBleed?: boolean
}>(), {
  enableOnboarding: true,
  workspace: false,
  fullBleed: false,
})

const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const route = useRoute()
const consoleTheme = computed(() => isConsoleThemeRoute({
  ...route,
  customMenuItems: [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ],
}))
// Keep custom iframes and the staff inbox clear of the visitor launcher.
const showConsoleSupport = computed(() => authStore.isAuthenticated && consoleTheme.value &&
  !!appStore.cachedPublicSettings && appStore.cachedPublicSettings.support_entry_enabled !== false &&
  !props.workspace && route.name !== 'CustomPage' && route.name !== 'AdminSupportChat')
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')
const mainColumnRef = ref<HTMLElement | null>(null)
let stopObservingHeader: (() => void) | undefined

watch(
  () => appStore.siteVersion,
  (version) => {
    const normalizedVersion = extractSemanticVersion(version)
    if (normalizedVersion && normalizedVersion !== version) {
      appStore.siteVersion = normalizedVersion
    }
  },
  { immediate: true }
)

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: props.enableOnboarding,
  enabled: props.enableOnboarding
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(props.enableOnboarding ? replayTour : null)

  const mainColumn = mainColumnRef.value
  const header = mainColumn?.querySelector<HTMLElement>('.app-header')
  if (mainColumn && header) {
    stopObservingHeader = observeHeaderHeight(header, mainColumn)
  }
})

onBeforeUnmount(() => stopObservingHeader?.())

defineExpose({ replayTour })
</script>

<style scoped>
.app-main--workspace {
  height: calc(100dvh - 4rem);
  min-height: 36rem;
  overflow: hidden;
}

.app-main-content--workspace {
  height: 100%;
  max-width: none;
}

.app-main-content--full-bleed {
  max-width: none;
}

@media (max-height: 720px) {
  .app-main--workspace {
    min-height: 30rem;
  }
}
</style>
