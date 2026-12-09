// Activity event stream shared by Audit log, Call traces and Overview.
// Shapes follow what the desktop reads: Event.detail carries the trace
// (root span + steps), the verified scope and routing facts
// (cmd/gateway-desktop/internal/{app/logs.go,traces/traces.go}); contract in
// docs/design/call-flow-and-tracing.md. Turn grouping is not mocked: pages
// group by detail.trace.group with the same tracetask.Split rules as Go.
import type { ScenarioId } from './scenario.svelte'
import type { Approval, Event, Schemas } from './types'
import { minutesAgo, servers, tools } from './services'
import { repos } from './scopes'

/** The mock clock. Approval TTLs and "now" labels are computed against it. */
export const mockNow = Date.parse(minutesAgo(0))

type Repo = { id: string; name: string; root: string; gitDir: string }

/** Event-side view of a repository owned by scopes.ts. */
const ref = (r: Schemas['Repository']): Repo => ({
  id: r.id, name: r.name, root: r.root_paths?.[0] ?? '', gitDir: r.git_common_dirs?.[0] ?? '',
})
const mcpgw = ref(repos.gateway)
const billingWeb = ref(repos.billing)
const dirtyRepo = ref(repos.long)
/** Not bound to any repository rule (event.repo_id is empty). */
const scratch: Repo = { id: '', name: 'notes', root: '/Users/dev/scratch/notes', gitDir: '/Users/dev/scratch/notes/.git' }

// ---------------------------------------------------------------- builder

type Sel = { id: string; reason?: string }
type Spec = {
  kind: 'discover' | 'schema' | 'invoke'
  title: string
  /** ms since the previous request ended; first step ignores it. Default 1500. */
  gap?: number
  dur: number
  status?: string
  protocol?: 'mcp' | 'http' | 'cli'
  action?: string
  /** [offset from request start, duration] of the upstream.call span. */
  up?: [number, number]
  /** Discover routing spans: model (hierarchical) or local bm25. */
  routing?: 'model' | 'bm25'
  selected?: Sel[]
  decision?: 'allow' | 'approve' | 'deny'
  rule?: string
  approval?: string
  error?: string
  question?: string
  skill?: { id: string; trust: string }
  fields?: string[]
  /** Trace has no turn group (client sent no turn id). */
  ungrouped?: boolean
  summary?: string
}
type ApprovalDef = Partial<Approval> & { summary: string; args_redacted: string }
type Turn = {
  group: string
  agent: string
  repo: Repo
  /** Minutes before the mock clock when the first request starts. */
  startMin: number
  steps: Spec[]
  approvals?: Record<string, ApprovalDef>
}

const iso = (ms: number) => new Date(ms).toISOString()
const serviceOf = (toolId: string) => toolId.split('.')[0]
const clientName = (agent: string) => (agent === 'claude' ? 'claude-code' : agent === 'codex' ? 'codex-cli' : agent)
const pretty = (v: unknown) => JSON.stringify(v, null, 2)

let seq = 0

