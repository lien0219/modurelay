import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from '@/App.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAdminComplianceStore } from '@/stores/adminCompliance'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useAnnouncementStore } from '@/stores/announcements'
import type { PublicSettings, User } from '@/types'
import type { SupportChatDetail } from '@/api/supportChat'

const { readAvailability, readAccount, readGuest } = vi.hoisted(() => ({
  readAvailability: vi.fn(async () => 'offline'),
  readAccount: vi.fn<(token: string) => Promise<SupportChatDetail | null>>(async () => null),
  readGuest: vi.fn<() => Promise<SupportChatDetail | null>>(async () => null)
}))
vi.mock('@/api/supportChat', async importOriginal => ({
  ...await importOriginal<typeof import('@/api/supportChat')>(),
  visitorSupportChatAPI: { get: readGuest, availability: readAvailability },
  accountSupportChatAPI: { get: readAccount }
}))

vi.mock('@/api/setup', () => ({
  getSetupStatus: async () => ({ needs_setup: false })
}))

enableAutoUnmount(afterEach)

const page = { template: '<main>Route content</main>' }
const consolePage = {
  components: { AppLayout },
  template: '<AppLayout :enable-onboarding="false">Console content</AppLayout>'
}
const consoleRoutes = [
  ['/dashboard', 'Dashboard'],
  ['/admin/dashboard', 'AdminDashboard'],
  ['/tickets', 'Tickets'],
  ['/portal', 'Portal'],
  ['/station', 'Station'],
  ['/canvas/editor', 'CanvasEditor'],
  ['/custom/:id', 'CustomPage']
] as const
const authRoutes = [
  ['/login', 'Login'],
  ['/register', 'Register'],
  ['/email-verify', 'EmailVerify'],
  ['/forgot-password', 'ForgotPassword'],
  ['/reset-password', 'ResetPassword']
] as const

async function mountRoute({
  path = '/home',
  settings = {},
  locale = 'en',
  signedIn = false,
  role = 'user'
}: {
  path?: string
  settings?: Partial<PublicSettings>
  locale?: 'en' | 'zh'
  signedIn?: boolean
  role?: User['role']
} = {}) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...[['/home', 'Home'], ...authRoutes, ['/model-plaza', 'ModelPlaza']].map(([path, name]) => ({
        path, name, component: page, meta: { requiresAuth: false }
      })),
      ...consoleRoutes.map(([path, name]) => ({
        path, name, component: consolePage, meta: { requiresAuth: true, requiresAdmin: name === 'AdminDashboard' }
      }))
    ]
  })
  const pinia = createPinia()
  const app = useAppStore(pinia)
  app.cachedPublicSettings = {
    home_content: '',
    compact_home_enabled: false,
    subscription_enabled: false,
    model_plaza_enabled: true,
    model_plaza_require_auth: false,
    ...settings
  } as PublicSettings
  vi.spyOn(app, 'fetchPublicSettings').mockImplementation(async () => app.cachedPublicSettings)
  const auth = useAuthStore(pinia)
  if (signedIn) {
    auth.token = 'test-session'
    auth.user = { id: 1, role } as User
    vi.spyOn(useAnnouncementStore(pinia), 'fetchAnnouncements').mockResolvedValue(undefined)
    vi.spyOn(useAdminComplianceStore(pinia), 'fetchStatus').mockImplementation(async () => ({
      required: false, version: '', document_path_zh: '', document_path_en: '',
      document_url_zh: '', document_url_en: '', ack_phrase_zh: '', ack_phrase_en: ''
    }))
  }

  await router.push(path)
  const i18n = createI18n({ legacy: false, locale, messages: { en, zh } })
  const wrapper = mount(App, {
    attachTo: document.body,
    global: {
      plugins: [pinia, router, i18n],
      stubs: {
        NavigationProgress: true, WorkspaceModeTransition: true, Toast: true, AnnouncementPopup: true,
        AdminComplianceDialog: true, AppHeader: true, AppSidebar: true
      }
    }
  })
  await vi.dynamicImportSettled()
  await flushPromises()
  return { wrapper, router, auth, app }
}

const trigger = '[data-testid="public-support-trigger"]'
const panel = '[data-testid="public-support-panel"]'

async function openSupport(wrapper: Awaited<ReturnType<typeof mountRoute>>['wrapper']) {
  await wrapper.get(trigger).trigger('click')
  await flushPromises()
  return wrapper.get(panel)
}

async function openFaq(wrapper: Awaited<ReturnType<typeof mountRoute>>['wrapper']) {
  const help = await openSupport(wrapper)
  await help.get('[data-testid="public-support-faq-view"]').trigger('click')
  return help
}

