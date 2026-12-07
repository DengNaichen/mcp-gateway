// Pure helpers ported from the desktop service detail page:
//   app/service_readiness.go (PresentServiceReadiness), services/format.go,
//   services/credentials.go (credentialEntryStatus), telemetry.FormatTime.
import { t } from '@mcp-gateway/ui/core/i18n'
import type { CredentialStatus, Server } from '$data/types'
import { presentReadiness, type CheckDisplay, type PresentedReadiness } from '../readiness'

const pad = (n: number) => String(n).padStart(2, '0')

/** telemetry.FormatTime: local "MM-DD HH:mm:ss", "—" for zero. */
export function formatTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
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

// ---------------------------------------------------------------- credentials

export interface CredLabel { label: string; dot: string; text: string }
const C = {
  success: 'var(--sail-success-ink)', warning: 'var(--sail-warning-ink)', danger: 'var(--sail-danger-ink)',
  muted: 'var(--sail-ink-muted)', faint: 'var(--sail-ink-faint)', body: 'var(--sail-ink-body)', strong: 'var(--sail-ink-strong)',
}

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

export type { CheckDisplay }
export type Readiness = PresentedReadiness
export { presentReadiness }
