import { clientsSnapshot, changeClients } from '$data/clients'
import type { ScenarioId } from '$data/scenario.svelte'

function fresh(sc: ScenarioId) {
  return {
    snapshot: clientsSnapshot(sc),
    busyKey: '',
    refreshing: false,
    pluginError: '',
    configError: '',
  }
}

const sessions = $state<Partial<Record<ScenarioId, ReturnType<typeof fresh>>>>({})

export function clientSession(sc: ScenarioId) {
  if (!sessions[sc]) sessions[sc] = fresh(sc)
  return sessions[sc]
}

export async function refreshClients(sc: ScenarioId) {
  const state = clientSession(sc)
  if (state.busyKey !== '' || state.refreshing) return
  state.refreshing = true
  try {
    const next = await changeClients($state.snapshot(state.snapshot), 'refresh')
    if (state.busyKey === '') state.snapshot = next
  } finally {
    state.refreshing = false
  }
}
