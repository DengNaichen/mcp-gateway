import { session, call } from './session.svelte'
import type { Approval } from './types'
export const activityTime = Date.now
export const approvalRevision = (_: string) => session.boot.approval_revision
export const fetchPendingApprovals = (_: string) => call<Approval[] | null>('PendingApprovals')
export { syncState } from './session.svelte'
export const hasAgentRequest = (_: string) => Boolean(session.boot.setup.agent_last_request)
export const events = (_: string) => session.boot.events ?? []
export const approvals = (_: string) => session.boot.approvals ?? []
export const pulse = (_: string) => session.boot.pulse ?? []
export const pendingApprovals = (_: string) => session.boot.pending_approvals
export async function decideApproval(id: string, approve: boolean, note: string) {
  return call<Approval>('Decide', id, approve, note)
}

export const bindEventRepository = (id: string, _scope: import('../pages/logs/parse').ParsedScope) =>
  call<import('./types').Repository>('BindEventRepository', id)

export const tracePage = (_scenario: string, before: string) =>
  call<import('./types').Schemas['EventPage']>('QueryEvents', { HasTrace: true, Limit: 200, Before: before })

export { refresh as refreshActivity } from './session.svelte'
export function queryActivity(_scenario: string, filter: Record<string, string | number>) {
  return call<import('./types').Schemas['EventPage']>('QueryEvents', filter)
}