function buildTurn(catalog: Map<string, Schemas['Tool']>, turn: Turn, events: Event[], approvals: Map<string, Approval>) {
  let cursor = mockNow - turn.startMin * 60_000
  const { repo, agent } = turn
  turn.steps.forEach((spec, i) => {
    seq++
    const start = cursor + (i === 0 ? 0 : (spec.gap ?? 1500))
    const end = start + spec.dur
    cursor = end
    const status = spec.status ?? (spec.kind === 'discover' && spec.selected?.length ? 'selected' : 'success')
    const id = `evt_${String(seq).padStart(4, '0')}`
    const rootName = spec.kind === 'discover' ? 'discover_tools' : spec.kind === 'schema' ? 'get_tool_schema' : 'invoke_tool'
    const failed = status === 'error' || status === 'failed'
    const callId = `${agent === 'claude' ? 'toolu_01' : 'call_'}${(0x3f2a91 + seq * 7919).toString(36)}${seq}`
    const steps: unknown[] = []
    const span = (name: string, off: number, dur: number, attributes: Record<string, unknown>, error = false) => ({
      span_id: `sp_${seq}_${steps.length + 1}`, parent_span_id: `sp_${seq}_0`, name,
      start: iso(start + off), end: iso(start + off + dur), error, attributes,
    })

    const service = spec.kind === 'discover' ? '' : catalog.get(spec.title)?.server_id ?? serviceOf(spec.title)
    const selected = spec.selected ?? []
    let tokens: { prompt: number; output: number } | null = null
    if (spec.kind === 'discover' && spec.routing === 'model') {
      const d = spec.dur
      steps.push(span('routing.select_services', 4, Math.round(d * 0.28), { 'gateway.candidates': 9, 'gateway.selected': 3, 'gen_ai.usage.input_tokens': 1480, 'gen_ai.usage.output_tokens': 64 }))
      steps.push(span('routing.bm25', Math.round(d * 0.3), Math.round(d * 0.03) + 2, { 'gateway.candidates': 41, 'gateway.selected': 30, 'gateway.bm25_top_k': 30, 'gateway.bm25_fallback': false }))
      steps.push(span('routing.score_tools', Math.round(d * 0.34), Math.round(d * 0.4), { 'gateway.candidates': 30, 'gateway.selected': Math.max(selected.length, 1) + 2, 'gen_ai.usage.input_tokens': 5120, 'gen_ai.usage.output_tokens': 212 }))
      steps.push(span('routing.refine', Math.round(d * 0.76), Math.round(d * 0.2), { 'gateway.candidates': Math.max(selected.length, 1) + 2, 'gateway.selected': selected.length, 'gen_ai.usage.input_tokens': 1960, 'gen_ai.usage.output_tokens': 88 }))
      tokens = { prompt: 1480 + 5120 + 1960, output: 64 + 212 + 88 }
    } else if (spec.kind === 'discover') {
      steps.push(span('routing.bm25', 2, Math.max(4, Math.round(spec.dur * 0.6)), { 'gateway.candidates': 41, 'gateway.selected': selected.length, 'gateway.bm25_top_k': 8, 'gateway.bm25_fallback': false }))
    }
    if (spec.up) {
      steps.push(span('upstream.call', spec.up[0], spec.up[1], { 'gateway.service': service, 'gateway.protocol': spec.protocol ?? 'mcp', 'gen_ai.tool.name': spec.title }, failed))
    }

    const detail: Record<string, unknown> = {
      trace: {
        trace_id: `tr_${turn.group}_${seq}`,
        group: spec.ungrouped ? '' : turn.group,
        root: {
          span_id: `sp_${seq}_0`, parent_span_id: '', name: rootName, start: iso(start), end: iso(end), error: failed,
          attributes: {
            'gen_ai.tool.name': rootName, 'gateway.agent': agent, 'gen_ai.tool.call.id': callId,
            'gateway.outcome': failed ? 'error' : status === 'no_match' ? 'no_match' : 'ok',
          },
        },
        steps,
      },
      scope: {
        agent, repo_id: repo.id, repo_name: repo.name, kind: 'git', root: repo.root, git_common_dir: repo.gitDir,
        matched_rule: repo.id ? `repo:${repo.id}` : '', status: repo.id ? 'matched' : 'unbound',
      },
      client: clientName(agent),
      method: 'tools/call',
      tool: rootName === 'invoke_tool' ? 'invoke_tool' : rootName,
    }
    if (spec.kind === 'discover') {
      detail.model = spec.routing === 'model' ? 'gemini-3-flash' : ''
      detail.eligible = 41
      detail.servers = [...new Set(selected.map((x) => serviceOf(x.id)))]
      detail.tools = selected.map((x) => ({ id: x.id, name: catalog.get(x.id)?.name, server_id: catalog.get(x.id)?.server_id, read_only: catalog.get(x.id)?.read_only, reason: x.reason ?? '' }))
      if (tokens) { detail.prompt_tokens = tokens.prompt; detail.output_tokens = tokens.output }
      if (spec.summary) detail.summary = spec.summary
      if (spec.question) detail.question = spec.question
    } else {
      detail.tool_id = spec.title
      detail.read_only = catalog.get(spec.title)?.read_only
      detail.dispatched = Boolean(spec.up)
    }
    if (spec.error) { detail.error = spec.error; detail.service_failure = Boolean(spec.up) }
    if (spec.fields) detail.fields = spec.fields
    if (spec.skill) detail.skill_trust = spec.skill.trust

    const ev: Event = {
      id, time: iso(start), kind: spec.kind, status, title: spec.title, duration_ms: spec.dur, detail,
      ...(spec.kind !== 'discover' ? { service_id: service, protocol: spec.protocol ?? 'mcp', action: spec.action ?? spec.title } : {}),
      ...(spec.kind === 'invoke' ? { decision: spec.decision ?? 'allow', rule_id: spec.rule ?? (spec.decision ? '' : 'rule-default-allow') } : {}),
      ...(repo.id ? { repo_id: repo.id } : {}),
      ...(spec.approval ? { approval_id: spec.approval } : {}),
      ...(spec.skill ? { skill_id: spec.skill.id } : {}),
    }
    if (ev.rule_id === '') delete ev.rule_id
    events.push(ev)

    if (spec.approval) {
      const def = turn.approvals?.[spec.approval]
      if (def) {
        const created = start + spec.dur
        const status = def.status ?? 'pending'
        const decidedAt = def.decided_at ?? ''
        approvals.set(spec.approval, {
          action: spec.action ?? spec.title, agent, approved_at: status === 'approved' ? decidedAt : '', consumed_at: '',
          created_at: iso(created), decided_at: decidedAt, decided_by: '', decision_note: '', expires_at: '',
          id: spec.approval, lease_expires_at: '', pending_expires_at: iso(created + 10 * 60_000), protocol: spec.protocol ?? 'mcp',
          read_only: false, reason: '写操作命中审批规则', repo_id: repo.id, repo_name: repo.name, requester_session: `sess_${turn.group}`,
          rule_id: spec.rule ?? '', service_id: service, status, ...def,
        })
      }
    }
  })
}

