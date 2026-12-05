<script setup lang="ts">
import { RouterView, useRouter, useRoute } from 'vue-router'
import { computed, defineAsyncComponent, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import NavigationProgress from '@/components/common/NavigationProgress.vue'
import WorkspaceModeTransition from '@/components/common/WorkspaceModeTransition.vue'
import { resolveRouteDocumentTitle } from '@/router/title'
import { brand } from '@/config/brand'
import { useAppStore, useAuthStore, useSubscriptionStore, useAnnouncementStore, useAdminComplianceStore, useAdminSettingsStore, useOnboardingStore } from '@/stores'
import { provideSupportChatAcceptance } from '@/components/support/useSupportChatAvailability'
import { getSetupStatus } from '@/api/setup'
import { updateFavicon } from '@/utils/branding'
import { disposeOnboardingTour, removeOnboardingArtifacts } from '@/utils/onboardingCleanup'
import { hasOpenHomeResponsibilityDialog } from '@/utils/homeRouteGuard'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { useConsoleThemeScope } from '@/composables/useConsoleThemeScope'

// These overlays are not needed to render the current route. Loading them
// asynchronously keeps their animation/Markdown dependencies out of the
// application entry while preserving store-driven state and behavior.
const Toast = defineAsyncComponent(() => import('@/components/common/Toast.vue'))
const AnnouncementPopup = defineAsyncComponent(() => import('@/components/common/AnnouncementPopup.vue'))
const AdminComplianceDialog = defineAsyncComponent(() => import('@/components/admin/AdminComplianceDialog.vue'))
const PublicSupport = defineAsyncComponent(() => import('@/components/support/PublicSupport.vue'))

const router = useRouter()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
provideSupportChatAcceptance(() => {
  const userID = authStore.user?.id
  return authStore.isAuthenticated && authStore.isAdmin && userID && authStore.token
    ? { userID, token: authStore.token }
    : null
})
const subscriptionStore = useSubscriptionStore()
const announcementStore = useAnnouncementStore()
const adminComplianceStore = useAdminComplianceStore()
const adminSettingsStore = useAdminSettingsStore()
const onboardingStore = useOnboardingStore()
useConsoleThemeScope(() => ({
  ...route,
  customMenuItems: [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ],
}))
const routeStageRef = ref<HTMLElement | null>(null)
const HOME_ROUTE_PATH = '/home'
const PUBLIC_SUPPORT_AUTH_ROUTES = new Set(['Login', 'Register', 'EmailVerify', 'ForgotPassword', 'ResetPassword'])
const showPublicSupport = computed(() => {
  if (appStore.backendModeEnabled || !appStore.cachedPublicSettings || appStore.cachedPublicSettings.support_entry_enabled === false) return false
  if (route.name === 'Home') {
    const settings = appStore.cachedPublicSettings
    // Wait for the public settings so alternate home modes never flash the launcher.
    return Boolean(settings && !settings.home_content?.trim() && settings.compact_home_enabled !== true)
  }
  return typeof route.name === 'string' && PUBLIC_SUPPORT_AUTH_ROUTES.has(route.name)
})
const ONBOARDING_DISABLED_PATHS = new Set([HOME_ROUTE_PATH, '/activities'])
let homeOverlayObserver: MutationObserver | null = null
let homeOverlayCleanupFrame = 0

function isHomeRoute(path = router.currentRoute.value.path) {
  return path === HOME_ROUTE_PATH
}

function disposePublicOnboardingOverlay() {
  disposeOnboardingTour(onboardingStore)
}

function cleanupHomeOverlayState() {
  if (!isHomeRoute()) return

  // Keep the body lock owned by the homepage's responsibility dialog.
  if (!hasOpenHomeResponsibilityDialog()) {
    document.body.classList.remove('modal-open')
    document.body.style.removeProperty('overflow')
  }
  removeOnboardingArtifacts()
}

function scheduleHomeOverlayCleanup() {
  if (!isHomeRoute()) return
  if (homeOverlayCleanupFrame) window.cancelAnimationFrame(homeOverlayCleanupFrame)

  homeOverlayCleanupFrame = window.requestAnimationFrame(() => {
    homeOverlayCleanupFrame = window.requestAnimationFrame(() => {
      homeOverlayCleanupFrame = 0
      cleanupHomeOverlayState()
    })
  })
}

function stopHomeOverlayGuard() {
  homeOverlayObserver?.disconnect()
  homeOverlayObserver = null
}

function startHomeOverlayGuard() {
  stopHomeOverlayGuard()
  if (!isHomeRoute() || !document.body) return

  homeOverlayObserver = new MutationObserver(() => {
    cleanupHomeOverlayState()
  })
  homeOverlayObserver.observe(document.body, { childList: true, subtree: true })
  cleanupHomeOverlayState()
}

function syncHomeRouteGuard(path: string) {
  const isHome = path === HOME_ROUTE_PATH
  document.body.classList.toggle('modurelay-home-route', isHome)

  if (isHome) {
    startHomeOverlayGuard()
    scheduleHomeOverlayCleanup()
  } else {
    stopHomeOverlayGuard()
  }
}

function updateDocumentTitle() {
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems, {
    billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
  })
}

