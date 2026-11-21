import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import type { ModelPlazaResponse } from '@/api/modelPlaza'
import ModelPlazaView from '../ModelPlazaView.vue'

const { getModelPlaza, fetchPublicSettings } = vi.hoisted(() => ({
  getModelPlaza: vi.fn(),
  fetchPublicSettings: vi.fn()
}))
const authState = reactive({ isAuthenticated: false })
const routeState = reactive<{ query: Record<string, string | string[] | undefined> }>({ query: {} })

vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => authState }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ fetchPublicSettings }) }))
vi.mock('vue-router', () => ({ useRoute: () => routeState }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { name: 'AppLayout', template: '<div data-testid="app-layout"><slot /></div>' }
}))
vi.mock('@/components/modelPlaza/PlazaNavBar.vue', () => ({
  default: { name: 'PlazaNavBar', template: '<nav data-testid="plaza-nav" />' }
}))
vi.mock('@/components/modelPlaza/ModelPlazaContent.vue', () => ({
  default: {
    name: 'ModelPlazaContent',
    props: { response: { type: Object, default: null }, loading: Boolean, error: Boolean, embedded: Boolean },
    template: '<section data-testid="model-plaza-content" />'
  }
}))

enableAutoUnmount(afterEach)

function catalog(): ModelPlazaResponse {
  return {
    description: 'Configured **pricing** description',
    groups: [{
      id: 8, name: 'Custom relay group', description: 'Existing group description',
      platform: 'openai', subscription_type: 'standard', rate_multiplier: 0.4,
      peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1,
      is_exclusive: false, image_rate_independent: false, image_rate_multiplier: 1,
      video_rate_independent: false, video_rate_multiplier: 1,
      long_context_pricing_enabled: true, models: []
    }]
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  authState.isAuthenticated = false
  routeState.query = {}
  fetchPublicSettings.mockResolvedValue(undefined)
  getModelPlaza.mockResolvedValue(catalog())
})

describe('ModelPlazaView', () => {
  it('keeps loading visible until the existing API resolves and passes the response through unchanged', async () => {
    let resolveCatalog!: (response: ModelPlazaResponse) => void
    getModelPlaza.mockReturnValueOnce(new Promise<ModelPlazaResponse>(resolve => { resolveCatalog = resolve }))
    const wrapper = mount(ModelPlazaView)
    const content = wrapper.getComponent({ name: 'ModelPlazaContent' })

    expect(content.props('response')).toBeNull()
    expect(content.props('loading')).toBe(true)
    expect(content.props('error')).toBe(false)
    expect(getModelPlaza).toHaveBeenCalledOnce()
    expect(getModelPlaza).toHaveBeenCalledWith()
    expect(fetchPublicSettings).toHaveBeenCalledOnce()

    const response = catalog()
    resolveCatalog(response)
    await flushPromises()

    expect(content.props('response')).toEqual(response)
    expect(content.props('loading')).toBe(false)
    expect(content.props('error')).toBe(false)
    expect(wrapper.find('.plaza-public-main').exists()).toBe(true)
  })

  it.each([
    { authenticated: false, embedded: undefined, consoleLayout: false },
    { authenticated: false, embedded: '1', consoleLayout: false },
    { authenticated: true, embedded: undefined, consoleLayout: false },
    { authenticated: true, embedded: '0', consoleLayout: false },
    { authenticated: true, embedded: ['1'], consoleLayout: false },
    { authenticated: true, embedded: '1', consoleLayout: true }
  ])('uses the expected shell for authenticated=$authenticated and embedded=$embedded', async ({ authenticated, embedded, consoleLayout }) => {
    authState.isAuthenticated = authenticated
    routeState.query = { embedded }
    const wrapper = mount(ModelPlazaView)
    await flushPromises()

    expect(wrapper.find('[data-testid="app-layout"]').exists()).toBe(consoleLayout)
    expect(wrapper.find('[data-testid="plaza-nav"]').exists()).toBe(!consoleLayout)
    expect(wrapper.find('.plaza-public').exists()).toBe(!consoleLayout)
    expect(Boolean(wrapper.getComponent({ name: 'ModelPlazaContent' }).props('embedded'))).toBe(consoleLayout)
    expect(getModelPlaza).toHaveBeenCalledOnce()
    expect(fetchPublicSettings).toHaveBeenCalledOnce()
  })

  it('switches an embedded link between anonymous and signed-in shells without dropping fetched data or requesting it again', async () => {
    routeState.query = { embedded: '1' }
    const response = catalog()
    getModelPlaza.mockResolvedValueOnce(response)
    const wrapper = mount(ModelPlazaView)
    await flushPromises()
    expect(wrapper.find('[data-testid="plaza-nav"]').exists()).toBe(true)

    authState.isAuthenticated = true
    await nextTick()
    expect(wrapper.find('[data-testid="app-layout"]').exists()).toBe(true)
    expect(wrapper.getComponent({ name: 'ModelPlazaContent' }).props('response')).toEqual(response)
    expect(wrapper.text()).toContain('modelPlaza.title')
    expect(wrapper.text()).toContain('modelPlaza.description')

    authState.isAuthenticated = false
    await nextTick()
    expect(wrapper.find('[data-testid="plaza-nav"]').exists()).toBe(true)
    expect(wrapper.getComponent({ name: 'ModelPlazaContent' }).props('response')).toEqual(response)
    expect(getModelPlaza).toHaveBeenCalledOnce()
  })

  it('passes a failed API request to the existing error state and always finishes loading', async () => {
    getModelPlaza.mockRejectedValueOnce(new Error('Request failed'))
    const wrapper = mount(ModelPlazaView)
    await flushPromises()
    const content = wrapper.getComponent({ name: 'ModelPlazaContent' })

    expect(content.props('response')).toBeNull()
    expect(content.props('loading')).toBe(false)
    expect(content.props('error')).toBe(true)
    expect(getModelPlaza).toHaveBeenCalledOnce()
    expect(fetchPublicSettings).toHaveBeenCalledOnce()
  })
})
