import type { Bootstrap, Schemas } from './types'
import type { ClientsSnapshot } from './clients'

declare const mygo: { call<T>(name: string, ...args: unknown[]): Promise<T> }
export function call<T>(method: string, ...args: unknown[]) {
  return mygo.call<T>('Gateway.' + method, ...args)
}

type Snapshot = {
  theme: string
  lang: string
  login: boolean
  platform: string
  boot: Bootstrap
  info: { channel: 'dev'; name: string; version: string; cli: string; slug: string }
  pluginVersion: string
  listenAddr: string
  dataDir: string
  clients: ClientsSnapshot
  maintenance: Schemas['MaintenanceStatus']
}

let initial: Snapshot
let current = $state.raw<Bootstrap>()
export const session = {
  get preferences() { return {theme:initial.theme, lang:initial.lang, login:initial.login, platform:initial.platform} },
  get boot() { return current ?? initial.boot },
  get info() { return initial.info },
  get pluginVersion() { return initial.pluginVersion },
  get listenAddr() { return initial.listenAddr },
  get dataDir() { return initial.dataDir },
  get clients() { return initial.clients },
  get maintenance() { return initial.maintenance },
}
let version = 0
export async function refresh() {
  const request = ++version
  const boot = await call<Bootstrap>('Bootstrap')
  if (request === version) current = boot
}
export async function load() {
  initial = await call<Snapshot>('Snapshot')
}
