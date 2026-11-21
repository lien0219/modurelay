import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import SMSManagementView from '../SMSManagementView.vue'

const state = vi.hoisted(() => ({
  providers: vi.fn(), channels: vi.fn(), stats: vi.fn(), pricing: vi.fn(), catalogSyncStatus: vi.fn(),
}))
vi.mock('@/api/admin/sms', () => ({ default: state }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

describe('SMSManagementView date language', () => {
  it('updates the catalog success timestamp when the interface language changes', async () => {
    const lastSuccessAt = '2026-11-18T09:00:00Z'
    state.providers.mockResolvedValue([{
      id: 1, code: '5sim', name: '5SIM', base_url: 'https://5sim.net/v1',
      health_status: 'healthy', enabled: true, credential_configured: true, capabilities: {},
    }])
    state.channels.mockResolvedValue([])
    state.stats.mockResolvedValue({ feature_enabled: true, orders: 0 })
    state.pricing.mockResolvedValue({})
    state.catalogSyncStatus.mockResolvedValue({ provider: '5sim', status: 'succeeded', last_success_at: lastSuccessAt })
    const i18n = createI18n({
      legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false,
      messages: {
        zh: { sms: { admin: { catalogLastSuccess: '上次成功 {time}' } } },
        en: { sms: { admin: { catalogLastSuccess: 'Last success {time}' } } },
      },
    })
    const wrapper = mount(SMSManagementView, {
      global: { plugins: [i18n], stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    try {
      await flushPromises()
      expect(wrapper.text()).toContain('上次成功 ' + new Date(lastSuccessAt).toLocaleString('zh'))
      i18n.global.locale.value = 'en'
      await nextTick()
      expect(wrapper.text()).toContain('Last success ' + new Date(lastSuccessAt).toLocaleString('en'))
      expect(state.catalogSyncStatus).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })
})
