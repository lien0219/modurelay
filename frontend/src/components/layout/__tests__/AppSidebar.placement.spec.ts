import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useAdminSettingsStore, useAppStore, useAuthStore } from '@/stores'
import i18n, { loadLocaleMessages } from '@/i18n'
import AppSidebar from '../AppSidebar.vue'

vi.mock('@/composables/useBatchImageAccess', async () => {
  const { ref } = await import('vue')
  return { useBatchImageAccess: () => ({ canUseBatchImage: ref(false), refreshBatchImageAccess: vi.fn() }) }
})

const wrappers: ReturnType<typeof mount>[] = []
let desktop = true

function mockDockScroll(nav: HTMLElement, scrollLeft = 300, scrollWidth = 2000) {
  Object.defineProperties(nav, {
    clientWidth: { configurable: true, value: 200 },
    scrollWidth: { configurable: true, value: scrollWidth },
    scrollLeft: { configurable: true, writable: true, value: scrollLeft }
  })
}

function pointer(target: EventTarget, type: string, init: MouseEventInit & { pointerId?: number; pointerType?: string; isPrimary?: boolean } = {}) {
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, buttons: 1, ...init })
  Object.defineProperties(event, {
    pointerId: { value: init.pointerId ?? 1 },
    pointerType: { value: init.pointerType ?? 'mouse' },
    isPrimary: { value: init.isPrimary ?? true }
  })
  target.dispatchEvent(event)
  return event
}

async function mountSidebar(placement: 'left' | 'right' | 'bottom' = 'left', role: 'user' | 'admin' = 'user', path = '/dashboard') {
  await loadLocaleMessages('en')
  const pinia = createPinia()
  setActivePinia(pinia)
  const app = useAppStore()
  app.navigationPlacement = placement
  app.siteName = 'ModuRelay'
  app.publicSettingsLoaded = true
  useAuthStore().user = {
    id: 1, username: 'Example', email: 'example@example.test', role,
    balance: 12.5, frozen_balance: 0, concurrency: 2, status: 'active', allowed_groups: null,
    balance_notify_enabled: false, balance_notify_threshold: null, balance_notify_extra_emails: [],
    created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
  }
  vi.spyOn(useAdminSettingsStore(), 'fetch').mockResolvedValue()
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' }, meta: { requiresAuth: true } }]
  })
  await router.push(path)
  const wrapper = mount(AppSidebar, {
    attachTo: document.body,
    global: { plugins: [pinia, router, i18n], stubs: { VersionBadge: true, Transition: true } }
  })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, app, router }
}

