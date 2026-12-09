
import { t } from '@mcp-gateway/ui/core/i18n'
import type { Event } from '$data/types'

export const DEFAULT_LIMIT = 150
export const PROTOCOLS = ['', 'mcp', 'http', 'cli']
export const DECISIONS = ['', 'allow', 'approve', 'deny']
export const DECISION_APPROVE_IDX = DECISIONS.indexOf('approve')
/** logsRepoUnbound: events without a bound repository. */
export const REPO_UNBOUND = '\u0000unbound'

export type Decided = { status: 'approved' | 'denied'; note: string; at: string }

class LogsState {
  query = $state('')
  protocolIdx = $state(0)
  decisionIdx = $state(0)
  repoLabel = $state('')
  serviceLabel = $state('')
  configOnly = $state(false)
  showHandshakes = $state(false)
  hostWindow = $state.raw<{ RequestHost: string; Since: string; Until: string } | null>(null)
  selectedId = $state('')
  showRaw = $state(false)
  payloadTab = $state(0)
  limit = $state(DEFAULT_LIMIT)
  approvalSelected = $state('')
  notes = $state<Record<string, string>>({})
  /** Stand-in for POST /api/approvals/{id}/approve|deny. */
  decided = $state<Record<string, Decided>>({})
  /** Cached remote rows/cursor across navigation for stale-while-revalidate. */
  remote = $state.raw<Event[] | undefined>()
  cursor = $state('')
  lastFilterKey = ''
  lastHeadId = ''
  paginated = false

  get hasActiveFilters() {
    return this.hostWindow !== null || this.configOnly || this.query.trim() !== '' || this.protocolIdx !== 0 || this.decisionIdx !== 0
      || this.repoLabel !== t('ops.filter-all') && this.repoLabel !== '' || this.serviceLabel !== t('ops.filter-all') && this.serviceLabel !== ''
  }

  showHost(id: string, since: string, until: string) {
    this.resetFilters()
    this.hostWindow = { RequestHost: id, Since: since, Until: until }
    this.showHandshakes = true
    this.selectedId = ''
    this.remote = undefined
    this.cursor = ''
    this.paginated = false
  }

  resetFilters() {
    this.hostWindow = null
    this.configOnly = false
    this.query = ''
    this.protocolIdx = 0
    this.decisionIdx = 0
    this.repoLabel = t('ops.filter-all')
    this.serviceLabel = t('ops.filter-all')
    this.limit = DEFAULT_LIMIT
  }
}

export const logsState = new LogsState()
