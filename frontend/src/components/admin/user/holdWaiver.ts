import type { BalanceHold } from '@/api/admin/users'

// Proof reviews and platform waivers are different decisions. A waiver-only
// snapshot never enables the proof form, even for the same reservation.
export function waiverSnapshot(row: BalanceHold) {
  if (row.conflict_reason || ['provider_billed', 'provider_partial', 'provider_conflict'].includes(row.provider_check ?? '')) return
  if (row.reviewable && ['upstream_review', 'local_review'].includes(row.disposition)) return row.review_snapshot
  if (['incomplete_history', 'wallet_busy', 'unsupported'].includes(row.disposition)) return row.waiver_snapshot
}
