import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import Select from '@/components/common/Select.vue'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import UsageFilters from '../UsageFilters.vue'

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: { list: vi.fn().mockResolvedValue({ items: [{ id: 7, name: 'Custom group' }] }) },
  },
}))

describe('UsageFilters locale changes', () => {
  it('updates translated options without losing selected filters or loaded custom group names', async () => {
    const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, zh } })
    const filters = {
      user_id: 11,
      api_key_id: 12,
      account_id: 13,
      group_id: 7,
      request_type: 'stream',
      native_compaction_v2: true,
      billing_type: 0,
      billing_mode: 'token',
      upstream_model_mismatch: true,
    }
    const wrapper = mount(UsageFilters, {
      props: { modelValue: filters, exporting: false, startDate: '', endDate: '', showActions: false },
      global: { plugins: [i18n] },
    })
    await flushPromises()

    const options = () => wrapper.findAllComponents(Select).flatMap(select => select.props('options'))
    const labels = () => options().map(option => option.label)
    expect(labels()).toContain(en.admin.usage.allGroups)
    expect(labels()).toContain(en.admin.usage.billingTypeBalance)
    expect(labels()).toContain(en.usage.compactionOnly)
    expect(wrapper.find('[aria-label="Clear user filter"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="Clear API key filter"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="Clear account filter"]').exists()).toBe(true)

    i18n.global.locale.value = 'zh'
    await flushPromises()

    expect(labels()).toContain(zh.admin.usage.allGroups)
    expect(labels()).toContain(zh.admin.usage.allTypes)
    expect(labels()).toContain(zh.usage.compactionOnly)
    expect(labels()).toContain(zh.admin.usage.billingTypeBalance)
    expect(labels()).toContain(zh.admin.usage.billingModeToken)
    expect(labels()).toContain(zh.admin.usage.upstreamModelMismatchOnly)
    expect(labels()).toContain('Custom group')
    expect(wrapper.text()).toContain(zh.admin.usage.billingTypeBalance)
    expect(wrapper.find('[aria-label="清除用户筛选"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="清除 API Key 筛选"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="清除账号筛选"]').exists()).toBe(true)
    expect(filters).toMatchObject({
      group_id: 7, request_type: 'stream', native_compaction_v2: true,
      billing_type: 0, billing_mode: 'token', upstream_model_mismatch: true,
    })
    expect(wrapper.emitted('change')).toBeUndefined()
    wrapper.unmount()
  })
})
