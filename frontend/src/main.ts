import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import i18n, { initI18n } from './i18n'
import { brand } from '@/config/brand'
import { useAppStore } from '@/stores/app'
import { updateFavicon } from '@/utils/branding'
import { isIOSDevice } from '@/utils/device'
import { installHomeRouteGuard } from '@/utils/homeRouteGuard'
import { syncThemeMode } from '@/composables/useThemeMode'
import { preloadInitialPublicRoute } from '@/router/publicRouteComponents'
import '@fontsource-variable/noto-sans-sc/wght.css'
import 'flag-icons/css/flag-icons.min.css'
import './style.css'
import './styles/brand-theme.css'
import './styles/console-theme.css'
import './styles/console-admin-pages.css'
import './styles/home-route-guard.css'
import './styles/home.css'

function initIOSViewportZoomFix() {
  // iOS Safari 在输入框字号小于 16px 时聚焦会自动放大页面，且失焦后不会恢复。
  // 限制 maximum-scale 可阻止该行为；iOS 10+ 用户仍可双指手动缩放，不影响可访问性。
  // 仅在 iOS 设备上注入，避免影响 Android Chrome 的手动缩放能力。
  if (!isIOSDevice()) return

  const viewport = document.querySelector('meta[name="viewport"]')
  if (!viewport) return

  const content = viewport.getAttribute('content') || ''
  if (/maximum-scale/i.test(content)) return
  viewport.setAttribute('content', `${content}, maximum-scale=1.0`)
}

function initThemeClass() {
  let shouldUseDark = true
  try {
    shouldUseDark = localStorage.getItem('theme') !== 'light'
  } catch {
    // Restricted storage must not interrupt application startup.
  }
  document.documentElement.classList.toggle('dark', shouldUseDark)
  syncThemeMode(shouldUseDark)
}

function initVitePreloadErrorRecovery() {
  // 热升级/滚动发版后，已打开的旧标签页按需加载已被新版本替换的静态资源时，
  // 后端对缺失的 /assets/* 返回 404 + no-store，此处与 router.onError 共享
  // 10 秒防死循环保护，自动刷新一次拉取最新 index.html。
  window.addEventListener('vite:preloadError', (event) => {
    const reloadKey = 'chunk_reload_attempted'
    const lastReload = sessionStorage.getItem(reloadKey)
    const now = Date.now()
    if (!lastReload || now - parseInt(lastReload, 10) > 10000) {
      event.preventDefault()
      sessionStorage.setItem(reloadKey, now.toString())
      window.location.reload()
    }
  })
}

async function bootstrap() {
  // Apply theme class globally before app mount to keep all routes consistent.
  initThemeClass()
  initIOSViewportZoomFix()
  initVitePreloadErrorRecovery()

  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)

  // Initialize settings from injected config BEFORE mounting (prevents flash)
  // This must happen after pinia is installed but before router and i18n
  const appStore = useAppStore()
  appStore.initFromInjectedConfig()

  // Set document title immediately after config is loaded
  if (appStore.siteName && appStore.siteName !== brand.name) {
    document.title = `${appStore.siteName} - ${brand.fullName}`
  }
  updateFavicon(appStore.siteLogo)

  const localeReady = initI18n()
  preloadInitialPublicRoute(window.location.pathname)
  await localeReady

  app.use(router)
  app.use(i18n)

  // 等待路由器完成初始导航后再挂载，避免竞态条件导致的空白渲染
  await router.isReady()
  installHomeRouteGuard(router)
  app.mount('#app')
  window.dispatchEvent(new Event('modurelay:ready'))
}

bootstrap().catch((error: unknown) => {
  console.error('Application startup failed:', error)
  window.dispatchEvent(new Event('modurelay:startup-error'))
})
