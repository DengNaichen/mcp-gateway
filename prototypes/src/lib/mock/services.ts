// Core gateway registry: upstream services, their tools, readiness and
// connection checks. Other mock domains (events, scopes, clients …) reference
// these ids; keep ids stable.
import type { ScenarioId } from './scenario.svelte'
import type {
  ConnectionCheck, CredentialStatus, ReadinessAction, ReadinessStatus, Server, ServiceReadiness, Tool,
} from './types'

const now = Date.parse('2026-12-05T09:30:00Z')
export const minutesAgo = (m: number) => new Date(now - m * 60_000).toISOString()

const obj = (props: Record<string, unknown>, required: string[] = []) =>
  ({ type: 'object', properties: props, required, additionalProperties: false }) as unknown as Tool['input_schema']

function tool(server_id: string, name: string, description: string, opts: Partial<Tool> = {}): Tool {
  return {
    id: `${server_id}.${name}`, server_id, name, description,
    enabled: true, read_only: true, tags: [],
    input_schema: obj({ query: { type: 'string' } }),
    ...opts,
  }
}

// ---------------------------------------------------------------- servers

const github: Server = {
  id: 'github', name: 'GitHub', kind: 'mcp', enabled: true, transport: 'streamable-http',
  endpoint: 'https://api.githubcopilot.com/mcp/',
  description: 'GitHub repositories: issues, pull requests, commits, branches, releases, code search, teams and secret scanning',
  headers: { Authorization: 'Bearer ${GITHUB_TOKEN}' },
}
const linear: Server = {
  id: 'linear', name: 'Linear', kind: 'mcp', enabled: true, oauth: true, transport: 'streamable-http',
  endpoint: 'https://mcp.linear.app/mcp',
  description: 'Linear issues, projects, cycles, teams, comments and documents',
}
const notion: Server = {
  id: 'notion', name: 'Notion', kind: 'mcp', enabled: true, transport: 'stdio',
  endpoint: '', command: 'npx', args: ['-y', '@notionhq/notion-mcp-server'],
  env: { NOTION_TOKEN: '${NOTION_TOKEN}' },
  description: 'Notion workspace pages, databases, blocks, comments and users',
}
const playwright: Server = {
  id: 'playwright', name: 'Playwright', kind: 'mcp', enabled: true, transport: 'stdio',
  endpoint: '', command: 'npx', args: ['@playwright/mcp@latest', '--headless'],
  description: 'Browser automation: open pages, click, type, screenshots, console and network of a live browser',
}
const supabase: Server = {
  id: 'supabase', name: 'Supabase', kind: 'mcp', enabled: true, transport: 'streamable-http',
  endpoint: 'https://mcp.supabase.com/mcp?read_only=true',
  headers: { Authorization: 'Bearer ${SUPABASE_ACCESS_TOKEN}' },
  description: 'Supabase projects, organizations, database tables, SQL, branches, edge functions, logs and docs',
}
const vercel: Server = {
  id: 'vercel', name: 'Vercel', kind: 'mcp', enabled: true, oauth: true, transport: 'streamable-http',
  endpoint: 'https://mcp.vercel.com',
  description: 'Vercel deployments, projects, domains, DNS, environment variables, logs, analytics, Edge Config, billing and docs',
}
const sentry: Server = {
  id: 'sentry', name: 'Sentry', kind: 'mcp', enabled: false, oauth: true, transport: 'streamable-http',
  endpoint: 'https://mcp.sentry.dev/mcp',
  description: 'Sentry issues, events, releases and performance traces',
}
const gh: Server = {
  id: 'gh', name: 'gh CLI', kind: 'cli', enabled: true, endpoint: '',
  command: '/opt/homebrew/bin/gh', command_sha256: '9f2c4e1a7b…',
  description: 'Controlled GitHub CLI: allow-listed read-only subcommands',
}
const billingApi: Server = {
  id: 'billing-api', name: 'Billing API', kind: 'http', enabled: true,
  endpoint: 'https://billing.internal.example.com/v2',
  headers: { 'X-Api-Key': '${BILLING_API_KEY}' }, redact_emails: true, redact_fields: ['card_number', 'iban'],
  description: 'Internal billing OpenAPI: invoices, customers, refunds',
}
const demoCatalog: Server = {
  id: 'catalog', name: 'Service Catalog', kind: 'http', enabled: true, demo: true,
  endpoint: 'http://127.0.0.1:8789/demo/api', description: '服务目录、负责人和运行手册',
}
const demoObservability: Server = {
  id: 'observability', name: 'Observability', kind: 'mcp', enabled: true, demo: true,
  endpoint: 'http://127.0.0.1:8789/demo/mcp', description: '日志、指标、部署和事件工具',
}