// ---------------------------------------------------------------- turns

const sel = (id: string, reason?: string): Sel => ({ id, reason })

function turns(s: ScenarioId): Turn[] {
  if (s === 'empty') return []

  if (s === 'first-run') {
    return [{
      group: 'turn_demo1', agent: 'claude', repo: scratch, startMin: 6,
      steps: [
        { kind: 'discover', title: '排查 checkout 服务最近的报错', dur: 38, routing: 'bm25', selected: [sel('observability.search_error_logs', '检索服务最近的 ERROR 日志'), sel('catalog.get_service_owner', '确认服务负责人')] },
        { kind: 'schema', title: 'observability.search_error_logs', dur: 9, gap: 900 },
        { kind: 'invoke', title: 'catalog.get_service_owner', protocol: 'http', gap: 1100, dur: 62, up: [6, 48] },
        { kind: 'invoke', title: 'observability.search_error_logs', gap: 40, dur: 85, up: [5, 70] },
      ],
    }]
  }

  const attention = s === 'attention'
  const healthy = s === 'healthy'
  const out: Turn[] = []

  // 1. Done task with a batch, a slow gateway-own run and a long pause.
  out.push({
    group: 'turn_9d41', agent: 'claude', repo: mcpgw, startMin: 3,
    steps: [
      { kind: 'discover', title: '查看 mcp-gateway 待 review 的 PR', dur: 1612, routing: 'model', summary: '按评审状态筛选 GitHub PR，并读取详情与提交记录。',
        selected: [sel('github.search_issues', '用 GitHub 搜索语法按评审状态检索 PR'), sel('github.get_pull_request', '读取 PR 的评审人和合并状态'), sel('github.list_commits', '核对分支最近提交')] },
      { kind: 'schema', title: 'github.get_pull_request', dur: 38, gap: 1800 },
      { kind: 'invoke', title: 'github.get_pull_request', gap: 2100, dur: 1240, up: [30, 560], skill: { id: 'pr-review', trust: 'declared' } },
      { kind: 'invoke', title: 'github.list_commits', gap: 80, dur: 410, up: [20, 340], fields: ['sha', 'commit.message'] },
      { kind: 'invoke', title: 'github.search_issues', gap: 7400, dur: 520, up: [25, 470], skill: { id: 'pr-review', trust: 'hook-verified' } },
    ],
  })

  // 2. Write call held for approval (pending).
  out.push({
    group: 'turn_3b07', agent: 'claude', repo: mcpgw, startMin: 5.4,
    approvals: { apr_7k2m9: {
      status: 'pending', summary: '更新 Linear issue LIN-482 的状态为 In Progress',
      args_redacted: pretty({ id: 'LIN-482', state: 'In Progress', assignee: 'me' }),
    } },
    steps: [
      { kind: 'discover', title: '把 LIN-482 更新为 In Progress', dur: 1380, routing: 'model', selected: [sel('linear.update_issue', '更新 issue 状态'), sel('linear.get_issue', '先读取 issue 当前状态')] },
      // A successful run would make the task "done"; only healthy / failing variants run get_issue first.
      ...(attention
        ? [{ kind: 'invoke', title: 'linear.get_issue', gap: 2100, dur: 410, status: 'error', up: [20, 380], error: 'OAuth 授权已失效：401 Unauthorized，请重新授权 Linear' } as Spec]
        : healthy ? [{ kind: 'invoke', title: 'linear.get_issue', gap: 2100, dur: 640, up: [20, 590] } as Spec] : []),
      healthy
        ? { kind: 'invoke', title: 'linear.update_issue', gap: 5200, dur: 720, up: [25, 660] }
        : { kind: 'invoke', title: 'linear.update_issue', gap: 5200, dur: 45, status: 'pending', decision: 'approve', rule: 'rule-linear-write', approval: 'apr_7k2m9' },
    ],
  })

  // 3. Investigation with a policy deny and (attention) upstream failures.
  out.push({
    group: 'turn_c5a2', agent: 'codex', repo: billingWeb, startMin: 15,
    steps: [
      { kind: 'discover', title: '排查 billing 最近 500 错误', dur: 1904, routing: 'model',
        selected: [sel('vercel.list_deployments', '确认最近一次部署是否引入回归'), sel('supabase.get_logs', '查看数据库侧报错'), sel('vercel.get_deployment_build_logs', '读取构建日志')] },
      attention
        ? { kind: 'invoke', title: 'vercel.list_deployments', gap: 1500, dur: 30210, status: 'error', up: [20, 30150], error: 'upstream returned 502 Bad Gateway after 30s' }
        : { kind: 'invoke', title: 'vercel.list_deployments', gap: 1500, dur: 880, up: [20, 820] },
      attention
        ? { kind: 'invoke', title: 'supabase.get_logs', gap: 900, dur: 540, status: 'error', up: [20, 500], error: 'POST https://mcp.supabase.com/mcp → 401 {"message":"Invalid access token"}' }
        : { kind: 'invoke', title: 'supabase.get_logs', gap: 900, dur: 1320, up: [20, 1260], fields: ['timestamp', 'event_message'] },
      { kind: 'invoke', title: 'supabase.execute_sql', gap: 12000, dur: 12, status: 'denied', decision: 'deny', rule: 'rule-no-sql-write' },
      attention
        ? { kind: 'invoke', title: 'supabase.list_tables', gap: 3000, dur: 480, status: 'error', up: [20, 440], error: 'POST https://mcp.supabase.com/mcp → 401 {"message":"Invalid access token"}' }
        : { kind: 'invoke', title: 'supabase.list_tables', gap: 3000, dur: 690, up: [20, 640] },
    ],
  })

  // 4. Discover that finds nothing / needs context (unbound repo).
  out.push({
    group: 'turn_e118', agent: 'codex', repo: scratch, startMin: 24,
    steps: [
      { kind: 'discover', title: '查一下那个服务的负责人', dur: 960, routing: 'model', status: 'needs_context', question: '请补充服务名称或仓库名。', selected: [] },
      { kind: 'discover', title: '给 Notion 发布计划页加一条评论', gap: 3800, dur: 31, routing: 'bm25', status: 'no_match', selected: [] },
    ],
  })

  // 5. Failed validation, retried; the retry was approved (done with one error).
  out.push({
    group: 'turn_f730', agent: 'claude', repo: mcpgw, startMin: 38,
    approvals: { apr_4q8d1: {
      status: 'approved', summary: '在 mcp-gateway 创建 issue「回归：调用追踪瀑布图丢失网关外时间」',
      args_redacted: pretty({ owner: 'dev', repo: 'mcp-gateway', title: '回归：调用追踪瀑布图丢失网关外时间', labels: ['bug'] }),
      decided_by: 'desktop-admin', decided_at: iso(mockNow - 37 * 60_000 + 12_000), decision_note: '确认是本次回归的记录',
      expires_at: iso(mockNow + 2 * 60_000), consumed_at: iso(mockNow - 37 * 60_000 + 14_000),
    } },
    steps: [
      { kind: 'discover', title: '在 GitHub 创建 issue 记录这次回归', dur: 1210, routing: 'model', selected: [sel('github.create_issue', '创建 issue')] },
      { kind: 'schema', title: 'github.create_issue', dur: 33, gap: 1200 },
      { kind: 'invoke', title: 'github.create_issue', gap: 1500, dur: 8, status: 'error', error: 'arguments invalid: missing required property "title"' },
      { kind: 'invoke', title: 'github.create_issue', gap: 9000, dur: 940, up: [40, 820], decision: 'approve', rule: 'rule-github-write', approval: 'apr_4q8d1' },
    ],
  })

  // 6. Notion: missing credential (default / attention) or fine (healthy).
  out.push({
    group: 'turn_1c52', agent: 'codex', repo: mcpgw, startMin: 31,
    steps: [
      { kind: 'discover', title: '在 Notion 里搜索发布计划', dur: 1020, routing: 'model', selected: [sel('notion.search', '按标题搜索页面和数据库')] },
      healthy
        ? { kind: 'invoke', title: 'notion.search', gap: 1700, dur: 760, up: [20, 700] }
        : { kind: 'invoke', title: 'notion.search', gap: 1700, dur: 14, status: 'error', error: '缺少凭据 NOTION_TOKEN，请在服务页填写后重试' },
    ],
  })

  // 7. Controlled CLI call.
  out.push({
    group: 'turn_5d3e', agent: 'codex', repo: mcpgw, startMin: 44,
    steps: [
      { kind: 'discover', title: '查看最近失败的 CI 运行', dur: 54, routing: 'bm25', selected: [sel('gh.run_list', '列出最近的 workflow 运行')] },
      { kind: 'invoke', title: 'gh.run_list', protocol: 'cli', action: 'gh.run.list', gap: 1300, dur: 1890, up: [30, 1800] },
    ],
  })

  // 8. Denied approval.
  out.push({
    group: 'turn_b2e5', agent: 'codex', repo: mcpgw, startMin: 70,
    approvals: { apr_2d7f0: {
      status: 'denied', summary: '创建 PR 并把 fix/trace-gap 推到 main',
      args_redacted: pretty({ owner: 'dev', repo: 'mcp-gateway', head: 'fix/trace-gap', base: 'main' }),
      decided_by: 'desktop-admin', decided_at: iso(mockNow - 69 * 60_000), decision_note: '不要直接推到 main，先走 PR 评审',
    } },
    steps: [
      { kind: 'discover', title: '把 fix/trace-gap 合并进 main', dur: 1105, routing: 'model', selected: [sel('github.create_pull_request', '创建 PR')] },
      { kind: 'invoke', title: 'github.create_pull_request', gap: 1400, dur: 31, status: 'denied', decision: 'approve', rule: 'rule-github-write', approval: 'apr_2d7f0' },
    ],
  })

  // Clients that send no turn id: audit log only.
  out.push({
    group: 'turn_cursor', agent: 'cursor', repo: billingWeb, startMin: 20,
    steps: [
      { kind: 'invoke', title: 'linear.list_issues', gap: 0, dur: 700, up: [18, 650], ungrouped: true },
      { kind: 'invoke', title: 'github.search_code', gap: 2400, dur: 930, up: [20, 880], ungrouped: true },
    ],
  })

  if (attention) {
    out.push({
      group: 'turn_77c0', agent: 'codex', repo: mcpgw, startMin: 25,
      approvals: { apr_9x1c4: {
        status: 'pending', summary: '为 fix/trace-gap 分支创建 PR「修复追踪瀑布图间隔」',
        args_redacted: pretty({ owner: 'dev', repo: 'mcp-gateway', head: 'fix/trace-gap', base: 'main', title: '修复追踪瀑布图间隔' }),
      } },
      steps: [
        { kind: 'discover', title: '为 fix/trace-gap 分支创建 PR', dur: 1190, routing: 'model', selected: [sel('github.create_pull_request', '创建 PR')] },
        { kind: 'invoke', title: 'github.create_pull_request', gap: 1500, dur: 41, status: 'pending', decision: 'approve', rule: 'rule-github-write', approval: 'apr_9x1c4' },
      ],
    })
  }

  if (s === 'dirty') {
    const dirtyTool = tools('dirty', servers('dirty').find((x) => x.id.startsWith('acme'))?.id).find(Boolean)?.id ?? 'acme.tool'
    out.push({
      group: 'turn_dirty1', agent: 'claude', repo: dirtyRepo, startMin: 8,
      approvals: { apr_dirty01: {
        status: 'pending', summary: `Page the on-call engineer for service "billing-checkout-gateway-eu-west-1-canary" with a very long incident description that keeps going and going — 请立即通知值班工程师处理 billing 结算服务的持续 5xx 告警`,
        args_redacted: pretty({
          service: 'billing-checkout-gateway-eu-west-1-canary',
          message: '## 事故摘要\n**billing** 结算服务在 eu-west-1 持续 5xx，错误率 37%，已持续 42 分钟。\n\n- 受影响接口：`POST /v2/refunds`\n- 相关部署：`a1b2c3d4e5f60718293a4b5c6d7e8f9012345678`\n\n详见 https://wiki.acme.example.com/incidents/2026-12-05/billing-checkout-gateway/runbook-and-timeline',
          severity: 'critical',
        }),
      } },
      steps: [
        { kind: 'discover', title: '# 排查 Acme billing-checkout 在 eu-west-1 staging 环境里持续出现的 5xx 错误，同时对比最近三次部署的差异、检查 PromQL 指标 `rate(http_requests_total{code=~"5.."}[5m])`，并在必要时通知值班工程师（重要：不要重启服务）', dur: 2311, routing: 'model',
          selected: [sel(dirtyTool, 'Search logs across **all** log streams with the Lucene query `service:billing AND level:ERROR`，覆盖全部区域与环境，并支持结构化过滤。')] },
        { kind: 'schema', title: dirtyTool, dur: 41, gap: 1100 },
        { kind: 'invoke', title: dirtyTool, gap: 1800, dur: 4830, up: [30, 4700], fields: ['logs.timestamp', 'logs.message', 'logs.attributes.request_id', 'logs.attributes.customer_id'] },
        { kind: 'invoke', title: dirtyTool.replace(/\.[^.]+$/, '.page_oncall'), gap: 2500, dur: 38, status: 'pending', decision: 'approve', rule: 'rule-acme-pagerduty-writes-require-human-review', approval: 'apr_dirty01' },
      ],
    })
  }

  return out
}

