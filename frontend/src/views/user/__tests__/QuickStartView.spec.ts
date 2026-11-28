import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { routeLocationKey } from 'vue-router'
import { useAppStore } from '@/stores/app'
import type { PublicSettings } from '@/types'
import QuickStartView from '../QuickStartView.vue'

const clipboard = vi.hoisted(() => ({ copy: vi.fn().mockResolvedValue(true) }))
const translate = vi.hoisted(() => (key: string, params?: Record<string, unknown>) => {
  const values: Record<string, string> = {
    'quickStart.title': 'Quick start',
    'quickStart.steps.apiKey.title': 'Create an API key',
    'quickStart.steps.codex.title': 'Configure Codex',
    'quickStart.steps.ccswitch.title': 'Import into CC Switch',
    'quickStart.lookup.success': '{count} models returned',
    'quickStart.lookup.modelCopied': 'Model ID copied',
    'quickStart.lookup.errors.http': 'HTTP {status}',
    'quickStart.guides.codex.configPathUnix': 'macOS / Linux: ~/.codex/config.toml',
    'quickStart.guides.codex.configPathWindows': 'Windows: %USERPROFILE%\\.codex\\config.toml',
    'quickStart.guides.ccswitch.configFileValue': 'No file needs manual editing',
  }
  return Object.entries(params || {}).reduce((value, [name, replacement]) => value.replace(`{${name}}`, String(replacement)), values[key] || key)
})
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: translate }),
}))
vi.mock('@/composables/useClipboard', async () => {
  const { ref } = await vi.importActual<typeof import('vue')>('vue')
  return { useClipboard: () => ({ copied: ref(false), copyToClipboard: clipboard.copy }) }
})
enableAutoUnmount(afterEach)
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })
beforeEach(() => clipboard.copy.mockClear())

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}
function mountView(apiBaseUrl = '', settings?: Promise<PublicSettings | null>, hash = '') {
  const pinia = createPinia()
  setActivePinia(pinia)
  vi.spyOn(useAppStore(pinia), 'fetchPublicSettings').mockReturnValue(settings || Promise.resolve(
    apiBaseUrl ? ({ api_base_url: apiBaseUrl } as PublicSettings) : null,
  ))
  const route = reactive({ hash })
  const wrapper = mount(QuickStartView, {
    attachTo: document.body,
    global: {
      plugins: [pinia], provide: { [routeLocationKey as symbol]: route },
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        Icon: { template: '<span />' },
      },
    },
  })
  return { wrapper, route }
}
function successfulResponse(data: unknown) { return { ok: true, status: 200, json: async () => data } }

