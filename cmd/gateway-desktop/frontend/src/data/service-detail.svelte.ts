import type { View } from '$pages/services/detail/view'
import { presentReadiness } from '$pages/services/detail/model'
import type { Server, Tool, Schemas, ConnectionCheck } from './types'
import { servers, server, tools, readiness, checks } from './services'
import { call, refresh } from './session.svelte'

export async function mutate<T>(method: string, ...args: unknown[]) {
  const result = await call<T>(method, ...args)
  await refresh()
  return result
}
export const serviceIDs = (s: string) => servers(s).map((row) => row.id)
export function buildView(sc: string, id: string): View | null {
  const row = server(sc, id)
  if (!row) return null
  const source = readiness(sc)[id]
  const check = checks(sc)[id]
  if (!source) return null
  const credentials = source.credentials
  return {
    key: sc + '|' + id,
    sc,
    server: row,
    tools: tools(sc, id),
    source,
    check,
    readiness: presentReadiness(row, source, check),
    creds: {
      credentials: credentials?.credentials ?? [],
      persistent: !!credentials?.persistent,
      oauth: credentials?.oauth ?? null,
      oauth_upgrade: credentials?.oauth_upgrade ?? null,
    },
  }
}

export const actions = {
  sync: (v: View) => mutate<number>('SyncTools', v.server.id),
  setServerEnabled: (v: View, enabled: boolean) => mutate('SetEnabled', v.server.id, enabled),
  deleteService: (v: View) => mutate('RemoveServer', v.server.id),
  saveConfig: (v: View, server: Server) => mutate<Schemas['SavedServer']>('SaveServer', server),
  setWhitelist: (v: View, ids: string[]) => mutate('SetWhitelist', v.server.id, ids),
  patchTool: (v: View, id: string, patch: Partial<Tool>) => mutate('PatchTool', id, patch),
  addHttpTool: (v: View, tool: Tool) => mutate('SaveTool', tool),
  async probe(v: View) {
    const check = await mutate<ConnectionCheck>('TestService', v.server)
    return { ok: check.status === 'ok', message: check.message, check }
  },
  saveCredentials: (v: View, values: Record<string, string>) =>
    mutate('SaveCredentials', v.server.id, values),
  clearOAuth: (v: View) => mutate('ClearOAuth', v.server.id),
  async switchToOAuth(v: View) {
    if (!v.creds.oauth_upgrade) throw new Error('OAuth upgrade unavailable')
    const server = {
      ...v.server,
      kind: 'mcp',
      transport: 'http',
      endpoint: v.creds.oauth_upgrade.endpoint,
      oauth: true,
      enabled: true,
      command: '',
      args: [],
      env: {},
      work_dir: '',
      headers: {},
    }
    await mutate('TestService', server)
  },
}
