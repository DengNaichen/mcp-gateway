// Overview helpers: overview.go snapshot, activity.go ovFormatLogSummary, drawers.go labels, protocol.go.
import { t } from '@mcp-gateway/ui/core/i18n'
import { cleanDescriptionSummary } from '@mcp-gateway/ui/core/description'
import type { Event, Server, Tool } from '$data/types'
import { agentName, isErrorStatus, isUnmatchedStatus, type ParsedDetail } from '../logs/parse'

/** serverProtocolLabel (inspector / detail drawer). */
export function protocolLabel(s: Server): string {
  if (s.kind === 'http') return 'HTTP API'
  if (s.transport === 'stdio') return 'MCP · stdio'
  return 'MCP · HTTP'
}

/** Compact transport label for overview rows without repeating the MCP prefix. */
export function transportLabel(s: Server): string {
  if (s.kind === 'http') return 'HTTP API'
  if (s.transport === 'stdio') return 'stdio'
  return 'HTTP'
}

/** countServerTools: total / open / open-and-write. */
export function countTools(list: Tool[]): { total: number; open: number; openWrite: number } {
  let total = 0, open = 0, openWrite = 0
  for (const x of list) {
    total++
    if (x.enabled) {
      open++
      if (!x.read_only) openWrite++
    }
  }
  return { total, open, openWrite }
}

const base = (p: string) => p.replace(/\/+$/, '').split('/').pop() ?? ''

/** Structured metadata parts for overview recent log rows. */
export function logSummaryParts(ev: Event, parsed: ParsedDetail): string[] {
  const parts: string[] = []
  const sc = parsed.scope
  if (sc) {
    const agentLbl = agentName(sc.agent) || t('overview.detail.client')
    const repoLbl = sc.repoName || (sc.root ? base(sc.root) : '')
    if (agentLbl) parts.push(agentLbl)
    if (repoLbl) parts.push(repoLbl)
  }
  let outcome = ''
  if (isErrorStatus(ev.status)) {
    outcome = parsed.error ? cleanDescriptionSummary(parsed.error) : ''
    if (!outcome) outcome = t('overview.event.call_failed')
  } else if (ev.status === 'selected') {
    if (ev.kind === 'discover') outcome = t('overview.event.tools_matched', parsed.tools.length)
    else if (parts.length === 0) outcome = t('overview.event.executed')
  } else if (ev.status === 'success') {
    if (parts.length === 0) outcome = t('overview.event.executed')
  } else if (ev.status === 'observed') {
    outcome = t('overview.detail.kind_agent')
  } else if (ev.status === 'pending') {
    outcome = t('overview.event.pending_approval')
  } else if (ev.status === 'needs_context') outcome = t('overview.event.needs_context')
  else if (ev.status === 'no_match') outcome = t('overview.event.no_match')
  else outcome = ev.status
  if (outcome) parts.push(outcome)
  return parts
}

/** ovLogStatusAndKindLabels. */
export function statusAndKind(ev: Event): { stText: string; kindText: string } {
  let stText = t('overview.detail.status_matched')
  if (isErrorStatus(ev.status)) stText = t('overview.event.call_failed')
  else if (isUnmatchedStatus(ev.status)) stText = t('overview.event.no_match')
  let kindText = t('overview.detail.kind_tool')
  if (ev.kind === 'discover') kindText = t('overview.detail.kind_discover')
  else if (ev.kind === 'agent' || ev.kind === 'agent_tool') kindText = t('overview.detail.kind_agent')
  return { stText, kindText }
}

export const pad2 = (n: number) => String(n).padStart(2, '0')

/** Compact timestamp for overview rows: HH:mm today, MM-DD HH:mm on earlier days. */
export function formatRecentTime(iso: string | undefined, nowMs: number): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const ref = new Date(nowMs)
  const sameDay = d.getFullYear() === ref.getFullYear() && d.getMonth() === ref.getMonth() && d.getDate() === ref.getDate()
  const hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`
  return sameDay ? hm : `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`
}

/** ovFormatPulseBucket. */
export function formatPulseBucket(b: { start: string; end: string; total: number; error: number }): string {
  const hm = (iso: string) => { const d = new Date(iso); return `${pad2(d.getHours())}:${pad2(d.getMinutes())}` }
  const slot = `${hm(b.start)}–${hm(b.end)}`
  if (b.total === 0) return slot + t('overview.pulse.bucket_no_requests')
  if (b.error > 0) return t('overview.pulse.bucket_stats', slot, b.total, Math.max(0, b.total - b.error), b.error)
  return t('overview.pulse.bucket_all_ok', slot, b.total)
}
