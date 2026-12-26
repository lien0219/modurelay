import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import BalanceHoldsDialog from '../BalanceHoldsDialog.vue'

const users = vi.hoisted(() => ({ holdAlerts: vi.fn(), holdDetails: vi.fn(), approveHold: vi.fn(),
  waiveBalanceHolds: vi.fn(), listHoldWaivers: vi.fn(),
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

// The console Select renders its listbox outside the dialog via Teleport.
async function choose(w: Awaited<ReturnType<typeof open>>, field: string, text: string) {
  const trigger = w.get(`[data-testid="${field}"] .select-trigger`)
  await trigger.trigger('click')
  await flushPromises()
  const list = document.activeElement?.closest('[role="listbox"]')
  expect(list?.id).toBe(trigger.attributes('aria-controls'))
  const options = Array.from(list?.querySelectorAll<HTMLElement>('[role="option"]') ?? [])
  const option = options.find(el => el.textContent?.trim() === text)
  if (!option) throw new Error(`Missing ${field} option: ${text}`)
  option.click()
  await flushPromises()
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

  it('keeps exact values visible and groups a long retry chain under a native disclosure', async () => {
    const attempts = Array.from({ length: 11 }, (_, i) => ({
      account_id: i < 6 ? '795' : '822', status: '503', request_id: `attempt-${i}`
    }))
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [{ ...sample, attempts }] })
    const wrapper = await open()
    expect(wrapper.get('.wallet-row').text()).toContain('-$0.00001207')
    await wrapper.get('.wallet-row').trigger('click')
    await flushPromises()
    const info = wrapper.get('li details')
    expect(info.attributes('open')).toBeUndefined()
    const summary = info.get('summary').text()
    expect(summary).toContain('HTTP 502')
    expect(summary).toContain('× 11')
    expect(summary).toContain('#795 / #822')
    expect(summary).not.toContain('attempt-10')
    expect(info.text()).toContain('attempt-10')
    expect(info.text()).toContain(sample.reservation_id)
    expect(info.find('button').exists()).toBe(false)
    expect(wrapper.get('li button').text()).toContain('admin.users.holds.review')
  })

  it('distinguishes conflicting gateway outcomes from ambiguous identity without offering a release', async () => {
    users.holdDetails.mockResolvedValueOnce({ ...details, items: [{ ...sample,
      reviewable: false, review_snapshot: undefined, disposition: 'ambiguous_request',
      diagnosis: { reason: 'attempt_conflict', wire_status: 200, upstream_status: 503 }
    }] })
    const wrapper = await open({ userId: 138 })
    expect(wrapper.get('li .record-status.is-danger').text()).toBe('admin.users.holds.attempt_conflict')
    const info = wrapper.get('li details').text()
    expect(info).toContain('HTTP 200')
    expect(info).toContain('HTTP 502')
    expect(info).toContain('HTTP 503')
    expect(wrapper.find('li button').exists()).toBe(false)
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

  it('omits empty pagers and the charge warning until there are records', async () => {
    const w = await openBatch()
    users.listHoldBatches.mockResolvedValueOnce({ items: [], more: false })
    users.listLateHoldCharges.mockResolvedValueOnce({ items: [], more: false })
    await w.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-testid="hold-history"]').attributes('aria-pressed')).toBe('true')
    expect(w.text()).toContain('admin.users.holds.batchEmpty')
    expect(w.text()).not.toContain('pagination.next')
    await w.get('[data-testid="hold-late"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-testid="hold-late"]').attributes('aria-pressed')).toBe('true')
    expect(w.text()).not.toContain('admin.users.holds.lateNote')
    expect(w.text()).not.toContain('pagination.next')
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

  it('lets the preparing admin confirm a verified preview without switching accounts', async () => {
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
    users.prepareHoldBatch.mockResolvedValueOnce({ ...preview, can_apply: true })
    await prepare.trigger('click')
    await flushPromises()
    expect(users.prepareHoldBatch).toHaveBeenCalledWith({ id: 'batch-1', verified: true, items: [
      { user_id: 138, reservation_id: 'sample-hold', snapshot: 'snapshot-1', reference: 'case-1' },
      { user_id: 138, reservation_id: 'second', snapshot: 'snapshot-2', reference: 'case-2' }
    ] })
    expect(wrapper.text()).toContain('case-1')
    expect(wrapper.text()).toContain('-$0.00001207 → $0.49763202')
    expect(users.applyHoldBatch).not.toHaveBeenCalled()
    const apply = wrapper.get('[data-testid="hold-apply"]')
    expect(apply.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="hold-drained"]').setValue(true)
    expect(apply.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="hold-verified"]').setValue(true)
    users.applyHoldBatch.mockResolvedValueOnce({ ...preview, applied_by: preview.prepared_by, applied_at: '2026-12-25T11:45:00Z' })
    await apply.trigger('click')
    await flushPromises()
    expect(users.applyHoldBatch).toHaveBeenCalledWith(preview.id, { digest: preview.digest, verified: true, confirm_drained: true })
    expect(users.getHoldBatch).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.users.holds.batchApplied')
    expect(wrapper.emitted('changed')).toHaveLength(1)
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
  })

  it('keeps a non-executable preview read-only', async () => {
    const wrapper = await openBatch()
    users.getHoldBatch.mockResolvedValueOnce(preview)
    await wrapper.get('[data-testid="hold-history"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="hold-open"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.users.holds.batchReadOnly')
    expect(wrapper.find('[data-testid="hold-apply"]').exists()).toBe(false)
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

describe('platform waivers', () => {
  const wallet = { ...details, waiver_id: 'receipt-1', waiver_history: true, items: [row] }
  const receipt = { id: 'receipt-1', amount_usd: row.amount_usd, reason: 'no_statement', user_id: 138, actor_id: 7,
    reservation_ids: [row.reservation_id], created_at: '2026-12-25T10:00:00Z' }
  it('requires separate acceptance of cost and drain, never asserts provider non-billing', async () => {
    users.holdDetails.mockResolvedValue(wallet)
    users.waiveBalanceHolds.mockResolvedValueOnce(receipt)
    const w = await open({ userId: 138 })
    await w.get('[data-testid="waiver-single"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('$0.49763201')
    const button = w.get('[data-testid="waiver-confirm"]')
    expect(button.attributes('disabled')).toBeDefined()
    await choose(w, 'waiver-reason', 'admin.users.holds.no_statement')
    const checkboxes = w.findAll('form input')
    await checkboxes[0].setValue(true)
    expect(button.attributes('disabled')).toBeDefined()
    await checkboxes[1].setValue(true)
    expect(button.attributes('disabled')).toBeUndefined()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.waiveBalanceHolds).toHaveBeenCalledWith(138, {
      id: 'receipt-1', expected_usd: '0.49764408', reason: 'no_statement', accept_cost: true, confirm_drained: true,
      items: [{ error_id: 12, reservation_id: 'sample-hold', snapshot: sample.review_snapshot }]
    })
    expect(users.approveHold).not.toHaveBeenCalled()
    expect(w.text()).toContain('admin.users.holds.waiverDone')
    expect(w.emitted('changed')).toHaveLength(1)
    users.listHoldWaivers.mockResolvedValueOnce({ items: [receipt], more: false })
    await w.get('[data-testid="waiver-history"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('receipt-1')
    expect(w.text()).toContain('admin.users.holds.no_statement')
    expect(w.find('form').exists()).toBe(false)
  })

  it('uses the shared status dropdown to filter and reset without selecting any holds', async () => {
    users.holdDetails.mockResolvedValue(wallet)
    users.scanHoldBatch.mockResolvedValue({ id: 'scan-2', items: [row, { ...second, attempts: [] }] })
    const w = await open({ userId: 138 })
    await w.get('[data-testid="waiver-bulk"]').trigger('click')
    await flushPromises()
    await choose(w, 'waiver-status', 'HTTP 503')
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(1)
    await choose(w, 'waiver-status', 'admin.users.holds.waiverAny')
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(2)
    expect(w.find('form').exists()).toBe(false)
  })

  it('scans one wallet, clears stale confirmations and rejects a mismatched receipt', async () => {
    users.holdDetails.mockResolvedValue(wallet)
    users.scanHoldBatch.mockResolvedValue({ id: 'scan-2', items: [row, { ...second, attempts: [] },
      { ...row, reservation_id: 'another-user', user_id: 12 }, { ...row, reservation_id: 'blocked', reviewable: false },
      { ...row, reservation_id: 'conflict', conflict_reason: 'provider_billed' }] })
    const w = await open({ userId: 138 })
    await w.get('[data-testid="waiver-bulk"]').trigger('click')
    await flushPromises()
    expect(users.scanHoldBatch).toHaveBeenCalledWith({ user_id: 138 })
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(2)
    await w.get('[data-testid="waiver-all"]').setValue(true)
    expect(w.text()).toContain('$0.49764409')
    expect(w.text()).toContain('$0.49763202')
    await choose(w, 'waiver-reason', 'admin.users.holds.legacy_holds')
    for (const cb of w.findAll('form input')) await cb.setValue(true)
    await choose(w, 'waiver-account', '#37')
    expect(w.find('form').exists()).toBe(false)
    await w.get('[data-testid="waiver-all"]').setValue(true)
    expect(w.get('[data-testid="waiver-confirm"]').attributes('disabled')).toBeDefined()
    for (const cb of w.findAll('form input')) await cb.setValue(true)
    users.waiveBalanceHolds.mockResolvedValueOnce(receipt)
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.waiveBalanceHolds).toHaveBeenCalledWith(138, expect.objectContaining({ id: 'scan-2',
      items: [{ error_id: 12, reservation_id: 'sample-hold', snapshot: row.snapshot }] }))
    expect(w.text()).toContain('admin.users.holds.waiverUnknown')
    expect(w.emitted('changed')).toBeUndefined()
    expect(w.find('form').exists()).toBe(false)
  })

  it('confirms large amounts without a daily cap and identifies a self-release on the receipt', async () => {
    const large = '12500.00000001'
    const own = { ...receipt, actor_id: 138, amount_usd: large, reason: 'goodwill' }
    users.holdDetails.mockResolvedValue({ ...wallet, items: [{ ...row, amount_usd: large }] })
    users.waiveBalanceHolds.mockResolvedValueOnce(own)
    const w = await open({ userId: 138 })
    await w.get('[data-testid="waiver-single"]').trigger('click')
    await choose(w, 'waiver-reason', 'admin.users.holds.goodwill')
    expect(w.text()).toContain('-$0.00001207 → $12499.99998794')
    expect(w.get('[data-testid="waiver-confirm"]').attributes('disabled')).toBeDefined()
    for (const cb of w.findAll('form input')) await cb.setValue(true)
    expect(w.get('[data-testid="waiver-confirm"]').attributes('disabled')).toBeUndefined()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.waiveBalanceHolds).toHaveBeenCalledWith(138, expect.objectContaining({ expected_usd: large }))
    users.listHoldWaivers.mockResolvedValueOnce({ items: [own], more: false })
    await w.get('[data-testid="waiver-history"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('admin.users.holds.ownWallet')
    expect(w.text()).toContain(`$${large}`)
  })

  it('keeps receipts accessible but writes disabled without a write capability', async () => {
    users.holdDetails.mockResolvedValue({ ...details, waiver_history: true })
    const w = await open({ userId: 138 })
    expect(w.find('[data-testid="waiver-history"]').exists()).toBe(true)
    expect(w.find('[data-testid="waiver-bulk"]').exists()).toBe(false)
    expect(w.find('[data-testid="waiver-single"]').exists()).toBe(false)
  })
})


describe('hold inventory and waiver-only failures', () => {
  const failed = { ...row, disposition: 'incomplete_history', reviewable: false, review_snapshot: undefined,
    snapshot: '', waiver_snapshot: 'waiver-only', attempts: [{ account_id: '875', request_id: null, status: '503' }] }
  const wallet = { ...details, waiver_id: 'waiver-1', items: [failed] }
  it('defaults to all durable wallets, filters by user ID and keeps the scope when drilling back', async () => {
    users.holdAlerts.mockResolvedValue({ total_users: 26, items: [{ user_id: 408, count: 1, aged_count: 0,
      oldest: '2026-12-25T15:00:00Z', available: '0.50000000', amount: '0.20000000' }], more: true })
    const w = await open()
    expect(users.holdAlerts).toHaveBeenCalledWith(1, 'all', undefined)
    expect(w.text()).toContain('admin.users.holds.recent')
    expect(w.text()).toContain('26')
    await w.get('[data-testid="hold-user-id"]').setValue('408')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.holdAlerts).toHaveBeenLastCalledWith(1, 'all', 408)
    await w.get('.wallet-row').trigger('click')
    await flushPromises()
    await w.get('button.btn-ghost').trigger('click')
    await flushPromises()
    expect(users.holdAlerts).toHaveBeenLastCalledWith(1, 'all', 408)
    await choose(w, 'hold-scope', 'admin.users.holds.aged')
    await flushPromises()
    expect(users.holdAlerts).toHaveBeenLastCalledWith(1, 'aged', 408)
  })

  it.each(['incomplete_history', 'unsupported', 'wallet_busy'])('only offers a platform waiver for approved %s failures', async disposition => {
    users.holdDetails.mockResolvedValue({ ...wallet, items: [{ ...failed, disposition }] })
    const w = await open({ userId: 138 })
    expect(w.text()).not.toContain('admin.users.holds.review')
    expect(w.findAll('li button')).toHaveLength(1)
    await w.get('[data-testid="waiver-single"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('admin.users.holds.waiverOnlyWarning')
    await choose(w, 'waiver-reason', 'admin.users.holds.no_statement')
    for (const cb of w.findAll('form input')) await cb.setValue(true)
    users.waiveBalanceHolds.mockResolvedValueOnce({ id: 'waiver-1', reason: 'no_statement', amount_usd: row.amount_usd,
      user_id: 138, actor_id: 7, reservation_ids: [row.reservation_id] })
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.waiveBalanceHolds).toHaveBeenCalledWith(138, expect.objectContaining({
      items: [{ error_id: 12, reservation_id: 'sample-hold', snapshot: 'waiver-only' }]
    }))
    expect(users.approveHold).not.toHaveBeenCalled()
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it('links to a waiver-only wallet from the evidence scan without including protected records', async () => {
    users.holdAlerts.mockResolvedValue({ items: [], more: false, batches_enabled: true })
    users.holdDetails.mockResolvedValue(wallet)
    users.scanHoldBatch.mockResolvedValue({ id: 'mixed', items: [failed,
      { ...failed, disposition: 'billing_evidence', reservation_id: 'billed', waiver_snapshot: undefined },
      { ...failed, disposition: 'recent', reservation_id: 'fresh', waiver_snapshot: undefined }] })
    const w = await open()
    await w.get('[data-testid="open-hold-batches"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="hold-reference"]').exists()).toBe(false)
    await w.get('[data-testid="hold-waiver-wallet"]').trigger('click')
    await flushPromises()
    expect(users.holdDetails).toHaveBeenCalledWith(138, 1, true)
    await w.get('[data-testid="waiver-bulk"]').trigger('click')
    await flushPromises()
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(1)
    expect(w.text()).not.toContain('billed')
    expect(w.text()).not.toContain('fresh')
  })
})

describe('historical exceptions', () => {
  const orphan = { ...row, snapshot: '', reviewable: false, review_snapshot: undefined, error_id: 0,
    disposition: 'ambiguous_request', diagnosis: { reason: 'trace_only', source: 'system_log' },
    exception_kind: 'orphan', exception_snapshot: 'orphan-only', attempts: [] }
  const zero = { ...orphan, reservation_id: 'zero', disposition: 'billing_evidence', error_id: 123,
    diagnosis: { reason: 'zero_usage', model: 'model-1', balance_cost: '0.00000000', intent_state: 'committed' },
    exception_kind: 'zero_usage', exception_snapshot: 'zero-only' }
  const wallet = { ...details, waiver_id: 'operation', items: [orphan, zero] }
  it('separates an orphan without an error ID from ordinary release and checks the risk receipt', async () => {
    users.holdDetails.mockResolvedValue(wallet)
    const w = await open({ userId: 138 })
    expect(w.find('[data-testid="waiver-single"]').exists()).toBe(false)
    expect(w.text()).toContain('admin.users.holds.trace_only')
    expect(w.text()).toContain('admin.users.holds.zero_usage')
    expect(w.text()).toContain('model-1')
    expect(w.text()).toContain('$0.00000000')
    await w.get('[data-testid="exception-single"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="waiver-reason"]').exists()).toBe(false)
    const submit = w.get('[data-testid="waiver-confirm"]')
    for (const cb of w.findAll('form input[type="checkbox"]')) await cb.setValue(true)
    expect(submit.attributes('disabled')).toBeDefined()
    await w.get('[data-testid="exception-reference"]').setValue('case-001')
    expect(submit.attributes('disabled')).toBeDefined()
    for (const cb of w.findAll('form input[type="checkbox"]')) await cb.setValue(true)
    expect(submit.attributes('disabled')).toBeUndefined()
    users.waiveBalanceHolds.mockResolvedValueOnce({ id: 'operation', user_id: 138, amount_usd: row.amount_usd,
      reservation_ids: [row.reservation_id], reason: 'legacy_holds', risk_reference: 'case-001' })
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(users.waiveBalanceHolds).toHaveBeenCalledWith(138, {
      id: 'operation', reason: 'legacy_holds', expected_usd: row.amount_usd, confirm_drained: true, accept_cost: true,
      exception_kind: 'orphan', risk_reference: 'case-001', accept_unverified: true,
      items: [{ reservation_id: row.reservation_id, snapshot: 'orphan-only', error_id: 0 }]
    })
    expect(users.approveHold).not.toHaveBeenCalled()
    expect(w.emitted('changed')).toHaveLength(1)
  })
  it.each([['HOLD_ACTIVITY_BUSY', 'activityBusy'], ['HOLD_ACTIVITY_UNAVAILABLE', 'activityUnavailable']])(
    'distinguishes a definite drain veto from an unknown commit: %s', async (reason, message) => {
      users.holdDetails.mockResolvedValue(wallet)
      users.waiveBalanceHolds.mockRejectedValueOnce({ reason })
      const w = await open({ userId: 138 })
      await w.get('[data-testid="exception-single"]').trigger('click')
      await flushPromises()
      await w.get('[data-testid="exception-reference"]').setValue('case-001')
      for (const cb of w.findAll('form input[type="checkbox"]')) await cb.setValue(true)
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(w.get('[role="alert"]').text()).toContain(`admin.users.holds.${message}`)
      expect(w.text()).not.toContain('admin.users.holds.waiverUnknown')
      expect(w.emitted('changed')).toBeUndefined()
    }
  )
  it('never mixes exception kinds, wallets, ordinary waivers or blocked rows', async () => {
    users.holdDetails.mockResolvedValue(wallet)
    users.scanHoldBatch.mockResolvedValue({ id: 'scan', items: [orphan, zero, second,
      { ...orphan, user_id: 99 }, { ...zero, provider_check: 'provider_billed' }, { ...orphan, exception_snapshot: undefined }] })
    const w = await open({ userId: 138 })
    await w.get('[data-testid="exception-bulk"]').trigger('click')
    await flushPromises()
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(1)
    await w.get('[data-testid="waiver-all"]').setValue(true)
    expect(w.find('form').exists()).toBe(true)
    await choose(w, 'exception-kind', 'admin.users.holds.zero_usage (1)')
    expect(w.find('form').exists()).toBe(false)
    expect(w.findAll('[data-testid="waiver-pick"]')).toHaveLength(1)
    expect(w.text()).toContain('model-1')
    const readOnly = await open({ userId: 138, readOnly: true })
    expect(readOnly.find('[data-testid="exception-single"]').exists()).toBe(false)
    expect(readOnly.find('[data-testid="exception-bulk"]').exists()).toBe(false)
  })
})
