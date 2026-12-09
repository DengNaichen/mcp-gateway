import type { Approval } from '$data/types'

export function approvalStrip(rows: Approval[], serverTotal: number, decided: Record<string, unknown>) {
  const preview = rows.filter(a => a.status === 'pending')
  const pending = preview.filter(a => !decided[a.id])
  return { latest: pending[0], total: serverTotal - (preview.length - pending.length) }
}
