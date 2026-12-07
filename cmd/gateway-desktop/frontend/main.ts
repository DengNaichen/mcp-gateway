import '$lib/catalogs.svelte'
import { mount } from 'svelte'
import Application from './src/Application.svelte'
import { load, nextPollDelayMs, recordSyncFailure, recordSyncSuccess, refresh, session, syncState } from './src/data/session.svelte'
import '@mcp-gateway/ui/styles/tokens.css'
import '@mcp-gateway/ui/styles/base.css'
import { t } from '@mcp-gateway/ui/core/i18n'
import { toast } from '@mcp-gateway/ui/core/toast.svelte'

import { refreshClients } from './src/pages/clients/state.svelte'
import { route } from '@mcp-gateway/ui/core/router.svelte'
import { ls } from './src/pages/services/list/model.svelte'

type DesktopBridge = {
  on?(event: string, fn: (command: { kind: string; value: string }) => void): void
}

const STARTUP_MAX_ATTEMPTS = 12
const STARTUP_BASE_DELAY_MS = 250
const STARTUP_MAX_DELAY_MS = 1500

function isStartingError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error)
  return /gateway is starting/i.test(message)
}

function sleep(ms: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, ms))
}

function applyInitialTheme() {
  const dark = window.matchMedia?.('(prefers-color-scheme: dark)').matches
  document.documentElement.dataset.theme = route.param('theme') || (dark ? 'dark' : 'light')
}

function renderBootState(target: HTMLElement, mode: 'loading' | 'error', title: string, detail = '', onRetry?: () => void) {
  target.replaceChildren()
  const wrap = document.createElement('div')
  wrap.style.cssText =
    'height:100%;display:flex;align-items:center;justify-content:center;padding:24px;background:var(--sail-bg-canvas);color:var(--sail-ink-body);'

  const card = document.createElement('div')
  card.style.cssText =
    'width:100%;max-width:420px;display:flex;flex-direction:column;align-items:center;gap:12px;padding:24px;border-radius:var(--sail-radius-lg);background:var(--sail-bg-surface);border:1px solid var(--sail-surface-border);box-shadow:var(--sail-card-shadow);text-align:center;'

  if (mode === 'loading') {
    const dot = document.createElement('div')
    dot.style.cssText =
      'width:10px;height:10px;border-radius:999px;background:var(--sail-accent);opacity:0.85;'
    card.append(dot)
  }

  const heading = document.createElement('div')
  heading.textContent = title
  heading.style.cssText =
    'font-size:var(--sail-text-md);font-weight:var(--sail-weight-semibold);color:var(--sail-ink-strong);'
  card.append(heading)

  if (detail) {
    const body = document.createElement('div')
    body.textContent = detail
    body.style.cssText =
      'font-size:var(--sail-text-xs);line-height:var(--sail-leading-normal);color:var(--sail-ink-muted);word-break:break-word;user-select:text;'
    card.append(body)
  }

  if (onRetry) {
    const retry = document.createElement('button')
    retry.type = 'button'
    retry.textContent = t('app.connect.retry')
    retry.style.cssText =
      'margin-top:4px;height:var(--sail-control-h-md);padding:0 14px;border-radius:var(--sail-radius-sm);background:var(--sail-accent);color:var(--sail-accent-ink);font-size:var(--sail-text-sm);font-weight:var(--sail-weight-medium);cursor:pointer;'
    retry.onclick = onRetry
    card.append(retry)
  }

  wrap.append(card)
  target.append(wrap)
}

async function loadWithRetry(target: HTMLElement) {
  let delay = STARTUP_BASE_DELAY_MS
  for (let attempt = 1; attempt <= STARTUP_MAX_ATTEMPTS; attempt++) {
    try {
      await load()
      return
    } catch (error) {
      if (!isStartingError(error) || attempt === STARTUP_MAX_ATTEMPTS) {
        throw error
      }
      renderBootState(target, 'loading', t('app.connect.starting'))
      await sleep(delay)
      delay = Math.min(STARTUP_MAX_DELAY_MS, Math.round(delay * 1.5))
    }
  }
}

async function start() {
  const target = document.getElementById('app')!
  applyInitialTheme()
  renderBootState(target, 'loading', t('app.connect.loading'))
  try {
    await loadWithRetry(target)
    const prefs = session.preferences
    route.setParam('theme', prefs.theme === 'system' ? null : prefs.theme)
    route.setParam('lang', prefs.lang === 'en' ? 'en' : null)
    document.title = session.info.name + ' · ' + session.info.version
    target.replaceChildren()
    mount(Application, { target })
    void refreshClients('desktop').catch(() => {})

    let pending = false
    let pollTimer: number | undefined
    let notifiedOffline = false

    const scheduleNext = () => {
      if (pollTimer !== undefined) window.clearTimeout(pollTimer)
      const delay = nextPollDelayMs(syncState.consecutiveFailures)
      pollTimer = window.setTimeout(() => {
        pollTimer = undefined
        void sync()
      }, delay)
    }

    const sync = async () => {
      if (document.hidden) {
        scheduleNext()
        return
      }
      if (pending) return
      pending = true
      try {
        if (route.segments[1] === 'clients') {
          await refreshClients('desktop')
          recordSyncSuccess()
        } else {
          await refresh()
        }
        notifiedOffline = false
      } catch (error) {
        if (route.segments[1] === 'clients') {
          recordSyncFailure(error)
        }
        if (!notifiedOffline && syncState.status === 'offline') {
          notifiedOffline = true
          toast(t('app.toast.refresh_failed', error instanceof Error ? error.message : String(error)), 'danger')
        }
      } finally {
        pending = false
        scheduleNext()
      }
    }

    const bridge = (globalThis as { mygo?: DesktopBridge }).mygo
    bridge?.on?.('desktop-command', ({ kind, value }) => {
      if (kind === 'navigate') {
        if (value === 'market' || value === 'services') ls.subtab = value === 'market' ? 1 : 0
        route.go('/app/' + (value === 'market' ? 'services' : value))
      } else if (kind === 'theme') route.setParam('theme', value === 'system' ? null : value)
      else if (kind === 'refresh') void sync()
      else if (kind === 'clients') void refreshClients('desktop').catch((e) => toast(String(e), 'danger'))
      else if (kind === 'toast') toast(value)
    })

    const wakeSync = () => {
      if (!document.hidden) void sync()
    }
    window.addEventListener('focus', wakeSync)
    document.addEventListener('visibilitychange', wakeSync)
    scheduleNext()
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error)
    renderBootState(target, 'error', t('app.connect.failed_title'), detail, () => {
      void start()
    })
  }
}
void start()
