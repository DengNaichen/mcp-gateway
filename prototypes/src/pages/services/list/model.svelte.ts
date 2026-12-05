// Services list view-model: services_list.go buildServiceListData / filter, plus a
// local overlay so enable toggles, connection tests and "open read-only" take
// effect without a backend. The overlay is keyed by scenario + service id.
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { checks, minutesAgo, readiness, servers, tools } from '$lib/mock/services'
import type { ConnectionCheck, Server, ServiceReadiness, Tool } from '$lib/mock/types'
import { t } from '$lib/i18n'
import {
  TRIAGE_BUCKET_COUNT, bucketLabel, presentReadiness, probeable, triageBucket, type PresentedReadiness,
} from '../readiness'
import { serverTargetText, serviceProtocolTag } from './format'
import { notify } from './notify.svelte'

/** Page state that survives navigating into a detail page and back (ServicesPageState). */
export const ls = $state({
  subtab: 0, // 0 = 已接入, 1 = 市场
  query: '',
  filter: 0, // 0 = 全部, else bucket + 1
  demoExpanded: false,
  bulkBusy: false,
  busy: false, // a single-service probe or tool batch in flight
  toggleBusyId: '',
})

type Overlay = { enabled?: boolean; probed?: 'ok' | 'fail'; readOnlyOpened?: boolean }
const overlay = $state<Record<string, Overlay>>({})
const key = (s: ScenarioId, id: string) => `${s}:${id}`
const ov = (s: ScenarioId, id: string): Overlay => overlay[key(s, id)] ?? {}
function patch(s: ScenarioId, id: string, p: Overlay) {
  overlay[key(s, id)] = { ...ov(s, id), ...p }
}

export type EffectiveService = {
  server: Server
  readiness: ServiceReadiness
  check: ConnectionCheck | undefined
  tools: Tool[]
}

/** Mock state of one service after the local overlay (what the gateway would report after a refresh). */
export function effectiveService(s: ScenarioId, server: Server): EffectiveService {
  const o = ov(s, server.id)
  const base = readiness(s)[server.id]
  let check: ConnectionCheck | undefined = checks(s)[server.id]
  let svcTools = tools(s, server.id)
  const enabled = o.enabled ?? server.enabled
  let r: ServiceReadiness = base
  if (o.readOnlyOpened) svcTools = svcTools.map((x) => ({ ...x, enabled: x.read_only }))
  r = { ...r, tool_count: svcTools.length, enabled_tools: svcTools.filter((x) => x.enabled).length }

  if (!enabled) {
    r = { ...r, status: 'disabled', action: 'none' }
  } else if (base.status === 'disabled') {
    // Re-enabled: the gateway re-derives status from credentials / OAuth.
    r = server.oauth
      ? { ...r, status: 'oauth_required', action: 'oauth_sign_in' }
      : (base.missing_vars?.length ?? 0) > 0
        ? { ...r, status: 'missing_credentials', action: 'fill_credentials' }
        : { ...r, status: 'unverified', action: 'test_connection' }
  } else if (o.probed === 'ok') {
    r = { ...r, status: 'ready', action: 'none', missing_vars: null, invoke_failure: null }
  } else if (o.readOnlyOpened) {
    r = { ...r, status: 'ready', action: 'none' }
  }
  if (o.probed === 'ok') {
    check = { status: 'ok', message: t('services.toast.connected'), tool_count: r.tool_count, stale: false, checked_at: minutesAgo(0) }
  } else if (o.probed === 'fail' && check) {
    check = { ...check, checked_at: minutesAgo(0) }
  }
  return { server: { ...server, enabled }, readiness: r, check, tools: svcTools }
}

export type ListRow = {
  eff: EffectiveService
  server: Server
  readiness: PresentedReadiness
  bucket: number
}

export type ListData = {
  rows: ListRow[]
  demoServers: Server[]
  demoTools: Record<string, Tool[]>
  probeTargets: ListRow[]
  bucketCounts: number[]
  enabledCount: number
}

export function buildListData(s: ScenarioId): ListData {
  const data: ListData = {
    rows: [], demoServers: [], demoTools: {}, probeTargets: [],
    bucketCounts: Array(TRIAGE_BUCKET_COUNT).fill(0), enabledCount: 0,
  }
  for (const srv of servers(s)) {
    if (srv.demo) {
      data.demoServers.push(srv)
      data.demoTools[srv.id] = tools(s, srv.id)
      continue
    }
    const eff = effectiveService(s, srv)
    const pr = presentReadiness(eff.server, eff.readiness, eff.check)
    const row: ListRow = { eff, server: eff.server, readiness: pr, bucket: triageBucket(pr) }
    data.rows.push(row)
    data.bucketCounts[row.bucket]++
    if (eff.server.enabled) data.enabledCount++
    if (probeable(pr)) data.probeTargets.push(row)
  }
  for (const a of addedServices) {
    if (a.scenario !== s || data.rows.some((r) => r.server.id === a.server.id)) continue
    const eff = addedEffective(a)
    if (ov(s, a.server.id).enabled === false) {
      eff.server = { ...eff.server, enabled: false }
      eff.readiness = { ...eff.readiness, status: 'disabled', action: 'none' }
    }
    const pr = presentReadiness(eff.server, eff.readiness, eff.check)
    const row: ListRow = { eff, server: eff.server, readiness: pr, bucket: triageBucket(pr) }
    data.rows.push(row)
    data.bucketCounts[row.bucket]++
    if (eff.server.enabled) data.enabledCount++
  }
  // Array.prototype.sort is stable: registry order is kept inside each bucket.
  data.rows.sort((a, b) => a.bucket - b.bucket)
  return data
}

