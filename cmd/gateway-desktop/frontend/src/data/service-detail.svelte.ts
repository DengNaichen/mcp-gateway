import type { View } from '$pages/services/detail/view'
import { presentReadiness } from '$pages/services/detail/model'
import { route } from '$lib/router.svelte'
import type { Bootstrap, Server, ServiceReadiness, Tool, Schemas, ConnectionCheck } from './types'
import { servers, server, tools, readiness, checks } from './services'
import { call, refresh, session } from './session.svelte'

const PROBE_CONCURRENCY = 4
const idsCache = new WeakMap<Bootstrap, string[]>()
const viewCache = new WeakMap<Bootstrap, Map<string, View | null>>()

export async function mutate<T>(method: string, ...args: unknown[]) {
  const result = await call<T>(method, ...args)
  await refresh()
  return result
}

export function serviceIDs(s: string): string[] {
  const boot = session.boot
  let hit = idsCache.get(boot)
  if (!hit) {
    hit = servers(s).map((row) => row.id)
    idsCache.set(boot, hit)
  }
  return hit
}

export function buildView(sc: string, id: string): View | null {
  const boot = session.boot
  let byKey = viewCache.get(boot)
  if (!byKey) {
    byKey = new Map()
    viewCache.set(boot, byKey)
  }
  const lang = route.param('lang') === 'en' ? 'en' : 'zh-CN'
  const cacheKey = `${lang}|${sc}|${id}`
  if (byKey.has(cacheKey)) return byKey.get(cacheKey)!

  const row = server(sc, id)
  if (!row) {
    byKey.set(cacheKey, null)
    return null
  }
  const serviceTools = tools(sc, id)
  const fallbackSource: ServiceReadiness = {
    status: row.demo ? 'demo' : row.enabled ? 'unverified' : 'disabled',
    action: row.demo || !row.enabled ? 'none' : 'test_connection',
    missing_vars: null,
    tool_count: serviceTools.length,
    enabled_tools: serviceTools.filter((item) => item.enabled).length,
    credentials: {
      credentials: null,
      persistent: session.boot.credentials_persistent ?? true,
      oauth: row.oauth ? { enabled: true, authorized: false } : null,
      oauth_upgrade: null,
    },
    invoke_failure: null,
  }
  const source = readiness(sc)[id] ?? fallbackSource
  const check = checks(sc)[id]
  const credentials = source.credentials
  const view: View = {
    key: sc + '|' + id,
    sc,
    server: row,
    tools: serviceTools,
    source,
    check,
    readiness: presentReadiness(row, source, check),
    creds: {
      credentials: credentials?.credentials ?? [],
      persistent: !!credentials?.persistent,
      oauth: credentials?.oauth ?? null,
      oauth_upgrade: credentials?.oauth_upgrade ?? null,
    },
  }
  byKey.set(cacheKey, view)
  return view
}

export const actions = {
  sync: (v: View) => mutate<number>('SyncTools', v.server.id),
  setServerEnabled: (v: View, enabled: boolean) => mutate('SetEnabled', v.server.id, enabled),
  deleteService: (v: View) => mutate('RemoveServer', v.server.id),
  saveConfig: (v: View, server: Server) => mutate<Schemas['SavedServer']>('SaveServer', server),
  setWhitelist: (v: View, ids: string[]) => mutate('SetWhitelist', v.server.id, ids),
  patchTool: (v: View, id: string, patch: Partial<Tool>) => mutate('PatchTool', id, patch),
  addHttpTool: (v: View, tool: Tool) => mutate('SaveTool', tool),
  async probe(v: View) {
    const check = await mutate<ConnectionCheck>('TestService', v.server)
    return { ok: check.status === 'ok', message: check.message, check }
  },
  async probeBatch(views: View[]) {
    let passed = 0
    const errors: unknown[] = []
    let nextIndex = 0
    const workers = Array.from({ length: Math.min(PROBE_CONCURRENCY, views.length) }, async () => {
      while (nextIndex < views.length) {
        const view = views[nextIndex++]
        try {
          const check = await call<ConnectionCheck>('TestService', view.server)
          if (check.status === 'ok') passed++
        } catch (error) {
          errors.push(error)
        }
      }
    })
    await Promise.all(workers)
    await refresh()
    return { passed, errors }
  },
  saveCredentials: (v: View, values: Record<string, string>) =>
    mutate('SaveCredentials', v.server.id, values),
  clearOAuth: (v: View) => mutate('ClearOAuth', v.server.id),
  async switchToOAuth(v: View) {
    if (!v.creds.oauth_upgrade) throw new Error('OAuth upgrade unavailable')
    const server = {
      ...v.server,
      kind: 'mcp',
      transport: 'http',
      endpoint: v.creds.oauth_upgrade.endpoint,
      oauth: true,
      enabled: true,
      command: '',
      args: [],
      env: {},
      work_dir: '',
      headers: {},
    }
    await mutate('TestService', server)
  },
}
