import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'

// The call traces sidebar entry has no badge (shell/app.go: only the audit log badges pending approvals).
export function badge(_s: ScenarioId): NavBadge {
  return null
}
