import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { brand } from '@/config/brand'
import { syncThemeMode } from '@/composables/useThemeMode'
import PlazaNavBar from '../PlazaNavBar.vue'

const authState = reactive({ isAuthenticated: false, isAdmin: false })
const appState = reactive<{
  cachedPublicSettings: { site_name?: string; site_logo?: string } | null
}>({ cachedPublicSettings: null })

vi.mock('@/stores/auth', () => ({ useAuthStore: () => authState }))
vi.mock('@/stores/app', () => ({ useAppStore: () => appState }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

enableAutoUnmount(afterEach)

beforeEach(() => {
  authState.isAuthenticated = false
  authState.isAdmin = false
  appState.cachedPublicSettings = null
  document.documentElement.classList.remove('dark')
  localStorage.removeItem('theme')
  syncThemeMode(false)
})

afterEach(() => {
  document.documentElement.classList.remove('dark')
  localStorage.removeItem('theme')
  syncThemeMode(false)
})

async function mountNav() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/model-plaza', '/home', '/login', '/dashboard', '/admin/dashboard'].map(path => ({
      path, component: { template: '<div />' }
    }))
  })
  await router.push('/model-plaza')
  await router.isReady()
  return { wrapper: mount(PlazaNavBar, { global: { plugins: [router] } }), router }
}

describe('PlazaNavBar', () => {
  it('shows the official brand while settings load and updates it without losing the home link', async () => {
    const { wrapper } = await mountNav()
    const brandLink = wrapper.get(`a[href="/home"]:has(img)`)

    expect(brandLink.text()).toContain(brand.name)
    expect(brandLink.get('img').attributes('src')).toBe(brand.logo)
    expect(wrapper.get('.plaza-nav__home').attributes('href')).toBe('/home')

    appState.cachedPublicSettings = { site_name: 'Loaded relay', site_logo: '/loaded-relay.svg' }
    await nextTick()
    expect(brandLink.text()).toContain('Loaded relay')
    expect(brandLink.get('img').attributes('src')).toBe('/loaded-relay.svg')
    expect(brandLink.attributes('href')).toBe('/home')
  })

  it('renders a custom name as text and allows the configured relative logo', async () => {
    const name = '<script>Relay workspace</script>'
    appState.cachedPublicSettings = { site_name: name, site_logo: '/custom-relay.svg' }
    const { wrapper } = await mountNav()

    expect(wrapper.get('a[href="/home"]:has(img)').text()).toContain(name)
    expect(wrapper.get('img').attributes('src')).toBe('/custom-relay.svg')
    expect(wrapper.find('script').exists()).toBe(false)
  })

  it('falls back to the official logo when the configured URL is unsafe', async () => {
    appState.cachedPublicSettings = { site_name: 'Configured relay', site_logo: 'javascript:alert(1)' }
    const { wrapper } = await mountNav()

    expect(wrapper.get('img').attributes('src')).toBe(brand.logo)
    expect(wrapper.text()).toContain('Configured relay')
  })

  it('preserves the anonymous sign-in destination and model-plaza redirect', async () => {
    const { wrapper, router } = await mountNav()
    const signIn = wrapper.get('a[href^="/login"]')
    const target = router.resolve(signIn.attributes('href'))

    expect(target.path).toBe('/login')
    expect(target.query).toEqual({ redirect: '/model-plaza' })
    expect(signIn.text()).toBe('modelPlaza.nav.login')
  })

  it.each([
    { isAdmin: false, path: '/dashboard' },
    { isAdmin: true, path: '/admin/dashboard' }
  ])('returns signed-in users to $path', async ({ isAdmin, path }) => {
    authState.isAuthenticated = true
    authState.isAdmin = isAdmin
    const { wrapper } = await mountNav()

    expect(wrapper.get(`a[href="${path}"]`).text()).toBe('modelPlaza.nav.backToDashboard')
    expect(wrapper.find('a[href^="/login"]').exists()).toBe(false)
  })

  it('toggles the shared document theme in both directions and persists the preference', async () => {
    const { wrapper } = await mountNav()
    const toggle = wrapper.get('[data-testid="plaza-theme-toggle"]')

    expect(toggle.attributes('aria-pressed')).toBe('false')
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(toggle.attributes('aria-pressed')).toBe('true')

    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(localStorage.getItem('theme')).toBe('light')
    expect(toggle.attributes('aria-pressed')).toBe('false')
  })

  it('initially reflects an existing dark document theme', async () => {
    document.documentElement.classList.add('dark')
    syncThemeMode(true)
    const { wrapper } = await mountNav()

    expect(wrapper.get('[data-testid="plaza-theme-toggle"]').attributes('aria-pressed')).toBe('true')
  })
})
