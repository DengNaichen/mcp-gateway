// Settings domain: routing model profiles, keychain state and the desktop-local
// values the settings page shows.
import type { ScenarioId } from './scenario.svelte'
import type { ModelProfile, Schemas } from './types'

type Health = Schemas['Health']
type Settings = Schemas['Settings']

/** Desktop-local values (not in the REST API): mirrors buildinfo + app.Runtime + Platform. */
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

const at = '2026-12-05T08:00:00Z'
const p = (id: string, model: string, base_url: string, active: boolean, key_configured: boolean, extra: Partial<ModelProfile> = {}): ModelProfile => ({
  id, model, base_url, active, key_configured, max_tools: 6, timeout_seconds: 45, updated_at: at, ...extra,
})

const longModel = 'accounts/fireworks/models/deepseek-r1-distill-llama-70b-instruct-with-extremely-long-suffix-2026-12-05-preview'
const longUrl = 'https://my-very-long-internal-llm-gateway.corp.example-company.internal.example.com/openai/deployments/production-eastus2-primary/v1'

export const maxTools = (s: ScenarioId) => settingsState(s).profiles.find(p => p.active)?.max_tools ?? 6

export function settingsState(s: ScenarioId): SettingsState {
  switch (s) {
    case 'first-run':
    case 'empty':
      return { profiles: [], credentialsPersistent: true }
    case 'attention':
      return {
        credentialsPersistent: false,
        profiles: [
          p('mp-1', 'gpt-4.1-mini', 'https://api.openai.com/v1', true, true),
          p('mp-2', 'qwen2.5-7b-instruct', 'http://127.0.0.1:11434/v1', false, false, { max_tools: 8, timeout_seconds: 30 }),
        ],
      }
    case 'dirty':
      return {
        credentialsPersistent: true,
        profiles: [
          p('mp-1', longModel, longUrl + '?api-version=2024-10-21&token=hunter2', true, true, { max_tools: 12, timeout_seconds: 180 }),
          p('mp-2', 'claude-sonnet-4-5-20251001-with-an-unbroken-identifier-that-never-wraps-anywhere', 'https://user:secret@proxy.example.com/' + 'a/'.repeat(30) + 'v1', false, true),
          p('mp-3', 'm', 'not a url', false, false),
        ],
      }
    case 'healthy':
      return { credentialsPersistent: true, profiles: [p('mp-1', 'gpt-4.1-mini', 'https://api.openai.com/v1', true, true)] }
    default:
      return {
        credentialsPersistent: true,
        profiles: [
          p('mp-1', 'gpt-4.1-mini', 'https://api.openai.com/v1', true, true),
          p('mp-2', 'deepseek-chat', 'https://api.deepseek.com/v1', false, true, { max_tools: 8, timeout_seconds: 60 }),
          p('mp-3', 'qwen2.5-7b-instruct', 'http://127.0.0.1:11434/v1', false, false),
        ],
      }
  }
}

/** settings.ModelNeedsAttention: no routing model, or a key that will not survive a restart. */
export function modelNeedsAttention(st: SettingsState): boolean {
  if (st.profiles.length === 0) return true
  return !st.credentialsPersistent && st.profiles.some((x) => x.key_configured)
}

export function desktopInfo(s: ScenarioId): DesktopInfo {
  const dev = s === 'dirty'
  return {
    channel: dev ? 'dev' : 'stable',
    name: dev ? 'MCP Gateway Dev' : 'MCP Gateway',
    version: dev ? '0.3.14-dev.7' : '0.3.14',
    pluginVersion: '0.3.2',
    cli: dev ? 'mgw-dev' : 'mgw',
    mcpUrl: dev ? 'http://127.0.0.1:8789/mcp' : 'http://127.0.0.1:8788/mcp',
    listenAddr: dev ? '127.0.0.1:8789' : '127.0.0.1:8788',
    dataDir: s === 'dirty'
      ? '/Users/someone-with-a-long-name/Library/Application Support/MCP Gateway Dev/very/deeply/nested/data/directory/path'
      : '/Users/nd/Library/Application Support/MCP Gateway',
    updatesSupported: !dev,
  }
}

export function health(s: ScenarioId): Health {
  const d = desktopInfo(s)
  return {
    application: d.name, channel: d.channel, version: d.version, status: 'ok',
    data_identity: d.channel === 'dev' ? 'dev-0001' : 'stable-0001', instance_id: 'inst-7f3a',
  }
}

/**
 * Stand-in for POST /api/model/ping; hostnames steer the outcome so every
 * state of the dialog is reachable: "fail" = transport error, "silent" =
 * model did not answer, anything else = ok.
 */
export function pingModel(form: Settings, _id: string, _key: string, _clear: boolean): { kind: 'ok'; model: string; durationMs: number } | { kind: 'error'; message: string } | { kind: 'no_answer' } {
  if (/fail/i.test(form.base_url)) return { kind: 'error', message: 'dial tcp 127.0.0.1:1: connect: connection refused' }
  if (/silent/i.test(form.base_url)) return { kind: 'no_answer' }
  return { kind: 'ok', model: form.model, durationMs: 420 }
}

export const platformPreferences = () => ({ login: false, alwaysShowInDock: true, communityTelemetry: true, stable: true, platform: 'darwin/arm64', automaticUpdates: true })
export async function setPreference(_key: string, _value: string) {}
export async function openExternal(target: 'github' | 'issues') {
  const url = target === 'issues' ? 'https://github.com/DengNaichen/mcp-gateway/issues' : 'https://github.com/DengNaichen/mcp-gateway'
  window.open(url, '_blank', 'noopener,noreferrer')
}
export async function changeProfile(action: 'save'|'activate'|'delete', id: string, profiles: ModelProfile[], form?: import('$pages/settings/ProfileDialog.svelte').SaveInput) {
  if (action === 'activate') return profiles.map(p => ({...p, active:p.id===id}))
  if (action === 'delete') {
    const rest = profiles.filter(p=>p.id!==id)
    if (rest.length && !rest.some(p=>p.active)) rest[0] = {...rest[0], active:true}
    return rest
  }
  if (!form) throw new Error('Missing profile')
  const old = profiles.find(p=>p.id===id)
  const {apiKey,clearKey,...settings}=form
  const saved = {...old, ...settings, id:id||crypto.randomUUID(), active:old?.active??!profiles.length, key_configured:!!apiKey||(!clearKey&&!!old?.key_configured)}
  return old ? profiles.map(p=>p.id===id?saved:p) : [...profiles,saved]
}
