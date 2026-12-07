
import { t } from '@mcp-gateway/ui/core/i18n'
import type { Approval, Event, Repository, Tool } from '$data/types'

export const isErrorStatus = (status: string) => status === 'error' || status === 'failed'
export const isUnmatchedStatus = (status: string) => status === 'no_match' || status === 'needs_context'

/** LogsStatusDotColor as a CSS color. */
export function statusDotColor(status: string): string {
  if (isErrorStatus(status)) return 'var(--sail-danger-ink)'
  if (isUnmatchedStatus(status)) return 'var(--sail-warning-ink)'
  return 'var(--sail-success-ink)'
}

/** logsRowDotColor: policy decisions override the execution status dot. */
export function rowDotColor(ev: Event): string {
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

const agentNames: Record<string, string> = {
  codex: 'Codex CLI', claude: 'Claude Code', cursor: 'Cursor', opencode: 'OpenCode v2', pi: 'Pi', antigravity: 'Antigravity', gemini: 'Gemini for Mac',
}
/** clientconfig.ClientDisplayName / app.AgentDisplayName. */
export function agentName(id: string): string {
  if (!id || id === '*') return ''
  return agentNames[id] ?? id
}

/** CliCommandSummary: "gh.pr.view" on service "gh" -> "gh pr view". */
export function cliCommandSummary(serviceId: string, action: string): string {
  action = action.trim()
  if (!action) return ''
  const prefix = `${serviceId}.`
  if (!serviceId || !action.startsWith(prefix)) return action
  return 'gh ' + action.slice(prefix.length).replaceAll('.', ' ')
}

export function cliCommand(ev: Event): string {
  if (ev.protocol !== 'cli') return ''
  return cliCommandSummary(ev.service_id ?? '', ev.action || ev.title)
}

export function hasAuditMeta(ev: Event): boolean {
  return Boolean(ev.protocol || ev.decision || ev.rule_id || ev.service_id || ev.action || ev.approval_id || ev.skill_id)
}

type Obj = Record<string, unknown>
const asObj = (v: unknown): Obj | null => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Obj) : null)
const str = (m: Obj, k: string) => (typeof m[k] === 'string' ? (m[k] as string).trim() : '')
const num = (v: unknown) => (typeof v === 'number' ? v : undefined)

/** logsSkillTrust: trust level recorded with a declared skill_id. */
export function skillTrust(ev: Event): string {
  if (!ev.skill_id) return ''
  const d = asObj(ev.detail)
  return d ? str(d, 'skill_trust') : ''
}

export type MatchedTool = {
  id: string; name: string; serverId: string; description: string; reason: string; readOnly: boolean; hasReadOnly: boolean
}
export type ParsedScope = {
  agent: string; repoId: string; repoName: string; kind: string; root: string; gitCommonDir: string; remoteHint: string; matchedRule: string; status: string
}
export type ParsedDetail = {
  model: string; summary: string; question: string; error: string
  eligible?: number; promptTokens?: number; outputTokens?: number
  servers: string[]; tools: MatchedTool[]; toolId: string; fields: string[]
  client: string; method: string; agentToolName: string
  scope: ParsedScope | null
  detailJson: string; fullEventJson: string
}

const list = (m: Obj, k: string): string[] =>
  Array.isArray(m[k]) ? (m[k] as unknown[]).filter((x): x is string => typeof x === 'string' && x.trim() !== '').map((x) => x.trim()) : []

function sortKeys(v: Obj): Obj {
  return Object.fromEntries(Object.keys(v).sort().map((k) => [k, v[k]]))
}

function parseTool(raw: unknown, byId: Map<string, Tool>): MatchedTool | null {
  const m = typeof raw === 'string' ? { id: raw } : asObj(raw)
  if (!m) return null
  const mt: MatchedTool = {
    id: str(m, 'id') || str(m, 'tool_id'), name: str(m, 'name'), serverId: str(m, 'server_id'),
    description: str(m, 'description'), reason: str(m, 'reason'), readOnly: false, hasReadOnly: false,
  }
  if (typeof m.read_only === 'boolean') { mt.readOnly = m.read_only; mt.hasReadOnly = true }
  const reg = byId.get(mt.id)
  if (reg) {
    mt.name ||= reg.name
    mt.serverId ||= reg.server_id
    mt.description ||= reg.description
    if (!mt.hasReadOnly) { mt.readOnly = reg.read_only; mt.hasReadOnly = true }
  } else if (!mt.serverId && mt.id.includes('.')) {
    const [a, ...rest] = mt.id.split('.')
    mt.serverId = a
    mt.name ||= rest.join('.')
  }
  if (!mt.name && typeof raw === 'string') mt.name = mt.id
  return mt.id || mt.name ? mt : null
}

const searchTextCache = new WeakMap<Event, string>()

/** Cached lowercase search haystack for an audit event. */
export function eventSearchText(ev: Event): string {
  let hit = searchTextCache.get(ev)
  if (hit !== undefined) return hit
  hit = [
    ev.id, ev.title, ev.kind, ev.status, ev.protocol, ev.decision, ev.action,
    ev.rule_id, ev.approval_id, ev.service_id, ev.repo_id, ev.skill_id,
    ev.detail === undefined ? '' : JSON.stringify(ev.detail),
  ].join(' ').toLowerCase()
  searchTextCache.set(ev, hit)
  return hit
}

