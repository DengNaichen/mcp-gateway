import type { NavBadge } from '@mcp-gateway/ui/shell'
import type { ScenarioId } from '$data/scenario.svelte'
import { navCounts } from './list/model.svelte'

// Surface actionable service issues as a quiet dot; omit passive counts.
export function badge(s: ScenarioId): NavBadge {
  const { attention } = navCounts(s)
  return attention > 0 ? { kind: 'dot', tone: 'danger' } : null
}
