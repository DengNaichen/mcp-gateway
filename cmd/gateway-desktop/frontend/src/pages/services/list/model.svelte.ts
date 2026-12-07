// Services list: triage buckets and filters over the shared prototype registry.
import type { ScenarioId } from '$data/scenario.svelte'
import type { Server, Tool } from '$data/types'
import { t } from '@mcp-gateway/ui/core/i18n'
import {
  TRIAGE_BUCKET_COUNT, bucketLabel, probeable, triageBucket, type PresentedReadiness,
} from '../readiness'
import { serverTargetText, serviceProtocolTag } from './format'
import { actions, buildView, serviceIDs, type View } from '../detail/store.svelte'
import { toast } from '@mcp-gateway/ui/core/toast.svelte'

/** Page state that survives navigating into a detail page and back (ServicesPageState). */
export const ls = $state({
  subtab: 0, // 0 = 已接入, 1 = 市场
  query: '',
  filter: 0, // 0 = 全部, else bucket + 1
  demoExpanded: false,
  busyKey: '', // '', 'bulk', or 'row:<serverId>'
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

type ListCacheEntry = {
  ids: string[]
  views: (View | null)[]
  data: ListData
}

const listCache = new Map<ScenarioId, ListCacheEntry>()

export function buildListData(s: ScenarioId): ListData {
  const ids = serviceIDs(s)
  const views: (View | null)[] = new Array(ids.length)
  for (let i = 0; i < ids.length; i++) views[i] = buildView(s, ids[i])

  const prev = listCache.get(s)
  if (
    prev &&
    prev.ids.length === ids.length &&
    prev.views.length === views.length &&
    ids.every((id, i) => id === prev.ids[i] && views[i] === prev.views[i])
  ) {
    return prev.data
  }

  const data: ListData = {
    rows: [], demoServers: [], demoTools: {}, probeTargets: [],
    bucketCounts: Array(TRIAGE_BUCKET_COUNT).fill(0),
  }
  for (let i = 0; i < ids.length; i++) {
    const eff = views[i]
    if (!eff) continue
    if (eff.server.demo) {
      data.demoServers.push(eff.server)
      data.demoTools[ids[i]] = eff.tools
      continue
    }
    const pr = eff.readiness
    const row: ListRow = { eff, server: eff.server, readiness: pr, bucket: triageBucket(pr) }
    data.rows.push(row)
    data.bucketCounts[row.bucket]++
    if (probeable(pr)) data.probeTargets.push(row)
  }
  // Array.prototype.sort is stable: registry order is kept inside each bucket.
  data.rows.sort((a, b) => a.bucket - b.bucket)
  listCache.set(s, { ids, views, data })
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

async function probeOnce(s:ScenarioId,row:ListRow){
  const view=buildView(s,row.server.id)
  return view ? (await actions.probe(view)).ok : false
}
export async function runRowAction(s: ScenarioId, row: ListRow, action: string, goDetail: () => void) {
  if (ls.busyKey !== '') return
  if (action === 'fill_credentials') { goDetail(); return }
  ls.busyKey = `row:${row.server.id}`
  try {
    if (action === 'open_read_only_tools') {
      await actions.setWhitelist(row.eff, readOnlyToolIds(row.eff.tools))
      toast(t('services.toast.opened_read_only'))
    } else if (action === 'test_connection' || action === 'oauth_sign_in') {
      if (action === 'oauth_sign_in') toast(t('services.toast.oauth_opened', row.server.name))
      const ok = await probeOnce(s, row)
      toast(ok ? t('services.toast.probe_passed') : t('services.err.probe_failed', row.server.name))
    }
  } catch (error) { toast(String(error), 'danger') }
  finally { ls.busyKey = '' }
}
type BatchActions = typeof actions & {
  probeBatch?: (views: View[]) => Promise<{ passed: number; errors: unknown[] }>
}

const PROBE_CONCURRENCY = 4

export async function probeAll(s: ScenarioId, targets: ListRow[]) {
  if (ls.busyKey !== '' || !targets.length) return
  ls.busyKey = 'bulk'
  let passed = 0
  try {
    const views = targets.map((row) => buildView(s, row.server.id)).filter((view): view is View => view !== null)
    const batch = (actions as BatchActions).probeBatch
    if (batch) {
      const result = await batch(views)
      passed = result.passed
      for (const error of result.errors) toast(String(error), 'danger')
    } else {
      let nextIndex = 0
      const workers = Array.from({ length: Math.min(PROBE_CONCURRENCY, views.length) }, async () => {
        while (nextIndex < views.length) {
          const view = views[nextIndex++]
          try {
            if ((await actions.probe(view)).ok) passed++
          } catch (error) {
            toast(String(error), 'danger')
          }
        }
      })
      await Promise.all(workers)
    }
    toast(t('services.toast.bulk_test', targets.length, passed, targets.length - passed))
  } catch (error) {
    toast(String(error), 'danger')
  } finally {
    ls.busyKey = ''
  }
}
export async function toggleEnabled(s:ScenarioId,server:Server,enabled:boolean){
  const view=buildView(s,server.id)
  if(!view||ls.toggleBusyId)return
  ls.toggleBusyId=server.id
  try{
    await actions.setServerEnabled(view,enabled)
    toast(t(enabled?'services.toast.server_enabled':'services.toast.server_disabled',server.name))
  }catch(error){toast(String(error),'danger')}
  finally{ls.toggleBusyId=''}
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
