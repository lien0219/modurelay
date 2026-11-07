import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import BillingCenterView from '../BillingCenterView.vue'
import enOps from '@/i18n/locales/en/admin/ops'
import zhOps from '@/i18n/locales/zh/admin/ops'
import enBilling from '@/i18n/locales/en/billingCenter'
import zhBilling from '@/i18n/locales/zh/billingCenter'

const { capabilities, summary, findings, operations } = vi.hoisted(() => ({
  capabilities: vi.fn(), summary: vi.fn(), findings: vi.fn(), operations: vi.fn(),
}))
vi.mock('@/api/admin/ops', () => ({
  billingCenterAPI: { capabilities, summary, findings, operations },
  opsAPI: {}, listBillingReviewHistory: vi.fn(),
}))

enableAutoUnmount(afterEach)
const at = '2026-11-07T02:00:00Z'
const page = <T,>(items: T[]) => ({ items, total: items.length, page: 1, page_size: 20 })
beforeEach(() => {
  vi.resetAllMocks()
  capabilities.mockResolvedValue({ enabled: true })
  summary.mockResolvedValue({ state: 'Available', checked_at: at, amount_mismatches: 0,
    missing_usage_logs: 0, micro_variances: 0, unacknowledged_gaps: 0,
    manually_confirmed_loss_usd: '0', manually_recorded_recovery_usd: '0',
    manually_unrecovered_loss_usd: '0', confirmed_review_count: 0 })
  findings.mockResolvedValue(page([]))
  operations.mockResolvedValue(page(['settlement_failed', 'settlement_not_committed', 'supplier_internal_code'].map((error_code, index) => ({
    id: index + 1, intent_id: index + 1, request_id: `req-${index}`, user_id: 1, api_key_id: 2,
    operation: 'usage', state: 'manual_required', error_code, attempts: 1, created_at: at, checked_at: null,
  }))))
})

describe('billing center operation error explanations', () => {
  it.each([
    { locale: 'zh', tab: '结算任务', expected: ['本次结算执行失败', '尚未找到结算已提交的凭据'] },
    { locale: 'en', tab: 'Settlement operations', expected: ['The settlement attempt failed', 'No committed settlement evidence was found'] },
  ])('localizes known errors in $locale and preserves unfamiliar codes', async ({ locale, tab, expected }) => {
    const i18n = createI18n({ legacy: false, locale, messages: {
      en: { admin: enOps, billingCenter: enBilling, common: { loading: 'Loading' } },
      zh: { admin: zhOps, billingCenter: zhBilling, common: { loading: '加载中' } },
    } })
    const wrapper = mount(BillingCenterView, { global: {
      plugins: [i18n], stubs: { Pagination: true, BillingMonitoringHealth: true,
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    } })
    await flushPromises()
    await wrapper.findAll('[role="tab"]').find(button => button.text() === tab)!.trigger('click')
    await flushPromises()
    const rows = wrapper.findAll('tbody tr')
    expect(rows[0].findAll('td')[3].text()).toContain(expected[0])
    expect(rows[0].findAll('td')[3].text()).toContain('settlement_failed')
    expect(rows[1].findAll('td')[3].text()).toContain(expected[1])
    expect(rows[1].findAll('td')[3].text()).toContain('settlement_not_committed')
    expect(rows[2].findAll('td')[3].text()).toBe('supplier_internal_code')
    expect(wrapper.findAll('[role="tab"]').find(button => button.text() === tab)!.attributes('aria-selected')).toBe('true')
  })
})