// ---------------------------------------------------------------- standalone events

function extras(s: ScenarioId): Event[] {
  if (s === 'empty') return []
  const mk = (n: number, minAgo: number, kind: string, title: string, agent: string, detail: Record<string, unknown>, dur = 3): Event => ({
    id: `evt_x${String(n).padStart(3, '0')}`, time: minutesAgo(minAgo), kind, status: 'success', title, duration_ms: dur, protocol: kind === 'agent' ? 'mcp' : undefined, detail: { agent, client: clientName(agent), ...detail },
  })
  const hs = (n: number, minAgo: number, agent: string): Event[] => [
    mk(n, minAgo, 'agent', 'initialize', agent, { method: 'initialize' }, 4),
    mk(n + 1, minAgo - 0.01, 'agent', 'tools/list', agent, { method: 'tools/list' }, 6),
  ]
  if (s === 'first-run') return hs(1, 6.4, 'claude')
  return [
    ...hs(1, 72, 'codex'), ...hs(3, 56, 'claude'), ...hs(5, 34, 'codex'), ...hs(7, 21, 'cursor'), ...hs(9, 6, 'claude'),
    mk(20, 90, 'config', '写入 Claude Code MCP 配置', 'claude', { action: 'write_config' }, 24),
    mk(21, 47, 'config', '更新服务 vercel 的连接配置', 'claude', { action: 'update_server', server: 'vercel' }, 12),
  ]
}