describe('official public help entry', () => {
  it.each(['/home', '/login', '/register', '/dashboard'])('hides the disabled support entry on %s and restores it when enabled', async path => {
    const { wrapper, app } = await mountRoute({ path, signedIn: path === '/dashboard', settings: { support_entry_enabled: false } })
    expect(wrapper.find(trigger).exists()).toBe(false)
    app.cachedPublicSettings = { ...app.cachedPublicSettings!, support_entry_enabled: true }
    await vi.dynamicImportSettled()
    await flushPromises()
    expect(wrapper.find(trigger).exists()).toBe(true)
    await openSupport(wrapper)
    expect(wrapper.find(panel).exists()).toBe(true)
    app.cachedPublicSettings = { ...app.cachedPublicSettings!, support_entry_enabled: false }
    await flushPromises()
    expect(wrapper.find(trigger).exists()).toBe(false)
    expect(wrapper.find(panel).exists()).toBe(false)
  })

  it('waits for public settings before displaying the support entry', async () => {
    const { wrapper, app } = await mountRoute({ path: '/login' })
    app.cachedPublicSettings = null
    await flushPromises()
    expect(wrapper.find(trigger).exists()).toBe(false)
  })

  it('fits a closed conversation panel to its transcript and keeps the restart action visible', async () => {
    readGuest.mockResolvedValueOnce({
      conversation: { id: 72, status: 'closed', updated_at: '2026-12-04T00:00:00Z', unread: false },
      messages: [{ id: 91, sender: 'admin', content: 'Your issue is resolved.', created_at: '2026-12-04T00:00:00Z' }],
      has_older: false
    })
    const { wrapper } = await mountRoute()
    const help = await openSupport(wrapper)

    expect(help.classes()).toContain('public-support__panel--chat-ended')
    expect(help.get('.support-live-chat').classes()).toContain('is-closed')
    expect(help.get('.support-live-chat__actions .support-live-chat__new').exists()).toBe(true)
  })

  it('shows a live unread reply notice while the chat is closed and clears it after the reply is visible', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
    const waiting: SupportChatDetail = {
      conversation: { id: 82, status: 'waiting', updated_at: '2026-12-04T00:00:00Z', unread: false },
      messages: [{ id: 90, sender: 'visitor', content: 'Can you help?', created_at: '2026-12-04T00:00:00Z' }],
      has_older: false
    }
    const replied: SupportChatDetail = {
      ...waiting,
      conversation: { ...waiting.conversation, status: 'active' },
      messages: [...waiting.messages, { id: 91, sender: 'admin', content: 'I can help with that.', created_at: '2026-12-04T00:01:00Z' }]
    }
    readGuest.mockReset().mockResolvedValueOnce(waiting).mockResolvedValueOnce(waiting).mockResolvedValue(replied)
    const { wrapper } = await mountRoute()
    try {
      const chat = await openSupport(wrapper)
      await chat.get('[data-testid="public-support-faq-view"]').trigger('click')
      await flushPromises()
      await chat.get('.public-support__close').trigger('click')
      await flushPromises()
      expect(readGuest).toHaveBeenCalledTimes(2)

      await vi.advanceTimersByTimeAsync(15_000)
      await flushPromises()
      expect(wrapper.get('[data-testid="public-support-reply-dot"]').exists()).toBe(true)
      expect(wrapper.get('[data-testid="public-support-reply-notice"]').text()).toBe('Support has replied. Click to view the conversation.')
      expect(wrapper.get('[data-testid="public-support-reply-status"]').attributes('aria-atomic')).toBe('true')

      const faq = await openSupport(wrapper)
      expect(faq.find('[data-testid="public-support-reply-notice"]').exists()).toBe(false)
      expect(faq.get('[data-testid="public-support-chat-unread"]').exists()).toBe(true)
      await faq.get('[data-testid="public-support-chat-view"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-testid="public-support-reply-dot"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="public-support-reply-notice"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="public-support-chat-unread"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
      readGuest.mockReset().mockResolvedValue(null)
    }
  })

  it.each(['faq', 'close'])('preserves the current customer draft after %s', async action => {
    const { wrapper } = await mountRoute()
    await openSupport(wrapper)
    await wrapper.get('[data-testid="support-chat-input"]').setValue('Unsaved customer question')
    if (action === 'faq') {
      await wrapper.get('[data-testid="public-support-faq-view"]').trigger('click')
      await wrapper.get('[data-testid="public-support-chat-view"]').trigger('click')
    } else {
      await wrapper.get('.public-support__close').trigger('click')
      await openSupport(wrapper)
    }
    await flushPromises()
    expect(wrapper.get<HTMLTextAreaElement>('[data-testid="support-chat-input"]').element.value).toBe('Unsaved customer question')
  })

  it('clears the transcript and draft when the account changes, without adopting guest history', async () => {
    const fixture = (id: number, content: string): SupportChatDetail => ({
      conversation: { id: id + 10, participant_type: 'account', account_user_id: id, status: 'waiting', updated_at: '2026-12-04T00:00:00Z', unread: false },
      messages: [{ id, sender: 'visitor', content, created_at: '2026-12-04T00:00:00Z' }],
      has_older: false
    })
    readGuest.mockClear()
    readAccount.mockImplementation(token => token === 'test-session' ? Promise.resolve(fixture(1, 'First account only')) : Promise.resolve(fixture(2, 'Second account only')))
    try {
      const { wrapper, auth } = await mountRoute({ signedIn: true })
      const help = await openSupport(wrapper)
      expect(help.get('[role="log"]').text()).toContain('First account only')
      await help.get('[data-testid="support-chat-input"]').setValue('Unsaved first account draft')
      auth.token = 'second-account-session'
      auth.user = { id: 2, role: 'user' } as User
      await flushPromises()
      const replacement = wrapper.get(panel)
      expect(replacement.get('[role="log"]').text()).not.toContain('First account only')
      expect(replacement.get('[role="log"]').text()).toContain('Second account only')
      expect(replacement.get<HTMLTextAreaElement>('[data-testid="support-chat-input"]').element.value).toBe('')
      expect(readGuest).not.toHaveBeenCalled()
      auth.token = null
      auth.user = null
      await flushPromises()
      expect(wrapper.get(panel).get('[role="log"]').text()).not.toContain('Second account only')
      expect(readGuest).toHaveBeenCalled()
    } finally {
      readAccount.mockReset().mockResolvedValue(null)
    }
  })

  it('shows verified availability separately from the conversation, and only checks while chat is open', async () => {
    readAvailability.mockClear()
    readAvailability.mockResolvedValueOnce('online').mockResolvedValueOnce('offline').mockRejectedValueOnce(new Error('unavailable'))
    const { wrapper } = await mountRoute()
    expect(readAvailability).not.toHaveBeenCalled()
    const help = await openSupport(wrapper)
    const availability = () => help.get('[data-testid="support-chat-availability"]')
    const switchView = async (view: string) => {
      await help.get(`[data-testid="public-support-${view}-view"]`).trigger('click')
      await flushPromises()
    }
    expect(availability().attributes('data-availability')).toBe('online')
    expect(availability().get('svg').attributes('aria-hidden')).toBe('true')
    await switchView('faq')
    expect(help.find('[data-testid="support-chat-availability"]').exists()).toBe(false)
    expect(readAvailability).toHaveBeenCalledTimes(1)
    await switchView('chat')
    expect(availability().attributes('data-availability')).toBe('offline')
    expect(help.get<HTMLTextAreaElement>('[data-testid="support-chat-input"]').element.disabled).toBe(false)
    await switchView('faq')
    await switchView('chat')
    expect(availability().attributes('data-availability')).toBe('unknown')
  })

  it('lets an anonymous visitor search and find help links without navigating away', async () => {
    const { wrapper, router } = await mountRoute({ settings: {
      doc_url: 'https://docs.example.com/start',
      contact_info: 'Email: support@example.com',
      telegram_support_username: '@ExampleSupport'
    } })
    const help = await openFaq(wrapper)
    expect(help.get('a[href="/model-plaza"]').text()).toContain('Model Plaza')
    await help.get('input[type="search"]').setValue('Ｂａｓｅ URL')
    expect(help.findAll('summary').map((item) => item.text())).toEqual(['Where do I find the Base URL?'])
    expect(help.get('a[href="https://docs.example.com/start"]').text()).toContain('documentation')
    expect(help.text()).toContain('Email: support@example.com')
    expect(help.get('a[href="https://t.me/ExampleSupport"]').text()).toContain('Telegram')
    expect(router.currentRoute.value.path).toBe('/home')
  })

  it('keeps contact and the explicit login-to-ticket link available when nothing matches', async () => {
    const { wrapper } = await mountRoute({ path: '/login', locale: 'zh', settings: { contact_info: 'QQ: 123456' } })
    const help = await openFaq(wrapper)
    await help.get('input[type="search"]').setValue('找不到的搜索词')
    expect(help.get('[role="status"]').text()).toContain('没有找到匹配的常见问题')
    expect(help.text()).toContain('QQ: 123456')
    const ticket = help.get('a[href^="/login?"]')
    expect(ticket.text()).toBe('登录后提交工单')
    expect(new URL(ticket.attributes('href'), window.location.origin).searchParams.get('redirect')).toBe('/tickets')
  })

  it.each(['https://gateway.example.com/relay', 'https://gateway.example.com/relay/v1/'])(
    'shows the configured OpenAI-compatible Base URL without duplicating the version path (%s)',
    async (api_base_url) => {
      const { wrapper } = await mountRoute({ settings: { api_base_url } })
      const help = await openFaq(wrapper)
      await help.get('input[type="search"]').setValue('Base URL')
      expect(help.get('code').text()).toBe('https://gateway.example.com/relay/v1')
    }
  )

  it('does not link or display credentials accidentally included in a configured API URL', async () => {
    const { wrapper } = await mountRoute({ settings: { api_base_url: 'https://user:sample@example.test/path' } })
    const help = await openFaq(wrapper)
    expect(help.find('code').exists()).toBe(false)
    expect(help.text()).not.toContain('user:sample')
  })

  it('opens the existing ticket page for a signed-in user', async () => {
    const { wrapper } = await mountRoute({ signedIn: true })
    expect((await openSupport(wrapper)).get('a[href="/tickets"]').text()).toBe('Submit a ticket')
  })

  it.each([{ model_plaza_enabled: false }, { model_plaza_require_auth: true }])(
    'does not link an anonymous visitor to the catalog with settings %o',
    async (settings) => {
      const { wrapper } = await mountRoute({ settings })
      expect((await openFaq(wrapper)).find('a[href="/model-plaza"]').exists()).toBe(false)
    }
  )

  it('does not turn unsupported URLs or contact text into links or rendered markup', async () => {
    const { wrapper } = await mountRoute({ settings: {
      doc_url: 'file:///not-public', contact_info: '<strong>contact text</strong>', telegram_support_username: 'not/a/username'
    } })
    const help = await openFaq(wrapper)
    expect(help.text()).toContain('<strong>contact text</strong>')
    expect(help.find('strong').exists()).toBe(false)
    expect(help.findAll('a[target="_blank"]')).toHaveLength(0)
  })

  it('moves focus into the panel and returns focus to the trigger on Escape', async () => {
    const { wrapper } = await mountRoute()
    const heading = (await openSupport(wrapper)).get('h2')
    expect(document.activeElement).toBe(heading.element)
    await heading.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(wrapper.find(panel).exists()).toBe(false)
    expect(wrapper.get(trigger).attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(wrapper.get(trigger).element)
  })

  it.each(authRoutes)('keeps the entry visible on the public auth route %s', async (path) => {
    const { wrapper } = await mountRoute({ path })
    expect(wrapper.get(trigger).text()).toBe('Help & support')
  })

  it.each([{ home_content: '<main>Custom Home</main>' }, { home_content: 'https://example.com/custom-home' }, { compact_home_enabled: true }])(
    'stays out of alternate homepage settings %o',
    async (settings) => {
      const { wrapper } = await mountRoute({ settings })
      expect(wrapper.find(trigger).exists()).toBe(false)
    }
  )

  it.each(['/portal', '/station', '/canvas/editor', '/custom/external'])('stays out of unrelated route %s', async (path) => {
    const { wrapper } = await mountRoute({ path, signedIn: true, settings: {
      custom_menu_items: [{ id: 'external', label: 'External page', icon_svg: '', url: 'https://example.com', visibility: 'user', sort_order: 0 }]
    } })
    expect(wrapper.find(trigger).exists()).toBe(false)
  })

  it('does not mount console help without an authenticated session', async () => {
    const { wrapper } = await mountRoute({ path: '/dashboard' })
    expect(wrapper.find(trigger).exists()).toBe(false)
  })

  it('resets help on navigation between official public pages', async () => {
    const { wrapper, router } = await mountRoute()
    await openSupport(wrapper)
    await router.push('/login')
    await flushPromises()
    expect(wrapper.get(trigger).attributes('aria-expanded')).toBe('false')
    expect(wrapper.find(panel).exists()).toBe(false)
  })

  it('keeps the FAQ without exposing public chat in an admin-only deployment', async () => {
    const { wrapper } = await mountRoute({ path: '/admin/dashboard', signedIn: true, role: 'admin', settings: { backend_mode_enabled: true } })
    const help = await openSupport(wrapper)
    expect(help.find('[data-testid="support-live-chat"]').exists()).toBe(false)
    expect(help.get('input[type="search"]').exists()).toBe(true)
  })

  it('stays out of the login of an admin-only deployment', async () => {
    const { wrapper } = await mountRoute({ path: '/login', settings: { backend_mode_enabled: true } })
    expect(wrapper.find(trigger).exists()).toBe(false)
  })
})

function firePointer(element: HTMLElement, type: string, x: number, y: number, pointerType = 'mouse') {
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y })
  Object.defineProperties(event, {
    pointerId: { value: 1 },
    isPrimary: { value: true },
    pointerType: { value: pointerType }
  })
  element.dispatchEvent(event)
}

