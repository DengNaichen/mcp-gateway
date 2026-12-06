import type { ScenarioId } from '$data/scenario.svelte'
import type { ConnectionCheck, CredentialStatus, Server, Tool, ServiceReadiness } from '$data/types'
import type { Readiness } from './model'
export type OAuthStatus = { enabled?: boolean; authorized?: boolean }
export type Upgrade = { title: string; endpoint: string; homepage?: string }

export interface Creds {
  credentials: CredentialStatus[]
  persistent: boolean
  oauth: OAuthStatus | null
  oauth_upgrade: Upgrade | null
}

export interface View {
  key: string
  sc: ScenarioId
  server: Server
  tools: Tool[]
  source: ServiceReadiness
  check: ConnectionCheck | undefined
  creds: Creds
  readiness: Readiness
}
