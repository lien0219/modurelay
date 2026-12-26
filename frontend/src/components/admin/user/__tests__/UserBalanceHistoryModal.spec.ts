import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import type { AdminUser } from '@/types'
import UserBalanceHistoryModal from '../UserBalanceHistoryModal.vue'

const mocks = vi.hoisted(() => ({ getUserBalanceHistory: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: mocks } }))
vi.mock('@/utils/format', () => ({ formatDateTime: () => 'date' }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks(); vi.spyOn(console, 'error').mockImplementation(() => {}) })
afterEach(() => vi.restoreAllMocks())
function result(id: number) {
  return { items: [{ id, type: 'admin_balance', value: id, notes: `History ${id}` }], total: 1, total_recharged: id }
}
function deferred() {
  let resolve!: (value: ReturnType<typeof result>) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<ReturnType<typeof result>>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}
async function openDialog() {
  const wrapper = mount(UserBalanceHistoryModal, {
    props: { show: false, user: { id: 1, email: 'one@example.com', balance: 1 } as AdminUser },
    global: { stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /></div>' }, Icon: true, Select: true } }
  })
  await wrapper.setProps({ show: true })
  return wrapper
}

describe('UserBalanceHistoryModal request ordering', () => {
  it('shows all three numbers even for an empty Redis snapshot', async () => {
    mocks.getUserBalanceHistory.mockResolvedValueOnce({
      ...result(10),
      reservation_summary: { mode: 'redis', balance: '1.00000000', reserved: '0.00000000', available: '1.00000000', count: 0, older_than_2h: 0 }
    })
    const wrapper = await openDialog()
    await flushPromises()
    expect(wrapper.findAll('dl dd').map((el) => el.text())).toEqual(['$1.00000000', '$0.00000000', '$1.00000000'])
    expect(wrapper.text()).not.toContain('admin.users.holds.redis')
    expect(wrapper.text()).toContain('admin.users.holds.details')
  })

  it('keeps the three labels but never assumes zero for an unavailable snapshot', async () => {
    mocks.getUserBalanceHistory.mockResolvedValueOnce({ ...result(10), reservation_summary: null })
    const wrapper = await openDialog()
    await flushPromises()
    expect(wrapper.findAll('dl dd').map((el) => el.text())).toEqual(['$1.00', '—', '—'])
  })

  it('shows the exact wallet snapshot, then clears it when switching users', async () => {
    mocks.getUserBalanceHistory.mockResolvedValueOnce({
      ...result(10),
      reservation_summary: {
        balance: '5.49749626', reserved: '5.49750833', available: '-0.00001207',
        count: 150, older_than_2h: 150
      }
    }).mockResolvedValueOnce(result(20))
    const wrapper = await openDialog()
    await flushPromises()
    expect(wrapper.text()).toContain('$5.49749626')
    expect(wrapper.text()).toContain('$5.49750833')
    expect(wrapper.text()).toContain('-$0.00001207')
    expect(wrapper.text()).toContain('150')
    await wrapper.setProps({ user: { id: 2, email: 'two@example.com', balance: 2 } as AdminUser })
    await flushPromises()
    expect(wrapper.text()).not.toContain('5.49750833')
    expect(wrapper.text()).toContain('$2.00')
  })

  it('does not show zero available when the snapshot lookup failed', async () => {
    mocks.getUserBalanceHistory.mockResolvedValueOnce({ ...result(10), reservation_summary: null })
    const wrapper = await openDialog()
    await flushPromises()
    expect(wrapper.text()).toContain('admin.users.reservationUnavailable')
    expect(wrapper.text()).toContain('History 10')
  })

  it('keeps the new user history when an old response finishes later', async () => {
    const old = deferred()
    mocks.getUserBalanceHistory.mockReturnValueOnce(old.promise).mockResolvedValueOnce(result(20))
    const wrapper = await openDialog()
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true, user: { id: 2, email: 'two@example.com', balance: 2 } as AdminUser })
    await flushPromises()
    old.resolve(result(10))
    await flushPromises()
    expect(wrapper.text()).toContain('History 20')
    expect(wrapper.text()).not.toContain('History 10')
    expect(wrapper.text()).toContain('$20.00')
  })

  it('does not end the current filter loading state when an old request finishes', async () => {
    const old = deferred()
    const current = deferred()
    mocks.getUserBalanceHistory.mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise)
    const wrapper = await openDialog()
    wrapper.findComponent({ name: 'Select' }).vm.$emit('change', 'balance')
    await flushPromises()
    old.resolve(result(10))
    await flushPromises()
    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('History 10')
    current.resolve(result(20))
    await flushPromises()
    expect(wrapper.find('svg.animate-spin').exists()).toBe(false)
    expect(wrapper.text()).toContain('History 20')
  })

  it.each(['close', 'unmount'])('ignores failures after %s', async (action) => {
    const pending = deferred()
    mocks.getUserBalanceHistory.mockReturnValueOnce(pending.promise)
    const wrapper = await openDialog()
    if (action === 'close') await wrapper.setProps({ show: false })
    else wrapper.unmount()
    pending.reject(new Error('Stale error'))
    await flushPromises()
    expect(console.error).not.toHaveBeenCalled()
  })

  it('still reports current failures and ends loading', async () => {
    const error = new Error('Current error')
    mocks.getUserBalanceHistory.mockRejectedValueOnce(error)
    const wrapper = await openDialog()
    await flushPromises()
    expect(console.error).toHaveBeenCalledWith('Failed to load balance history:', error)
    expect(wrapper.find('svg.animate-spin').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.users.failedToLoadBalanceHistory')
    mocks.getUserBalanceHistory.mockResolvedValueOnce(result(30))
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('History 30')
  })

  it('loads initially open read-only history with minimal account fields', async () => {
    mocks.getUserBalanceHistory.mockResolvedValueOnce(result(30))
    const wrapper = mount(UserBalanceHistoryModal, {
      props: { show: true, user: { id: 9, email: 'review@example.com', username: 'Review', balance: 30 }, hideActions: true, zIndex: 60 },
      global: { stubs: { BaseDialog: { name: 'BaseDialog', props: ['show', 'zIndex'], template: '<div v-if="show"><slot /></div>' }, Icon: true, Select: true } }
    })
    await flushPromises()
    expect(mocks.getUserBalanceHistory).toHaveBeenCalledWith(9, 1, 15, undefined)
    expect(wrapper.text()).toContain('History 30')
    expect(wrapper.text()).not.toContain('admin.users.createdAt')
    expect(wrapper.text()).not.toContain('admin.users.deposit')
    expect(wrapper.findComponent({ name: 'BaseDialog' }).props('zIndex')).toBe(60)
  })
})

it('splits recent and aged primary holds without subtracting either twice', async () => {
  mocks.getUserBalanceHistory.mockResolvedValueOnce({ ...result(1), reservation_summary: {
    mode: 'postgres', balance: '3.00000000', reserved: '1.02000001', recent_usd: '0.02000001', aged_usd: '1.00000000',
    count: 3, older_than_2h: 2, available: '1.97999999'
  } })
  const w = await openDialog()
  await flushPromises()
  expect(w.findAll('dl dd').map(el => el.text())).toEqual(['$3.00000000', '$0.02000001', '$1.00000000', '$1.97999999'])
  expect(w.text()).toContain('admin.users.agedBalance (2)')
})
