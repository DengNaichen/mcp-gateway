import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { servers, tools } from '$lib/mock/services'

// Sidebar shows enabled/total tools of real (non-demo) services.
export function badge(s: ScenarioId): NavBadge {
  const real = new Set(servers(s).filter((x) => !x.demo).map((x) => x.id))
  const all = tools(s).filter((t) => real.has(t.server_id))
  return { text: `${all.filter((t) => t.enabled).length}/${all.length}` }
}
