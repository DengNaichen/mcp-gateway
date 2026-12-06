import { servers, tools } from './services'
import type { Schemas, Tool } from './types'
import { call, session } from './session.svelte'
type ScenarioId = string
export type EligibleOpts = { serviceId?: string; repoKey?: string; includeDemo?: boolean }

/** Mirrors pgCountEligibleTools. */
export function eligibleTools(s: ScenarioId, o: EligibleOpts = {}): Tool[] {
  const byId = new Map(servers(s).map((x) => [x.id, x]))
  const rules = session.boot.scopes.rules ?? []
  const scope =
    rules.find((rule) => rule.repo_key === o.repoKey) ?? rules.find((rule) => rule.repo_key === '*')
  return tools(s).filter((t) => {
    if (!t.enabled) return false
    const srv = byId.get(t.server_id)
    if (!srv || !srv.enabled || (srv.demo && !o.includeDemo)) return false
    if (o.serviceId && t.server_id !== o.serviceId) return false
    if (!o.repoKey) return true
    const grant = scope?.grants?.find((g) => g.server_id === t.server_id)
    return (
      !!grant &&
      (t.read_only || grant.access.toLowerCase() === 'rw') &&
      (!grant.tool_ids?.length || grant.tool_ids.includes(t.id))
    )
  })
}

/** Enabled tools of enabled, non-demo services (pgPolicyToolOptions). */
export function policyTools(s: ScenarioId): string[] {
  const real = new Set(
    servers(s)
      .filter((x) => x.enabled && !x.demo)
      .map((x) => x.id),
  )
  return tools(s)
    .filter((t) => t.enabled && real.has(t.server_id))
    .map((t) => t.id)
}

export function exampleFromSchema(
  schema: Record<string, unknown> | null | undefined,
): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (!schema) return out
  const props = (schema.properties ?? {}) as Record<string, Record<string, unknown> | undefined>
  const req = Array.isArray(schema.required) ? (schema.required as string[]) : []
  for (const key of req) {
    const p = props[key]
    if (!p) {
      out[key] = ''
      continue
    }
    if (p.default != null) {
      out[key] = p.default
      continue
    }
    if (Array.isArray(p.examples) && p.examples.length) {
      out[key] = p.examples[0]
      continue
    }
    if (Array.isArray(p.enum) && p.enum.length) {
      out[key] = p.enum[0]
      continue
    }
    switch (p.type) {
      case 'integer':
      case 'number':
        out[key] = p.minimum ?? 1
        break
      case 'boolean':
        out[key] = false
        break
      case 'object':
        out[key] = {}
        break
      case 'array':
        out[key] = []
        break
      default:
        out[key] = ''
    }
  }
  return out
}

/** Port of initialArgsForTool. */
export function initialArgsForTool(t: Pick<Tool, 'example' | 'input_schema'>): string {
  const ex = t.example as Record<string, unknown> | null | undefined
  if (ex && Object.keys(ex).length) return JSON.stringify(ex, null, 2)
  const sc = t.input_schema as Record<string, unknown> | null
  if (sc && Object.keys(sc).length) return JSON.stringify(exampleFromSchema(sc), null, 2)
  return '{}'
}

export const discover = (_: string, req: Schemas['DiscoverRequest']) =>
  call<Schemas['DiscoverResult']>('Discover', req)
export const invoke = (_: string, req: Schemas['InvokeRequest']) =>
  call<Schemas['InvokeResult']>('Invoke', req)
export const evaluatePolicy = (_: string, req: Schemas['PolicyEvaluateRequest']) =>
  call<Schemas['PolicyEvaluateResult']>('EvaluatePolicy', req)
