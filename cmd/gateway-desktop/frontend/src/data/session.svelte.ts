import type { Bootstrap } from './types'
import type { ClientsSnapshot } from './clients'

declare const mygo: { call<T>(name: string, ...args: unknown[]): Promise<T> }
export function call<T>(method: string, ...args: unknown[]) {
  return mygo.call<T>('Gateway.' + method, ...args)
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
let updatedAt = $state(Date.now())
export const snapshotTime = () => updatedAt
let etag = ''
let refreshQueue = Promise.resolve()
export function refresh() {
  const request = refreshQueue.then(async () => {
    const next = await call<{ boot?: Bootstrap; etag: string }>('Bootstrap', etag)
    if (next.boot) {
      current = next.boot
      etag = next.etag
      updatedAt = Date.now()
    }
  })
  refreshQueue = request.catch(() => {})
  return request
}
export function updatePreference(key: string, value: string) {
  if (key === 'login') initial.login = value === 'true'
  if (key === 'alwaysShowInDock') initial.alwaysShowInDock = value === 'true'
  if (key === 'automaticUpdates') initial.automaticUpdates = value === 'true'
  if (key === 'lang') initial.lang = value
  if (key === 'theme') initial.theme = value
}
export async function load() {
  initial = await call<Snapshot>('Snapshot')
  etag = initial.etag
}
