// Port of cmd/gateway-desktop/internal/app/service_readiness.go and triage.go:
// gateway readiness (status + action) -> desktop label / tone / row action.
// Pure functions, safe for other pages to import read-only.
import { t } from '$lib/i18n'
import type { BadgeTone } from '$lib/sail'
import type { ConnectionCheck, Server, ServiceReadiness } from '$lib/mock/types'

export type ReadinessKind = ServiceReadiness['status']
export type ActionKind = 'none' | 'fill_credentials' | 'oauth_sign_in' | 'test_connection' | 'open_read_only_tools'
export type CheckDisplay = 'none' | 'success' | 'subtle' | 'warn' | 'danger'

export type OAuthUpgrade = { endpoint: string; homepage?: string; title: string }

export type PresentedReadiness = {
  kind: ReadinessKind
  /** CSS color of the status dot. */
  dotColor: string
  badgeLabel: string
  badgeTone: BadgeTone
  statusLabel: string
  rowSummary: string
  referencedVars: string[]
  missingVars: string[]
  credSummary: string
  credDanger: boolean
  oauthUpgrade: OAuthUpgrade | null
  checkLabel: string
  checkDisplay: CheckDisplay
  alertTone: BadgeTone
  alertTitle: string
  alertDetail: string
  alertAction: ActionKind
  alertActionLabel: string
}

const FAINT = 'var(--sail-ink-faint)'
const DANGER = 'var(--sail-danger-ink)'
const WARNING = 'var(--sail-warning-ink)'
const SUCCESS = 'var(--sail-success-ink)'

