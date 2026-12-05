// Pure port of catalog/model.go (filtering, sorting, pagination) and
// app.ToolMatchesApproveRule / CliCommandSummary.
import type { Server, Tool } from '$lib/mock/types'
import type { PolicyRule } from '$lib/mock/catalog'

export const PAGE_SIZE = 40

export type Filters = {
  query: string
  serverFilter: string
  statusIdx: number // 0 all, 1 enabled, 2 disabled
  accessIdx: number // 0 all, 1 ro, 2 rw
  sortIdx: number // 0 hits, 1 name
  showDemo: boolean
}

export function matchesTool(t: Tool, srv: Server | undefined, q: string, f: Filters): boolean {
  if (!f.showDemo && srv?.demo) return false
  if (f.serverFilter !== 'all' && t.server_id !== f.serverFilter) return false
  if (f.statusIdx === 1 && !t.enabled) return false
  if (f.statusIdx === 2 && t.enabled) return false
  if (f.accessIdx === 1 && !t.read_only) return false
  if (f.accessIdx === 2 && t.read_only) return false
  if (q === '') return true
  const hay = [t.id, t.name, t.description, t.server_id, srv?.name ?? '', (t.tags ?? []).join(' '), t.method ?? '', t.path ?? ''].join(' ').toLowerCase()
  return hay.includes(q)
}

export function filterAndSort(tools: Tool[], byId: Map<string, Server>, hits: Record<string, number>, f: Filters): Tool[] {
  const q = f.query.trim().toLowerCase()
  const out = tools.filter((t) => matchesTool(t, byId.get(t.server_id), q, f))
  out.sort((a, b) => {
    if (f.sortIdx === 0) {
      const ha = hits[a.id] ?? 0
      const hb = hits[b.id] ?? 0
      if (ha !== hb) return hb - ha
      if (a.enabled !== b.enabled) return a.enabled ? -1 : 1
    }
    const an = a.name.toLowerCase()
    const bn = b.name.toLowerCase()
    if (an !== bn) return an < bn ? -1 : 1
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0
  })
  return out
}

export function toolMatchesApproveRule(t: Tool, rules: PolicyRule[]): boolean {
  return rules.some((r) => {
    if (!r.enabled || r.effect !== 'approve') return false
    if (r.service_id !== '*' && r.service_id !== t.server_id) return false
    if (r.tool_ids?.length && !r.tool_ids.includes(t.id)) return false
    return r.access === '*' || (r.access === 'ro' && t.read_only) || (r.access === 'rw' && !t.read_only)
  })
}

export function cliCommandSummary(serviceId: string, action: string): string {
  action = action.trim()
  if (!action) return ''
  if (!serviceId || !action.startsWith(serviceId + '.')) return action
  return 'gh ' + action.slice(serviceId.length + 1).replaceAll('.', ' ')
}

export function splitCSV(raw: string): string[] {
  const out: string[] = []
  for (const p of raw.split(/[,，]/)) {
    const v = p.trim()
    if (v && !out.includes(v)) out.push(v)
  }
  return out
}
