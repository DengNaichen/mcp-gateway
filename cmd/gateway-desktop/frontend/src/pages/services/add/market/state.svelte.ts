// MarketPageState + FetchMarket / installFromMarket from market.go, over the mock market.
import { t } from '@mcp-gateway/ui/core/i18n'
import type { ScenarioId } from '$data/scenario.svelte'
import { installMarket, marketItems, type MarketServer } from '$data/market'
import { buildView } from '../../detail/store.svelte'
import { toast } from '@mcp-gateway/ui/core/toast.svelte'

export type MarketFilter = 'all' | 'http' | 'stdio'

export const mk = $state({
  loaded: false,
  loadedFor: '' as string,
  loading: false,
  query: '',
  registryQuery: '',
  filter: 'all' as MarketFilter,
  items: [] as MarketServer[],
  registryErr: '',
  fetchErr: '',
  installingId: '',
  showModal: false,
  modalItem: null as MarketServer | null,
  modalInputs: {} as Record<string, string>,
  modalErr: '',
})


let fetchVersion = 0

export async function fetchMarket(s: ScenarioId, query: string) {
  const request = ++fetchVersion
  mk.loading = true
  mk.fetchErr = ''
  mk.registryErr = ''
  mk.registryQuery = query
  try {
    const res = await marketItems(s, query)
    if (request !== fetchVersion) return
    mk.items = res.items ?? []
    mk.registryErr = res.registry_error ?? ''
  } catch (error) {
    if (request === fetchVersion) mk.fetchErr = String(error)
  } finally {
    if (request === fetchVersion) {
      mk.loadedFor = s
      mk.loaded = true
      mk.loading = false
    }
  }
}

export const hasRequiredInputs = (item: MarketServer) => (item.inputs ?? []).some((i) => i.required)

export function authChipLabel(item: MarketServer): string {
  if (item.sign_in) return t('market.badge.sign_in')
  const required = (item.inputs ?? []).filter((i) => i.required)
  if (required.some((i) => i.secret)) return t('market.badge.credentials')
  if (required.length) return t('market.badge.params')
  return ''
}

export const runsLabel = (runs: string) => (runs === '远程' ? t('market.runs.remote') : runs)

export function matchesFilter(item: MarketServer, filter: MarketFilter): boolean {
  switch (filter) {
    case 'http': return item.transport === 'http'
    case 'stdio': return item.transport === 'stdio'
    default: return true
  }
}

export function matchesLocalQuery(item: MarketServer, q: string): boolean {
  if (!item.featured) return true
  return [item.id, item.server_id, item.title, item.publisher, item.description, item.endpoint ?? '', item.command ?? '', (item.args ?? []).join(' ')]
    .join(' ').toLowerCase().includes(q)
}

export function openInputModal(item: MarketServer) {
  mk.modalItem = { ...item }
  mk.modalInputs = {}
  mk.modalErr = ''
  mk.showModal = true
}

/** Modal confirm: required inputs must be filled (market.modal.required_missing). */
export function confirmModal(s: ScenarioId) {
  const item = mk.modalItem
  if (!item) return
  for (const inp of item.inputs ?? []) {
    if (inp.required && !(mk.modalInputs[inp.key] ?? '').trim()) {
      mk.modalErr = t('market.modal.required_missing', inp.label)
      return
    }
  }
  mk.modalErr = ''
  void installFromMarket(s, item)
}

export async function installFromMarket(s: ScenarioId, item: MarketServer) {
  if (mk.installingId) return
  mk.installingId = item.id
  if (item.sign_in) toast(t('services.toast.oauth_opened', item.title))
  try {
    const result=await installMarket(s,item,{...mk.modalInputs})
    mk.showModal=false
    mk.modalItem=null
    mk.modalInputs={}
    toast(result.sync_error || t('market.toast.installed',item.title,result.tool_count),result.sync_error?'danger':'default')
  } catch(error) { mk.modalErr=mk.fetchErr=String(error) }
  finally { mk.installingId='' }

}

export const isInstalled = (s: ScenarioId, item: MarketServer) => !!buildView(s, item.server_id)
