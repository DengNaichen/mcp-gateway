import type { ScenarioId } from '$data/scenario.svelte'
import { toolHitCounts } from '$data/tool-hits'
import type { Tool } from '$data/types'
import { route } from '@mcp-gateway/ui/core/router.svelte'
import { buildListData, matchesQuery } from './list/model.svelte'

const nameCollator = new Intl.Collator(undefined, { sensitivity: 'accent' })
const idCollator = new Intl.Collator(undefined)

export function openServiceTool(tool: Pick<Tool, 'server_id' | 'id'>) {
  route.go(`/app/services/${tool.server_id}/tools/${encodeURIComponent(tool.id)}`)
}

export function compareToolNames(a: Pick<Tool, 'name' | 'id'>, b: Pick<Tool, 'name' | 'id'>) {
  return nameCollator.compare(a.name, b.name) || idCollator.compare(a.id, b.id)
}

export function searchRegistry(sc: ScenarioId, query: string) {
  const q = query.trim().toLowerCase()
  const rows = buildListData(sc).rows
  const hits = toolHitCounts(sc)
  const tools: { tool: Tool; service: string; hits: number }[] = []
  for (const { server, eff } of rows) {
    const serverMatches = !q || server.name.toLowerCase().includes(q)
    for (const tool of eff.tools) {
      if (
        serverMatches ||
        tool.name.toLowerCase().includes(q) ||
        tool.id.toLowerCase().includes(q) ||
        tool.description.toLowerCase().includes(q)
      ) {
        tools.push({ tool, service: server.name, hits: hits[tool.id] ?? 0 })
      }
    }
  }
  tools.sort((a, b) => b.hits - a.hits || compareToolNames(a.tool, b.tool))
  return { tools, services: q ? rows.filter((row) => matchesQuery(row, q)).map((row) => row.server) : [] }
}
