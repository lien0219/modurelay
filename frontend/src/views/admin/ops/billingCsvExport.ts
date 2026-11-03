import type { BillingCenterFinding, BillingCenterOperation, BillingCenterReviewHistoryItem } from '@/api/admin/ops'

/** The *loaded* page only: no async re-fetch and no financial assertions. */
export type BillingExportView = 'findings' | 'operations' | 'history'
type BillingData = {
  findings: BillingCenterFinding
  operations: BillingCenterOperation
  history: BillingCenterReviewHistoryItem
}
export type BillingExportContext = {
  page: number; pageSize: number; total: number
  fetchedAt: string; exportedAt: string
  state: string; kind: string; requestId: string
}
type Cell = string | number | boolean | null | undefined
type ExportTable = { headers: string[]; rows: Cell[][] }
// Scan the leading bytes instead of a control-character regex (ESLint
// no-control-regex); Excel treats whitespace/bidi marks before '=' as unsafe.
function isSpreadsheetFormula(raw: string): boolean {
  let index = 0
  while (index < raw.length) {
    const code = raw.charCodeAt(index)
    if (code <= 32 || code === 127 || code === 160 ||
        (code >= 0x2000 && code <= 0x200f) ||
        (code >= 0x2028 && code <= 0x202e) ||
        (code >= 0x2060 && code <= 0x206f) || code === 0xfeff) {
      index++
      continue
    }
    break
  }
  return raw[index] === '=' || raw[index] === '+' ||
    raw[index] === '-' || raw[index] === '@'
}

// Strings may contain quotes, newlines, Unicode controls and spreadsheet formulas.
// Numeric amount strings stay byte-for-byte exact (never converted via Number).
export function escapeBillingCsvCell(value: Cell): string {
  const raw = value == null ? '' : String(value)
  const isNumber = typeof value === 'number' && Number.isFinite(value)
  const signedDecimal = typeof value === 'string' && /^-?(?:0|[1-9]\d*)(?:\.\d+)?$/.test(raw)
  const safe = !isNumber && !signedDecimal && isSpreadsheetFormula(raw) ? "'" + raw : raw
  return '"' + safe.replace(/"/g, '""') + '"'
}
export function billingCsvIsoDate(value: string | null | undefined): string {
  if (!value) return ''
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? date.toISOString() : ''
}

function billingCsvTable(view: BillingExportView,
  data: BillingCenterFinding[] | BillingCenterOperation[] | BillingCenterReviewHistoryItem[],
): ExportTable {
  if (view === 'findings') return {
    headers: ['Finding ID','Request ID','Settlement ID','Anomaly Type','Classification',
      'Expected Amount USD (recorded)','Usage Log Amount USD (recorded)',
      'Expected Minus Usage USD','First Seen UTC','Last Checked UTC','Resolved UTC','Resolution State'],
    rows: (data as BillingCenterFinding[]).map(r => [
      r.id,r.request_id,r.settlement_id,r.kind,r.classification,
      r.expected_cost,r.actual_cost,r.difference,
      billingCsvIsoDate(r.first_seen_at),billingCsvIsoDate(r.last_seen_at),
      billingCsvIsoDate(r.resolved_at),r.resolved_at ? 'resolved':'open',
    ]),
  }
  if (view === 'operations') return {
    headers: ['Operation ID','Intent ID','Request ID','User ID','API Key ID',
      'Operation','State','Error Code','Attempts','Created UTC','Last Checked UTC'],
    rows: (data as BillingCenterOperation[]).map(r => [
      r.id,r.intent_id,r.request_id,r.user_id,r.api_key_id,r.operation,
      r.state,r.error_code,r.attempts,
      billingCsvIsoDate(r.created_at),billingCsvIsoDate(r.checked_at),
    ]),
  }
  if (view === 'history') return {
    headers: ['Review ID','Finding ID','Request ID','Settlement ID','Review State',
      'Reviewer ID','Manually Confirmed Loss USD','Manually Recorded Recovery USD',
      'Evidence Reference','Created UTC','Original Finding Available'],
    rows: (data as BillingCenterReviewHistoryItem[]).map(r => [
      r.id,r.finding_id,r.request_id,r.settlement_id,r.state,r.reviewer_id,
      r.confirmed_loss_usd,r.recovered_usd,r.evidence_ref,
      billingCsvIsoDate(r.created_at),r.source_available,
    ]),
  }
  throw new Error('Unsupported billing export view')
}

/** Metadata is repeated on every row to keep CSV rectangular and auditable. */
export function buildBillingCurrentPageCsv(
  view: BillingExportView,
  data: BillingData[BillingExportView][],
  context: BillingExportContext,
): string {
  if (data.length === 0) throw new Error('Cannot export an empty billing page')
  if (!Number.isSafeInteger(context.page) || context.page < 1 ||
      !Number.isSafeInteger(context.pageSize) || context.pageSize < 1 ||
      !Number.isSafeInteger(context.total) || context.total < data.length ||
      data.length > context.pageSize ||
      (context.page - 1) * context.pageSize >= context.total) {
    throw new Error('Invalid billing page metadata')
  }
  const table = billingCsvTable(view, data)
  // JSON integers beyond 2^53 can already be rounded by the browser.
  // Reject, rather than export a plausible-looking but incorrect ledger ID.
  if (table.rows.some(row => row.some(cell =>
    typeof cell === 'number' && !Number.isSafeInteger(cell)))) {
    throw new Error('Unsafe numeric billing identifier')
  }
  const exported = billingCsvIsoDate(context.exportedAt)
  const fetched = billingCsvIsoDate(context.fetchedAt)
  if (!exported || !fetched) throw new Error('Invalid export timestamps')
  const metaHeaders = ['Exported UTC','Data Fetched UTC','Export Scope','Dataset',
    'Filter State','Filter Kind','Filter Request ID','Page','Page Size',
    'Matching Records','Exported Records','Money Encoding','Evidence Level']
  const metadata: Cell[] = [exported,fetched,'current_page_only',view,
    context.state,context.kind,context.requestId,context.page,context.pageSize,
    context.total,data.length,'original_decimal_text','read_only_or_manual_attestation']
  const rows = [[...metaHeaders,...table.headers],
    ...table.rows.map(row => [...metadata,...row])]
  return '\uFEFF' + rows.map(row => row.map(escapeBillingCsvCell).join(',')).join('\r\n') + '\r\n'
}
export function billingCsvFilename(view: BillingExportView, page: number, at: string): string {
  const stamp = billingCsvIsoDate(at).replace(/[:.-]/g, '').replace('T', '_')
  return 'modurelay-billing-' + view + '-page-' + page + '-' + stamp + '.csv'
}
