import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { pendingApprovals } from '$lib/mock/events'

// logsNavItem: badge only pending approvals, in danger ink (shell/app.go).
export function badge(s: ScenarioId): NavBadge {
  const n = pendingApprovals(s)
  return n > 0 ? { text: String(n), tone: 'danger' } : null
}
