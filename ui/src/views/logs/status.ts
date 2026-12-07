export const isErrorStatus = (status: string) => status === 'error' || status === 'failed'
export const isUnmatchedStatus = (status: string) => status === 'no_match' || status === 'needs_context'

/** LogsStatusDotColor as a CSS color. */
export function statusDotColor(status: string): string {
  if (isErrorStatus(status)) return 'var(--sail-danger-ink)'
  if (isUnmatchedStatus(status)) return 'var(--sail-warning-ink)'
  return 'var(--sail-success-ink)'
}

/** logsRowDotColor: policy decisions override the execution status dot. */
export function rowDotColor(ev: { status: string; decision?: string }): string {
  if (ev.decision === 'deny') return 'var(--sail-danger-ink)'
  if (ev.decision === 'approve') return 'var(--sail-warning-ink)'
  return statusDotColor(ev.status)
}

const pad = (n: number) => String(n).padStart(2, '0')

/** telemetry.FormatTime: local "01-02 15:04:05". */
export function formatTime(iso: string | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function formatDate(iso: string): string {
  const d = new Date(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}
