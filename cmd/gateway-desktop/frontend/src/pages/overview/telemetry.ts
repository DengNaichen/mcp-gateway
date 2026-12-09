import type { OverviewMetrics } from '@mcp-gateway/ui/views/overview'
import type { Schemas, Server, Tool } from '$data/types'
import type { Pulse } from './aggregation'

export type TopToolItem = Schemas['ToolHits'] & { id: string; serverName: string }

export function toolDrawerKind(hit: TopToolItem, tool: Tool | undefined, liveServices: Set<string>) {
  return tool && liveServices.has(tool.server_id) && (!hit.server_id || hit.server_id === tool.server_id) ? 'tool' : 'history'
}

export type GatewayTelemetry = OverviewMetrics & {
  toolHitCounts: Record<string, number>
  topTools: TopToolItem[]
}

export function computeTelemetry(buckets: Pulse[], servers: Server[]): GatewayTelemetry {
  const hits = new Map<string, Schemas['ToolHits']>()
  let total = 0, success = 0, errorCount = 0, pendingCount = 0, noMatchCount = 0, needsContextCount = 0
  let discoverCount = 0, agentCount = 0, invokeCount = 0, schemaCount = 0
  let eligible = 0, returned = 0, paired = 0
  // Buckets arrive oldest first. Keep the last recorded metadata for each ID.
  for (const b of buckets) {
    total += b.total
    success += b.success
    errorCount += b.error
    pendingCount += b.pending
    noMatchCount += b.no_match
    needsContextCount += b.needs_context
    discoverCount += b.kinds?.discover ?? 0
    invokeCount += (b.kinds?.invoke ?? 0) + (b.kinds?.agent_tool ?? 0)
    schemaCount += b.kinds?.schema ?? 0
    agentCount += b.kinds?.agent ?? 0
    eligible += b.eligible
    returned += b.returned
    paired += b.paired
    for (const [id, tool] of Object.entries(b.tools ?? {})) {
      hits.set(id, { ...tool, hits: (hits.get(id)?.hits ?? 0) + tool.hits })
    }
  }
  const names = new Map(servers.map(s => [s.id, s.name]))
  const topTools = [...hits].sort(([a, x], [b, y]) => y.hits - x.hits || a.localeCompare(b)).slice(0, 6)
    .map(([id, tool]) => ({ ...tool, id, serverName: names.get(tool.server_id ?? '') || tool.server_id || '' }))
  return {
    sampleSize: total, discoverCount, invokeCount, schemaCount, agentCount, noMatchCount, needsContextCount, errorCount, pendingCount,
    successRatePct: total ? 100 * success / total : null,
    avgEligible: paired ? eligible / paired : null, avgSelectedOnHit: paired ? returned / paired : null,
    compressionPct: eligible ? Math.max(0, 100 * (1 - returned / eligible)) : null,
    toolHitCounts: Object.fromEntries([...hits].map(([id, tool]) => [id, tool.hits])), topTools,
  }
}
