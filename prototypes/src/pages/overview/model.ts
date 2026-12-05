// overviewSnapshot (overview.go buildOverviewSnapshot) plus the setup status the banner reads.
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { events as eventsOf } from '$lib/mock/events'
import { servers as serversOf, tools as toolsOf } from '$lib/mock/services'
import type { Server, Tool } from '$lib/mock/types'
import { hasError, isHealthyReady, needsAttention, type PresentedReadiness } from '../services/readiness'
import { buildListData } from '../services/list/model.svelte'
import { computeTelemetry, type GatewayTelemetry } from './telemetry'

export type ServiceRow = { server: Server; tools: Tool[]; readiness: PresentedReadiness }

export type Snapshot = {
  realServers: ServiceRow[]
  realToolCount: number
  toolByID: Map<string, Tool>
  readyServerCount: number
  errServerCount: number
  pendingServerCount: number
  enabledRealToolCount: number
  maxTopHits: number
  telemetry: GatewayTelemetry
  /** SetupStatus.ToolsReady: any enabled tool on an enabled real service. */
  toolsReady: boolean
  /** SetupStatus.AgentLastRequest != nil. */
  hasAgentRequest: boolean
}

export function buildSnapshot(s: ScenarioId): Snapshot {
  const order = new Map(serversOf(s).map((x, i) => [x.id, i]))
  const rows = [...buildListData(s).rows].sort((a, b) => (order.get(a.server.id) ?? 1e9) - (order.get(b.server.id) ?? 1e9))
  const realServers: ServiceRow[] = rows.map((r) => ({ server: r.server, tools: r.eff.tools, readiness: r.readiness }))

  const allTools = toolsOf(s)
  const toolByID = new Map(allTools.map((x) => [x.id, x]))
  for (const r of realServers) for (const x of r.tools) toolByID.set(x.id, x)

  let ready = 0, err = 0, pending = 0, enabledTools = 0, realToolCount = 0, toolsReady = false
  for (const r of realServers) {
    realToolCount += r.tools.length
    if (r.server.enabled && r.tools.some((x) => x.enabled)) toolsReady = true
    if (isHealthyReady(r.readiness)) {
      ready++
      enabledTools += r.tools.filter((x) => x.enabled).length
    } else if (hasError(r.readiness)) err++
    else if (needsAttention(r.readiness)) pending++
  }

  const evs = eventsOf(s)
  const telemetry = computeTelemetry(evs, [...toolByID.values()], serversOf(s))
  return {
    realServers, realToolCount, toolByID, readyServerCount: ready, errServerCount: err, pendingServerCount: pending,
    enabledRealToolCount: enabledTools,
    maxTopHits: (telemetry.topTools[0]?.hits ?? 0) > 0 ? telemetry.topTools[0].hits : 1,
    telemetry, toolsReady, hasAgentRequest: evs.some((e) => e.kind === 'agent'),
  }
}
