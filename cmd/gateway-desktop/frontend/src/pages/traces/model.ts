import { fmtMs, type StepDetail, type WaterfallSpan } from '@mcp-gateway/ui/views/traces'

import { t } from '@mcp-gateway/ui/core/i18n'
import type { Event } from '$data/types'
import { agentName } from '../logs/parse'
import { isErrorStatus, isUnmatchedStatus } from '@mcp-gateway/ui/views/logs'

export type TraceSpan = {
  span_id: string; parent_span_id: string; name: string; start: number; end: number; error: boolean; attributes: Record<string, unknown>
}
export type TraceRequest = {
  event: Event
  trace: { trace_id: string; group: string; root: TraceSpan; steps: TraceSpan[] }
  scope: { agent: string; repo: string }
  error: string
  question: string
  model: string
  promptTokens: number
  tools: { id: string; serverId: string }[]
}

type Obj = Record<string, unknown>
const obj = (v: unknown): Obj => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Obj) : {})
const s = (v: unknown) => (typeof v === 'string' ? v : '')

function span(v: unknown): TraceSpan {
  const o = obj(v)
  return {
    span_id: s(o.span_id), parent_span_id: s(o.parent_span_id), name: s(o.name),
    start: Date.parse(s(o.start)), end: Date.parse(s(o.end)), error: o.error === true, attributes: obj(o.attributes),
  }
}

/** ReadTraceRequest: the event must carry a root span with a valid time range. */
export function readTraceRequest(event: Event): TraceRequest | null {
  const d = obj(event.detail)
  const tr = obj(d.trace)
  const root = span(tr.root)
  if (!root.span_id || Number.isNaN(root.start) || Number.isNaN(root.end) || root.end < root.start) return null
  const sc = obj(d.scope)
  return {
    event,
    trace: { trace_id: s(tr.trace_id), group: s(tr.group), root, steps: Array.isArray(tr.steps) ? tr.steps.map(span) : [] },
    scope: { agent: s(sc.agent), repo: s(sc.repo_name) },
    error: s(d.error), question: s(d.question), model: s(d.model),
    promptTokens: typeof d.prompt_tokens === 'number' ? d.prompt_tokens : 0,
    tools: Array.isArray(d.tools) ? d.tools.map((x) => ({ id: s(obj(x).id), serverId: s(obj(x).server_id) || s(obj(x).id).split('.')[0] })) : [],
  }
}

/** agent prefers the client named by the verified scope token (root attribute). */
export const reqAgent = (r: TraceRequest) => s(r.trace.root.attributes['gateway.agent']) || r.scope.agent

export function traceVerb(kind: string): string {
  switch (kind) {
    case 'discover': return t('ops.verb-discover')
    case 'schema': return t('ops.verb-schema')
    case 'invoke': return t('ops.verb-invoke')
    case 'agent': case 'agent_tool': return t('ops.verb-connect')
    default: return kind
  }
}

export type TaskState = 'done' | 'failed' | 'no_tool' | 'pending' | 'not_run'

export type TraceTask = {
  id: string; turn: string; title: string; agent: string; repo: string
  index: number; of: number
  requests: TraceRequest[]
  start: number; end: number; firstSuccess: number
  discover: number; schema: number; invoke: number; errors: number
  state: TaskState
  pendingApprovalId: string
}

// ---- tracetask.Split

type Step = { kind: string; service: string; selected: string[] }

export function splitTasks(steps: Step[]): number[] {
  const starts: number[] = []
  let invoked = false
  const seen = new Set<string>()
  steps.forEach((step, i) => {
    let cut = i === 0
    if (step.kind === 'discover') cut = cut || invoked
    else if (step.kind === 'invoke') cut = cut || (step.service !== '' && !seen.has(step.service))
    if (cut) { starts.push(i); invoked = false }
    if (step.kind === 'discover') for (const id of step.selected) seen.add(id)
    else if (step.kind === 'invoke') { invoked = true; if (step.service) seen.add(step.service) }
  })
  return starts
}

const isMeta = (kind: string) => kind === 'discover' || kind === 'schema' || kind === 'invoke'

