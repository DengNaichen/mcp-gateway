// Pure helpers ported from the desktop service detail page:
//   app/service_readiness.go (PresentServiceReadiness), services/format.go,
//   services/services.go (ServiceProtocolTag), services/services_list.go
//   (summarizeServiceTools), services/services_tools.go (filter / paginate),
//   services/credentials.go (credentialEntryStatus), telemetry.FormatTime.
import { t } from '$lib/i18n'
import type { BadgeTone } from '$lib/sail'
import type { ConnectionCheck, CredentialStatus, Server, ServiceReadiness, Tool } from '$lib/mock/types'

export const TOOL_PAGE_SIZE = 30

const pad = (n: number) => String(n).padStart(2, '0')

/** telemetry.FormatTime: local "MM-DD HH:mm:ss", "—" for zero. */
export function formatTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function protocolTag(s: Server): string {
  if (s.kind === 'http') return 'HTTP REST'
  if (s.kind === 'cli') return 'CLI'
  switch ((s.transport ?? '').trim().toLowerCase()) {
    case 'stdio': return 'MCP Stdio'
    case 'sse': return 'MCP SSE'
    default: return 'MCP Streamable HTTP'
  }
}

export function targetText(s: Server): string {
  if (s.kind === 'cli') return s.command?.trim() || '—'
  if (s.kind === 'mcp' && s.transport === 'stdio') {
    const joined = [s.command ?? '', ...(s.args ?? [])].filter((p, i) => i > 0 || p).join(' ').trim()
    return joined || '—'
  }
  return s.endpoint || '—'
}

export const isCLI = (s: Server) => s.kind === 'cli'
export const isStdio = (s: Server) => s.kind === 'mcp' && s.transport === 'stdio'

// ---------------------------------------------------------------- tools

export function toolCounts(tools: Tool[]) {
  const enabledTools = tools.filter((x) => x.enabled)
  const readOnly = enabledTools.filter((x) => x.read_only).length
  return { total: tools.length, enabled: enabledTools.length, readOnly, writable: enabledTools.length - readOnly }
}

export function toolMatchesFilter(x: Tool, filter: number): boolean {
  switch (filter) {
    case 1: return x.enabled
    case 2: return !x.enabled
    case 3: return x.read_only
    default: return true
  }
}

export function filterTools(tools: Tool[], filter: number, query: string): Tool[] {
  const q = query.trim().toLowerCase()
  return tools.filter((x) => toolMatchesFilter(x, filter) && (!q || `${x.name} ${x.description} ${x.id}`.toLowerCase().includes(q)))
}

export function paginate<T>(visible: T[], page: number, size = TOOL_PAGE_SIZE) {
  const totalPages = Math.max(1, Math.ceil(visible.length / size))
  const p = Math.min(Math.max(1, page), totalPages)
  const start = Math.min((p - 1) * size, visible.length)
  const end = Math.min(start + size, visible.length)
  return { items: visible.slice(start, end), page: p, totalPages, start, end, hasFooter: visible.length > size }
}

// ---------------------------------------------------------------- credentials

export interface CredLabel { label: string; dot: string; text: string }
const C = {
  success: 'var(--sail-success-ink)', warning: 'var(--sail-warning-ink)', danger: 'var(--sail-danger-ink)',
  muted: 'var(--sail-ink-muted)', faint: 'var(--sail-ink-faint)', body: 'var(--sail-ink-body)', strong: 'var(--sail-ink-strong)',
}
export const colors = C

/** credentialEntryStatus: controlled CLI sources only read the gateway store. */
export function credentialEntryStatus(e: CredentialStatus, persistent: boolean, gatewayStoreOnly: boolean): CredLabel {
  if (gatewayStoreOnly) {
    if (e.saved && !persistent) return { label: t('ops.credential-session-only'), dot: C.warning, text: C.muted }
    if (e.saved) return { label: t('ops.credential-keychain-managed'), dot: C.success, text: C.muted }
    if (e.environment) return { label: t('ops.credential-env-ignored'), dot: C.danger, text: C.danger }
    return { label: t('client.state.not-configured'), dot: C.danger, text: C.danger }
  }
  if (e.environment) return { label: t('ops.credential-from-env'), dot: C.success, text: C.muted }
  if (e.saved && !persistent) return { label: t('ops.credential-session-only'), dot: C.warning, text: C.muted }
  if (e.saved) return { label: t('ops.credential-saved'), dot: C.success, text: C.muted }
  if (e.configured) return { label: t('ops.credential-from-env'), dot: C.success, text: C.muted }
  return { label: t('client.state.not-configured'), dot: C.danger, text: C.danger }
}

// ---------------------------------------------------------------- readiness

export type CheckDisplay = 'none' | 'success' | 'subtle' | 'warn' | 'danger'

