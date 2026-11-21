import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { Activity } from '@/types'
import ActivityCenterView from '../ActivityCenterView.vue'

const testDirectory = dirname(fileURLToPath(import.meta.url))
const viewSource = readFileSync(resolve(testDirectory, '../ActivityCenterView.vue'), 'utf8')
const appSource = readFileSync(resolve(testDirectory, '../../../App.vue'), 'utf8')

const { gsapTimeline, gsapSet, gsapMatchMedia, gsapPhases, gsapControls } = vi.hoisted(() => {
  const controls = { autoComplete: true }
  const phases: Array<{
    target: unknown
    vars: Record<string, unknown>
    position?: string
  }> = []
  const timeline = vi.fn((options?: { onComplete?: () => void }) => {
    const instance = {
      to: vi.fn(),
      kill: vi.fn(),
    }
    instance.to.mockImplementation((target: unknown, vars: Record<string, unknown>, position?: string) => {
      phases.push({ target, vars, position })
      return instance
    })
    if (controls.autoComplete) queueMicrotask(() => options?.onComplete?.())
    return instance
  })
  const set = vi.fn()
  const matchMedia = vi.fn(() => {
    let cleanup: (() => void) | undefined
    return {
      add: vi.fn((query: string, handler: () => void | (() => void)) => {
        if (!globalThis.matchMedia?.(query).matches) return
        const result = handler()
        if (typeof result === 'function') cleanup = result
      }),
      revert: vi.fn(() => cleanup?.()),
    }
  })
  return { gsapTimeline: timeline, gsapSet: set, gsapMatchMedia: matchMedia, gsapPhases: phases, gsapControls: controls }
})

vi.mock('gsap', () => ({
  gsap: {
    timeline: gsapTimeline,
    set: gsapSet,
    matchMedia: gsapMatchMedia,
  },
}))

const { listActivities, listRewards, getActivity, drawLottery, claimBenefit, showWarning, showError, showSuccess, refreshUser } = vi.hoisted(() => ({
  listActivities: vi.fn(),
  listRewards: vi.fn(),
  getActivity: vi.fn(),
  drawLottery: vi.fn(),
  claimBenefit: vi.fn(),
  showWarning: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  refreshUser: vi.fn(),
}))

vi.mock('@/api/activity', () => ({
  default: { listActivities, listRewards, getActivity, drawLottery, claimBenefit },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showWarning,
    showError,
    showSuccess,
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ refreshUser }),
}))

const { localeState } = vi.hoisted(() => ({ localeState: { locale: null as import('vue').Ref<string> | null } }))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  const { ref } = await import('vue')
  localeState.locale = ref('en')
  return {
    ...actual,
    useI18n: () => ({
      locale: localeState.locale!,
      t: (key: string, params?: Record<string, string | number>) => params
        ? `${key} ${Object.values(params).join(' ')}`
        : key,
    }),
  }
})

const activeLottery: Activity = {
  id: 1,
  slug: 'recharge-lottery',
  type: 'recharge_lottery',
  title: 'Lottery',
  description: 'Recharge and draw',
  status: 'published',
  enabled: true,
  sort_order: 10,
  current_config_version: 2,
  availability: 'active',
  created_at: '2026-09-01T00:00:00Z',
  updated_at: '2026-09-01T00:00:00Z',
  participation: {
    available_draws: 1,
    granted_draws: 1,
    used_draws: 0,
    drawn_today: 0,
    cumulative_recharge_amount: '30',
    recharge_progress_amount: '30',
    next_draw_recharge_amount: '70',
    reward_total: '12.34',
  },
  lottery: {
    id: 2,
    version: 2,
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

const closedBenefit: Activity = {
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
  participation: { benefit_claims: 0, remaining_stock: 10 },
  benefit: {
    id: 3,
    version: 1,
    currency: 'USD',
    reward_amount: '5',
    random_min_amount: '0',
    random_max_amount: '0',
    total_stock: 10,
    per_user_limit: 1,
    daily_claim_limit: 1,
    daily_limit_timezone: 'Asia/Shanghai',
    starts_at: null,
    ends_at: null,
    claimed_count: 0,
  },
}

function mountView() {
  return mount(ActivityCenterView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true,
        RouterLink: { template: '<a><slot /></a>' },
      },
    },
  })
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((finish, fail) => { resolve = finish; reject = fail })
  return { promise, resolve, reject }
}

