import type { View } from '$pages/services/detail/view'
import { presentReadiness } from '$pages/services/detail/model'
import { route } from '@mcp-gateway/ui/core/router.svelte'
import type { Bootstrap, Server, ServiceReadiness, Tool, Schemas, ConnectionCheck } from './types'
import { servers, server, tools, readiness, checks } from './services'
import { call, refresh, session } from './session.svelte'

const PROBE_CONCURRENCY = 4
const REFRESH_COALESCE_MS = 60
const idsCache = new WeakMap<Bootstrap, string[]>()
const viewCache = new WeakMap<Bootstrap, Map<string, View | null>>()

type BoolOverlay = {
  value: boolean
  prev: boolean
  hadSettled: boolean
  seq: number
  settled: boolean
}

const serverEnabledOverlay = $state<Record<string, BoolOverlay>>({})
const toolEnabledOverlay = $state<Record<string, Record<string, BoolOverlay>>>({})

let seqCounter = 0
let inFlightOptimistic = 0
let refreshTimer: ReturnType<typeof setTimeout> | undefined
let pendingRefresh: Promise<void> | null = null

function pruneSettledOverlays() {
  for (const [serverId, entry] of Object.entries(serverEnabledOverlay)) {
    if (entry.settled) delete serverEnabledOverlay[serverId]
  }
  for (const [serverId, toolMap] of Object.entries(toolEnabledOverlay)) {
    for (const [toolId, entry] of Object.entries(toolMap)) {
      if (entry.settled) delete toolMap[toolId]
    }
    if (Object.keys(toolMap).length === 0) delete toolEnabledOverlay[serverId]
  }
}

export function flushOptimisticRefresh(): Promise<void> {
  if (refreshTimer !== undefined) {
    clearTimeout(refreshTimer)
    refreshTimer = undefined
  }
  if (pendingRefresh) return pendingRefresh
  pendingRefresh = refresh()
    .then(() => {
      pruneSettledOverlays()
    })
    .catch(() => {
      // Preserve last snapshot; polling will reconcile later.
    })
    .finally(() => {
      pendingRefresh = null
      const hasMoreSettled =
        Object.values(serverEnabledOverlay).some((e) => e.settled) ||
        Object.values(toolEnabledOverlay).some((m) => Object.values(m).some((e) => e.settled))
      if (inFlightOptimistic === 0 && hasMoreSettled) {
        scheduleOptimisticRefresh()
      }
    })
  return pendingRefresh
}

function scheduleOptimisticRefresh() {
  if (inFlightOptimistic > 0) return
  if (refreshTimer !== undefined) clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => {
    refreshTimer = undefined
    void flushOptimisticRefresh()
  }, REFRESH_COALESCE_MS)
}

function deriveOptimisticSource(base: View, row: Server, srvTools: Tool[]): ServiceReadiness {
  const enabledCount = srvTools.filter((item) => item.enabled).length
  const hasReadOnly = srvTools.some((item) => item.read_only)
  let status = base.source.status
  let action = base.source.action
  if (!row.enabled) {
    status = 'disabled'
    action = 'none'
  } else {
    if (status === 'disabled') {
      status = base.check?.status === 'ok' ? 'ready' : 'unverified'
      action = status === 'ready' ? 'none' : 'test_connection'
    }
    if (status === 'ready' && enabledCount === 0) {
      status = 'no_open_tools'
      action = hasReadOnly ? 'open_read_only_tools' : 'none'
    } else if (status === 'no_open_tools' && enabledCount > 0) {
      status = 'ready'
      action = 'none'
    }
  }
  return {
    ...base.source,
    status,
    action,
    tool_count: srvTools.length,
    enabled_tools: enabledCount,
  }
}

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

