import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import BalanceHoldsDialog from '../BalanceHoldsDialog.vue'

const users = vi.hoisted(() => ({ holdAlerts: vi.fn(), holdDetails: vi.fn(), approveHold: vi.fn(),
  scanHoldBatch: vi.fn(), prepareHoldBatch: vi.fn(), listHoldBatches: vi.fn(), listLateHoldCharges: vi.fn(), getHoldBatch: vi.fn(), applyHoldBatch: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users } }))
vi.mock('@/utils/format', () => ({ formatDateTime: (s: string) => s }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/auth/TotpStepUpDialog.vue', () => ({ default: { template: '<div />' } }))

enableAutoUnmount(afterEach)
const sample = {
  review_snapshot: 'f'.repeat(64), reservation_id: 'sample-hold', gateway_request_id: 'sample-gw', amount_usd: '0.49764408',
  error_id: 12, status: 502, path: '/v1/messages', disposition: 'upstream_review', reviewable: true,
  attempts: [{ account_id: '37', request_id: 'first', status: '503' }, { account_id: '42', request_id: 'last', status: '503' }]
}
const details = { mode: 'postgres', items: [sample], more: false }
beforeEach(() => {
  vi.resetAllMocks()
  users.holdAlerts.mockResolvedValue({ items: [{ user_id: 138, count: 1, amount: '0.49764408', available: '-0.00001207' }], more: false })
  users.holdDetails.mockResolvedValue(details)
})
async function open(props: { userId?: number; readOnly?: boolean } = {}) {
  const wrapper = mount(BalanceHoldsDialog, {
    props,
    global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } }
  })
  await flushPromises()
  return wrapper
}

describe('balance hold review', () => {
  it('drills into an aged wallet, requires evidence and only releases the selected hold', async () => {
    const wrapper = await open()
    expect(wrapper.text()).toContain('-$0.00001207')
    await wrapper.get('li button').trigger('click')
    await flushPromises()
    expect(users.holdDetails).toHaveBeenCalledWith(138, 1, true)
    expect(wrapper.text()).toContain('first')
    expect(wrapper.text()).toContain('last')
    await wrapper.get('li button').trigger('click')
    await wrapper.get('form').trigger('submit')
    expect(users.approveHold).not.toHaveBeenCalled()
    await wrapper.get('input[type=checkbox]').setValue(true)
    await wrapper.get('input.input').setValue('case-123')
    users.approveHold.mockResolvedValueOnce({ released: true, reservation_id: 'sample-hold' })
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [] })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(users.approveHold).toHaveBeenCalledTimes(1)
    expect(users.approveHold).toHaveBeenCalledWith(138, 'sample-hold', {
      gateway_request_id: 'sample-gw', error_id: 12, amount_usd: '0.49764408',
      snapshot: 'f'.repeat(64), reference: 'case-123', confirm_drained: true, kind: 'provider_confirmed_unbilled'
    })
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect(wrapper.text()).toContain('admin.users.holds.released')
    expect(wrapper.text()).not.toContain('sample-hold')
  })

  it('shows only real patrol data and never permits an approval without a snapshot', async () => {
    users.holdAlerts.mockResolvedValueOnce({ items: [], more: false, patrol: {
      aged: 150, aged_usd: '5.49750833', sampled_at: 1000, missing_proof: 149, missing_usd: '5.00000001', blocked_users: 1, pending: 1, repeated: 1
    } })
    const wrapper = await open()
    expect(wrapper.text()).toContain('$5.49750833')
    expect(wrapper.text()).toContain('$5.00000001')
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [{ ...sample, review_snapshot: undefined,
      provider_check: 'provider_partial', attempts: [{ provider_ref: 'statement-42', provider_status: 'unbilled' }] }] })
    await wrapper.setProps({ userId: 138 })
    await flushPromises()
    expect(wrapper.text()).toContain('statement-42')
    expect(wrapper.text()).toContain('admin.users.holds.provider_partial')
    expect(wrapper.find('li button').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('admin.users.holds.patrol')
  })

  it('surfaces early pressure before two hours and keeps isolated evidence read-only', async () => {
    users.holdAlerts.mockResolvedValueOnce({ items: [], more: false, batches_enabled: true, patrol: {
      aged: 0, aged_usd: '0', sampled_at: 1000, missing_proof: 0, missing_usd: '0', blocked_users: 0, pending: 0, repeated: 0,
      conflicts: 1, conflict_usd: '0.49764408', critical_users: 1, elevated_users: 2, attention_users: [138]
    } })
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [{ ...sample, disposition: 'recovery_conflict', conflict_reason: 'provider_billed' }] })
    const wrapper = await open()
    expect(wrapper.text()).toContain('admin.users.holds.criticalPressure 1')
    expect(wrapper.text()).toContain('admin.users.holds.elevatedPressure 2')
    expect(wrapper.text()).toContain('$0.49764408')
    await wrapper.get('[role=status] button').trigger('click')
    await flushPromises()
    expect(users.holdDetails).toHaveBeenCalledWith(138, 1, true)
    expect(wrapper.text()).toContain('admin.users.holds.recovery_conflict')
    expect(wrapper.text()).toContain('admin.users.holds.provider_billed')
    expect(wrapper.find('li button').exists()).toBe(false)
  })

  it.each(['redis', 'readOnly', 'deferred'])('does not offer an unsafe release for %s', async (mode) => {
    users.holdDetails.mockResolvedValueOnce({ ...details, mode: mode === 'redis' ? 'redis' : 'postgres', items: [{ ...sample, reviewable: mode !== 'deferred' }] })
    const wrapper = await open({ userId: 138, readOnly: mode === 'readOnly' })
    expect(wrapper.text()).toContain('sample-hold')
    expect(wrapper.find('li button').exists()).toBe(false)
  })

  it('ignores stale results after switching the selected user', async () => {
    let resolve!: (value: typeof details) => void
    users.holdDetails.mockReturnValueOnce(new Promise((r) => { resolve = r }))
    const wrapper = await open({ userId: 138 })
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [] })
    await wrapper.setProps({ userId: 200 })
    await flushPromises()
    resolve(details)
    await flushPromises()
    expect(wrapper.text()).not.toContain('sample-hold')
  })
})

