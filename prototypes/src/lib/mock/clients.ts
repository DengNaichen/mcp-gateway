// Connected-clients page data. Client state is desktop-local (not in the
// OpenAPI contract): it comes from the Go managers running on the user's
// machine, so these types mirror the Go structs the page renders.
//   ClientPluginStatus -> internal/clientplugin/types.go `Status`
//   ClientConfigStatus -> internal/clientconfig/config.go `Status` (legacy global MCP)
//   ClientCli          -> the inputs of clients_cli.go RenderClientCLI
//   ClientsSnapshot    -> cmd/gateway-desktop/internal/app/clients.go `ClientsPageState`
// Go compares localized `State` strings; here `state` holds the i18n key
// (`client.state.*`) and the page runs it through t(). detail / warnings are
// already localized (mock functions call t() like the Go managers do).
import { t } from '$lib/i18n'
import type { ScenarioId } from './scenario.svelte'
import type { Schemas } from './types'

export type ClientStateKey =
  | 'client.state.installed'
  | 'client.state.not-installed'
  | 'client.state.upgradable'
  | 'client.state.existing-plugin'
  | 'client.state.config-changed'
  | 'client.state.config-error'
  | 'client.state.record-error'
  | 'client.state.update-required'
  | 'client.state.disabled'
  | 'client.state.configured'
  | 'client.state.not-configured'
  | 'client.state.existing-config'
  | 'client.state.read-failed'

export type ClientPluginStatus = {
  id: string
  name: string
  path: string
  state: ClientStateKey
  detail?: string
  installed_version?: string
  target_version?: string
  available_version?: string
  cli_available: boolean
  has_legacy_mcp: boolean
  can_install: boolean
  can_update: boolean
  can_remove: boolean
  warnings?: string[]
}

export type ClientConfigStatus = {
  id: string
  name: string
  path: string
  state: ClientStateKey
  detail: string
  can_write: boolean
  can_update: boolean
  can_revoke: boolean
}

export type ClientCli = {
  /** buildinfo CLI name, e.g. mgw */
  name: string
  /** ~/<BundledRelativePath> */
  relPath: string
  installed: boolean
  linked: boolean
  /** Login shell PATH ("" = unknown, hint hidden). */
  loginPath: string
  inPath: boolean
}

export type ClientsSnapshot = {
  /** buildinfo.Current().Slug and Core.ClientEndpoint(). */
  slug: string
  endpoint: string
  /** nil ClientPlugins in Go: the page falls back to the legacy config list. */
  pluginsAvailable: boolean
  /** ClientPlugins.SupportsReleaseUpdates(): shows "检查插件更新" instead of "刷新状态". */
  supportsReleaseUpdates: boolean
  plugins: ClientPluginStatus[]
  configs: ClientConfigStatus[]
  cli: ClientCli
  /** Simulated failures, keyed `plugin:<id>:<action>` / `config:<id>:<action>` / `check`. */
  failures: Record<string, string>
  /** Last successful release check (time.DateTime), used by the check failure message. */
  lastCheckSuccess: string
}

export const clientAgents = [
  { id: 'codex', name: 'Codex CLI' },
  { id: 'claude', name: 'Claude Code' },
  { id: 'cursor', name: 'Cursor' },
  { id: 'opencode', name: 'OpenCode v2' },
  { id: 'pi', name: 'Pi' },
  { id: 'antigravity', name: 'Antigravity' },
] as const

export const SLUG = 'mcp-gateway'
export const ENDPOINT = 'http://127.0.0.1:8788/mcp'
export const HOME = '/Users/dev'
const PLUGIN_VERSION = '0.3.2'
const NEXT_VERSION = '0.3.3'

const cfgPaths: Record<string, string> = {
  codex: '.codex/config.toml',
  claude: '.claude.json',
  cursor: '.cursor/mcp.json',
  opencode: '.config/opencode/opencode.json',
  pi: '.pi/agent/mcp.json',
  antigravity: '.gemini/config/mcp_config.json',
}

function plugin(id: string, over: Partial<ClientPluginStatus> = {}): ClientPluginStatus {
  const agent = clientAgents.find((a) => a.id === id)!
  return {
    id, name: agent.name, path: `${HOME}/${cfgPaths[id]}`,
    state: 'client.state.not-installed', target_version: PLUGIN_VERSION,
    cli_available: true, has_legacy_mcp: false,
    can_install: true, can_update: false, can_remove: false,
    ...over,
  }
}

const installed = (id: string, over: Partial<ClientPluginStatus> = {}) =>
  plugin(id, {
    state: 'client.state.installed', installed_version: PLUGIN_VERSION,
    can_install: false, can_remove: true, ...over,
  })

function config(id: string, over: Partial<ClientConfigStatus>): ClientConfigStatus {
  const agent = clientAgents.find((a) => a.id === id)!
  return {
    id, name: agent.name, path: `${HOME}/${cfgPaths[id]}`,
    state: 'client.state.not-configured', detail: '',
    can_write: true, can_update: false, can_revoke: false,
    ...over,
  }
}
const configured = (id: string, over: Partial<ClientConfigStatus> = {}) =>
  config(id, { state: 'client.state.configured', can_write: false, can_revoke: true, ...over })
