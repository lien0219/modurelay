import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import english from '@/i18n/locales/en/dashboard'
import chinese from '@/i18n/locales/zh/dashboard'
import UserDashboardQuickActions from '../UserDashboardQuickActions.vue'

const { push, refreshAccess, permission } = vi.hoisted(() => ({
  push: vi.fn(),
  refreshAccess: vi.fn().mockResolvedValue(false),
  permission: { allowed: { value: false } },
}))

vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/composables/useBatchImageAccess', async () => {
  const { ref } = await import('vue')
  permission.allowed = ref(false)
  return {
    useBatchImageAccess: () => ({
      canUseBatchImage: permission.allowed,
      refreshBatchImageAccess: refreshAccess,
    }),
  }
})

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  permission.allowed.value = false
})

function mountActions() {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en: english, zh: chinese } })
  const wrapper = mount(UserDashboardQuickActions, {
    global: { plugins: [i18n], stubs: { Icon: true } },
  })
  return { wrapper, i18n }
}

describe('UserDashboardQuickActions', () => {
  it('keeps the three standard actions and their descriptions while refreshing access once', async () => {
    const { wrapper } = mountActions()
    expect(refreshAccess).toHaveBeenCalledOnce()
    expect(wrapper.get('section').attributes('aria-label')).toBe(english.dashboard.quickActions)
    expect(wrapper.findAll('.dashboard-shortcut__label').map(label => label.text())).toEqual([
      english.dashboard.createApiKey,
      english.dashboard.viewUsage,
      english.dashboard.redeemCode,
    ])
    expect(wrapper.findAll('.dashboard-shortcut__description').map(description => description.text())).toEqual([
      english.dashboard.generateNewKey,
      english.dashboard.checkDetailedLogs,
      english.dashboard.addBalanceWithCode,
    ])
    const buttons = wrapper.findAll('button')
    for (const button of buttons) {
      expect(button.attributes('type')).toBe('button')
      await button.trigger('click')
    }
    expect(push.mock.calls).toEqual([['/keys'], ['/usage'], ['/redeem']])
  })

  it('reacts to batch-image permission changes and retains the original route order', async () => {
    const { wrapper } = mountActions()
    expect(wrapper.text()).not.toContain(english.dashboard.batchImageAgent)
    permission.allowed.value = true
    await nextTick()
    expect(wrapper.findAll('.dashboard-shortcut__label').map(label => label.text())).toEqual([
      english.dashboard.createApiKey,
      english.dashboard.viewUsage,
      english.dashboard.batchImageAgent,
      english.dashboard.redeemCode,
    ])
    expect(wrapper.text()).toContain(english.dashboard.batchImageAgentDesc)
    for (const button of wrapper.findAll('button')) await button.trigger('click')
    expect(push.mock.calls).toEqual([['/keys'], ['/usage'], ['/batch-image'], ['/redeem']])

    permission.allowed.value = false
    await nextTick()
    expect(wrapper.findAll('button')).toHaveLength(3)
    expect(wrapper.text()).not.toContain(english.dashboard.batchImageAgent)
    expect(refreshAccess).toHaveBeenCalledOnce()
  })

  it('preserves all action text when switching between English and Chinese', async () => {
    permission.allowed.value = true
    const { wrapper, i18n } = mountActions()
    expect(wrapper.findAll('button')).toHaveLength(4)
    i18n.global.locale.value = 'zh'
    await nextTick()
    expect(wrapper.get('h2').text()).toBe(chinese.dashboard.quickActions)
    expect(wrapper.findAll('.dashboard-shortcut__label').map(label => label.text())).toEqual([
      chinese.dashboard.createApiKey,
      chinese.dashboard.viewUsage,
      chinese.dashboard.batchImageAgent,
      chinese.dashboard.redeemCode,
    ])
    expect(wrapper.findAll('.dashboard-shortcut__description').map(description => description.text())).toEqual([
      chinese.dashboard.generateNewKey,
      chinese.dashboard.checkDetailedLogs,
      chinese.dashboard.batchImageAgentDesc,
      chinese.dashboard.addBalanceWithCode,
    ])
  })
})
