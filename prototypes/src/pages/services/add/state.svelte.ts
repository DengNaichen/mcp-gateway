// Port of services_add.go serviceAddFormState + services_cli.go (gh preset),
// with the gateway round trips replaced by mock outcomes.
import { t } from '$lib/i18n'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import type { Server } from '$lib/mock/types'
import { addService } from '../list/model.svelte'
import { cliDigestShort } from '../list/format'
import { notify } from '../list/notify.svelte'

export const TAB_STDIO = 0
export const TAB_REMOTE = 1
export const TAB_OPENAPI = 2
export const TAB_PASTE = 3
export const TAB_CLI = 4

const PROTO_STREAMABLE = 'MCP Streamable HTTP'
export const protoSSE = () => t('services.add.proto_sse')
export const protoStreamable = () => PROTO_STREAMABLE

const defaults = () => ({
  show: false,
  tab: 0,
  busy: false,
  errMsg: '',
  id: '',
  name: '',
  description: '',
  command: '',
  argsText: '[]',
  envText: '{}',
  workDir: '',
  endpoint: '',
  remoteProto: PROTO_STREAMABLE,
  remoteOAuth: false,
  headersText: '{}',
  openAPIBaseURL: '',
  openAPISpecURL: '',
  openAPISpecText: '',
  openAPIOpsText: '',
  openAPIHeaders: '{}',
  pasteText: '',
  cliCommand: '',
  cliSHA: '',
  cliToken: '',
})

export const add = $state(defaults())

/** Set by other pages (overview "add service") and consumed by the list page on mount. */
export const pending = $state({ addService: false })
export const requestAddService = () => (pending.addService = true)

export function openAdd(tab: number) {
  add.show = true
  add.tab = tab
  add.errMsg = ''
  add.cliToken = ''
}

export function resetForm() {
  const { show, tab } = add
  Object.assign(add, defaults(), { show, tab })
}

export function applyGHPreset() {
  add.tab = TAB_CLI
  add.errMsg = ''
  add.id = 'gh'
  add.name = 'GitHub CLI'
  if (!add.cliCommand.trim()) add.cliCommand = 'gh'
}

const slugRe = /[^a-z0-9._-]+/g
export function slugServiceID(name: string, fallbackPrefix: string): string {
  const s = name.trim().toLowerCase().replace(slugRe, '-').replace(/^[-._]+|[-._]+$/g, '')
  return s || `${fallbackPrefix}-${Math.floor(Date.now() / 1000) % 100000}`
}

function identity(prefix: string): { id: string; name: string } {
  let name = add.name.trim()
  let id = add.id.trim()
  if (!id) id = slugServiceID(name, prefix)
  if (!name) name = id
  return { id, name }
}

function parseJSON<T>(raw: string, empty: T): T {
  const v = raw.trim()
  if (!v) return empty
  const out = JSON.parse(v) as T | null
  return out ?? empty
}
const stringSlice = (raw: string) => {
  const v = parseJSON<unknown[]>(raw, [])
  if (!Array.isArray(v)) throw new Error('not an array')
  return v.map(String)
}
const stringMap = (raw: string) => {
  const v = parseJSON<Record<string, unknown>>(raw, {})
  if (typeof v !== 'object' || Array.isArray(v)) throw new Error('not an object')
  return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, String(x)]))
}

function buildMCP(): Server {
  const { id, name } = identity('mcp')
  const base = { id, name, description: add.description.trim(), kind: 'mcp', enabled: true }
  if (add.tab === TAB_STDIO) {
    const cmd = add.command.trim()
    if (!cmd) throw new Error(t('services.err.command_required'))
    let args: string[], env: Record<string, string>
    try { args = stringSlice(add.argsText) } catch (e) { throw new Error(t('services.err.args_format', (e as Error).message)) }
    try { env = stringMap(add.envText) } catch (e) { throw new Error(t('services.err.env_format', (e as Error).message)) }
    return { ...base, transport: 'stdio', endpoint: '', command: cmd, args, env, work_dir: add.workDir.trim() || undefined } as Server
  }
  const ep = add.endpoint.trim()
  if (!ep) throw new Error(t('services.err.endpoint_required'))
  let headers: Record<string, string>
  try { headers = stringMap(add.headersText) } catch (e) { throw new Error(t('services.err.headers_format', (e as Error).message)) }
  return { ...base, transport: add.remoteProto === PROTO_STREAMABLE ? 'streamable-http' : 'sse', endpoint: ep, headers, oauth: add.remoteOAuth } as Server
}

function buildOpenAPI(): { server: Server; ops: string[] } {
  const { id, name } = identity('api')
  const baseURL = add.openAPIBaseURL.trim()
  if (!baseURL) throw new Error(t('services.err.base_url_required'))
  let headers: Record<string, string>
  try { headers = stringMap(add.openAPIHeaders) } catch (e) { throw new Error(t('services.err.headers_format', (e as Error).message)) }
  if (!add.openAPISpecText.trim() && !add.openAPISpecURL.trim()) throw new Error(t('services.err.openapi_required'))
  const ops = add.openAPIOpsText.replace(/\n/g, ',').split(',').map((x) => x.trim()).filter(Boolean)
  return { server: { id, name, description: add.description.trim(), kind: 'http', transport: 'http', endpoint: baseURL, headers, enabled: true } as Server, ops }
}

