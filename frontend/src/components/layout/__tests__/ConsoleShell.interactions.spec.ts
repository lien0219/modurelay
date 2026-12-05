import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, type Component } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useAdminSettingsStore, useAppStore, useAuthStore } from '@/stores'
import i18n, { loadLocaleMessages } from '@/i18n'
import { adminSupportChatAPI } from '@/api/supportChat'
import AppHeader from '../AppHeader.vue'
import AppSidebar from '../AppSidebar.vue'
import AppLayout from '../AppLayout.vue'

vi.mock('@/api/supportChat', () => ({ adminSupportChatAPI: { unreadCount: vi.fn() } }))

vi.mock('@/composables/useOnboardingTour', () => ({ useOnboardingTour: () => ({ replayTour: vi.fn() }) }))

vi.mock('@/composables/useBatchImageAccess', async () => {
  const { ref } = await import('vue')
  return { useBatchImageAccess: () => ({ canUseBatchImage: ref(false), refreshBatchImageAccess: vi.fn() }) }
})

const wrappers: ReturnType<typeof mount>[] = []
const peripheralStubs = {
  AnnouncementBell: true,
  ResourceNotificationBell: true,
  LocaleSwitcher: true,
  SubscriptionProgressMini: true,
  VersionBadge: true
}

async function mountShell(component: Component = AppHeader, path = '/dashboard', role: 'user' | 'admin' = 'user') {
  await loadLocaleMessages('en')
  const pinia = createPinia()
  setActivePinia(pinia)
  const app = useAppStore()
  app.siteName = 'ModuRelay'
  app.publicSettingsLoaded = true
  useAuthStore().user = {
    id: 1, username: 'Example User', email: 'example@example.test', role,
    balance: 12.5, frozen_balance: 2.5, concurrency: 2, status: 'active', allowed_groups: null,
    balance_notify_enabled: false, balance_notify_threshold: null, balance_notify_extra_emails: [],
    created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
  }
  // Navigation fixtures use the real stores; only the remote admin fetch is suppressed.
  vi.spyOn(useAdminSettingsStore(), 'fetch').mockResolvedValue()
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/dashboard', '/profile', '/keys', '/custom/example', '/:pathMatch(.*)*'].map(route => ({
      path: route, component: { template: '<div />' }, meta: { requiresAuth: true, title: 'Dashboard' }
    }))
  })
  await router.push(path)
  const wrapper = mount(component, {
    attachTo: document.body,
    global: { plugins: [pinia, router, i18n], stubs: peripheralStubs }
  })
  wrappers.push(wrapper)
  await nextTick()
  return { wrapper, app, router }
}

beforeEach(() => {
  document.documentElement.classList.add('mr-console-theme', 'dark')
  localStorage.setItem('theme', 'dark')
  vi.spyOn(window, 'matchMedia').mockImplementation(query => ({
    matches: query !== '(min-width: 1024px)', media: query, onchange: null,
    addListener: vi.fn(), removeListener: vi.fn(), addEventListener: vi.fn(), removeEventListener: vi.fn(),
    dispatchEvent: vi.fn()
  }))
})

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.innerHTML = ''
  document.body.classList.remove('console-sidebar-open')
  document.documentElement.classList.remove('mr-console-theme', 'dark')
  localStorage.removeItem('theme')
  localStorage.removeItem('modurelay-navigation-placement')
  vi.restoreAllMocks()
  vi.mocked(adminSupportChatAPI.unreadCount).mockReset()
  vi.useRealTimers()
})

describe('online support unread navigation badge', () => {
  const badge = '[data-testid="support-chat-unread-count"]'
  const link = 'a[href="/admin/support-chat"]'

  it('shows only for authenticated administrators, caps at 99+, and clears after polling', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const count = vi.mocked(adminSupportChatAPI.unreadCount)
    count.mockResolvedValueOnce(99).mockResolvedValueOnce(100).mockResolvedValue(0)
    const { wrapper, app } = await mountShell(AppSidebar, '/admin/support-chat', 'admin')
    expect(wrapper.find(badge).exists()).toBe(false)
    expect(count).not.toHaveBeenCalled()

    useAuthStore().token = 'test-admin'
    await flushPromises()
    expect(wrapper.get(badge).text()).toBe('99')
    expect(wrapper.get(link).attributes('aria-label')).toContain('Unread messages: 99')
    expect(wrapper.get(link).attributes('aria-current')).toBe('page')

    app.sidebarCollapsed = true
    await vi.advanceTimersByTimeAsync(5_000)
    expect(wrapper.get(badge).text()).toBe('99+')
    expect(wrapper.get(link).attributes('aria-label')).toContain('Unread messages: 99+')
    app.setNavigationPlacement('bottom')
    await nextTick()
    expect(wrapper.get(badge).text()).toBe('99+')

    await vi.advanceTimersByTimeAsync(5_000)
    expect(wrapper.find(badge).exists()).toBe(false)
    expect(wrapper.get(link).attributes('aria-label')).toBe('Live support')
  })

  it('does not fetch the admin count for a normal signed-in user', async () => {
    const { wrapper } = await mountShell(AppSidebar)
    useAuthStore().token = 'test-user'
    await flushPromises()
    expect(wrapper.find(link).exists()).toBe(false)
    expect(adminSupportChatAPI.unreadCount).not.toHaveBeenCalled()
  })
})

