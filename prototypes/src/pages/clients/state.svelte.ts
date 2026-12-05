import { clientsSnapshot } from '$lib/mock/clients'
import type { ScenarioId } from '$lib/mock/scenario.svelte'

function fresh(sc: ScenarioId) {
  return { snapshot: clientsSnapshot(sc), busy: false, pluginError: '', configError: '' }
}

const sessions = $state<Partial<Record<ScenarioId, ReturnType<typeof fresh>>>>({})

export function clientSession(sc: ScenarioId) {
  if (!sessions[sc]) sessions[sc] = fresh(sc)
  return sessions[sc]
}
