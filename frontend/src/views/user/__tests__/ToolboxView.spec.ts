import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import en from '@/i18n/locales/en/tools'
import zh from '@/i18n/locales/zh/tools'
import { TOOL_REGISTRY, type ToolCategory } from '@/features/tools/registry'
import ToolboxView from '../ToolboxView.vue'

const testLocale = vi.hoisted(() => ({ value: 'en' as 'en' | 'zh' }))

function translate(key: string, params?: Record<string, unknown>): string {
  const messages = testLocale.value === 'zh' ? zh : en
  const message = key.split('.').reduce<unknown>((value, part) => (
    value && typeof value === 'object' ? (value as Record<string, unknown>)[part] : undefined
  ), messages)
  return Object.entries(params || {}).reduce((value, [name, replacement]) => (
    value.replaceAll(`{${name}}`, String(replacement))
  ), typeof message === 'string' ? message : key)
}

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: { template: '<div><slot /></div>' },
}))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/common/Select.vue', () => ({
  default: {
    props: ['modelValue', 'options'], emits: ['update:modelValue'],
    template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>',
  },
}))
vi.mock('@/features/tools/ToolWorkspace.vue', () => ({
  __esModule: true,
  default: {
    props: ['tool'], template: '<div class="test-tool-workspace" :data-tool="tool" />',
  },
}))

enableAutoUnmount(afterEach)
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })

async function mountView(path = '/tools', locale: 'en' | 'zh' = 'en') {
  testLocale.value = locale
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/tools/:toolId?', component: ToolboxView }],
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(ToolboxView, {
    attachTo: document.body,
    global: { plugins: [router] },
  })
  await flushPromises()
  return { wrapper, router }
}

type Wrapper = Awaited<ReturnType<typeof mountView>>['wrapper']
function toolRoutes(wrapper: Wrapper): string[] {
  return wrapper.findAll('.tool-card').map(card => card.attributes('href'))
}
function filter(wrapper: Wrapper, category: 'all' | ToolCategory) {
  return wrapper.get(`.tool-filter[data-category="${category}"]`)
}