const isHexDigest = (s: string) => /^[0-9a-f]{64}$/.test(s)

function buildCLI(): Server {
  const { id, name } = identity('gh')
  const cmd = add.cliCommand.trim()
  if (!cmd) throw new Error(t('services.err.command_required'))
  const sum = add.cliSHA.trim().toLowerCase()
  if (sum && !isHexDigest(sum)) throw new Error(t('services.cli.err_sha'))
  return {
    id, name, description: add.description.trim(), kind: 'cli', endpoint: '', command: cmd,
    command_sha256: sum || 'a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90',
    env: { GH_TOKEN: '${GH_TOKEN}' }, enabled: true,
  } as Server
}

// ------------------------------------------------------------ paste JSON

const asObj = (v: unknown): Record<string, unknown> | null =>
  v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null
const str = (v: unknown) => (typeof v === 'string' ? v : '')
const marshalMap = (v: unknown) => {
  const m = asObj(v)
  return m && Object.keys(m).length ? JSON.stringify(Object.fromEntries(Object.keys(m).sort().map((k) => [k, String(m[k])])), null, 2) : '{}'
}
const marshalSlice = (v: unknown) => (Array.isArray(v) && v.length ? JSON.stringify(v.map(String), null, 2) : '[]')

export function parsePasteJSON() {
  add.errMsg = ''
  let raw: Record<string, unknown> | null
  try {
    raw = asObj(JSON.parse(add.pasteText))
  } catch (e) {
    add.errMsg = t('services.err.json_parse', (e as Error).message)
    return
  }
  if (!raw) {
    add.errMsg = t('services.err.json_parse', 'json: cannot unmarshal into Go value of type map[string]interface {}')
    return
  }
  const kind = str(raw.kind)
  if (kind) return applyGatewayServerPaste(raw, kind)
  applyMCPServersPaste(raw)
}

function applyGatewayServerPaste(raw: Record<string, unknown>, kind: string) {
  if (str(raw.id)) add.id = str(raw.id)
  add.name = str(raw.name) || add.id
  add.description = str(raw.description)
  if (kind === 'cli') {
    add.cliCommand = str(raw.command)
    add.cliSHA = str(raw.command_sha256)
    add.tab = TAB_CLI
  } else if (kind === 'http') {
    add.openAPIBaseURL = str(raw.endpoint)
    add.openAPIHeaders = marshalMap(raw.headers)
    add.tab = TAB_OPENAPI
  } else if (str(raw.transport) === 'stdio') {
    add.command = str(raw.command)
    add.workDir = str(raw.work_dir)
    add.argsText = marshalSlice(raw.args)
    add.envText = marshalMap(raw.env)
    add.tab = TAB_STDIO
  } else {
    add.endpoint = str(raw.endpoint)
    add.headersText = marshalMap(raw.headers)
    add.remoteOAuth = raw.oauth === true
    add.tab = TAB_REMOTE
  }
}

function applyMCPServersPaste(raw: Record<string, unknown>) {
  let srvName = 'my-server'
  let entry: Record<string, unknown> | null = raw
  const servers = asObj(raw.mcpServers)
  if (servers) {
    const keys = Object.keys(servers)
    if (keys.length !== 1) {
      add.errMsg = t('services.add.paste_single')
      return
    }
    srvName = keys[0]
    entry = asObj(servers[srvName])
  }
  if (!entry) {
    add.errMsg = t('services.add.paste_unrecognized')
    return
  }
  add.name = srvName
  add.id = slugServiceID(srvName, 'mcp')
  if (str(entry.command)) {
    add.command = str(entry.command)
    add.workDir = str(entry.cwd)
    add.argsText = marshalSlice(entry.args)
    add.envText = marshalMap(entry.env)
    add.tab = TAB_STDIO
    return
  }
  add.endpoint = str(entry.url)
  add.headersText = marshalMap(entry.headers)
  add.remoteOAuth = entry.oauth === true
  add.remoteProto = str(entry.type).toLowerCase() === 'sse' ? protoSSE() : PROTO_STREAMABLE
  add.tab = TAB_REMOTE
}

// ------------------------------------------------------------ submit (mock)

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

async function finish(s: ScenarioId, server: Server, toolCount: number, msg: string) {
  addService(s, server, toolCount)
  add.busy = false
  add.show = false
  resetForm()
  notify(msg)
}

export async function submit(s: ScenarioId) {
  if (add.busy) return
  add.errMsg = ''
  try {
    if (add.tab === TAB_STDIO || add.tab === TAB_REMOTE) {
      const server = buildMCP()
      add.busy = true
      if (server.oauth) notify(t('services.toast.oauth_opened', server.name))
      await sleep(server.oauth ? 1400 : 900)
      await finish(s, server, 5, t('services.toast.connected'))
    } else if (add.tab === TAB_OPENAPI) {
      const { server, ops } = buildOpenAPI()
      add.busy = true
      await sleep(900)
      const imported = ops.length || 12
      await finish(s, server, imported, t('services.toast.openapi_imported', imported, server.name))
    } else if (add.tab === TAB_CLI) {
      const server = buildCLI()
      add.busy = true
      await sleep(900)
      await finish(s, server, 3, t('services.cli.toast_registered', cliDigestShort(server.command_sha256 ?? '')))
    }
  } catch (e) {
    add.busy = false
    add.errMsg = (e as Error).message
  }
}
