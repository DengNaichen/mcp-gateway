import type { NavBadge } from '@mcp-gateway/ui/shell'
import type { ScenarioId } from '$data/scenario.svelte'
import { pendingApprovals } from '$data/events'
import { t } from '@mcp-gateway/ui/core/i18n'

// Surface pending approvals as a semantic count badge with a descriptive tooltip.
export function badge(s: ScenarioId): NavBadge {
  const count = pendingApprovals(s)
  return count > 0
    ? { kind: 'count', tone: 'danger', count, title: t('ops.pending-approvals-tooltip', count) }
    : null
}
