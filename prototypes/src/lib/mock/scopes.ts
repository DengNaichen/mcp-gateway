// Repository bindings, per-repo service grants (scope rules), matrix layout and
// the extra deny/approve policy rules. Referenced service ids come from
// services.ts; repository ids are stable across scenarios.
import type { ScenarioId } from './scenario.svelte'
import type { Schemas, Skill } from './types'
import { minutesAgo } from './services'
import { clientAgents, ENDPOINT, HOME, SLUG } from './clients'

type ScopeOverview = Schemas['ScopeOverview']
type Repository = Schemas['Repository']
type ScopeRule = Schemas['ScopeRule']
type ObservedRepo = Schemas['ObservedRepo']
type PolicyOverview = Schemas['PolicyOverview']
type PolicyRule = Schemas['PolicyRule']
type ServiceGrant = Schemas['ServiceGrant']
type ScopeSnippetResponse = Schemas['ScopeSnippetResponse']

export const DIRTY_SERVICE_ID = 'acme-internal-platform-observability-gateway'

const day = (d: number) => new Date(Date.parse('2026-12-05T09:30:00Z') - d * 86_400_000).toISOString()

export const repoIds = {
  gateway: 'repo_8f3a1c52',
  webApp: 'repo_2b97d0e4',
  billing: 'repo_c41e7a96',
  long: 'repo_5d08b3f1',
} as const

