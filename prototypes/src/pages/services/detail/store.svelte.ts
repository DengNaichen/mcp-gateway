// Session-local state for the detail page: the desktop talks to the gateway
// and refreshes its registry; the prototype has no backend, so every mutation
// is an overlay on the scenario's mock data, keyed `${scenario}|${id}` so
// switching scenario starts clean.
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import * as reg from '$lib/mock/services'
import type {
  ConnectionCheck, CredentialStatus, Server, ServiceReadiness, Tool,
} from '$lib/mock/types'
import { isCLI, presentReadiness, type Readiness } from './model'

type OAuthStatus = { enabled?: boolean; authorized?: boolean }
type Upgrade = { title: string; endpoint: string; homepage?: string }
type Health = { status: string; action: string; check: ConnectionCheck; oauth?: boolean }

export interface Creds {
  credentials: CredentialStatus[]
  persistent: boolean
  oauth: OAuthStatus | null
  oauth_upgrade: Upgrade | null
}

export interface View {
  key: string
  sc: ScenarioId
  server: Server
  tools: Tool[]
  source: ServiceReadiness
  check: ConnectionCheck | undefined
  creds: Creds
  readiness: Readiness
}

const live = $state({
  tools: {} as Record<string, Partial<Tool>>,
  servers: {} as Record<string, { enabled?: boolean; upgraded?: boolean }>,
  health: {} as Record<string, Health>,
  creds: {} as Record<string, Record<string, 'saved' | 'cleared'>>,
  oauth: {} as Record<string, boolean>,
  httpTools: {} as Record<string, Tool[]>,
  deleted: {} as Record<string, boolean>,
  config: {} as Record<string, Server>,
})

export const keyOf = (sc: ScenarioId, id: string) => `${sc}|${id}`

const added = $state<Record<string, { server: Server; toolCount: number }>>({})

export function addService(sc: ScenarioId, server: Server, toolCount: number) {
  const key = keyOf(sc, server.id)
  if (live.deleted[key]) {
    delete live.deleted[key]
    delete live.config[key]
    delete live.servers[key]
    delete live.creds[key]
    delete live.oauth[key]
    delete live.health[key]
    delete live.httpTools[key]
    for (const id of Object.keys(live.tools)) if (id.startsWith(`${key}.`)) delete live.tools[id]
  }
  added[key] = { server, toolCount }
}

export function serviceIDs(sc: ScenarioId): string[] {
  return [...new Set([
    ...reg.servers(sc).map((server) => server.id),
    ...Object.keys(added).filter((key) => key.startsWith(`${sc}|`)).map((key) => key.slice(sc.length + 1)),
  ])]
}

// ------------------------------------------------------------------ view

/** The gateway's ?oauth_upgrade hint: a missing-token Notion can move to its hosted OAuth endpoint. */
const upgradeFor = (s: Server): Upgrade | null =>
  s.id === 'notion' ? { title: 'Notion', endpoint: 'https://mcp.notion.com/mcp', homepage: 'https://www.notion.so' } : null

export function buildView(sc: ScenarioId, id: string): View | null {
  const key = keyOf(sc, id)
  const installed = added[key]
  const base = installed?.server ?? reg.server(sc, id)
  if (!base || live.deleted[key]) return null
  const ov = live.servers[key]
  const h = live.health[key]
  const baseSource = installed ? { status: 'ready', action: 'none', invoke_failure: null } : reg.readiness(sc)[id]
  const baseCheck = reg.checks(sc)[id]

  let server: Server = { ...base, enabled: ov?.enabled ?? base.enabled }
  const upgrade = ov?.upgraded ? null : (baseSource.status === 'missing_credentials' ? upgradeFor(base) : null)
  if (ov?.upgraded && upgrade === null) {
    const u = upgradeFor(base)!
    server = { ...server, kind: 'mcp', transport: 'streamable-http', endpoint: u.endpoint, oauth: true, headers: undefined, env: undefined, command: '', args: undefined }
  }

  server = { ...server, ...live.config[key], enabled: ov?.enabled ?? server.enabled }
  const baseTools: Tool[] = installed ? Array.from({ length: installed.toolCount }, (_, index) => ({
    id: `${id}.tool_${index + 1}`, server_id: id, name: `tool_${index + 1}`, description: '',
    enabled: true, read_only: true, tags: [], input_schema: {},
  })) : reg.tools(sc, id)
  const tools = [...baseTools, ...(live.httpTools[key] ?? [])].map((x) => ({ ...x, ...live.tools[`${sc}|${x.id}`] }))
  const counts = { enabled: tools.filter((x) => x.enabled).length, ro: tools.some((x) => x.read_only) }

  let entries = reg.credentials(sc, id)
  if (isCLI(base) && entries.length === 0) entries = [{ name: 'GH_TOKEN', configured: true, saved: true, environment: false }]
  if (ov?.upgraded) entries = []
  const credOv = live.creds[key] ?? {}
  entries = entries.map((e) => {
    const o = credOv[e.name]
    if (o === 'saved') return { ...e, saved: true, configured: true }
    if (o === 'cleared') return { ...e, saved: false, configured: e.environment }
    return e
  })
  const missing = entries.filter((e) => !e.configured).map((e) => e.name)

  const authorized = live.oauth[key] ?? h?.oauth ?? baseSource.status !== 'oauth_required'
  const oauth: OAuthStatus | null = server.oauth ? { enabled: true, authorized } : null
  const creds: Creds = { credentials: entries, persistent: true, oauth, oauth_upgrade: upgrade }

  // Derive status the way the gateway would after the overlay's mutations.
  let status = baseSource.status
  let action = baseSource.action
  if (!server.enabled) { status = 'disabled'; action = 'none' }
  else {
    if (status === 'disabled') { status = 'unverified'; action = 'test_connection' }
    if (h) { status = h.status; action = h.action }
    const live2 = ['ready', 'unverified', 'connection_failed', 'invoke_failed', 'no_open_tools']
    if (status === 'missing_credentials' && missing.length === 0) { status = 'unverified'; action = 'test_connection' }
    else if (missing.length > 0 && live2.includes(status)) { status = 'missing_credentials'; action = 'fill_credentials' }
    if (oauth && !authorized && live2.includes(status)) { status = 'oauth_required'; action = 'oauth_sign_in' }
    else if (status === 'oauth_required' && authorized) { status = 'unverified'; action = 'test_connection' }
    if (status === 'ready' && counts.enabled === 0) { status = 'no_open_tools'; action = counts.ro ? 'open_read_only_tools' : 'none' }
    else if (status === 'no_open_tools' && counts.enabled > 0) { status = 'ready'; action = 'none' }
    else if (status === 'no_open_tools') action = counts.ro ? 'open_read_only_tools' : 'none'
  }
  const check = h?.check ?? baseCheck
  const source: ServiceReadiness = {
    status, action,
    missing_vars: missing.length ? missing : null,
    tool_count: tools.length, enabled_tools: counts.enabled,
    credentials: { credentials: entries, persistent: true, oauth: oauth as never, oauth_upgrade: upgrade },
    invoke_failure: h ? null : baseSource.invoke_failure,
  }
  return { key, sc, server, tools, source, check, creds, readiness: presentReadiness(server, source, check) }
}

