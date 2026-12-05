import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { navCounts } from './list/model.svelte'

// servicesNavItem: count needing action (danger) when any, else enabled real services.
export function badge(s: ScenarioId): NavBadge {
  const { attention, enabled } = navCounts(s)
  if (attention > 0) return { text: String(attention), tone: 'danger' }
  return enabled ? { text: String(enabled) } : null
}
