// Services list: triage buckets and filters over the shared prototype registry.
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import type { Server, Tool } from '$lib/mock/types'
import { t } from '$lib/i18n'
import {
  TRIAGE_BUCKET_COUNT, bucketLabel, presentReadiness, probeable, triageBucket, type PresentedReadiness,
} from '../readiness'
import { serverTargetText, serviceProtocolTag } from './format'
import { actions, buildView, serviceIDs, type View } from '../detail/store.svelte'
import { toast } from '$lib/toast.svelte'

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

export type ListRow = {
  eff: View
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
}

export function buildListData(s: ScenarioId): ListData {
  const data: ListData = {
    rows: [], demoServers: [], demoTools: {}, probeTargets: [],
    bucketCounts: Array(TRIAGE_BUCKET_COUNT).fill(0),
  }
  for (const id of serviceIDs(s)) {
    const eff = buildView(s, id)
    if (!eff) continue
    if (eff.server.demo) {
      data.demoServers.push(eff.server)
      data.demoTools[id] = eff.tools
      continue
    }
    const pr = presentReadiness(eff.server, eff.source, eff.check)
    const row: ListRow = { eff, server: eff.server, readiness: pr, bucket: triageBucket(pr) }
    data.rows.push(row)
    data.bucketCounts[row.bucket]++
    if (probeable(pr)) data.probeTargets.push(row)
  }
  // Array.prototype.sort is stable: registry order is kept inside each bucket.
  data.rows.sort((a, b) => a.bucket - b.bucket)
  return data
}

export function matchesQuery(row: ListRow, q: string): boolean {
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
  const view = buildView(s, row.server.id)
  if (!view) return false
  const result = actions.probe(view)
  actions.applyProbe(view, result)
  return result.ok
}

export async function runRowAction(s: ScenarioId, row: ListRow, action: string, goDetail: () => void) {
  if (ls.busy || ls.bulkBusy) return
  if (action === 'fill_credentials') {
    goDetail()
    return
  }
  if (action === 'oauth_sign_in' || action === 'test_connection') {
    ls.busy = true
    if (action === 'oauth_sign_in') toast(t('services.toast.oauth_opened', row.server.name))
    const ok = await probeOnce(s, row)
    ls.busy = false
    toast(ok ? t('services.toast.probe_passed') : t('services.err.probe_failed', row.readiness.rowSummary || row.server.name))
  } else if (action === 'open_read_only_tools') {
    ls.busy = true
    await sleep(300)
    actions.setWhitelist(row.eff, readOnlyToolIds(row.eff.tools))
    ls.busy = false
    toast(t('services.toast.opened_read_only'))
  }
}

export async function probeAll(s: ScenarioId, targets: ListRow[]) {
  if (ls.bulkBusy || ls.busy || targets.length === 0) return
  ls.bulkBusy = true
  let passed = 0
  for (const row of targets) if (await probeOnce(s, row)) passed++
  ls.bulkBusy = false
  toast(t('services.toast.bulk_test', targets.length, passed, targets.length - passed))
}

export async function toggleEnabled(s: ScenarioId, server: Server, enabled: boolean) {
  ls.toggleBusyId = server.id
  await sleep(250)
  const view = buildView(s, server.id)
  if (view) actions.setServerEnabled(view, enabled)
  ls.toggleBusyId = ''
  toast(enabled ? t('services.toast.server_enabled', server.name) : t('services.toast.server_disabled', server.name))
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
