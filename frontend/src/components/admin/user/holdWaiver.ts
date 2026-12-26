import type { BalanceHold } from '@/api/admin/users'

// Proof reviews and platform waivers are different decisions. A waiver-only
// snapshot never enables the proof form, even for the same reservation.
export function waiverSnapshot(row: BalanceHold) {
  if (row.exception_snapshot || row.conflict_reason || ['provider_billed', 'provider_partial', 'provider_conflict'].includes(row.provider_check ?? '')) return
  if (row.reviewable && ['upstream_review', 'local_review'].includes(row.disposition)) return row.review_snapshot
  if (['incomplete_history', 'wallet_busy', 'unsupported'].includes(row.disposition)) return row.waiver_snapshot
}

// A platform loss with incomplete evidence is never a normal waiver or proof.
export function exceptionSnapshot(row: BalanceHold) {
  if (!row.exception_kind || !row.exception_snapshot || row.reviewable || row.waiver_snapshot || row.conflict_reason || row.diagnosis?.barrier) return
  if (row.provider_check && row.provider_check !== 'provider_unbilled') return
  if (row.exception_kind === 'orphan' && row.disposition === 'ambiguous_request' && !row.error_id) return row.exception_snapshot
  if (row.exception_kind === 'zero_usage' && row.disposition === 'billing_evidence' && row.diagnosis?.reason === 'zero_usage') return row.exception_snapshot
  if (row.exception_kind === 'upstream_uncertain' && row.disposition === 'incomplete_history' && row.status === 200) return row.exception_snapshot
}
