// Mock data is typed against docs/api/openapi.json (npm run gen:api), so a
// contract change breaks the prototype build instead of drifting silently.
// A field a prototype needs that the API lacks is a backend gap: add it to the
// variant's local type, never here.
import type { components } from '$lib/api'

export type Schemas = components['schemas']
export type Server = Schemas['Server']
export type Tool = Schemas['Tool']
export type Bootstrap = Schemas['Bootstrap']
export type ServiceReadiness = Schemas['ServiceReadiness']
export type ConnectionCheck = Schemas['ConnectionCheck']
export type CredentialStatus = Schemas['CredentialStatus']
export type Event = Schemas['Event']
export type Approval = Schemas['Approval']
export type ModelProfile = Schemas['ModelProfile']
export type Skill = Schemas['Skill']

/** Mirrors internal/apitypes/readiness.go. */
export type ReadinessStatus =
  | 'demo' | 'disabled' | 'missing_credentials' | 'oauth_required' | 'connection_failed'
  | 'invoke_failed' | 'unverified' | 'no_open_tools' | 'ready'
export type ReadinessAction =
  | 'none' | 'fill_credentials' | 'oauth_sign_in' | 'test_connection' | 'open_read_only_tools' | 'open_tools'

export type Repository = Schemas['Repository']
export type ScopeOverview = Schemas['ScopeOverview']
export type PolicyRule = Schemas['PolicyRule']
export type Settings = Schemas['Settings']
export type Health = Schemas['Health']