const row = { ...sample, user_id: 138, snapshot: 'snapshot-1', api_key_id: 724, reserved_total: '5.49750833', available: '-0.00001207' }
const second = { ...row, reservation_id: 'second', snapshot: 'snapshot-2', amount_usd: '0.00000001' }
const preview = {
  id: 'batch-1', digest: 'saved-digest', count: 2, users: 1, amount_usd: '0.49764409',
  prepared_by: 7, can_apply: false, expires_at: '2026-12-25T12:00:00Z', items: [
    { ...row, reference: 'case-1' }, { ...second, reference: 'case-2' }
  ]
}
const next = { after_user_id: 138, after_reservation_id: 'second', before: '2026-12-24T20:00:00Z' }
async function openBatch(writable = true) {
  users.holdAlerts.mockResolvedValue({ items: [], more: false, batches_enabled: writable })
  users.scanHoldBatch.mockResolvedValue({ id: 'batch-1', next, items: [row, second, { ...row, reservation_id: 'blocked', disposition: 'billing_evidence', reviewable: false }] })
  users.listHoldBatches.mockResolvedValue({ items: [preview], more: false })
  const wrapper = await open()
  await wrapper.get('[data-testid="open-hold-batches"]').trigger('click')
  await flushPromises()
  return wrapper
}

