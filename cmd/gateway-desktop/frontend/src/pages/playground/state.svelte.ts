import { route } from '@mcp-gateway/ui/core/router.svelte'
import type { ScenarioId } from '$data/scenario.svelte'
import type { Schemas } from '$data/types'

type Replay = { intent: string; repoKey: string }
export const replay = $state<{ pending: Replay | null }>({ pending: null })

export function openPlayground(intent = '', repoKey = '') {
  replay.pending = { intent, repoKey }
  route.go('/app/playground')
}

function emptyPlayground() {
  return {
    intent: '', context: '', showContext: false, includeDemo: false, serviceId: '', repoKey: '',
    routing: false, routeError: '', result: null as Schemas['DiscoverResult'] | null,
    selected: null as Schemas['Selection'] | null, tab: 0, argsText: '{}', fieldsText: '',
    invoking: false, invokeError: '', invocation: null as Schemas['InvokeResult'] | null,
    policy: { tool: '', repo: '', evaluating: false, error: '', result: null as Schemas['PolicyEvaluateResult'] | null },
  }
}

export type PlaygroundState = ReturnType<typeof emptyPlayground>

const sessions = $state<Partial<Record<ScenarioId, PlaygroundState>>>({})

export function playgroundState(sc: ScenarioId) {
  if (!sessions[sc]) sessions[sc] = emptyPlayground()
  return sessions[sc]
}