function buildBaseView(sc: string, id: string): View | null {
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

export function buildView(sc: string, id: string): View | null {
  const base = buildBaseView(sc, id)
  if (!base) return null
  const srvOv = serverEnabledOverlay[id]
  const toolMap = toolEnabledOverlay[id]
  const hasToolOv = toolMap !== undefined && Object.keys(toolMap).length > 0
  if (!srvOv && !hasToolOv) return base

  const row = srvOv ? { ...base.server, enabled: srvOv.value } : base.server
  const srvTools = hasToolOv
    ? base.tools.map((item) => {
        const ov = toolMap![item.id]
        return ov ? { ...item, enabled: ov.value } : item
      })
    : base.tools
  const source = deriveOptimisticSource(base, row, srvTools)
  return {
    ...base,
    server: row,
    tools: srvTools,
    source,
    readiness: presentReadiness(row, source, base.check),
  }
}

async function optimisticSetServerEnabled(v: View, enabled: boolean) {
  const serverId = v.server.id
  const existing = serverEnabledOverlay[serverId]
  const prev = existing ? existing.value : v.server.enabled
  const hadSettled = existing ? existing.settled : false
  const seq = ++seqCounter
  serverEnabledOverlay[serverId] = { value: enabled, prev, hadSettled, seq, settled: false }
  inFlightOptimistic += 1
  try {
    await call('SetEnabled', serverId, enabled)
    if (serverEnabledOverlay[serverId]?.seq === seq) {
      serverEnabledOverlay[serverId] = { ...serverEnabledOverlay[serverId], settled: true }
    }
  } catch (error) {
    if (serverEnabledOverlay[serverId]?.seq === seq) {
      if (hadSettled) {
        serverEnabledOverlay[serverId] = { value: prev, prev, hadSettled: false, seq, settled: true }
      } else {
        delete serverEnabledOverlay[serverId]
      }
    }
    throw error
  } finally {
    inFlightOptimistic -= 1
    scheduleOptimisticRefresh()
  }
}

async function optimisticToggleTool(v: View, toolId: string, enabled: boolean) {
  const serverId = v.server.id
  const toolMap = toolEnabledOverlay[serverId] ?? (toolEnabledOverlay[serverId] = {})
  const existing = toolMap[toolId]
  const currentTool = v.tools.find((item) => item.id === toolId)
  const prev = existing ? existing.value : (currentTool?.enabled ?? !enabled)
  const hadSettled = existing ? existing.settled : false
  const seq = ++seqCounter
  toolMap[toolId] = { value: enabled, prev, hadSettled, seq, settled: false }
  inFlightOptimistic += 1
  try {
    await call('PatchTool', toolId, { enabled })
    if (toolEnabledOverlay[serverId]?.[toolId]?.seq === seq) {
      toolEnabledOverlay[serverId][toolId] = { ...toolEnabledOverlay[serverId][toolId], settled: true }
    }
  } catch (error) {
    if (toolEnabledOverlay[serverId]?.[toolId]?.seq === seq) {
      if (hadSettled) {
        toolEnabledOverlay[serverId][toolId] = { value: prev, prev, hadSettled: false, seq, settled: true }
      } else {
        delete toolEnabledOverlay[serverId][toolId]
        if (Object.keys(toolEnabledOverlay[serverId]).length === 0) {
          delete toolEnabledOverlay[serverId]
        }
      }
    }
    throw error
  } finally {
    inFlightOptimistic -= 1
    scheduleOptimisticRefresh()
  }
}

async function optimisticSetWhitelist(v: View, ids: string[]) {
  const serverId = v.server.id
  const idSet = new Set(ids)
  const toolMap = toolEnabledOverlay[serverId] ?? (toolEnabledOverlay[serverId] = {})
  const seq = ++seqCounter
  const touched: Array<{ id: string; prev: boolean; hadSettled: boolean }> = []

  for (const item of v.tools) {
    const nextEnabled = idSet.has(item.id)
    const existing = toolMap[item.id]
    const prev = existing ? existing.value : item.enabled
    if (prev === nextEnabled && !existing) continue
    const hadSettled = existing ? existing.settled : false
    touched.push({ id: item.id, prev, hadSettled })
    toolMap[item.id] = { value: nextEnabled, prev, hadSettled, seq, settled: false }
  }

  inFlightOptimistic += 1
  try {
    await call('SetWhitelist', serverId, ids)
    const map = toolEnabledOverlay[serverId]
    if (map) {
      for (const entry of touched) {
        if (map[entry.id]?.seq === seq) {
          map[entry.id] = { ...map[entry.id], settled: true }
        }
      }
    }
  } catch (error) {
    const map = toolEnabledOverlay[serverId]
    if (map) {
      for (const entry of touched) {
        if (map[entry.id]?.seq === seq) {
          if (entry.hadSettled) {
            map[entry.id] = { value: entry.prev, prev: entry.prev, hadSettled: false, seq, settled: true }
          } else {
            delete map[entry.id]
          }
        }
      }
      if (Object.keys(map).length === 0) delete toolEnabledOverlay[serverId]
    }
    throw error
  } finally {
    inFlightOptimistic -= 1
    scheduleOptimisticRefresh()
  }
}

export const actions = {
  sync: (v: View) => mutate<number>('SyncTools', v.server.id),
  setServerEnabled: (v: View, enabled: boolean) => optimisticSetServerEnabled(v, enabled),
  deleteService: (v: View) => mutate('RemoveServer', v.server.id),
  saveConfig: (v: View, server: Server) => mutate<Schemas['SavedServer']>('SaveServer', server),
  setWhitelist: (v: View, ids: string[]) => optimisticSetWhitelist(v, ids),
  patchTool: (v: View, id: string, patch: Partial<Tool>) => {
    const keys = Object.keys(patch)
    if (keys.length === 1 && keys[0] === 'enabled' && typeof patch.enabled === 'boolean') {
      return optimisticToggleTool(v, id, patch.enabled)
    }
    return mutate('PatchTool', id, patch)
  },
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
