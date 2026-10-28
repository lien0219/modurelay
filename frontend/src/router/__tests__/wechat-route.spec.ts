import { describe, expect, it, vi } from 'vitest'

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: false,
  isAdmin: false,
  isSimpleMode: false,
}))

const appStore = vi.hoisted(() => ({
  siteName: 'Sub2API',
  backendModeEnabled: false,
  cachedPublicSettings: null as null | Record<string, unknown>,
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({
    customMenuItems: [],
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

describe('router WeChat OAuth route', () => {
  it('registers the WeChat callback route as a public route', async () => {
    const { default: router } = await import('@/router')
    const route = router.getRoutes().find((record) => record.name === 'WeChatOAuthCallback')

    expect(route?.path).toBe('/auth/wechat/callback')
    expect(route?.meta.requiresAuth).toBe(false)
    expect(route?.meta.title).toBe('WeChat OAuth Callback')
  })

  it('registers the WeChat payment callback route as a public route', async () => {
    const { default: router } = await import('@/router')
    const route = router.getRoutes().find((record) => record.name === 'WeChatPaymentOAuthCallback')

    expect(route?.path).toBe('/auth/wechat/payment/callback')
    expect(route?.meta.requiresAuth).toBe(false)
    expect(route?.meta.title).toBe('WeChat Payment Callback')
  })

  it('preserves scroll position for query-only updates on the same route and scrolls to top on route change', async () => {
    const { resolveRouterScrollBehavior } = await import('@/router')

    expect(
      resolveRouterScrollBehavior(
        { path: '/admin/ops', hash: '' },
        { path: '/admin/ops', hash: '', matched: [{}] },
        null
      )
    ).toBe(false)

    expect(
      resolveRouterScrollBehavior(
        { path: '/admin/ops', hash: '' },
        { path: '/admin/dashboard', hash: '', matched: [{}] },
        null
      )
    ).toEqual({ top: 0 })

    expect(
      resolveRouterScrollBehavior(
        { path: '/admin/ops', hash: '' },
        { path: '/', hash: '', matched: [] },
        null
      )
    ).toEqual({ top: 0 })

    expect(
      resolveRouterScrollBehavior(
        { path: '/admin/ops', hash: '' },
        { path: '/admin/dashboard', hash: '', matched: [{}] },
        { left: 0, top: 480 }
      )
    ).toEqual({ left: 0, top: 480 })
  })
})
