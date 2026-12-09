import { session, refresh, call, updatePreference } from './session.svelte'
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

export const maxTools = (_: string) => session.boot.settings.max_tools
export const settingsState = (_: string): SettingsState => ({
  profiles: session.boot.profiles ?? [],
  credentialsPersistent: session.boot.credentials_persistent,
})
export const desktopInfo = (_: string): DesktopInfo => ({
  ...session.info,
  pluginVersion: session.pluginVersion,
  mcpUrl: session.boot.mcp_url,
  listenAddr: session.listenAddr,
  dataDir: session.dataDir,
  updatesSupported: session.info.channel === 'stable',
})

export const platformPreferences = () => session.preferences
export async function setPreference(key: string, value: string) {
  await call<void>('Preference', key, value)
  updatePreference(key, value)
}
export async function openExternal(target: 'github' | 'issues') {
  await call<void>('Preference', 'openExternal', target)
}
export async function pingModel(
  settings: import('./types').Settings,
  id: string,
  apiKey: string,
  clearKey: boolean,
) {
  const result = await call<{ ok: boolean; model: string; duration_ms: number }>('PingProfile', {
    ...settings,
    profile_id: id,
    api_key: apiKey,
    clear_key: clearKey,
  })
  return result.ok
    ? { kind: 'ok' as const, model: result.model, durationMs: result.duration_ms }
    : { kind: 'no_answer' as const }
}
export async function changeProfile(
  action: 'save' | 'activate' | 'delete',
  id: string,
  profiles: ModelProfile[],
  form?: import('../pages/settings/ProfileDialog.svelte').SaveInput,
) {
  if (action === 'save' && form) {
    const { apiKey, clearKey, ...settings } = form
    await call('SaveProfile', {
      ...settings,
      api_key: apiKey,
      clear_key: clearKey,
      skip_ping: true,
      keep_active: profiles.length > 0 && !profiles.find((p) => p.id === id)?.active,
    })
  } else if (action === 'activate') await call('ActivateProfile', id)
  else await call('DeleteProfile', id)
  await refresh()
  return session.boot.profiles ?? []
}
