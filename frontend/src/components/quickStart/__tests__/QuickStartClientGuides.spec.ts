import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import QuickStartClientGuides from '../QuickStartClientGuides.vue'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)

function mountGuides(activeGuide: 'codex' | 'ccswitch' = 'codex') {
  const wrapper = mount(QuickStartClientGuides, {
    attachTo: document.body,
    props: {
      apiBase: 'https://gateway.example.com/prefix/v1', activeGuide,
      'onUpdate:activeGuide': (value) => { void wrapper.setProps({ activeGuide: value }) },
    },
    global: {
      stubs: {
        Icon: { template: '<i />' },
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        CopyButton: { name: 'CopyButton', props: ['text', 'label'], template: '<button type="button" :aria-label="label" />' },
      },
    },
  })
  return wrapper
}

describe('QuickStartClientGuides', () => {
  it('preserves guide anchors and associates the selected tab with the visible tutorial', async () => {
    const wrapper = mountGuides()
    expect(wrapper.get('#codex-guide').isVisible()).toBe(true)
    expect(wrapper.get('#ccswitch-guide').isVisible()).toBe(false)
    const tab = wrapper.get('#quick-start-ccswitch-tab')
    expect(tab.attributes('aria-controls')).toBe('ccswitch-guide')
    await tab.trigger('click')
    expect(wrapper.get('#ccswitch-guide').isVisible()).toBe(true)
    expect(wrapper.get('#codex-guide').isVisible()).toBe(false)
    expect(tab.attributes('aria-selected')).toBe('true')
    expect(tab.attributes('tabindex')).toBe('0')
    expect(wrapper.get('#ccswitch-guide').attributes('aria-labelledby')).toBe('quick-start-ccswitch-tab')
  })
  it('supports keyboard navigation, wraparound and moving focus between guide tabs', async () => {
    const wrapper = mountGuides()
    await wrapper.get('#quick-start-codex-tab').trigger('keydown', { key: 'ArrowLeft' })
    await flushPromises()
    expect(wrapper.get('#quick-start-ccswitch-tab').attributes('aria-selected')).toBe('true')
    expect(document.activeElement).toBe(wrapper.get('#quick-start-ccswitch-tab').element)
    await wrapper.get('#quick-start-ccswitch-tab').trigger('keydown', { key: 'Home' })
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('#quick-start-codex-tab').element)
    await wrapper.get('#quick-start-codex-tab').trigger('keydown', { key: 'End' })
    expect(wrapper.get('#quick-start-ccswitch-tab').attributes('aria-selected')).toBe('true')
  })
  it('keeps credentials in an environment variable and updates the copyable Codex provider URL', async () => {
    const wrapper = mountGuides()
    const config = wrapper.get('pre[aria-label="quickStart.tutorial.configTitle"]')
    for (const value of ['model = "your-model-id"', 'base_url = "https://gateway.example.com/prefix/v1"', 'env_key = "MODURELAY_API_KEY"', 'wire_api = "responses"', 'requires_openai_auth = false']) expect(config.text()).toContain(value)
    expect(config.text()).not.toContain('<your-api-key>')
    expect(config.text()).not.toContain('experimental_bearer_token')
    await wrapper.setProps({ apiBase: 'https://production.example.com/v1' })
    expect(config.text()).toContain('base_url = "https://production.example.com/v1"')
    const copy = wrapper.findAllComponents({ name: 'CopyButton' }).find(button => button.props('text').includes('[model_providers.modurelay]'))
    expect(copy?.props('text')).toBe(config.text())
  })
  it('provides Windows and macOS/Linux environment commands with linked keyboard tabs', async () => {
    const wrapper = mountGuides()
    const panel = wrapper.get('#quick-start-env-panel')
    expect(panel.text()).toBe('$env:MODURELAY_API_KEY="<your-api-key>"\ncodex')
    await wrapper.get('#quick-start-env-windows-tab').trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(panel.text()).toBe('export MODURELAY_API_KEY="<your-api-key>"\ncodex')
    expect(panel.attributes('aria-labelledby')).toBe('quick-start-env-unix-tab')
    expect(document.activeElement).toBe(wrapper.get('#quick-start-env-unix-tab').element)
    await wrapper.get('#quick-start-env-unix-tab').trigger('keydown', { key: 'Home' })
    expect(panel.text()).toContain('$env:MODURELAY_API_KEY=')
  })
  it('preserves instance prefixes while distinguishing CC Switch root, Grok and Antigravity endpoints', async () => {
    const wrapper = mountGuides('ccswitch')
    const endpoints = () => wrapper.findAll('.client-guide-addresses code').map(code => code.text())
    expect(endpoints()).toEqual(['https://gateway.example.com/prefix', 'https://gateway.example.com/prefix/v1', 'https://gateway.example.com/prefix/antigravity'])
    await wrapper.setProps({ apiBase: 'https://gateway.example.com/prefix/v1/' })
    expect(endpoints()).not.toContain('https://gateway.example.com/prefix/v1/v1')
    const copies = wrapper.get('.client-guide-addresses').findAllComponents({ name: 'CopyButton' })
    expect(copies.map(copy => copy.props('text'))).toEqual(endpoints())
  })
  it('uses a local lazy image with dimensions, source attribution and readable failure fallback', async () => {
    const wrapper = mountGuides('ccswitch')
    const image = wrapper.get('img')
    expect(image.attributes()).toMatchObject({ src: '/images/tutorials/cc-switch-main.webp', loading: 'lazy', decoding: 'async', width: '1440', height: '955', alt: 'quickStart.tutorial.screenshotAlt' })
    expect(wrapper.get('figcaption a').attributes('href')).toContain('github.com/farion1231/cc-switch/blob/')
    await image.trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('.client-guide-image-fallback[role="status"]').text()).toBe('quickStart.tutorial.screenshotUnavailable')
    expect(wrapper.get('#ccswitch-guide').text()).toContain('quickStart.guides.ccswitch.steps.1')
  })
})
