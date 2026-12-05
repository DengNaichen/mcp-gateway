// MarketPageState + FetchMarket / installFromMarket from market.go, over the mock market.
import { t } from '$lib/i18n'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { marketItems, type MarketServer } from '$lib/mock/market'
import type { Server } from '$lib/mock/types'
import { addService, isAdded } from '../../list/model.svelte'
import { notify } from '../../list/notify.svelte'

export type MarketFilter = 'all' | 'http' | 'stdio' | 'installed'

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

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

export async function fetchMarket(s: ScenarioId, query: string) {
  if (mk.loading) return
  mk.loading = true
  mk.fetchErr = ''
  mk.registryErr = ''
  mk.registryQuery = query
  await sleep(450)
  const res = marketItems(s, query)
  mk.items = res.items ?? []
  mk.registryErr = res.registry_error ?? ''
  mk.loaded = true
  mk.loadedFor = s
  mk.loading = false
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
    case 'installed': return item.installed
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
  if (item.sign_in) notify(t('services.toast.oauth_opened', item.title))
  await sleep(item.sign_in ? 1400 : 900)
  const toolCount = 6
  const server = {
    id: item.server_id, name: item.title, description: item.description, kind: 'mcp', enabled: true,
    transport: item.transport === 'stdio' ? 'stdio' : 'streamable-http',
    endpoint: item.endpoint ?? '', command: item.command, args: item.args ?? undefined, oauth: item.sign_in || undefined,
  } as Server
  addService(s, server, toolCount)
  mk.items = mk.items.map((x) => (x.id === item.id || x.server_id === item.server_id ? { ...x, installed: true } : x))
  mk.installingId = ''
  mk.showModal = false
  mk.modalItem = null
  mk.modalInputs = {}
  notify(t('market.toast.installed', item.title, toolCount))
}

export const isInstalled = (s: ScenarioId, item: MarketServer) => item.installed || isAdded(s, item.server_id)
