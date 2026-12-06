import { session } from './session.svelte'
import type { Schemas } from './types'
export type MaintenanceSource = Schemas['MaintenanceSource']
export type MaintenanceRun = Schemas['MaintenanceRun']
export type MaintenanceStatus = Schemas['MaintenanceStatus']
export const maintenance = (_: string) => session.maintenance