const dirtyServer: Server = {
  id: 'acme-internal-platform-observability-gateway',
  name: 'Acme Internal Platform Observability & Incident Response Gateway (staging, eu-west-1)',
  kind: 'mcp', enabled: true, transport: 'streamable-http',
  endpoint: 'https://mcp.platform.staging.eu-west-1.internal.acme-corp.example.com/v1/observability/incident-response/mcp',
  description:
    '## Acme Observability MCP\n\n**Use this server** to query logs, metrics and traces across *all* Acme services.\n\n- `search_logs`: full-text log search\n- `query_metrics`: PromQL\n\n> Note: requires VPN. See https://wiki.acme.example.com/observability/mcp for details.',
}

// ---------------------------------------------------------------- tools

const githubTools: Tool[] = [
  tool('github', 'search_issues', 'Search issues and pull requests across GitHub repositories using GitHub search syntax.', { tags: ['issues', 'search'] }),
  tool('github', 'get_pull_request', 'Get details of a specific pull request, including status, reviewers and merge state.', { input_schema: obj({ owner: { type: 'string' }, repo: { type: 'string' }, pull_number: { type: 'integer' } }, ['owner', 'repo', 'pull_number']) }),
  tool('github', 'list_commits', 'List commits on a branch of a GitHub repository.'),
  tool('github', 'get_file_contents', 'Get the contents of a file or directory from a GitHub repository.'),
  tool('github', 'search_code', 'Search for code across GitHub repositories.'),
  tool('github', 'create_issue', 'Create a new issue in a GitHub repository.', { read_only: false }),
  tool('github', 'create_pull_request', 'Create a new pull request in a GitHub repository.', { read_only: false }),
  tool('github', 'merge_pull_request', 'Merge a pull request in a GitHub repository.', { read_only: false, enabled: false }),
  tool('github', 'add_issue_comment', 'Add a comment to a specific issue in a GitHub repository.', { read_only: false }),
  tool('github', 'list_secret_scanning_alerts', 'List secret scanning alerts in a GitHub repository.', { enabled: false }),
]
const linearTools: Tool[] = [
  tool('linear', 'list_issues', 'List issues in the user\'s Linear workspace, filtered by team, assignee, state or cycle.'),
  tool('linear', 'get_issue', 'Retrieve a Linear issue by id, including description, comments and attachments.'),
  tool('linear', 'create_issue', 'Create a new Linear issue.', { read_only: false }),
  tool('linear', 'update_issue', 'Update an existing Linear issue.', { read_only: false }),
  tool('linear', 'list_projects', 'List projects in the Linear workspace.'),
  tool('linear', 'list_cycles', 'List cycles for a Linear team.'),
]
const notionTools: Tool[] = [
  tool('notion', 'search', 'Search pages and databases in the Notion workspace by title.'),
  tool('notion', 'retrieve_page', 'Retrieve a Notion page and its properties.'),
  tool('notion', 'query_database', 'Query a Notion database with filters and sorts.'),
  tool('notion', 'append_block_children', 'Append blocks to a Notion page.', { read_only: false, enabled: false }),
]
const playwrightTools: Tool[] = [
  tool('playwright', 'browser_navigate', 'Navigate to a URL.'),
  tool('playwright', 'browser_snapshot', 'Capture accessibility snapshot of the current page, this is better than screenshot.'),
  tool('playwright', 'browser_click', 'Perform click on a web page.'),
  tool('playwright', 'browser_type', 'Type text into editable element.'),
  tool('playwright', 'browser_take_screenshot', 'Take a screenshot of the current page.'),
  tool('playwright', 'browser_console_messages', 'Returns all console messages.'),
]
const supabaseTools: Tool[] = [
  tool('supabase', 'list_projects', 'Lists all Supabase projects for the user.'),
  tool('supabase', 'list_tables', 'Lists all tables in one or more schemas.'),
  tool('supabase', 'execute_sql', 'Executes raw SQL in the Postgres database. Read-only mode is enforced by the server URL.'),
  tool('supabase', 'get_logs', 'Gets logs for a Supabase project by service type.'),
  tool('supabase', 'search_docs', 'Search the Supabase documentation using GraphQL.'),
]
const vercelTools: Tool[] = [
  tool('vercel', 'list_deployments', 'List deployments for a Vercel project.'),
  tool('vercel', 'get_deployment_build_logs', 'Get the build logs of a deployment by deployment ID or URL.'),
  tool('vercel', 'list_projects', 'List all Vercel projects for a team.'),
  tool('vercel', 'search_vercel_documentation', 'Search the Vercel documentation.'),
]
const sentryTools: Tool[] = [
  tool('sentry', 'search_issues', 'Search Sentry issues using natural language.', { enabled: false }),
  tool('sentry', 'get_issue_details', 'Get details for a Sentry issue.', { enabled: false }),
]
const ghTools: Tool[] = [
  tool('gh', 'pr_view', 'gh pr view — show a pull request.', { adapter: 'cli' }),
  tool('gh', 'run_list', 'gh run list — list recent workflow runs.', { adapter: 'cli' }),
  tool('gh', 'run_view', 'gh run view — show a workflow run and its logs.', { adapter: 'cli' }),
]
const billingTools: Tool[] = [
  tool('billing-api', 'list_invoices', 'List invoices for a customer.', { method: 'GET', path: '/invoices' }),
  tool('billing-api', 'get_customer', 'Get a customer by id.', { method: 'GET', path: '/customers/{id}' }),
  tool('billing-api', 'create_refund', 'Create a refund for an invoice.', { method: 'POST', path: '/refunds', read_only: false, enabled: false }),
]
const demoTools: Tool[] = [
  tool('catalog', 'list_services', '列出内部服务，按名称或描述查找服务。Find services and resolve service names.', { method: 'GET', path: '/services' }),
  tool('catalog', 'get_service_owner', '查询服务负责人、团队和联系渠道。Look up service ownership and team.', { method: 'GET', path: '/owner' }),
  tool('catalog', 'search_runbooks', '搜索故障处理手册、排查步骤及恢复流程。Search runbooks and troubleshooting guides.', { method: 'GET', path: '/runbooks' }),
  tool('observability', 'search_error_logs', '搜索服务最近的 ERROR 错误日志，用于排查报错、超时和异常原因。Search recent error logs, stack traces and timeouts.'),
  tool('observability', 'get_service_metrics', '查询服务错误率、请求量和 P99 延迟，判断故障影响。Get error rate, request volume and latency metrics.'),
  tool('observability', 'get_recent_deployments', '查询服务近期部署及版本变更，关联报错与发布的时间。Find recent deployments and releases to investigate regressions.'),
  tool('observability', 'list_incidents', '查询服务当前告警和事故事件，了解是否有已知故障。List active incidents and alerts.'),
  tool('observability', 'restart_service', '模拟重启服务，演示写操作权限。Only for an explicit restart request; not a diagnostic tool.', { read_only: false, enabled: false }),
]
const dirtyTools: Tool[] = [
  tool(dirtyServer.id, 'search_logs_across_all_regions_and_environments_with_full_text_and_structured_filters',
    '# Search logs\n\nSearches **all** log streams.\n\n## Parameters\n- `query` (string, required): Lucene query, e.g. `service:billing AND level:ERROR`\n- `from` / `to`: RFC3339\n\n## Returns\nA JSON array of log lines.\n\n```json\n{"lines": [{"ts": "…", "msg": "…"}]}\n```\n\n<details>Internal: rate-limited to 10 req/s per token.</details>'),
  tool(dirtyServer.id, 'query_metrics', 'Query metrics with PromQL.\n\nIMPORTANT: Always pass `step`. 重要：必须传入 step 参数，否则会返回 400。\n\nExamples:\n  rate(http_requests_total[5m])'),
  tool(dirtyServer.id, 'page_oncall', 'Page the on-call engineer for a service. **Writes** to PagerDuty.', { read_only: false }),
]

