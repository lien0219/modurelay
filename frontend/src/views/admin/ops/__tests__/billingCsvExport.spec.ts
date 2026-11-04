import { describe, expect, it } from 'vitest'
import { billingCsvFilename, billingDisplayValue, buildBillingCurrentPageCsv, escapeBillingCsvCell } from '../billingCsvExport'
import type { BillingCenterFinding, BillingCenterOperation, BillingCenterReviewHistoryItem } from '@/api/admin/ops'

const now = '2026-11-04T00:10:00.000Z'
const fetchedAt = '2026-11-04T00:09:58.000Z'
const context = { page: 2, pageSize: 20, total: 38, state: 'all',
  kind: 'amount_mismatch', requestId: 'client:test', exportedAt: now, fetchedAt }
const finding: BillingCenterFinding = {
  id: 31, request_id: 'client:test', settlement_id: 377,
  kind: 'amount_mismatch', classification: 'micro_variance',
  expected_cost: '0.04891967', actual_cost: '0.04891968',
  difference: '-0.00000001', first_seen_at: fetchedAt,
  last_seen_at: now, resolved_at: null,
}
const operation: BillingCenterOperation = {
  id: 11, intent_id: 12, request_id: 'client:test', user_id: 17,
  api_key_id: 99, operation: 'usage', state: 'manual_required',
  error_code: 'timeout', attempts: 2, created_at: now, checked_at: null,
}
const review: BillingCenterReviewHistoryItem = {
  id: 41, finding_id: 31, request_id: 'client:test', settlement_id: 377,
  state: 'confirmed_loss', note: 'Reviewed', evidence_ref: 'receipt-123',
  confirmed_loss_usd: '0.12345678', recovered_usd: '0.00000001',
  reviewer_id: 2, created_at: now, source_available: false,
}
describe('billing CSV export snapshots', () => {
  it('keeps exact recorded decimal values, scope, filters, UTC date and full pagination metadata', () => {
    const csv = buildBillingCurrentPageCsv('findings', [finding], context)
    expect(csv.charCodeAt(0)).toBe(0xFEFF)
    expect(csv).toContain('"仅当前页","计费异常","全部","金额不一致","client:test","2","20","38","1"')
    expect(csv).toContain('"377","金额不一致","微小金额差异（需核对舍入规则）","0.04891967","0.04891968","-0.00000001"')
    expect(csv).toContain('"2026-11-04T00:09:58.000Z"')
    expect(csv.endsWith('\r\n')).toBe(true)
  })
  it('includes settlement operations, exact IDs and checked timestamps', () => {
    const csv = buildBillingCurrentPageCsv('operations', [operation], context)
    expect(csv).toContain('"任务 ID","结算意图 ID","请求 ID","用户 ID","API 密钥 ID"')
    expect(csv).toContain('"11","12","client:test","17","99","使用记录结算","需要人工核查"')
  })
  it('labels manual attestations and original-record availability', () => {
    const csv = buildBillingCurrentPageCsv('history', [review], context)
    expect(csv).toContain('"人工确认损失（USD）"')
    expect(csv).toContain('"0.12345678","0.00000001","receipt-123"')
    expect(csv).toContain('"否"')
  })
  it('localizes an English report while preserving original money strings and IDs', () => {
    const csv = buildBillingCurrentPageCsv('findings', [finding], context, 'en')
    expect(csv).toContain('"Settlement Evidence (USD)"')
    expect(csv).toContain('"Amount mismatch","Micro variance (check rounding)"')
    expect(csv).toContain('"0.04891967","0.04891968","-0.00000001"')
    expect(csv).toContain('"Current page only","Billing anomalies"')
  })
  it('maps billing and evidence codes for both interface languages', () => {
    expect(billingDisplayValue('usage_log_available', 'zh')).toBe('使用日志可用')
    expect(billingDisplayValue('micro_variance', 'zh')).toContain('微小金额差异')
    expect(billingDisplayValue('confirmed_loss', 'en')).toBe('Confirmed loss')
    expect(billingDisplayValue('supplier_internal_code', 'zh')).toBe('supplier_internal_code')
  })
  it('places business columns before the audit metadata', () => {
    const csv = buildBillingCurrentPageCsv('findings', [finding], context)
    const header = csv.split('\\r\\n')[0]
    expect(header.indexOf('"请求 ID"')).toBeLessThan(header.indexOf('"导出范围"'))
    expect(header).toContain('"差额（结算－日志，USD）"')
  })
  it.each(['=SUM(1,2)', '+cmd', '@test', '-INJECT()', ' \t=1+2', '\uFEFF=2'])(
    'neutralizes spreadsheet injection %s', value => {
      const cell = escapeBillingCsvCell(value)
      expect(cell).toContain("'")
    },
  )
  it('leaves genuine signed decimals untouched, and correctly escapes quotes and newlines', () => {
    expect(escapeBillingCsvCell('-0.00000001')).toBe('"-0.00000001"')
    expect(escapeBillingCsvCell('request "audit",\r\nnext')).toBe('"request ""audit"",\r\nnext"')
  })
  it('blocks empty and inconsistent page snapshots', () => {
    expect(() => buildBillingCurrentPageCsv('findings', [], context)).toThrow()
    expect(() => buildBillingCurrentPageCsv('findings', [finding], {...context,page:3})).toThrow()
    expect(() => buildBillingCurrentPageCsv('findings', [finding], {...context,total:0})).toThrow()
  })
  it('refuses to silently round unsafe 64-bit JSON identifiers', () => {
    expect(() => buildBillingCurrentPageCsv('findings',
      [{ ...finding, settlement_id: Number.MAX_SAFE_INTEGER + 1 }], context)).toThrow('Unsafe')
  })
  it('uses collision-resistant UTC-stamped names', () => {
    expect(billingCsvFilename('findings', 2, now)).toBe('modurelay-billing-findings-page-2-20261104_001000000Z.csv')
  })
})
