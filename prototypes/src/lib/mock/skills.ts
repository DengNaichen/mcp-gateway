// Skill admission allowlist (GET /api/skills). Repo ids come from scopes.ts,
// service ids from services.ts.
import type { ScenarioId } from './scenario.svelte'
import type { Schemas } from './types'
import { minutesAgo } from './services'
import { repoIds } from './scopes'

export type Skill = Schemas['Skill']

const seed = (id: string, name: string, repos: string[], services: string[], enabled = true): Skill => ({
  id, name, enabled, allowed_repos: repos, allowed_services: services, updated_at: minutesAgo(600),
})

export function skills(s: ScenarioId): Skill[] {
  if (s === 'empty' || s === 'first-run') return []
  return [
    seed('code-review', 'Code Review', ['*'], ['github', 'linear']),
    seed('release-notes', 'Release Notes', [repoIds.gateway], ['github'], false),
    seed('incident-triage', '', ['*'], ['*']),
  ]
}

export const persistSkill = async (skill:Skill) => skill
export const removeSkill = async (_id:string) => {}
