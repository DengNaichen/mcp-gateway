// Repository bindings, per-repo service grants (scope rules), matrix layout and
// the extra deny/approve policy rules. Referenced service ids come from
// services.ts; repository ids are stable across scenarios.
import type { ScenarioId } from './scenario.svelte'
import type { Schemas, Skill } from './types'
import { minutesAgo } from './services'

type ScopeOverview = Schemas['ScopeOverview']
type Repository = Schemas['Repository']
type ScopeRule = Schemas['ScopeRule']
type ObservedRepo = Schemas['ObservedRepo']
type PolicyOverview = Schemas['PolicyOverview']
type PolicyRule = Schemas['PolicyRule']
type ServiceGrant = Schemas['ServiceGrant']
type ScopeSnippetResponse = Schemas['ScopeSnippetResponse']

export const DIRTY_SERVICE_ID = 'acme-internal-platform-observability-gateway'
const HOOK_BIN = '/Applications/MCP Gateway.app/Contents/MacOS/mgw-hook'

const day = (d: number) => new Date(Date.parse('2026-12-05T09:30:00Z') - d * 86_400_000).toISOString()

export const repoIds = {
  gateway: 'repo_8f3a1c52',
  webApp: 'repo_2b97d0e4',
  billing: 'repo_c41e7a96',
  long: 'repo_5d08b3f1',
} as const

const repos: Record<keyof typeof repoIds, Repository> = {
  gateway: {
    id: repoIds.gateway, name: 'mcp-gateway', remote_hint: 'git@github.com:acme/mcp-gateway.git',
    git_common_dirs: ['/Users/nd/Developer/mcp-gateway/.git'], root_paths: ['/Users/nd/Developer/mcp-gateway'],
    created_at: day(41),
  },
  webApp: {
    id: repoIds.webApp, name: 'web-app', remote_hint: 'https://github.com/acme/web-app.git',
    git_common_dirs: ['/Users/nd/Developer/web-app/.git'], root_paths: ['/Users/nd/Developer/web-app'],
    created_at: day(33),
  },
  billing: {
    id: repoIds.billing, name: 'billing-service', remote_hint: 'git@gitlab.com:acme/platform/billing-service.git',
    git_common_dirs: ['/Users/nd/work/billing-service/.git'], root_paths: ['/Users/nd/work/billing-service'],
    created_at: day(12),
  },
  long: {
    id: repoIds.long, name: 'acme-internal-platform-observability-gateway-monorepo-with-a-very-long-name',
    remote_hint: 'ssh://git@git.internal.acme-corp.example.com:2222/platform/infrastructure/observability/acme-internal-platform-observability-gateway-monorepo.git',
    git_common_dirs: ['/Users/nd/Developer/clients/acme-corp/platform/infrastructure/observability/acme-internal-platform-observability-gateway-monorepo/.git'],
    root_paths: ['/Users/nd/Developer/clients/acme-corp/platform/infrastructure/observability/acme-internal-platform-observability-gateway-monorepo'],
    created_at: day(3),
  },
}

const observedAll: Record<string, ObservedRepo> = {
  dotfiles: {
    fingerprint: 'fp_dotfiles', kind: 'git', name: 'dotfiles', remote_hint: 'git@github.com:nd/dotfiles.git',
    root: '/Users/nd/dotfiles', git_common_dir: '/Users/nd/dotfiles/.git', last_agent: 'claude',
    last_seen: minutesAgo(18), request_count: 14,
  },
  playground: {
    fingerprint: 'fp_scratch', kind: 'git', name: 'rust-playground', remote_hint: '',
    root: '/Users/nd/Developer/sandbox/rust-playground', git_common_dir: '', last_agent: 'codex',
    last_seen: minutesAgo(95), request_count: 3,
  },
  // Dirty: no name, no remote, an extremely long root, agent id unknown to the picker.
  dirty: {
    fingerprint: '', kind: 'dir', name: '', remote_hint: '',
    root: '/Users/nd/Library/Mobile Documents/com~apple~CloudDocs/Projects/2026/客户交付物/ACME 集团/平台组/可观测性网关/重构方案评审会议纪要与附件',
    git_common_dir: '', last_agent: 'cursor', last_seen: minutesAgo(240), request_count: 1,
  },
}

