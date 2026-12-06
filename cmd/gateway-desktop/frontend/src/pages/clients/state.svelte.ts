import { clientsSnapshot,changeClients } from '$data/clients'
import type { ScenarioId } from '$data/scenario.svelte'

function fresh(sc: ScenarioId) {
  return { snapshot: clientsSnapshot(sc), busy: false, pluginError: '', configError: '' }
}

const sessions = $state<Partial<Record<ScenarioId, ReturnType<typeof fresh>>>>({})

export function clientSession(sc: ScenarioId) {
  if (!sessions[sc]) sessions[sc] = fresh(sc)
  return sessions[sc]
}

export async function refreshClients(sc: ScenarioId) {
  const state = clientSession(sc)
  if (state.busy) return
  state.busy = true
  try { state.snapshot = await changeClients($state.snapshot(state.snapshot), 'refresh') }
  finally { state.busy = false }
}
