import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { Activity } from '@/types'
import Select from '@/components/common/Select.vue'
import ActivityAdminView from '../ActivityAdminView.vue'

const {
  getActivityCenter,
  updateCenterSettings,
  updateActivity,
  publishLotteryConfig,
  publishBenefitConfig,
  listRecords,
  getRecord,
  stepUpRun,
  fetchPublicSettings,
} = vi.hoisted(() => ({
  getActivityCenter: vi.fn(),
  updateCenterSettings: vi.fn(),
  updateActivity: vi.fn(),
  publishLotteryConfig: vi.fn(),
  publishBenefitConfig: vi.fn(),
  listRecords: vi.fn(),
  getRecord: vi.fn(),
  stepUpRun: vi.fn((action: () => Promise<unknown>) => action()),
  fetchPublicSettings: vi.fn(),
}))

vi.mock('@/api/admin/activity', () => ({
  default: { getActivityCenter, updateCenterSettings, updateActivity, publishLotteryConfig, publishBenefitConfig, listRecords, getRecord },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    fetchPublicSettings,
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}))

vi.mock('@/composables/useStepUp', () => ({
  useStepUp: () => ({ run: stepUpRun, visible: { value: false } }),
  isStepUpBlocked: () => false,
  isStepUpCancelled: () => false,
  stepUpBlockReason: () => '',
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const lotteryActivity: Activity = {
  id: 1,
  slug: 'recharge-lottery',
  type: 'recharge_lottery',
  title: 'Lottery',
  description: 'Recharge and draw',
  status: 'published',
  enabled: false,
  sort_order: 10,
  current_config_version: 1,
  availability: 'closed',
  closed_reason: 'disabled',
  created_at: '2026-09-01T00:00:00Z',
  updated_at: '2026-09-01T00:00:00Z',
  lottery: {
    id: 1,
    version: 1,
    currency: 'USD',
    recharge_threshold: '100',
    draws_per_threshold: 1,
    max_chances_per_order: 10,
    per_user_draw_limit: 0,
    daily_draw_limit: 5,
    daily_limit_timezone: 'Asia/Shanghai',
    starts_at: null,
    ends_at: null,
    prizes: [
      { id: 1, name: 'Reward', amount: '10', probability_ppm: 100_000, sort_order: 10 },
      { id: 2, name: 'Try again', amount: '0', probability_ppm: 900_000, sort_order: 20 },
    ],
  },
}

const benefitActivity: Activity = {
  id: 2,
  slug: 'limited-time-benefit',
  type: 'limited_time_benefit',
  title: 'Benefit',
  description: 'Limited benefit',
  status: 'published',
  enabled: false,
  sort_order: 20,
  current_config_version: 1,
  availability: 'closed',
  closed_reason: 'disabled',
  created_at: '2026-09-01T00:00:00Z',
  updated_at: '2026-09-01T00:00:00Z',
  benefit: {
    id: 2,
    version: 1,
    currency: 'USD',
    reward_amount: '5',
    random_min_amount: '0',
    random_max_amount: '0',
    total_stock: 100,
    per_user_limit: 1,
    daily_claim_limit: 1,
    daily_limit_timezone: 'Asia/Shanghai',
    starts_at: null,
    ends_at: null,
    claimed_count: 0,
  },
}

function mountView() {
  return mount(ActivityAdminView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true,
        TotpStepUpDialog: true,
      },
    },
  })
}