export interface Readiness {
  kind: string
  dotColor: string
  badgeLabel: string
  badgeTone: BadgeTone
  statusLabel: string
  rowSummary: string
  referencedVars: string[]
  missingVars: string[]
  credSummary: string
  credDanger: boolean
  oauthUpgrade: { title: string; endpoint: string; homepage?: string } | null
  checkLabel: string
  checkDisplay: CheckDisplay
  alertTone: BadgeTone
  alertTitle: string
  alertDetail: string
  alertAction: string
  alertActionLabel: string
}

/** PresentServiceReadiness: gateway status and action -> desktop copy. */
export function presentReadiness(s: Server, source: ServiceReadiness | undefined, check: ConnectionCheck | undefined): Readiness {
  const src = source ?? ({ status: '', action: '', credentials: { credentials: null, persistent: true }, tool_count: 0, enabled_tools: 0 } as unknown as ServiceReadiness)
  const hasCheck = !!check
  const r: Readiness = {
    kind: src.status, dotColor: '', badgeLabel: '', badgeTone: 'neutral', statusLabel: '', rowSummary: '',
    referencedVars: [], missingVars: src.missing_vars ?? [], credSummary: '', credDanger: false, oauthUpgrade: null,
    checkLabel: '', checkDisplay: 'none', alertTone: 'neutral', alertTitle: '', alertDetail: '',
    alertAction: src.action === 'open_tools' || src.action === '' ? 'none' : src.action, alertActionLabel: '',
  }
  if (r.kind === 'demo') {
    r.dotColor = C.faint
    r.badgeLabel = t('common.demo')
    r.statusLabel = t('readiness.demo.status')
    return r
  }
  const creds = src.credentials
  r.referencedVars = (creds.credentials ?? []).map((c) => c.name)
  const joined = r.missingVars.join(', ')
  if (r.missingVars.length > 0) {
    r.credSummary = t('readiness.cred.missing_list', joined)
    r.credDanger = true
  } else if (r.referencedVars.length > 0) {
    r.credSummary = t('readiness.cred.ready', r.referencedVars.length, r.referencedVars.length)
  } else if (creds.oauth?.authorized) {
    r.credSummary = t('readiness.oauth.authorized')
  } else if (creds.oauth) {
    r.credSummary = t('readiness.oauth.unauthorized')
    r.credDanger = true
  }

  const at = formatTime(check?.checked_at)
  const detail = (check?.detail ?? '').trim()
  const message = (check?.message ?? '').trim()
  const failedCheck = hasCheck && check!.status === 'error'
  const upgrade = creds.oauth_upgrade ?? null
  switch (r.kind) {
    case 'disabled':
      r.dotColor = C.faint
      r.statusLabel = t('common.disabled')
      r.oauthUpgrade = upgrade
      if (hasCheck) { r.checkLabel = t('readiness.check.history', at); r.checkDisplay = 'subtle' }
      if (r.missingVars.length > 0) r.rowSummary = t('readiness.cred.disabled_missing', joined)
      break
    case 'missing_credentials': {
      r.dotColor = C.danger; r.badgeTone = 'danger'; r.alertTone = 'danger'
      r.badgeLabel = t('common.missing_credentials')
      r.rowSummary = t('readiness.alert.missing_creds', joined)
      r.checkLabel = t('readiness.check.unchecked'); r.checkDisplay = 'subtle'
      if (failedCheck) r.checkLabel = t('readiness.check.error_at', at)
      else if (hasCheck) r.checkLabel = t('readiness.check.passed_at', at)
      r.alertTitle = t('readiness.alert.missing_creds_prefix', joined)
      r.alertDetail = s.kind === 'cli' ? t('readiness.cred.detail_missing_cli', joined) : t('readiness.cred.detail_missing', joined)
      const fail = src.invoke_failure
      if (fail) {
        r.rowSummary = t('readiness.cred.missing_recent_fail', joined, fail.tool_id)
        r.alertDetail = t('readiness.cred.detail_missing_recent', joined, fail.tool_id, formatTime(fail.time))
      }
      r.oauthUpgrade = upgrade
      if (upgrade) r.alertDetail = t('readiness.oauth.detail_upgrade', joined, upgrade.title, upgrade.endpoint)
      r.alertActionLabel = t('readiness.action.fill_creds')
      break
    }
    case 'oauth_required':
      r.dotColor = C.warning; r.badgeTone = 'warning'; r.alertTone = 'warning'
      r.badgeLabel = t('readiness.oauth.status_unauthorized')
      r.rowSummary = t('readiness.oauth.row_summary')
      r.credDanger = true
      r.checkLabel = t('readiness.check.unauthorized'); r.checkDisplay = 'subtle'
      r.alertTitle = t('readiness.alert.oauth_required')
      r.alertDetail = t('readiness.oauth.detail_required', s.name)
      if (failedCheck && !check!.stale) {
        r.dotColor = C.danger; r.badgeTone = 'danger'; r.alertTone = 'danger'
        r.badgeLabel = t('readiness.oauth.status_failed')
        r.checkLabel = t('readiness.check.error_at', at); r.checkDisplay = 'danger'
        r.alertTitle = t('readiness.alert.oauth_failed')
        if (detail) r.alertDetail = t('readiness.oauth.detail_failed', detail)
      }
      r.alertActionLabel = t('readiness.action.oauth_sign_in')
      break
    case 'connection_failed':
      r.dotColor = C.danger; r.badgeTone = 'danger'; r.alertTone = 'danger'
      r.badgeLabel = t('readiness.conn.error')
      r.rowSummary = detail || message
      r.checkLabel = t('readiness.check.error_at', at); r.checkDisplay = 'danger'
      r.alertTitle = message || t('readiness.conn.failed_title')
      r.alertDetail = detail
      r.alertActionLabel = t('readiness.action.retest')
      break
    case 'invoke_failed': {
      r.dotColor = C.danger; r.badgeTone = 'danger'; r.alertTone = 'danger'
      r.badgeLabel = t('readiness.invoke.failed_badge')
      r.statusLabel = t('readiness.invoke.failed_status')
      r.checkLabel = t('readiness.check.unchecked'); r.checkDisplay = 'subtle'
      if (failedCheck) r.checkLabel = t('readiness.check.error_at', at)
      else if (hasCheck) r.checkLabel = t('readiness.check.passed_at', at)
      const fail = src.invoke_failure
      if (fail) {
        r.alertDetail = fail.detail || t('readiness.invoke.failed_default')
        r.rowSummary = t('readiness.invoke.row_summary', fail.tool_id, r.alertDetail)
        r.alertTitle = t('readiness.invoke.alert_title', fail.tool_id, formatTime(fail.time))
      }
      r.alertActionLabel = t('readiness.action.probe_now')
      break
    }
    case 'unverified':
    case '':
      r.dotColor = C.warning; r.badgeTone = 'warning'; r.alertTone = 'warning'
      r.badgeLabel = t('readiness.unverified.badge')
      r.statusLabel = t('readiness.unverified.status')
      r.rowSummary = t('readiness.unverified.row_summary')
      r.checkLabel = t('readiness.check.unchecked'); r.checkDisplay = 'subtle'
      r.alertTitle = t('readiness.unverified.row_prefix')
      r.alertDetail = t('readiness.unverified.alert_detail')
      if (hasCheck && check!.stale) {
        r.statusLabel = t('readiness.stale.status')
        r.rowSummary = t('readiness.stale.row_summary', at)
        r.checkLabel = t('readiness.check.stale_at', at); r.checkDisplay = 'warn'
        r.alertTitle = t('readiness.stale.alert_title')
        r.alertDetail = t('readiness.stale.alert_detail', at)
      }
      r.alertActionLabel = t('common.test_connection')
      break
    case 'no_open_tools':
      r.dotColor = C.warning; r.badgeTone = 'warning'; r.alertTone = 'warning'
      r.badgeLabel = t('readiness.no_tools.badge')
      r.rowSummary = t('readiness.no_tools.row_summary', src.tool_count)
      r.alertTitle = t('readiness.no_tools.alert_title')
      r.alertDetail = t('readiness.no_tools.alert_detail')
      r.checkLabel = at; r.checkDisplay = 'success'
      if (r.alertAction === 'open_read_only_tools') r.alertActionLabel = t('readiness.action.enable_read_only')
      if (src.tool_count === 0) {
        r.badgeLabel = t('readiness.empty_tools.badge')
        r.statusLabel = t('readiness.empty_tools.status')
        r.rowSummary = t('readiness.empty_tools.row_summary')
        r.alertTitle = t('readiness.empty_tools.alert_title')
        r.alertDetail = t('readiness.empty_tools.alert_detail')
      }
      break
    case 'ready':
      r.dotColor = C.success
      r.statusLabel = t('readiness.ready.status')
      r.checkLabel = at; r.checkDisplay = 'success'
      break
  }
  r.statusLabel = r.statusLabel || r.badgeLabel
  return r
}

// ---------------------------------------------------------------- maintenance

const runStatusKeys: Record<string, string> = {
  queued: 'services.run_status.queued', running: 'services.run_status.running', ready: 'services.run_status.ready',
  published: 'services.run_status.published', no_change: 'services.run_status.no_change', failed: 'common.failed',
  cancelled: 'services.run_status.cancelled', dismissed: 'services.run_status.dismissed',
  interrupted: 'services.run_status.interrupted', rolled_back: 'services.run_status.rolled_back',
}
export const runStatusLabel = (status: string) => (runStatusKeys[status] ? t(runStatusKeys[status]) : status)
