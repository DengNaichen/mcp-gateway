import type { Bootstrap } from './types'
import type { ClientsSnapshot } from './clients'

type DesktopBridge = {
  call?<T>(name: string, ...args: unknown[]): Promise<T>
  on?(event: string, fn: (command: { kind: string; value: string }) => void): void
}

const FAST_METHODS = new Set(['Snapshot', 'Bootstrap', 'QueryEvents'])
const LONG_METHODS = new Set([
  'TestService',
  'SyncTools',
  'InstallMarket',
  'InstallFromMarket',
  'SaveCredentials',
  'Invoke',
  'Discover',
  'PingProfile',
  'ImportOpenAPI',
  'ClientPluginAction',
  'CheckPluginUpdates',
])

export const FAST_CALL_TIMEOUT_MS = 15_000
export const DEFAULT_CALL_TIMEOUT_MS = 30_000
export const LONG_CALL_TIMEOUT_MS = 120_000

export function timeoutForMethod(method: string): number {
  if (FAST_METHODS.has(method)) return FAST_CALL_TIMEOUT_MS
  if (LONG_METHODS.has(method)) return LONG_CALL_TIMEOUT_MS
  return DEFAULT_CALL_TIMEOUT_MS
}

function getBridge(): DesktopBridge {
  const bridge = (globalThis as { mygo?: DesktopBridge }).mygo
  if (!bridge || typeof bridge.call !== 'function') {
    throw new Error('Desktop bridge unavailable')
  }
  return bridge
}

export function callWithTimeout<T>(method: string, timeoutMs: number, ...args: unknown[]): Promise<T> {
  const bridge = getBridge()
  const invocation = bridge.call!<T>('Gateway.' + method, ...args)
  if (!(timeoutMs > 0)) return invocation
  let timer: ReturnType<typeof setTimeout> | undefined
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      reject(new Error(`Gateway.${method} timed out after ${timeoutMs}ms`))
    }, timeoutMs)
  })
  return Promise.race([invocation, timeout]).finally(() => {
    if (timer !== undefined) clearTimeout(timer)
  })
}

export function call<T>(method: string, ...args: unknown[]) {
  return callWithTimeout<T>(method, timeoutForMethod(method), ...args)
}

export type SyncStatus = 'ok' | 'retrying' | 'offline'
export type SyncState = {
  status: SyncStatus
  lastSyncAt: number
  lastError: string
  consecutiveFailures: number
}

export const syncState = $state<SyncState>({
  status: 'ok',
  lastSyncAt: 0,
  lastError: '',
  consecutiveFailures: 0,
})

const BASE_POLL_MS = 4000
const MAX_POLL_MS = 30_000

export function nextPollDelayMs(failures: number): number {
  if (failures <= 0) return BASE_POLL_MS
  return Math.min(MAX_POLL_MS, BASE_POLL_MS * 2 ** Math.min(failures, 4))
}

export function recordSyncSuccess() {
  syncState.lastSyncAt = Date.now()
  if (syncState.status !== 'ok') syncState.status = 'ok'
  if (syncState.lastError !== '') syncState.lastError = ''
  if (syncState.consecutiveFailures !== 0) syncState.consecutiveFailures = 0
}

export function recordSyncFailure(error: unknown) {
  syncState.consecutiveFailures += 1
  syncState.lastError = error instanceof Error ? error.message : String(error)
  syncState.status = syncState.consecutiveFailures >= 3 ? 'offline' : 'retrying'
}

type Snapshot = {
  theme: string
  lang: string
  login: boolean
  alwaysShowInDock: boolean
  platform: string
  boot: Bootstrap
  etag: string
  info: { channel: 'dev' | 'stable'; name: string; version: string; cli: string; slug: string }
  pluginVersion: string
  listenAddr: string
  dataDir: string
  clients: ClientsSnapshot
  communityTelemetry: boolean
  automaticUpdates: boolean
}

let initial: Snapshot
let current = $state.raw<Bootstrap>()
export const session = {
  get preferences() {
    return {
      theme: initial.theme,
      lang: initial.lang,
      login: initial.login,
      alwaysShowInDock: initial.alwaysShowInDock,
      platform: initial.platform,
      automaticUpdates: initial.automaticUpdates,
      communityTelemetry: initial.communityTelemetry,
      stable: initial.info.channel === "stable",
    }
  },
  get boot() {
    return current ?? initial.boot
  },
  get info() {
    return initial.info
  },
  get pluginVersion() {
    return initial.pluginVersion
  },
  get listenAddr() {
    return initial.listenAddr
  },
  get dataDir() {
    return initial.dataDir
  },
  get clients() {
    return initial.clients
  },
}
let etag = ''
let refreshQueue = Promise.resolve()
export function refresh() {
  const request = refreshQueue.then(async () => {
    try {
      const next = await call<{ boot?: Bootstrap; etag: string }>('Bootstrap', etag)
      if (next.boot) {
        current = next.boot
        etag = next.etag
      }
      recordSyncSuccess()
    } catch (error) {
      recordSyncFailure(error)
      throw error
    }
  })
  refreshQueue = request.catch(() => {})
  return request
}
export function updatePreference(key: string, value: string) {
  if (key === 'login') initial.login = value === 'true'
  if (key === 'alwaysShowInDock') initial.alwaysShowInDock = value === 'true'
  if (key === 'communityTelemetry') initial.communityTelemetry = value === 'true'
  if (key === 'automaticUpdates') initial.automaticUpdates = value === 'true'
  if (key === 'lang') initial.lang = value
  if (key === 'theme') initial.theme = value
}
export async function load() {
  initial = await call<Snapshot>('Snapshot')
  etag = initial.etag
  recordSyncSuccess()
}
