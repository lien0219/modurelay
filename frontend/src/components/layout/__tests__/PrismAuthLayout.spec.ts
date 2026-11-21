import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount, RouterLinkStub } from '@vue/test-utils'
import PrismAuthLayout from '../PrismAuthLayout.vue'

const { fetchPublicSettings } = vi.hoisted(() => ({ fetchPublicSettings: vi.fn() }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({
    siteName: 'Relay workspace',
    siteLogo: '',
    cachedPublicSettings: { site_subtitle: 'The existing subtitle' },
    fetchPublicSettings
  })
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key })
}))
enableAutoUnmount(afterEach)

function mountLayout() {
  return mount(PrismAuthLayout, {
    slots: {
      default: '<form><label for="test-email">Email</label><input id="test-email" /></form>',
      footer: '<a href="/register">Register</a>'
    },
    global: { stubs: { RouterLink: RouterLinkStub, LocaleSwitcher: true, AuthRippleBackground: true } }
  })
}

describe('Prism authentication layout', () => {
  it('keeps the form, footer, existing brand descriptions and provider labels available', () => {
    const wrapper = mountLayout()
    expect(wrapper.get('#test-email').exists()).toBe(true)
    expect(wrapper.get('.prism-auth-footer a').attributes('href')).toBe('/register')
    for (const text of [
      'The existing subtitle',
      'auth.heroEyebrow',
      'auth.heroTitleLead',
      'auth.heroTitleAccent',
      'auth.heroDescription',
      'auth.capabilityRouting',
      'auth.capabilityBalancing',
      'auth.capabilityMetering',
      'auth.capabilityAvailability',
      'OpenAI',
      'Anthropic',
      'Gemini',
      'DeepSeek',
      'GPT',
      'CL',
      'GE',
      'DS',
      'UPSTREAM',
      'Secure AI Gateway'
    ]) {
      expect(wrapper.text()).toContain(text)
    }
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/home')
  })

  it('uses the shared theme state and persists both directions', async () => {
    document.documentElement.classList.remove('dark')
    const wrapper = mountLayout()
    const toggle = wrapper.get('[data-testid="auth-theme-toggle"]')
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(localStorage.getItem('theme')).toBe('light')
    expect(toggle.attributes('aria-pressed')).toBe('false')
  })
})
