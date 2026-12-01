import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import messages from '@/i18n/locales/en/cryptoRecharge'
import admin from '@/i18n/locales/en/admin/settings'
import ChainRechargeSettings from '../ChainRechargeSettings.vue'

const mocks = vi.hoisted(() => ({ read: vi.fn(), save: vi.fn(), verify: vi.fn(), setAdmission: vi.fn(), orders: vi.fn(), adopt: vi.fn() }))
vi.mock('@/api/admin/chainRecharge', () => ({ chainRechargeAdminAPI: mocks }))

const profile = { id: '00000000-0000-0000-0000-000000000089', name: 'Main merchant', provider: 'coinpayments', region: 'a',
  healthy: true, checked_at: '2026-11-30T12:00:00Z', created_at: '2026-11-30T12:00:00Z', pilot_user_ids: [1], min_cny: '1.00', max_cny: '30.00', daily_cny: '50.00' }

describe('Chain checkout settings', () => {
  it('loads redacted revisions on demand and stops accepting without a verification prompt', async () => {
    mocks.read.mockReset().mockResolvedValue({ mode: 'pilot', active_profile_id: profile.id, credentials_ready: true, profiles: [profile], pending_orders: 1, review_orders: 0 })
    mocks.setAdmission.mockReset().mockResolvedValue(undefined)
    const wrapper = mount(ChainRechargeSettings, {
      props: { enabled: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { cryptoRecharge: messages, admin, common: { cancel: 'Cancel' } } } })], stubs: { TotpStepUpDialog: true, RouterLink: true } },
    })
    expect(mocks.read).not.toHaveBeenCalled()
    await wrapper.get('details').trigger('toggle')
    // A synthetic toggle event alone never changes the open DOM property.
    expect(mocks.read).not.toHaveBeenCalled()
    ;(wrapper.get('details').element as HTMLDetailsElement).open = true
    await wrapper.get('details').trigger('toggle')
    await flushPromises()
    expect(wrapper.text()).toContain(profile.name)
    expect(wrapper.text()).not.toContain('fixture-secret')
    await wrapper.get('[data-testid="chain-recharge-stop"]').trigger('click')
    await flushPromises()
    expect(mocks.setAdmission).toHaveBeenCalledWith('off')
    wrapper.unmount()
  })

  it('reveals channel draft fields only on request and discards them on cancel', async () => {
    mocks.read.mockReset().mockResolvedValue({ mode: 'off', credentials_ready: true, profiles: [], pending_orders: 0, review_orders: 0 })
    mocks.save.mockReset().mockResolvedValue(undefined)
    const wrapper = mount(ChainRechargeSettings, {
      props: { enabled: false },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', missingWarn: false, messages: { en: { cryptoRecharge: messages, admin, common: { cancel: 'Cancel' } } } })], stubs: { TotpStepUpDialog: true, RouterLink: true } },
    })
    const disclosure = wrapper.get('details')
    ;(disclosure.element as HTMLDetailsElement).open = true
    await disclosure.trigger('toggle')
    await flushPromises()
    expect(wrapper.find('[data-testid="chain-recharge-save"]').exists()).toBe(false)

    const add = wrapper.get('[data-testid="chain-recharge-add"]')
    await add.trigger('click')
    const draft = wrapper.get('[data-testid="chain-recharge-draft"]')
    const provider = draft.get<HTMLSelectElement>('select')
    const selectedNetworks = () => draft.findAll<HTMLInputElement>('input[type="checkbox"]:checked').map(input => input.element.value)
    const allNetworks = ['trc20', 'erc20', 'bep20', 'polygon', 'arbitrum', 'solana']
    expect(provider.element.value).toBe('coinpayments')
    expect(selectedNetworks()).toEqual(allNetworks)
    await draft.get('input[value="solana"]').setValue(false)
    expect(selectedNetworks()).toEqual(allNetworks.slice(0, -1))
    await provider.setValue('okx')
    expect(selectedNetworks()).toEqual([])
    await provider.setValue('coinpayments')
    expect(selectedNetworks()).toEqual(allNetworks)

    const secret = draft.get('input[type="password"]')
    await secret.setValue('unsaved-fixture-credential')
    await wrapper.get('[data-testid="chain-recharge-cancel"]').trigger('click')
    expect(wrapper.find('[data-testid="chain-recharge-draft"]').exists()).toBe(false)
    expect(mocks.save).not.toHaveBeenCalled()
    await add.trigger('click')
    const reopened = wrapper.get('[data-testid="chain-recharge-draft"]')
    expect(reopened.get<HTMLInputElement>('input[type="password"]').element.value).toBe('')
    expect(reopened.findAll<HTMLInputElement>('input[type="checkbox"]:checked').map(input => input.element.value)).toEqual(allNetworks)

    await reopened.get('select').setValue('okx')
    await reopened.get('input[placeholder="1, 2"]').setValue('1')
    await reopened.get('[data-testid="chain-recharge-save"]').trigger('click')
    await flushPromises()
    expect(mocks.save).toHaveBeenCalledWith(expect.objectContaining({ provider: 'okx', networks: ['trc20'] }))
    wrapper.unmount()
  })

  it('inherits the saved network subset when creating a revision', async () => {
    const networks = ['erc20', 'solana']
    mocks.read.mockReset().mockResolvedValue({ mode: 'off', credentials_ready: true, profiles: [{ ...profile, networks }], pending_orders: 0, review_orders: 0 })
    mocks.save.mockClear()
    const wrapper = mount(ChainRechargeSettings, {
      props: { enabled: false },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', missingWarn: false, messages: { en: { cryptoRecharge: messages, admin, common: { cancel: 'Cancel' } } } })], stubs: { TotpStepUpDialog: true, RouterLink: true } },
    })
    const disclosure = wrapper.get<HTMLDetailsElement>('details')
    disclosure.element.open = true
    await disclosure.trigger('toggle')
    await flushPromises()
    const revise = wrapper.findAll('button').find(button => button.text() === messages.admin.revise)
    expect(revise).toBeDefined()
    await revise!.trigger('click')
    const draft = wrapper.get('[data-testid="chain-recharge-draft"]')
    expect(draft.findAll<HTMLInputElement>('input[type="checkbox"]:checked').map(input => input.element.value)).toEqual(networks)
    expect(mocks.save).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
