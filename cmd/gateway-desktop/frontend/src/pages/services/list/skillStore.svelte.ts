// Page-local editable overlay over the skills mock (skills.go).
import { t } from '@mcp-gateway/ui/core/i18n'
import type { ScenarioId } from '$data/scenario.svelte'
import type { Skill } from '$data/types'
import { persistSkill,removeSkill,skills as baseSkills } from '$data/skills'
import { scopes } from '$data/scopes'
import { minutesAgo, servers } from '$data/services'

const local = $state<Record<string, Skill[]>>({})
const toggleSeq = new Map<string, number>()
const confirmedEnabled = new Map<string, boolean>()

export const skillsFor = (s: ScenarioId): Skill[] =>
  [...(local[s] ?? baseSkills(s))].sort((a, b) => a.id.localeCompare(b.id))

function write(s: ScenarioId, next: Skill[]) {
  local[s] = next
}
export async function saveSkill(s: ScenarioId, sk: Skill) {
  const saved = await persistSkill(sk)
  write(s, [...(local[s] ?? baseSkills(s)).filter((x) => x.id !== saved.id), saved])
}
export async function toggleSkill(s: ScenarioId, sk: Skill, enabled: boolean) {
  const key = `${s}|${sk.id}`
  if (!confirmedEnabled.has(key)) confirmedEnabled.set(key, sk.enabled)
  const seq = (toggleSeq.get(key) ?? 0) + 1
  toggleSeq.set(key, seq)
  const list = local[s] ?? baseSkills(s)
  write(s, list.map((item) => (item.id === sk.id ? { ...item, enabled } : item)))
  try {
    const saved = await persistSkill({ ...sk, enabled })
    confirmedEnabled.set(key, saved.enabled)
    if (toggleSeq.get(key) === seq) {
      write(s, [...(local[s] ?? baseSkills(s)).filter((x) => x.id !== saved.id), saved])
      confirmedEnabled.delete(key)
    }
  } catch (error) {
    if (toggleSeq.get(key) === seq) {
      const fallback = confirmedEnabled.get(key) ?? sk.enabled
      write(s, (local[s] ?? baseSkills(s)).map((item) => (item.id === sk.id ? { ...item, enabled: fallback } : item)))
      confirmedEnabled.delete(key)
    }
    throw error
  }
}
export async function deleteSkill(s: ScenarioId, id: string) {
  await removeSkill(id)
  write(s, (local[s] ?? baseSkills(s)).filter((x) => x.id !== id))
}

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
  const repoNames = Object.fromEntries((scopes(s).repositories ?? []).filter((r) => r.name).map((r) => [r.id, r.name]))
  const list = (ids: string[] | null, map: Record<string, string>, allKey: string) => {
    if (!ids || ids.length === 0) return t('skills.scope-none')
    if (ids.length === 1 && ids[0] === '*') return t(allKey)
    return ids.map((i) => map[i] || i).join(', ')
  }
  return `${list(sk.allowed_repos, repoNames, 'skills.scope-all-repos')} · ${list(sk.allowed_services, names, 'skills.scope-all-services')}`
}