beforeEach(() => {
  desktop = true
  document.documentElement.classList.add('mr-console-theme', 'dark')
  localStorage.setItem('theme', 'dark')
  vi.spyOn(window, 'matchMedia').mockImplementation(query => ({
    matches: query === '(min-width: 1024px)' ? desktop : false,
    media: query, onchange: null, addListener: vi.fn(), removeListener: vi.fn(),
    addEventListener: vi.fn(), removeEventListener: vi.fn(), dispatchEvent: vi.fn()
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
})

describe('official console navigation placement', () => {
  it.each(['user', 'admin'] as const)('does not render the retired AI learning link in %s navigation', async role => {
    const { wrapper } = await mountSidebar('left', role)
    expect(wrapper.find('.sidebar-nav a[href="/ai-learning"]').exists()).toBe(false)
  })

  it.each(['user', 'admin'] as const)('keeps the configured Telegram contact reactive in %s navigation across placements and themes', async role => {
    const { wrapper, app, router } = await mountSidebar('left', role)
    app.cachedPublicSettings = { telegram_support_username: '  @King_kkmomo  ' } as NonNullable<typeof app.cachedPublicSettings>
    await nextTick()

    for (const placement of ['left', 'right', 'bottom'] as const) {
      app.navigationPlacement = placement
      for (const dark of [false, true]) {
        document.documentElement.classList.toggle('dark', dark)
        await nextTick()
        const link = wrapper.get('a[href="https://t.me/King_kkmomo"]')
        expect(link.text()).toBe('Telegram')
        expect(link.attributes('target')).toBe('_blank')
        expect(link.attributes('rel')).toBe('noopener noreferrer')
        expect(link.classes()).toContain('sidebar-link')
        expect(link.attributes('aria-current')).toBeUndefined()
      }
    }

    app.cachedPublicSettings.telegram_support_username = 'new_support'
    await nextTick()
    expect(wrapper.find('a[href="https://t.me/King_kkmomo"]').exists()).toBe(false)
    expect(wrapper.get('a[href="https://t.me/new_support"]').attributes('target')).toBe('_blank')
    expect(router.currentRoute.value.path).toBe('/dashboard')
  })

  it('hides Telegram navigation when public settings are absent or the handle is unsafe', async () => {
    const { wrapper, app } = await mountSidebar()
    expect(wrapper.find('a[href^="https://t.me/"]').exists()).toBe(false)
    app.cachedPublicSettings = { telegram_support_username: 'https://example.test' } as NonNullable<typeof app.cachedPublicSettings>
    await nextTick()
    expect(wrapper.find('a[href^="https://t.me/"]').exists()).toBe(false)
    expect(wrapper.find('a[href="/telegram-support"]').exists()).toBe(false)
  })

  it.each(['user', 'admin'] as const)('opens the arcade safely in a new tab for %s across navigation placements', async role => {
    const { wrapper, app, router } = await mountSidebar('left', role)

    for (const placement of ['left', 'right', 'bottom'] as const) {
      app.navigationPlacement = placement
      await flushPromises()
      const link = wrapper.get<HTMLAnchorElement>('.sidebar-nav a[href="/arcade"]')
      expect(link.attributes('target')).toBe('_blank')
      expect(link.attributes('rel')).toBe('noopener noreferrer')
      expect(link.attributes('aria-label')).toBe('Arcade')

      link.element.click()
      await flushPromises()
      expect(router.currentRoute.value.path).toBe('/dashboard')
    }
  })

  it('retains every user route and label when switching to a bottom dock', async () => {
    const { wrapper, app } = await mountSidebar()
    const previous = wrapper.findAll('.sidebar-nav a').map(link => [link.attributes('href'), link.text()])
    app.navigationPlacement = 'bottom'
    await flushPromises()
    expect(wrapper.get('aside').classes()).toContain('console-sidebar--bottom')
    expect(wrapper.findAll('.sidebar-nav a').map(link => [link.attributes('href'), link.text()])).toEqual(previous)
    expect(wrapper.find('.sidebar-nav a[href="/keys"]').attributes('data-tour')).toBe('sidebar-my-keys')
    expect(wrapper.get('.sidebar-nav a[href="/dashboard"]').attributes('title')).toBeTruthy()
    expect(wrapper.find('button[aria-label="Collapse"]').exists()).toBe(false)
  })

  it('keeps the bottom dock visible and labeled on touch layouts despite a collapsed side preference', async () => {
    desktop = false
    const { wrapper, app } = await mountSidebar('bottom')
    app.sidebarCollapsed = true
    await nextTick()
    expect(wrapper.get('aside').attributes('inert')).toBeUndefined()
    expect(wrapper.get('aside').attributes('aria-hidden')).toBeUndefined()
    expect(wrapper.get('.sidebar-nav .sidebar-label').attributes('aria-hidden')).toBe('false')
    expect(wrapper.find('.console-sidebar-close').exists()).toBe(false)
    expect(wrapper.find('.console-sidebar-scrim').exists()).toBe(false)
    expect(document.body.classList.contains('console-sidebar-open')).toBe(false)
  })

  it('releases a right mobile drawer and body lock when the placement changes to bottom', async () => {
    desktop = false
    const { wrapper, app } = await mountSidebar('right')
    expect(wrapper.get('aside').attributes('inert')).toBeDefined()
    app.mobileOpen = true
    await flushPromises()
    expect(wrapper.get('aside').classes()).toContain('console-sidebar--right')
    expect(wrapper.get('aside').attributes('inert')).toBeUndefined()
    expect(document.body.classList.contains('console-sidebar-open')).toBe(true)
    app.navigationPlacement = 'bottom'
    await flushPromises()
    expect(app.mobileOpen).toBe(false)
    expect(wrapper.get('aside').attributes('inert')).toBeUndefined()
    expect(document.body.classList.contains('console-sidebar-open')).toBe(false)
  })

  it('opens bottom admin children outside the scrolling dock and restores focus after Escape', async () => {
    const { wrapper } = await mountSidebar('bottom', 'admin', '/admin/channels/pricing')
    const trigger = wrapper.get<HTMLButtonElement>('button[aria-controls="sidebar-group--admin-channels"]')
    trigger.element.focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    const panel = document.querySelector<HTMLElement>('.console-nav-popover')!
    expect(panel).not.toBeNull()
    expect(wrapper.get('aside').element.contains(panel)).toBe(false)
    expect(trigger.attributes('aria-expanded')).toBe('true')
    const first = panel.querySelector<HTMLAnchorElement>('a')!
    expect(first.getAttribute('href')).toBe('/admin/channels/pricing')
    expect(first.getAttribute('aria-current')).toBe('page')
    expect(document.activeElement).toBe(first)
    first.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(document.querySelector('.console-nav-popover')).toBeNull()
    expect(document.activeElement).toBe(trigger.element)
    expect(trigger.attributes('aria-expanded')).toBe('false')
  })

  it('supports compact side admin groups, keyboard traversal and outside dismissal', async () => {
    const { wrapper, app } = await mountSidebar('right', 'admin')
    app.sidebarCollapsed = true
    await nextTick()
    const trigger = wrapper.get('button[aria-controls="sidebar-group--admin-channels"]')
    await trigger.trigger('keydown', { key: 'ArrowUp' })
    await flushPromises()
    const links = [...document.querySelectorAll<HTMLAnchorElement>('.console-nav-popover a')]
    expect(links.length).toBeGreaterThan(0)
    expect(document.activeElement).toBe(links.at(-1))
    links.at(-1)!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Home', bubbles: true, cancelable: true }))
    expect(document.activeElement).toBe(links[0])
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(document.querySelector('.console-nav-popover')).toBeNull()
  })

  it('keeps Tab navigation in visual order after a floating submenu', async () => {
    const { wrapper } = await mountSidebar('bottom', 'admin')
    const trigger = wrapper.get('button[aria-controls="sidebar-group--admin-channels"]')
    await trigger.trigger('click')
    await flushPromises()
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(document.querySelector('.console-nav-popover')).toBeNull()
    expect(document.activeElement).toBe(wrapper.get('a[href="/admin/accounts"]').element)
  })

  it('dismisses a floating submenu on route change and preserves the destination', async () => {
    const { wrapper, router } = await mountSidebar('bottom', 'admin')
    await wrapper.get('button[aria-controls="sidebar-group--admin-channels"]').trigger('click')
    await flushPromises()
    document.querySelector<HTMLAnchorElement>('.console-nav-popover a[href="/admin/channels/pricing"]')!.click()
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/channels/pricing')
    expect(document.querySelector('.console-nav-popover')).toBeNull()
  })

  it('scrolls overflowing dock navigation with a mouse wheel and leaves browser zoom untouched', async () => {
    const { wrapper } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    Object.defineProperties(nav, {
      clientWidth: { configurable: true, value: 200 },
      scrollWidth: { configurable: true, value: 2000 },
      scrollLeft: { configurable: true, writable: true, value: 0 }
    })
    const wheel = new WheelEvent('wheel', { deltaY: 72, bubbles: true, cancelable: true })
    nav.dispatchEvent(wheel)
    expect(wheel.defaultPrevented).toBe(true)
    expect(nav.scrollLeft).toBe(72)
    const zoom = new WheelEvent('wheel', { deltaY: 48, ctrlKey: true, bubbles: true, cancelable: true })
    nav.dispatchEvent(zoom)
    expect(zoom.defaultPrevented).toBe(false)
    expect(nav.scrollLeft).toBe(72)
    const scrollBy = vi.fn()
    Object.defineProperty(nav, 'scrollBy', { configurable: true, value: scrollBy })
    nav.dispatchEvent(new Event('scroll'))
    await nextTick()
    await wrapper.get('.console-dock-scroll--next').trigger('click')
    expect(scrollBy).toHaveBeenCalledWith({ left: 160, behavior: 'smooth' })
  })

  it('drags the dock in both directions without navigating, then accepts the next normal click', async () => {
    const { wrapper, router } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    const link = wrapper.get<HTMLAnchorElement>('a[href="/keys"]').element
    mockDockScroll(nav)
    let captured: number | undefined
    nav.setPointerCapture = id => { captured = id }
    nav.hasPointerCapture = id => captured === id
    nav.releasePointerCapture = id => {
      captured = undefined
      pointer(nav, 'lostpointercapture', { pointerId: id })
    }
    pointer(link, 'pointerdown', { clientX: 150, clientY: 40 })
    const move = pointer(document, 'pointermove', { clientX: 60, clientY: 42 })
    await nextTick()
    expect(move.defaultPrevented).toBe(true)
    expect(nav.scrollLeft).toBe(390)
    expect(captured).toBe(1)
    expect(nav.classList.contains('console-dock-dragging')).toBe(true)
    pointer(document, 'pointermove', { clientX: 190, clientY: 42 })
    expect(nav.scrollLeft).toBe(260)
    pointer(document, 'pointerup', { clientX: 190, clientY: 42, buttons: 0 })
    const click = new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 })
    link.dispatchEvent(click)
    await flushPromises()
    expect(click.defaultPrevented).toBe(true)
    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(nav.classList.contains('console-dock-dragging')).toBe(false)
    expect(captured).toBeUndefined()
    pointer(link, 'pointerdown', { clientX: 90, clientY: 42 })
    pointer(document, 'pointerup', { clientX: 90, clientY: 42, buttons: 0 })
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 }))
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/keys')
  })

  it('keeps small pointer movements clickable and does not turn vertical movement into a drag', async () => {
    const { wrapper, router } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    const link = wrapper.get<HTMLAnchorElement>('a[href="/keys"]').element
    mockDockScroll(nav)
    pointer(link, 'pointerdown', { clientX: 150, clientY: 40 })
    expect(pointer(document, 'pointermove', { clientX: 147, clientY: 42 }).defaultPrevented).toBe(false)
    pointer(document, 'pointerup', { buttons: 0 })
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 }))
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/keys')
    mockDockScroll(nav)
    pointer(link, 'pointerdown', { clientX: 150, clientY: 40 })
    expect(pointer(document, 'pointermove', { clientX: 147, clientY: 70 }).defaultPrevented).toBe(false)
    pointer(document, 'pointermove', { clientX: 50, clientY: 70 })
    pointer(document, 'pointerup', { buttons: 0 })
    expect(nav.scrollLeft).toBe(300)
  })

  it('does not activate a grouped menu after dragging and preserves keyboard activation', async () => {
    const { wrapper } = await mountSidebar('bottom', 'admin', '/admin/channels/pricing')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    const trigger = wrapper.get('button[aria-controls="sidebar-group--admin-channels"]').element
    mockDockScroll(nav)
    pointer(trigger, 'pointerdown', { clientX: 150 })
    pointer(document, 'pointermove', { clientX: 80 })
    pointer(document, 'pointerup', { clientX: 80, buttons: 0 })
    trigger.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 }))
    await flushPromises()
    expect(document.querySelector('.console-nav-popover')).toBeNull()
    trigger.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 0 }))
    await flushPromises()
    expect(document.querySelector('.console-nav-popover')).not.toBeNull()
  })

  it.each([
    { pointerType: 'touch' }, { pointerType: 'pen' }, { button: 1 },
    { ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { altKey: true }, { isPrimary: false }
  ])('leaves native or modified pointer input alone: %j', async init => {
    const { wrapper } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    mockDockScroll(nav)
    expect(pointer(nav, 'pointerdown', { clientX: 150, ...init }).defaultPrevented).toBe(false)
    expect(pointer(document, 'pointermove', { clientX: 80, ...init }).defaultPrevented).toBe(false)
    pointer(document, 'pointerup', { ...init, buttons: 0 })
    expect(nav.scrollLeft).toBe(300)
  })

  it.each(['left', 'right'] as const)('keeps mouse scrolling native for the %s sidebar', async placement => {
    const { wrapper } = await mountSidebar(placement)
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    mockDockScroll(nav)
    pointer(nav, 'pointerdown', { clientX: 150 })
    expect(pointer(document, 'pointermove', { clientX: 80 }).defaultPrevented).toBe(false)
    pointer(document, 'pointerup', { buttons: 0 })
    expect(nav.scrollLeft).toBe(300)
  })

  it('clamps drag scrolling at both edges and ignores a dock without overflow', async () => {
    const { wrapper } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    mockDockScroll(nav)
    pointer(nav, 'pointerdown', { clientX: 150 })
    pointer(document, 'pointermove', { clientX: -3000 })
    expect(nav.scrollLeft).toBe(1800)
    pointer(document, 'pointermove', { clientX: 3000 })
    expect(nav.scrollLeft).toBe(0)
    pointer(document, 'pointerup', { buttons: 0 })
    mockDockScroll(nav, 0, 200)
    pointer(nav, 'pointerdown', { clientX: 150 })
    expect(pointer(document, 'pointermove', { clientX: 80 }).defaultPrevented).toBe(false)
    expect(nav.scrollLeft).toBe(0)
  })

  it.each(['pointercancel', 'lostpointercapture', 'buttons', 'blur', 'resize', 'placement', 'route', 'unmount'])('cleans up drag listeners after %s', async reason => {
    const { wrapper, app, router } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    mockDockScroll(nav)
    pointer(nav, 'pointerdown', { clientX: 150 })
    pointer(document, 'pointermove', { clientX: 80 })
    expect(nav.scrollLeft).toBe(370)
    if (reason === 'pointercancel') pointer(document, 'pointercancel')
    else if (reason === 'lostpointercapture') pointer(nav, 'lostpointercapture')
    else if (reason === 'buttons') pointer(document, 'pointermove', { buttons: 0 })
    else if (reason === 'blur') window.dispatchEvent(new Event('blur'))
    else if (reason === 'resize') window.dispatchEvent(new Event('resize'))
    else if (reason === 'placement') app.navigationPlacement = 'left'
    else if (reason === 'route') await router.push('/keys')
    else wrapper.unmount()
    await flushPromises()
    const stoppedAt = nav.scrollLeft
    pointer(document, 'pointermove', { clientX: 20 })
    expect(nav.scrollLeft).toBe(stoppedAt)
  })

  it('prevents native link dragging only while a mouse gesture is pending in the dock', async () => {
    const { wrapper } = await mountSidebar('bottom')
    const nav = wrapper.get<HTMLElement>('.sidebar-nav').element
    const link = wrapper.get<HTMLAnchorElement>('a[href="/keys"]').element
    mockDockScroll(nav)
    const nativeDrag = () => {
      const event = new Event('dragstart', { bubbles: true, cancelable: true })
      link.dispatchEvent(event)
      return event.defaultPrevented
    }
    expect(nativeDrag()).toBe(false)
    pointer(link, 'pointerdown', { clientX: 150 })
    expect(nativeDrag()).toBe(true)
    pointer(document, 'pointerup', { buttons: 0 })
    expect(nativeDrag()).toBe(false)
  })

  it('keeps authored custom routes on their existing sidebar presentation', async () => {
    desktop = false
    const { wrapper, app } = await mountSidebar('bottom', 'user', '/custom/example')
    app.mobileOpen = true
    await nextTick()
    expect(wrapper.get('aside').classes()).not.toContain('console-sidebar--bottom')
    expect(wrapper.get('aside').attributes('data-placement')).toBeUndefined()
    expect(wrapper.find('.console-dock-scroll').exists()).toBe(false)
    expect(wrapper.find('.sidebar-footer-action[aria-label="Collapse"]').exists()).toBe(true)
    expect(document.body.classList.contains('console-sidebar-open')).toBe(false)
  })
})
