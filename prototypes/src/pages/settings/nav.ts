import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { modelNeedsAttention } from '$lib/mock/settings'

// settingsNavItem (shell/app.go): the ⌘, shortcut, or a warning dot when
// settings.ModelNeedsAttention (no routing model, or a key that will not
// survive a restart).
export function badge(s: ScenarioId): NavBadge {
  return modelNeedsAttention(s) ? { text: '●', tone: 'warning' } : { text: '⌘,' }
}
