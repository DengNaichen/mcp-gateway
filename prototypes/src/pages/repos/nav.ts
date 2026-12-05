import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { scopes } from '$lib/mock/scopes'

// reposNavBadge (shell/app.go): bound repo count, else "+N" unbound observed repos.
export function badge(s: ScenarioId): NavBadge {
  const sc = scopes(s)
  const bound = sc.repositories?.length ?? 0
  if (bound > 0) return { text: String(bound) }
  const observed = sc.observed?.length ?? 0
  if (observed > 0) return { text: `+${observed}` }
  return null
}
