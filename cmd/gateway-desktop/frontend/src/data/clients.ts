import { session, call } from './session.svelte'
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
  installPath?: string
  resolvedPath?: string
  inPath: boolean
}

export type ClientsSnapshot = {
  loaded?: boolean
  geminiCommand: string
  showGemini: boolean
  prompts: Record<string, string>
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
export const clientVerificationPrompt = (snap: ClientsSnapshot, id: string) => snap.prompts[id] ?? ''
export const changeClients = (_snap: ClientsSnapshot, kind: string, id = '', action = '') =>
  call<ClientsSnapshot>('ClientAction', kind, id, action)

export const revealClient = (id: string, path: string) => call<void>('RevealClient', id, path)
export const geminiCommand = (snap: ClientsSnapshot) => snap.geminiCommand
export const showGemini = (snap: ClientsSnapshot) => snap.showGemini
