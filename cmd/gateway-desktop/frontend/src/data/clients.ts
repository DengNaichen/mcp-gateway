import { session } from './session.svelte'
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


export type PluginAction = 'install' | 'update' | 'remove'
export type ConfigAction = 'write' | 'update' | 'revoke'
export const clientsSnapshot = (_: string) => session.clients
export const clientsNavCount = (_: string) => session.clients.plugins.length || session.clients.configs.length
export const applyPluginAction = (_snap: ClientsSnapshot, _id: string, _action: PluginAction) => '请在原生窗口中管理客户端'
export const applyConfigAction = (_snap: ClientsSnapshot, _id: string, _action: ConfigAction) => '请在原生窗口中管理客户端'
export const clientVerificationPrompt = (snap: ClientsSnapshot, id: string) => [id, snap.endpoint].join(' · ')
