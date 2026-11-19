import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import enOps from '@/i18n/locales/en/admin/ops'
import zhOps from '@/i18n/locales/zh/admin/ops'
import BillingReconciliationProgress from '../BillingReconciliationProgress.vue'

describe('billing reconciliation progress locale', () => {
  it('changes the displayed cursor date with the selected language and preserves its timestamp', async () => {
    const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: { admin: enOps }, zh: { admin: zhOps } } })
    const timestamp = '2026-11-19T07:08:09Z'
    const wrapper = mount(BillingReconciliationProgress, {
      props: { progress: { cursor_created_at: timestamp, cursor_id: 42, backlog: false } },
      global: { plugins: [i18n] },
    })
    expect(wrapper.get('time').text()).toBe(new Date(timestamp).toLocaleString('en'))
    expect(wrapper.text()).toContain(enOps.ops.monitoring.billing.progress.title)

    i18n.global.locale.value = 'zh'
    await flushPromises()

    expect(wrapper.get('time').text()).toBe(new Date(timestamp).toLocaleString('zh'))
    expect(wrapper.text()).toContain(zhOps.ops.monitoring.billing.progress.title)
    expect(wrapper.get('time').attributes('datetime')).toBe(timestamp)
    expect(wrapper.text()).toContain('42')
    wrapper.unmount()
  })
})