export const repos: Record<keyof typeof repoIds, Repository> = {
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

export const HOOK_BIN = `${HOME}/.${SLUG}/bin/${SLUG}-hook`
const nativeMatcher = '^mcp__(?:plugin_[A-Za-z0-9_-]+?_)?mcp[-_]gateway__(discover_tools|invoke_tool)$'
const pretty = (v: unknown) => JSON.stringify(v, null, 2)

/** GET /api/scope/hook-snippet?agent=… (apitypes.ScopeSnippetResponse), see workspace.BuildSnippet. */
export function hookSnippet(_s: ScenarioId, agent: string): Schemas['ScopeSnippetResponse'] {
  const name = clientAgents.find((a) => a.id === agent)?.name ?? agent
  const mcp_url = `${ENDPOINT}?agent=${agent}`
  const native = (sub: string) => ({
    hooks: { PreToolUse: [{ matcher: nativeMatcher, hooks: [{ type: 'command', command: `${HOOK_BIN} ${sub}` }] }] },
  })
  const merge = (path: string) => `确认 ${name} 的 MCP 地址为 ${mcp_url}，并将以下 PreToolUse Hook 合并到 ${path} 后重启会话。`
  switch (agent) {
    case 'claude': {
      const p = `${HOME}/.claude/settings.json`
      return { agent, config_path: p, hook_bin_path: HOOK_BIN, mcp_url, instructions: merge(p), snippet: pretty(native('claude')) }
    }
    case 'codex': {
      const p = `${HOME}/.codex/hooks.json`
      return { agent, config_path: p, hook_bin_path: HOOK_BIN, mcp_url, instructions: merge(p), snippet: pretty(native('codex')) }
    }
    case 'cursor': {
      const p = `${HOME}/.cursor/hooks.json`
      return {
        agent, config_path: p, hook_bin_path: HOOK_BIN, mcp_url,
        instructions: `确认 Cursor 的 MCP 地址为 ${mcp_url}，并将以下 preToolUse 配置合并到 ${p}（仅本机 Cursor 会话支持动态目录签名）。`,
        snippet: pretty({ version: 1, hooks: { preToolUse: [{ matcher: '^MCP:(discover_tools|invoke_tool)$', command: `${HOOK_BIN} cursor` }] } }),
      }
    }
    case 'opencode': {
      const p = `${HOME}/.codex/plugins/${SLUG}/hooks.json`
      return {
        agent, config_path: p, hook_bin_path: HOOK_BIN, mcp_url,
        instructions: `确认 OpenCode v2 的 MCP 地址为 ${mcp_url}，并将以下插件保存至 ${p} 后重启 OpenCode。`,
        snippet: [
          'import { spawn } from "node:child_process";',
          '',
          `const BIN = ${JSON.stringify(HOOK_BIN)};`,
          'const EXTRA_ARGS = [];',
          'const TOOL_RE = /^(?:mcp__(?:plugin_[A-Za-z0-9_-]+?_)?)?(?:mcp[-_]gateway)[-_]{1,2}(discover_tools|invoke_tool)$/;',
          '',
          'function signToolInput(cwd, op, sessionID, input) {',
          '  return new Promise((resolve) => {',
          '    const args = ["sign", "--agent", "opencode", "--cwd", cwd, "--op", op, ...EXTRA_ARGS];',
          '    // spawn BIN, pipe the tool input through stdin, resolve the signed JSON',
          '  });',
          '}',
          '',
          'export default {',
          `  id: ${JSON.stringify(SLUG)},`,
          '  async setup(ctx) {',
          '    await ctx.tool.hook("execute.before", async (event) => { /* sign meta-tool input */ });',
          '  },',
          '};',
        ].join('\n'),
      }
    }
    case 'pi': {
      const p = `${HOME}/.pi/agent/extensions/${SLUG}.ts`
      return {
        agent, config_path: p, hook_bin_path: HOOK_BIN, mcp_url,
        instructions: `确认 Pi 的 MCP 地址为 ${mcp_url}，并将以下扩展保存至 ${p} 后执行 /reload。`,
        snippet: [
          'import { spawn } from "node:child_process";',
          '',
          `const BIN = ${JSON.stringify(HOOK_BIN)};`,
          'const TOOL_RE = /^(?:mcp__(?:plugin_[A-Za-z0-9_-]+?_)?)?(?:mcp[-_]gateway)[-_]{1,2}(discover_tools|invoke_tool)$/;',
          '',
          'export default function (pi) {',
          '  pi.on("tool_call", async (event, ctx) => { /* sign meta-tool input via BIN */ });',
          '}',
        ].join('\n'),
      }
    }
    default: {
      const p = `${HOME}/.gemini/config/hooks.json`
      return {
        agent: 'antigravity', config_path: p, hook_bin_path: HOOK_BIN, mcp_url,
        instructions: `确认 Antigravity（CLI 与桌面端共用 ~/.gemini/config/mcp_config.json）的 MCP 地址为 ${mcp_url}，并将以下 PreToolUse Hook 合并到 ${p} 后重启会话。`,
        snippet: pretty({
          [SLUG]: {
            PreToolUse: [{
              matcher: '^(?:mcp__(?:(?:plugin_)?[A-Za-z0-9_-]+?_)?mcp[-_]gateway__|mcp_(?:mcp[-_]gateway_){1,2})(discover_tools|invoke_tool)$|^call_mcp_tool$',
              hooks: [{ type: 'command', command: `${HOOK_BIN} antigravity`, timeout: 5 }],
            }],
          },
        }),
      }
    }
  }
}

export type { ScopeOverview, Repository, ScopeRule, ObservedRepo, PolicyOverview, PolicyRule, ServiceGrant, ScopeSnippetResponse, Skill }

export const repoActions = {
  mode: async (_v:boolean) => {},
  pick: async () => '/Users/dev/Developer/side-project',
  save: async (req:Schemas['SaveRepositoryRequest']):Promise<Repository> => ({
    id:req.id || crypto.randomUUID(), name:req.name ?? '',remote_hint:req.remote_hint??'',
    git_common_dirs:req.git_common_dirs??[],root_paths:req.path?[req.path]:[],created_at:new Date().toISOString(),
  }),
  remove: async (_id:string) => {},
  layout: async (v:Schemas['ScopeMatrixLayout']) => v,
  grant: async (v:ScopeRule) => v,
  inherit: async (_key:string) => {},
  policy: async (v:PolicyRule) => ({...v,id:v.id||crypto.randomUUID()}),
  removePolicy: async (_id:string) => {},
}
