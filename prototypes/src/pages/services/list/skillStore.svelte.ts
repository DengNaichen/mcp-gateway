// Skill admission allowlist (skills.go). Local mock: no shared skills mock exists yet.
import { t } from '$lib/i18n'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import type { Skill } from '$lib/mock/types'
import { minutesAgo, servers } from '$lib/mock/services'

const seed = (id: string, name: string, repos: string[], services: string[], enabled = true): Skill => ({
  id, name, enabled, allowed_repos: repos, allowed_services: services, updated_at: minutesAgo(600),
})

/** Skills the gateway would report for a scenario. */
function base(s: ScenarioId): Skill[] {
  if (s === 'empty' || s === 'first-run') return []
  return [
    seed('code-review', 'Code Review', ['*'], ['github', 'linear']),
    seed('release-notes', 'Release Notes', ['mcp-gateway'], ['github'], false),
    seed('incident-triage', '', ['*'], ['*']),
  ]
}

const local = $state<Record<string, Skill[]>>({})

export const skillsFor = (s: ScenarioId): Skill[] =>
  [...(local[s] ?? base(s))].sort((a, b) => a.id.localeCompare(b.id))

function write(s: ScenarioId, next: Skill[]) {
  local[s] = next
}
export const saveSkill = (s: ScenarioId, sk: Skill) =>
  write(s, [...(local[s] ?? base(s)).filter((x) => x.id !== sk.id), sk])
export const deleteSkill = (s: ScenarioId, id: string) => write(s, (local[s] ?? base(s)).filter((x) => x.id !== id))

export type SkillDraft = { id: string; name: string; repos: string; services: string }
export const newDraft = (): SkillDraft => ({ id: '', name: '', repos: '*', services: '*' })

const validSkillId = (s: string) => s !== '' && s.length <= 128 && /^[A-Za-z0-9._-]+$/.test(s)

/** Accepts a single "*" or a list of ids; null when invalid. */
function parseAllowlist(raw: string): string[] | null {
  const ids = raw.replace(/\n/g, ',').split(',').map((x) => x.trim()).filter(Boolean)
  if (ids.length === 0) return []
  if (ids.includes('*')) return ids.length === 1 ? ['*'] : null
  if (!ids.every(validSkillId)) return null
  return [...new Set(ids)]
}

export function buildSkill(d: SkillDraft): { skill?: Skill; err?: string } {
  const id = d.id.trim()
  if (!validSkillId(id)) return { err: t('skills.err-id') }
  const repos = parseAllowlist(d.repos)
  const services = parseAllowlist(d.services)
  if (!repos || !services) return { err: t('skills.err-allowlist') }
  return { skill: { id, name: d.name.trim() || undefined, enabled: true, allowed_repos: repos, allowed_services: services, updated_at: minutesAgo(0) } }
}

/** SkillScopeText: "repos · services", resolving service ids to display names. */
export function scopeText(sk: Skill, s: ScenarioId): string {
  const names = Object.fromEntries(servers(s).map((x) => [x.id, x.name]))
  const list = (ids: string[] | null, map: Record<string, string>, allKey: string) => {
    if (!ids || ids.length === 0) return t('skills.scope-none')
    if (ids.length === 1 && ids[0] === '*') return t(allKey)
    return ids.map((i) => map[i] || i).join(', ')
  }
  return `${list(sk.allowed_repos, {}, 'skills.scope-all-repos')} · ${list(sk.allowed_services, names, 'skills.scope-all-services')}`
}
