import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import PrismAuthLayout from '../PrismAuthLayout.vue'

vi.mock('@/components/auth/AuthRippleBackground.vue', () => {
  throw new Error('Optional background chunk unavailable')
})
vi.mock('@/stores', () => ({
  useAppStore: () => ({
    siteName: 'ModuRelay', siteLogo: '', cachedPublicSettings: {}, fetchPublicSettings: vi.fn()
  })
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key })
}))

enableAutoUnmount(afterEach)
afterEach(() => vi.restoreAllMocks())

describe('optional authentication background', () => {
  it('keeps the form and theme usable without reporting an application error when the scene chunk fails', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const appErrors: unknown[] = []
    const wrapper = mount(PrismAuthLayout, {
      slots: { default: '<form><label for="fallback-email">Email</label><input id="fallback-email" /></form>' },
      global: {
        stubs: { RouterLink: RouterLinkStub, LocaleSwitcher: true },
        config: { errorHandler: caught => appErrors.push(caught) }
      }
    })

    await flushPromises()
    await flushPromises()
    await wrapper.get('#fallback-email').setValue('scene-fallback@example.invalid')
    expect((wrapper.get('#fallback-email').element as HTMLInputElement).value).toBe('scene-fallback@example.invalid')
    const initialTheme = document.documentElement.classList.contains('dark')
    await wrapper.get('[data-testid="auth-theme-toggle"]').trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(!initialTheme)
    expect(wrapper.find('.auth-ripple-background').exists()).toBe(false)
    expect(appErrors).toEqual([])
    expect(warn).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })
})
