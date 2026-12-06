import type { Bootstrap, Server, Tool } from './types'
import { session } from './session.svelte'

export type CatalogIndex = {
  servers: Server[]
  tools: Tool[]
  serverById: Map<string, Server>
  toolById: Map<string, Tool>
  toolsByServer: Map<string, Tool[]>
}

const EMPTY_TOOLS: Tool[] = []
const catalogCache = new WeakMap<Bootstrap, CatalogIndex>()

export function catalogIndex(boot: Bootstrap = session.boot): CatalogIndex {
  let hit = catalogCache.get(boot)
  if (hit) return hit
  const srvs = boot.registry.servers ?? []
  const tls = boot.registry.tools ?? []
  const serverById = new Map<string, Server>()
  for (const row of srvs) serverById.set(row.id, row)
  const toolById = new Map<string, Tool>()
  const toolsByServer = new Map<string, Tool[]>()
  for (const item of tls) {
    toolById.set(item.id, item)
    let list = toolsByServer.get(item.server_id)
    if (!list) {
      list = []
      toolsByServer.set(item.server_id, list)
    }
    list.push(item)
  }
  hit = { servers: srvs, tools: tls, serverById, toolById, toolsByServer }
  catalogCache.set(boot, hit)
  return hit
}

export const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString()
export const servers = (_: string) => catalogIndex().servers
export const tools = (_: string, id?: string) => {
  const idx = catalogIndex()
  return id ? (idx.toolsByServer.get(id) ?? EMPTY_TOOLS) : idx.tools
}
export const server = (_: string, id: string) => catalogIndex().serverById.get(id)
export const toolByIdMap = (_: string) => catalogIndex().toolById
export const readiness = (_: string) => session.boot.setup.source_readiness ?? {}
export const checks = (_: string) => session.boot.setup.source_checks ?? {}
export const credentials = (s: string, id: string) => readiness(s)[id]?.credentials?.credentials ?? []

export const toolDefaults = (s: string, id: string) =>
  tools(s, id).flatMap((t) => {
    const original = session.boot.tool_defaults?.[t.id]
    return original ? [{ id: t.id, ...original }] : []
  })