/** LogsParseEventDetail. */
export function parseEventDetail(ev: Event, byId: Map<string, Tool>): ParsedDetail {
  let cachedDetailJson: string | undefined
  let cachedFullEventJson: string | undefined
  const out: ParsedDetail = {
    model: '', summary: '', question: '', error: '', servers: [], tools: [], toolId: '', fields: [],
    client: '', method: '', agentToolName: '', scope: null,
    get detailJson() {
      if (cachedDetailJson === undefined) {
        cachedDetailJson = ev.detail === undefined || ev.detail === null ? '{}' : JSON.stringify(ev.detail, null, 2)
      }
      return cachedDetailJson
    },
    get fullEventJson() {
      if (cachedFullEventJson === undefined) {
        const env: Obj = {
          id: ev.id, time: ev.time, kind: ev.kind, status: ev.status, title: ev.title, duration_ms: ev.duration_ms,
        }
        for (const k of ['repo_id', 'service_id', 'protocol', 'action', 'decision', 'rule_id', 'approval_id', 'skill_id'] as const) {
          if (ev[k]) env[k] = ev[k]
        }
        if (ev.detail !== undefined && ev.detail !== null) env.detail = ev.detail
        cachedFullEventJson = JSON.stringify(sortKeys(env), null, 2)
      }
      return cachedFullEventJson
    },
  }

  const m = asObj(ev.detail)
  if (!m) return out
  out.model = str(m, 'model')
  out.summary = str(m, 'summary')
  out.question = str(m, 'question')
  if (m.error !== undefined && m.error !== null) {
    const e = String(m.error).trim()
    if (e) out.error = e
  }
  out.eligible = num(m.eligible)
  out.promptTokens = num(m.prompt_tokens)
  out.outputTokens = num(m.output_tokens)
  out.toolId = str(m, 'tool_id')
  out.client = str(m, 'client')
  out.method = str(m, 'method')
  out.agentToolName = str(m, 'tool')
  out.servers = list(m, 'servers')
  out.fields = list(m, 'fields')
  const sc = asObj(m.scope)
  if (sc && Object.keys(sc).length) {
    const p: ParsedScope = {
      agent: str(sc, 'agent'), repoId: str(sc, 'repo_id'), repoName: str(sc, 'repo_name'), kind: str(sc, 'kind'),
      root: str(sc, 'root') || str(sc, 'cwd'), gitCommonDir: str(sc, 'git_common_dir'), remoteHint: str(sc, 'remote_hint'),
      matchedRule: str(sc, 'matched_rule'), status: str(sc, 'status') || str(sc, 'context_status'),
    }
    if (p.agent || p.repoId || p.repoName || p.root || p.matchedRule || p.status) out.scope = p
  }
  if (Array.isArray(m.tools)) out.tools = m.tools.flatMap((x) => parseTool(x, byId) ?? [])
  return out
}

function hasPathPrefix(target: string, anchor: string): boolean {
  const norm = (p: string) => p.trim().replace(/\/+$/, '')
  const a = norm(anchor), tt = norm(target)
  return !!a && !!tt && (tt === a || tt.startsWith(a + '/'))
}

/** LogsMatchedBoundRepo (id, then git common dir, then longest root prefix). */
export function matchedBoundRepo(repos: Repository[], sc: ParsedScope): Repository | null {
  if (sc.repoId && sc.repoId !== '*') {
    const hit = repos.find((r) => r.id === sc.repoId)
    if (hit) return hit
  }
  if (sc.gitCommonDir) {
    const hit = repos.find((r) => (r.git_common_dirs ?? []).includes(sc.gitCommonDir))
    if (hit) return hit
  }
  let best: Repository | null = null
  let bestLen = -1
  for (const r of repos) for (const rp of r.root_paths ?? []) {
    if (hasPathPrefix(sc.root, rp) && rp.length > bestLen) { best = r; bestLen = rp.length }
  }
  return best
}

// ------------------------------------------------------------ approvals

export const APPROVAL_PENDING = 'pending'

function deadline(a: Approval): number | null {
  const raw = a.status === 'pending' ? a.pending_expires_at : a.status === 'approved' ? a.expires_at : ''
  const ms = raw ? Date.parse(raw) : NaN
  return Number.isNaN(ms) ? null : ms
}

export function approvalExpired(a: Approval, now: number): boolean {
  if (a.status === 'expired') return true
  const d = deadline(a)
  return d !== null && now >= d
}

/** ApprovalTTLLabel: "剩余 4m 12s" or "已过期". */
export function approvalTTLLabel(a: Approval, now: number): string {
  if (approvalExpired(a, now)) return t('approval.expired')
  const d = deadline(a)
  if (d === null) return ''
  const left = Math.round((d - now) / 1000)
  const span = left >= 3600 ? `${Math.floor(left / 3600)}h ${Math.floor(left / 60) % 60}m`
    : left >= 60 ? `${Math.floor(left / 60)}m ${left % 60}s` : `${left}s`
  return t('approval.ttl-left', span)
}

/** ApprovalSourceLine: agent / repo / service / action. */
export function approvalSourceLine(a: Approval): string {
  const parts: string[] = []
  if (a.agent) parts.push(a.agent)
  parts.push(a.repo_name || a.repo_id || t('policy.repo-unbound'))
  for (const p of [a.service_id, a.action]) if (p) parts.push(p)
  return parts.join(' / ')
}

/** ApprovalBlock: why the operator cannot decide; "" means buttons are live. */
export function approvalBlock(a: Approval, now: number): string {
  if (a.status !== APPROVAL_PENDING) return t('approval.block-decided', a.status)
  if (approvalExpired(a, now)) return t('approval.block-expired')
  return ''
}

export function replayRepoKey(repos: Repository[], scope: ParsedScope | undefined | null): string {
  if (!scope) return ''
  const bound = matchedBoundRepo(repos, scope)
  if (bound) return bound.id
  if (scope.repoId && scope.repoId !== '*') return scope.repoId
  return scope.repoId === '*' || scope.root || scope.agent ? '*' : ''
}
