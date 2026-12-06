import { session, call } from './session.svelte'
import type { Schemas } from './types'
type ScopeOverview = Schemas['ScopeOverview']
type Repository = Schemas['Repository']
type ScopeRule = Schemas['ScopeRule']
type ObservedRepo = Schemas['ObservedRepo']
type PolicyOverview = Schemas['PolicyOverview']
type PolicyRule = Schemas['PolicyRule']
type ServiceGrant = Schemas['ServiceGrant']
type ScopeSnippetResponse = Schemas['ScopeSnippetResponse']

export type { ScopeOverview, PolicyOverview, PolicyRule, ServiceGrant, Repository }
export const scopes = (_: string) => session.boot.scopes
export const policies = (_: string) => session.boot.policies
export const hookSnippet = (_: string, id: string) => call<ScopeSnippetResponse>('HookSnippet', id)

export const repoActions = {
  mode: (v: boolean) => call<void>('SetScopeMode', v),
  pick: () => call<string>('PickRepository'),
  save: (req: Schemas['SaveRepositoryRequest']) => call<Repository>('SaveRepository', req),
  remove: (id: string) => call<void>('RemoveRepository', id),
  layout: (v: Schemas['ScopeMatrixLayout']) => call<Schemas['ScopeMatrixLayout']>('SaveLayout', v),
  grant: (v: ScopeRule) => call<ScopeRule>('SaveGrant', v),
  inherit: (key: string) => call<void>('RemoveGrant', key),
  policy: (v: PolicyRule) => call<PolicyRule>('SavePolicy', v),
  removePolicy: (id: string) => call<void>('RemovePolicy', id),
}
