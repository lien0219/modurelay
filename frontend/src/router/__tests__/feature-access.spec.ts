import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

type NavigationGuard = (
  to: Record<string, any>,
  from: Record<string, any>,
  next: ReturnType<typeof vi.fn>
) => Promise<void>

const routerHarness = vi.hoisted(() => ({
  guard: null as NavigationGuard | null,
  routes: [] as Array<Record<string, any>>,
  resolve: null as null | ((path: string) => { name: unknown; matched: unknown[] }),
}))

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: true,
  isAdmin: false,
  isSimpleMode: false,
  hasPendingAuthSession: false,
}))

const appStore = vi.hoisted(() => ({
  siteName: 'Sub2API',
  backendModeEnabled: false,
  publicSettingsLoaded: false,
  cachedPublicSettings: null as null | {
    tool_center_enabled?: boolean
    payment_enabled?: boolean
    crypto_recharge_enabled?: boolean
    risk_control_enabled?: boolean
    activity_center_enabled?: boolean
    canvas_enabled?: boolean
    subscription_enabled?: boolean
    invoice_enabled?: boolean
    custom_menu_items?: []
  },
  fetchPublicSettings: vi.fn(),
}))

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>()
  return {
    ...actual,
    createWebHistory: vi.fn(() => actual.createMemoryHistory()),
    createRouter: vi.fn((options: { routes: Array<Record<string, any>> }) => {
      routerHarness.routes = options.routes
      const router = actual.createRouter({ ...options, history: actual.createMemoryHistory() })
      routerHarness.resolve = (path) => {
        const resolved = router.resolve(path)
        return { name: resolved.name, matched: resolved.matched }
      }
      const beforeEach = router.beforeEach.bind(router)
      router.beforeEach = (guard) => {
        routerHarness.guard = guard as NavigationGuard
        return beforeEach(guard)
      }
      return router
    }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [] }),
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn(),
  }),
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false },
  }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn(),
  }),
}))

function createDeferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

function runGuard(meta: Record<string, unknown>, path: string) {
  if (!routerHarness.guard) {
    throw new Error('router guard was not registered')
  }

  const next = vi.fn()
  const navigation = routerHarness.guard(
    {
      path,
      fullPath: path,
      name: 'FeatureRoute',
      params: {},
      meta: { requiresAuth: true, ...meta },
    },
    {},
    next
  )
  return { navigation, next }
}

