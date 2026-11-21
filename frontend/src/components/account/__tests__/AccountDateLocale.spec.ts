import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n, type MessageContext } from 'vue-i18n'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/types'
import { getClaudeResetCredits } from '@/api/admin/claudeResetCredits'
import UpstreamBillingRateCell from '../UpstreamBillingRateCell.vue'
import UpstreamBalanceCell from '../UpstreamBalanceCell.vue'
import ClaudeResetCreditsCell from '../ClaudeResetCreditsCell.vue'
import OpenAIQuotaResetCell from '../OpenAIQuotaResetCell.vue'

vi.mock('@/api/admin/claudeResetCredits', () => ({
  getClaudeResetCredits: vi.fn(),
  redeemClaudeResetCredit: vi.fn(),
}))
vi.mock('@/api/admin/accounts', () => ({
  refreshOpenAIQuota: vi.fn(),
  resetOpenAIQuota: vi.fn(),
}))

enableAutoUnmount(afterEach)

const UPDATED_AT = '2026-11-19T09:05:00Z'
const NEXT_PROBE_AT = '2026-11-19T09:35:00Z'
const EXPIRY = '2099-07-03T04:05:00Z'
const dateOptions: Intl.DateTimeFormatOptions = {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
}
const valueMessage = (ctx: MessageContext) => ctx.named('value')
const timeMessage = (ctx: MessageContext) => ctx.named('time')

function createLocale() {
  const messages = {
    admin: { accounts: {
      upstreamBilling: { updatedAt: valueMessage, nextProbeAt: valueMessage },
      upstreamBalance: { updatedAt: valueMessage, nextProbeAt: valueMessage },
      claudeResetCredits: { expiresAt: timeMessage, expiresAtFull: timeMessage },
      openaiQuotaReset: { expiresAt: timeMessage, expiresAtFull: timeMessage, pointsUpdatedAt: timeMessage },
    } },
  }
  return createI18n({
    legacy: false, locale: 'zh', missingWarn: false, fallbackWarn: false,
    messages: { zh: messages, en: messages },
  })
}

const stubs = {
  HelpTooltip: { template: '<div><slot name="trigger" /><slot /></div>' },
  ConfirmDialog: true, OpenAIReferralCell: true, Icon: true,
}
const formatDate = (value: string, locale: string, full = false) =>
  new Intl.DateTimeFormat(locale, full ? { ...dateOptions, year: 'numeric' } : dateOptions).format(new Date(value))

function probeAccount(): Account {
  return {
    id: 1, platform: 'openai', type: 'apikey',
    extra: { upstream_billing_probe: {
      status: 'ok', received_at: UPDATED_AT, fresh_until: '2026-11-19T11:00:00Z',
      next_probe_at: NEXT_PROBE_AT,
      data: {
        provider: 'sub2api', billing_scope: 'token', group_rate_multiplier: 1,
        resolved_rate_multiplier: 1, peak_rate_enabled: false,
      },
      balance: {
        status: 'ok', received_at: UPDATED_AT, fresh_until: '2026-11-19T11:00:00Z',
        next_probe_at: NEXT_PROBE_AT, source: 'billing',
        data: { mode: 'wallet', unit: 'USD', balance: 18.5 },
      },
    } },
  } as Account
}

describe('account date language', () => {
  it.each([
    { name: 'upstream billing', component: UpstreamBillingRateCell },
    { name: 'upstream balance', component: UpstreamBalanceCell },
  ])('keeps $name probe dates in sync with the selected language', async ({ component }) => {
    const i18n = createLocale()
    const account = probeAccount()
    const original = JSON.stringify(account)
    const wrapper = mount(component, {
      props: { account, now: Date.parse(UPDATED_AT) },
      global: { plugins: [i18n], stubs },
    })
    for (const language of ['zh', 'en', 'zh'] as const) {
      i18n.global.locale.value = language
      await nextTick()
      expect(wrapper.text()).toContain(formatDate(UPDATED_AT, language))
      expect(wrapper.text()).toContain(formatDate(NEXT_PROBE_AT, language))
    }
    expect(JSON.stringify(account)).toBe(original)
  })

  it('updates Claude credit expiry text and its full tooltip without querying again', async () => {
    vi.mocked(getClaudeResetCredits).mockResolvedValue({
      eligible: true, available_count: 1,
      credits: [{ label: 'Reset', resets_left: 1, expires_at: EXPIRY, clears: [],
        percent_used: {}, blocking: [], use_requires_limit: false, redeemable: true }],
      fetched_at: UPDATED_AT,
    })
    const i18n = createLocale()
    const wrapper = mount(ClaudeResetCreditsCell, {
      props: { account: { id: 1, platform: 'anthropic', type: 'oauth' } as Account },
      global: { plugins: [i18n], stubs },
    })
    await wrapper.get('[data-testid="claude-reset-count"]').trigger('click')
    await flushPromises()
    for (const language of ['zh', 'en', 'zh'] as const) {
      i18n.global.locale.value = language
      await nextTick()
      const expiry = wrapper.get('[data-testid="claude-reset-expiry"]')
      expect(expiry.text()).toBe(formatDate(EXPIRY, language))
      expect(expiry.attributes('title')).toContain(formatDate(EXPIRY, language, true))
    }
    expect(getClaudeResetCredits).toHaveBeenCalledTimes(1)
  })

  it('updates cached OpenAI expiry and points timestamps in place', async () => {
    const i18n = createLocale()
    const account = {
      id: 1, platform: 'openai', type: 'oauth',
      extra: {
        codex_reset_credit_snapshot: { available_count: 1, credits: [{ expires_at: EXPIRY }] },
        codex_credits_snapshot: {
          credits: { has_credits: true, unlimited: false, balance: '18.50' },
          fetched_at: Date.parse(UPDATED_AT) / 1000,
        },
      },
    } as Account
    const original = JSON.stringify(account)
    const wrapper = mount(OpenAIQuotaResetCell, {
      props: { account }, global: { plugins: [i18n], stubs },
    })
    for (const language of ['zh', 'en', 'zh'] as const) {
      i18n.global.locale.value = language
      await nextTick()
      expect(wrapper.text()).toContain(formatDate(EXPIRY, language))
      expect(wrapper.get('span[title]').attributes('title')).toBe(formatDate(EXPIRY, language, true))
      expect(wrapper.get('[data-testid="codex-credits"]').attributes('title'))
        .toContain(new Date(UPDATED_AT).toLocaleString(language))
    }
    expect(JSON.stringify(account)).toBe(original)
  })
})