function newTask(group: string, turn: TraceRequest[], start: number, end: number): TraceTask {
  const reqs = turn.slice(start, end)
  const first = reqs[0]
  const task: TraceTask = {
    id: `${group}/${first.trace.root.span_id}`, turn: group, title: '', agent: reqAgent(first), repo: first.scope.repo,
    index: 0, of: 0, requests: reqs, start: first.trace.root.start, end: 0, firstSuccess: 0,
    discover: 0, schema: 0, invoke: 0, errors: 0, state: 'not_run', pendingApprovalId: '',
  }
  let pending = false
  reqs.forEach((req, i) => {
    const root = req.trace.root
    if (root.end > task.end) task.end = root.end
    if (isErrorStatus(req.event.status)) task.errors++
    switch (req.event.kind) {
      case 'discover':
        task.discover++
        if (!task.title) task.title = req.event.title.trim()
        break
      case 'schema': task.schema++; break
      case 'invoke':
        task.invoke++
        if (req.event.status === 'success' && (task.firstSuccess === 0 || root.end < task.firstSuccess)) task.firstSuccess = root.end
        if (req.event.status === 'pending' && !turn.slice(start + i + 1).some((later) =>
          later.event.kind === 'invoke' && later.event.status === 'success' && later.event.title === req.event.title
          && (!req.event.approval_id || later.event.approval_id === req.event.approval_id))) {
          pending = true
          task.pendingApprovalId = req.event.approval_id ?? ''
        }
    }
  })
  if (!task.title) task.title = `${traceVerb(first.event.kind)} ${first.event.title}`
  const last = reqs[reqs.length - 1].event
  if (task.firstSuccess !== 0) task.state = 'done'
  else if (pending) task.state = 'pending'
  else if (task.discover === reqs.length && isUnmatchedStatus(last.status)) task.state = 'no_tool'
  else if (task.errors > 0) task.state = 'failed'
  else task.state = 'not_run'
  return task
}

/** BuildTraceTasks: group by turn, cut into tasks, count requests with no turn id. */
export function buildTraceTasks(events: Event[]): { tasks: TraceTask[]; ungrouped: number } {
  const groups = new Map<string, TraceRequest[]>()
  let ungrouped = 0
  for (const ev of events) {
    const req = readTraceRequest(ev)
    if (!req || !isMeta(ev.kind)) continue
    if (!req.trace.group) { ungrouped++; continue }
    let list = groups.get(req.trace.group)
    if (!list) {
      list = []
      groups.set(req.trace.group, list)
    }
    list.push(req)
  }
  const tasks: TraceTask[] = []
  for (const [group, reqs] of groups) {
    reqs.sort((a, b) => a.trace.root.start - b.trace.root.start || (a.event.id < b.event.id ? -1 : a.event.id > b.event.id ? 1 : 0))
    const steps = reqs.map((r) => ({ kind: r.event.kind, service: r.event.service_id ?? '', selected: r.tools.map((x) => x.serverId) }))
    const starts = splitTasks(steps)
    starts.forEach((st, i) => {
      const task = newTask(group, reqs, st, i + 1 < starts.length ? starts[i + 1] : reqs.length)
      task.index = i + 1
      task.of = starts.length
      tasks.push(task)
    })
  }
  tasks.sort((a, b) => b.end - a.end || (a.id < b.id ? -1 : 1))
  return { tasks, ungrouped }
}

const cache = new WeakMap<Event[], ReturnType<typeof buildTraceTasks>>()
export function tasksOf(events: Event[]) {
  let hit = cache.get(events)
  if (!hit) { hit = buildTraceTasks(events); cache.set(events, hit) }
  return hit
}

const mergedCache = new WeakMap<Event[], WeakMap<Event[], ReturnType<typeof buildTraceTasks>>>()
export function tasksOfMerged(local: Event[], remote: Event[]): ReturnType<typeof buildTraceTasks> {
  if (remote.length === 0) return tasksOf(local)
  if (local.length === 0) return tasksOf(remote)
  let byRemote = mergedCache.get(local)
  if (!byRemote) {
    byRemote = new WeakMap()
    mergedCache.set(local, byRemote)
  }
  let hit = byRemote.get(remote)
  if (hit) return hit
  const seen = new Set<string>()
  const combined: Event[] = []
  for (const row of local) {
    seen.add(row.id)
    combined.push(row)
  }
  for (const row of remote) {
    if (!seen.has(row.id)) combined.push(row)
  }
  hit = buildTraceTasks(combined)
  byRemote.set(remote, hit)
  return hit
}

export function taskForRequest(tasks: TraceTask[], group: string, spanId: string): number {
  return tasks.findIndex((task) => task.turn === group && task.requests.some((r) => r.trace.root.span_id === spanId))
}

export const hasTrace = (events: Event[], group: string, spanId: string) => taskForRequest(tasksOf(events).tasks, group, spanId) >= 0

