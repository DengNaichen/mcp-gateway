import type { Bootstrap, Schemas } from './types'
import type { ClientsSnapshot } from './clients'

declare const mygo: { call<T>(name: string, ...args: unknown[]): Promise<T> }
export function call<T>(method: string, ...args: unknown[]) {
  return mygo.call<T>('Gateway.' + method, ...args)
}

type Snapshot = {
  boot: Bootstrap
  info: { channel: 'dev'; name: string; version: string; cli: string; slug: string }
  pluginVersion: string
  listenAddr: string
  dataDir: string
  clients: ClientsSnapshot
  maintenance: Schemas['MaintenanceStatus']
}

export let session: Snapshot
export async function load() {
  session = await call<Snapshot>('Snapshot')
}
