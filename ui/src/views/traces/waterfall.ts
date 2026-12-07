/** fmtDurationMS. */
export function fmtMs(ms: number): string {
  ms = Math.trunc(ms)
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)} s`
  if (ms === 0) return '<1 ms'
  return `${ms} ms`
}

export function opColor(op: string): string {
  switch (op) {
    case 'discover': return 'var(--sail-accent)'
    case 'schema': return 'var(--sail-ink-faint)'
    case 'invoke': return 'var(--sail-success-ink)'
    case 'upstream.call': return 'var(--sail-success-border)'
    default: return 'var(--sail-accent-border)'
  }
}

interface TimeRange { start: number; end: number }
interface TraceResult { text: string; tone: 'success' | 'warning' | 'danger' | 'neutral' }

export interface WaterfallSpan extends TimeRange {
  id: string
  kind: string
  label: string
  title: string
  result: TraceResult
  failed: boolean
  warning: boolean
  upstream?: TimeRange
}
export interface StepDetail {
  title: string
  duration: number
  offset: number
  result: TraceResult
  fields: { label: string; value: string; mono?: boolean }[]
}

export const GAP_THRESHOLD = 300
export const SLOW_GATEWAY = 300

export type Batch = 'none' | 'first' | 'middle' | 'last'
export type Row = { span: WaterfallSpan; start: number; end: number; after: number; batch: Batch }

/** TraceRows: pause since the previous request (>=300 ms) and batch brackets. */
export function traceRows(spans: WaterfallSpan[]): Row[] {
  const rows: Row[] = []
  let lastEnd = 0
  spans.forEach((span, i) => {
    const row: Row = { span, start: span.start, end: span.end, after: 0, batch: 'none' }
    if (i > 0) {
      const gap = span.start - lastEnd
      if (gap >= GAP_THRESHOLD) row.after = gap
    }
    if (span.end > lastEnd) lastEnd = span.end
    rows.push(row)
  })
  for (let i = 0; i < rows.length;) {
    let j = i + 1
    while (j < rows.length && rows[j].after === 0) j++
    if (j - i > 1) {
      rows[i].batch = 'first'
      rows[j - 1].batch = 'last'
      for (let k = i + 1; k < j - 1; k++) rows[k].batch = 'middle'
    }
    i = j
  }
  return rows
}

/** traceScale: percent of the waterfall width with every out-of-gateway pause cut out. */
export function makeScale(start: number, end: number, rows: Row[]) {
  const cuts = rows.filter((r) => r.after > 0)
  const shown = Math.max(end - start - cuts.reduce((n, r) => n + r.after, 0), 1)
  return {
    shown,
    x(time: number): number {
      let d = time - start
      for (const cut of cuts) {
        const gapStart = cut.start - cut.after
        if (time >= cut.start) d -= cut.after
        else if (time > gapStart) d -= time - gapStart
      }
      return (100 * d) / shown
    },
  }
}

export function gatewayOwn(span: WaterfallSpan) {
  return span.end - span.start - (span.upstream ? span.upstream.end - span.upstream.start : 0)
}

export function splitBar(span: WaterfallSpan) {
  const { upstream, failed } = span
  const total = span.end - span.start
  if (span.kind !== 'invoke' || !upstream || total <= 0) return null
  let base = 'var(--sail-success-border)'
  let solid = 'var(--sail-success-ink)'
  if (failed) { base = 'var(--sail-danger-border)'; solid = 'var(--sail-danger-ink)' }
  else if (gatewayOwn(span) >= SLOW_GATEWAY) base = 'var(--sail-warning-ink)'
  return { base, solid, offset: Math.max((100 * (upstream.start - span.start)) / total, 0), span: (100 * (upstream.end - upstream.start)) / total }
}
