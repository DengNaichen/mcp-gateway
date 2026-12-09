import type { Event, Server, Tool } from '$data/types'
import { agentName, parseEventDetail } from '../logs/parse'
import { isErrorStatus } from '@mcp-gateway/ui/views/logs'
import type { PulseBucket } from '@mcp-gateway/ui/views/overview'

export type BreakdownRow = {
  id: string
  label: string
  calls: number
  errors: number
  writes: number
  lastTime: string
}

export type PulseStackedBucket = {
  start: string
  end: string
  total: number
  segments: { id: string; count: number }[]
}

function buildPulseBuckets(
  items: { timeMs: number; key: string }[],
  rows: BreakdownRow[],
  pulseBuckets: PulseBucket[],
): PulseStackedBucket[] {
  const orderedKeys = rows.map((r) => r.id)
  const ranges = pulseBuckets.map((b) => ({
    start: b.start,
    end: b.end,
    startMs: Date.parse(b.start),
    endMs: Date.parse(b.end),
    counts: new Map<string, number>(),
    total: 0,
  }))

  for (const item of items) {
    for (const r of ranges) {
      if (item.timeMs >= r.startMs && item.timeMs < r.endMs) {
        r.total++
        r.counts.set(item.key, (r.counts.get(item.key) ?? 0) + 1)
        break
      }
    }
  }

  return ranges.map((r) => ({
    start: r.start,
    end: r.end,
    total: r.total,
    segments: orderedKeys
      .map((id) => ({ id, count: r.counts.get(id) ?? 0 }))
      .filter((s) => s.count > 0),
  }))
}

export function computeUsageBreakdown(
  events: Event[],
  toolByID: Map<string, Tool>,
  servers: Server[],
  pulseBuckets: PulseBucket[],
): {
  trendHosts: BreakdownRow[]
  trendServices: BreakdownRow[]
  allServices: BreakdownRow[]
  hostBuckets: PulseStackedBucket[]
  serviceBuckets: PulseStackedBucket[]
} {
  const windowStartMs = pulseBuckets.length > 0 ? Date.parse(pulseBuckets[0].start) : Number.NaN
  const windowEndMs = pulseBuckets.length > 0 ? Date.parse(pulseBuckets[pulseBuckets.length - 1].end) : Number.NaN
  const hasWindow = !Number.isNaN(windowStartMs) && !Number.isNaN(windowEndMs)

  const trendHostMap = new Map<string, BreakdownRow>()
  const trendServiceMap = new Map<string, BreakdownRow>()
  const allServiceMap = new Map<string, BreakdownRow>()
  const serverById = new Map(servers.map((s) => [s.id, s]))
  const hostItems: { timeMs: number; key: string }[] = []
  const serviceItems: { timeMs: number; key: string }[] = []

  const bump = (
    map: Map<string, BreakdownRow>,
    id: string,
    label: string,
    isErr: boolean,
    isWrite: boolean,
    time: string,
  ) => {
    const cur = map.get(id)
    if (cur) {
      cur.calls++
      if (isErr) cur.errors++
      if (isWrite) cur.writes++
      if (time > cur.lastTime) cur.lastTime = time
      return
    }
    map.set(id, { id, label, calls: 1, errors: isErr ? 1 : 0, writes: isWrite ? 1 : 0, lastTime: time })
  }

  for (const ev of events) {
    const parsed = parseEventDetail(ev, toolByID)
    const isErr = isErrorStatus(ev.status)
    const agentRaw = parsed.scope?.agent?.trim() || 'unknown'
    const hostLabel = agentRaw === 'unknown' ? '未标识' : agentName(agentRaw) || agentRaw
    const timeMs = Date.parse(ev.time)
    const inWindow = hasWindow && !Number.isNaN(timeMs) && timeMs >= windowStartMs && timeMs < windowEndMs

    let isWrite = false
    let serviceId = ''
    if (ev.kind === 'invoke' || ev.kind === 'agent_tool') {
      const toolId = ev.title.trim()
      const tool = toolByID.get(toolId)
      if (tool) {
        isWrite = !tool.read_only
        serviceId = tool.server_id
      } else if (toolId.includes('.')) {
        serviceId = toolId.split('.')[0]
      }
    }

    if (inWindow) {
      bump(trendHostMap, agentRaw, hostLabel, isErr, isWrite, ev.time)
      hostItems.push({ timeMs, key: agentRaw })
    }

    if (serviceId) {
      const sName = serverById.get(serviceId)?.name ?? serviceId
      bump(allServiceMap, serviceId, sName, isErr, isWrite, ev.time)
      if (inWindow) {
        bump(trendServiceMap, serviceId, sName, isErr, isWrite, ev.time)
        serviceItems.push({ timeMs, key: serviceId })
      }
    }
  }

  const sortRows = (map: Map<string, BreakdownRow>) =>
    [...map.values()].sort((a, b) => b.calls - a.calls || b.errors - a.errors || a.label.localeCompare(b.label))

  const trendHosts = sortRows(trendHostMap)
  const trendServices = sortRows(trendServiceMap)
  const allServices = sortRows(allServiceMap)

  return {
    trendHosts,
    trendServices,
    allServices,
    hostBuckets: buildPulseBuckets(hostItems, trendHosts, pulseBuckets),
    serviceBuckets: buildPulseBuckets(serviceItems, trendServices, pulseBuckets),
  }
}