// Watch for site settings changes and update favicon/title
watch(
  () => appStore.siteLogo || brand.favicon,
  (newLogo) => {
    if (newLogo) {
      updateFavicon(newLogo)
    }
  },
  { immediate: true }
)

watch(
  () => route.path,
  (path) => syncHomeRouteGuard(path),
  { immediate: true }
)

watch(
  [
    () => route.fullPath,
    () => route.meta.title,
    () => route.meta.titleKey,
    () => appStore.siteName,
    () => appStore.cachedPublicSettings?.custom_menu_items,
    () => appStore.cachedPublicSettings?.subscription_enabled,
    () => appStore.cachedPublicSettings?.payment_balance_disabled,
    () => authStore.isAdmin,
    () => adminSettingsStore.customMenuItems,
  ],
  updateDocumentTitle,
  { deep: true }
)

// Watch for authentication state and manage subscription data + announcements
function onVisibilityChange() {
  if (document.visibilityState === 'visible' && authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
}

function onAdminComplianceRequired(event: Event) {
  const detail = (event as CustomEvent<Record<string, string>>).detail || {}
  adminComplianceStore.requireAcknowledgement(detail)
}

// 订阅功能开关（opt-out）。关闭后不再预加载/轮询订阅接口；开关在登录后才到达时补启动，反向则清空。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

function startSubscriptionSync() {
  subscriptionStore.fetchActiveSubscriptions().catch((error) => {
    console.error('Failed to preload subscriptions:', error)
  })
  subscriptionStore.startPolling()
}

watch(subscriptionFeatureEnabled, (enabled) => {
  if (!authStore.isAuthenticated) return
  if (enabled) {
    startSubscriptionSync()
  } else {
    subscriptionStore.clear()
  }
})

watch(
  () => authStore.isAuthenticated,
  (isAuthenticated, oldValue) => {
    if (isAuthenticated) {
      if (authStore.isAdmin) {
        adminComplianceStore.fetchStatus().catch((error) => {
          console.error('Failed to fetch admin compliance status:', error)
        })
      }

      // User logged in: preload subscriptions and start polling (skipped when the
      // subscription feature is switched off; see the flag watcher below)
      if (subscriptionFeatureEnabled.value) {
        startSubscriptionSync()
      }

      // Announcements: new login vs page refresh restore
      if (oldValue === false) {
        // New login: delay 3s then force fetch
        setTimeout(() => announcementStore.fetchAnnouncements(true), 3000)
      } else {
        // Page refresh restore (oldValue was undefined)
        announcementStore.fetchAnnouncements()
      }

      // Register visibility change listener
      document.addEventListener('visibilitychange', onVisibilityChange)
    } else {
      // User logged out: clear data and stop polling
      subscriptionStore.clear()
      announcementStore.reset()
      adminComplianceStore.reset()
      document.removeEventListener('visibilitychange', onVisibilityChange)
      document.body.classList.remove('modal-open')
      document.body.style.removeProperty('overflow')
    }
  },
  { immediate: true }
)

// Route change trigger (throttled by store)
const removeOnboardingBeforeEach = router.beforeEach((to) => {
  if (ONBOARDING_DISABLED_PATHS.has(to.path)) {
    disposePublicOnboardingOverlay()
  }

  if (to.path === HOME_ROUTE_PATH) {
    syncHomeRouteGuard(to.path)
    scheduleHomeOverlayCleanup()
  }
})

router.afterEach((to) => {
  if (to.meta.requiresAuth === false || ONBOARDING_DISABLED_PATHS.has(to.path)) {
    disposePublicOnboardingOverlay()
  }

  syncHomeRouteGuard(to.path)
  if (to.path === HOME_ROUTE_PATH) scheduleHomeOverlayCleanup()

  if (authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('admin-compliance-required', onAdminComplianceRequired)
  removeOnboardingBeforeEach()
  stopHomeOverlayGuard()
  if (homeOverlayCleanupFrame) window.cancelAnimationFrame(homeOverlayCleanupFrame)
  document.body.classList.remove('modurelay-home-route')
})

onMounted(async () => {
  window.addEventListener('admin-compliance-required', onAdminComplianceRequired)
  syncHomeRouteGuard(route.path)

  // Check if setup is needed
  try {
    const status = await getSetupStatus()
    if (status.needs_setup && route.path !== '/setup') {
      router.replace('/setup')
      return
    }
  } catch {
    // If setup endpoint fails, assume normal mode and continue
  }

  // Reconcile the embedded snapshot with the API. This keeps an already-open
  // process or intermediary HTML cache from pinning stale feature flags for
  // the whole browser session; a failed refresh retains the injected fallback.
  await appStore.fetchPublicSettings(true)

  // Re-resolve document title now that site settings are available
  updateDocumentTitle()
})
</script>

<template>
  <NavigationProgress />
  <div ref="routeStageRef" class="app-route-stage">
    <RouterView />
  </div>
  <WorkspaceModeTransition :route-stage="routeStageRef" />
  <PublicSupport v-if="showPublicSupport" :key="route.path" :mode="route.name === 'Home' ? 'home' : 'auth'" />
  <Toast />
  <AnnouncementPopup v-if="authStore.isAuthenticated" />
  <AdminComplianceDialog v-if="authStore.isAuthenticated && authStore.isAdmin" />
</template>

<style>
.app-route-stage {
  min-height: 100dvh;
  transform-origin: center center;
}
</style>
