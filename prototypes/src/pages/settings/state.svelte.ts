import { settingsState } from '$lib/mock/settings'
import type { ScenarioId } from '$lib/mock/scenario.svelte'

export const preferences = $state({ tab: 0, openAtLogin: false, autoUpdate: true })
const sessions = $state<Partial<Record<ScenarioId, ReturnType<typeof settingsState>>>>({})

export function settingsSession(sc: ScenarioId) {
  if (!sessions[sc]) sessions[sc] = structuredClone(settingsState(sc))
  return sessions[sc]
}