// ---------------------------------------------------------------- queries

type Built = { events: Event[]; approvals: Approval[] }
const cache = new Map<ScenarioId, Built>()

function build(s: ScenarioId): Built {
  const hit = cache.get(s)
  if (hit) return hit
  seq = 0
  const events: Event[] = []
  const map = new Map<string, Approval>()
  const catalog = new Map(tools(s).map(tool => [tool.id, tool]))
  for (const t of turns(s)) buildTurn(catalog, t, events, map)
  events.push(...extras(s))
  events.sort((a, b) => (a.time < b.time ? 1 : a.time > b.time ? -1 : a.id < b.id ? 1 : -1))
  const approvals = [...map.values()].sort((a, b) => (a.created_at < b.created_at ? 1 : -1))
  const built = { events, approvals }
  cache.set(s, built)
  return built
}

/** Activity events, newest first (Bootstrap.Events). */
export function events(s: ScenarioId): Event[] {
  return build(s).events
}

export const hasAgentRequest = (s: ScenarioId) => events(s).some(e => e.kind === 'agent')

/** Approvals, newest first (Bootstrap.Approvals). */
export function approvals(s: ScenarioId): Approval[] {
  return build(s).approvals
}

/** Bootstrap.PendingApprovals: drives the audit log sidebar badge. */
export function pendingApprovals(s: ScenarioId): number {
  return approvals(s).filter((a) => a.status === 'pending').length
}