function matchesQuery(row: ListRow, q: string): boolean {
  const sv = row.server
  const hay = [sv.name, sv.id, sv.description ?? '', serverTargetText(sv), serviceProtocolTag(sv), row.readiness.missingVars.join(' ')]
    .join(' ').toLowerCase()
  return hay.includes(q)
}

export function filterRows(rows: ListRow[], statusFilter: number, query: string): ListRow[] {
  const q = query.trim().toLowerCase()
  if (statusFilter === 0 && !q) return rows
  return rows.filter((r) => (statusFilter === 0 || r.bucket === statusFilter - 1) && (!q || matchesQuery(r, q)))
}

export function filterLabels(counts: number[]): string[] {
  return [t('common.all'), ...counts.map((n, b) => `${bucketLabel(b)} ${n}`)]
}

export function emptyTitle(statusFilter: number, query: string): string {
  return !query.trim() && statusFilter === 1 ? t('services.list.nothing_to_fix') : t('services.list.no_match')
}

export const readOnlyToolIds = (srvTools: Tool[]) => srvTools.filter((x) => x.read_only).map((x) => x.id)

// ------------------------------------------------------------- actions

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** probeServerConnection: succeeds unless the gateway still reports a failed connection. */
async function probeOnce(s: ScenarioId, row: ListRow): Promise<boolean> {
  await sleep(700)
  const failing = row.eff.readiness.status === 'connection_failed'
  patch(s, row.server.id, { probed: failing ? 'fail' : 'ok' })
  return !failing
}

export async function runRowAction(s: ScenarioId, row: ListRow, action: string, goDetail: () => void) {
  if (ls.busy || ls.bulkBusy) return
  if (action === 'fill_credentials') {
    goDetail()
    return
  }
  if (action === 'oauth_sign_in' || action === 'test_connection') {
    ls.busy = true
    if (action === 'oauth_sign_in') notify(t('services.toast.oauth_opened', row.server.name))
    const ok = await probeOnce(s, row)
    ls.busy = false
    notify(ok ? t('services.toast.probe_passed') : t('services.err.probe_failed', row.readiness.rowSummary || row.server.name))
  } else if (action === 'open_read_only_tools') {
    ls.busy = true
    await sleep(300)
    patch(s, row.server.id, { readOnlyOpened: true })
    ls.busy = false
    notify(t('services.toast.opened_read_only'))
  }
}

export async function probeAll(s: ScenarioId, targets: ListRow[]) {
  if (ls.bulkBusy || ls.busy || targets.length === 0) return
  ls.bulkBusy = true
  let passed = 0
  for (const row of targets) if (await probeOnce(s, row)) passed++
  ls.bulkBusy = false
  notify(t('services.toast.bulk_test', targets.length, passed, targets.length - passed))
}

export async function toggleEnabled(s: ScenarioId, server: Server, enabled: boolean) {
  ls.toggleBusyId = server.id
  await sleep(250)
  patch(s, server.id, { enabled })
  ls.toggleBusyId = ''
  notify(enabled ? t('services.toast.server_enabled', server.name) : t('services.toast.server_disabled', server.name))
}

/** Services added through the add modal or the market this session (local registry overlay). */
const addedServices = $state<{ scenario: ScenarioId; server: Server; toolCount: number }[]>([])

export function addService(s: ScenarioId, server: Server, toolCount: number) {
  if (!addedServices.some((a) => a.scenario === s && a.server.id === server.id)) addedServices.push({ scenario: s, server, toolCount })
}

export const isAdded = (s: ScenarioId, id: string) => addedServices.some((a) => a.scenario === s && a.server.id === id)

function addedEffective(a: { server: Server; toolCount: number }): EffectiveService {
  const svcTools: Tool[] = Array.from({ length: a.toolCount }, (_, i) => ({
    id: `${a.server.id}.tool_${i + 1}`, server_id: a.server.id, name: `tool_${i + 1}`, description: '',
    enabled: true, read_only: true, tags: [], input_schema: {} as Tool['input_schema'],
  }))
  return {
    server: a.server,
    readiness: {
      status: 'ready', action: 'none', tool_count: a.toolCount, enabled_tools: a.toolCount, missing_vars: null,
      credentials: { credentials: null, persistent: true, oauth: null },
    } as ServiceReadiness,
    check: { status: 'ok', message: t('services.toast.connected'), tool_count: a.toolCount, stale: false, checked_at: minutesAgo(0) },
    tools: svcTools,
  }
}

export function resetFilters() {
  ls.query = ''
  ls.filter = 0
}

// Nav badge input (servicesNavItem): attention count, else enabled real services.
export function navCounts(s: ScenarioId): { attention: number; enabled: number } {
  const d = buildListData(s)
  return { attention: d.bucketCounts[0], enabled: d.rows.filter((r) => r.server.enabled).length }
}