/** telemetry.FormatTime: local "MM-DD HH:mm:ss", or an em dash when zero. */
export function formatTime(iso: string | undefined | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

const or = (...v: (string | undefined)[]) => v.find((x) => x) ?? ''

/** PresentServiceReadiness. */
export function presentReadiness(
  s: Server,
  source: ServiceReadiness | undefined,
  check: ConnectionCheck | undefined,
): PresentedReadiness {
  const hasCheck = check !== undefined
  const src = source ?? ({ status: '', action: '', credentials: { credentials: null, persistent: true } } as unknown as ServiceReadiness)
  const missing = src.missing_vars ?? []
  let action = src.action as string
  if (action === 'open_tools' || action === '') action = 'none'
  const r: PresentedReadiness = {
    kind: src.status as ReadinessKind, dotColor: '', badgeLabel: '', badgeTone: 'neutral', statusLabel: '', rowSummary: '',
    referencedVars: [], missingVars: missing, credSummary: '', credDanger: false, oauthUpgrade: null,
    checkLabel: '', checkDisplay: 'none', alertTone: 'neutral', alertTitle: '', alertDetail: '',
    alertAction: action as ActionKind, alertActionLabel: '',
  }
  if (r.kind === 'demo') {
    r.dotColor = FAINT
    r.badgeLabel = t('common.demo')
    r.statusLabel = t('readiness.demo.status')
    return r
  }
  const creds = src.credentials
  r.referencedVars = (creds.credentials ?? []).map((c) => c.name)
  const joined = missing.join(', ')
  if (missing.length > 0) {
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
  const upgrade = (creds.oauth_upgrade ?? null) as OAuthUpgrade | null

  switch (r.kind) {
    case 'disabled':
      r.dotColor = FAINT
      r.statusLabel = t('common.disabled')
      r.oauthUpgrade = upgrade
      if (hasCheck) {
        r.checkLabel = t('readiness.check.history', at)
        r.checkDisplay = 'subtle'
      }
      if (missing.length > 0) r.rowSummary = t('readiness.cred.disabled_missing', joined)
      break
    case 'missing_credentials': {
      r.dotColor = DANGER
      r.badgeTone = r.alertTone = 'danger'
      r.badgeLabel = t('common.missing_credentials')
      r.rowSummary = t('readiness.alert.missing_creds', joined)
      r.checkLabel = t('readiness.check.unchecked')
      r.checkDisplay = 'subtle'
      if (failedCheck) r.checkLabel = t('readiness.check.error_at', at)
      else if (hasCheck) r.checkLabel = t('readiness.check.passed_at', at)
      r.alertTitle = t('readiness.alert.missing_creds_prefix', joined)
      r.alertDetail = t('readiness.cred.detail_missing', joined)
      if (s.kind === 'cli') r.alertDetail = t('readiness.cred.detail_missing_cli', joined)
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
      r.dotColor = WARNING
      r.badgeTone = r.alertTone = 'warning'
      r.badgeLabel = t('readiness.oauth.status_unauthorized')
      r.rowSummary = t('readiness.oauth.row_summary')
      r.credDanger = true
      r.checkLabel = t('readiness.check.unauthorized')
      r.checkDisplay = 'subtle'
      r.alertTitle = t('readiness.alert.oauth_required')
      r.alertDetail = t('readiness.oauth.detail_required', s.name)
      if (failedCheck && !check!.stale) {
        r.dotColor = DANGER
        r.badgeTone = r.alertTone = 'danger'
        r.badgeLabel = t('readiness.oauth.status_failed')
        r.checkLabel = t('readiness.check.error_at', at)
        r.checkDisplay = 'danger'
        r.alertTitle = t('readiness.alert.oauth_failed')
        if (detail) r.alertDetail = t('readiness.oauth.detail_failed', detail)
      }
      r.alertActionLabel = t('readiness.action.oauth_sign_in')
      break
    case 'connection_failed':
      r.dotColor = DANGER
      r.badgeTone = r.alertTone = 'danger'
      r.badgeLabel = t('readiness.conn.error')
      r.rowSummary = or(detail, message)
      r.checkLabel = t('readiness.check.error_at', at)
      r.checkDisplay = 'danger'
      r.alertTitle = or(message, t('readiness.conn.failed_title'))
      r.alertDetail = detail
      r.alertActionLabel = t('readiness.action.retest')
      break
    case 'invoke_failed': {
      r.dotColor = DANGER
      r.badgeTone = r.alertTone = 'danger'
      r.badgeLabel = t('readiness.invoke.failed_badge')
      r.statusLabel = t('readiness.invoke.failed_status')
      r.checkLabel = t('readiness.check.unchecked')
      r.checkDisplay = 'subtle'
      if (failedCheck) r.checkLabel = t('readiness.check.error_at', at)
      else if (hasCheck) r.checkLabel = t('readiness.check.passed_at', at)
      const fail = src.invoke_failure
      if (fail) {
        r.alertDetail = or(fail.detail, t('readiness.invoke.failed_default'))
        r.rowSummary = t('readiness.invoke.row_summary', fail.tool_id, r.alertDetail)
        r.alertTitle = t('readiness.invoke.alert_title', fail.tool_id, formatTime(fail.time))
      }
      r.alertActionLabel = t('readiness.action.probe_now')
      break
    }
    case 'unverified':
    default:
      if (r.kind === 'unverified' || (r.kind as string) === '') {
        r.dotColor = WARNING
        r.badgeTone = r.alertTone = 'warning'
        r.badgeLabel = t('readiness.unverified.badge')
        r.statusLabel = t('readiness.unverified.status')
        r.rowSummary = t('readiness.unverified.row_summary')
        r.checkLabel = t('readiness.check.unchecked')
        r.checkDisplay = 'subtle'
        r.alertTitle = t('readiness.unverified.row_prefix')
        r.alertDetail = t('readiness.unverified.alert_detail')
        if (hasCheck && check!.stale) {
          r.statusLabel = t('readiness.stale.status')
          r.rowSummary = t('readiness.stale.row_summary', at)
          r.checkLabel = t('readiness.check.stale_at', at)
          r.checkDisplay = 'warn'
          r.alertTitle = t('readiness.stale.alert_title')
          r.alertDetail = t('readiness.stale.alert_detail', at)
        }
        r.alertActionLabel = t('common.test_connection')
      }
      break
    case 'no_open_tools':
      r.dotColor = WARNING
      r.badgeTone = r.alertTone = 'warning'
      r.badgeLabel = t('readiness.no_tools.badge')
      r.rowSummary = t('readiness.no_tools.row_summary', src.tool_count)
      r.alertTitle = t('readiness.no_tools.alert_title')
      r.alertDetail = t('readiness.no_tools.alert_detail')
      r.checkLabel = at
      r.checkDisplay = 'success'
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
      r.dotColor = SUCCESS
      r.statusLabel = t('readiness.ready.status')
      r.checkLabel = at
      r.checkDisplay = 'success'
      break
  }
  r.statusLabel = or(r.statusLabel, r.badgeLabel)
  return r
}

export const isHealthyReady = (r: PresentedReadiness) => r.kind === 'ready'
export const hasError = (r: PresentedReadiness) =>
  r.kind === 'missing_credentials' || r.kind === 'oauth_required' || r.kind === 'connection_failed' || r.kind === 'invoke_failed'
export const needsAttention = (r: PresentedReadiness) =>
  (r.kind as string) === '' || r.kind === 'unverified' || r.kind === 'no_open_tools'

/** Triage buckets in sort order: 需处理, 待验证, 就绪, 已停用. */
export const TRIAGE_ATTENTION = 0
export const TRIAGE_PENDING = 1
export const TRIAGE_READY = 2
export const TRIAGE_DISABLED = 3
export const TRIAGE_BUCKET_COUNT = 4
export type TriageBucket = 0 | 1 | 2 | 3

const bucketLabelKeys = ['readiness.bucket.attention', 'readiness.unverified.badge', 'readiness.ready.status', 'common.disabled']
export const bucketLabel = (b: number) => t(bucketLabelKeys[b])

export function triageBucket(r: PresentedReadiness): TriageBucket {
  if (r.kind === 'disabled' || r.kind === 'demo') return TRIAGE_DISABLED
  if (hasError(r)) return TRIAGE_ATTENTION
  if (needsAttention(r)) return TRIAGE_PENDING
  return TRIAGE_READY
}

/** The single in-row fix offered by the services list. */
export function rowAction(r: PresentedReadiness): { action: ActionKind; label: string } {
  switch (r.alertAction) {
    case 'fill_credentials':
      return { action: 'fill_credentials', label: t('readiness.row_action.fill_creds') }
    case 'oauth_sign_in':
      return { action: 'oauth_sign_in', label: t('readiness.row_action.oauth_sign_in') }
    case 'test_connection':
      return { action: 'test_connection', label: r.kind === 'unverified' ? t('common.test_connection') : t('readiness.row_action.retest') }
    case 'open_read_only_tools':
      return { action: 'open_read_only_tools', label: t('readiness.row_action.enable_read_only') }
  }
  return { action: 'none', label: '' }
}

/** Whether a bulk "test all" should include this service. */
export const probeable = (r: PresentedReadiness) => r.alertAction === 'test_connection'
