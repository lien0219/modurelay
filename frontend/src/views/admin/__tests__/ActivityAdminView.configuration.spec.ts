import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Activity } from '@/types'
import ActivityAdminView from '../ActivityAdminView.vue'

const { api, showError, showSuccess } = vi.hoisted(() => ({
  api: {
    getActivityCenter: vi.fn(), updateCenterSettings: vi.fn(), updateActivity: vi.fn(),
    publishLotteryConfig: vi.fn(), publishBenefitConfig: vi.fn(),
  },
  showError: vi.fn(), showSuccess: vi.fn(),
}))

vi.mock('@/api/admin/activity', () => ({ default: api }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ fetchPublicSettings: vi.fn(), showError, showSuccess }),
}))
vi.mock('@/composables/useStepUp', () => ({
  useStepUp: () => ({ run: (action: () => Promise<unknown>) => action() }),
  isStepUpBlocked: () => false, isStepUpCancelled: () => false, stepUpBlockReason: () => '',
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

function activity(type: Activity['type'] = 'recharge_lottery'): Activity {
  return {
    id: 1, slug: type === 'recharge_lottery' ? 'recharge-lottery' : 'limited-time-benefit',
    type, title: 'Saved title', description: 'Saved description', status: 'published',
    enabled: true, sort_order: 10, current_config_version: 1, availability: 'active',
    created_at: '2026-11-17T00:00:00Z', updated_at: '2026-11-17T00:00:00Z',
    ...(type === 'recharge_lottery' ? {
      lottery: {
        id: 1, version: 1, currency: 'USD', recharge_threshold: '100', draws_per_threshold: 1,
        max_chances_per_order: 10, per_user_draw_limit: 0, daily_draw_limit: 5,
        daily_limit_timezone: 'Asia/Shanghai', starts_at: null, ends_at: null,
        prizes: [
          { id: 1, name: 'Reward', amount: '10', probability_ppm: 100_000, sort_order: 10 },
          { id: 2, name: 'Try again', amount: '0', probability_ppm: 900_000, sort_order: 20 },
        ],
      },
    } : {
      benefit: {
        id: 1, version: 1, currency: 'USD', reward_amount: '5', random_min_amount: '0',
        random_max_amount: '0', total_stock: 100, per_user_limit: 1, daily_claim_limit: 1,
        daily_limit_timezone: 'Asia/Shanghai', starts_at: null, ends_at: null, claimed_count: 0,
      },
    }),
  }
}

function mountView() {
  return mount(ActivityAdminView, {
    global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Icon: true, TotpStepUpDialog: true } },
  })
}

describe('ActivityAdminView independent configuration saves', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.getActivityCenter.mockResolvedValue({ enabled: true, activities: [activity()] })
    api.updateActivity.mockImplementation(async () => activity())
    api.publishLotteryConfig.mockImplementation(async () => activity())
    api.publishBenefitConfig.mockImplementation(async () => activity('limited_time_benefit'))
  })

  it('preserves the unpublished lottery threshold when saving basic settings', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[min="0.00000001"]').setValue('250')
    await wrapper.findAll('form')[0].trigger('submit')
    await flushPromises()

    expect(api.updateActivity).toHaveBeenCalledOnce()
    expect((wrapper.get('input[min="0.00000001"]').element as HTMLInputElement).value).toBe('250')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()
    expect(api.publishLotteryConfig).toHaveBeenCalledWith('recharge-lottery', expect.objectContaining({ recharge_threshold: '250' }))
  })

  it('preserves the unpublished benefit reward when saving basic settings', async () => {
    api.getActivityCenter.mockResolvedValue({ enabled: true, activities: [activity('limited_time_benefit')] })
    api.updateActivity.mockResolvedValue(activity('limited_time_benefit'))
    const wrapper = mountView()
    await flushPromises()
    const reward = '[data-testid="benefit-reward-amount-limited-time-benefit"]'
    await wrapper.get(reward).setValue('12.5')
    await wrapper.findAll('form')[0].trigger('submit')
    await flushPromises()

    expect((wrapper.get(reward).element as HTMLInputElement).value).toBe('12.5')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()
    expect(api.publishBenefitConfig).toHaveBeenCalledWith('limited-time-benefit', expect.objectContaining({ reward_amount: '12.5' }))
  })

  it.each(['recharge_lottery', 'limited_time_benefit'] as const)('preserves unsaved basic settings when publishing %s', async type => {
    api.getActivityCenter.mockResolvedValue({ enabled: true, activities: [activity(type)] })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.findAll('form')[0].get('input[type="text"]').setValue('Unpublished title')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect((wrapper.findAll('form')[0].get('input[type="text"]').element as HTMLInputElement).value).toBe('Unpublished title')
    await wrapper.findAll('form')[0].trigger('submit')
    await flushPromises()
    expect(api.updateActivity).toHaveBeenCalledWith(activity(type).slug, expect.objectContaining({ title: 'Unpublished title' }))
  })

  it('prevents competing saves for the same activity while a request is pending', async () => {
    let finishSave!: (value: Activity) => void
    api.updateActivity.mockReturnValue(new Promise<Activity>(resolve => { finishSave = resolve }))
    const wrapper = mountView()
    await flushPromises()
    const forms = wrapper.findAll('form')
    await forms[0].trigger('submit')
    expect(forms[1].get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await forms[1].trigger('submit')
    await flushPromises()
    expect(api.publishLotteryConfig).not.toHaveBeenCalled()
    finishSave(activity())
    await flushPromises()
    expect(forms[1].get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })

  it('keeps the submitted base payload stable and retains newer edits made before the response', async () => {
    let finishSave!: (value: Activity) => void
    api.updateActivity.mockReturnValue(new Promise<Activity>(resolve => { finishSave = resolve }))
    const wrapper = mountView()
    await flushPromises()
    const form = wrapper.findAll('form')[0]
    const title = form.get('input[type="text"]')
    await title.setValue('Submitted title')
    await form.trigger('submit')
    await title.setValue('Newer draft')

    expect(api.updateActivity.mock.calls[0][1].title).toBe('Submitted title')
    expect(wrapper.get('.activity-admin-refresh').attributes('disabled')).toBeDefined()
    finishSave({ ...activity(), title: 'Submitted title' })
    await flushPromises()

    expect((title.element as HTMLInputElement).value).toBe('Newer draft')
    expect(wrapper.get('.activity-admin-name').text()).toBe('Submitted title')
    expect(wrapper.get('.activity-admin-refresh').attributes('disabled')).toBeUndefined()
  })

  it.each(['recharge_lottery', 'limited_time_benefit'] as const)('retains newer %s configuration edits while publishing', async type => {
    let finishSave!: (value: Activity) => void
    const publish = type === 'recharge_lottery' ? api.publishLotteryConfig : api.publishBenefitConfig
    api.getActivityCenter.mockResolvedValue({ enabled: true, activities: [activity(type)] })
    publish.mockReturnValue(new Promise<Activity>(resolve => { finishSave = resolve }))
    const wrapper = mountView()
    await flushPromises()
    const input = wrapper.get(type === 'recharge_lottery'
      ? 'input[min="0.00000001"]' : '[data-testid="benefit-reward-amount-limited-time-benefit"]')
    await input.setValue('25')
    await wrapper.findAll('form')[1].trigger('submit')
    await input.setValue('30')
    expect(publish.mock.calls[0][1][type === 'recharge_lottery' ? 'recharge_threshold' : 'reward_amount']).toBe('25')
    finishSave(activity(type))
    await flushPromises()

    expect((input.element as HTMLInputElement).value).toBe('30')
  })

  it('keeps drafts and restores save controls after a rejected publish', async () => {
    api.publishLotteryConfig.mockRejectedValue(new Error('Configuration was rejected'))
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('input[min="0.00000001"]').setValue('250')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect((wrapper.get('input[min="0.00000001"]').element as HTMLInputElement).value).toBe('250')
    expect(wrapper.get('[role="alert"]').text()).toBe('Configuration was rejected')
    expect(wrapper.findAll('button[type="submit"]').every(button => button.attributes('disabled') === undefined)).toBe(true)
  })

  it('disables the center switch until the initial configuration has loaded', async () => {
    let finishLoad!: (value: { enabled: boolean; activities: Activity[] }) => void
    api.getActivityCenter.mockReturnValue(new Promise(resolve => { finishLoad = resolve }))
    const wrapper = mountView()
    const toggle = wrapper.get('input[type="checkbox"]')
    expect(toggle.attributes('disabled')).toBeDefined()
    await toggle.trigger('change')
    expect(api.updateCenterSettings).not.toHaveBeenCalled()
    finishLoad({ enabled: true, activities: [activity()] })
    await flushPromises()
    expect(toggle.attributes('disabled')).toBeUndefined()
    expect((toggle.element as HTMLInputElement).checked).toBe(true)
  })

  it('focuses the submitted activity error when multiple activities have validation errors', async () => {
    api.getActivityCenter.mockResolvedValue({ enabled: true, activities: [activity(), activity('limited_time_benefit')] })
    const wrapper = mountView()
    await flushPromises()
    const lottery = wrapper.get('.activity-admin-config--lottery')
    const benefit = wrapper.get('.activity-admin-config--benefit')
    await lottery.get('input[min="0.00000001"]').setValue('0')
    await lottery.trigger('submit')
    await flushPromises()
    await benefit.get('input[min="1"]').setValue('0')
    await benefit.trigger('submit')
    await flushPromises()
    const lotteryFocus = vi.spyOn(lottery.get('[role="alert"]').element as HTMLElement, 'focus')
    const benefitFocus = vi.spyOn(benefit.get('[role="alert"]').element as HTMLElement, 'focus')
    await lottery.trigger('submit')
    await flushPromises()

    expect(lotteryFocus).toHaveBeenCalledOnce()
    expect(benefitFocus).not.toHaveBeenCalled()
    expect(api.publishLotteryConfig).not.toHaveBeenCalled()
    expect(api.publishBenefitConfig).not.toHaveBeenCalled()
  })
})