describe('ToolboxView', () => {
  it.each(['en', 'zh'] as const)('preserves all tool routes, registry order and full descriptions in %s', async (locale) => {
    const { wrapper } = await mountView('/tools', locale)
    expect(toolRoutes(wrapper)).toEqual(TOOL_REGISTRY.map(tool => tool.route))
    expect(wrapper.findAll('.tool-card')).toHaveLength(TOOL_REGISTRY.length)
    expect(toolRoutes(wrapper)).toContain('/tools/json-path')
    expect(toolRoutes(wrapper)).toContain('/tools/json-to-csv')
    expect(toolRoutes(wrapper)).toContain('/tools/doodle')
    for (const tool of TOOL_REGISTRY) {
      const card = wrapper.get(`.tool-card[href="${tool.route}"]`)
      expect(card.text()).toContain(translate(tool.titleKey))
      expect(card.get('.tool-card-description').text()).toBe(translate(tool.descriptionKey))
    }
  })

  it('exposes category filters as pressed buttons and retains catalog totals when searching', async () => {
    const { wrapper } = await mountView()
    expect(wrapper.findAll('.tool-filter')).toHaveLength(7)
    expect(filter(wrapper, 'all').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('.tool-filter[role="tab"]').exists()).toBe(false)
    for (const category of ['security', 'encoding', 'developer', 'api', 'network', 'text'] as const) {
      const count = TOOL_REGISTRY.filter(tool => tool.category === category).length
      expect(filter(wrapper, category).text()).toContain(String(count))
    }
    await wrapper.get('.toolbox-search input').setValue('JSON')
    expect(filter(wrapper, 'all').text()).toContain(String(TOOL_REGISTRY.length))
    expect(filter(wrapper, 'security').text()).toContain('6')
  })

  it('combines category filtering with case-insensitive search and clear preserves the category', async () => {
    const { wrapper } = await mountView()
    await filter(wrapper, 'security').trigger('click')
    expect(filter(wrapper, 'security').attributes('aria-pressed')).toBe('true')
    expect(filter(wrapper, 'all').attributes('aria-pressed')).toBe('false')
    expect(toolRoutes(wrapper)).toEqual(TOOL_REGISTRY.filter(tool => tool.category === 'security').map(tool => tool.route))
    await wrapper.get('.toolbox-search input').setValue(' hMaC ')
    expect(toolRoutes(wrapper)).toEqual(['/tools/hmac'])
    await wrapper.get('.toolbox-search__clear').trigger('click')
    expect(filter(wrapper, 'security').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.tool-card')).toHaveLength(6)
    expect(document.activeElement).toBe(wrapper.get('.toolbox-search input').element)
  })

  it.each([
    ['en', 'without uploading', '/tools/json'],
    ['zh', '验证码', '/tools/totp'],
    ['en', 'ip-cidr', '/tools/ip-cidr'],
  ] as const)('searches localized descriptions, titles and IDs: %s / %s', async (locale, query, expected) => {
    const { wrapper } = await mountView('/tools', locale)
    await wrapper.get('.toolbox-search input').setValue(query)
    expect(toolRoutes(wrapper)).toEqual([expected])
  })

  it('supports name sorting and restores registry order without losing the search', async () => {
    const { wrapper } = await mountView()
    await wrapper.get('.toolbox-search input').setValue('generator')
    const defaultRoutes = toolRoutes(wrapper)
    await wrapper.get('select').setValue('name')
    const titles = wrapper.findAll('.tool-card-copy strong').map(card => card.text())
    expect(titles).toEqual([...titles].sort((a, b) => a.localeCompare(b)))
    expect(wrapper.get<HTMLInputElement>('.toolbox-search input').element.value).toBe('generator')
    await wrapper.get('select').setValue('default')
    expect(toolRoutes(wrapper)).toEqual(defaultRoutes)
  })

  it('switches between list and grid without changing results or filter state', async () => {
    const { wrapper } = await mountView()
    await filter(wrapper, 'encoding').trigger('click')
    const routes = toolRoutes(wrapper)
    const list = wrapper.get('.toolbox-view-toggle button[title="List view"]')
    const grid = wrapper.get('.toolbox-view-toggle button[title="Grid view"]')
    await list.trigger('click')
    expect(list.attributes('aria-pressed')).toBe('true')
    expect(grid.attributes('aria-pressed')).toBe('false')
    expect(toolRoutes(wrapper)).toEqual(routes)
    await grid.trigger('click')
    expect(grid.attributes('aria-pressed')).toBe('true')
    expect(filter(wrapper, 'encoding').attributes('aria-pressed')).toBe('true')
    expect(toolRoutes(wrapper)).toEqual(routes)
  })

  it('makes an empty-state suggestion useful even when a conflicting category was selected', async () => {
    const { wrapper } = await mountView()
    await filter(wrapper, 'security').trigger('click')
    await wrapper.get('.toolbox-search input').setValue('no-matching-tool')
    expect(wrapper.find('.tool-empty-state').exists()).toBe(true)
    expect(wrapper.findAll('.tool-card')).toHaveLength(0)
    const suggestion = wrapper.findAll('.tool-empty-state__suggestions button').find(button => button.text() === 'JSON')
    expect(suggestion).toBeDefined()
    await suggestion!.trigger('click')
    expect(filter(wrapper, 'all').attributes('aria-pressed')).toBe('true')
    expect(toolRoutes(wrapper)).toContain('/tools/json')
    expect(wrapper.find('.tool-empty-state').exists()).toBe(false)
  })

  it('returns from an empty search to the complete default catalog', async () => {
    const { wrapper } = await mountView()
    await filter(wrapper, 'api').trigger('click')
    await wrapper.get('select').setValue('name')
    await wrapper.get('.toolbox-search input').setValue('no-matching-tool')
    await wrapper.get('.tool-empty-action--primary').trigger('click')
    expect(wrapper.get<HTMLInputElement>('.toolbox-search input').element.value).toBe('')
    expect(filter(wrapper, 'all').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get<HTMLSelectElement>('select').element.value).toBe('default')
    expect(toolRoutes(wrapper)).toEqual(TOOL_REGISTRY.map(tool => tool.route))
  })

  it.each(['ctrlKey', 'metaKey'] as const)('focuses directory search with %s + K and removes the listener on unmount', async (modifier) => {
    const { wrapper } = await mountView()
    const event = new KeyboardEvent('keydown', { key: 'k', [modifier]: true, cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(wrapper.get('.toolbox-search input').element)
    wrapper.unmount()
    const afterUnmount = new KeyboardEvent('keydown', { key: 'k', [modifier]: true, cancelable: true })
    window.dispatchEvent(afterUnmount)
    expect(afterUnmount.defaultPrevented).toBe(false)
  })

  it('loads the selected workspace lazily and retains a working return route without hijacking search shortcuts', async () => {
    const definition = TOOL_REGISTRY.find(tool => tool.id === 'hmac')!
    const loader = vi.spyOn(definition, 'lazyComponent')
    const { wrapper, router } = await mountView()
    expect(loader).not.toHaveBeenCalled()
    await router.push('/tools/hmac')
    await flushPromises()
    expect(loader).toHaveBeenCalledOnce()
    expect(wrapper.find('.toolbox-search').exists()).toBe(false)
    expect(wrapper.get('.test-tool-workspace').attributes('data-tool')).toBe('hmac')
    const event = new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(false)
    const back = wrapper.get('.tool-back-link')
    expect(back.attributes('href')).toBe('/tools')
    await back.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/tools')
    expect(wrapper.findAll('.tool-card')).toHaveLength(TOOL_REGISTRY.length)
  })

  it('keeps an accessible recovery path for an unknown tool', async () => {
    const { wrapper } = await mountView('/tools/unknown-tool')
    expect(wrapper.get('.tool-invalid-route').attributes('role')).toBe('alert')
    expect(wrapper.get('.tool-invalid-route a').attributes('href')).toBe('/tools')
    expect(wrapper.find('.test-tool-workspace').exists()).toBe(false)
  })
})
