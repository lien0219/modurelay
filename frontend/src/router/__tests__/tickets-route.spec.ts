import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ checkAuth: vi.fn(), isAuthenticated: false, isAdmin: false, isSimpleMode: false }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ siteName: 'ModuRelay', backendModeEnabled: false, cachedPublicSettings: null }) }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/stores/adminCompliance', () => ({ useAdminComplianceStore: () => ({}) }))
vi.mock('@/composables/useNavigationLoading', () => ({ useNavigationLoadingState: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn() }) }))
vi.mock('@/composables/useRoutePrefetch', () => ({ useRoutePrefetch: () => ({ triggerPrefetch: vi.fn() }) }))
vi.mock('@/router/title', () => ({ resolveRouteDocumentTitle: () => 'My tickets' }))

afterEach(() => { vi.restoreAllMocks() })

describe('user tickets route', () => {
  it('requires authentication and uses the support navigation title', async () => {
    const { default: router } = await import('@/router')
    const record = router.getRoutes().find(route => route.name === 'Tickets')

    expect(record?.path).toBe('/tickets')
    expect(record?.meta.requiresAuth).toBe(true)
    expect(record?.meta.requiresAdmin).toBe(false)
    expect(record?.meta.titleKey).toBe('nav.supportTickets')
  })
})

describe('admin tickets route', () => {
  it('requires an authenticated administrator', async () => {
    const { default: router } = await import('@/router')
    const record = router.getRoutes().find(route => route.name === 'AdminTickets')

    expect(record?.path).toBe('/admin/tickets')
    expect(record?.meta.requiresAuth).toBe(true)
    expect(record?.meta.requiresAdmin).toBe(true)
  })
})


describe('admin live support route', () => {
  it('keeps the workbench behind the administrator guard', async () => {
    const { default: router } = await import('@/router')
    const record = router.getRoutes().find(route => route.name === 'AdminSupportChat')

    expect(record?.path).toBe('/admin/support-chat')
    expect(record?.meta.requiresAuth).toBe(true)
    expect(record?.meta.requiresAdmin).toBe(true)
  })
})
