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

export type BillingCsvLanguage = 'zh' | 'en'

// Human-readable values are used in the exported report and the billing UI.
// Keep identifiers, error codes, decimal strings and UTC timestamps untouched.
const billingCsvTranslations = {
  zh: {
    findings: ['异常记录 ID', '请求 ID', '结算单 ID', '异常类型', '异常分类', '结算证据金额（USD）',
      '使用日志金额（USD）', '差额（结算－日志，USD）', '首次发现（UTC）', '最近检测（UTC）',
      '恢复时间（UTC）', '处理状态'],
    operations: ['任务 ID', '结算意图 ID', '请求 ID', '用户 ID', 'API 密钥 ID',
      '结算动作', '任务状态', '错误代码', '重试次数', '创建时间（UTC）', '最近核查（UTC）'],
    history: ['复核记录 ID', '异常记录 ID', '请求 ID', '结算单 ID', '人工复核结论',
      '复核人员 ID', '人工确认损失（USD）', '人工记录追回（USD）',
      '外部证据编号', '复核时间（UTC）', '原始异常记录可用'],
    meta: ['导出时间（UTC）', '数据获取时间（UTC）', '导出范围', '记录类别',
      '筛选状态', '筛选异常类型', '筛选请求 ID', '当前页码', '每页条数',
      '筛选命中总数', '本次导出条数', '金额保存格式', '证据性质'],
    values: {
      current_page_only: '仅当前页', findings: '计费异常', operations: '结算任务', history: '人工复核历史',
      all: '全部', open: '未恢复', resolved: '已恢复', amount_mismatch: '金额不一致',
      missing_usage_log: '缺少使用日志', micro_variance: '微小金额差异（需核对舍入规则）',
      unverified: '待核实', usage_log_available: '使用日志可用', usage_log_missing: '使用日志缺失',
      manual_required: '需要人工核查', needs_review: '仍需核查',
      precision_variance: '精度差异', no_financial_loss: '确认无财务损失',
      confirmed_loss: '人工确认损失', usage: '使用记录结算',
      pending: '待处理', processing: '处理中', retrying: '重试中', failed: '失败',
      completed: '已完成', succeeded: '成功', success: '成功', cancelled: '已取消',
      original_decimal_text: '原始十进制金额（未四舍五入）',
      read_only_or_manual_attestation: '只读核对或人工复核，不代表自动扣款',
    } as Record<string, string>,
    unknown: '未知'
  },
  en: {
    findings: ['Finding ID', 'Request ID', 'Settlement ID', 'Anomaly Type', 'Classification',
      'Settlement Evidence (USD)', 'Usage Log Amount (USD)', 'Settlement − Usage (USD)',
      'First Seen (UTC)', 'Last Checked (UTC)', 'Resolved (UTC)', 'Resolution State'],
    operations: ['Operation ID', 'Intent ID', 'Request ID', 'User ID', 'API Key ID',
      'Operation', 'State', 'Error Code', 'Attempts', 'Created (UTC)', 'Last Checked (UTC)'],
    history: ['Review ID', 'Finding ID', 'Request ID', 'Settlement ID', 'Review Conclusion',
      'Reviewer ID', 'Confirmed Loss (USD)', 'Recorded Recovery (USD)',
      'Evidence Reference', 'Reviewed At (UTC)', 'Original Finding Available'],
    meta: ['Exported (UTC)', 'Data Fetched (UTC)', 'Export Scope', 'Dataset',
      'Filter State', 'Filter Anomaly Type', 'Filter Request ID', 'Page', 'Page Size',
      'Matching Records', 'Exported Records', 'Money Representation', 'Evidence Level'],
    values: {
      current_page_only: 'Current page only', findings: 'Billing anomalies',
      operations: 'Settlement tasks', history: 'Manual review history',
      all: 'All', open: 'Unresolved', resolved: 'Resolved', amount_mismatch: 'Amount mismatch',
      missing_usage_log: 'Missing usage log', micro_variance: 'Micro variance (check rounding)',
      unverified: 'Needs verification', usage_log_available: 'Usage log available',
      usage_log_missing: 'Usage log missing', manual_required: 'Manual review required',
      needs_review: 'Needs review', precision_variance: 'Precision variance',
      no_financial_loss: 'No financial loss', confirmed_loss: 'Confirmed loss',
      usage: 'Usage settlement', pending: 'Pending', processing: 'Processing',
      retrying: 'Retrying', failed: 'Failed', completed: 'Completed',
      succeeded: 'Succeeded', success: 'Succeeded', cancelled: 'Cancelled',
      original_decimal_text: 'Original decimal text (unrounded)',
      read_only_or_manual_attestation: 'Read-only evidence or manual attestation',
    } as Record<string, string>,
    unknown: 'Unknown'
  }
} as const