const grant = (server_id: string, access: 'ro' | 'rw' = 'ro', tool_ids: string[] | null = null): ServiceGrant =>
  ({ server_id, access, tool_ids })
const rule = (repo_key: string, grants: ServiceGrant[], d = 5): ScopeRule => ({ repo_key, grants, updated_at: day(d) })

function realRules(s: ScenarioId): ScopeRule[] {
  const rules: ScopeRule[] = [
    rule('*', [grant('github'), grant('linear')], 20),
    rule(repoIds.gateway, [grant('github', 'rw'), grant('linear'), grant('notion'), grant('gh', 'rw', ['gh.pr_view', 'gh.run_list'])], 6),
    rule(repoIds.webApp, [grant('github'), grant('playwright', 'rw'), grant('vercel'), grant('supabase', 'ro')], 4),
    // billing-service has no explicit rule: inherits the global default.
  ]
  if (s === 'dirty') {
    rules.push(rule(repoIds.long, [grant('github'), grant(DIRTY_SERVICE_ID, 'rw')], 1))
  }
  return rules
}

export function scopes(s: ScenarioId): Schemas['ScopeOverview'] {
  switch (s) {
    case 'empty':
      return { enforce: false, hook_bin_path: HOOK_BIN, matrix: { repo_order: [], service_order: [], hidden_service_ids: [] }, repositories: [], observed: [], rules: [] }
    case 'first-run':
      return {
        enforce: false, hook_bin_path: HOOK_BIN, matrix: { repo_order: [], service_order: [], hidden_service_ids: [] },
        repositories: [], observed: [observedAll.dotfiles], rules: [],
      }
    case 'healthy':
      return {
        enforce: true, hook_bin_path: HOOK_BIN,
        matrix: { repo_order: [repoIds.gateway, repoIds.webApp, repoIds.billing], service_order: ['github', 'linear', 'notion', 'playwright', 'supabase', 'vercel', 'gh', 'billing-api'], hidden_service_ids: [] },
        repositories: [repos.gateway, repos.webApp, repos.billing], observed: [], rules: realRules(s),
      }
    case 'dirty':
      return {
        enforce: true, hook_bin_path: HOOK_BIN,
        matrix: { repo_order: [], service_order: [], hidden_service_ids: ['sentry'] },
        repositories: [repos.gateway, repos.webApp, repos.billing, repos.long],
        observed: [observedAll.dirty, observedAll.dotfiles], rules: realRules(s),
      }
    default:
      // default / attention
      return {
        enforce: true, hook_bin_path: HOOK_BIN,
        matrix: { repo_order: [repoIds.gateway, repoIds.webApp, repoIds.billing], service_order: ['github', 'linear', 'notion', 'playwright', 'supabase', 'vercel', 'gh', 'billing-api'], hidden_service_ids: ['playwright', 'sentry'] },
        repositories: [repos.gateway, repos.webApp, repos.billing],
        observed: [observedAll.dotfiles, observedAll.playground], rules: realRules(s),
      }
  }
}

const prule = (id: string, p: Omit<PolicyRule, 'id' | 'enabled'> & { enabled?: boolean }): PolicyRule =>
  ({ id, enabled: true, updated_at: day(2), ...p })

export function policies(s: ScenarioId): Schemas['PolicyOverview'] {
  const enforce = scopes(s).enforce
  if (s === 'empty' || s === 'first-run') return { enforce, baseline_from: 'scope', rules: [] }
  const rules: PolicyRule[] = [
    prule('pol_a1f4', { effect: 'deny', repo_key: '*', service_id: 'supabase', access: 'rw', tool_ids: ['supabase.execute_sql'], reason: '禁止通过 Agent 直接写生产库' }),
    prule('pol_b7c2', { effect: 'approve', repo_key: '*', service_id: 'github', access: 'rw', tool_ids: ['github.merge_pull_request'], reason: '合并 PR 前需要人工确认' }),
    prule('pol_c903', { effect: 'approve', repo_key: repoIds.webApp, service_id: 'vercel', access: '*', tool_ids: ['vercel.get_deployment_build_logs'], reason: '读取部署日志前需要确认' }),
    prule('pol_d55e', { effect: 'deny', repo_key: repoIds.billing, service_id: '*', access: 'rw', tool_ids: null, enabled: false, reason: '结算服务暂时只读' }),
  ]
  if (s === 'dirty') {
    rules.push(prule('pol_e018', {
      effect: 'deny', repo_key: repoIds.long, service_id: DIRTY_SERVICE_ID, access: '*',
      tool_ids: ['acme-internal-platform-observability-gateway.delete_dashboard_by_uid', 'acme-internal-platform-observability-gateway.purge_alert_history_older_than'],
      reason: '数据保留策略由平台组统一管理，任何 Agent 都不得清理告警历史或删除看板，如需变更请走变更评审流程并联系值班同学处理。',
    }))
  }
  return { enforce, baseline_from: 'scope', rules }
}