// ---------------------------------------------------------------- readiness

type Health = {
  status: ReadinessStatus
  action: ReadinessAction
  missing?: string[]
  check?: Partial<ConnectionCheck> & { status: string; message: string }
  invokeFailure?: { tool: string; detail: string; minutes: number }
}

const ready = (tools: number, checkedMin = 4): Health => ({
  status: 'ready', action: 'none',
  check: { status: 'ok', message: `已连接 · ${tools} 个工具`, tool_count: tools, checked_at: minutesAgo(checkedMin) },
})

type Entry = { server: Server; tools: Tool[]; health: Health; credentials?: CredentialStatus[] }

const cred = (name: string, configured: boolean, extra: Partial<CredentialStatus> = {}): CredentialStatus =>
  ({ name, configured, saved: configured, environment: false, ...extra })

function entries(s: ScenarioId): Entry[] {
  const demo: Entry[] = [
    { server: demoCatalog, tools: demoTools.filter((t) => t.server_id === 'catalog'), health: { status: 'demo', action: 'none' } },
    { server: demoObservability, tools: demoTools.filter((t) => t.server_id === 'observability'), health: { status: 'demo', action: 'none' } },
  ]
  if (s === 'empty') return []
  if (s === 'first-run') return demo

  const base: Entry[] = [
    { server: github, tools: githubTools, health: ready(10), credentials: [cred('GITHUB_TOKEN', true)] },
    { server: linear, tools: linearTools, health: ready(6, 12) },
    { server: notion, tools: notionTools, health: ready(4), credentials: [cred('NOTION_TOKEN', true)] },
    { server: playwright, tools: playwrightTools, health: ready(6, 30) },
    { server: supabase, tools: supabaseTools, health: ready(5), credentials: [cred('SUPABASE_ACCESS_TOKEN', true, { environment: true, saved: false })] },
    { server: vercel, tools: vercelTools, health: ready(4, 8) },
    { server: gh, tools: ghTools, health: ready(3, 60) },
    { server: billingApi, tools: billingTools, health: ready(3, 20), credentials: [cred('BILLING_API_KEY', true)] },
    { server: sentry, tools: sentryTools, health: { status: 'disabled', action: 'none' } },
  ]
  // The gateway seeds the demo services on first start (internal/gateway/store.go)
  // and they stay until removed, so most installs still list them.
  base.push(...demo)
  if (s === 'healthy') return base.filter((e) => e.server.enabled)

  const patch = (id: string, p: Partial<Entry>) => {
    const e = base.find((x) => x.server.id === id)!
    Object.assign(e, p)
  }
  // default: one service needs credentials.
  patch('notion', {
    health: { status: 'missing_credentials', action: 'fill_credentials', missing: ['NOTION_TOKEN'] },
    credentials: [cred('NOTION_TOKEN', false)],
  })
  if (s === 'attention') {
    patch('linear', { health: { status: 'oauth_required', action: 'oauth_sign_in' } })
    patch('supabase', {
      health: { status: 'connection_failed', action: 'test_connection', check: { status: 'error', message: '连接失败: 401 Unauthorized', detail: 'POST https://mcp.supabase.com/mcp?read_only=true → 401 {"message":"Invalid access token"}', checked_at: minutesAgo(3) } },
    })
    patch('vercel', {
      health: { status: 'invoke_failed', action: 'test_connection', check: ready(4).check, invokeFailure: { tool: 'vercel.list_deployments', detail: 'upstream returned 502 Bad Gateway after 30s', minutes: 7 } },
    })
    patch('billing-api', { health: { status: 'unverified', action: 'test_connection' } })
    patch('gh', { health: { status: 'no_open_tools', action: 'open_read_only_tools' }, tools: ghTools.map((t) => ({ ...t, enabled: false })) })
  }
  if (s === 'dirty') {
    base.push({ server: dirtyServer, tools: dirtyTools, health: ready(3) })
  }
  return base
}