export function billingDisplayValue(value: string | null | undefined, language: BillingCsvLanguage = 'zh'): string {
  if (!value) return ''
  const messages = billingCsvTranslations[language]
  return messages.values[value] ?? value
}

function billingCsvTable(
  view: BillingExportView,
  data: BillingData[BillingExportView][],
  language: BillingCsvLanguage,
): ExportTable {
  const labels = billingCsvTranslations[language]
  if (view === 'findings') return {
    headers: [...labels.findings],
    rows: (data as BillingCenterFinding[]).map(r => [
      r.id, r.request_id, r.settlement_id,
      billingDisplayValue(r.kind, language), billingDisplayValue(r.classification, language),
      r.expected_cost, r.actual_cost, r.difference,
      billingCsvIsoDate(r.first_seen_at), billingCsvIsoDate(r.last_seen_at),
      billingCsvIsoDate(r.resolved_at), billingDisplayValue(r.resolved_at ? 'resolved' : 'open', language),
    ]),
  }
  if (view === 'operations') return {
    headers: [...labels.operations],
    rows: (data as BillingCenterOperation[]).map(r => [
      r.id, r.intent_id, r.request_id, r.user_id, r.api_key_id,
      billingDisplayValue(r.operation, language), billingDisplayValue(r.state, language),
      r.error_code, r.attempts,
      billingCsvIsoDate(r.created_at), billingCsvIsoDate(r.checked_at),
    ]),
  }
  if (view === 'history') return {
    headers: [...labels.history],
    rows: (data as BillingCenterReviewHistoryItem[]).map(r => [
      r.id, r.finding_id, r.request_id, r.settlement_id,
      billingDisplayValue(r.state, language), r.reviewer_id,
      r.confirmed_loss_usd, r.recovered_usd, r.evidence_ref,
      billingCsvIsoDate(r.created_at), language === 'zh' ? (r.source_available ? '是' : '否') : (r.source_available ? 'Yes' : 'No'),
    ]),
  }
  throw new Error('Unsupported billing export view')
}

/** Metadata is repeated on every row to keep CSV rectangular and auditable. */
export function buildBillingCurrentPageCsv(
  view: BillingExportView,
  data: BillingData[BillingExportView][],
  context: BillingExportContext,
  language: BillingCsvLanguage = 'zh',
): string {
  if (data.length === 0) throw new Error('Cannot export an empty billing page')
  if (!Number.isSafeInteger(context.page) || context.page < 1 ||
      !Number.isSafeInteger(context.pageSize) || context.pageSize < 1 ||
      !Number.isSafeInteger(context.total) || context.total < data.length ||
      data.length > context.pageSize ||
      (context.page - 1) * context.pageSize >= context.total) {
    throw new Error('Invalid billing page metadata')
  }
  const table = billingCsvTable(view, data, language)
  // JSON integers beyond 2^53 can already be rounded by the browser.
  // Reject, rather than export a plausible-looking but incorrect ledger ID.
  if (table.rows.some(row => row.some(cell =>
    typeof cell === 'number' && !Number.isSafeInteger(cell)))) {
    throw new Error('Unsafe numeric billing identifier')
  }
  const exported = billingCsvIsoDate(context.exportedAt)
  const fetched = billingCsvIsoDate(context.fetchedAt)
  if (!exported || !fetched) throw new Error('Invalid export timestamps')
  const metadata: Cell[] = [
    exported, fetched, billingDisplayValue('current_page_only', language),
    billingDisplayValue(view, language), billingDisplayValue(context.state, language),
    billingDisplayValue(context.kind, language), context.requestId,
    context.page, context.pageSize, context.total, data.length,
    billingDisplayValue('original_decimal_text', language),
    billingDisplayValue('read_only_or_manual_attestation', language),
  ]
  // Put business columns first. Audit metadata stays at the right in every
  // row, preserving the original decimals and exact current-page scope.
  const rows = [[...table.headers, ...billingCsvTranslations[language].meta],
    ...table.rows.map(row => [...row, ...metadata])]
  return '\uFEFF' + rows.map(row => row.map(escapeBillingCsvCell).join(',')).join('\r\n') + '\r\n'
}
export function billingCsvFilename(view: BillingExportView, page: number, at: string): string {
  const stamp = billingCsvIsoDate(at).replace(/[:.-]/g, '').replace('T', '_')
  return 'modurelay-billing-' + view + '-page-' + page + '-' + stamp + '.csv'
}
