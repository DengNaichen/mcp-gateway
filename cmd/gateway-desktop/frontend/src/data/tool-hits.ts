import { computeTelemetry } from '../pages/overview/telemetry'
import type { Bootstrap } from './types'
import { pulse } from './events'
import { servers } from './services'
import { session } from './session.svelte'

const hitCache = new WeakMap<Bootstrap, Record<string, number>>()

export function toolHitCounts(s: string): Record<string, number> {
  const boot = session.boot
  let hit = hitCache.get(boot)
  if (!hit) {
    hit = computeTelemetry(pulse(s), servers(s)).toolHitCounts
    hitCache.set(boot, hit)
  }
  return hit
}
