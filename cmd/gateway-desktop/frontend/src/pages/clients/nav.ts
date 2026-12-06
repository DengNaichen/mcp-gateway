import type { NavBadge } from '../index'
import type { ScenarioId } from '$data/scenario.svelte'
import { clientsNavCount } from '$data/clients'

// ClientsNavBadge (app/clients.go): plugin row count, else legacy config row
// count (CountBadge hides 0).
export function badge(s: ScenarioId): NavBadge {
  const n = clientsNavCount(s)
  return n > 0 ? { text: String(n) } : null
}
