import type { NavBadge } from '../index'
import type { ScenarioId } from '$data/scenario.svelte'
import { pendingApprovals } from '$data/events'

// Surface pending approvals as a quiet danger dot without numeric counters.
export function badge(s: ScenarioId): NavBadge {
  return pendingApprovals(s) > 0 ? { kind: 'dot', tone: 'danger' } : null
}