// ---------------------------------------------------------------- mutations

export const actions = {
  setServerEnabled(v: View, enabled: boolean) {
    live.servers[v.key] = { ...live.servers[v.key], enabled }
  },
  deleteService(v: View) {
    live.deleted[v.key] = true
  },
  saveConfig(v: View, server: Server) {
    live.config[v.key] = server
  },
  setWhitelist(v: View, ids: string[]) {
    for (const x of v.tools) live.tools[`${v.sc}|${x.id}`] = { ...live.tools[`${v.sc}|${x.id}`], enabled: ids.includes(x.id) }
  },
  patchTool(v: View, id: string, patch: Partial<Tool>) {
    live.tools[`${v.sc}|${id}`] = { ...live.tools[`${v.sc}|${id}`], ...patch }
  },
  addHttpTool(v: View, tool: Tool) {
    live.httpTools[v.key] = [...(live.httpTools[v.key] ?? []), tool]
  },
  /** Mock of TestSource: deterministic per current status so edge states stay inspectable. */
  probe(v: View): { ok: boolean; message: string; check: ConnectionCheck } {
    const now = new Date().toISOString()
    const st = v.source.status
    if (st === 'missing_credentials' || st === 'connection_failed') {
      const detail = st === 'missing_credentials'
        ? `POST ${v.server.endpoint || v.server.command} → 401 {"message":"missing credentials"}`
        : (v.check?.detail ?? '')
      return { ok: false, message: '连接失败: 401 Unauthorized', check: { status: 'error', message: '连接失败: 401 Unauthorized', detail, checked_at: now, stale: false } }
    }
    const message = `已连接 · ${v.tools.length} 个工具`
    return { ok: true, message, check: { status: 'ok', message, tool_count: v.tools.length, checked_at: now, stale: false } }
  },
  applyProbe(v: View, r: { ok: boolean; check: ConnectionCheck }) {
    const prev = live.health[v.key]
    if (!r.ok) {
      live.health[v.key] = { status: v.source.status, action: v.source.action, check: r.check, oauth: prev?.oauth }
      return
    }
    live.health[v.key] = { status: 'ready', action: 'none', check: r.check, oauth: v.creds.oauth ? true : undefined }
    if (v.creds.oauth) live.oauth[v.key] = true
  },
  saveCredentials(v: View, values: Record<string, string>) {
    const o = { ...(live.creds[v.key] ?? {}) }
    for (const [name, val] of Object.entries(values)) o[name] = val === '' ? 'cleared' : 'saved'
    live.creds[v.key] = o
    delete live.health[v.key]
  },
  clearOAuth(v: View) {
    live.oauth[v.key] = false
    delete live.health[v.key]
  },
  switchToOAuth(v: View) {
    live.servers[v.key] = { ...live.servers[v.key], upgraded: true }
    live.oauth[v.key] = true
    const now = new Date().toISOString()
    live.health[v.key] = { status: 'ready', action: 'none', oauth: true, check: { status: 'ok', message: `已连接 · ${v.tools.length} 个工具`, tool_count: v.tools.length, checked_at: now, stale: false } }
  },
}
