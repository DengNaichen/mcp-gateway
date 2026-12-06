import { session } from './session.svelte'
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
export const hookSnippet = (_: string, id: string) => ({ agent: id, hook_bin_path: session.boot.scopes.hook_bin_path, snippet: '', instructions: '请在原生窗口中查看配置', config_path: '', mcp_url: session.boot.mcp_url })
