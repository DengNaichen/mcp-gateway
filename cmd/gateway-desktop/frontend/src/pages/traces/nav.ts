import type { NavBadge } from '@mcp-gateway/ui/shell'
import type { ScenarioId } from '$data/scenario.svelte'

// The call traces sidebar entry has no badge (shell/app.go: only the audit log badges pending approvals).
export function badge(_s: ScenarioId): NavBadge {
  return null
}
