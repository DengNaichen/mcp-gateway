import type { Schemas } from '$data/types'

export type Pulse = Schemas['PulseBucket']
export type BreakdownRow = Schemas['Traffic'] & { id: string; label: string }
export type PulseStackedBucket = {
  start: string; end: string; total: number
  segments: { id: string; count: number }[]
}

export function breakdown(buckets: Pulse[], group: 'hosts' | 'services', label: (id: string) => string) {
  const totals = new Map<string, BreakdownRow>()
  const stacked = buckets.map(({ start, end, total, [group]: groups }) => {
    const segments = Object.entries(groups ?? {}).map(([id, counts]) => {
      const row = totals.get(id) ?? { id, label: label(id), calls: 0, errors: 0, writes: 0, unknown_access: 0 }
      row.calls += counts.calls
      row.errors += counts.errors
      row.writes += counts.writes
      row.unknown_access = (row.unknown_access ?? 0) + (counts.unknown_access ?? 0)
      totals.set(id, row)
      return { id, count: counts.calls }
    })
    return { start, end, total, segments }
  })
  const rows = [...totals.values()].sort((a, b) => b.calls - a.calls || b.errors - a.errors || a.label.localeCompare(b.label))
  const order = new Map(rows.map((r, i) => [r.id, i]))
  for (const b of stacked) b.segments.sort((a, b) => order.get(a.id)! - order.get(b.id)!)
  return { rows, stacked }
}
