import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put, patch } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  patch: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { get, post, put, patch },
}))

import activityAPI from '@/api/activity'
import activityAdminAPI from '@/api/admin/activity'

describe('activity APIs', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    get.mockResolvedValue({ data: [] })
    post.mockResolvedValue({ data: {} })
    put.mockResolvedValue({ data: {} })
    patch.mockResolvedValue({ data: {} })
  })

  it('uses encoded user routes and sends request IDs in action bodies', async () => {
    await activityAPI.listActivities()
    await activityAPI.listRewards()
    await activityAPI.getActivity('limited benefit')
    await activityAPI.drawLottery('recharge lottery', 'request-12345678')
    await activityAPI.claimBenefit('limited benefit', 'request-87654321')

    expect(get).toHaveBeenNthCalledWith(1, '/activities')
    expect(get).toHaveBeenNthCalledWith(2, '/activities/rewards')
    expect(get).toHaveBeenNthCalledWith(3, '/activities/limited%20benefit')
    expect(post).toHaveBeenNthCalledWith(1, '/activities/recharge%20lottery/draw', { request_id: 'request-12345678' })
    expect(post).toHaveBeenNthCalledWith(2, '/activities/limited%20benefit/claim', { request_id: 'request-87654321' })
  })

  it('preserves admin configuration payloads', async () => {
    const lottery = {
      currency: 'USD' as const,
      recharge_threshold: '100',
      draws_per_threshold: 1,
      max_chances_per_order: 10,
      per_user_draw_limit: 0,
      daily_draw_limit: 5,
      daily_limit_timezone: 'Asia/Shanghai',
      starts_at: null,
      ends_at: null,
      prizes: [
        { name: 'Reward', amount: '10', probability_ppm: 100_000, sort_order: 10 },
        { name: 'Try again', amount: '0', probability_ppm: 900_000, sort_order: 20 },
      ],
    }
    await activityAdminAPI.updateCenterSettings(true)
    await activityAdminAPI.updateActivity('recharge lottery', { enabled: true })
    await activityAdminAPI.publishLotteryConfig('recharge lottery', lottery)
    const benefit = {
      currency: 'USD' as const,
      reward_amount: '0',
      random_min_amount: '0.25',
      random_max_amount: '3.75',
      total_stock: 100,
      per_user_limit: 1,
      starts_at: null,
      ends_at: null,
    }
    await activityAdminAPI.publishBenefitConfig('limited benefit', benefit)

    expect(put).toHaveBeenCalledWith('/admin/activities/settings', { enabled: true })
    expect(patch).toHaveBeenCalledWith('/admin/activities/recharge%20lottery', { enabled: true })
    expect(post).toHaveBeenCalledWith('/admin/activities/recharge%20lottery/lottery-config', lottery)
    expect(post).toHaveBeenCalledWith('/admin/activities/limited%20benefit/benefit-config', benefit)
  })

  it('uses admin record endpoints with server pagination and filter parameters', async () => {
    const params = { kind: 'lottery' as const, page: 2, page_size: 20, search: 'user@example.com', min_amount: '1.25', recharge_source: 'both' as const, user_status: 'active' as const, reward_result: 'won' as const, min_total_recharged: '0.12345678', max_total_recharged: '1000', sort_by: 'balance_before' as const, sort_order: 'asc' as const }
    get.mockResolvedValueOnce({ data: { items: [], total: 25, page: 2, page_size: 20 } })
    expect(await activityAdminAPI.listRecords(params)).toEqual({ items: [], total: 25, page: 2, page_size: 20 })
    await activityAdminAPI.getRecord('benefit', 8)
    expect(get).toHaveBeenNthCalledWith(1, '/admin/activities/records', { params })
    expect(get).toHaveBeenNthCalledWith(2, '/admin/activities/records/benefit/8')
  })

  it('reads paginated per-source credited transactions without returning a redemption code', async () => {
    const params = { source: 'redeem' as const, page: 3, page_size: 20 }
    const result = { items: [{ id: 12, source: 'redeem', amount: '0.12345678', credited_at: null, payment_type: '', order_no: '' }], total: 42, page: 3, page_size: 20 }
    get.mockResolvedValueOnce({ data: result })
    expect(await activityAdminAPI.getRecordRecharges('lottery', 41, params)).toEqual(result)
    expect(get).toHaveBeenCalledWith('/admin/activities/records/lottery/41/recharges', { params })
  })
})
