import type { Server, ConnectionCheck, Schemas } from './types'
import { mutate } from './service-detail.svelte'
import { call, refresh } from './session.svelte'

export async function connectService(_s: string, server: Server) {
  const check = await mutate<ConnectionCheck>('TestService', server)
  if (check.status === 'error') throw new Error(check.message)
  return check.message
}
export async function registerCLI(_s: string, server: Server, token: string) {
  const saved = await call<Schemas['SavedServer']>('SaveServer', server)
  try {
    if (token) {
      await call('SaveCredentials', server.id, { GH_TOKEN: token })
      const check = await call<ConnectionCheck>('TestService', saved)
      if (check.status === 'error') throw new Error(check.message)
    }
  } catch (error) {
    await refresh().catch(() => {})
    throw error
  }
  await refresh()
  return saved.command_sha256 ?? ''
}
export async function importSpec(_s: string, server: Server, spec: string, url: string, ops: string[]) {
  const result = await mutate<Schemas['ImportOpenAPIResult']>('ImportAPI', server, spec, url, ops)
  return result.imported
}