/** selectTask: land on the first failing / unmatched step, else the first. */
export function defaultSpan(task: TraceTask): string {
  const hit = task.requests.find((r) => isErrorStatus(r.event.status) || isUnmatchedStatus(r.event.status))
  return (hit ?? task.requests[0]).trace.root.span_id
}

export const clientName = (agent: string) => agentName(agent)

export function stateLabel(state: TaskState): string {
  return t('ops.trace-state-' + state.replaceAll('_', '-'))
}

export type Tone = 'success' | 'warning' | 'danger' | 'neutral'
export function stateTone(state: TaskState): { dot: string; tone: Tone } {
  switch (state) {
    case 'failed': return { dot: 'var(--sail-danger-ink)', tone: 'danger' }
    case 'no_tool': case 'pending': return { dot: 'var(--sail-warning-ink)', tone: 'warning' }
    case 'not_run': return { dot: 'var(--sail-ink-faint)', tone: 'neutral' }
    default: return { dot: 'var(--sail-success-ink)', tone: 'success' }
  }
}

export function spanName(name: string): string {
  switch (name) {
    case 'routing.select_services': return t('ops.trace-service-selection')
    case 'routing.score_tools': return t('ops.trace-tool-scoring')
    case 'routing.bm25': return t('ops.trace-bm25')
    case 'routing.refine': return t('ops.trace-refine')
    case 'upstream.call': return t('ops.trace-upstream')
    default: return name
  }
}

export const upstreamOf = (r: TraceRequest) => r.trace.steps.find((x) => x.name === 'upstream.call')

/** result: what the gateway saw for one request, never more. */
export function resultOf(r: TraceRequest): { text: string; tone: Tone } {
  const ev = r.event
  if (ev.decision === 'deny') return { text: t('ops.trace-result-denied', ev.rule_id ?? ''), tone: 'danger' }
  if (ev.status === 'pending') return { text: t('ops.trace-result-pending', ev.rule_id ?? ''), tone: 'warning' }
  if (isErrorStatus(ev.status)) {
    let msg = r.error || t('ops.status-error')
    if (ev.kind === 'invoke' && !upstreamOf(r)) msg += t('ops.trace-result-not-sent')
    return { text: msg, tone: 'danger' }
  }
  if (ev.status === 'needs_context') return { text: t('ops.trace-result-needs-context', r.question), tone: 'warning' }
  if (ev.status === 'no_match') return { text: t('ops.trace-result-no-match'), tone: 'warning' }
  if (ev.kind === 'discover') {
    const ids = r.tools.map((x) => x.id)
    return { text: t('ops.trace-result-selected', ids.length, ids.join(', ')), tone: 'success' }
  }
  return { text: t('ops.trace-result-ok'), tone: 'success' }
}

export function waterfallSpan(req: TraceRequest): WaterfallSpan {
  const root = req.trace.root
  const ev = req.event
  return {
    id: root.span_id, start: root.start, end: root.end, kind: ev.kind,
    label: traceVerb(ev.kind), title: ev.title, result: resultOf(req),
    failed: root.error || isErrorStatus(ev.status), warning: isUnmatchedStatus(ev.status) || ev.status === 'pending',
    upstream: upstreamOf(req),
  }
}

export function stepDetail(req: TraceRequest, start: number): StepDetail {
  const root = req.trace.root
  const ev = req.event
  const upstream = upstreamOf(req)
  const callId = root.attributes['gen_ai.tool.call.id']
  const fields = req.trace.steps.filter(sp => sp.name.startsWith('routing.')).map(sp => ({
    label: spanName(sp.name), value: `${sp.attributes['gateway.candidates']} → ${sp.attributes['gateway.selected']} · ${fmtMs(sp.end - sp.start)}`, mono: true,
  }))
  function add(key: string, value: string | undefined, mono = true) {
    if (value) fields.push({ label: t(key), value, mono })
  }
  add('ops.routing-model', req.model)
  if (req.promptTokens > 0) add('ops.trace-input-tokens', String(req.promptTokens))
  if (ev.service_id) add('ops.trace-service', `${ev.service_id} · ${ev.protocol ?? ''}`.trim())
  if (ev.decision) add('ops.trace-decision', t('ops.decision-' + ev.decision), false)
  add('ops.trace-rule', ev.rule_id)
  add('ops.trace-approval', ev.approval_id)
  if (upstream) add('ops.trace-upstream', fmtMs(upstream.end - upstream.start))
  if (callId !== undefined) add('ops.trace-call-id', String(callId))
  return { title: `${traceVerb(ev.kind)} · ${ev.title}`, duration: root.end - root.start, offset: root.start - start, result: resultOf(req), fields }
}
