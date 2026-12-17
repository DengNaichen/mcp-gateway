import { shortcutLabel, type NavBadge } from '@mcp-gateway/ui/shell'
import type { ScenarioId } from '$data/scenario.svelte'
import { modelNeedsAttention, platformPreferences } from '$data/settings'
import { settingsSession } from './state.svelte'
import { untrack } from 'svelte'

// settingsNavItem (shell/app.go): the ⌘, shortcut, or a warning dot when
// settings.ModelNeedsAttention (no routing model, or a key that will not
// survive a restart).
export function badge(s: ScenarioId): NavBadge {
  const st = untrack(() => settingsSession(s))
  return modelNeedsAttention(st) ? { kind: 'dot', tone: 'warning' } : { kind: 'shortcut', text: shortcutLabel(platformPreferences().platform, ',') }
}
