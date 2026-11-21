import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import EmailVerificationView from '../EmailVerificationView.vue'

const state = vi.hoisted(() => ({
  quotes: vi.fn(), orders: vi.fn(), purchase: vi.fn(),
}))
vi.mock('@/api/email', () => ({ emailAPI: state }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

describe('EmailVerificationView date language', () => {
  it('updates the displayed received time when the interface language changes', async () => {
    const receivedAt = '2026-11-18T09:00:00Z'
    state.orders.mockResolvedValue([])
    state.quotes.mockResolvedValue([{
      channel_code: 'email_channel_1', public_name: 'Public inbox', email_type: 'temporary_gmail',
      privacy_level: 'public_temporary', sale_price: 0, quote_id: 'locale-quote',
      quote_expires_at: new Date(Date.now() + 60_000).toISOString(), capabilities: {},
    }])
    state.purchase.mockResolvedValue({
      id: 'locale-order', status: 'completed', email_address: 'member@example.com',
      messages: [{ id: 'message', subject: 'Code', received_at: receivedAt, verification_code: '123456' }],
    })
    const i18n = createI18n({
      legacy: false, locale: 'zh', messages: { zh: {}, en: {} },
      missingWarn: false, fallbackWarn: false,
    })
    const wrapper = mount(EmailVerificationView, {
      global: { plugins: [i18n], stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    try {
      await flushPromises()
      await wrapper.findAll('button').find(button => button.text() === 'email.user.getQuote')!.trigger('click')
      await flushPromises()
      await wrapper.findAll('button').find(button => button.text() === 'email.user.generateFree')!.trigger('click')
      await flushPromises()
      const expected = (language: string) => new Date(receivedAt).toLocaleString(language)
      expect(wrapper.get('.email-message time').text()).toBe(expected('zh'))
      i18n.global.locale.value = 'en'
      await nextTick()
      expect(wrapper.get('.email-message time').text()).toBe(expected('en'))
      expect(state.purchase).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })
})
