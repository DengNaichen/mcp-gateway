import { session } from './session.svelte'
import type { ModelProfile } from './types'
export type DesktopInfo = {
  channel: 'dev' | 'stable'
  name: string
  version: string
  pluginVersion: string
  cli: string
  mcpUrl: string
  listenAddr: string
  dataDir: string
  /** Platform.UpdatesSupported(): false for the Dev channel. */
  updatesSupported: boolean
}

export type SettingsState = {
  profiles: ModelProfile[]
  /** State.CredentialsPersistent: false when the system keychain is unavailable. */
  credentialsPersistent: boolean
}

export function modelNeedsAttention(st: SettingsState): boolean {
  if (st.profiles.length === 0) return true
  return !st.credentialsPersistent && st.profiles.some((x) => x.key_configured)
}


export const settingsState = (_: string): SettingsState => ({ profiles: session.boot.profiles ?? [], credentialsPersistent: session.boot.credentials_persistent })
export const desktopInfo = (_: string): DesktopInfo => ({ ...session.info, pluginVersion: session.pluginVersion, mcpUrl: session.boot.mcp_url, listenAddr: session.listenAddr, dataDir: session.dataDir, updatesSupported: false })
export const pingModel = (_settings: import('./types').Settings): {kind:'ok';model:string;durationMs:number} | {kind:'error';message:string} | {kind:'no_answer'} => ({ kind: 'error', message: '请在原生窗口中测试模型' })
