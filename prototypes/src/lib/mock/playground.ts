// Routing playground mock: canned discover / invoke / policy-evaluate answers
// derived from the registry in services.ts. Payload shapes come from the
// OpenAPI types; there is no per-hit score in Selection, so none is invented.
import type { ScenarioId } from './scenario.svelte'
import { servers, tools } from './services'
import type { Schemas, Tool } from './types'

type DiscoverRequest = Schemas['DiscoverRequest']
type DiscoverResult = Schemas['DiscoverResult']
type Selection = Schemas['Selection']
type InvokeRequest = Schemas['InvokeRequest']
type InvokeResult = Schemas['InvokeResult']
type PolicyEvaluateRequest = Schemas['PolicyEvaluateRequest']
type PolicyEvaluateResult = Schemas['PolicyEvaluateResult']
type PolicyTraceStep = Schemas['PolicyTraceStep']
type Repository = Schemas['Repository']

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))

// ---------------------------------------------------------------- repos

const repo = (id: string, name: string): Repository => ({
  id, name, remote_hint: `git@github.com:acme/${id}.git`, created_at: '2026-10-01T08:00:00Z',
  root_paths: [`/Users/dev/work/${id}`], git_common_dirs: [`/Users/dev/work/${id}/.git`],
})

/** Repositories offered by the "仓库" selectors (ids only; first-run / empty have none). */
export function playgroundRepos(s: ScenarioId): Repository[] {
  if (s === 'empty' || s === 'first-run') return []
  return [repo('mcp-gateway', 'mcp-gateway'), repo('billing-web', 'billing-web'), repo('docs-site', 'docs-site')]
}

// Per-repo baseline: services a repository may use ("" = admin, "*" = unbound).
const repoServices: Record<string, string[]> = {
  'mcp-gateway': ['github', 'gh', 'linear', 'notion', 'playwright', 'vercel', 'supabase'],
  'billing-web': ['billing-api', 'github', 'gh', 'vercel'],
  'docs-site': ['github', 'notion', 'vercel'],
}

function repoAllows(repoKey: string, t: Tool): boolean {
  if (repoKey === '') return true
  if (repoKey === '*') return t.read_only
  return (repoServices[repoKey] ?? []).includes(t.server_id)
}

// ---------------------------------------------------------------- eligibility

export type EligibleOpts = { serviceId?: string; repoKey?: string; includeDemo?: boolean }

/** Mirrors pgCountEligibleTools. */
export function eligibleTools(s: ScenarioId, o: EligibleOpts = {}): Tool[] {
  const byId = new Map(servers(s).map((x) => [x.id, x]))
  return tools(s).filter((t) => {
    if (!t.enabled) return false
    const srv = byId.get(t.server_id)
    if (!srv || !srv.enabled || (srv.demo && !o.includeDemo)) return false
    if (o.serviceId && t.server_id !== o.serviceId) return false
    return repoAllows(o.repoKey ?? '', t)
  })
}

/** Enabled tools of enabled, non-demo services (pgPolicyToolOptions). */
export function policyTools(s: ScenarioId): string[] {
  const real = new Set(servers(s).filter((x) => x.enabled && !x.demo).map((x) => x.id))
  return tools(s).filter((t) => t.enabled && real.has(t.server_id)).map((t) => t.id)
}

// ---------------------------------------------------------------- discover

type Canned = { match: RegExp; summary: string; hits: [id: string, reason: string][] }

const canned: Canned[] = [
  {
    match: /billing|报错|错误|error|日志|log/i,
    summary: '这是一次排障任务：先查错误日志，再对照近期部署与指标。',
    hits: [
      ['observability.search_error_logs', '直接搜索 billing 最近的 ERROR 日志与堆栈。'],
      ['observability.get_recent_deployments', '把报错起始时间与近期发布对照，判断是否由发布引入。'],
      ['observability.get_service_metrics', '查看错误率与 P99 延迟，评估影响面。'],
      ['vercel.get_deployment_build_logs', '如果 billing 前端经 Vercel 发布，可查看构建日志。'],
      ['supabase.get_logs', '数据库侧超时可能引发报错，可查看 Postgres 日志。'],
      ['billing-api.list_invoices', '复现请求时可读取发票列表验证接口行为。'],
    ],
  },
  {
    match: /\bpr\b|pull|review|合并|拉取|open prs/i,
    summary: '要找的是未关闭的 Pull Request，只需读取操作。',
    hits: [
      ['github.search_issues', '用 is:pr is:open 搜索我的未关闭 PR。'],
      ['gh.pr_view', '用 gh 查看单个 PR 的状态与 review。'],
      ['github.get_pull_request', '拿到 PR 编号后读取详情、reviewer 与合并状态。'],
    ],
  },
  {
    match: /linear|create.*issue|创建.*(issue|工单)|新建/i,
    summary: '需要在 Linear 中创建 issue，这是写操作。',
    hits: [
      ['linear.create_issue', '在 Linear 工作区创建新的 issue。'],
      ['github.create_issue', '如果要建在 GitHub 仓库而不是 Linear，可用此工具。'],
      ['linear.list_projects', '创建前先确认目标项目。'],
    ],
  },
  {
    match: /负责|owner|归属|团队|team|checkout/i,
    summary: '查询服务归属团队。',
    hits: [
      ['catalog.get_service_owner', '直接返回服务负责人、团队和联系渠道。'],
      ['catalog.list_services', '服务名不确定时先按名称解析。'],
    ],
  },
  {
    match: /部署|deploy|版本|release/i,
    summary: '查看近期部署与版本变更。',
    hits: [
      ['observability.get_recent_deployments', '返回服务近期部署及版本变更。'],
      ['vercel.list_deployments', '列出 Vercel 项目的部署。'],
    ],
  },
]

