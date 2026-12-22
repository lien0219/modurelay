import type { CapacityPlanInput } from '@/api/admin/ops'

export type Field = keyof CapacityPlanInput
export type Draft = Record<Field, number | ''>
export interface SavedScenario { name: string; input: CapacityPlanInput }
export const maxScenarios = 20
export const limits: Record<Field, [number, number]> = {
  total: [1, 2000000], hot: [0, 2000000], hot_quota: [0, 2000000], headroom_pct: [0, 90], tested_per_replica: [0, 100000],
  replicas: [1, 100000], loss: [0, 99999], surge: [0, 100000], instance: [3, 100000],
  ordinary_user: [1, 50000], site: [2, 2000000], burst: [0, 99998], burst_user: [0, 99998],
  writer_per_replica: [1, 100000], writer_budget: [1, 2000000000], body_mib: [1, 2000000],
  dispatch_max: [0, 100000], dispatch_wait_ms: [0, 1000], queue_budget_ms: [0, 2000]
}
export const fields = Object.keys(limits) as Field[]
export const empty: Draft = {
  total: '', hot: '', hot_quota: 0, headroom_pct: 0, tested_per_replica: 0, replicas: '', loss: 0, surge: 0,
  instance: '', ordinary_user: '', site: '', burst: 0, burst_user: 0, writer_per_replica: '',
  writer_budget: '', body_mib: '', dispatch_max: 0, dispatch_wait_ms: 0, queue_budget_ms: 0
}
const single: CapacityPlanInput = {
  total: 4800, hot: 2200, replicas: 1, loss: 0, surge: 0, instance: 4800, ordinary_user: 1000,
  site: 168000, writer_per_replica: 82, writer_budget: 97, body_mib: 1024, dispatch_max: 0,
  burst: 0, burst_user: 0, hot_quota: 0, headroom_pct: 0, tested_per_replica: 0, dispatch_wait_ms: 0, queue_budget_ms: 0
}
export const examples = {
  single,
  'long-term': { ...single, total: 400000, hot: 60000, replicas: 100, loss: 1, surge: 2, ordinary_user: 512 }
}

// Never interpolate untrusted storage keys or values into a shell command.
// Persist only the numeric allowlist, not telemetry, results or account data.
export function parseScenarios(raw: string | null): SavedScenario[] {
  if (!raw) return []
  const rows: unknown = JSON.parse(raw)
  if (!Array.isArray(rows) || rows.length > maxScenarios) throw new Error('Invalid scenario list')
  const names = new Set<string>()
  return rows.map(row => {
    const name = typeof row?.name === 'string' ? row.name.trim() : ''
    if (!name || name.length > 40 || names.has(name)) throw new Error('Invalid scenario name')
    names.add(name)
    const input = {} as CapacityPlanInput
    for (const k of fields) {
      const v = row.input?.[k]
      if (!Number.isSafeInteger(v) || v < limits[k][0] || v > limits[k][1]) throw new Error('Invalid scenario input')
      input[k] = v
    }
    return { name, input }
  })
}