describe('historical batch review', () => {
  it('shows late charges without active holds and never offers a debit or a second release', async () => {
    users.holdAlerts.mockResolvedValueOnce({ items: [], more: false, batches_enabled: true, patrol: {
      aged: 0, aged_usd: '0', sampled_at: 1000, missing_proof: 0, missing_usd: '0', blocked_users: 0, pending: 0, repeated: 0, late_charges_24h: 1
    } })
    users.listLateHoldCharges.mockResolvedValueOnce({ more: false, items: [{
      user_id: 138, reservation_id: 'archived-hold', released_hold_usd: '0.12456789', source: 'automatic',
      billed_attempts: [{ account_id: '45', upstream_request_id: 'try-one', evidence_ref: 'invoice-42' }]
    }] })
    const wrapper = await open()
    await wrapper.get('[data-testid="open-late-charges"]').trigger('click')
    await flushPromises()
    expect(users.scanHoldBatch).not.toHaveBeenCalled()
    expect(users.listLateHoldCharges).toHaveBeenCalledWith(1)
    expect(wrapper.text()).toContain('archived-hold')
    expect(wrapper.text()).toContain('invoice-42')
    expect(wrapper.text()).toContain('admin.users.holds.formerHold · $0.12456789')
    expect(wrapper.find('li button, input, form').exists()).toBe(false)
  })

  it('allows read-only history access to an empty late report', async () => {
    const wrapper = await openBatch(false)
    users.listLateHoldCharges.mockResolvedValueOnce({ more: false, items: [] })
    await wrapper.get('[data-testid="hold-late"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.users.holds.lateEmpty')
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
  })

  it('keeps the global entry out of individual wallets and restricted views', async () => {
    expect((await open({ userId: 138 })).find('[data-testid="open-hold-batches"]').exists()).toBe(false)
    users.holdAlerts.mockResolvedValue({ items: [], more: false, batches_enabled: true })
    expect((await open({ readOnly: true })).find('[data-testid="open-hold-batches"]').exists()).toBe(false)
    expect(users.scanHoldBatch).not.toHaveBeenCalled()
  })

  it('keeps the batch entry and receipts available with no aged holds, even without a write flag', async () => {
    users.holdAlerts.mockResolvedValue({ items: [], more: false })
    users.scanHoldBatch.mockResolvedValue({ id: 'empty', items: [] })
    users.listHoldBatches.mockResolvedValue({ items: [preview], more: false })
    users.getHoldBatch.mockResolvedValue({ ...preview, applied_by: 8, applied_at: '2026-12-25T11:45:00Z' })
    const wrapper = await open()
    expect(wrapper.text()).toContain('admin.users.holds.empty')
    await wrapper.get('[data-testid="open-hold-batches"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.users.holds.empty')
    expect(wrapper.text()).not.toContain('admin.users.holds.batchSelected')
    await wrapper.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-open"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.users.holds.batchApplied')
    expect(wrapper.text()).toContain('case-1')
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
  })

  it('allows read-only scanning and paging, never exposing evidence inputs or release controls', async () => {
    const wrapper = await openBatch(false)
    expect(wrapper.text()).toContain('admin.users.holds.batchViewOnly')
    expect(wrapper.text()).toContain('admin.users.holds.billing_evidence')
    expect(wrapper.text()).toContain('first')
    expect(wrapper.text()).not.toContain('admin.users.holds.batchHint')
    expect(wrapper.find('[data-testid="hold-reference"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="hold-prepare"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="hold-verified"]').exists()).toBe(false)
    await wrapper.get('[data-testid="hold-next"]').trigger('click')
    await flushPromises()
    expect(users.scanHoldBatch).toHaveBeenLastCalledWith(next)
    // A different instance returning a writable preview must not escalate this view.
    users.getHoldBatch.mockResolvedValue({ ...preview, can_apply: true })
    await wrapper.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-open"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('case-1')
    expect(wrapper.find('[data-testid="hold-drained"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
    expect(users.prepareHoldBatch).not.toHaveBeenCalled()
    expect(users.applyHoldBatch).not.toHaveBeenCalled()
  })

  it('shows blockers, keeps exact amounts and requires unique references to prepare, never apply', async () => {
    const wrapper = await openBatch()
    expect(wrapper.text()).toContain('admin.users.holds.billing_evidence')
    expect(wrapper.text()).toContain('first')
    expect(wrapper.text()).toContain('last')
    const refs = wrapper.findAll('[data-testid="hold-reference"]')
    expect(refs).toHaveLength(2)
    const prepare = wrapper.get('[data-testid="hold-prepare"]')
    await refs[0].setValue('case-1')
    await refs[1].setValue('case-1')
    await wrapper.get('[data-testid="hold-verified"]').setValue(true)
    expect(prepare.attributes('disabled')).toBeDefined()
    await refs[1].setValue('case-2')
    expect(prepare.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="hold-verified"]').setValue(true)
    expect(wrapper.text()).toContain('$0.49764409')
    users.prepareHoldBatch.mockResolvedValueOnce(preview)
    await prepare.trigger('click')
    await flushPromises()
    expect(users.prepareHoldBatch).toHaveBeenCalledWith({ id: 'batch-1', verified: true, items: [
      { user_id: 138, reservation_id: 'sample-hold', snapshot: 'snapshot-1', reference: 'case-1' },
      { user_id: 138, reservation_id: 'second', snapshot: 'snapshot-2', reference: 'case-2' }
    ] })
    expect(wrapper.text()).toContain('case-1')
    expect(wrapper.text()).toContain('-$0.00001207 → $0.49763202')
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
    expect(users.applyHoldBatch).not.toHaveBeenCalled()
  })

  it('paginates by cursor, submits only the saved digest and shows an applied receipt', async () => {
    const wrapper = await openBatch()
    await wrapper.get('[data-testid="hold-next"]').trigger('click')
    await flushPromises()
    expect(users.scanHoldBatch).toHaveBeenLastCalledWith(next)
    users.getHoldBatch.mockResolvedValueOnce({ ...preview, can_apply: true })
    await wrapper.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-open"]').trigger('click')
    await flushPromises()
    expect(users.getHoldBatch).toHaveBeenCalledWith('batch-1')
    const apply = wrapper.get('[data-testid="hold-apply"]')
    await wrapper.get('[data-testid="hold-verified"]').setValue(true)
    expect(apply.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="hold-drained"]').setValue(true)
    users.applyHoldBatch.mockResolvedValue({ ...preview, applied_by: 8, applied_at: '2026-12-25T11:45:00Z' })
    await apply.trigger('click')
    await flushPromises()
    expect(users.applyHoldBatch).toHaveBeenCalledWith('batch-1', { digest: 'saved-digest', verified: true, confirm_drained: true })
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect(wrapper.text()).toContain('admin.users.holds.batchApplied')
  })

  it('requires a fresh read after an ambiguous release result', async () => {
    const wrapper = await openBatch()
    users.getHoldBatch.mockResolvedValue({ ...preview, can_apply: true })
    await wrapper.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-open"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-verified"]').setValue(true)
    await wrapper.get('[data-testid="hold-drained"]').setValue(true)
    users.applyHoldBatch.mockRejectedValue(new Error('timeout'))
    await wrapper.get('[data-testid="hold-apply"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('admin.users.holds.batchFailed')
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toBeUndefined()
    expect(users.applyHoldBatch).toHaveBeenCalledTimes(1)
  })
})
