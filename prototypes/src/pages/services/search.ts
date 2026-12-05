import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { toolHitCounts } from '$lib/mock/tool-hits'
import type { Tool } from '$lib/mock/types'
import { route } from '$lib/router.svelte'
import { buildListData, matchesQuery } from './list/model.svelte'

export function openServiceTool(tool: Pick<Tool, 'server_id' | 'id'>) {
  route.go(`/app/services/${tool.server_id}/tools/${encodeURIComponent(tool.id)}`)
}

export function compareToolNames(a: Tool, b: Tool) {
  return a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.id.localeCompare(b.id)
}

export function searchRegistry(sc: ScenarioId, query: string) {
  const q = query.trim().toLowerCase()
  const rows = buildListData(sc).rows
  const hits = toolHitCounts(sc)
  const tools = rows.flatMap(({ server, eff }) => eff.tools
    .filter((tool) => [server.name, tool.id, tool.name, tool.description].some((text) => text.toLowerCase().includes(q)))
    .map((tool) => ({ tool, service: server.name, hits: hits[tool.id] ?? 0 })))
  tools.sort((a, b) => b.hits - a.hits || compareToolNames(a.tool, b.tool))
  return { tools, services: q ? rows.filter((row) => matchesQuery(row, q)).map((row) => row.server) : [] }
}