describe('official console shell interaction', () => {
  it('switches the shared shell and header together without losing its content', async () => {
    const Host = defineComponent({
      components: { AppLayout }, template: '<AppLayout :enable-onboarding="false"><p data-testid="page-content">Page content</p></AppLayout>'
    })
    const { wrapper, app } = await mountShell(Host)
    for (const placement of ['right', 'bottom', 'left'] as const) {
      app.setNavigationPlacement(placement)
      await nextTick()
      expect(wrapper.get('.console-shell').classes()).toContain(`console-shell--nav-${placement}`)
      expect(wrapper.get('aside').classes()).toContain(`console-sidebar--${placement}`)
      expect(wrapper.get('[data-testid="page-content"]').text()).toBe('Page content')
      expect(wrapper.find('.console-mobile-toggle').exists()).toBe(placement !== 'bottom')
    }
  })

  it('keeps placement preferences out of authored custom-page layouts', async () => {
    const Host = defineComponent({
      components: { AppLayout }, template: '<AppLayout :enable-onboarding="false"><p>Authored content</p></AppLayout>'
    })
    const { wrapper, app } = await mountShell(Host, '/custom/example')
    app.setNavigationPlacement('bottom')
    await nextTick()
    expect(wrapper.get('.console-shell').classes()).not.toContain('console-shell--nav-bottom')
    expect(wrapper.find('.console-navigation-trigger').exists()).toBe(false)
    expect(wrapper.find('.console-mobile-toggle').exists()).toBe(true)
    expect(wrapper.get('aside').classes()).not.toContain('console-sidebar--bottom')
  })

  it('opens the account menu by keyboard and restores focus after Escape', async () => {
    const { wrapper } = await mountShell()
    const trigger = wrapper.get<HTMLButtonElement>('.app-user-trigger')
    trigger.element.focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()

    expect(trigger.attributes('aria-expanded')).toBe('true')
    const firstItem = wrapper.get<HTMLAnchorElement>('.console-user-menu a')
    expect(document.activeElement).toBe(firstItem.element)

    firstItem.element.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
  })

  it('exposes available, frozen and total balances through a toggle without changing their meaning', async () => {
    const { wrapper } = await mountShell()
    const trigger = wrapper.get<HTMLButtonElement>('.app-balance-trigger')
    await trigger.trigger('click')
    expect(trigger.attributes('aria-expanded')).toBe('true')
    const details = wrapper.get('.app-balance-details')
    expect(details.isVisible()).toBe(true)
    expect(details.text()).toContain('$12.50')
    expect(details.text()).toContain('$2.50')
    expect(details.text()).toContain('$15.00')
    await trigger.trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(details.isVisible()).toBe(false)
    expect(useAuthStore().user?.balance).toBe(12.5)
    expect(useAuthStore().user?.frozen_balance).toBe(2.5)
  })

  it('opens a full mobile drawer despite a collapsed desktop preference and restores its opener on Escape', async () => {
    const Host = defineComponent({
      components: { AppHeader, AppSidebar }, template: '<AppHeader /><AppSidebar />'
    })
    const { wrapper, app } = await mountShell(Host)
    app.sidebarCollapsed = true
    await nextTick()
    const sidebar = wrapper.get('aside')
    expect(sidebar.attributes('inert')).toBeDefined()
    const opener = wrapper.get<HTMLButtonElement>('.console-mobile-toggle')
    opener.element.focus()
    await opener.trigger('click')
    await nextTick()
    expect(sidebar.attributes('inert')).toBeUndefined()
    expect(sidebar.find('.sidebar-label').attributes('aria-hidden')).toBe('false')
    expect(sidebar.element.contains(document.activeElement)).toBe(true)
    expect(document.body.classList.contains('console-sidebar-open')).toBe(true)

    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await nextTick()
    expect(app.mobileOpen).toBe(false)
    expect(document.activeElement).toBe(opener.element)
    expect(document.body.classList.contains('console-sidebar-open')).toBe(false)
  })

  it('keeps new shell controls and drawer isolation off authored custom routes', async () => {
    const Host = defineComponent({
      components: { AppHeader, AppSidebar }, template: '<AppHeader /><AppSidebar />'
    })
    const { wrapper, app } = await mountShell(Host, '/custom/example')
    app.mobileOpen = true
    await nextTick()
    expect(wrapper.find('.console-theme-toggle').exists()).toBe(false)
    expect(wrapper.find('.console-sidebar-close').exists()).toBe(false)
    expect(wrapper.get('aside').attributes('inert')).toBeUndefined()
    expect(document.body.classList.contains('console-sidebar-open')).toBe(false)
  })

  it('marks a collapsed admin group active and lets the full mobile drawer expand its children', async () => {
    const Host = defineComponent({
      components: { AppHeader, AppSidebar }, template: '<AppHeader /><AppSidebar />'
    })
    const { wrapper, app } = await mountShell(Host, '/admin/channels/pricing', 'admin')
    app.sidebarCollapsed = true
    await nextTick()
    const group = wrapper.get<HTMLButtonElement>('button[aria-controls="sidebar-group--admin-channels"]')
    expect(group.classes()).toContain('sidebar-link-active')
    await wrapper.get('.console-mobile-toggle').trigger('click')
    await nextTick()
    await group.trigger('click')
    expect(group.attributes('aria-expanded')).toBe('false')
    await group.trigger('click')
    expect(group.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('a[href="/admin/channels/pricing"]').attributes('aria-current')).toBe('page')
  })
})