const notConfigured = (id: string) => config(id, {})

// Go's %w verb is not supported by the shared t(); substitute it here.
const tw = (key: string, err: string) => t(key).replace('%w', err)

const trustWarning = () => [t('client.warn-codex-trust-hook')]

const cli = (over: Partial<ClientCli> = {}): ClientCli => ({
  name: 'mgw', relPath: `.${SLUG}/bin/mgw`,
  installed: true, linked: true,
  loginPath: '/usr/local/bin:/usr/bin:/bin:/Users/dev/.local/bin', inPath: true,
  ...over,
})

const ids = clientAgents.map((a) => a.id)

function base(over: Partial<ClientsSnapshot>): ClientsSnapshot {
  return {
    slug: SLUG, endpoint: ENDPOINT, pluginsAvailable: true, supportsReleaseUpdates: true,
    plugins: [], configs: [], cli: cli(), failures: {}, lastCheckSuccess: '2026-12-04 21:12:08',
    ...over,
  }
}

function build(s: ScenarioId): ClientsSnapshot {
  switch (s) {
    case 'healthy':
      return base({
        plugins: ids.map((id) => installed(id)),
        configs: ids.map(notConfigured),
      })

    case 'attention':
      return base({
        plugins: [
          installed('codex', {
            state: 'client.state.disabled', can_update: true,
            detail: t('client.detail-codex-disabled'),
          }),
          plugin('claude', {
            state: 'client.state.existing-plugin', can_install: false,
            detail: t('client.detail-claude-foreign-plugin'),
          }),
          installed('cursor', {
            installed_version: '0.3.0', can_update: true, available_version: NEXT_VERSION, target_version: NEXT_VERSION,
            warnings: [t('client.warn-plugin-needs-newer-app', '0.3.4')],
          }),
          plugin('opencode', {
            state: 'client.state.config-error', can_install: false,
            detail: '解析 OpenCode opencode.json 失败: jsonc: unexpected token at line 14',
          }),
          plugin('pi', {
            state: 'client.state.record-error', can_install: false,
            detail: tw('client.err-install-record-corrupt', 'unexpected end of JSON input'),
          }),
          plugin('antigravity', {
            cli_available: false, can_install: false, has_legacy_mcp: true,
            state: 'client.state.upgradable', detail: t('client.detail-antigravity-legacy'),
            warnings: [t('client.warn-antigravity-legacy-path')],
          }),
        ],
        configs: [
          config('codex', { state: 'client.state.read-failed', can_write: false, detail: t('client.err-path-not-regular-file') }),
          config('claude', { state: 'client.state.existing-config', can_write: false, can_update: true, detail: t('client.err-existing-needs-update') }),
          configured('cursor', { can_update: true, state: 'client.state.config-changed', detail: t('client.detail-endpoint-changed') }),
          notConfigured('opencode'),
          notConfigured('pi'),
          configured('antigravity'),
        ],
        // Unreachable login shell PATH hint + failing actions to show the alert boxes.
        cli: cli({ inPath: false, loginPath: '/usr/local/bin:/usr/bin:/bin' }),
        failures: {
          'plugin:codex:update': t('client.err-plugin-file-modified', `${HOME}/.codex/plugins/${SLUG}/hooks.json`),
          'config:claude:update': t('client.err-modified-just-now'),
          check: 'Get "https://api.github.com/repos/mcp-gateway/releases/latest": context deadline exceeded',
        },
      })

    case 'first-run':
      return base({
        supportsReleaseUpdates: false,
        plugins: [
          plugin('codex', { warnings: trustWarning() }),
          plugin('claude'),
          plugin('cursor'),
          plugin('opencode'),
          plugin('pi', { cli_available: false, can_install: false, detail: t('client.detail-pi-cli-missing') }),
          plugin('antigravity'),
        ],
        configs: ids.map(notConfigured),
        cli: cli({ installed: false, linked: false }),
      })

    case 'empty':
      // ClientPlugins == nil: only the legacy global MCP list is rendered.
      return base({
        pluginsAvailable: false, supportsReleaseUpdates: false,
        configs: [
          configured('codex'),
          config('claude', { state: 'client.state.existing-config', can_write: false, can_update: true, detail: t('client.detail-endpoint-changed') }),
          notConfigured('cursor'),
          config('opencode', { state: 'client.state.config-error', can_write: false, detail: t('client.detail-external-modification') }),
          notConfigured('pi'),
          notConfigured('antigravity'),
        ],
        cli: cli({ linked: false }),
      })

    case 'dirty': {
      const longHome = `${HOME}/Library/Mobile Documents/com~apple~CloudDocs/工作区/超长目录名称用于测试路径溢出/dotfiles`
      const long = build('default')
      long.plugins = long.plugins.map((p) => ({ ...p, path: `${longHome}/${cfgPaths[p.id]}` }))
      long.configs = long.configs.map((c) => ({ ...c, path: `${longHome}/${cfgPaths[c.id]}` }))
      const pi = long.plugins.find((p) => p.id === 'pi')!
      pi.warnings = [`${t('client.warn-codex-trust-hook')} · ${t('client.warn-antigravity-legacy-path')}`]
      return long
    }

    default:
      return base({
        plugins: [
          installed('codex', { warnings: trustWarning() }),
          installed('claude', { installed_version: '0.3.1', can_update: true, available_version: NEXT_VERSION, target_version: NEXT_VERSION }),
          installed('cursor'),
          plugin('opencode', { state: 'client.state.upgradable', has_legacy_mcp: true, detail: t('client.detail-opencode-legacy') }),
          plugin('pi', { cli_available: false, can_install: false, detail: t('client.detail-pi-cli-missing') }),
          installed('antigravity', { warnings: [t('client.warn-antigravity-legacy-path')] }),
        ],
        configs: [
          notConfigured('codex'),
          configured('claude'),
          configured('cursor', { can_update: true, state: 'client.state.config-changed', detail: t('client.detail-endpoint-changed') }),
          configured('opencode'),
          notConfigured('pi'),
          notConfigured('antigravity'),
        ],
      })
  }
}

