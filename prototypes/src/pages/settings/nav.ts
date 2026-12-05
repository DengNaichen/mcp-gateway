import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'

// settingsNavItem: ⌘, shortcut, or a warning dot when the routing model needs attention.
export function badge(s: ScenarioId): NavBadge {
  return s === 'first-run' ? { text: '●', tone: 'warning' } : { text: '⌘,' }
}