const successfulDraw = {
  draw_id: 1, prize_id: 1, prize_name: 'Reward', reward_amount: '10', available_draws: 0,
  created_at: '2026-09-02T00:00:00Z',
}

function availableDraws(wrapper: ReturnType<typeof mountView>): string {
  return wrapper.findAll('.summary-row').find(row => row.text().includes('activityCenter.lottery.available'))!.get('dd').text()
}

enableAutoUnmount(afterEach)

describe('ActivityCenterView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localeState.locale!.value = 'en'
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-09-02T00:00:00Z'))
    gsapControls.autoComplete = true
    gsapPhases.length = 0
    sessionStorage.clear()
    listActivities.mockResolvedValue([activeLottery, closedBenefit])
    listRewards.mockResolvedValue([])
    getActivity.mockResolvedValue(activeLottery)
    refreshUser.mockResolvedValue(undefined)
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })))
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('disables onboarding and clears inherited tour overlays on route entry', () => {
    expect(viewSource).toContain('<AppLayout :enable-onboarding="false">')
    expect(appSource).toContain("const ONBOARDING_DISABLED_PATHS = new Set([HOME_ROUTE_PATH, '/ai-learning', '/activities'])")
  })

  it('reconciles embedded feature flags with the public settings API on startup', () => {
    expect(appSource).toContain('await appStore.fetchPublicSettings(true)')
  })

  it('limits the dark marketing-image filter to the activity image', () => {
    expect(viewSource).toContain(':global(html.dark .activity-page .benefit-image)')
    expect(viewSource).not.toContain(':global(.dark) .benefit-image')
  })

  it.each(['充值转盘抽奖', '累充转盘抽奖'])('localizes the built-in %s title without changing configured prizes', async title => {
    listActivities.mockResolvedValue([
      { ...activeLottery, title },
      { ...closedBenefit, title: '限时福利', enabled: true, availability: 'active', closed_reason: undefined, description: '在活动时间内领取限量余额福利' },
    ])
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('#lottery-title').text()).toBe('activityCenter.lottery.title')
    expect(wrapper.findAll('.activity-switch__copy strong').map(item => item.text())).toEqual([
      'activityCenter.lottery.title', 'activityCenter.benefit.title',
    ])
    expect(wrapper.findAll('.wheel-prize-text').map(item => item.text())).toEqual(['Reward', 'Try again'])

    await wrapper.findAll('.activity-switch')[1].trigger('click')
    expect(wrapper.get('#benefit-title').text()).toBe('activityCenter.benefit.title')
    expect(wrapper.get('.benefit-content').text()).toContain('activityCenter.benefit.defaultDescription')
  })

  it('preserves administrator-authored campaign titles and descriptions', async () => {
    const title = '品牌专属奖励 / Member rewards'
    const description = '管理员自定义说明'
    listActivities.mockResolvedValue([{ ...closedBenefit, title, description, enabled: true, availability: 'active', closed_reason: undefined }])
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('.activity-switch__copy strong').text()).toBe(title)
    expect(wrapper.get('#benefit-title').text()).toBe(title)
    expect(wrapper.get('.benefit-content').text()).toContain(description)
  })

  it('updates reward dates when the page language changes without reloading rewards', async () => {
    const createdAt = '2026-09-02T00:00:00Z'
    listRewards.mockResolvedValue([{
      id: 9, activity_id: activeLottery.id, activity_title: activeLottery.title,
      source_type: 'lottery', amount: '10', created_at: createdAt,
    }])
    const wrapper = mountView()
    await flushPromises()
    const dateOptions: Intl.DateTimeFormatOptions = { dateStyle: 'medium', timeStyle: 'short' }
    expect(wrapper.get('.reward-row time').text()).toBe(new Intl.DateTimeFormat('en', dateOptions).format(new Date(createdAt)))

    localeState.locale!.value = 'zh'
    await flushPromises()

    expect(wrapper.get('.reward-row time').text()).toBe(new Intl.DateTimeFormat('zh', dateOptions).format(new Date(createdAt)))
    expect(listRewards).toHaveBeenCalledTimes(1)
  })

  it('keeps a closed activity focusable and explains why it cannot be opened', async () => {
    const wrapper = mountView()
    await flushPromises()
    const closed = wrapper.findAll('button').find(button => button.text().includes('Benefit'))
    expect(closed?.attributes('aria-disabled')).toBe('true')
    expect(closed?.classes()).toContain('cursor-not-allowed')
    await closed?.trigger('click')
    expect(showWarning).toHaveBeenCalledWith('activityCenter.closedReason.disabled')
  })

  it('renders configured prizes and cumulative recharge progress without exposing probabilities', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.text()).toContain('Reward')
    expect(wrapper.text()).toContain('Try again')
    expect(wrapper.text()).toContain('70.00')
    expect(wrapper.text()).not.toContain('100000')
    expect(wrapper.text()).not.toContain('900000')
    expect(wrapper.find('[role="progressbar"]').attributes('aria-valuenow')).toBe('30')
    expect(wrapper.findAll('.summary-row').find(row => row.text().includes('activityCenter.lottery.totalRewards'))!.get('dd').text()).toBe('$12.34')
  })

  it('hides reward amounts before claim and reveals the actual random reward afterward', async () => {
    const randomBenefit: Activity = {
      ...closedBenefit,
      enabled: true,
      availability: 'active',
      closed_reason: undefined,
      benefit: {
        ...closedBenefit.benefit!,
        reward_amount: '0',
        random_min_amount: '0.01',
        random_max_amount: '8.88',
      },
    }
    listActivities.mockResolvedValue([randomBenefit])
    getActivity.mockResolvedValue(randomBenefit)
    claimBenefit.mockResolvedValue({
      claim_id: 9,
      reward_amount: '3.27',
      balance_after: '103.27',
      remaining_stock: 9,
      created_at: '2026-09-02T00:00:00Z',
    })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-marketing-image"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="benefit-reward-message"]').text()).toContain('activityCenter.benefit.randomReveal')
    expect(wrapper.text()).not.toContain('0.01')
    expect(wrapper.text()).not.toContain('8.88')

    await wrapper.findAll('button').find(button => button.text().includes('activityCenter.benefit.claim'))!.trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-claim-result"]').text()).toContain('+$3.27')
  })

  it('does not disclose a fixed benefit amount before claim', async () => {
    const fixedBenefit: Activity = {
      ...closedBenefit,
      enabled: true,
      availability: 'active',
      closed_reason: undefined,
    }
    listActivities.mockResolvedValue([fixedBenefit])
    getActivity.mockResolvedValue(fixedBenefit)
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-reward-message"]').text()).toContain('activityCenter.benefit.fixedReveal')
    expect(wrapper.text()).not.toContain('5.00')
  })

  it('disables a benefit after today\'s claim and explains the daily reset rule', async () => {
    const claimedBenefit: Activity = {
      ...closedBenefit,
      enabled: true,
      availability: 'active',
      closed_reason: undefined,
      participation: { benefit_claims: 4, benefit_claims_today: 1, remaining_stock: 6 },
    }
    listActivities.mockResolvedValue([claimedBenefit])
    getActivity.mockResolvedValue(claimedBenefit)
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-daily-claim-rule"]').text()).toContain('activityCenter.benefit.dailyRule')
    const claimButton = wrapper.findAll('button').find(button => button.text().includes('activityCenter.benefit.claimedToday'))!
    expect(claimButton.attributes('disabled')).toBeDefined()
  })

  it.each([
    { perUserLimit: 0, dailyLimit: 5, totalVisible: false, dailyVisible: true },
    { perUserLimit: 10, dailyLimit: 5, totalVisible: true, dailyVisible: true },
    { perUserLimit: 0, dailyLimit: 0, totalVisible: false, dailyVisible: false },
  ])('shows only configured draw limits for $perUserLimit total and $dailyLimit daily', async ({ perUserLimit, dailyLimit, totalVisible, dailyVisible }) => {
    const configuredLottery: Activity = {
      ...activeLottery,
      lottery: {
        ...activeLottery.lottery!,
        per_user_draw_limit: perUserLimit,
        daily_draw_limit: dailyLimit,
      },
    }
    listActivities.mockResolvedValue([configuredLottery])
    getActivity.mockResolvedValue(configuredLottery)

    const wrapper = mountView()
    await flushPromises()
    const summaryRows = wrapper.findAll('.summary-row')
    const totalLimitRow = summaryRows.find(row => row.text().includes('activityCenter.lottery.totalDrawLimit'))
    const dailyLimitRow = summaryRows.find(row => row.text().includes('activityCenter.lottery.dailyDrawLimit'))

    expect(Boolean(totalLimitRow)).toBe(totalVisible)
    expect(Boolean(dailyLimitRow)).toBe(dailyVisible)
    if (totalLimitRow) expect(totalLimitRow.text()).toContain(String(perUserLimit))
    if (dailyLimitRow) expect(dailyLimitRow.text()).toContain(String(dailyLimit))
  })

  it.each(Array.from({ length: 11 }, (_, index) => index + 2))('assigns %i wheel segments unique stable tones', async (prizeCount) => {
    const configuredLottery: Activity = {
      ...activeLottery,
      lottery: {
        ...activeLottery.lottery!,
        prizes: Array.from({ length: prizeCount }, (_, index) => ({
          id: index + 1,
          name: `Reward ${index + 1}`,
          amount: String(index + 1),
          probability_ppm: index === prizeCount - 1 ? 1_000_001 - prizeCount : 1,
          sort_order: (index + 1) * 10,
        })),
      },
    }
    listActivities.mockResolvedValue([configuredLottery])
    getActivity.mockResolvedValue(configuredLottery)

    const firstWrapper = mountView()
    await flushPromises()
    const firstBackground = firstWrapper.find('.wheel-disc').attributes('style') || ''
    const firstTones = [...firstBackground.matchAll(/--wheel-tone-(\d+)/g)].map(match => match[1])

    expect(firstTones).toHaveLength(prizeCount)
    expect(new Set(firstTones).size).toBe(prizeCount)

    firstWrapper.unmount()
    const secondWrapper = mountView()
    await flushPromises()
    const secondBackground = secondWrapper.find('.wheel-disc').attributes('style') || ''
    const secondTones = [...secondBackground.matchAll(/--wheel-tone-(\d+)/g)].map(match => match[1])

    expect(secondTones).toEqual(firstTones)
  })

  it('does not send a draw request when no chances remain', async () => {
    const exhaustedLottery: Activity = {
      ...activeLottery,
      participation: { ...activeLottery.participation, available_draws: 0 },
    }
    listActivities.mockResolvedValue([exhaustedLottery])
    const wrapper = mountView()
    await flushPromises()

    const spin = wrapper.get('.wheel-action')
    expect(spin.attributes('disabled')).toBeDefined()
    expect(spin.attributes('aria-busy')).toBe('false')
    expect(spin.text()).toContain('activityCenter.lottery.noChanceShort')
    await spin.trigger('click')
    await flushPromises()

    expect(drawLottery).not.toHaveBeenCalled()
    expect(gsapTimeline).not.toHaveBeenCalled()
    expect(sessionStorage.getItem('modurelay:activity:draw:recharge-lottery:request-id')).toBeNull()
  })

  it('keeps the draw action busy and prevents duplicate requests while a draw is pending', async () => {
    const draw = deferred<typeof successfulDraw>()
    drawLottery.mockReturnValue(draw.promise)
    getActivity.mockResolvedValue({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    const wrapper = mountView()
    await flushPromises()

    const spin = wrapper.get('.wheel-action')
    await spin.trigger('click')
    expect(spin.attributes('disabled')).toBeDefined()
    expect(spin.attributes('aria-busy')).toBe('true')
    expect(availableDraws(wrapper)).toBe('1')
    spin.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(drawLottery).toHaveBeenCalledOnce()
    expect(drawLottery).toHaveBeenCalledWith('recharge-lottery', expect.any(String))
    expect(getActivity).not.toHaveBeenCalled()
    expect(refreshUser).not.toHaveBeenCalled()

    draw.resolve(successfulDraw)
    await flushPromises()

    expect(drawLottery).toHaveBeenCalledOnce()
    expect(spin.attributes('aria-busy')).toBe('false')
    expect(spin.attributes('disabled')).toBeDefined()
    expect(availableDraws(wrapper)).toBe('0')
    expect(sessionStorage.getItem('modurelay:activity:draw:recharge-lottery:request-id')).toBeNull()
  })

  it('stops the lottery lights at the wheel landing while the post-draw refresh is still pending', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: false,
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })))
    gsapControls.autoComplete = false
    const draw = deferred<typeof successfulDraw>()
    const detail = deferred<Activity>()
    drawLottery.mockReturnValue(draw.promise)
    getActivity.mockReturnValue(detail.promise)
    const wrapper = mountView()
    await flushPromises()

    const frame = wrapper.get('.wheel-frame')
    const spin = wrapper.get('.wheel-action')
    expect(frame.classes()).not.toContain('wheel-frame--spinning')
    await spin.trigger('click')
    expect(frame.classes()).toContain('wheel-frame--spinning')

    draw.resolve(successfulDraw)
    await flushPromises()
    expect(frame.classes()).toContain('wheel-frame--spinning')
    expect(getActivity).not.toHaveBeenCalled()

    gsapTimeline.mock.calls[0][0]?.onComplete?.()
    await flushPromises()
    expect(frame.classes()).not.toContain('wheel-frame--spinning')
    expect(spin.attributes('aria-busy')).toBe('true')
    expect(spin.attributes('disabled')).toBeDefined()

    detail.resolve({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    await flushPromises()
    expect(spin.attributes('aria-busy')).toBe('false')
    expect(frame.classes()).not.toContain('wheel-frame--spinning')
  })

  it('keeps the claim action busy and prevents duplicate requests while a claim is pending', async () => {
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    const result = { claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-02T00:00:00Z' }
    const claim = deferred<typeof result>()
    listActivities.mockResolvedValue([benefit])
    claimBenefit.mockReturnValue(claim.promise)
    getActivity.mockResolvedValue({ ...benefit, participation: { ...benefit.participation, benefit_claims_today: 1, remaining_stock: 9 } })
    const wrapper = mountView()
    await flushPromises()

    const claimButton = wrapper.get('.benefit-action')
    await claimButton.trigger('click')
    expect(claimButton.attributes('disabled')).toBeDefined()
    expect(claimButton.attributes('aria-busy')).toBe('true')
    expect(wrapper.find('[data-testid="benefit-claim-result"]').exists()).toBe(false)
    claimButton.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flushPromises()

    expect(claimBenefit).toHaveBeenCalledOnce()
    expect(claimBenefit).toHaveBeenCalledWith('limited-time-benefit', expect.any(String))
    expect(getActivity).not.toHaveBeenCalled()
    expect(refreshUser).not.toHaveBeenCalled()

    claim.resolve(result)
    await flushPromises()

    expect(claimBenefit).toHaveBeenCalledOnce()
    expect(claimButton.attributes('aria-busy')).toBe('false')
    expect(claimButton.attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="benefit-claim-result"]').text()).toContain('+$3.27')
    expect(sessionStorage.getItem('modurelay:activity:claim:limited-time-benefit:request-id')).toBeNull()
  })

  it.each([
    { prizeId: 1, landing: 270 },
    { prizeId: 2, landing: 90 },
  ])('lands immediately on prize $prizeId when reduced motion is enabled', async ({ prizeId, landing }) => {
    drawLottery.mockResolvedValue({ ...successfulDraw, prize_id: prizeId })
    getActivity.mockResolvedValue({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    const wrapper = mountView()
    await flushPromises()
    const wheel = wrapper.get('.wheel-disc').element
    gsapSet.mockClear()

    await wrapper.get('.wheel-action').trigger('click')
    await flushPromises()

    expect(gsapTimeline).not.toHaveBeenCalled()
    const wheelSet = gsapSet.mock.calls.find(([target]) => target === wheel)
    expect(wheelSet).toBeDefined()
    const rotation = Number(wheelSet![1].rotation)
    expect(((rotation % 360) + 360) % 360).toBe(landing)
    const textSet = gsapSet.mock.calls.find(([target]) => target !== wheel)
    expect(Array.from(textSet![0] as NodeListOf<Element>)).toEqual(Array.from(wheel.querySelectorAll('.wheel-prize-text')))
    expect(textSet![1].rotation).toBe(-rotation)
    expect(wrapper.get('.wheel-action').attributes('aria-busy')).toBe('false')
    expect(availableDraws(wrapper)).toBe('0')
    expect(showSuccess).toHaveBeenCalledWith('activityCenter.lottery.won Reward 10.00')
  })

  it('kills an active wheel timeline and releases motion media when unmounted', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: false,
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })))
    gsapControls.autoComplete = false
    drawLottery.mockResolvedValue(successfulDraw)
    getActivity.mockResolvedValue({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.wheel-action').trigger('click')
    await flushPromises()

    expect(gsapTimeline).toHaveBeenCalledOnce()
    expect(gsapMatchMedia).toHaveBeenCalledOnce()
    const timeline = gsapTimeline.mock.results[0].value
    const motionMedia = gsapMatchMedia.mock.results[0].value
    expect(timeline.kill).not.toHaveBeenCalled()
    expect(motionMedia.revert).not.toHaveBeenCalled()
    expect(refreshUser).not.toHaveBeenCalled()

    wrapper.unmount()
    await flushPromises()

    expect(timeline.kill).toHaveBeenCalledOnce()
    expect(motionMedia.revert).toHaveBeenCalledOnce()
    expect(getActivity).toHaveBeenCalledWith('recharge-lottery')
    expect(refreshUser).toHaveBeenCalledOnce()
  })

  it('accelerates, cruises, and decelerates with continuous angular velocity', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: false,
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })))
    drawLottery.mockResolvedValue({
      draw_id: 1,
      prize_id: 1,
      prize_name: 'Reward',
      reward_amount: '10',
      available_draws: 0,
      created_at: '2026-09-02T00:00:00Z',
    })

    const wrapper = mountView()
    await flushPromises()
    const spin = wrapper.findAll('button').find(button => button.text().includes('activityCenter.lottery.spin'))!
    await spin.trigger('click')
    await flushPromises()

    expect(gsapTimeline).toHaveBeenCalledTimes(1)
    expect(gsapPhases).toHaveLength(6)
    const wheelElement = wrapper.find('.wheel-disc').element
    const wheelPhases = gsapPhases.filter(phase => phase.target === wheelElement)
    const textPhases = gsapPhases.filter(phase => phase.target !== wheelElement)
    expect(wheelPhases).toHaveLength(3)
    expect(textPhases).toHaveLength(3)

    const [acceleration, cruise, deceleration] = wheelPhases.map(phase => phase.vars)
    expect(acceleration.ease).toBe('power1.in')
    expect(cruise.ease).toBe('none')
    expect(deceleration.ease).toBe('power1.out')

    textPhases.forEach((textPhase, index) => {
      const wheelPhase = wheelPhases[index]
      expect(textPhase.position).toBe('<')
      expect(textPhase.vars.rotation).toBe(-Number(wheelPhase.vars.rotation))
      expect(textPhase.vars.duration).toBe(wheelPhase.vars.duration)
      expect(textPhase.vars.ease).toBe(wheelPhase.vars.ease)
    })

    const accelerationEnd = Number(acceleration.rotation)
    const cruiseEnd = Number(cruise.rotation)
    const endRotation = Number(deceleration.rotation)
    const peakFromAcceleration = 2 * accelerationEnd / Number(acceleration.duration)
    const peakFromCruise = (cruiseEnd - accelerationEnd) / Number(cruise.duration)
    const peakFromDeceleration = 2 * (endRotation - cruiseEnd) / Number(deceleration.duration)

    expect(peakFromAcceleration).toBeCloseTo(peakFromCruise, 8)
    expect(peakFromDeceleration).toBeCloseTo(peakFromCruise, 8)
    expect(Number(acceleration.duration) + Number(cruise.duration) + Number(deceleration.duration)).toBeCloseTo(4.8, 8)
    expect(((endRotation % 360) + 360) % 360).toBeCloseTo(270, 8)
  })

  it('reuses the same request ID after an ambiguous draw failure', async () => {
    vi.spyOn(globalThis.crypto, 'randomUUID').mockReturnValue('11111111-1111-4111-8111-111111111111')
    drawLottery
      .mockRejectedValueOnce(new Error('network timeout'))
      .mockResolvedValueOnce({
        draw_id: 1,
        prize_id: 2,
        prize_name: 'Try again',
        reward_amount: '0',
        available_draws: 0,
        created_at: '2026-09-02T00:00:00Z',
      })

    const wrapper = mountView()
    await flushPromises()
    const spin = () => wrapper.findAll('button').find(button => button.text().includes('activityCenter.lottery.spin'))!
    await spin().trigger('click')
    await flushPromises()
    await spin().trigger('click')
    await flushPromises()

    expect(drawLottery).toHaveBeenCalledTimes(2)
    expect(drawLottery.mock.calls[0][1]).toBe('11111111-1111-4111-8111-111111111111')
    expect(drawLottery.mock.calls[1][1]).toBe(drawLottery.mock.calls[0][1])
    expect(sessionStorage.getItem('modurelay:activity:draw:recharge-lottery:request-id')).toBeNull()
    expect(showError).toHaveBeenCalledWith('network timeout')
  })

  it('applies the authoritative remaining draws before refresh without inventing replay-sensitive counters', async () => {
    const detail = deferred<Activity>()
    getActivity.mockReturnValue(detail.promise)
    drawLottery.mockResolvedValue(successfulDraw)
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('.wheel-action').trigger('click')
    await flushPromises()

    expect(availableDraws(wrapper)).toBe('0')
    expect(wrapper.findAll('.summary-row').find(row => row.text().includes('activityCenter.lottery.totalDraws'))!.get('dd').text()).toContain('0')
    detail.resolve({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    await flushPromises()
  })

  it.each(['balance', 'details'] as const)('keeps a completed draw when the %s refresh fails and still attempts the other refresh', async failing => {
    drawLottery.mockResolvedValue(successfulDraw)
    if (failing === 'balance') {
      refreshUser.mockRejectedValue(new Error('Balance read failed'))
      getActivity.mockResolvedValue({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    } else getActivity.mockRejectedValue(new Error('Activity read failed'))
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('.wheel-action').trigger('click')
    await flushPromises()

    expect(availableDraws(wrapper)).toBe('0')
    expect(refreshUser).toHaveBeenCalledOnce()
    expect(getActivity).toHaveBeenCalledWith('recharge-lottery')
    expect(listRewards).toHaveBeenCalledTimes(2)
    expect(showSuccess).toHaveBeenCalledWith('activityCenter.lottery.won Reward 10.00')
    expect(showWarning).toHaveBeenCalledWith('activityCenter.lottery.refreshFailed')
    expect(showError).not.toHaveBeenCalled()
    expect(wrapper.get('.wheel-action').attributes('disabled')).toBeDefined()
  })

  it('refreshes the captured draw activity after switching tabs while its response is pending', async () => {
    const draw = deferred<typeof successfulDraw>()
    const secondLottery: Activity = { ...activeLottery, id: 3, slug: 'other-lottery', title: 'Other lottery', participation: { available_draws: 7 } }
    listActivities.mockResolvedValue([activeLottery, secondLottery])
    drawLottery.mockReturnValue(draw.promise)
    getActivity.mockResolvedValue({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.wheel-action').trigger('click')
    await wrapper.findAll('.activity-switch')[1].trigger('click')
    draw.resolve(successfulDraw)
    await flushPromises()

    expect(getActivity).toHaveBeenCalledWith('recharge-lottery')
    expect(availableDraws(wrapper)).toBe('7')
    expect(gsapTimeline).not.toHaveBeenCalled()
    await wrapper.findAll('.activity-switch')[0].trigger('click')
    expect(availableDraws(wrapper)).toBe('0')
  })

  it('prevents an older activity list from restoring a draw consumed after that list started', async () => {
    const draw = deferred<typeof successfulDraw>()
    const list = deferred<Activity[]>()
    const detail = deferred<Activity>()
    drawLottery.mockReturnValue(draw.promise)
    getActivity.mockReturnValue(detail.promise)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.wheel-action').trigger('click')
    listActivities.mockReturnValueOnce(list.promise)
    await wrapper.get('.refresh-button').trigger('click')
    draw.resolve(successfulDraw)
    await flushPromises()
    list.resolve([activeLottery, closedBenefit])
    await flushPromises()

    expect(availableDraws(wrapper)).toBe('0')
    detail.resolve({ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } })
    await flushPromises()
  })

  it('prevents an older detail response from replacing a newer activity list', async () => {
    const detail = deferred<Activity>()
    getActivity.mockReturnValue(detail.promise)
    drawLottery.mockResolvedValue(successfulDraw)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.wheel-action').trigger('click')
    await flushPromises()
    listActivities.mockResolvedValue([{ ...activeLottery, participation: { ...activeLottery.participation, available_draws: 0 } }, closedBenefit])
    await wrapper.get('.refresh-button').trigger('click')
    await flushPromises()
    detail.resolve(activeLottery)
    await flushPromises()

    expect(availableDraws(wrapper)).toBe('0')
  })

  it.each(['balance', 'details'] as const)('preserves a claimed reward when the %s refresh fails without reporting a failed claim', async failing => {
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    listActivities.mockResolvedValue([benefit])
    claimBenefit.mockResolvedValue({ claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-02T00:00:00Z' })
    if (failing === 'balance') {
      refreshUser.mockRejectedValue(new Error('Balance read failed'))
      getActivity.mockResolvedValue({ ...benefit, participation: { ...benefit.participation, benefit_claims_today: 1, remaining_stock: 9 } })
    } else getActivity.mockRejectedValue(new Error('Activity read failed'))
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.benefit-action').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="benefit-claim-result"]').text()).toContain('+$3.27')
    expect(refreshUser).toHaveBeenCalledOnce()
    expect(getActivity).toHaveBeenCalledWith('limited-time-benefit')
    expect(listRewards).toHaveBeenCalledTimes(2)
    expect(showSuccess).toHaveBeenCalledWith('activityCenter.benefit.success 3.27 103.27')
    expect(showWarning).toHaveBeenCalledWith('activityCenter.benefit.refreshFailed')
    expect(showError).not.toHaveBeenCalled()
    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeDefined()
    await wrapper.get('.benefit-action').trigger('click')
    await flushPromises()
    expect(claimBenefit).toHaveBeenCalledOnce()
  })

  it('applies the returned benefit stock before its detail refresh completes', async () => {
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    const detail = deferred<Activity>()
    listActivities.mockResolvedValue([benefit])
    getActivity.mockReturnValue(detail.promise)
    claimBenefit.mockResolvedValue({ claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-02T00:00:00Z' })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('.benefit-action').trigger('click')
    await flushPromises()

    expect(wrapper.get('.benefit-facts').text()).toContain('activityCenter.benefit.remaining 9')
    expect(wrapper.get('.benefit-action').text()).toContain('activityCenter.benefit.claiming')
    detail.reject(new Error('Activity read failed'))
    await flushPromises()
    expect(wrapper.get('.benefit-action').text()).toContain('activityCenter.benefit.claimedToday')
    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeDefined()
  })

  it('recognizes a same-China-day claim even when its UTC date differs', async () => {
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    listActivities.mockResolvedValue([benefit])
    getActivity.mockRejectedValue(new Error('Activity read failed'))
    claimBenefit.mockResolvedValue({ claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-01T17:00:00Z' })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('.benefit-action').trigger('click')
    await flushPromises()

    expect(wrapper.get('.benefit-action').text()).toContain('activityCenter.benefit.claimedToday')
    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeDefined()
  })

  it('does not count an idempotent historical claim as today after China midnight', async () => {
    vi.setSystemTime(new Date('2026-09-01T16:00:01Z'))
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    listActivities.mockResolvedValue([benefit])
    getActivity.mockRejectedValue(new Error('Activity read failed'))
    claimBenefit.mockResolvedValue({ claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-01T15:59:59Z' })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('.benefit-action').trigger('click')
    await flushPromises()

    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('.benefit-action').text()).toContain('activityCenter.benefit.claim')
    expect(wrapper.get('.benefit-facts').text()).toContain('activityCenter.benefit.remaining 9')
    expect(wrapper.get('[data-testid="benefit-claim-result"]').text()).toContain('+$3.27')
  })

  it('applies a pending claim only to its captured benefit after switching activities', async () => {
    const benefit: Activity = { ...closedBenefit, enabled: true, availability: 'active', closed_reason: undefined }
    const otherBenefit: Activity = { ...benefit, id: 3, slug: 'other-benefit', title: 'Other benefit', participation: { benefit_claims_today: 0, remaining_stock: 7 } }
    const claim = deferred<{ claim_id: number; reward_amount: string; balance_after: string; remaining_stock: number; created_at: string }>()
    listActivities.mockResolvedValue([benefit, otherBenefit])
    getActivity.mockRejectedValue(new Error('Activity read failed'))
    claimBenefit.mockReturnValue(claim.promise)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.benefit-action').trigger('click')
    await wrapper.findAll('.activity-switch')[1].trigger('click')
    claim.resolve({ claim_id: 5, reward_amount: '3.27', balance_after: '103.27', remaining_stock: 9, created_at: '2026-09-02T00:00:00Z' })
    await flushPromises()

    expect(getActivity).toHaveBeenCalledWith('limited-time-benefit')
    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('.benefit-facts').text()).toContain('activityCenter.benefit.remaining 7')
    expect(wrapper.find('[data-testid="benefit-claim-result"]').exists()).toBe(false)
    await wrapper.findAll('.activity-switch')[0].trigger('click')
    expect(wrapper.get('.benefit-action').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.benefit-facts').text()).toContain('activityCenter.benefit.remaining 9')
  })
})