export function clientsSnapshot(s: ScenarioId): ClientsSnapshot {
  return build(s)
}

/** macOS app.ClientsPageState.ClientsNavBadge, including the manual Gemini row. */
export function clientsNavCount(s: ScenarioId): number {
  const snap = build(s)
  return (snap.plugins.length || snap.configs.length) + 1
}

// ------------------------------------------------------------ simulated actions

export type PluginAction = 'install' | 'update' | 'remove'
export type ConfigAction = 'write' | 'update' | 'revoke'

/** Returns an error message, or '' after mutating `snap` (a working copy). */
export function applyPluginAction(snap: ClientsSnapshot, id: string, action: PluginAction): string {
  const fail = snap.failures[`plugin:${id}:${action}`]
  if (fail) return fail
  const row = snap.plugins.find((p) => p.id === id)
  if (!row) return t('ops.unknown-plugin-action')
  if (action === 'remove') {
    Object.assign(row, {
      state: 'client.state.not-installed', installed_version: '', available_version: '',
      can_remove: false, can_update: false, can_install: row.cli_available, detail: '',
    })
  } else {
    Object.assign(row, {
      state: 'client.state.installed', installed_version: row.available_version || row.target_version || PLUGIN_VERSION,
      available_version: '', can_install: false, can_update: false, can_remove: true, detail: '',
    })
  }
  return ''
}

export function applyConfigAction(snap: ClientsSnapshot, id: string, action: ConfigAction): string {
  const fail = snap.failures[`config:${id}:${action}`]
  if (fail) return fail
  const row = snap.configs.find((c) => c.id === id)
  if (!row) return t('ops.unknown-config-action')
  if (action === 'revoke') {
    Object.assign(row, { state: 'client.state.not-configured', detail: '', can_write: true, can_update: false, can_revoke: false })
  } else {
    Object.assign(row, { state: 'client.state.configured', detail: '', can_write: false, can_update: false, can_revoke: true })
  }
  // A plugin row that is not installed shows the legacy-migration state while a global MCP entry exists.
  const p = snap.plugins.find((x) => x.id === id)
  if (p && (p.state === 'client.state.not-installed' || p.state === 'client.state.upgradable')) {
    p.has_legacy_mcp = action !== 'revoke'
    p.state = p.has_legacy_mcp ? 'client.state.upgradable' : 'client.state.not-installed'
  }
  return ''
}

// ------------------------------------------------------------ prompts and snippets

/** clientplugin.Manager.VerificationPrompt. */
export function clientVerificationPrompt(snap: ClientsSnapshot, id: string): string {
  const name = clientAgents.find((a) => a.id === id)?.name ?? id
  return (
    `Verify the MCP Gateway (${name}) official plugin connection at ${snap.endpoint}?agent=${id}:\n` +
    `1. Confirm the \`${snap.slug}\` MCP server is connected and its plugin/skill instructions are loaded.\n` +
    '2. Call `discover_tools` with `{"intent": "list available gateway capabilities"}`.\n' +
    '3. Report the discovered tool IDs and whether workspace scope signing succeeded, or stop and report any exact error (`scope_required`, auth, or connection failure).'
  )
}

export async function changeClients(snap: ClientsSnapshot, kind: string, id = '', action = '') {
  let message = ''
  if (kind === 'plugin') message = applyPluginAction(snap, id, action as PluginAction)
  if (kind === 'config') message = applyConfigAction(snap, id, action as ConfigAction)
  if (kind === 'updates') message = snap.failures.check ?? ''
  if (message) throw new Error(message)
  return snap
}

export async function revealClient(_id:string,_path:string){}
export const geminiCommand=(snap:ClientsSnapshot)=>`~/.mcp-gateway/bin/mgw mcp-stdio -url '${snap.endpoint}?agent=gemini'`
export const showGemini=(_snap:ClientsSnapshot)=>true