function lexical(pool: Tool[], intent: string): Tool[] {
  const words = intent.toLowerCase().split(/[\s,，。:：]+/).filter((w) => w.length > 2)
  return pool.filter((t) => words.some((w) => `${t.name} ${t.description}`.toLowerCase().includes(w))).slice(0, 4)
}

function toSelection(t: Tool, reason: string): Selection {
  return { ...t, reason, needs_approval: !t.read_only, tags: t.tags ?? [] } as Selection
}

let seq = 0
const nextId = (p: string) => `${p}_${(++seq).toString(36).padStart(6, '0')}`

export async function discover(s: ScenarioId, req: DiscoverRequest): Promise<DiscoverResult> {
  await sleep(700)
  const intent = req.intent.trim()
  if (/!fail|fail!/i.test(intent)) throw new Error('route model request failed: upstream returned 503 Service Unavailable')
  if (s === 'first-run' && !req.include_demo) {
    throw new Error('routing model is not configured: set a Model ID and API Key under 访问与路由')
  }

  const pool = eligibleTools(s, {
    serviceId: req.services?.[0], repoKey: req.sim_scope?.repo_key, includeDemo: req.include_demo,
  })
  const base = { id: nextId('dsc'), eligible: pool.length, duration_ms: 640 + (intent.length % 7) * 90,
    prompt_tokens: 0, output_tokens: 0, model: s === 'first-run' ? 'demo-router' : 'gpt-5-mini', servers: null }

  if (pool.length === 0) {
    return { ...base, status: 'no_match', summary: '当前范围内没有可路由的已启用工具。', tools: [] }
  }
  if (intent.length < 4) {
    return { ...base, status: 'needs_context', prompt_tokens: 812, output_tokens: 36, summary: '任务描述过短，无法判断目标服务。',
      question: '你想操作哪个服务或仓库？', tools: [] }
  }

  const byId = new Map(pool.map((t) => [t.id, t]))
  const hit = canned.find((c) => c.match.test(intent))
  let sel: Selection[] = hit
    ? hit.hits.flatMap(([id, reason]) => (byId.has(id) ? [toSelection(byId.get(id)!, reason)] : []))
    : lexical(pool, intent).map((t) => toSelection(t, ''))

  if (sel.length === 0) {
    return { ...base, status: 'no_match', prompt_tokens: 1204, output_tokens: 48, summary: '没有找到与该任务相关的工具。', tools: [] }
  }
  sel = sel.slice(0, 5)
  return { ...base, status: 'selected', prompt_tokens: 1180 + sel.length * 120, output_tokens: 60 + sel.length * 28,
    summary: hit?.summary ?? '', tools: sel }
}

// ---------------------------------------------------------------- invoke

const invokeData: Record<string, unknown> = {
  'observability.search_error_logs': { service: 'billing', window: '1h', total: 3, logs: [
    { timestamp: '2026-12-05T09:21:14Z', level: 'ERROR', message: 'upstream timeout after 5000ms calling ledger-svc' },
    { timestamp: '2026-12-05T09:21:09Z', level: 'ERROR', message: 'upstream timeout after 5000ms calling ledger-svc' },
    { timestamp: '2026-12-05T09:18:42Z', level: 'ERROR', message: 'panic: nil pointer in invoice.Finalize' },
  ] },
  'observability.get_recent_deployments': { service: 'billing', deployments: [
    { version: 'v2.14.1', deployed_at: '2026-12-05T08:55:00Z', author: 'li.wei' },
    { version: 'v2.14.0', deployed_at: '2026-12-03T14:02:00Z', author: 'a.chen' },
  ] },
  'catalog.get_service_owner': { service: 'checkout', team: 'Payments', owner: 'zhang.lan', channel: '#payments-oncall' },
  'github.search_issues': { total_count: 2, items: [
    { number: 1287, title: 'feat: policy simulation panel', state: 'open', html_url: 'https://github.com/acme/mcp-gateway/pull/1287' },
    { number: 1279, title: 'fix: clientplugin upgrade', state: 'open', html_url: 'https://github.com/acme/mcp-gateway/pull/1279' },
  ] },
}