function mockHost(ev: Event): string {
  const d = ev.detail as {scope?: {agent?: string}; agent?: string; client?: string}
  const agent = d.scope?.agent || (ev.kind === 'agent' && d.agent)
  if (agent) return 'agent:' + agent
  return ev.kind === 'agent' && d.client ? 'client:' + d.client : 'unknown'
}

/** 48 buckets of 15 minutes (Bootstrap.Pulse), oldest first, ending after the mock clock. */
export function pulse(s: ScenarioId): Schemas['PulseBucket'][] {
  const slot = 15 * 60_000
  const end = Math.ceil((mockNow + 1) / slot) * slot
  const start = end - 48 * slot
  const buckets: Schemas['PulseBucket'][] = Array.from({ length: 48 }, (_, i) => ({
    start: iso(start + i * slot), end: iso(start + (i + 1) * slot),
    total: 0, error: 0, success: 0, pending: 0, no_match: 0, needs_context: 0,
    paired: 0, eligible: 0, returned: 0, kinds: {}, hosts: {}, services: {}, tools: {},
  }))
  for (const ev of events(s)) {
    const b = buckets[Math.floor((Date.parse(ev.time) - start) / slot)]
    if (!b || !['invoke', 'discover', 'agent', 'schema'].includes(ev.kind)) continue
    const d = ev.detail as { scope?: {agent: string}; agent?: string; client?: string; read_only?: boolean; dispatched?: boolean; eligible?: number; tools?: {id: string; name?: string; server_id?: string; read_only?: boolean}[] }
    const host = mockHost(ev)
    b.total++
    b.kinds![ev.kind] = (b.kinds![ev.kind] ?? 0) + 1
    const failed = ev.status === 'error' || ev.status === 'failed'
    if (failed) b.error++
    else if (ev.status === 'pending' || ev.status === 'no_match' || ev.status === 'needs_context') b[ev.status]++
    else b.success++
    for (const [groups, key] of [[b.hosts!, host], [b.services!, ev.service_id ?? '']] as const) {
      const row = groups[key] ??= {calls: 0, errors: 0, writes: 0, unknown_access: 0}
      row.calls++
      if (failed) row.errors++
      if (ev.kind === 'invoke' && d.read_only === false && d.dispatched) row.writes++
      if (ev.kind === 'invoke' && d.read_only === undefined) row.unknown_access = (row.unknown_access ?? 0) + 1
    }
    if (ev.status !== 'selected' || !d.tools) continue
    if (d.eligible) { b.eligible += d.eligible; b.paired++; b.returned += d.tools.length }
    for (const tool of d.tools) {
      const hit = b.tools![tool.id] ??= {name: tool.name, server_id: tool.server_id, access: tool.read_only === undefined ? '' : tool.read_only ? 'read' : 'write', hits: 0, event_id: ev.id, time: ev.time}
      hit.hits++
    }
  }
  return buckets
}

