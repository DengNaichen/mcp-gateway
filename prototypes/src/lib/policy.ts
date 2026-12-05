// Port of appstate.ToolMatchesApproveRule: whether any enabled approve rule can
// match the tool regardless of repository (the call may be held for review).
import type { PolicyRule, Tool } from '$lib/mock/types'

export function toolMatchesApproveRule(t: Tool, rules: PolicyRule[]): boolean {
  return rules.some((r) => {
    if (!r.enabled || r.effect !== 'approve') return false
    if (r.service_id !== '*' && r.service_id !== t.server_id) return false
    if (r.tool_ids?.length && !r.tool_ids.includes(t.id)) return false
    return r.access === '*' || (r.access === 'ro' && t.read_only) || (r.access === 'rw' && !t.read_only)
  })
}
