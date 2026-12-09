import { computeTelemetry } from '$pages/overview/telemetry'
import type { ScenarioId } from './scenario.svelte'
import { pulse } from './events'
import { servers } from './services'

export function toolHitCounts(s: ScenarioId) {
  return computeTelemetry(pulse(s), servers(s)).toolHitCounts
}
