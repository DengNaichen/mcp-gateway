import { session } from './session.svelte'
export const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString()
export const servers = (_: string) => session.boot.registry.servers ?? []
export const tools = (_: string, id?: string) =>
  (session.boot.registry.tools ?? []).filter((t) => !id || t.server_id === id)
export const server = (s: string, id: string) => servers(s).find((row) => row.id === id)
export const readiness = (_: string) => session.boot.setup.source_readiness ?? {}
export const checks = (_: string) => session.boot.setup.source_checks ?? {}
export const credentials = (s: string, id: string) => readiness(s)[id]?.credentials?.credentials ?? []

export const toolDefaults = (s: string, id: string) =>
  tools(s, id).flatMap((t) => {
    const original = session.boot.tool_defaults?.[t.id]
    return original ? [{ id: t.id, ...original }] : []
  })