describe('feature route guard', () => {
  beforeAll(async () => {
    await import('@/router')
  })

  beforeEach(() => {
    authStore.isAuthenticated = true
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = false
    appStore.cachedPublicSettings = null
    appStore.fetchPublicSettings.mockReset()
  })

  it('routes the removed AI learning URL to the existing 404 page', () => {
    expect(routerHarness.resolve?.('/ai-learning').name).toBe('NotFound')
  })

  it.each([true, false])('gates crypto recharge independently of legacy payment (%s)', async (enabled) => {
    appStore.cachedPublicSettings = { payment_enabled: false, crypto_recharge_enabled: enabled }
    appStore.publicSettingsLoaded = true
    const route = routerHarness.routes.find(item => item.path === '/crypto-recharge')
    expect(route?.meta.requiresAuth).toBe(true)
    expect(route?.meta.requiresPayment).toBeUndefined()
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, '/crypto-recharge')
    await navigation
    if (enabled) expect(next).toHaveBeenCalledWith()
    else expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it.each([true, false])('keeps order history reachable with legacy payments off and on-chain entry %s', async (enabled) => {
    appStore.cachedPublicSettings = { payment_enabled: false, crypto_recharge_enabled: enabled }
    appStore.publicSettingsLoaded = true
    const route = routerHarness.routes.find(item => item.path === '/orders')
    expect(route?.meta.requiresAuth).toBe(true)
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, '/orders')
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it('keeps invoice history reachable when new applications and payments are disabled', async () => {
    appStore.cachedPublicSettings = { invoice_enabled: false, payment_enabled: false }
    appStore.publicSettingsLoaded = true
    const route = routerHarness.routes.find(item => item.path === '/invoices')
    expect(route?.meta.requiresAuth).toBe(true)
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, '/invoices')
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it.each(['/admin/orders', '/admin/orders/dashboard'])('keeps %s available to administrators during payment shutdown', async path => {
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { payment_enabled: false, crypto_recharge_enabled: false }
    appStore.publicSettingsLoaded = true
    const route = routerHarness.routes.find(item => item.path === path)
    expect(route?.meta.requiresAdmin).toBe(true)
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, path)
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it('requires administrator access for invoice management', async () => {
    const route = routerHarness.routes.find(item => item.path === '/admin/invoices')
    expect(route?.meta.requiresAdmin).toBe(true)
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, '/admin/invoices')
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('requires administrator access for support ticket management', async () => {
    const route = routerHarness.routes.find(item => item.path === '/admin/tickets')
    expect(route?.meta.requiresAuth).toBe(true)
    expect(route?.meta.requiresAdmin).toBe(true)
    const { navigation, next } = runGuard({ ...route?.meta, titleKey: undefined }, '/admin/tickets')
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('waits for the first public-settings request before deciding payment access', async () => {
    const deferred = createDeferred<{ payment_enabled: boolean }>()
    appStore.fetchPublicSettings.mockImplementation(async () => {
      const settings = await deferred.promise
      appStore.cachedPublicSettings = settings
      appStore.publicSettingsLoaded = true
      return settings
    })

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase')

    await vi.waitFor(() => expect(appStore.fetchPublicSettings).toHaveBeenCalledTimes(1))
    expect(next).not.toHaveBeenCalled()

    deferred.resolve({ payment_enabled: true })
    await navigation
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, '/purchase'],
    ['risk control', { requiresRiskControl: true }, '/admin/risk-control'],
    ['subscription', { requiresSubscription: true }, '/subscriptions'],
  ])('does not treat a failed %s settings load as explicitly disabled', async (_name, meta, path) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.fetchPublicSettings.mockResolvedValue(null)

    const { navigation, next } = runGuard(meta, path)
    await navigation

    expect(appStore.publicSettingsLoaded).toBe(false)
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, { payment_enabled: false }, '/dashboard'],
    [
      'risk control',
      { requiresRiskControl: true },
      { risk_control_enabled: false },
      '/admin/settings',
    ],
    ['subscription', { requiresSubscription: true }, { subscription_enabled: false }, '/dashboard'],
  ])('redirects when loaded settings explicitly disable %s', async (_name, meta, settings, target) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.cachedPublicSettings = settings
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard(meta, '/feature')
    await navigation

    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith(target)
  })

  it('allows the activity center only when the opt-in setting is enabled', async () => {
    appStore.cachedPublicSettings = { activity_center_enabled: true }
    appStore.publicSettingsLoaded = true

    const enabled = runGuard({}, '/activities')
    await enabled.navigation
    expect(enabled.next).toHaveBeenCalledOnce()
    expect(enabled.next).toHaveBeenCalledWith()

    appStore.cachedPublicSettings = { activity_center_enabled: false }
    const disabled = runGuard({}, '/activities')
    await disabled.navigation
    expect(disabled.next).toHaveBeenCalledOnce()
    expect(disabled.next).toHaveBeenCalledWith('/dashboard')
  })

  it('blocks toolbox routes when the tool center is explicitly disabled', async () => {
    appStore.cachedPublicSettings = { tool_center_enabled: false }
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard({}, '/tools/json')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('allows toolbox routes when the tool center is enabled', async () => {
    appStore.cachedPublicSettings = { tool_center_enabled: true }
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard({}, '/tools/json')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('fails closed for toolbox routes when public settings are unavailable', async () => {
    appStore.cachedPublicSettings = null
    appStore.publicSettingsLoaded = false

    const { navigation, next } = runGuard({}, '/tools/json')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it.each(['/canvas', '/canvas/editor', '/canvas/video'])(
    'blocks %s when the canvas feature is disabled',
    async (path) => {
      appStore.cachedPublicSettings = { canvas_enabled: false }
      appStore.publicSettingsLoaded = true

      const { navigation, next } = runGuard({}, path)
      await navigation

      expect(next).toHaveBeenCalledOnce()
      expect(next).toHaveBeenCalledWith('/dashboard')
    },
  )

  it('requires authentication for the canvas and preserves the requested route', async () => {
    authStore.isAuthenticated = false

    const { navigation, next } = runGuard({}, '/canvas')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith({
      path: '/login',
      query: { redirect: '/canvas' },
    })
  })

  it('keeps legacy canvas project links compatible with the editor route', () => {
    const homeRoute = routerHarness.routes.find(route => route.path === '/canvas')
    const editorRoute = routerHarness.routes.find(route => route.path === '/canvas/editor')

    expect(homeRoute?.name).toBe('CanvasHome')
    expect(editorRoute?.name).toBe('CanvasEditor')
    expect(homeRoute?.beforeEnter({ query: {}, hash: '' })).toBe(true)
    expect(homeRoute?.beforeEnter({
      query: { project: '17', focus: 'image-1' },
      hash: '#result',
    })).toEqual({
      name: 'CanvasEditor',
      query: { project: '17', focus: 'image-1' },
      hash: '#result',
    })
  })
})

describe('subscription route guard (opt-out flag)', () => {
  beforeEach(() => {
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = true
    appStore.fetchPublicSettings.mockReset()
  })

  it.each([
    ['missing key', {}],
    ['explicit true', { subscription_enabled: true }],
  ])('lets /subscriptions through when the flag is %s', async (_name, settings) => {
    appStore.cachedPublicSettings = settings

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('sends admins to the admin dashboard when subscriptions are disabled', async () => {
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { subscription_enabled: false }

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledWith('/admin/dashboard')
  })
})
