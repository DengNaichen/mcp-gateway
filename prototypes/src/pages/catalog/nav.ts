import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { servers, tools } from '$lib/mock/services'

// shell/app.go: "%d/%d" of Setup.EnabledTools (enabled tools on enabled real
// services, gateway onboarding.go realTools) over every tool of real services
// (countRealRegistryStats, including disabled services).
export function badge(s: ScenarioId): NavBadge {
  const sv = servers(s).filter((x) => !x.demo)
  const real = new Set(sv.map((x) => x.id))
  const active = new Set(sv.filter((x) => x.enabled).map((x) => x.id))
  const all = tools(s).filter((t) => real.has(t.server_id))
  const enabled = all.filter((t) => t.enabled && active.has(t.server_id)).length
  return { text: `${enabled}/${all.length}` }
}
