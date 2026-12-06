import { computeTelemetry } from '../pages/overview/telemetry'
import { events } from './events'
import { tools, servers } from './services'
export const toolHitCounts = (s: string) => computeTelemetry(events(s), tools(s), servers(s)).toolHitCounts
