// LogsPageState (cmd/gateway-desktop/internal/logs/logs.go). Module-level so the
// selection and filters survive navigating away and back, like the Go page.
import { t } from '$lib/i18n'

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
  selectedId = $state('')
  showRaw = $state(false)
  payloadTab = $state(0)
  limit = $state(DEFAULT_LIMIT)
  approvalSelected = $state('')
  notes = $state<Record<string, string>>({})
  /** Stand-in for POST /api/approvals/{id}/approve|deny. */
  decided = $state<Record<string, Decided>>({})
  /** Roots bound from the scope card (stand-in for SaveRepository). */
  boundRoots = $state<string[]>([])
  toast = $state('')

  get hasActiveFilters() {
    return this.configOnly || this.query.trim() !== '' || this.protocolIdx !== 0 || this.decisionIdx !== 0
      || this.repoLabel !== t('ops.filter-all') && this.repoLabel !== '' || this.serviceLabel !== t('ops.filter-all') && this.serviceLabel !== ''
  }

  resetFilters() {
    this.configOnly = false
    this.query = ''
    this.protocolIdx = 0
    this.decisionIdx = 0
    this.repoLabel = t('ops.filter-all')
    this.serviceLabel = t('ops.filter-all')
    this.limit = DEFAULT_LIMIT
  }

  notify(msg: string) {
    this.toast = msg
    setTimeout(() => { if (this.toast === msg) this.toast = '' }, 1800)
  }
}

export const logsState = new LogsState()