describe('ActivityAdminView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listRecords.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 })
    getActivityCenter.mockResolvedValue({ enabled: false, activities: [lotteryActivity] })
    updateCenterSettings.mockResolvedValue({ enabled: true, activities: [lotteryActivity] })
  })

  it('loads record tabs lazily and preserves unsaved configuration across tab changes', async () => {
    const wrapper = mountView()
    await flushPromises()
    const title = wrapper.get('input[type="text"][maxlength="120"]')
    await title.setValue('Unsaved activity name')
    expect(listRecords).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="activity-admin-tab-lottery"]').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'lottery', page: 1, page_size: 20, sort_by: 'created_at', sort_order: 'desc' })
    expect(wrapper.get('[data-testid="activity-admin-tab-lottery"]').attributes('aria-selected')).toBe('true')
    await wrapper.get('[data-testid="activity-admin-tab-benefit"]').trigger('click')
    await flushPromises()
    expect(listRecords).toHaveBeenLastCalledWith({ kind: 'benefit', page: 1, page_size: 20, sort_by: 'created_at', sort_order: 'desc' })
    await wrapper.get('[data-testid="activity-admin-tab-config"]').trigger('click')
    expect((wrapper.get('input[type="text"][maxlength="120"]').element as HTMLInputElement).value).toBe('Unsaved activity name')
    expect(getActivityCenter).toHaveBeenCalledOnce()
  })

  it('allows record tabs to be selected with the keyboard', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('[data-testid="activity-admin-tab-config"]').trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(wrapper.get('[data-testid="activity-admin-tab-lottery"]').attributes('aria-selected')).toBe('true')
    await wrapper.get('[data-testid="activity-admin-tab-lottery"]').trigger('keydown', { key: 'End' })
    await flushPromises()
    expect(wrapper.get('[data-testid="activity-admin-tab-benefit"]').attributes('tabindex')).toBe('0')
    await wrapper.get('[data-testid="activity-admin-tab-benefit"]').trigger('keydown', { key: 'Home' })
    expect(wrapper.get('[data-testid="activity-admin-tab-config"]').attributes('aria-selected')).toBe('true')
  })

  it('rejects a probability total other than 100 percent before publishing', async () => {
    const wrapper = mountView()
    await flushPromises()
    const probabilityInputs = wrapper.findAll('input[type="number"][max="100"]')
    expect(probabilityInputs).toHaveLength(2)
    await probabilityInputs[0].setValue('20')
    await probabilityInputs[1].setValue('20')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect(publishLotteryConfig).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.activities.probabilityInvalid')
  })

  it('publishes the recharge threshold as a string after editing the number input', async () => {
    publishLotteryConfig.mockResolvedValue(lotteryActivity)
    const wrapper = mountView()
    await flushPromises()
    const thresholdInput = wrapper.find('input[type="number"][min="0.00000001"]')

    await thresholdInput.setValue('100')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect(publishLotteryConfig).toHaveBeenCalledOnce()
    expect(publishLotteryConfig).toHaveBeenCalledWith(
      'recharge-lottery',
      expect.objectContaining({ recharge_threshold: '100' }),
    )
    expect(typeof publishLotteryConfig.mock.calls[0][1].recharge_threshold).toBe('string')
  })

  it('runs the global navigation switch through the step-up controller', async () => {
    const wrapper = mountView()
    await flushPromises()
    const globalSwitch = wrapper.find('input[type="checkbox"]')
    await globalSwitch.setValue(true)
    await flushPromises()

    expect(stepUpRun).toHaveBeenCalledOnce()
    expect(updateCenterSettings).toHaveBeenCalledWith(true)
    expect(fetchPublicSettings).toHaveBeenCalledWith(true)
  })

  it('toggles the lottery and benefit independently from the global navigation switch', async () => {
    getActivityCenter.mockResolvedValue({ enabled: false, activities: [lotteryActivity, benefitActivity] })
    updateActivity.mockImplementation(async (slug: string, payload: { enabled: boolean }) => ({
      ...(slug === lotteryActivity.slug ? lotteryActivity : benefitActivity),
      enabled: payload.enabled,
    }))
    const wrapper = mountView()
    await flushPromises()

    const lotterySwitch = wrapper.get('[data-testid="activity-enabled-toggle-recharge-lottery"]')
    const benefitSwitch = wrapper.get('[data-testid="activity-enabled-toggle-limited-time-benefit"]')
    await lotterySwitch.setValue(true)
    await flushPromises()
    await benefitSwitch.setValue(true)
    await flushPromises()

    expect(updateCenterSettings).not.toHaveBeenCalled()
    expect(updateActivity).toHaveBeenNthCalledWith(1, 'recharge-lottery', { enabled: true })
    expect(updateActivity).toHaveBeenNthCalledWith(2, 'limited-time-benefit', { enabled: true })
    expect(stepUpRun).toHaveBeenCalledTimes(2)
    expect((lotterySwitch.element as HTMLInputElement).checked).toBe(true)
    expect((benefitSwitch.element as HTMLInputElement).checked).toBe(true)
  })

  it('publishes a random benefit range when reward amount is zero', async () => {
    const randomBenefit: Activity = {
      ...benefitActivity,
      benefit: {
        ...benefitActivity.benefit!,
        reward_amount: '0',
        random_min_amount: '0.01',
        random_max_amount: '1.00',
      },
    }
    getActivityCenter.mockResolvedValue({ enabled: true, activities: [randomBenefit] })
    publishBenefitConfig.mockResolvedValue(randomBenefit)
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-random-min-limited-time-benefit"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="benefit-daily-claim-rule"]').text()).toContain('admin.activities.dailyBenefitRule')
    await wrapper.get('[data-testid="benefit-random-min-limited-time-benefit"]').setValue('0.25')
    await wrapper.get('[data-testid="benefit-random-max-limited-time-benefit"]').setValue('3.75')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect(publishBenefitConfig).toHaveBeenCalledWith('limited-time-benefit', expect.objectContaining({
      reward_amount: '0',
      random_min_amount: '0.25',
      random_max_amount: '3.75',
      per_user_limit: 1,
    }))
  })

  it('rejects an invalid random range before publishing', async () => {
    const randomBenefit: Activity = {
      ...benefitActivity,
      benefit: {
        ...benefitActivity.benefit!,
        reward_amount: '0',
        random_min_amount: '0.01',
        random_max_amount: '1.00',
      },
    }
    getActivityCenter.mockResolvedValue({ enabled: true, activities: [randomBenefit] })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="benefit-random-min-limited-time-benefit"]').setValue('2.00')
    await wrapper.get('[data-testid="benefit-random-max-limited-time-benefit"]').setValue('1.00')
    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect(publishBenefitConfig).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.activities.invalidRandomRange')
  })

  it('clears random bounds when publishing a fixed benefit', async () => {
    getActivityCenter.mockResolvedValue({ enabled: true, activities: [benefitActivity] })
    publishBenefitConfig.mockResolvedValue(benefitActivity)
    const wrapper = mountView()
    await flushPromises()

    await wrapper.findAll('form')[1].trigger('submit')
    await flushPromises()

    expect(publishBenefitConfig).toHaveBeenCalledWith('limited-time-benefit', expect.objectContaining({
      reward_amount: '5',
      random_min_amount: '0',
      random_max_amount: '0',
    }))
  })

  it('preserves all basic settings controls and sends the original update fields', async () => {
    updateActivity.mockResolvedValue(lotteryActivity)
    const wrapper = mountView()
    await flushPromises()
    const base = wrapper.get('.activity-admin-base')
    await base.get('input[type="text"]').setValue('Updated activity')
    await base.get('textarea').setValue('Complete activity description')
    await base.get('input[type="number"]').setValue('30')
    base.getComponent(Select).vm.$emit('update:modelValue', 'draft')
    await base.trigger('submit')
    await flushPromises()

    expect(updateActivity).toHaveBeenCalledWith('recharge-lottery', {
      title: 'Updated activity', description: 'Complete activity description',
      status: 'draft', enabled: false, sort_order: 30,
    })
  })

  it('keeps qualification, limit, schedule and prize fields connected to the complete lottery payload', async () => {
    publishLotteryConfig.mockResolvedValue(lotteryActivity)
    const wrapper = mountView()
    await flushPromises()
    const config = wrapper.get('.activity-admin-config--lottery')
    const eligibility = config.get('.activity-admin-fieldset--eligibility').findAll('input')
    expect((eligibility[0].element as HTMLInputElement).value).toBe('$')
    expect(eligibility[0].attributes('disabled')).toBeDefined()
    await eligibility[1].setValue('250.25')
    await eligibility[2].setValue('2')
    const limits = config.get('.activity-admin-fieldset--limits').findAll('input')
    await limits[0].setValue('3')
    await limits[1].setValue('4')
    await limits[2].setValue('5')
    const schedule = config.get('.activity-admin-fieldset--schedule').findAll('input')
    await schedule[0].setValue('UTC')
    await schedule[1].setValue('2026-11-17T10:00')
    await schedule[2].setValue('2026-11-18T10:00')
    await config.get('[aria-label="admin.activities.prizeName 1"]').setValue('Updated reward')
    await config.get('[aria-label="admin.activities.prizeAmount 1"]').setValue('20.25')
    await config.trigger('submit')
    await flushPromises()

    expect(publishLotteryConfig).toHaveBeenCalledWith('recharge-lottery', {
      currency: 'USD', recharge_threshold: '250.25', draws_per_threshold: 2,
      max_chances_per_order: 3, per_user_draw_limit: 4, daily_draw_limit: 5,
      daily_limit_timezone: 'UTC',
      starts_at: new Date('2026-11-17T10:00').toISOString(),
      ends_at: new Date('2026-11-18T10:00').toISOString(),
      prizes: [
        { name: 'Updated reward', amount: '20.25', probability_ppm: 100_000, sort_order: 10 },
        { name: 'Try again', amount: '0', probability_ppm: 900_000, sort_order: 20 },
      ],
    })
  })

  it('retains accessible prize editing and the two-prize minimum for add and remove actions', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.findAll('.activity-admin-prize-table tbody tr')).toHaveLength(2)
    expect(wrapper.findAll('.activity-admin-remove-prize').every(button => button.attributes('disabled') !== undefined)).toBe(true)
    await wrapper.get('.activity-admin-add-prize').trigger('click')
    expect(wrapper.findAll('.activity-admin-prize-table tbody tr')).toHaveLength(3)
    expect(wrapper.get('[aria-label="admin.activities.prizeName 3"]').exists()).toBe(true)
    await wrapper.findAll('.activity-admin-remove-prize')[2].trigger('click')
    expect(wrapper.findAll('.activity-admin-prize-table tbody tr')).toHaveLength(2)
    expect(wrapper.findAll('.activity-admin-remove-prize').every(button => button.attributes('disabled') !== undefined)).toBe(true)
  })

  it('keeps the fixed benefit amount, inventory, schedule and daily claim meaning when publishing', async () => {
    getActivityCenter.mockResolvedValue({ enabled: true, activities: [benefitActivity] })
    publishBenefitConfig.mockResolvedValue(benefitActivity)
    const wrapper = mountView()
    await flushPromises()
    const config = wrapper.get('.activity-admin-config--benefit')
    const fields = config.findAll('fieldset')[0].findAll('input')
    expect((fields[0].element as HTMLInputElement).value).toBe('$')
    expect(fields[0].attributes('disabled')).toBeDefined()
    await fields[1].setValue('8.25')
    await fields[2].setValue('99')
    const dates = config.findAll('input[type="datetime-local"]')
    await dates[0].setValue('2026-11-17T10:00')
    await dates[1].setValue('2026-11-18T10:00')
    expect(config.get('[data-testid="benefit-daily-claim-rule"]').text()).toBe('admin.activities.dailyBenefitRule')
    expect(config.findAll('[aria-live="polite"]')).toHaveLength(1)
    await config.trigger('submit')
    await flushPromises()

    expect(publishBenefitConfig).toHaveBeenCalledWith('limited-time-benefit', {
      currency: 'USD', reward_amount: '8.25', random_min_amount: '0', random_max_amount: '0',
      total_stock: 99, per_user_limit: 1,
      starts_at: new Date('2026-11-17T10:00').toISOString(),
      ends_at: new Date('2026-11-18T10:00').toISOString(),
    })
  })
})
