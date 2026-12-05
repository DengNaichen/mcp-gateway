import type { NavBadge } from '../index'
import type { ScenarioId } from '$lib/mock/scenario.svelte'
import { readiness, servers } from '$lib/mock/services'

const attentionStatuses = new Set(['missing_credentials', 'oauth_required', 'connection_failed', 'invoke_failed'])

// servicesNavItem: count needing action (danger) when any, else enabled count.
export function badge(s: ScenarioId): NavBadge {
  const r = readiness(s)
  const attention = Object.values(r).filter((x) => attentionStatuses.has(x.status)).length
  if (attention > 0) return { text: String(attention), tone: 'danger' }
  const enabled = servers(s).filter((x) => x.enabled && !x.demo).length
  return enabled ? { text: String(enabled) } : null
}
