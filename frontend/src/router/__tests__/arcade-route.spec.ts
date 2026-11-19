import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ checkAuth: vi.fn(), isAuthenticated: false, isAdmin: false, isSimpleMode: false }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ siteName: 'ModuRelay', backendModeEnabled: false, cachedPublicSettings: null }) }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/stores/adminCompliance', () => ({ useAdminComplianceStore: () => ({}) }))
vi.mock('@/composables/useNavigationLoading', () => ({ useNavigationLoadingState: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn() }) }))
vi.mock('@/composables/useRoutePrefetch', () => ({ useRoutePrefetch: () => ({ triggerPrefetch: vi.fn() }) }))
vi.mock('@/router/title', () => ({ resolveRouteDocumentTitle: () => 'Arcade' }))

afterEach(() => { vi.restoreAllMocks() })

describe('arcade route', () => {
  it('lazy-loads a user route protected by authentication', async () => {
    const { default: router } = await import('@/router')
    const record = router.getRoutes().find(route => route.name === 'Arcade')

    expect(record?.path).toBe('/arcade')
    expect(record?.meta.requiresAuth).toBe(true)
    expect(record?.meta.requiresAdmin).toBe(false)
    expect(record?.meta.titleKey).toBe('nav.arcade')
    expect(typeof record?.components?.default).toBe('function')
  })
})