describe('QuickStartView', () => {
  it('preserves connection steps, original anchors and complete tutorials without a forced checklist', () => {
    const { wrapper } = mountView()
    expect(wrapper.get('#quick-start-title').text()).toBe('Quick start')
    expect(wrapper.get('.quick-start-steps').findAll('li')).toHaveLength(4)
    for (const text of ['Create an API key', 'Configure Codex', 'Import into CC Switch', '~/.codex/config.toml', '%USERPROFILE%\\.codex\\config.toml', 'No file needs manual editing', '[model_providers.modurelay]', 'env_key = "MODURELAY_API_KEY"']) expect(wrapper.text()).toContain(text)
    expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('Available channels')
    expect(wrapper.find('a[href="/ai-learning"]').exists()).toBe(false)
    for (const id of ['client-guides', 'codex-guide', 'ccswitch-guide', 'model-lookup', 'quick-start-api-url', 'quick-start-api-key']) expect(wrapper.find(`#${id}`).exists()).toBe(true)
  })
  it.each(['https://api.production.example.com/', 'https://api.production.example.com/v1/'])(
    'uses the configured API URL without adding a second /v1: %s', async (baseUrl) => {
      const { wrapper } = mountView(baseUrl)
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#quick-start-api-url').element.value).toBe('https://api.production.example.com/v1')
      expect(wrapper.text()).toContain('base_url = "https://api.production.example.com/v1"')
      expect(wrapper.text()).not.toContain('/v1/v1')
      await wrapper.get('.quick-start-address button').trigger('click')
      expect(clipboard.copy).toHaveBeenCalledWith('https://api.production.example.com/v1', 'quickStart.ui.addressCopied')
    },
  )
  it('preserves an entered lookup URL when public settings arrive later', async () => {
    const pending = deferred<PublicSettings | null>()
    const { wrapper } = mountView('', pending.promise)
    await wrapper.get('#quick-start-api-url').setValue('https://personal.example.com/v1')
    pending.resolve({ api_base_url: 'https://configured.example.com' } as PublicSettings)
    await flushPromises()
    expect(wrapper.get<HTMLInputElement>('#quick-start-api-url').element.value).toBe('https://personal.example.com/v1')
    expect(wrapper.get('.quick-start-address code').text()).toBe('https://configured.example.com/v1')
  })
  it('queries and deduplicates model IDs with the entered URL and bearer key, then copies a selected ID', async () => {
    const fetchMock = vi.fn().mockResolvedValue(successfulResponse({ data: [
      { id: ' gpt-5.5 ' }, { id: 'gpt-5.5' }, { slug: 'claude-sonnet' }, { model: 'gpt-image' }, 'direct-model', null, { id: 5 }, '',
    ] }))
    vi.stubGlobal('fetch', fetchMock)
    const { wrapper } = mountView()
    await wrapper.get('#quick-start-api-url').setValue('https://gateway.example.com/v1/')
    await wrapper.get('#quick-start-api-key').setValue(' sk-user-test ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledWith('https://gateway.example.com/v1/models', {
      method: 'GET', headers: { Accept: 'application/json', Authorization: 'Bearer sk-user-test' }, cache: 'no-store',
    })
    expect(wrapper.get('.quick-start-lookup-result').text()).toContain('4 models returned')
    const models = wrapper.findAll('.quick-start-models button')
    expect(models.map(model => model.text())).toEqual(['gpt-5.5', 'claude-sonnet', 'gpt-image', 'direct-model'])
    await models[1].trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith('claude-sonnet', 'Model ID copied')
  })
  it('does not request models with an empty key and shows an accessible error', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const { wrapper } = mountView()
    await wrapper.get('#quick-start-api-key').setValue('   ')
    await wrapper.get('form').trigger('submit')
    expect(fetchMock).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('quickStart.lookup.errors.keyRequired')
  })
  it('disables lookup during requests without persisting or exposing the key in tutorial content', async () => {
    const request = deferred<ReturnType<typeof successfulResponse>>()
    vi.stubGlobal('fetch', vi.fn().mockReturnValue(request.promise))
    const { wrapper } = mountView()
    await flushPromises()
    const storage = vi.spyOn(Storage.prototype, 'setItem')
    await wrapper.get('#quick-start-api-key').setValue('sk-ephemeral-secret')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[type="submit"]').attributes('aria-busy')).toBe('true')
    expect(wrapper.text()).not.toContain('sk-ephemeral-secret')
    expect(storage).not.toHaveBeenCalled()
    request.resolve(successfulResponse({ models: ['gpt-test'] }))
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('.quick-start-models').text()).toContain('gpt-test')
    wrapper.unmount()
    expect(mountView().wrapper.get<HTMLInputElement>('#quick-start-api-key').element.value).toBe('')
  })
  it.each([[401, 'quickStart.lookup.errors.unauthorized'], [403, 'quickStart.lookup.errors.unauthorized'], [429, 'HTTP 429']])(
    'reports HTTP %s without showing successful connection state', async (status, expected) => {
      vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status }))
      const { wrapper } = mountView()
      await wrapper.get('#quick-start-api-key').setValue('sk-test')
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain(expected)
      expect(wrapper.find('.quick-start-lookup-result').exists()).toBe(false)
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    },
  )
  it.each([
    ['empty', () => Promise.resolve(successfulResponse({ data: [] }))],
    ['network', () => Promise.reject(new Error('CORS blocked'))],
  ] as const)('reports an %s response and re-enables lookup', async (kind, response) => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(response))
    const { wrapper } = mountView()
    await wrapper.get('#quick-start-api-key').setValue('sk-test')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain(`quickStart.lookup.errors.${kind}`)
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
  it('selects a guide before jumping from a step and honors initial and subsequent guide hashes', async () => {
    const { wrapper, route } = mountView('', undefined, '#ccswitch-guide')
    await flushPromises()
    expect(wrapper.get('#ccswitch-guide').isVisible()).toBe(true)
    expect(wrapper.get('#codex-guide').isVisible()).toBe(false)
    await wrapper.get('a[href="#codex-guide"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('#codex-guide').isVisible()).toBe(true)
    route.hash = '#codex-guide'
    await flushPromises()
    route.hash = '#ccswitch-guide'
    await flushPromises()
    expect(wrapper.get('#ccswitch-guide').isVisible()).toBe(true)
  })
  it('provides copyable Responses examples with shell continuation and Python environment lookup', async () => {
    const { wrapper } = mountView('https://api.example.com/v1')
    await flushPromises()
    const curl = wrapper.get('#quick-start-code-curl code').text()
    expect(curl).toContain('https://api.example.com/v1/responses')
    expect(curl.split('\n').slice(0, 3).every(line => line.endsWith('\\'))).toBe(true)
    expect(curl).toContain('"input":"Hello"')
    await wrapper.get('#quick-start-tab-python').trigger('click')
    expect(wrapper.get('#quick-start-tab-python').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#quick-start-code-python').isVisible()).toBe(true)
    const python = wrapper.get('#quick-start-code-python code').text()
    expect(python).toContain('api_key=os.environ["MODURELAY_API_KEY"]')
    expect(python).toContain('client.responses.create(')
    await wrapper.get('.quick-start-copy-code').trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith(python, 'quickStart.code.copied')
    await wrapper.get('#quick-start-tab-python').trigger('keydown', { key: 'Home' })
    expect(wrapper.get('#quick-start-tab-curl').attributes('aria-selected')).toBe('true')
    await wrapper.get('#quick-start-tab-curl').trigger('keydown', { key: 'ArrowRight' })
    const tab = wrapper.get('#quick-start-tab-javascript')
    expect(tab.attributes('aria-selected')).toBe('true')
    expect(tab.attributes('tabindex')).toBe('0')
    expect(wrapper.get(`#${tab.attributes('aria-controls')}`).attributes('aria-labelledby')).toBe('quick-start-tab-javascript')
  })
})