export type HookAgentId = 'codex' | 'claude' | 'cursor' | 'opencode' | 'pi' | 'antigravity'

const hookMeta: Record<HookAgentId, { config: string; instructions: string; snippet: (bin: string) => string }> = {
  codex: {
    config: '~/.codex/config.toml',
    instructions: '将下面的片段追加到 ~/.codex/config.toml，重启 Codex CLI 后生效。',
    snippet: (bin) => `[mcp_servers.mcp-gateway]\nurl = "http://127.0.0.1:8765/mcp"\n\n[[hooks.session_start]]\ncommand = "${bin}"\nargs = ["hook", "--agent", "codex"]\n`,
  },
  claude: {
    config: '~/.claude/settings.json',
    instructions: '将 hooks 配置合并到 ~/.claude/settings.json 的顶层，保存后新开的会话会自动携带仓库信息。',
    snippet: (bin) => JSON.stringify({
      hooks: { SessionStart: [{ hooks: [{ type: 'command', command: `${bin} hook --agent claude` }] }],
        PreToolUse: [{ matcher: 'mcp__mcp-gateway__.*', hooks: [{ type: 'command', command: `${bin} hook --agent claude --event pre-tool-use` }] }] },
    }, null, 2),
  },
  cursor: {
    config: '~/.cursor/hooks.json',
    instructions: '在 ~/.cursor/hooks.json 中加入下面的 hook，并在 Cursor 设置中启用 Hooks。',
    snippet: (bin) => JSON.stringify({ version: 1, hooks: { beforeMCPExecution: [{ command: `${bin} hook --agent cursor` }] } }, null, 2),
  },
  opencode: {
    config: '~/.config/opencode/plugin/mcp-gateway.js',
    instructions: '保存为 ~/.config/opencode/plugin/mcp-gateway.js，OpenCode 启动时会自动加载。',
    snippet: (bin) => `export const McpGateway = async ({ $ }) => ({\n  "session.created": async () => {\n    await $\`${bin} hook --agent opencode\`\n  },\n})\n`,
  },
  pi: {
    config: '~/.pi/agent/hooks.json',
    instructions: '将下面的内容写入 ~/.pi/agent/hooks.json。',
    snippet: (bin) => JSON.stringify({ onSessionStart: `${bin} hook --agent pi` }, null, 2),
  },
  antigravity: {
    config: '~/.gemini/antigravity/hooks.json',
    instructions: '将下面的内容写入 ~/.gemini/antigravity/hooks.json。',
    snippet: (bin) => JSON.stringify({ hooks: [{ event: 'session_start', command: `${bin} hook --agent antigravity` }] }, null, 2),
  },
}

/** GET /api/scope/hook-snippet?agent=… */
export function hookSnippet(s: ScenarioId, agent: string): Schemas['ScopeSnippetResponse'] {
  const id = (agent in hookMeta ? agent : 'claude') as HookAgentId
  const m = hookMeta[id]
  const bin = scopes(s).hook_bin_path
  return {
    agent: id, config_path: m.config.replace('~', '/Users/nd'), hook_bin_path: bin,
    instructions: m.instructions, mcp_url: 'http://127.0.0.1:8765/mcp', snippet: m.snippet(bin),
  }
}

export type { ScopeOverview, Repository, ScopeRule, ObservedRepo, PolicyOverview, PolicyRule, ServiceGrant, ScopeSnippetResponse, Skill }