export async function invoke(s: ScenarioId, req: InvokeRequest): Promise<InvokeResult> {
  await sleep(550)
  const t = tools(s).find((x) => x.id === req.tool_id)
  if (!t || !t.enabled) throw new Error(`tool ${req.tool_id} not found or disabled`)
  if (req.tool_id === 'billing-api.get_customer' && !('id' in (req.arguments ?? {}))) {
    throw new Error('upstream 400: missing required argument "id"')
  }
  let data: unknown = invokeData[req.tool_id] ?? { ok: true, tool: t.name, echo: req.arguments, items: [] }
  if (req.fields?.length && data && typeof data === 'object') {
    // Field trimming: keep only top-level keys named by the first path segment.
    const keep = new Set(req.fields.map((f) => f.split('.')[0]))
    data = Object.fromEntries(Object.entries(data as Record<string, unknown>).filter(([k]) => keep.has(k)))
  }
  const protocol = servers(s).find((x) => x.id === t.server_id)?.kind ?? 'mcp'
  return { id: nextId('inv'), tool_id: req.tool_id, protocol, duration_ms: 120 + (req.tool_id.length % 9) * 37, data }
}

// ---------------------------------------------------------------- args helpers (schema.go)

/** Port of exampleFromSchema: required keys only. */
export function exampleFromSchema(schema: Record<string, unknown> | null | undefined): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (!schema) return out
  const props = (schema.properties ?? {}) as Record<string, Record<string, unknown> | undefined>
  const req = Array.isArray(schema.required) ? (schema.required as string[]) : []
  for (const key of req) {
    const p = props[key]
    if (!p) { out[key] = ''; continue }
    if (p.default != null) { out[key] = p.default; continue }
    if (Array.isArray(p.examples) && p.examples.length) { out[key] = p.examples[0]; continue }
    if (Array.isArray(p.enum) && p.enum.length) { out[key] = p.enum[0]; continue }
    switch (p.type) {
      case 'integer': case 'number': out[key] = p.minimum ?? 1; break
      case 'boolean': out[key] = false; break
      case 'object': out[key] = {}; break
      case 'array': out[key] = []; break
      default: out[key] = ''
    }
  }
  return out
}

/** Port of initialArgsForTool. */
export function initialArgsForTool(t: Pick<Tool, 'example' | 'input_schema'>): string {
  const ex = t.example as Record<string, unknown> | null | undefined
  if (ex && Object.keys(ex).length) return JSON.stringify(ex, null, 2)
  const sc = t.input_schema as Record<string, unknown> | null
  if (sc && Object.keys(sc).length) return JSON.stringify(exampleFromSchema(sc), null, 2)
  return '{}'
}

// ---------------------------------------------------------------- policy evaluate

const pass = (stage: string): PolicyTraceStep => ({ stage, matched: false })

/** Canned engine: availability -> deny -> baseline -> approve -> allow. */
export async function evaluatePolicy(s: ScenarioId, req: PolicyEvaluateRequest): Promise<PolicyEvaluateResult> {
  await sleep(350)
  const t = tools(s).find((x) => x.id === req.tool_id)
  const repoKey = req.repo_id ?? ''
  if (!t) throw new Error(`tool ${req.tool_id} not found`)

  const stop = (trace: PolicyTraceStep[], step: PolicyTraceStep): PolicyEvaluateResult =>
    ({ effect: step.effect ?? 'allow', rule_id: step.rule_id ?? '', reason: step.reason, trace: [...trace, step] })

  if (!t.enabled) {
    return stop([], { stage: 'availability', matched: true, effect: 'deny', reason: 'tool is disabled' })
  }
  const trace: PolicyTraceStep[] = [pass('availability')]

  if (t.id === 'billing-api.create_refund' || (repoKey === 'billing-web' && /^(github)\.(create|merge)/.test(t.id))) {
    return stop(trace, { stage: 'deny', matched: true, effect: 'deny', rule_id: 'rule-deny-money-writes', reason: '资金与发布类写操作被显式禁止' })
  }
  trace.push(pass('deny'))

  if (repoKey === '*' && !t.read_only) {
    return stop(trace, { stage: 'baseline', matched: true, effect: 'deny', reason: '未绑定仓库只允许只读工具' })
  }
  if (repoKey && repoKey !== '*' && !(repoServices[repoKey] ?? []).includes(t.server_id)) {
    return stop(trace, { stage: 'baseline', matched: true, effect: 'deny', reason: `仓库 ${repoKey} 的基线未授权服务 ${t.server_id}` })
  }
  trace.push(pass('baseline'))

  if (!t.read_only) {
    return stop(trace, { stage: 'approve', matched: true, effect: 'approve', rule_id: 'rule-approve-writes', reason: '写操作需要人工审批' })
  }
  trace.push(pass('approve'))

  return stop(trace, { stage: 'allow', matched: true, effect: 'allow', reason: repoKey ? '仓库基线允许只读工具' : '管理员全量' })
}
