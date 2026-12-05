// Port of cmd/gateway-desktop/internal/telemetry ComputeGatewayTelemetry (the parts the Overview reads),
// derived from the same mock events the audit log shows.
import type { Event, Server, Tool } from '$lib/mock/types'

export type TopToolItem = { id: string; name: string; serverId: string; serverName: string; readOnly: boolean; hits: number }

export type GatewayTelemetry = {
  sampleSize: number
  discoverCount: number
  invokeCount: number
  agentCount: number
  noMatchCount: number
  needsContextCount: number
  errorCount: number
  successRatePct: number | null
  avgEligible: number | null
  avgSelectedOnHit: number | null
  compressionPct: number | null
  toolHitCounts: Record<string, number>
  topTools: TopToolItem[]
}

type Obj = Record<string, unknown>
const asObj = (v: unknown): Obj | null => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Obj) : null)

function toolId(item: unknown): string {
  if (typeof item === 'string') return item
  const m = asObj(item)
  if (!m) return ''
  if (typeof m.id === 'string' && m.id) return m.id
  if (typeof m.tool_id === 'string' && m.tool_id) return m.tool_id
  return ''
}

const avg = (sum: number, n: number) => (n > 0 ? sum / n : null)

export function computeTelemetry(events: Event[], tools: Tool[], servers: Server[]): GatewayTelemetry {
  let discoverCount = 0, invokeCount = 0, agentCount = 0, noMatchCount = 0, needsContextCount = 0, errorCount = 0
  let eligibleSum = 0, eligibleSamples = 0, selectedSum = 0, selectedSamples = 0
  const hits: Record<string, number> = {}

  for (const ev of events) {
    if (ev.kind === 'discover') discoverCount++
    else if (ev.kind === 'invoke') invokeCount++
    else if (ev.kind === 'agent') agentCount++

    if (ev.status === 'error' || ev.status === 'failed') errorCount++
    else if (ev.status === 'no_match') noMatchCount++
    else if (ev.status === 'needs_context') needsContextCount++

    const m = asObj(ev.detail)
    if (!m) continue
    if (typeof m.eligible === 'number' && m.eligible > 0) { eligibleSum += m.eligible; eligibleSamples++ }
    if (Array.isArray(m.tools)) {
      if (ev.status === 'selected') { selectedSum += m.tools.length; selectedSamples++ }
      for (const item of m.tools) {
        const id = toolId(item)
        if (id) hits[id] = (hits[id] ?? 0) + 1
      }
    }
  }

  const avgEligible = avg(eligibleSum, eligibleSamples)
  const avgSelectedOnHit = avg(selectedSum, selectedSamples)
  const compressionPct = avgEligible === null || avgEligible <= 0 || avgSelectedOnHit === null
    ? null
    : Math.max(0, (1 - avgSelectedOnHit / avgEligible) * 100)

  const toolById = new Map(tools.map((x) => [x.id, x]))
  const serverById = new Map(servers.map((x) => [x.id, x]))
  const topTools: TopToolItem[] = Object.entries(hits).map(([id, n]) => {
    const reg = toolById.get(id)
    const parts = id.split('.')
    const serverId = reg?.server_id || (id.includes('.') ? parts[0] : id)
    const name = reg?.name || (id.includes('.') ? parts.slice(1).join('.') : id)
    return { id, name, serverId, serverName: serverById.get(serverId)?.name || serverId, readOnly: reg ? reg.read_only : true, hits: n }
  }).sort((a, b) => b.hits - a.hits || (a.id < b.id ? -1 : 1)).slice(0, 6)

  return {
    sampleSize: events.length, discoverCount, invokeCount, agentCount, noMatchCount, needsContextCount, errorCount,
    successRatePct: events.length > 0 ? ((events.length - errorCount) / events.length) * 100 : null,
    avgEligible, avgSelectedOnHit, compressionPct, toolHitCounts: hits, topTools,
  }
}
