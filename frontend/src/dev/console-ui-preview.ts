// This separate Vite HTML entry is not part of the production application.
// Keep the preview independent from router guards, authentication and APIs.
import '@/style.css'
import '@/styles/brand-theme.css'
import '@/styles/console-theme.css'

if (import.meta.env.DEV) {
  const [{ createApp }, { createPinia }, { i18n, loadLocaleMessages }, { default: Preview }] = await Promise.all([
    import('vue'),
    import('pinia'),
    import('@/i18n'),
    import('./ConsoleUiPreview.vue'),
  ])

  await loadLocaleMessages('zh')
  i18n.global.locale.value = 'zh'
  document.documentElement.lang = 'zh'
  document.documentElement.classList.add('mr-console-theme')
  createApp(Preview).use(createPinia()).use(i18n).mount('#app')
}
