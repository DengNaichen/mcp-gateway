import { session, call } from './session'
import type { Approval } from './types'
export const mockNow = Date.now()
export const events = (_: string) => session.boot.events ?? []
export const approvals = (_: string) => session.boot.approvals ?? []
export const pulse = (_: string) => session.boot.pulse ?? []
export const pendingApprovals = (_: string) => session.boot.pending_approvals
export async function decideApproval(id: string, approve: boolean, note: string) {
  return call<Approval>('Decide', id, approve, note)
}