export async function decideApproval(id: string, approve: boolean, note: string) {
  return { id, status: approve ? 'approved' : 'denied', decision_note: note, decided_at: new Date(mockNow).toISOString() }
}

export async function bindEventRepository(_id: string, scope: { repoName: string; root: string; gitCommonDir: string; remoteHint: string }) {
  return {
    id: 'repo_' + crypto.randomUUID(), name: scope.repoName || scope.root.split('/').pop() || scope.gitCommonDir,
    remote_hint: scope.remoteHint, git_common_dirs: scope.gitCommonDir ? [scope.gitCommonDir] : [],
    root_paths: scope.root ? [scope.root] : [], created_at: new Date(mockNow).toISOString(),
  }
}

export async function tracePage(s: ScenarioId, _before: string) {
  return { items: events(s), next_cursor: '', has_more: false }
}
export async function refreshActivity() {}
export async function queryActivity(s: ScenarioId, filter: Record<string, string | number>) {
  const items = events(s).filter(ev => {
    if (filter.RequestHost && (!['agent', 'invoke', 'discover', 'schema'].includes(ev.kind) || mockHost(ev) !== filter.RequestHost)) return false
    const time = Date.parse(ev.time)
    return (!filter.Since || time >= Date.parse(String(filter.Since))) && (!filter.Until || time < Date.parse(String(filter.Until)))
  })
  return { items, next_cursor: '', has_more: false }
}

const clockStart = Date.now()
export const activityTime = () => mockNow + (Date.now() - clockStart)
export const approvalRevision = (s: ScenarioId) => s
export const fetchPendingApprovals = async (s: ScenarioId) => approvals(s).filter(a => a.status === 'pending')
export const syncState = {
  status: 'ok' as 'ok' | 'retrying' | 'offline',
  lastSyncAt: mockNow,
  lastError: '',
  consecutiveFailures: 0,
}