// ---------------------------------------------------------------- queries

export function servers(s: ScenarioId): Server[] {
  return entries(s).map((e) => e.server)
}

export function tools(s: ScenarioId, serverId?: string): Tool[] {
  return entries(s).flatMap((e) => e.tools).filter((t) => !serverId || t.server_id === serverId)
}

export function server(s: ScenarioId, id: string): Server | undefined {
  return servers(s).find((x) => x.id === id)
}

const toolMapCache = new Map<ScenarioId, Map<string, Tool>>()
export function toolByIdMap(s: ScenarioId): Map<string, Tool> {
  let hit = toolMapCache.get(s)
  if (!hit) {
    hit = new Map(tools(s).map((item) => [item.id, item]))
    toolMapCache.set(s, hit)
  }
  return hit
}

export function readiness(s: ScenarioId): Record<string, ServiceReadiness> {
  return Object.fromEntries(entries(s).map((e) => [e.server.id, {
    status: e.health.status,
    action: e.health.action,
    missing_vars: e.health.missing ?? null,
    tool_count: e.tools.length,
    enabled_tools: e.tools.filter((t) => t.enabled).length,
    credentials: { credentials: e.credentials ?? null, persistent: true, oauth: null },
    invoke_failure: e.health.invokeFailure
      ? { tool_id: e.health.invokeFailure.tool, detail: e.health.invokeFailure.detail, time: minutesAgo(e.health.invokeFailure.minutes) }
      : null,
  } satisfies ServiceReadiness]))
}

export function checks(s: ScenarioId): Record<string, ConnectionCheck> {
  return Object.fromEntries(entries(s).flatMap((e) => e.health.check
    ? [[e.server.id, { stale: false, checked_at: minutesAgo(5), ...e.health.check } as ConnectionCheck]]
    : []))
}

export function credentials(s: ScenarioId, id: string): CredentialStatus[] {
  return entries(s).find((e) => e.server.id === id)?.credentials ?? []
}

export const toolDefaults = tools