function mockLauncherGeometry(launcher: HTMLButtonElement) {
  const dock = new DOMRect(880, 650, 90, 84)
  Object.defineProperty(launcher.parentElement!, 'getBoundingClientRect', { value: () => dock })
  let patrolY = 0
  function getRect() {
    const offset = launcher.style.transform.match(/translate3d\((-?[\d.]+)px,\s*(-?[\d.]+)px/u)
    return new DOMRect(dock.x + Number(offset?.[1] ?? 0), dock.y + Number(offset?.[2] ?? 0) + patrolY, dock.width, dock.height)
  }
  Object.defineProperties(launcher, {
    getBoundingClientRect: { value: getRect },
    setPointerCapture: { value: vi.fn() },
    releasePointerCapture: { value: vi.fn() }
  })
  return { getRect, moveDuringPatrol: (y: number) => { patrolY = y } }
}

function desktopPatrol({ reduced = false, desktop = true, primaryTouch = false } = {}) {
  vi.spyOn(window, 'matchMedia').mockImplementation(query => ({
    matches: query.includes('prefers-reduced-motion')
      ? reduced
      : desktop && (!primaryTouch || !/\((hover|pointer):/.test(query)),
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn()
  } as unknown as MediaQueryList))
}

describe('public support mascot', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('keeps a decorative SVG and an accessible help button on sign-in pages', async () => {
    const { wrapper } = await mountRoute({ path: '/login' })
    const button = wrapper.get<HTMLButtonElement>(trigger)
    expect(button.attributes('aria-label')).toBe('Help & support')
    expect(button.get('svg[data-testid="public-support-mascot"]').attributes('aria-hidden')).toBe('true')
    const geometry = mockLauncherGeometry(button.element)
    firePointer(button.element, 'pointerdown', 900, 680)
    firePointer(button.element, 'pointermove', 400, 350)
    firePointer(button.element, 'pointerup', 400, 350)
    expect(geometry.getRect().x).toBe(880)
    button.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find(panel).exists()).toBe(true)
  })

  it.each(['mouse', 'touch'])('leaves the mascot at the release point without opening help with %s', async pointerType => {
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    firePointer(launcher.element, 'pointerdown', 900, 680, pointerType)
    firePointer(launcher.element, 'pointermove', 358, 305, pointerType)
    firePointer(launcher.element, 'pointerup', 358, 305, pointerType)
    launcher.element.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }))
    await flushPromises()
    expect(geometry.getRect().x).toBe(338)
    expect(geometry.getRect().y).toBe(275)
    expect(wrapper.find(panel).exists()).toBe(false)
    launcher.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    expect(wrapper.find(panel).exists()).toBe(true)
    expect(geometry.getRect().x).toBe(338)
  })

  it('clamps the full launcher in view and anchors help to the new position', async () => {
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    firePointer(launcher.element, 'pointerdown', 900, 680)
    firePointer(launcher.element, 'pointermove', -300, -200)
    firePointer(launcher.element, 'pointerup', -300, -200)
    await flushPromises()
    const rect = geometry.getRect()
    expect(rect.x).toBeGreaterThanOrEqual(0)
    expect(rect.y).toBeGreaterThanOrEqual(0)
    expect(rect.x).toBeLessThan(30)
    expect(rect.y).toBeLessThan(30)
    launcher.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()
    const help = wrapper.get<HTMLElement>(panel).element
    expect(parseFloat(help.style.left)).toBeLessThan(35)
    expect(parseFloat(help.style.top)).toBeGreaterThan(rect.bottom)
  })

  it.each([['/dashboard', 'user'], ['/admin/dashboard', 'admin']] as const)(
    'patrols and speaks by default on signed-in desktop %s and stays draggable',
    async (path, role) => {
      vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
      desktopPatrol()
      const { wrapper } = await mountRoute({ path, signedIn: true, role })
      expect(wrapper.findAll(trigger)).toHaveLength(1)
      const launcher = wrapper.get<HTMLButtonElement>(trigger)
      const geometry = mockLauncherGeometry(launcher.element)
      const animation = { cancel: vi.fn(), onfinish: null as (() => void) | null }
      const animate = vi.fn(() => animation)
      Object.defineProperty(launcher.element, 'animate', { value: animate })
      vi.advanceTimersByTime(7_999)
      expect(animate).not.toHaveBeenCalled()
      vi.advanceTimersByTime(1)
      expect(animate).toHaveBeenCalledOnce()
      animation.onfinish?.()
      await flushPromises()
      expect(wrapper.get('[data-testid="public-support-speech"]').text()).toBe('Time for a stretch.')
      firePointer(launcher.element, 'pointerdown', 900, 680)
      firePointer(launcher.element, 'pointermove', 840, 620)
      firePointer(launcher.element, 'pointerup', 840, 620)
      await flushPromises()
      expect(geometry.getRect().x).toBe(820)
      const help = await openSupport(wrapper)
      expect(help.find('a[href="/tickets"]').exists()).toBe(true)
      expect(help.get('[role="switch"]').attributes('aria-checked')).toBe('false')
    }
  )

  it('waits until scrolling in a console content container stops', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute({ path: '/admin/dashboard', signedIn: true, role: 'admin' })
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(), onfinish: null }
    const animate = vi.fn(() => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    const scrollContainer = wrapper.get('.app-main-content').element
    vi.advanceTimersByTime(5_000)
    scrollContainer.dispatchEvent(new Event('scroll'))
    vi.advanceTimersByTime(7_999)
    expect(animate).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(animate).toHaveBeenCalledOnce()
    scrollContainer.dispatchEvent(new Event('scroll'))
    expect(animation.cancel).toHaveBeenCalledOnce()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
  })

  it('patrols despite casual mouse movement away from the launcher', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const animate = vi.fn(() => ({ cancel: vi.fn(), onfinish: null }))
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    for (let step = 0; step < 7; step++) {
      vi.advanceTimersByTime(1_000)
      firePointer(document.body, 'pointermove', 400 + step, 320)
    }
    vi.advanceTimersByTime(1_000)
    expect(animate).toHaveBeenCalledOnce()
  })

  it('resumes a hover-paused patrol and speaks without needing the pointer to leave', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const motion = { cancel: vi.fn(), pause: vi.fn(), play: vi.fn(), onfinish: null as (() => void) | null }
    Object.defineProperty(launcher.element, 'animate', { value: () => motion })
    vi.advanceTimersByTime(8_000)
    firePointer(launcher.element, 'pointermove', 900, 680)
    expect(motion.pause).toHaveBeenCalledOnce()
    vi.advanceTimersByTime(300)
    firePointer(launcher.element, 'pointermove', 902, 679)
    vi.advanceTimersByTime(599)
    expect(motion.play).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
    vi.advanceTimersByTime(1)
    expect(motion.play).toHaveBeenCalledOnce()
    motion.onfinish?.()
    await flushPromises()
    expect(wrapper.get('[data-testid="public-support-speech"]').text()).toBe('Time for a stretch.')
  })

  it('cancels a hover-paused patrol when the user clicks another control', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const motion = { cancel: vi.fn(), pause: vi.fn(), play: vi.fn(), onfinish: null }
    Object.defineProperty(launcher.element, 'animate', { value: () => motion })
    vi.advanceTimersByTime(8_000)
    firePointer(launcher.element, 'pointermove', 900, 680)
    expect(motion.pause).toHaveBeenCalledOnce()
    firePointer(document.body, 'pointerdown', 400, 320)
    expect(motion.cancel).not.toHaveBeenCalled()
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    vi.advanceTimersByTime(1_000)
    expect(motion.cancel).toHaveBeenCalledOnce()
    expect(motion.play).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
  })

  it('patrols and speaks on signed-in home even with a CSS-hidden announcement in the DOM', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute({ signedIn: true })
    const hiddenAnnouncement = document.createElement('div')
    hiddenAnnouncement.setAttribute('role', 'dialog')
    hiddenAnnouncement.setAttribute('aria-modal', 'true')
    hiddenAnnouncement.style.display = 'none'
    document.body.append(hiddenAnnouncement)
    try {
      const launcher = wrapper.get<HTMLButtonElement>(trigger)
      mockLauncherGeometry(launcher.element)
      const motion = { cancel: vi.fn(), onfinish: null as (() => void) | null }
      const animate = vi.fn(() => motion)
      Object.defineProperty(launcher.element, 'animate', { value: animate })
      vi.advanceTimersByTime(28_000)
      expect(animate).toHaveBeenCalledOnce()
      motion.onfinish?.()
      await flushPromises()
      expect(wrapper.get('[data-testid="public-support-speech"]').text()).toBe('Time for a stretch.')
    } finally {
      hiddenAnnouncement.remove()
    }
  })

  it('waits until a rendered modal is closed before patrolling', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const modal = document.createElement('div')
    modal.setAttribute('role', 'dialog')
    modal.setAttribute('aria-modal', 'true')
    // jsdom has no layout; provide a box like the real visible home scrim.
    const bounds = [new DOMRect(0, 0, 1024, 768)]
    Object.defineProperty(modal, 'getClientRects', { value: () => bounds })
    document.body.append(modal)
    try {
      const launcher = wrapper.get<HTMLButtonElement>(trigger)
      mockLauncherGeometry(launcher.element)
      const animate = vi.fn(() => ({ cancel: vi.fn(), onfinish: null }))
      Object.defineProperty(launcher.element, 'animate', { value: animate })
      vi.advanceTimersByTime(8_000)
      expect(animate).not.toHaveBeenCalled()
      expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
      modal.remove()
      vi.advanceTimersByTime(8_000)
      expect(animate).toHaveBeenCalledOnce()
    } finally {
      modal.remove()
    }
  })

  it('patrols on a desktop with a mouse even when touch is the primary input', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol({ primaryTouch: true })
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const animate = vi.fn(() => ({ cancel: vi.fn(), onfinish: null }))
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(8_000)
    expect(animate).toHaveBeenCalledOnce()
  })

  it('waits out active scrolling and grabs the launcher at its visible patrol position', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(() => geometry.moveDuringPatrol(0)), pause: vi.fn(), play: vi.fn(), onfinish: null }
    const animate = vi.fn(() => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(5_000)
    window.dispatchEvent(new Event('wheel'))
    vi.advanceTimersByTime(7_999)
    expect(animate).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(animate).toHaveBeenCalledTimes(1)
    geometry.moveDuringPatrol(-67)
    firePointer(launcher.element, 'pointerdown', 900, 613)
    firePointer(launcher.element, 'pointermove', 830, 577)
    firePointer(launcher.element, 'pointerup', 830, 577)
    launcher.element.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }))
    await flushPromises()
    expect(animation.cancel).toHaveBeenCalledTimes(1)
    expect(geometry.getRect().y).toBe(547)
    expect(wrapper.find(panel).exists()).toBe(false)
    vi.advanceTimersByTime(90_000)
    expect(animate).toHaveBeenCalledTimes(1)
  })

  it('restarts the patrol two minutes after release, from and back to the freely placed position', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(), pause: vi.fn(), play: vi.fn(), onfinish: null as (() => void) | null }
    const animate = vi.fn((_frames: Keyframe[]) => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    firePointer(launcher.element, 'pointerdown', 900, 680)
    firePointer(launcher.element, 'pointermove', 405, 386)
    vi.advanceTimersByTime(125_000)
    expect(animate).not.toHaveBeenCalled()
    firePointer(launcher.element, 'pointerup', 405, 386)
    await flushPromises()
    launcher.element.focus()
    vi.advanceTimersByTime(119_999)
    expect(animate).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(animate).toHaveBeenCalledTimes(1)
    const frames = animate.mock.calls[0][0]
    expect(frames[0].transform).toBe('translate3d(-495px, -294px, 0)')
    expect(frames.at(-1)?.transform).toEqual(frames[0].transform)
    animation.onfinish?.()
    await flushPromises()
    expect(geometry.getRect()).toMatchObject({ x: 385, y: 356 })
  })

  it('shows a silent, short-lived speech bubble without creating a chat dialog', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute({ locale: 'zh' })
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(), onfinish: null as (() => void) | null }
    const animate = vi.fn(() => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(8_000)
    animation.onfinish?.()
    await flushPromises()
    const speech = '[data-testid="public-support-speech"]'
    expect(wrapper.get(speech).text()).toBe('伸个懒腰。')
    expect(wrapper.get(speech).attributes('aria-hidden')).toBe('true')
    expect(wrapper.find(panel).exists()).toBe(false)
    vi.advanceTimersByTime(3_000)
    await flushPromises()
    expect(wrapper.find(speech).exists()).toBe(false)
    vi.advanceTimersByTime(116_999)
    expect(animate).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(1)
    expect(animate).toHaveBeenCalledTimes(2)
    animation.onfinish?.()
    await flushPromises()
    expect(wrapper.get(speech).text()).not.toBe('伸个懒腰。')
  })

  it('pauses patrol and speech while help is open and resumes after closing', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(() => geometry.moveDuringPatrol(0)), onfinish: null as (() => void) | null }
    const animate = vi.fn(() => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(8_000)
    expect(animate).toHaveBeenCalledTimes(1)
    geometry.moveDuringPatrol(-60)
    const help = await openSupport(wrapper)
    expect(animation.cancel).toHaveBeenCalledOnce()
    const originalStyle = help.attributes('style')
    vi.advanceTimersByTime(150_000)
    expect(animate).toHaveBeenCalledTimes(1)
    expect(help.attributes('style')).toBe(originalStyle)
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
    await help.get('button[aria-label="Close"]').trigger('click')
    vi.advanceTimersByTime(28_000)
    expect(animate).toHaveBeenCalledTimes(2)
    animation.onfinish?.()
    await flushPromises()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(true)
    await openSupport(wrapper)
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
  })

  it('cancels an active patrol in a background tab and waits before resuming', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const { wrapper } = await mountRoute()
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(launcher.element)
    const animation = { cancel: vi.fn(), onfinish: null as (() => void) | null }
    const animate = vi.fn(() => animation)
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(8_000)
    expect(animate).toHaveBeenCalledOnce()
    hidden.mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    expect(animation.cancel).toHaveBeenCalledOnce()
    vi.advanceTimersByTime(150_000)
    await flushPromises()
    expect(animate).toHaveBeenCalledOnce()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
    hidden.mockReturnValue(false)
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(27_999)
    expect(animate).toHaveBeenCalledOnce()
    vi.advanceTimersByTime(1)
    expect(animate).toHaveBeenCalledTimes(2)
  })

  it('keeps do not disturb across public home and console without preventing manual help or drag', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol()
    const { wrapper, router } = await mountRoute({ locale: 'zh', signedIn: true })
    const toggle = 'button[role="switch"][aria-label="不打扰"]'
    const help = await openSupport(wrapper)
    expect(help.get(toggle).attributes('aria-checked')).toBe('false')
    await help.get(toggle).trigger('click')
    expect(help.get(toggle).attributes('aria-checked')).toBe('true')
    await help.get('[data-testid="public-support-faq-view"]').trigger('click')
    await help.get('input[type="search"]').setValue('Base URL')
    expect(help.get('summary').text()).toContain('Base URL')
    await help.get('button[aria-label="关闭"]').trigger('click')

    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    const animate = vi.fn()
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(150_000)
    expect(animate).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
    firePointer(launcher.element, 'pointerdown', 900, 680)
    firePointer(launcher.element, 'pointermove', 400, 390)
    firePointer(launcher.element, 'pointerup', 400, 390)
    await flushPromises()
    expect(geometry.getRect()).toMatchObject({ x: 380, y: 360 })

    await router.push('/dashboard')
    await vi.dynamicImportSettled()
    await flushPromises()
    const remounted = await openSupport(wrapper)
    expect(remounted.get(toggle).attributes('aria-checked')).toBe('true')
    const newLauncher = wrapper.get<HTMLButtonElement>(trigger)
    mockLauncherGeometry(newLauncher.element)
    const animation = { cancel: vi.fn(), onfinish: null as (() => void) | null }
    const newAnimate = vi.fn(() => animation)
    Object.defineProperty(newLauncher.element, 'animate', { value: newAnimate })
    await remounted.get('button[aria-label="关闭"]').trigger('click')
    vi.advanceTimersByTime(150_000)
    expect(newAnimate).not.toHaveBeenCalled()

    const controls = await openSupport(wrapper)
    await controls.get(toggle).trigger('click')
    expect(controls.get(toggle).attributes('aria-checked')).toBe('false')
    await controls.get('button[aria-label="关闭"]').trigger('click')
    vi.advanceTimersByTime(8_000)
    expect(newAnimate).toHaveBeenCalledOnce()
    animation.onfinish?.()
    await flushPromises()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(true)
  })

  it.each([
    ['mobile home', '/home', false],
    ['mobile console', '/dashboard', false],
    ['desktop sign-in', '/login', true]
  ] as const)('does not offer do not disturb on %s', async (_name, path, desktop) => {
    desktopPatrol({ desktop })
    const { wrapper } = await mountRoute({ path, signedIn: path === '/dashboard' })
    expect((await openSupport(wrapper)).find('[role="switch"]').exists()).toBe(false)
  })

  it.each([
    ['/home', 'reduced motion', { reduced: true }],
    ['/home', 'a mobile viewport', { desktop: false }],
    ['/dashboard', 'reduced motion', { reduced: true }],
    ['/dashboard', 'a mobile viewport', { desktop: false }]
  ] as const)('skips autoplay on %s for %s without blocking touch drag', async (path, _reason, preferences) => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    desktopPatrol(preferences)
    const { wrapper } = await mountRoute({ path, signedIn: path === '/dashboard' })
    const launcher = wrapper.get<HTMLButtonElement>(trigger)
    const geometry = mockLauncherGeometry(launcher.element)
    const animate = vi.fn()
    Object.defineProperty(launcher.element, 'animate', { value: animate })
    vi.advanceTimersByTime(150_000)
    expect(animate).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="public-support-speech"]').exists()).toBe(false)
    firePointer(launcher.element, 'pointerdown', 900, 680, 'touch')
    firePointer(launcher.element, 'pointermove', 850, 630, 'touch')
    firePointer(launcher.element, 'pointerup', 850, 630, 'touch')
    await flushPromises()
    expect(geometry.getRect().x).toBe(830)
  })
})
